package prqueue

// repos.go is bin/lib/lifecycle.sh's lead_nwo, open_story_prs and open_prs_failed, rule for rule:
// each repo's owner/name, and the heads pass's read of the open story PRs. The inline Python
// open_story_prs pipes gh's answer through is here too, read as python3 3.14 reads it.
//
// Three inputs the Go reads differently, none of which a board gives: the repo names sort in byte
// order, as sort -u does under LC_ALL=C, where bash's sort follows the locale; a count in the
// memory that is not a whole number counts as 0, where bash's arithmetic reads it as an expression;
// and gh's answer is read as UTF-8, failing on bytes that are not, as Python's stdin does under a
// UTF-8 locale. bash gave git remote get-url no bound; the Go gives it reposGitBound.

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/ghrest"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
)

// Nwo's exit codes, as lead_nwo returns them.
const (
	NwoFound   = 0 // the memory had it, or gh named it
	NwoUnread  = 1 // gh failed, timed out or answered no owner/repo
	NwoNoClone = 2 // the repo has no clone, or the clone no origin
)

const (
	reposProject     = "."      // a story's repo: name for the project's own repo
	reposStoryPrefix = "story/" // the branch prefix of a story's PR
	reposFieldSep    = "\x1f"   // stories_fm's separator between a slug and its value
	reposQuotes      = "\"'"    // the characters the awk drops from a repo: value
	reposUnknown     = "UNKNOWN"
	reposGreenWord   = "green"
	reposNotWord     = "not"
	reposCheckRun    = "CheckRun"
	reposStatusCtx   = "StatusContext"
	reposCompleted   = "COMPLETED"
	// reposMinWait is within's floor: a bound under a second waits a second.
	reposMinWait = time.Second
	// reposGitBound is how long git remote get-url may run, a read of the clone's own config.
	reposGitBound = 60 * time.Second
)

// reposOK is the Python's OK: the check results that count as passed.
var reposOK = []string{"SUCCESS", "SKIPPED", "NEUTRAL"}

var (
	// reposNwoPattern is lead_nwo's test of gh's answer.
	reposNwoPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	// reposNamePattern is the awk's test of a story's repo: name.
	reposNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// reposListFields is what open_story_prs reads of each PR.
const reposListFields = "url,headRefName,headRefOid,mergeable,statusCheckRollup,createdAt,isCrossRepository,baseRefName"

// reposListArgs is open_story_prs' gh pr list after -R <owner/repo>, in its order.
var reposListArgs = []string{"--state", "open", "--limit", "1000", "--json", reposListFields}

// RepoReads is what Nwo and OpenStoryPRs read through, and the two numbers bash passes in.
type RepoReads struct {
	Host     iface.CodeHost
	Repo     iface.Repo
	Store    iface.Store
	Project  string        // the project's folder, PROJECT_DIR
	ReposDir string        // the repos_dir setting, where a named repo's clone is
	Wait     time.Duration // LEAD_PRS_WAIT: how long one gh read may take before it counts as failed
	// WarnAfter is LEAD_PRS_WARN_AFTER: the failed passes in a row after which a repo's warning goes
	// to Stderr, once until a read succeeds.
	WarnAfter int
	Stderr    io.Writer
	// REST lists the open PRs by REST in place of gh pr list, and ByREST runs those reads, conditional ones,
	// which a list that GitHub's hourly limit refused falls back to too.
	REST   bool
	ByREST iface.CodeHost
}

// Nwo is lead_nwo: the owner/repo of a repo a story names (name, "." for the project's own). It is
// the memory's entry, else gh repo view on the clone's origin within Wait, which is added to
// m.Repos, so each name costs one gh read a run. The code is NwoNoClone for a repo with no clone
// or no origin, and NwoUnread when gh fails, times out or answers no owner/repo.
func (r RepoReads) Nwo(m *Memory, name string) (string, int) {
	if nwo := reposFirst(m.Repos, name); nwo != "" {
		return nwo, NwoFound
	}
	dirName := name
	if name == reposProject {
		dirName = ""
	}
	src, err := base.RepoDir(r.Store, r.Project, r.ReposDir, dirName)
	if err != nil {
		return "", NwoNoClone
	}
	got, err := r.Repo.Run(iface.GitCall{Dir: src, Bound: reposGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return "", NwoNoClone
	}
	nwo := ""
	if out, ok := reposRead(r.Host, r.Wait, "repo", "view", reposStrip(got.Stdout), "--json", "nameWithOwner", "-q", ".nameWithOwner"); ok {
		nwo = reposStrip(string(out))
	}
	if !reposNwoPattern.MatchString(nwo) {
		return "", NwoUnread
	}
	m.Repos += name + " " + nwo + "\n"
	return nwo, NwoFound
}

// OpenStoryPRs is open_story_prs: the heads pass's read of the open story PRs, the lines bash
// writes to LEAD_PRS. stories is `stories_fm repo`'s output, a `<slug>\x1f<repo:>` line per story.
// Each repo they name (reposNames) prints `= <name> <owner/repo>` once Nwo resolves it, then one list
// per owner/repo (reposList) gives `+ <owner/repo> <row>` per open story PR (reposRows). A
// repo whose name or list could not be read prints `- <name>` and counts a failed pass (reposFailed),
// and so does a second name of an owner/repo whose list failed, with no second read. A name whose
// list was read, by it or an earlier name, has its count of failed passes cleared. A repo with no
// clone or no origin prints nothing.
func (r RepoReads) OpenStoryPRs(m *Memory, stories string) string {
	var out strings.Builder
	listed, failed := map[string]bool{}, map[string]bool{}
	fail := func(name string) {
		out.WriteString("- " + name + "\n")
		r.reposFailed(m, name)
	}
	for _, name := range reposNames(stories) {
		nwo, rc := r.Nwo(m, name)
		if rc == NwoNoClone {
			continue
		}
		if rc != NwoFound {
			fail(name)
			continue
		}
		out.WriteString("= " + name + " " + nwo + "\n")
		if failed[nwo] {
			fail(name)
			continue
		}
		if !listed[nwo] {
			got, ok := r.reposList(nwo)
			rows := ""
			if ok {
				rows, ok = reposRows(got)
			}
			if !ok {
				failed[nwo] = true
				fail(name)
				continue
			}
			listed[nwo] = true
			out.WriteString(reposPlus(nwo, rows))
		}
		m.PRsFails = reposDrop(m.PRsFails, name)
	}
	return out.String()
}

// reposList is nwo's open PRs as gh pr list gives them, read by gh pr list within Wait or by REST with
// each of its calls within Wait, and whether the whole list was read.
func (r RepoReads) reposList(nwo string) ([]byte, bool) {
	list := ghrest.OpenPRs{Host: r.ByREST, Repo: nwo, Fields: reposListFields, Prefix: reposStoryPrefix, Bound: max(r.Wait, reposMinWait)}
	res, _ := list.ListOr(context.Background(), r.REST, func() iface.GhResult {
		return reposRun(r.Host, r.Wait, append([]string{"pr", "list", "-R", nwo}, reposListArgs...)...)
	})
	return res.Stdout, reposRan(res)
}

// reposFailed is open_prs_failed: count a pass that could not read name's open PRs, as
// `\n<name> <n>` after the other names' lines. The WarnAfter-th in a row warns on Stderr, and no
// later one does until a read clears the count.
func (r RepoReads) reposFailed(m *Memory, name string) {
	n := reposCount(m.PRsFails, name) + 1
	m.PRsFails = reposDrop(m.PRsFails, name) + "\n" + name + " " + strconv.Itoa(n)
	if n != r.WarnAfter {
		return
	}
	what := "repo " + name
	if name == reposProject {
		what = "the project's repo"
	}
	// A stderr that cannot take the warning does not stop the pass: open_story_prs ignored the echo's status too.
	_, _ = fmt.Fprintf(r.Stderr, "warning: wait --lead could not read the open PRs of %s on %d heads passes in a row (gh failed or timed out), "+
		"so its unmerged: and conflict: lines stand as last seen and no new one comes: check gh auth status and that gh can see the repo\n", what, n)
}

// reposRead runs one gh read within wait, floored at a second as within floors it, and gives its
// stdout and whether gh exited 0 in time.
func reposRead(host iface.CodeHost, wait time.Duration, args ...string) ([]byte, bool) {
	res := reposRun(host, wait, args...)
	return res.Stdout, reposRan(res)
}

// reposRun is reposRead's run.
func reposRun(host iface.CodeHost, wait time.Duration, args ...string) iface.GhResult {
	ctx, cancel := context.WithTimeout(context.Background(), max(wait, reposMinWait))
	defer cancel()
	return host.Run(ctx, args...)
}

// reposRan reports whether gh exited 0 in time.
func reposRan(res iface.GhResult) bool {
	return res.NoStart == nil && !res.CutShort && res.Signal == 0 && res.Exit == 0
}

// reposNames is the awk and sort -u over stories_fm repo: each line's value after its first 0x1f,
// with every quote dropped and "." for an empty one, kept when it is "." or a folder name, sorted
// in byte order with each once.
func reposNames(stories string) []string {
	var names []string
	for _, line := range reposRecords(stories) {
		f := strings.Split(line, reposFieldSep)
		v := ""
		if len(f) > 1 {
			v = f[1]
		}
		v = strings.Map(func(c rune) rune {
			if strings.ContainsRune(reposQuotes, c) {
				return -1
			}
			return c
		}, v)
		if v == "" {
			v = reposProject
		}
		if v == reposProject || reposNamePattern.MatchString(v) {
			names = append(names, v)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// reposRecords is text split into the records awk reads from a pipe: one per line, the last one
// with or without its newline, and none for empty text.
func reposRecords(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// reposRows is the Python open_story_prs pipes gh pr list's answer through: one row per open story
// PR from the repo itself, `<slug> <PR URL> <head> <mergeable> <green|not> <opened, epoch
// seconds> <base>`, each value as Python's str gives it. The base is the PR's base branch, which the
// Python did not print; a row whose answer names none ends at the opened time. ok is false where the Python exits non-zero, and
// then no row counts: an answer that is not a JSON list, any value of a story PR the Python raises
// on, or a row it cannot print.
func reposRows(answer []byte) (string, bool) {
	if !utf8.Valid(answer) {
		return "", false
	}
	v, err := merge.Loads(string(answer))
	if err != nil {
		return "", false
	}
	prs, isList := v.([]any)
	if !isList {
		return "", false
	}
	var b strings.Builder
	for _, p := range prs {
		row, ok := reposRow(p)
		if !ok {
			return "", false
		}
		b.WriteString(row)
	}
	// print writes to a UTF-8 stdout strictly, so a lone surrogate (JSON's "\ud800") raises.
	if !utf8.ValidString(b.String()) {
		return "", false
	}
	return b.String(), true
}

// reposRow is the Python's loop body for one PR: its row, "" for one it skips (not an object, not
// a story/ branch, or a fork's), and false where the Python raises.
func reposRow(p any) (string, bool) {
	o, isDict := p.(*merge.Object)
	if !isDict {
		return "", true
	}
	ref, ok := reposStrOr(reposGet(o, "headRefName"))
	if !ok {
		return "", false
	}
	// A fork PR whose branch is named story/<slug> does not belong to the story.
	if !strings.HasPrefix(ref, reposStoryPrefix) || reposTruthy(reposGet(o, "isCrossRepository")) {
		return "", true
	}
	var roll []any
	if v := reposGet(o, "statusCheckRollup"); reposTruthy(v) {
		// A truthy rollup that is not a list raises as the Python iterates it.
		if roll, ok = v.([]any); !ok {
			return "", false
		}
	}
	green, ok := reposGreen(roll)
	if !ok {
		return "", false
	}
	opened, ok := reposOpened(o)
	if !ok {
		return "", false
	}
	url, hasURL := o.Get("url")
	head, hasHead := o.Get("headRefOid")
	if !hasURL || !hasHead {
		return "", false
	}
	mergeable := reposGet(o, "mergeable")
	if !reposTruthy(mergeable) {
		mergeable = reposUnknown
	}
	word := reposNotWord
	if green {
		word = reposGreenWord
	}
	row := []string{ref[len(reposStoryPrefix):], merge.Str(url), merge.Str(head), merge.Str(mergeable), word, opened}
	if base, _ := reposGet(o, "baseRefName").(string); base != "" {
		row = append(row, base)
	}
	return strings.Join(row, " ") + "\n", true
}

// reposGreen is the Python's green: some item of the rollup is a check run, and every item passed
// (reposPassed). Each any and all stops where Python's does, so an item that is not an object
// raises only when the Python reaches it.
func reposGreen(roll []any) (green, ok bool) {
	run := false
	for _, c := range roll {
		o, isDict := c.(*merge.Object)
		if !isDict {
			return false, false
		}
		if reposIs(reposGet(o, "__typename"), reposCheckRun) {
			run = true
			break
		}
	}
	if !run {
		return false, true
	}
	for _, c := range roll {
		o, isDict := c.(*merge.Object)
		if !isDict {
			return false, false
		}
		passed, ok := reposPassed(o)
		if !ok {
			return false, false
		}
		if !passed {
			return false, true
		}
	}
	return true, true
}

// reposPassed is one rollup item's result, upper-cased, in reposOK: a status's state, a completed
// check run's conclusion, and "" for a check run not completed. A truthy result that is not a
// string raises in the Python's upper().
func reposPassed(c *merge.Object) (passed, ok bool) {
	var v any
	if reposIs(reposGet(c, "__typename"), reposStatusCtx) {
		v = reposGet(c, "state")
	} else if reposIs(reposGet(c, "status"), reposCompleted) {
		v = reposGet(c, "conclusion")
	}
	s, ok := reposStrOr(v)
	if !ok {
		return false, false
	}
	return slices.Contains(reposOK, reposUpper(s)), true
}

// reposOpened is int(datetime.fromisoformat(p["createdAt"].replace("Z", "+00:00")).timestamp()):
// the epoch second, cut toward zero. false where Python raises: no createdAt, one that is not a
// string, or one fromisoformat or timestamp refuses.
func reposOpened(p *merge.Object) (string, bool) {
	v, has := p.Get("createdAt")
	s, isStr := v.(string)
	if !has || !isStr {
		return "", false
	}
	t, ok := pyfmt.FromISO(s)
	if !ok {
		return "", false
	}
	ts, err := pyfmt.Timestamp(t)
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(int64(ts), 10), true
}

// reposPlus is the awk that prefixes the rows: `+ <owner/repo> <row>` for each line of the rows, as
// $( ) left them, that holds more than spaces and tabs.
func reposPlus(nwo, rows string) string {
	var b strings.Builder
	for _, rec := range strings.Split(reposStrip(rows), "\n") {
		if strings.Trim(rec, " \t") != "" {
			b.WriteString("+ " + nwo + " " + rec + "\n")
		}
	}
	return b.String()
}

// reposGet is Python's d.get(key): the value, or None.
func reposGet(o *merge.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// reposIs is v == s in Python: true only for a string equal to s.
func reposIs(v any, s string) bool {
	t, isStr := v.(string)
	return isStr && t == s
}

// reposStrOr is (v or "") for a value the Python then calls a string method on: "" for a falsy
// value, the string for a string, and false for any other truthy value, where Python raises.
func reposStrOr(v any) (string, bool) {
	if !reposTruthy(v) {
		return "", true
	}
	s, isStr := v.(string)
	return s, isStr
}

// reposTruthy is Python's truth of a value json.loads gives.
func reposTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case merge.Int:
		return v != "0"
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *merge.Object:
		return merge.Repr(v) != "{}"
	}
	return true
}

// reposUpper is Python's str.upper as far as reposOK needs it. Python maps by the full case
// mapping and Go by the simple one; of the full mappings, only ß to SS can give one of reposOK's
// words, so the Go swaps that one first.
func reposUpper(s string) string { return strings.ToUpper(strings.ReplaceAll(s, "ß", "SS")) }

// reposFirst is `awk -v n=<name> '$1 == n { print $2; exit }'` over text: the second field of the
// first line whose first field is name, or "".
func reposFirst(text, name string) string {
	for _, rec := range reposRecords(text + "\n") {
		if f := reposFields(rec); len(f) > 0 && f[0] == name {
			if len(f) > 1 {
				return f[1]
			}
			return ""
		}
	}
	return ""
}

// reposCount is a name's count of failed passes in text, as `awk '$1 == r { print $2 }'` and
// ${n:-0} give it: the second field of the first line for name, 0 for none or one not a whole number.
func reposCount(text, name string) int {
	n, err := strconv.Atoi(reposFirst(text, name))
	if err != nil {
		return 0
	}
	return n
}

// reposDrop is `$(awk -v r=<name> '$1 != r' <<< "$text")`: text's lines but those whose first field
// is name, the trailing newlines cut as $( ) cuts them.
func reposDrop(text, name string) string {
	var b strings.Builder
	for _, rec := range reposRecords(text + "\n") {
		if f := reposFields(rec); len(f) == 0 || f[0] != name {
			b.WriteString(rec + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// reposFields is a record split into awk's default fields: runs of spaces and tabs between them,
// none before the first.
func reposFields(rec string) []string {
	return strings.FieldsFunc(rec, func(c rune) bool { return c == ' ' || c == '\t' })
}

// reposStrip is a command's output as $( ) keeps it: every NUL byte dropped and the trailing
// newlines cut.
func reposStrip(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n") }
