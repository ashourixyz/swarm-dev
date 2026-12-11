// Package findings is `swarm.sh findings <repo> <pr>` in Go, which bash's findings and fail_lines
// (bin/lib/reports.sh) were: what a green check can hide. It prints the notes (annotations) on every
// check run of the PR's head, whatever its conclusion, the PR's open code-scanning alerts, and a
// rules-unchecked line for each new test with no FAIL line in the PR body (faillines.Unchecked).
//
// Every gh call goes through the CodeHost under a bound of findingsGhSeconds; bash's had none. gh's
// JSON is read here, so python3 starts no more. Each value of gh's JSON prints as Python's str() gave
// it: null as None, true as True, a number as GitHub wrote it.
package findings

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/faillines"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stackparents"
)

// Input is what one findings run reads: the repo name and the PR number as given, where RepoDir looks
// for the repo (the project and repos_dir), the gh, git and store it reads through, and its streams.
// gh's and git's stderr pass to Stderr, as bash's did, save the code-scanning read's.
type Input struct {
	Name, PR          string
	Project, ReposDir string
	Host              iface.CodeHost
	Repo              iface.Repo
	Store             iface.Store
	Stdout, Stderr    io.Writer
}

// findingsGhSeconds bounds each gh call. bash set no bound, so a hung gh hung findings; now the call
// fails as gh failing would, with a line on stderr saying it took too long.
const findingsGhSeconds = 60

// findingsGitSeconds bounds the read of the repo's origin.
const findingsGitSeconds = 10

// findingsShort is how many characters of the head's sha the first line prints.
const findingsShort = 7

// The PR's URL prefix stackparents gives, and the part of its path before the number.
const (
	findingsURLHost = "https://github.com/"
	findingsURLPull = "/pull/"
)

// The not-checked lines: the PR's diff, and a stacked parent's view or diff, that gh would not give.
const (
	findingsNoDiff     = " (a diff over 20,000 lines or 300 files is refused)"
	findingsParentView = " not read (gh pr view failed), so its new tests count as this PR's"
	findingsParentDiff = " not read (gh api compare failed), so its new tests count as this PR's"
)

// run is one findings run: its input, and the first error a write to Stdout met.
type run struct {
	in   Input
	werr error
}

// Run is findings over in, and its exit code with the line to die with, "" for none. It finds the repo
// as RepoDir does, checks the PR is a number, reads the repo's GitHub name from its origin and the
// PR's head, and prints `<owner/repo>#<pr> at <sha7>`, then the notes, the alerts and the FAIL-line
// check. A repo it cannot find, a PR that is no number, a repo with no GitHub origin and a PR whose
// head cannot be read die with exit 1, as bash did. So do a run's notes or alerts that are not JSON,
// and a PR body that cannot be read: bash exited 1 on each, after a Python traceback, where this says
// what it could not read. A check-runs read that fails prints no notes and goes on, as bash's process
// substitution did. A stdout that fails dies with exit 1.
func Run(in Input) (int, string) {
	r := &run{in: in}
	code, msg := r.findings()
	if msg == "" && r.werr != nil {
		return 1, "findings: cannot print: " + r.werr.Error()
	}
	return code, msg
}

// findings is Run's steps, in bash's order.
func (r *run) findings() (int, string) {
	src, err := base.RepoDir(r.in.Store, r.in.Project, r.in.ReposDir, r.in.Name)
	if err != nil {
		return 1, "findings: " + err.Error()
	}
	pr := r.in.PR
	if !findingsNumber(pr) {
		return 1, "findings: not a PR number: " + pr
	}
	var repo struct {
		Name string `json:"nameWithOwner"`
	}
	if out, ok := r.gh("repo", "view", r.origin(src), "--json", "nameWithOwner"); !ok || json.Unmarshal(out, &repo) != nil || repo.Name == "" {
		return 1, "no GitHub origin for " + src
	}
	full := repo.Name
	var head struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if out, ok := r.gh("api", "repos/"+full+"/pulls/"+pr); !ok || json.Unmarshal(out, &head) != nil || head.Head.SHA == "" {
		return 1, "cannot read " + full + "#" + pr
	}
	sha := head.Head.SHA
	short := []rune(sha)
	if len(short) > findingsShort {
		short = short[:findingsShort]
	}
	r.say(full + "#" + pr + " at " + string(short))
	if msg := r.notes(full, sha); msg != "" {
		return 1, msg
	}
	if msg := r.alerts(full); msg != "" {
		return 1, msg
	}
	return r.failLines(full, sha)
}

// findingsNumber is bash's =~ ^[0-9]+$: one ASCII digit or more, and nothing else.
func findingsNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// origin is `git -C <src> remote get-url origin`'s stdout, its trailing line breaks cut as $(...)
// cuts them, with git's stderr passed on. A git that fails leaves what it printed, which is nothing,
// so gh repo view is asked about "" and fails, as bash's was.
func (r *run) origin(src string) string {
	got, err := r.in.Repo.Run(iface.GitCall{Dir: src, Bound: findingsGitSeconds * time.Second, Args: []string{"remote", "get-url", "origin"}})
	if err != nil {
		r.warn(err.Error())
		return ""
	}
	r.relay([]byte(got.Stderr))
	return strings.TrimRight(got.Stdout, "\n")
}

// gh runs gh with args under findingsGhSeconds, passes its stderr on, and gives its stdout and
// whether it exited 0. A gh that could not start, or that the bound cut short, says so on stderr.
func (r *run) gh(args ...string) ([]byte, bool) {
	res := r.ghQuiet(args...)
	r.relay(res.Stderr)
	switch {
	case res.NoStart != nil:
		r.warn("swarm: findings: gh did not start: " + res.NoStart.Error())
	case res.CutShort:
		r.warn("swarm: findings: gh " + strings.Join(args[:min(len(args), 2)], " ") + " took over " + strconv.Itoa(findingsGhSeconds) + "s")
	}
	return res.Stdout, res.Exit == 0
}

// ghQuiet runs gh with args under findingsGhSeconds and gives what it did, passing nothing on.
func (r *run) ghQuiet(args ...string) iface.GhResult {
	ctx, cancel := context.WithTimeout(context.Background(), findingsGhSeconds*time.Second)
	defer cancel()
	return r.in.Host.Run(ctx, args...)
}

// notes prints `  check <name> (<conclusion>): <level> <path>:<line> <first message line>` for each
// note of each check run on sha whose annotations_count is not zero, in GitHub's order, or gives the
// line to die with when a run's notes cannot be read. A check-runs list that cannot be read, or that
// is not JSON, prints nothing; one whose runs stop making sense prints the runs before.
func (r *run) notes(full, sha string) string {
	type checkRun struct{ id, label string }
	var runs []checkRun
	if out, ok := r.gh("api", "repos/"+full+"/commits/"+sha+"/check-runs?per_page=100"); ok {
		var list struct {
			Runs []any `json:"check_runs"`
		}
		_ = findingsDecode(out, &list)
		for _, v := range list.Runs {
			c, ok := v.(map[string]any)
			output, okOut := c["output"].(map[string]any)
			if !ok || !okOut {
				break
			}
			if !findingsTruthy(output["annotations_count"]) {
				continue
			}
			id, okID := c["id"]
			name, okName := c["name"]
			if !okID || !okName {
				break
			}
			// bash read each run as an id and the rest of a tab-separated line, and skipped an empty id.
			if s := findingsStr(id); s != "" {
				runs = append(runs, checkRun{s, findingsStr(name) + " (" + findingsStr(c["conclusion"]) + ")"})
			}
		}
	}
	for _, c := range runs {
		out, ok := r.gh("api", "repos/"+full+"/check-runs/"+c.id+"/annotations?per_page=100")
		var notes []any
		if !ok || findingsDecode(out, &notes) != nil {
			return "findings: cannot read the notes of check run " + c.id + " on " + full
		}
		for _, v := range notes {
			a, ok := v.(map[string]any)
			msg, okMsg := findingsFirstLine(a["message"])
			if !ok || !okMsg {
				return "findings: cannot read the notes of check run " + c.id + " on " + full
			}
			r.say("  check " + c.label + ": " + findingsStr(a["annotation_level"]) + " " + findingsStr(a["path"]) + ":" +
				findingsStr(a["start_line"]) + " " + msg)
		}
	}
	return ""
}

// alerts prints `  alert #<number> <severity> <rule> <path>:<line> <first message line>` for each open
// code-scanning alert on the PR's merge ref, its severity the rule's security severity or else its
// severity, or `  code scanning: not available on <full>` when gh cannot read them. gh's stderr is
// dropped, as bash's 2>/dev/null dropped it. Alerts that are not JSON give the line to die with.
func (r *run) alerts(full string) string {
	res := r.ghQuiet("api", "repos/"+full+"/code-scanning/alerts?ref=refs/pull/"+r.in.PR+"/merge&state=open&per_page=100")
	if res.Exit != 0 {
		r.say("  code scanning: not available on " + full)
		return ""
	}
	bad := "findings: cannot read the code-scanning alerts on " + full
	var list []any
	if findingsDecode(res.Stdout, &list) != nil {
		return bad
	}
	for _, v := range list {
		a, _ := v.(map[string]any)
		number, okNum := a["number"]
		rule, okRule := a["rule"].(map[string]any)
		inst, okInst := a["most_recent_instance"].(map[string]any)
		loc, okLoc := inst["location"].(map[string]any)
		text, okText := inst["message"].(map[string]any)
		if !okNum || !okRule || !okInst || !okLoc || !okText {
			return bad
		}
		t, okT := text["text"].(string)
		if !okT {
			return bad
		}
		msg, _ := findingsFirstLine(t)
		sev := rule["security_severity_level"]
		if !findingsTruthy(sev) {
			sev = rule["severity"]
		}
		r.say("  alert #" + findingsStr(number) + " " + findingsStr(sev) + " " + findingsStr(rule["id"]) + " " +
			findingsStr(loc["path"]) + ":" + findingsStr(loc["start_line"]) + " " + msg)
	}
	return ""
}

// failLines reads the PR's body and diff, and each stacked parent's diff, and prints
// faillines.Unchecked's lines. A diff gh refuses prints a line saying the FAIL lines were not checked,
// and exits 0: the notes above still stand. A stacked parent gh cannot read prints a line saying its
// tests count as this PR's. Each parent's diff is read from its base to the merge base of its head
// and this PR's head sha: the newest parent commit this PR holds, since the parent may have moved on.
func (r *run) failLines(full, sha string) (int, string) {
	pr := r.in.PR
	where := full + "#" + pr
	view, ok := r.gh("pr", "view", pr, "--repo", full, "--json", "body,url")
	if !ok {
		return 1, "findings: cannot read the body of " + where
	}
	diff, ok := r.gh("pr", "diff", pr, "--repo", full)
	if !ok {
		r.say("  FAIL lines: not checked, gh pr diff failed on " + where + findingsNoDiff)
		return 0, ""
	}
	var body struct {
		Body string `json:"body"`
		URL  string `json:"url"`
	}
	if json.Unmarshal(view, &body) != nil {
		return 1, "findings: cannot read the stacked parents of " + where
	}
	var parents strings.Builder
	for _, url := range stackparents.Parents(body.Body, body.URL) {
		if d, line := r.parentDiff(url, sha); line != "" {
			r.say("  FAIL lines: stacked parent " + url + line)
		} else {
			parents.WriteString(d + "\n")
		}
	}
	for _, line := range faillines.Unchecked(faillines.PR{Diff: string(diff), Parents: parents.String(), Body: body.Body, URL: body.URL}) {
		r.say(line)
	}
	return 0, ""
}

// parentDiff is the diff of the stacked parent at url from its base to the merge base of its head and
// sha, its trailing line breaks cut, or the end of the line saying which read failed.
func (r *run) parentDiff(url, sha string) (string, string) {
	repo := strings.TrimPrefix(url, findingsURLHost)
	if i := strings.LastIndex(repo, findingsURLPull); i >= 0 {
		repo = repo[:i]
	}
	repo = "repos/" + repo
	pv, ok := r.gh("pr", "view", url, "--json", "baseRefName,headRefOid", "--jq", `.baseRefName + " " + .headRefOid`)
	if !ok {
		return "", findingsParentView
	}
	// bash's ${pv%% *} and ${pv#* }: the base before the first space, the head after it, both the
	// whole line when it has none.
	line := findingsTrim(pv)
	baseRef, headRef, found := strings.Cut(line, " ")
	if !found {
		baseRef, headRef = line, line
	}
	mb, ok := r.gh("api", "--jq", ".merge_base_commit.sha", repo+"/compare/"+headRef+"..."+sha)
	if !ok {
		return "", findingsParentDiff
	}
	d, ok := r.gh("api", "-H", "Accept: application/vnd.github.diff", repo+"/compare/"+baseRef+"..."+findingsTrim(mb))
	if !ok {
		return "", findingsParentDiff
	}
	return findingsTrim(d), ""
}

// findingsTrim is out with its trailing line breaks cut, as $(...) cuts them.
func findingsTrim(out []byte) string { return strings.TrimRight(string(out), "\n") }

// say prints line and a LF on Stdout at once, so it keeps its place beside gh's stderr, and keeps the
// first error a write meets.
func (r *run) say(line string) {
	if _, err := io.WriteString(r.in.Stdout, line+"\n"); err != nil && r.werr == nil {
		r.werr = err
	}
}

// relay passes what gh or git wrote on stderr on, as it was.
func (r *run) relay(b []byte) {
	// A stderr that fails loses the note, not the run, as bash's did.
	_, _ = r.in.Stderr.Write(b)
}

// warn prints line and a LF on Stderr.
func (r *run) warn(line string) { r.relay([]byte(line + "\n")) }

// findingsDecode reads gh's JSON into v, keeping each number as GitHub wrote it, so it prints as
// Python printed the value json.load gave.
func findingsDecode(out []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(out))
	d.UseNumber()
	return d.Decode(v)
}

// findingsStr is Python's str() of a scalar json.load gives: None for null, True or False, the string
// itself, and a number as GitHub wrote it, which is Python's form for a whole number. A list or an
// object prints as JSON, where Python printed its repr.
func findingsStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	case json.Number:
		return x.String()
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// findingsTruthy is Python's truth of a value json.load gives: null, false, a zero, "" and an empty
// list or object are false.
func findingsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// findingsFirstLine is the first line of a note's message, as `(message or "").splitlines() or [""]`
// gives it: "" for a message that is false or has no line, and whether the message is one Python could
// split (false, or a string).
func findingsFirstLine(v any) (string, bool) {
	if !findingsTruthy(v) {
		return "", true
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	if lines := faillines.Splitlines(s); len(lines) > 0 {
		return lines[0], true
	}
	return "", true
}
