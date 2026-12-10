package epicguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
)

// The fixtures: cases.json holds each case's board and git, written by hand; expected.json holds what
// bin/lib/board.sh's stage_gate gave on each, which the -stage-record run writes from stageBashTag's.
const (
	stageCasesJSON    = "testdata/stagegate/cases.json"
	stageExpectedJSON = "testdata/stagegate/expected.json"
	stageDefaultRel   = "board/"
	stageDefaultRef   = "origin/main"
	stageRecordBound  = time.Minute
	stageGitlinkSHA   = "1111111111111111111111111111111111111111"
	stageTicketLine   = "ticket "
)

// stageRecord makes TestStageGate run the bash on each case first and write expected.json from it.
// Run it only to add a case, under macOS's bash 3.2, and read the diff:
// go test ./internal/epicguard/ -run TestStageGate -stage-record
var stageRecord = flag.Bool("stage-record", false, "record expected.json from bin/lib/board.sh's stage_gate")

// stageBashTag is the last release whose bin/ holds the epic guard's bash: stage_gate, hld_ticket and
// their helpers in board.sh, and merge_read in merge.sh. Since then those run the binary, so a
// recording reads that release's bin/ (stageBashRoot), never the checkout's.
const stageBashTag = "v0.43.0"

// stageBashRoot is a new folder holding stageBashTag's bin/ from the checkout's git, the root a
// recorder sources the bash from.
func stageBashRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), stageRecordBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", `set -o pipefail; git -C "$1" archive "$2" bin | tar -x -C "$3"`,
		"stageBashRoot", "../..", stageBashTag, dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cannot read %s's bin/: %v\n%s", stageBashTag, err, out)
	}
	return dir
}

// stageCase is one case: the base's git at Ref (Tree committed, Tags on that commit, SideTags on a
// commit it does not contain, Gitlinks as submodule entries git lists and cannot show), the reader's
// files at each end (Base, Head), its renames (new path to old), the reads that fail (Fail, as
// "<end> <path>" or "from <path>"; RefFail for Ref, with what it prints), and stage_gate's arguments.
type stageCase struct {
	Name     string            `json:"name"`
	Why      string            `json:"why"`
	BoardRel *string           `json:"board_rel,omitempty"`
	Ref      string            `json:"ref,omitempty"`
	Tree     map[string]string `json:"tree,omitempty"`
	Tags     []string          `json:"tags,omitempty"`
	SideTags []string          `json:"side_tags,omitempty"`
	Gitlinks []string          `json:"gitlinks,omitempty"`
	Base     map[string]string `json:"base,omitempty"`
	Head     map[string]string `json:"head,omitempty"`
	Renames  map[string]string `json:"renames,omitempty"`
	Fail     []string          `json:"fail,omitempty"`
	RefFail  *string           `json:"ref_fail,omitempty"`
	Paths    []string          `json:"paths"`
	Changed  []string          `json:"changed,omitempty"`
}

// stageAnswer is what stage_gate gave: its exit status, its stdout as $( ) keeps it, and each reader
// call in order, with "ticket <hld path> <exit>" for each hld_ticket and none of hld_ticket's own reads.
type stageAnswer struct {
	Exit  int      `json:"exit"`
	Out   string   `json:"out"`
	Calls []string `json:"calls"`
}

func (c stageCase) rel() string {
	if c.BoardRel == nil {
		return stageDefaultRel
	}
	return *c.BoardRel
}

func (c stageCase) ref() string {
	if c.Ref == "" {
		return stageDefaultRef
	}
	return c.Ref
}

// stageReadCases reads cases.json, failing on an empty list or a name used twice.
func stageReadCases(t *testing.T) []stageCase {
	t.Helper()
	b, err := os.ReadFile(stageCasesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []stageCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", stageCasesJSON, err)
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		if c.Name == "" || seen[c.Name] {
			t.Fatalf("%s: case name %q is empty or used twice", stageCasesJSON, c.Name)
		}
		seen[c.Name] = true
	}
	if len(f.Cases) == 0 {
		t.Fatalf("%s has no cases", stageCasesJSON)
	}
	return f.Cases
}

// stageGitEnv makes every git the test starts, the gate's and the bash's too, read no user or system
// config, so a tag.sort, a signing rule or a quotePath setting cannot change a case.
func stageGitEnv(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// stageRun runs git in dir with stdin on its stdin, failing the test when git fails.
func stageRun(t *testing.T, dir, stdin string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stageRecordBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// stageWrite writes each file of files under root, making its folders.
func stageWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// stageRepo makes the case's git with two git calls, an init and a fast-import: one commit on main
// with Tree and Gitlinks, Tags on it, SideTags on a child commit main does not contain, and
// refs/remotes/origin/main at main.
func stageRepo(t *testing.T, c stageCase) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stageRun(t, dir, "", "init", "-q", "--template=", "-b", "main")
	var fi strings.Builder
	commit := func(ref, mark, from string) {
		fmt.Fprintf(&fi, "commit %s\nmark %s\ncommitter t <t@example.com> 0 +0000\ndata 0\n", ref, mark)
		if from != "" {
			fmt.Fprintf(&fi, "from %s\n", from)
		}
	}
	commit("refs/heads/main", ":1", "")
	paths := slices.Sorted(maps.Keys(c.Tree))
	for _, p := range paths {
		fmt.Fprintf(&fi, "M 100644 inline %s\ndata %d\n%s\n", p, len(c.Tree[p]), c.Tree[p])
	}
	for _, p := range c.Gitlinks {
		fmt.Fprintf(&fi, "M 160000 %s %s\n", stageGitlinkSHA, p)
	}
	if len(c.SideTags) > 0 {
		commit("refs/heads/side", ":2", ":1")
	}
	for _, tag := range c.Tags {
		fmt.Fprintf(&fi, "reset refs/tags/%s\nfrom :1\n", tag)
	}
	for _, tag := range c.SideTags {
		fmt.Fprintf(&fi, "reset refs/tags/%s\nfrom :2\n", tag)
	}
	fi.WriteString("reset refs/remotes/origin/main\nfrom :1\n")
	stageRun(t, dir, fi.String(), "fast-import", "--quiet")
	return dir
}

// stageFake is the case's reader, as the bash's fx_reader reads the same files. It logs each call,
// and answers a ticket as the bash's hld_ticket did when it was recorded.
type stageFake struct {
	c       stageCase
	tickets []string // the recorded "ticket <path> <exit>" lines
	calls   []string
}

func (f *stageFake) end(end string, files map[string]string, p string) ([]byte, error) {
	f.calls = append(f.calls, end+" "+p)
	if slices.Contains(f.c.Fail, end+" "+p) {
		return nil, errors.New("read failed")
	}
	body, ok := files[p]
	if !ok {
		return nil, errStageAbsent
	}
	return []byte(body), nil
}

func (f *stageFake) Base(p string) ([]byte, error) { return f.end("base", f.c.Base, p) }
func (f *stageFake) Head(p string) ([]byte, error) { return f.end("head", f.c.Head, p) }

func (f *stageFake) From(p string) (string, error) {
	f.calls = append(f.calls, "from "+p)
	if slices.Contains(f.c.Fail, "from "+p) {
		return "", errors.New("lookup failed")
	}
	return f.c.Renames[p], nil
}

func (f *stageFake) Ref() (string, error) {
	f.calls = append(f.calls, "ref")
	if f.c.RefFail != nil {
		return "", errors.New(*f.c.RefFail)
	}
	return f.c.ref(), nil
}

func (f *stageFake) ticket(p string) (bool, error) {
	for _, l := range f.tickets {
		if rest, ok := strings.CutPrefix(l, stageTicketLine+p+" "); ok {
			f.calls = append(f.calls, l)
			return rest == "0", nil
		}
	}
	f.calls = append(f.calls, stageTicketLine+p+" not recorded")
	return false, nil
}

// stageGoAnswer runs the Go gate on the case over repo, answering tickets from want's calls.
func stageGoAnswer(c stageCase, repo string, want stageAnswer) stageAnswer {
	f := &stageFake{c: c}
	for _, l := range want.Calls {
		if strings.HasPrefix(l, stageTicketLine) {
			f.tickets = append(f.tickets, l)
		}
	}
	g := StageGate{Reader: f, Repo: git.Repo{}, ProjectDir: repo, BoardRel: c.rel(), HLDTicket: f.ticket}
	line, err := g.Check(strings.Join(c.Paths, "\n"), strings.Join(c.Changed, "\n"))
	a := stageAnswer{Out: line, Calls: f.calls}
	if err != nil {
		a.Exit, a.Out = 1, err.Error()
	}
	if a.Calls == nil {
		a.Calls = []string{}
	}
	return a
}

// TestStageGate goes red when the Go gate answers a case otherwise than bash's stage_gate did: a
// different line, exit or text, or a different reader call, in order: a rule dropped (the rename's
// heading check, the major-stage rule, the same-stage epic the PR changes), a ref asked twice or for
// an epic with no stage:, or a refusal that does not end the check. The wants were recorded with
// lead_epics = on, which the gate reads no setting for: a bash gate that skipped on it would have
// recorded no refusal. Each case's git is real, made from cases.json.
func TestStageGate(t *testing.T) {
	stageGitEnv(t)
	cases := stageReadCases(t)
	if *stageRecord {
		stageRecordAll(t, cases)
	}
	b, err := os.ReadFile(stageExpectedJSON)
	if err != nil {
		t.Fatalf("%v; run go test ./internal/epicguard/ -run TestStageGate -stage-record", err)
	}
	var expected map[string]stageAnswer
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("%s: %v", stageExpectedJSON, err)
	}
	if len(expected) != len(cases) {
		t.Errorf("%s has %d answers for %d cases", stageExpectedJSON, len(expected), len(cases))
	}
	for _, c := range cases {
		want, ok := expected[c.Name]
		if !ok {
			t.Errorf("%s: no recorded answer in %s", c.Name, stageExpectedJSON)
			continue
		}
		got := stageGoAnswer(c, stageRepo(t, c), want)
		if got.Exit != want.Exit || got.Out != want.Out || !slices.Equal(got.Calls, want.Calls) {
			t.Errorf("%s (%s):\n got exit %d, %q, calls %q\nwant exit %d, %q, calls %q",
				c.Name, c.Why, got.Exit, got.Out, got.Calls, want.Exit, want.Out, want.Calls)
		}
	}
}

// stageRecorder sources board.sh as swarm.sh does and runs stage_gate on one case's folder ($2):
// repo/ is the project, base/ and head/ the reader's ends, renames its "new<TAB>old" lines, fail its
// failing calls, ref or ref_fail what its ref prints, paths and changed the arguments. It prints the
// exit status, a line, then stage_gate's stdout; the reader logs each call to log. hld_ticket is
// wrapped to log one ticket line, its own reads unlogged.
const stageRecorder = `set -euo pipefail
root="$1"; d="$2"; rel="$3"
die() { echo "swarm: $*" >&2; exit 1; }
PROJECT_DIR="${d}/repo"; BOARD="${PROJECT_DIR}${rel:+/${rel%/}}"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(grep '^board_rel() ' "${root}/bin/swarm.sh")"
eval "$(sed -n '/^board_epics() {/,/^}/p' "${root}/bin/lib/merge.sh")"
BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
CFG_lead_epics=on
: > "${d}/log"; touch "${d}/fail" "${d}/renames"
fx_reader() {
  [[ -n "${FX_QUIET:-}" ]] || printf '%s\n' "$*" >> "${d}/log"
  ! grep -qxF -- "$*" "${d}/fail" || return 2
  case "$1" in
    ref) if [[ -e "${d}/ref_fail" ]]; then cat "${d}/ref_fail"; return 2; fi; cat "${d}/ref" ;;
    from) P="$2" awk -F'\t' '$1 == ENVIRON["P"] { print $2; exit }' "${d}/renames" ;;
    *) [[ -e "${d}/$1/$2" ]] || return 1; cat "${d}/$1/$2" ;;
  esac
}
eval "fx_$(declare -f hld_ticket)"
hld_ticket() { local rc=0; FX_QUIET=1 fx_hld_ticket "$@" || rc=$?; printf 'ticket %s %s\n' "$2" "${rc}" >> "${d}/log"; return "${rc}"; }
rc=0
if [[ -e "${d}/changed" ]]; then out="$(stage_gate fx_reader "$(cat "${d}/paths")" "$(cat "${d}/changed")")" || rc=$?
else out="$(stage_gate fx_reader "$(cat "${d}/paths")")" || rc=$?; fi
printf '%s\n%s' "${rc}" "${out}"`

// stageRecordAll runs the bash on every case and writes expected.json.
func stageRecordAll(t *testing.T, cases []stageCase) {
	t.Helper()
	root := stageBashRoot(t)
	expected := map[string]stageAnswer{}
	for _, c := range cases {
		expected[c.Name] = stageBash(t, root, c)
	}
	b, err := json.MarshalIndent(expected, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stageExpectedJSON, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d cases into %s", len(cases), stageExpectedJSON)
}

// stageBash lays the case out as stageRecorder reads it and runs it.
func stageBash(t *testing.T, root string, c stageCase) stageAnswer {
	t.Helper()
	repo := stageRepo(t, c)
	d := filepath.Dir(repo)
	stageWrite(t, filepath.Join(d, "base"), c.Base)
	stageWrite(t, filepath.Join(d, "head"), c.Head)
	var renames []string
	for n, o := range c.Renames {
		renames = append(renames, n+"\t"+o+"\n")
	}
	slices.Sort(renames)
	files := map[string]string{"ref": c.ref(), "paths": strings.Join(c.Paths, "\n"), "renames": strings.Join(renames, "")}
	if len(c.Fail) > 0 {
		files["fail"] = strings.Join(c.Fail, "\n") + "\n"
	}
	if c.RefFail != nil {
		files["ref_fail"] = *c.RefFail
	}
	if c.Changed != nil {
		files["changed"] = strings.Join(c.Changed, "\n")
	}
	stageWrite(t, d, files)
	ctx, cancel := context.WithTimeout(context.Background(), stageRecordBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", stageRecorder, "_", root, d, c.rel())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: bash: %v\n%s", c.Name, err, stderr.String())
	}
	code, text, _ := strings.Cut(string(out), "\n")
	var a stageAnswer
	if _, err := fmt.Sscan(code, &a.Exit); err != nil {
		t.Fatalf("%s: bash printed %q", c.Name, out)
	}
	a.Out = text
	log, err := os.ReadFile(filepath.Join(d, "log"))
	if err != nil {
		t.Fatal(err)
	}
	a.Calls = []string{}
	if s := strings.TrimSuffix(string(log), "\n"); s != "" {
		a.Calls = strings.Split(s, "\n")
	}
	return a
}
