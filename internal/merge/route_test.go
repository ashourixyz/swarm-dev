package merge

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// routeRecordFrom names the repo root whose bin/lib/merge.sh TestRouteRecord records routeRecordFile from.
var routeRecordFrom = flag.String("merge-route-record", "", "record "+routeRecordFile+" from this repo root's bin/lib/merge.sh")

const routeRecordFile = "testdata/route/recorded.json"

// The tests' PR, its head, a reviewed head that is not it, and the claim's start and pid.
const (
	routeTestURL   = "https://github.com/o/r/pull/7"
	routeTestHead  = "1111111111111111111111111111111111111111"
	routeTestWant  = "2222222222222222222222222222222222222222"
	routeTestSince = 1765000000
	routeTestPid   = 4242
)

// routeTestView is gh pr view's answer for an open PR on story/x with two files.
const routeTestView = `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":2,"headRefName":"story/x"}`

// routeCase is one run of merge_pr's front: its arguments, each stub's answer and the board's files
// (paths under the board, or under the project when atRoot).
type routeCase struct {
	name          string
	args          []string
	caller        string
	callerFails   bool
	view          string // "" for routeTestView
	viewFails     bool
	merges        []string
	carried       bool
	mergesWhy     string // MergesOnly's why, printed on stdout with exit 1
	mergesStop    string // MergesOnly's error, a die line on stderr
	mergesStopped bool
	board         map[string]string
	atRoot        bool // the board is the project root
	outside       bool // the board is not in the project's repo
	origin        string
	originFails   bool
	files         string
	filesFails    bool
	lead          string
	leadCode      int
	unlistable    string // a board folder that cannot be listed
}

// routeRow is what one run did: stdout, stderr and exit code, its events.tsv lines and its stubs' calls,
// the run's root written ROOT.
type routeRow struct {
	Name   string
	Out    string
	Err    string
	Code   int
	Events []string
	Calls  []string
}

func routeStory(status, prs, epic string) string {
	return "---\nstatus: " + status + "\nprs: " + prs + "\nepic: " + epic + "\n---\n# x\n"
}

func routeCases() []routeCase {
	review := map[string]string{"stories/x.md": routeStory("review", routeTestURL, "grp")}
	board := func(c routeCase) routeCase { c.args = append([]string{RouteBoard}, c.args...); return c }
	release := func(c routeCase) routeCase { c.args = append([]string{RouteRelease}, c.args...); return c }
	lead := func(c routeCase) routeCase { c.args = append([]string{LeadFlag}, c.args...); return c }
	u := []string{routeTestURL}
	return []routeCase{
		{name: "no arguments"},
		{name: "two URLs", args: []string{routeTestURL, routeTestURL}},
		{name: "a flag alone", args: []string{RouteBoard}},
		{name: "upgrade on the story route", args: []string{routeUpgrade, routeTestURL}},
		{name: "upgrade with board", args: []string{RouteBoard, routeUpgrade, routeTestURL}},
		{name: "upgrade with lead", args: []string{LeadFlag, routeUpgrade, routeTestURL}},
		{name: "an unknown flag", args: []string{"--bogus", routeTestURL}},
		{name: "head with no URL", args: []string{routeHead, routeTestWant}},
		{name: "board and lead", args: []string{RouteBoard, LeadFlag, routeTestURL}},
		{name: "lead and release", args: []string{LeadFlag, RouteRelease, routeTestURL}},
		{name: "board and release", args: []string{RouteBoard, RouteRelease, routeTestURL}},
		{name: "release and board", args: []string{RouteRelease, RouteBoard, routeTestURL}},
		{name: "all three", args: []string{RouteBoard, LeadFlag, RouteRelease, routeTestURL}},
		{name: "a clash with no URL", args: []string{RouteBoard, LeadFlag}},
		{name: "board twice", args: []string{RouteBoard, RouteBoard, routeTestURL}, origin: "o/r", files: "board/stories/x.md"},
		{name: "a bad URL", args: []string{"https://github.com/o/r/pulls/7"}},
		{name: "a URL with a path after", args: []string{routeTestURL + "/files"}},
		{name: "a short head", args: []string{routeHead, "abc1234", routeTestURL}},
		{name: "an upper-case head", args: []string{routeHead, strings.ToUpper("abcdef") + routeTestWant[6:], routeTestURL}},
		{name: "an empty head", args: []string{routeHead, "", routeTestURL}, board: review},
		{name: "a refused pane", args: u, caller: "pane 3 is one this project started"},
		{name: "a caller that fails", args: u, callerFails: true},
		{name: "a closed PR", args: u, view: `{"state":"CLOSED","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":1}`},
		{name: "a merged PR", args: u, view: `{"state":"MERGED","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":1,"headRefName":"x"}`},
		{name: "a read missing the head", args: u, view: `{"state":"OPEN","baseRefName":"main","changedFiles":1,"headRefName":"x"}`},
		{name: "a read missing the count", args: u, view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main"}`},
		{name: "an empty head SHA", args: u, view: `{"state":"OPEN","headRefOid":"","baseRefName":"main","changedFiles":1}`},
		{name: "a base that is no branch", args: u, view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"a b","changedFiles":1}`},
		{name: "a count that is text", args: u, view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":"2"}`},
		{name: "a count below zero", args: u, view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":-1}`},
		{name: "a float count, a null branch", args: u, board: review,
			view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":3.9,"headRefName":null}`},
		{name: "a branch with spaces", args: u, board: review,
			view: `{"state":"OPEN","headRefOid":"` + routeTestHead + `","baseRefName":"main","changedFiles":true,"headRefName":"a  b "}`},
		{name: "a list for the read", args: u, view: `[]`},
		{name: "a read that is not JSON", args: u, view: `{"state":`},
		{name: "a gh that fails", args: u, viewFails: true},
		{name: "a gh that fails with JSON", args: u, view: routeTestView, viewFails: true},
		{name: "the reviewed head", args: []string{routeHead, routeTestHead, routeTestURL}, board: review},
		{name: "a carried pin", args: []string{routeHead, routeTestWant, routeTestURL}, board: review, carried: true},
		{name: "an accepted pin", args: []string{routeHead, routeTestWant, routeTestURL}, board: review,
			merges: []string{"3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444"}},
		{name: "an accepted pin with no merges", args: []string{routeHead, routeTestWant, routeTestURL}, board: review},
		{name: "a refused pin", args: []string{routeHead, routeTestWant, routeTestURL}, board: review,
			mergesWhy: "3333333 is \x1b[31mnot\x07 a merge\x7f of the base"},
		{name: "a refused pin, two lines", args: []string{routeHead, routeTestWant, routeTestURL}, mergesWhy: "first\nsecond line"},
		{name: "a pin whose merges cannot be read", args: []string{routeHead, routeTestWant, routeTestURL},
			mergesStop: "base-merges: git cannot fetch the head", mergesStopped: true},
		{name: "a pin whose read says nothing", args: []string{routeHead, routeTestWant, routeTestURL}, mergesStopped: true},
		{name: "a story in review", args: u, board: review},
		{name: "a story in review with no epic", args: u, board: map[string]string{"stories/x.md": "status: review\nprs: " + routeTestURL + "\n"}},
		{name: "an epic in review", args: u, board: map[string]string{
			"stories/a.md": routeStory("ready", "https://github.com/o/r/pull/8", "e"), "epics/e.md": routeStory("review", routeTestURL, "")}},
		{name: "an item not in review", args: u, board: map[string]string{
			"stories/a.md": routeStory("ready", routeTestURL, "e"), "epics/e.md": routeStory("active", routeTestURL, "")}},
		{name: "the second item in review", args: u, board: map[string]string{
			"stories/a.md": routeStory("building", routeTestURL, "e"), "stories/b.md": routeStory("review", "x "+routeTestURL+" y", "f")}},
		{name: "none lists it", args: u, board: map[string]string{
			"stories/a.md": routeStory("review", routeTestURL+"0", "e"), "stories/b.md": routeStory("review", "["+routeTestURL+"]", "e"),
			"stories/README.md": routeStory("review", routeTestURL, "e")}},
		{name: "no board items", args: u},
		board(routeCase{name: "board: not in the repo", args: u, outside: true}),
		board(routeCase{name: "board: an origin that fails saying why", args: u, originFails: true, origin: "gh repo view failed (x)\n"}),
		board(routeCase{name: "board: an origin that fails saying nothing", args: u, originFails: true}),
		board(routeCase{name: "board: another repo", args: u, origin: "o/other"}),
		board(routeCase{name: "board: the repo in another case", args: []string{"https://github.com/O/R/pull/7"}, origin: "o/r",
			files: "board/stories/x.md"}),
		board(routeCase{name: "board: the files not listed", args: u, origin: "o/r", files: "gh failed\n", filesFails: true}),
		board(routeCase{name: "board: a file outside", args: u, origin: "o/r", files: "board/stories/x.md\nbin/swarm.sh\nboard/x"}),
		board(routeCase{name: "board: no files", args: u, origin: "o/r"}),
		board(routeCase{name: "board: every file on the board", args: u, origin: "o/r", files: "board/stories/x.md\nboard/epics/y.md\n"}),
		board(routeCase{name: "board at the root: a file outside", args: u, atRoot: true, origin: "o/r", files: "stories/x.md\nBoard.base.py"}),
		board(routeCase{name: "board at the root: its paths", args: u, atRoot: true, origin: "o/r",
			files: "stories/x.md\nepics/y.md\nhld/z.md\nBoard.base\n.obsidian/a\nretros/v1.0.0.md"}),
		board(routeCase{name: "board at the root: a retro script", args: u, atRoot: true, origin: "o/r", files: "retros/x.sh"}),
		release(routeCase{name: "release: an origin that fails saying nothing", args: u, originFails: true}),
		release(routeCase{name: "release: another repo", args: u, origin: "o/other"}),
		release(routeCase{name: "release: the files not listed", args: u, origin: "o/r", filesFails: true}),
		release(routeCase{name: "release: another file", args: u, origin: "o/r", files: ".claude-plugin/plugin.json\nREADME.md"}),
		release(routeCase{name: "release: no files", args: u, origin: "o/r"}),
		release(routeCase{name: "release: the manifest alone", args: u, origin: "o/r", files: ".claude-plugin/plugin.json"}),
		release(routeCase{name: "release: upgrade", args: []string{routeUpgrade, routeTestURL}, origin: "o/r", files: ".claude-plugin/plugin.json"}),
		release(routeCase{name: "release: the board not in the repo", args: u, outside: true, origin: "o/r", files: ".claude-plugin/plugin.json"}),
		lead(routeCase{name: "lead: stories cannot be listed", args: u, board: review, unlistable: "stories"}),
		lead(routeCase{name: "lead: epics cannot be listed", args: u, board: map[string]string{"epics/e.md": "x"}, unlistable: "epics"}),
		lead(routeCase{name: "lead: a refusal with its prefix", args: u,
			lead: "--lead: story x lists " + routeTestURL + " on its prs: line, so it merges as that item's\n", leadCode: 3}),
		lead(routeCase{name: "lead: a refusal with no prefix", args: u, lead: "swarm: _lead-pr: cannot read stories/x.md\n", leadCode: 1}),
		lead(routeCase{name: "lead: a refusal of two lines", args: u, lead: "first\nswarm: last\n\n", leadCode: 2}),
		lead(routeCase{name: "lead: an empty failure", args: u, leadCode: 1}),
		lead(routeCase{name: "lead: a taken PR", args: u, lead: LeadRecord(routeTestURL) + "\n"}),
		lead(routeCase{name: "lead: a taken PR on no branch", args: u, view: `{"state":"OPEN","headRefOid":"` + routeTestHead +
			`","baseRefName":"main","changedFiles":0,"headRefName":""}`, lead: LeadRecord(routeTestURL)}),
	}
}

// routeRig is one case's project, under root.
type routeRig struct {
	t                   *testing.T
	c                   routeCase
	root, project, home string
	calls               []string
	out                 strings.Builder
	events              []string
}

func newRouteRig(t *testing.T, c routeCase) *routeRig {
	t.Helper()
	r := &routeRig{t: t, c: c, root: t.TempDir()}
	r.project = r.root + "/project"
	r.home = r.project + "/board"
	if c.atRoot {
		r.home = r.project
	}
	for _, dir := range []string{routeStories, routeEpics} {
		r.ok(os.MkdirAll(r.home+"/"+dir, 0o755))
	}
	for name, text := range c.board {
		r.ok(os.WriteFile(r.home+"/"+name, []byte(text), 0o644))
	}
	return r
}

func (r *routeRig) ok(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *routeRig) view() string {
	if r.c.view == "" {
		return routeTestView
	}
	return r.c.view
}

func routeExit(fails bool) string {
	if fails {
		return "1"
	}
	return "0"
}

// routeDriver runs merge_pr's front from the tree at $1's bin/lib/merge.sh, its helpers stubbed:
// costs_note, the step after the front, prints where it ended and exits.
const routeDriver = `set -euo pipefail
src="$1"; export ROOT="$2"; PROJECT_DIR="$3"; BOARD="$4"; BOARD_IN_REPO="$5"; shift 5
export LC_ALL=C
CFG_merge=human; CALL_LINE="merge $*"
cut_fn() { sed -n "/^$1() {/,/^}/p" "${src}/bin/lib/$2"; }
for fn in merge_pr merge_claim merge_release lead_pr short_shas board_paths on_board_paths; do eval "$(cut_fn "${fn}" merge.sh)"; done
eval "$(cut_fn board board.sh)"
eval "$(grep -E '^merge_fail\(\) ' "${src}/bin/lib/merge.sh")"
eval "$(grep -E '^(json|board_rel)\(\) ' "${src}/bin/swarm.sh")"
eval "$(grep -E '^MERGE_(SINCE|CLAIM_REPO|CLAIM_N|LEFT)=' "${src}/bin/lib/merge.sh")"
log() { printf '%s\n' "$*" >> "${ROOT}/calls"; }
die() { echo "swarm: $*" >&2; exit 1; }
record_event() { local IFS=$'\t'; printf '%s\n' "$*" >> "${ROOT}/events"; }
fm() { sed -n "s/^$2: *//p" "$1" | head -1; }
merge_caller() { log "caller $*"; printf '%s' "${CALLER_OUT}"; return "${CALLER_EXIT}"; }
gh() { log "gh $*"; printf '%s' "${VIEW_OUT}"; return "${VIEW_EXIT}"; }
base_merges_only() { log "base_merges_only $*"; printf '%s' "${BMO_OUT}"; printf '%s' "${BMO_ERR}" >&2; return "${BMO_EXIT}"; }
origin_repo() { log origin_repo; printf '%s' "${ORIGIN_OUT}"; return "${ORIGIN_EXIT}"; }
ci_gate() { log "ci_gate $*"; printf '%s' "${FILES_OUT}"; return "${FILES_EXIT}"; }
binary_run() {
  case "$1" in
    _merge-waiter) [[ "$2" != claim ]] || echo "claimed ${SINCE}" ;;
    _lead-pr) log "_lead-pr $2 $3"; printf '%s' "${LEAD_OUT}"; return "${LEAD_EXIT}" ;;
    *) echo "unexpected binary_run $*" >&2; return 99 ;;
  esac
}
release_check() { :; }
merge_hold() { echo "unexpected merge_hold" >&2; exit 99; }
costs_note() {
  printf 'end %s %s %s %s %s %s %s\n' "${MERGE_TARGET}" "${grp:-}" "${MERGE_SINCE}" "${head}" "${base}" "${changed}" "${headref}"
  printf 'files %s\n' "${files}"
  exit 0
}
merge_pr "$@"
`

// bash runs the case through merge_pr's front in the tree at src.
func (r *routeRig) bash(src string) routeRow {
	r.t.Helper()
	bmoOut, bmoErr, bmoExit := "", "", "0"
	switch {
	case r.c.mergesStopped:
		bmoErr, bmoExit = routeDie+r.c.mergesStop+"\n", "1"
	case r.c.mergesWhy != "":
		bmoOut, bmoExit = r.c.mergesWhy+"\n", "1"
	case r.c.carried:
		bmoOut = "carried\n"
	default:
		bmoOut = strings.Join(r.c.merges, " ") + "\n"
	}
	inRepo := "1"
	if r.c.outside {
		inRepo = "0"
	}
	if r.c.unlistable != "" {
		dir := r.home + "/" + r.c.unlistable
		r.ok(os.Chmod(dir, 0))
		defer func() { r.ok(os.Chmod(dir, 0o755)) }()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", append([]string{"-c", routeDriver, "route", src, r.root, r.project, r.home, inRepo}, r.c.args...)...)
	cmd.Env = append(os.Environ(), "SINCE="+strconv.Itoa(routeTestSince),
		"CALLER_OUT="+r.c.caller, "CALLER_EXIT="+routeExit(r.c.callerFails),
		"VIEW_OUT="+r.view(), "VIEW_EXIT="+routeExit(r.c.viewFails),
		"BMO_OUT="+bmoOut, "BMO_ERR="+bmoErr, "BMO_EXIT="+bmoExit,
		"ORIGIN_OUT="+r.c.origin, "ORIGIN_EXIT="+routeExit(r.c.originFails),
		"FILES_OUT="+r.c.files, "FILES_EXIT="+routeExit(r.c.filesFails),
		"LEAD_OUT="+r.c.lead, "LEAD_EXIT="+strconv.Itoa(r.c.leadCode))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		r.t.Fatal(err)
	}
	said := stderr.String()
	if i := strings.LastIndex(said, "swarm: merge: "); i > 0 && strings.Contains(said[:i], "Traceback ") {
		said = said[i:] // python's traceback for a read it cannot format, which the Go has no line for
	}
	return r.row(stdout.String(), said, cmd.ProcessState.ExitCode(), r.lines("events"), r.lines("calls"))
}

func (r *routeRig) lines(name string) []string {
	data, err := os.ReadFile(r.root + "/" + name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	r.ok(err)
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// row is a run's row, the run's root written ROOT.
func (r *routeRig) row(out, errs string, code int, events, calls []string) routeRow {
	cut := func(s string) string { return strings.ReplaceAll(s, r.root, "ROOT") }
	row := routeRow{Name: r.c.name, Out: cut(out), Err: cut(errs), Code: code}
	for _, e := range events {
		row.Events = append(row.Events, cut(e))
	}
	for _, c := range calls {
		row.Calls = append(row.Calls, cut(c))
	}
	return row
}

func (r *routeRig) log(line string) { r.calls = append(r.calls, line) }

// deps are the case's answers as RouteDeps, over the rig's board.
func (r *routeRig) deps() RouteDeps {
	c := r.c
	return RouteDeps{
		Caller: func(url, only string) (string, bool) {
			r.log("caller " + url + " " + only)
			return c.caller, !c.callerFails
		},
		Waiter: Waiter{Store: store.Files{}, Now: func() time.Time { return time.Unix(routeTestSince, 0) }, Pause: func(time.Duration) {},
			Dir: r.root + "/waiters", Limit: WaitLimit},
		Pid:     routeTestPid,
		Command: "merge " + strings.Join(c.args, " "),
		Gh: func(args ...string) ([]byte, bool) {
			r.log("gh " + strings.Join(args, " "))
			return []byte(r.view()), !c.viewFails
		},
		MergesOnly: func(repo, n, reviewed, head, base string) ([]string, bool, string, error) {
			r.log("base_merges_only " + strings.Join([]string{repo, n, reviewed, head, base}, " "))
			if c.mergesStopped {
				return nil, false, "", errors.New(c.mergesStop)
			}
			return c.merges, c.carried, c.mergesWhy, nil
		},
		Say:         func(line string) { r.out.WriteString(line + "\n") },
		Record:      func(fields ...string) { r.events = append(r.events, strings.Join(fields, "\t")) },
		Board:       r.home,
		Project:     r.project,
		BoardInRepo: !c.outside,
		BoardPaths:  routeTestPaths(routeRel(r.home, r.project)),
		List: func(dir string) []string {
			got, err := filepath.Glob(r.home + "/" + dir + "/*.md")
			r.ok(err)
			var items []string
			for _, p := range got {
				if filepath.Base(p) != "README.md" {
					items = append(items, p)
				}
			}
			return items
		},
		Field: func(file, key string) string {
			data, err := os.ReadFile(file)
			r.ok(err)
			for line := range strings.Lines(string(data)) {
				if v, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), key+":"); ok {
					return strings.TrimLeft(v, " ")
				}
			}
			return ""
		},
		CanList: func(dir string) bool { return c.unlistable == "" || dir != r.home+"/"+c.unlistable },
		LeadPR: func(url, headRef string) (string, int) {
			r.log("_lead-pr " + url + " " + headRef)
			return c.lead, c.leadCode
		},
		Origin: func() (string, bool) { r.log("origin_repo"); return c.origin, !c.originFails },
		Files: func(repo, n, changed string) (string, bool) {
			r.log("ci_gate files " + repo + " " + n + " " + changed)
			return c.files, !c.filesFails
		},
	}
}

// routeTestPaths is board_paths for a board in the repo at rel.
func routeTestPaths(rel string) []string {
	return []string{rel + "stories/", rel + "epics/", rel + "hld/", rel + "Board.base", rel + ".obsidian/", rel + "retros/*.md"}
}

// golang runs the case through the Go, in merge_pr's order: the parse, RouteStart, then RouteItem, and
// a refusal at any of them as merge_fail gives it.
func (r *routeRig) golang() routeRow {
	d := r.deps()
	fail := func(target, why string) routeRow {
		r.events = append(r.events, "merge\t"+target+"\t"+why)
		return r.row(r.out.String(), "swarm: merge: "+why+"\n", 1, r.events, r.calls)
	}
	a, target, why := RouteParse(r.c.args)
	if why != "" {
		return fail(target, why)
	}
	s := RouteStart(d, a)
	if s.Why != "" {
		return fail(target, s.Why)
	}
	f := RouteItem(d, a, s.PR)
	if f.Why != "" {
		return fail(f.Target, f.Why)
	}
	r.out.WriteString(strings.Join([]string{"end", f.Target, f.Epic, s.Since, s.PR.Head, s.PR.Base, s.PR.Changed, s.PR.HeadRef}, " ") + "\n")
	r.out.WriteString("files " + f.Files + "\n")
	return r.row(r.out.String(), "", 0, r.events, r.calls)
}

func TestRouteRecord(t *testing.T) {
	if *routeRecordFrom == "" {
		t.Skip("set -merge-route-record <repo root> to record " + routeRecordFile)
	}
	var rows []routeRow
	for _, c := range routeCases() {
		rows = append(rows, newRouteRig(t, c).bash(*routeRecordFrom))
	}
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(rows); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(routeRecordFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(routeRecordFile, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRouteAsBash runs each case through the Go, and wants what the bash did on it: stdout, stderr,
// the exit code, the events.tsv lines and the calls, in order.
func TestRouteAsBash(t *testing.T) {
	data, err := os.ReadFile(routeRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rows []routeRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	want := map[string]routeRow{}
	for _, row := range rows {
		want[row.Name] = row
	}
	for _, c := range routeCases() {
		t.Run(c.name, func(t *testing.T) {
			w, ok := want[c.name]
			if !ok {
				t.Fatalf("no recorded row for %q: record again with -merge-route-record", c.name)
			}
			got := newRouteRig(t, c).golang()
			gotJSON, _ := json.MarshalIndent(got, "", " ")
			wantJSON, _ := json.MarshalIndent(w, "", " ")
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("got\n%s\nwant\n%s", gotJSON, wantJSON)
			}
		})
	}
	if len(want) != len(routeCases()) {
		t.Errorf("%s has %d rows for %d cases: record again", routeRecordFile, len(want), len(routeCases()))
	}
}

// If --asked-file's path is not handed on, or --head beside it is lost, red. These cases are Go's own:
// merge_pr had no --asked-file, so recorded.json has no row for them.
func TestRouteParseAsked(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		asked, want string
	}{
		{[]string{routeAsked, "f", routeTestURL}, "f", ""},
		{[]string{routeAsked, AskedStdin, routeTestURL}, AskedStdin, ""},
		{[]string{routeAsked, "f", routeHead, routeTestWant, routeTestURL}, "f", routeTestWant},
		{[]string{routeHead, routeTestWant, routeAsked, "f", routeTestURL}, "f", routeTestWant},
		{[]string{routeTestURL}, "", ""},
	} {
		a, target, why := RouteParse(tc.args)
		if why != "" || target != routeTestURL || a.URL != routeTestURL || a.Only != "" || a.Asked != tc.asked || a.Want != tc.want {
			t.Errorf("RouteParse(%q) = %+v, %q, %q; want path %q, head %q and no refusal", tc.args, a, target, why, tc.asked, tc.want)
		}
	}
}

// If --asked-file goes with a route flag, an empty path passes, or the refusal comes after a read of the
// PR, its row goes red.
func TestRouteParseAskedRefused(t *testing.T) {
	type row struct {
		args []string
		want string
	}
	rows := []row{
		{[]string{routeAsked, "", routeTestURL}, "--asked-file takes a file, or - for stdin"},
		{[]string{routeAsked, routeTestURL}, routeUsage},
		{[]string{routeAsked, "f", routeUpgrade, routeTestURL}, routeUsage},
	}
	for _, flag := range []string{RouteBoard, LeadFlag, RouteRelease} {
		want := "--asked-file does not go with " + flag
		rows = append(rows, row{[]string{routeAsked, "f", flag, routeTestURL}, want}, row{[]string{flag, routeAsked, "f", routeTestURL}, want},
			row{[]string{flag, routeAsked, "", routeTestURL}, want})
	}
	for _, r := range rows {
		got := newRouteRig(t, routeCase{args: r.args}).golang()
		if got.Err != "swarm: merge: "+r.want+"\n" || got.Code != 1 || len(got.Calls) != 0 {
			t.Errorf("%q: exit %d, stderr %q, calls %q; want 1, %q and no call", r.args, got.Code, got.Err, got.Calls, r.want)
		}
	}
	if want := "usage: swarm.sh merge [--board|--lead|--release [--upgrade]|--asked-file <file>] [--head <sha>] <pr-url>"; routeUsage != want {
		t.Errorf("the usage line is %q, want %q", routeUsage, want)
	}
}

// If an --asked-file run still refuses a PR no item lists, does not say it is Unlisted, or puts its lines
// under anything but the URL, a row goes red. So does one that takes an item that lists the PR but is not
// in review for no item, or a plain run that goes on with an unlisted PR.
func TestRouteLookupAsked(t *testing.T) {
	const notReview = "a is ready, not review"
	for _, tc := range []struct {
		name  string
		asked string
		board map[string]string
		want  RouteFound
	}{
		{"no item lists it", "f", nil, RouteFound{Target: routeTestURL, Unlisted: true}},
		{"only another PR listed", "f", map[string]string{"stories/a.md": routeStory("review", routeTestURL+"0", "e")},
			RouteFound{Target: routeTestURL, Unlisted: true}},
		{"a story in ready lists it", "f", map[string]string{"stories/a.md": routeStory("ready", routeTestURL, "e")},
			RouteFound{Target: "a", Why: notReview}},
		{"an epic in active lists it", "f", map[string]string{"epics/a.md": routeStory("active", routeTestURL, "")},
			RouteFound{Target: "a", Why: "a is active, not review"}},
		{"a story in review lists it", "f", map[string]string{"stories/a.md": routeStory("review", routeTestURL, "e")},
			RouteFound{Target: "a", Epic: "e"}},
		{"a plain run, no item lists it", "", nil, RouteFound{Target: routeTestURL, Why: "no story or epic lists " + routeTestURL +
			" on its prs: line: run swarm.sh review <slug> " + routeTestURL + " first, or pass --board for a board-only PR"}},
		{"a plain run, a story in ready", "", map[string]string{"stories/a.md": routeStory("ready", routeTestURL, "e")},
			RouteFound{Target: "a", Why: notReview}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newRouteRig(t, routeCase{board: tc.board}).deps()
			if got := RouteItem(d, RouteArgs{URL: routeTestURL, Asked: tc.asked}, RoutePR{}); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// routeClaimRig is a story-route merge of routeTestURL over a fresh folder, its claims under dir.
func routeClaimRig(t *testing.T, c routeCase) (*routeRig, RouteDeps, RouteArgs) {
	t.Helper()
	r := newRouteRig(t, c)
	a, _, why := RouteParse([]string{routeTestURL})
	if why != "" {
		t.Fatal(why)
	}
	return r, r.deps(), a
}

func routeClaimFile(r *routeRig) string { return r.root + "/waiters/o/r/7" }

// If the claim's start is not handed on, the whole wait's limit has nothing to count from: red.
func TestRouteClaimHandsTheStartOn(t *testing.T) {
	r, d, a := routeClaimRig(t, routeCase{name: "claimed"})
	d.Command = ""
	s := RouteStart(d, a)
	if s.Why != "" || s.Since != strconv.Itoa(routeTestSince) || !s.Claimed {
		t.Fatalf("got %+v, want the claim's start %d, claimed, no refusal", s, routeTestSince)
	}
	data, err := os.ReadFile(routeClaimFile(r))
	if want := "4242 1765000000 merge\n"; err != nil || string(data) != want {
		t.Fatalf("claim file %q (%v), want %q", data, err, want)
	}
	if want := []string{"caller " + routeTestURL + " ", "gh pr view 7 --repo o/r --json " + routeViewFields}; strings.Join(r.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls %q, want %q", r.calls, want)
	}
	if r.out.Len() != 0 {
		t.Fatalf("said %q, want nothing", r.out.String())
	}
}

// If a held claim goes on, two merges of one PR run at once: red.
func TestRouteClaimHeldRefusesNamingTheHolder(t *testing.T) {
	r, d, a := routeClaimRig(t, routeCase{name: "held"})
	r.ok(os.MkdirAll(filepath.Dir(routeClaimFile(r)), 0o755))
	holder := os.Getpid() // a pid that runs
	r.ok(os.WriteFile(routeClaimFile(r), []byte(strconv.Itoa(holder)+" "+strconv.Itoa(routeTestSince-60)+" merge --head x "+routeTestURL+"\n"), 0o644))
	s := RouteStart(d, a)
	want := "another swarm.sh merge already waits on " + routeTestURL + " (pid " + strconv.Itoa(holder) +
		", swarm.sh merge --head x " + routeTestURL + ", since 2025-12-06T05:45:40Z): this run did nothing, and that one says how the merge ends"
	if s.Why != want || s.Claimed || s.Since != "-" {
		t.Fatalf("got %+v, want the refusal %q, no claim", s, want)
	}
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "caller ") {
		t.Fatalf("calls %q, want the caller check alone: no PR read", r.calls)
	}
}

// If a claim that cannot be made stops the merge, or claims anyway, a broken store blocks every merge
// or hands on a start never written: red.
func TestRouteClaimThatCannotBeMadeGoesOn(t *testing.T) {
	for _, tc := range []struct {
		name, url, answer string
	}{
		{"a store that fails", routeTestURL, "error swarm: _merge-waiter claim: mkdir ROOT/waiters: not a directory"},
		{"a number the binary refuses", "https://github.com/o/r/pull/0", "error " + routeClaimUsage + "0'"},
		{"a number past its limit", "https://github.com/o/r/pull/12345678901", "error " + routeClaimUsage + "12345678901'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, d, _ := routeClaimRig(t, routeCase{name: tc.name})
			r.ok(os.WriteFile(r.root+"/waiters", nil, 0o644)) // a file where the claims' folder goes
			a, _, why := RouteParse([]string{tc.url})
			if why != "" {
				t.Fatal(why)
			}
			s := RouteStart(d, a)
			if s.Why != "" || s.Claimed || s.Since != "-" {
				t.Fatalf("got %+v, want no refusal, no claim and no start", s)
			}
			want := "warning: could not claim " + tc.url + " for this merge (" + tc.answer +
				"), so a second merge of it is not stopped and this one's wait has no limit\n"
			if got := strings.ReplaceAll(r.out.String(), r.root, "ROOT"); got != want {
				t.Fatalf("said %q, want %q", got, want)
			}
			if len(r.calls) != 2 || !strings.HasPrefix(r.calls[1], "gh pr view ") {
				t.Fatalf("calls %q, want the caller check, then the PR read", r.calls)
			}
		})
	}
}

// If the claim comes before the caller check, a pane that may not merge holds the PR from the one that
// may: red.
func TestRouteClaimAfterTheCaller(t *testing.T) {
	for _, c := range []routeCase{{name: "refused", caller: "pane 3 is one this project started"}, {name: "failed", callerFails: true}} {
		t.Run(c.name, func(t *testing.T) {
			r, d, a := routeClaimRig(t, c)
			s := RouteStart(d, a)
			if s.Why == "" || s.Claimed {
				t.Fatalf("got %+v, want the caller's refusal and no claim", s)
			}
			if _, err := os.Stat(r.root + "/waiters"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the claims' folder is there (%v): a refused pane claimed", err)
			}
			if len(r.calls) != 1 {
				t.Fatalf("calls %q, want the caller check alone", r.calls)
			}
		})
	}
}

// routeTestSuperseded is a superseded: line as RouteDeps.Superseded gives it.
const routeTestSuperseded = "superseded: another lead took over at 2026-12-13T11:00:00Z, exit: end this session"

// routeSuperseded runs RouteStart on routeTestURL with flag, "" for the story route, and superseded as the
// check. It gives the start, the calls it made and whether anything was written where the claims go.
func routeSuperseded(t *testing.T, flag string, c routeCase, superseded func() string) (s RouteStarted, calls string, claims bool) {
	t.Helper()
	args := []string{routeTestURL}
	if flag != "" {
		args = append([]string{flag}, args...)
	}
	a, _, why := RouteParse(args)
	if why != "" {
		t.Fatal(why)
	}
	r := newRouteRig(t, c)
	d := r.deps()
	d.Superseded = superseded
	s = RouteStart(d, a)
	_, err := os.Stat(r.root + "/waiters")
	return s, strings.Join(r.calls, "\n"), !errors.Is(err, os.ErrNotExist)
}

// If a superseded lead's merge claimed the PR or read it through gh on any route, or went on there, its
// route goes red. merge_pr had no such check, so these cases are outside routeCases and recorded.json.
func TestRouteStartSuperseded(t *testing.T) {
	for _, flag := range []string{"", RouteBoard, LeadFlag, RouteRelease} {
		s, calls, claims := routeSuperseded(t, flag, routeCase{}, func() string { return routeTestSuperseded })
		if want := (RouteStarted{Since: routeNoTarget, Why: routeTestSuperseded}); s != want {
			t.Errorf("route %q: got %+v, want %+v", flag, s, want)
		}
		if want := "caller " + routeTestURL + " " + flag; calls != want || claims {
			t.Errorf("route %q: calls %q, a claim written %v; want only %q and no claim", flag, calls, claims, want)
		}
	}
}

// If a check that gives "", or none at all, stopped a merge, or kept it from its claim or its PR read,
// its route goes red.
func TestRouteStartNotSuperseded(t *testing.T) {
	for _, flag := range []string{"", RouteBoard, LeadFlag, RouteRelease} {
		for name, superseded := range map[string]func() string{"none": nil, "one that gives no line": func() string { return "" }} {
			s, calls, claims := routeSuperseded(t, flag, routeCase{}, superseded)
			if s.Why != "" || !s.Claimed || s.PR.Head != routeTestHead || !claims {
				t.Errorf("route %q, check %s: got %+v, a claim written %v; want the PR read and claimed", flag, name, s, claims)
			}
			if want := "caller " + routeTestURL + " " + flag + "\ngh pr view 7 --repo o/r --json " + routeViewFields; calls != want {
				t.Errorf("route %q, check %s: calls %q, want %q", flag, name, calls, want)
			}
		}
	}
}

// If a pane that may not merge were told it is superseded in place of Caller's own words, or the check ran
// after Caller refused, its row goes red.
func TestRouteStartCallerBeforeSuperseded(t *testing.T) {
	for _, tc := range []struct {
		c    routeCase
		want string
	}{
		{routeCase{caller: "pane w1:p9 is a builder's"}, "pane w1:p9 is a builder's"},
		{routeCase{callerFails: true}, "cannot tell whose pane this is"},
	} {
		asked := 0
		s, _, claims := routeSuperseded(t, "", tc.c, func() string { asked++; return routeTestSuperseded })
		if s.Why != tc.want || asked != 0 || claims {
			t.Errorf("refusal %q, the superseded check run %d times, a claim written %v; want %q, none and none", s.Why, asked, claims, tc.want)
		}
	}
}
