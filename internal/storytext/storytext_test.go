package storytext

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

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// casesJSON holds each case: a bash script that builds its folder, the board under it, the slug, the
// Result written by hand, and the text bash's story_text printed over it, which -record writes.
const casesJSON = "testdata/cases.json"

// caseBound bounds each case's setup script and each recorder run.
const caseBound = time.Minute

// defaultBoard is the board's folder under a case's root when the case names none.
const defaultBoard = "docs"

// record makes TestCases run bash's story_text on each case first and write its output into
// cases.json. Run it only to add a case, and read the diff:
// go test ./internal/storytext/ -run TestCases -record
var record = flag.Bool("record", false, "record each case's out from bash's story_text")

// bashStoryText is story_text as bin/lib/agents.sh had it at v0.44.0, before it ran the binary, so
// a case recorded after the bash went still gets bash's answer. The recorder sets BOARD and runs it on
// its first argument.
const bashStoryText = `set -uo pipefail
BOARD="$1"
story_text() {
  local f="${BOARD}/stories/$1.md" c
  if [[ -f "${f}" ]]; then cat "${f}"; return; fi
  c="$(git -C "${BOARD}" log --diff-filter=D -1 --format=%H -- "stories/$1.md" 2>/dev/null)" || return 0
  [[ -z "${c}" ]] || git -C "${BOARD}" show "${c}^:./stories/$1.md" 2>/dev/null || true
}
story_text "$2"`

// setupPrelude goes before each case's setup script, which runs in the case's root. repo makes a repo
// at the root with a docs/stories/ folder holding a README, so a deletion never empties the board;
// story <slug> <printf format> writes that story; c <message> commits everything.
const setupPrelude = `set -euo pipefail
repo() { git init -q -b main .; mkdir -p docs/stories; printf '# the board\n' > docs/stories/README.md; }
story() { mkdir -p docs/stories; printf -- "$2" > "docs/stories/$1.md"; }
c() { git add -A; git commit -q --allow-empty -m "$1"; }
`

// textCase is one case. Out is the text as strconv.Quote writes it, so a byte that is not UTF-8
// survives the JSON.
type textCase struct {
	Name   string `json:"name"`
	Why    string `json:"why"`
	Setup  string `json:"setup"`
	Board  string `json:"board,omitempty"`
	Slug   string `json:"slug"`
	Result string `json:"result"`
	Out    string `json:"out"`
}

// resultNames are the Results as cases.json names them.
var resultNames = map[string]Result{"found": Found, "absent": Absent, "failed": Failed}

// gitEnv gives every git run a fixed author, no config of the user's and no repo above root.
func gitEnv(t *testing.T, root string) {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": filepath.Dir(root),
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
}

// bash runs script with args in dir under caseBound, and gives its stdout, failing the test when it fails.
func bash(t *testing.T, dir, script string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), caseBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "bash"}, args...)...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash in %s: %v\n%s", dir, err, stderr.String())
	}
	return out
}

// readCases reads cases.json, failing on an empty list, a name used twice or a result it does not know.
func readCases(t *testing.T) []textCase {
	t.Helper()
	b, err := os.ReadFile(casesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var cases []textCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatalf("%s: %v", casesJSON, err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s has no cases", casesJSON)
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.Name] {
			t.Fatalf("%s names %s twice", casesJSON, c.Name)
		}
		seen[c.Name] = true
		if _, ok := resultNames[c.Result]; !ok {
			t.Fatalf("%s: result %q is not found, absent or failed", c.Name, c.Result)
		}
	}
	return cases
}

// build runs c's setup in a new root and gives the board's path.
func build(t *testing.T, c textCase) string {
	t.Helper()
	root := t.TempDir()
	gitEnv(t, root)
	bash(t, root, setupPrelude+c.Setup)
	board := c.Board
	if board == "" {
		board = defaultBoard
	}
	return filepath.Join(root, board)
}

// recordAll runs bash's story_text on each case and writes its output into cases.json.
func recordAll(t *testing.T, cases []textCase) {
	t.Helper()
	for i, c := range cases {
		board := build(t, c)
		cases[i].Out = strconv.Quote(string(bash(t, "", bashStoryText, board, c.Slug)))
	}
	b, err := json.MarshalIndent(cases, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(casesJSON, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If Text stopped giving bash's bytes for a story on the board (CRLF, no final newline, a byte that is
// not UTF-8), read a deleted story from the deleting commit's own tree, not its parent's, took an
// older deletion over the newest, read history over a board file, or told a failed git (no repo, no
// commit yet, a blob gone from the repo) from a story that was never there, a row goes red. Each
// case runs real git, and each out is what bash's story_text printed on the same folder.
func TestCases(t *testing.T) {
	cases := readCases(t)
	if *record {
		recordAll(t, cases)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			want, err := strconv.Unquote(c.Out)
			if err != nil {
				t.Fatalf("out %s is not a quoted string: %v", c.Out, err)
			}
			text, res := Text(store.Files{}, git.Repo{}, build(t, c), c.Slug)
			if res != resultNames[c.Result] || string(text) != want {
				t.Errorf("%s: got %d %q, want %s %q", c.Why, res, text, c.Result, want)
			}
			if res != Found && text != nil {
				t.Errorf("a result of %d gave text %q, want nil", res, text)
			}
		})
	}
}

// scriptedRepo answers each git call by its first argument, and logs each call's dir and bound.
type scriptedRepo struct {
	answers map[string]iface.GitResult
	errs    map[string]error
	dirs    []string
	bounds  []time.Duration
}

func (r *scriptedRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.dirs = append(r.dirs, call.Dir)
	r.bounds = append(r.bounds, call.Bound)
	return r.answers[call.Args[0]], r.errs[call.Args[0]]
}
func (*scriptedRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic("no signer") }
func (*scriptedRepo) LookPath(string) (string, error)                        { panic("no signer") }
func (*scriptedRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic("no probe") }

// If a git run lost its GitSeconds bound or ran outside the board, or a git cut at the bound or one
// that could not start read as a story never there or as its text, a row goes red.
func TestGitBounds(t *testing.T) {
	const board = "/no/such/board"
	logged := iface.GitResult{Stdout: "abc123\n"}
	for _, tc := range []struct {
		name    string
		answers map[string]iface.GitResult
		errs    map[string]error
		res     Result
		text    string
		runs    int
	}{
		{name: "found", answers: map[string]iface.GitResult{"log": logged, "show": {Stdout: "text\n\n"}}, res: Found, text: "text\n\n", runs: 2},
		{name: "no commit", answers: map[string]iface.GitResult{"log": {Stdout: "\n"}}, res: Absent, runs: 1},
		{name: "log cut", answers: map[string]iface.GitResult{"log": {Stdout: "abc123\n", TimedOut: true}}, res: Failed, runs: 1},
		{name: "show cut", answers: map[string]iface.GitResult{"log": logged, "show": {Stdout: "part", TimedOut: true}}, res: Failed, runs: 2},
		{name: "show exits 128", answers: map[string]iface.GitResult{"log": logged, "show": {Code: 128}}, res: Failed, runs: 2},
		{name: "no git", errs: map[string]error{"log": errors.New("no git")}, res: Failed, runs: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &scriptedRepo{answers: tc.answers, errs: tc.errs}
			text, res := Text(store.Files{}, r, board, "s")
			if res != tc.res || string(text) != tc.text || len(r.dirs) != tc.runs {
				t.Errorf("got %d %q after %d git runs, want %d %q after %d", res, text, len(r.dirs), tc.res, tc.text, tc.runs)
			}
			for i, d := range r.dirs {
				if d != board || r.bounds[i] != GitSeconds*time.Second {
					t.Errorf("git run %d: dir %s bound %v, want %s and %ds", i, d, r.bounds[i], board, GitSeconds)
				}
			}
		})
	}
}
