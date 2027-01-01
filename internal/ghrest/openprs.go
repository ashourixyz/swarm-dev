package ghrest

// The list of a repo's open PRs by REST, where gh pr list's answer takes more than one call: the open
// list's pages, and for the fields no row has, each PR's own endpoint and its head's checks.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// openprsPages is the most pages of the open list read: the 1,000 PRs gh's callers pass as --limit.
	openprsPages = 10
	// openprsChecks is the field that takes two reads of a PR's head, and openprsMergeable the one its own
	// endpoint alone has.
	openprsChecks    = "statusCheckRollup"
	openprsMergeable = "mergeable"
)

// The filters of a head's checks. Each item has the fields the swarm judges a check by, as gh names
// them, and no other of gh's.
const (
	openprsRunsJQ = `{total: .total_count, items: [.check_runs[] | {__typename: "CheckRun", name: .name, ` +
		`status: (.status | ascii_upcase), conclusion: ((.conclusion // "") | ascii_upcase)}]}`
	openprsStatusesJQ = `{total: .total_count, items: [.statuses[] | {__typename: "StatusContext", context: .context, ` +
		`state: (.state | ascii_upcase)}]}`
)

// OpenPRs is a read of a repo's open PRs.
type OpenPRs struct {
	Host   iface.CodeHost // runs each gh api call
	Repo   string         // the repo, in a form -R takes
	Fields string         // --json's list, of RowFields', mergeable and statusCheckRollup
	Prefix string         // only the PRs whose branch starts with it
	Mine   bool           // only the gh user's own, as --author @me
	Bound  time.Duration  // the longest one call may run; 0 leaves it to the context
}

// openprsRow is one PR: the fields asked for, and what the read goes by.
type openprsRow struct {
	PR     map[string]json.RawMessage
	Number int
	Head   string
	Ref    string
	Login  string
}

// openprsFailed is a gh call that failed.
type openprsFailed struct{ res iface.GhResult }

func (e openprsFailed) Error() string { return strings.TrimSpace(string(e.res.Stderr)) }

// List gives what gh pr list --state open --json Fields would: its JSON with exit 0, or the result of the
// call that failed, or exit 1 with the reason on stderr for an answer that is not whole.
//
// A row's head, mergeable and checks are one commit's: a PR whose own endpoint names another head than the
// list moved between the two calls, so it is read again at the new head, and the list fails if it moved
// once more. A head with more check runs or statuses than one page fails the list too, since a row with
// fewer checks than its head has could read as green.
func (o OpenPRs) List(ctx context.Context) iface.GhResult {
	out, err := o.list(ctx)
	if err != nil {
		return openprsResult(err)
	}
	return iface.GhResult{Stdout: out}
}

// ListOr is graphQL's answer, or List's when rest is set or GitHub's hourly limit refused graphQL, and
// whether it is List's.
func (o OpenPRs) ListOr(ctx context.Context, rest bool, graphQL func() iface.GhResult) (iface.GhResult, bool) {
	if !rest {
		if res := graphQL(); !openprsRefused(res) {
			return res, false
		}
	}
	return o.List(ctx), true
}

// Mergeable is PR n's mergeable state as gh names it, and "" when its head is no longer head. The result is
// List's for a read that failed, else exit 0.
func (o OpenPRs) Mergeable(ctx context.Context, n int, head string) (string, iface.GhResult) {
	repo, ok := ghrestName(o.Repo)
	if !ok {
		return "", openprsResult(o.noRepo())
	}
	pull, err := o.pull(ctx, repo, n, head, openprsMergeable)
	if err != nil {
		return "", openprsResult(err)
	}
	var state string
	if err := json.Unmarshal(pull.PR[openprsMergeable], &state); err != nil {
		return "", openprsResult(err)
	}
	if pull.Head != head {
		state = ""
	}
	return state, iface.GhResult{}
}

// FirstPage is gh's arguments for List's first read of the list, for a caller that fills a cache with it.
func (o OpenPRs) FirstPage() ([]string, bool) {
	repo, named := ghrestName(o.Repo)
	filter, known := openprsObject(openprsWithout(o.Fields, openprsChecks, openprsMergeable), RowFields)
	return openprsPage(repo, filter, 1), named && known
}

// openprsRefused reports whether GitHub's hourly limit refused res. A secondary limit asks for a pause, and
// more calls would only draw it out.
func openprsRefused(res iface.GhResult) bool {
	said := strings.ToLower(string(res.Stderr))
	return !openprsOK(res) && strings.Contains(said, "rate limit") && !strings.Contains(said, "secondary rate limit")
}

// openprsOK reports whether gh ran to its end and exited 0.
func openprsOK(res iface.GhResult) bool {
	return res.NoStart == nil && !res.CutShort && res.Signal == 0 && res.Exit == 0
}

// openprsResult is err as gh's own result: the failed call's, else exit 1 with err on stderr.
func openprsResult(err error) iface.GhResult {
	var failed openprsFailed
	if errors.As(err, &failed) {
		return failed.res
	}
	return iface.GhResult{Exit: 1, Stderr: []byte(err.Error() + "\n")}
}

// noRepo is the error of a Repo that is no github.com repo.
func (o OpenPRs) noRepo() error { return fmt.Errorf("%q is no repo on %s", o.Repo, ghrestHost) }

// list is List's JSON.
func (o OpenPRs) list(ctx context.Context) ([]byte, error) {
	repo, ok := ghrestName(o.Repo)
	if !ok {
		return nil, o.noRepo()
	}
	rows, err := o.rows(ctx, repo)
	if err != nil {
		return nil, err
	}
	names := strings.Split(o.Fields, ",")
	prs := make([]map[string]json.RawMessage, len(rows))
	// ponytail: one PR after another, about a second each; read them at once if a board's passes get slow.
	for i, row := range rows {
		if slices.Contains(names, openprsMergeable) {
			if row, err = o.pull(ctx, repo, row.Number, row.Head, openprsWithout(o.Fields, openprsChecks)); err != nil {
				return nil, err
			}
		}
		if slices.Contains(names, openprsChecks) {
			if row.PR[openprsChecks], err = o.checks(ctx, repo, row.Head); err != nil {
				return nil, err
			}
		}
		prs[i] = row.PR
	}
	return json.Marshal(prs)
}

// rows is the open list's rows that Prefix and Mine keep, each PR once. It reads every page before it
// keeps any, up to openprsPages. gh's --limit ends its list there too, but counts the user's own PRs
// alone, so for Mine a longer list fails.
// ponytail: a PR closed between two pages moves the next page's first row out of it, as in gh api
// --paginate. The next pass has it. Compare a second read of the pages if that is ever too late.
func (o OpenPRs) rows(ctx context.Context, repo string) ([]openprsRow, error) {
	filter, ok := openprsObject(openprsWithout(o.Fields, openprsChecks, openprsMergeable), RowFields)
	if !ok {
		return nil, fmt.Errorf("the open PRs have no REST form of %s", o.Fields)
	}
	me := ""
	if o.Mine {
		var user openprsRow
		if err := o.read(ctx, []string{"api", "user", "--jq", "{Login: .login}"}, &user); err != nil {
			return nil, err
		}
		if me = user.Login; me == "" {
			return nil, errors.New("gh api user names no login")
		}
	}
	var kept []openprsRow
	seen := map[int]bool{}
	for page := 1; page <= openprsPages; page++ {
		var rows []openprsRow
		if err := o.read(ctx, openprsPage(repo, filter, page), &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !seen[row.Number] && strings.HasPrefix(row.Ref, o.Prefix) && (!o.Mine || row.Login == me) {
				kept = append(kept, row)
			}
			seen[row.Number] = true
		}
		if len(rows) < ghrestPage {
			return kept, nil
		}
	}
	if o.Mine {
		return nil, fmt.Errorf("%s has over %d open PRs", repo, openprsPages*ghrestPage)
	}
	return kept, nil
}

// pull reads PR n's fields by its own endpoint. The row's head is head, or the one it moved to since.
func (o OpenPRs) pull(ctx context.Context, repo string, n int, head, fields string) (openprsRow, error) {
	filter, ok := openprsObject(fields, RowFields, PROnlyFields)
	if !ok {
		return openprsRow{}, fmt.Errorf("a PR has no REST form of %s", fields)
	}
	for range 2 {
		var row openprsRow
		if err := o.read(ctx, []string{"api", fmt.Sprintf("repos/%s/pulls/%d", repo, n), "--jq", filter}, &row); err != nil {
			return openprsRow{}, err
		}
		if row.Head == head {
			return row, nil
		}
		head = row.Head
	}
	return openprsRow{}, fmt.Errorf("the head of %s#%d moved twice while it was read", repo, n)
}

// checks is the statusCheckRollup of commit head: its check runs, then its statuses.
func (o OpenPRs) checks(ctx context.Context, repo, head string) (json.RawMessage, error) {
	all := []json.RawMessage{}
	for _, read := range []struct{ path, filter string }{{"check-runs", openprsRunsJQ}, {"status", openprsStatusesJQ}} {
		var got struct {
			Total *int
			Items []json.RawMessage
		}
		path := fmt.Sprintf("repos/%s/commits/%s/%s?per_page=%d", repo, head, read.path, ghrestPage)
		if err := o.read(ctx, []string{"api", path, "--jq", read.filter}, &got); err != nil {
			return nil, err
		}
		if got.Total == nil || *got.Total > len(got.Items) {
			return nil, fmt.Errorf("gh api %s gave %d checks, and not all of them", path, len(got.Items))
		}
		all = append(all, got.Items...)
	}
	return json.Marshal(all)
}

// read runs gh with args within Bound and decodes what it prints into v.
func (o OpenPRs) read(ctx context.Context, args []string, v any) error {
	if o.Bound > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Bound)
		defer cancel()
	}
	res := o.Host.Run(ctx, args...)
	if !openprsOK(res) {
		return openprsFailed{res}
	}
	if err := json.Unmarshal(res.Stdout, v); err != nil {
		return fmt.Errorf("gh api %s: %w", args[1], err)
	}
	return nil
}

// openprsPage is gh's arguments for one page of repo's open list, each row read by filter.
func openprsPage(repo, filter string, page int) []string {
	return []string{"api", fmt.Sprintf("repos/%s/pulls?state=open&per_page=%d&page=%d", repo, ghrestPage, page), "--jq", "[.[] | " + filter + "]"}
}

// openprsObject is the jq of an openprsRow with fields, each in one of maps.
func openprsObject(fields string, maps ...map[string]string) (string, bool) {
	pr, ok := Object(fields, maps...)
	return "{PR: " + pr + ", Number: .number, Head: .head.sha, Ref: .head.ref, Login: .user.login}", ok
}

// openprsWithout is the comma-separated fields less drop.
func openprsWithout(fields string, drop ...string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(fields, ","), func(f string) bool { return slices.Contains(drop, f) }), ",")
}
