package story

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// casesJSON holds the Path and Unpushed cases: a bash script that builds the case's root, what to run
// and where, and what bash's story_path or story_unpushed printed over it, which -record writes.
const casesJSON = "testdata/cases.json"

// caseBound bounds each case's setup script and each recorder run.
const caseBound = time.Minute

// rootMark stands in for the case's root in a recorded out, so the out holds no temp path.
const rootMark = "<root>"

// record makes TestCases run bash's story_path or story_unpushed on each case first and write its
// output into cases.json. Run it only to add a case, and read the diff:
// go test ./internal/story/ -run TestCases -record
var record = flag.Bool("record", false, "record each case's out from bash's story_path and story_unpushed")

// bashStory is story_path, board_text and story_unpushed as bin/lib/build.sh had them before they
// were ported, so a case recorded after the bash went still gets bash's answer, with SET_FM_KEYS as
// bin/lib/board.sh has it and die as swarm.sh's, its message on stdout. The recorder runs
// `<fn> <slug> <src> <base>` with PROJECT_DIR, BOARD, BOARD_IN_REPO and board_rel's output as $1 to $4.
const bashStory = `set -uo pipefail
PROJECT_DIR="$1"; BOARD="$2"; BOARD_IN_REPO="$3"; REL="$4"; shift 4
SET_FM_KEYS="attempts kind escalated_from held_for held_by kept status prs protected unasked_plan stacked_on"
die() { echo "$*"; exit 1; }
board_rel() { printf '%s' "${REL}"; }
story_path() {
  if [[ ${BOARD_IN_REPO} == 1 && "$2" == "${PROJECT_DIR}" ]] \
    && git -C "${PROJECT_DIR}" ls-files --error-unmatch -- "${BOARD}/stories/$1.md" >/dev/null 2>&1; then
    echo "$(board_rel)stories/$1.md"
  else echo "${BOARD}/stories/$1.md"; fi
}
board_text() {
  awk -v keys=" ${SET_FM_KEYS} " '/^---$/ { n++ } n == 1 && match($0, /^[a-z_]+:/) && index(keys, " " substr($0, 1, RLENGTH - 1) " ") { next } { print }'
}
story_unpushed() {
  local rel mb tmp rc=0
  rel="$(story_path "$1" "$2")"
  [[ "${rel}" != /* ]] || return 0
  mb="$(git -C "${PROJECT_DIR}" merge-base HEAD "origin/$3")" || mb="origin/$3"
  tmp="$(mktemp -d)" || die "$1: mktemp failed; nothing was started"
  board_text < "${PROJECT_DIR}/${rel}" > "${tmp}/here"
  { git -C "${PROJECT_DIR}" show "${mb}:${rel}" 2>/dev/null || true; } | board_text > "${tmp}/base"
  { git -C "${PROJECT_DIR}" show "origin/$3:${rel}" 2>/dev/null || true; } | board_text > "${tmp}/origin"
  git merge-file -p "${tmp}/here" "${tmp}/base" "${tmp}/origin" > "${tmp}/merged" 2>/dev/null || rc=$?
  cmp -s "${tmp}/merged" "${tmp}/origin" || rc=1
  rm -rf "${tmp}"
  [[ ${rc} -ne 0 ]] || return 0
  die "$1: ${BOARD}/stories/$1.md in the main checkout has an edit origin/$3 lacks (uncommitted or in a local commit), and its builder reads the copy on origin/$3, so it would miss it; nothing was started: land the edit with swarm.sh board-pr (or push it), then start $1 again"
}
"$@"`

// setupPrelude goes before each case's setup script, which runs in the case's root. repo makes a bare
// origin.git and a project proj cloned from it, holding a board under docs/ with a README, and cds into
// proj; story <slug> <printf format> writes that story; c <message> commits everything; push pushes
// HEAD to origin's main and fetches it.
const setupPrelude = `set -euo pipefail
repo() { git init -q --bare -b main origin.git; git init -q -b main proj; cd proj; git remote add origin ../origin.git
  mkdir -p docs/stories; printf '# the board\n' > docs/stories/README.md; c board; push; }
story() { mkdir -p docs/stories; printf -- "$2" > "docs/stories/$1.md"; }
c() { git add -A; git commit -q --allow-empty -m "$1"; }
push() { git push -q origin HEAD:main; git fetch -q origin; }
`

// storyCase is one case: Fn is path or unpushed, each folder relative to the root (Project proj,
// Board proj/docs and Src the project by default), BoardRel docs/ by default, OutsideRepo for
// BOARD_IN_REPO = 0, and Out what bash printed, with rootMark for the root: unpushed's "" passes.
type storyCase struct {
	Name        string `json:"name"`
	Why         string `json:"why"`
	Setup       string `json:"setup"`
	Fn          string `json:"fn"`
	Board       string `json:"board,omitempty"`
	Src         string `json:"src,omitempty"`
	OutsideRepo bool   `json:"outside_repo,omitempty"`
	Out         string `json:"out"`
}

// The case defaults.
const (
	caseProject  = "proj"
	caseBoard    = "proj/docs"
	caseBoardRel = "docs/"
	caseSlug     = "s"
	caseBase     = "main"
)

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

// bash runs script with args in dir under caseBound, and gives its stdout. A setup that fails fails
// the test; the recorder's exit status is the refusal, so ok says only whether it ran.
func bash(t *testing.T, dir, script string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), caseBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "bash"}, args...)...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if _, exited := err.(*exec.ExitError); err != nil && (!exited || script != bashStory) {
		t.Fatalf("bash in %s: %v\n%s", dir, err, stderr.String())
	}
	return string(out)
}

// readCases reads cases.json, failing on an empty list, a name used twice or an Fn it does not know.
func readCases(t *testing.T) []storyCase {
	t.Helper()
	b, err := os.ReadFile(casesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var cases []storyCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatalf("%s: %v", casesJSON, err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s has no cases", casesJSON)
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.Name] || (c.Fn != "path" && c.Fn != "unpushed") {
			t.Fatalf("%s: %s is named twice, or its fn %q is not path or unpushed", casesJSON, c.Name, c.Fn)
		}
		seen[c.Name] = true
	}
	return cases
}

// caseRun is one case's folders, once its setup has run.
type caseRun struct {
	root, project, board, src string
}

// build runs c's setup in a new root and gives its folders, each with symlinks resolved, as bash's
// callers hold them.
func build(t *testing.T, c storyCase) caseRun {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitEnv(t, root)
	bash(t, root, setupPrelude+c.Setup)
	r := caseRun{root: root, project: filepath.Join(root, caseProject), board: filepath.Join(root, caseBoard)}
	if c.Board != "" {
		r.board = filepath.Join(root, c.Board)
	}
	r.src = r.project
	if c.Src != "" {
		r.src = filepath.Join(root, c.Src)
	}
	return r
}

// inRepo is BOARD_IN_REPO's value for c.
func (c storyCase) inRepo() string {
	if c.OutsideRepo {
		return "0"
	}
	return "1"
}

// recordAll runs bash's function on each case and writes its output into cases.json.
func recordAll(t *testing.T, cases []storyCase) {
	t.Helper()
	fns := map[string]string{"path": "story_path", "unpushed": "story_unpushed"}
	for i, c := range cases {
		r := build(t, c)
		out := bash(t, r.root, bashStory, r.project, r.board, c.inRepo(), caseBoardRel, fns[c.Fn], caseSlug, r.src, caseBase)
		cases[i].Out = strings.ReplaceAll(strings.TrimSuffix(out, "\n"), r.root, rootMark)
	}
	b, err := json.MarshalIndent(cases, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(casesJSON, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If Path named an untracked story, a sibling repo's or one on a board outside the repo by its path in
// the worktree, or a tracked one by the board's own, or if Unpushed passed an uncommitted edit, a
// local commit or a story committed only here, or refused a squash-merged board PR, an edit to the
// SET_FM_KEYS lines alone (boardText), a checkout behind origin or a story it does not check, a row goes
// red. Each case runs real git, and each out is what bash printed on the same folders. Unpushed must
// leave nothing under .swarm/.
func TestCases(t *testing.T) {
	cases := readCases(t)
	if *record {
		recordAll(t, cases)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			r := build(t, c)
			b := Board{Store: store.Files{}, Repo: git.Repo{}, Board: r.board, ProjectDir: r.project, BoardRel: caseBoardRel, InRepo: !c.OutsideRepo}
			want := strings.ReplaceAll(c.Out, rootMark, r.root)
			got := ""
			if c.Fn == "path" {
				got = Path(b, caseSlug, r.src)
			} else if err := Unpushed(b, caseSlug, r.src, caseBase); err != nil {
				got = err.Error()
			}
			if got != want {
				t.Errorf("%s: got %q, want %q", c.Why, got, want)
			}
			if left, _ := filepath.Glob(filepath.Join(r.project, ".swarm", unpushedPrefix+"*")); len(left) > 0 {
				t.Errorf("Unpushed left %q", left)
			}
		})
	}
}

// boundRepo logs each git call's dir and bound, and answers each with a failure.
type boundRepo struct {
	dirs   []string
	bounds []time.Duration
}

func (r *boundRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.dirs = append(r.dirs, call.Dir)
	r.bounds = append(r.bounds, call.Bound)
	return iface.GitResult{Code: 1, TimedOut: true}, nil
}
func (*boundRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic("no signer") }
func (*boundRepo) LookPath(string) (string, error)                        { panic("no signer") }
func (*boundRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic("no probe") }

// If a git run lost its GitSeconds bound or ran outside the project, a row goes red, and so does a
// git cut at its bound that read as a story tracked.
func TestGitBounds(t *testing.T) {
	const project = "/no/such/project"
	r := &boundRepo{}
	b := Board{Store: store.Files{}, Repo: r, Board: project + "/docs", ProjectDir: project, BoardRel: caseBoardRel, InRepo: true}
	if got := Path(b, caseSlug, project); got != project+"/docs/stories/s.md" || len(r.dirs) != 1 {
		t.Errorf("Path gave %q after %d git runs, want the board's path after 1", got, len(r.dirs))
	}
	for i, d := range r.dirs {
		if d != project || r.bounds[i] != GitSeconds*time.Second {
			t.Errorf("git run %d: dir %s bound %v, want %s and %ds", i, d, r.bounds[i], project, GitSeconds)
		}
	}
}

// If boardText kept a SET_FM_KEYS line of the front matter, dropped one outside it or a key it does
// not name, or lost awk's newline on a last line, a row goes red.
func TestBoardText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"empty", "", ""},
		{"drops the keys inside", "---\nstatus: ready\nkind: code\nrepo: svc\n---\nstatus: body\n", "---\nrepo: svc\n---\nstatus: body\n"},
		{"keeps a key it does not name", "---\nstatuses: x\nStatus: y\n---\n", "---\nstatuses: x\nStatus: y\n---\n"},
		{"a third fence ends nothing", "x\n---\nprs: a\n---\n---\nprs: b\n", "x\n---\n---\n---\nprs: b\n"},
		{"adds the last newline", "---\nkept: yes\n---\n# s", "---\n---\n# s\n"},
		{"a lone newline", "\n", "\n"},
	} {
		if got := string(boardText([]byte(tc.in))); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// roleBoard writes each story (slug to its file's text) on a new board, and gives a RoleIn over it
// with AGENT_KINDS code docs chore, escalate_after 2, sonnet_share 4, and no agents.tsv yet.
func roleBoard(t *testing.T, stories map[string]string) RoleIn {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, text := range stories {
		if err := os.WriteFile(filepath.Join(root, "docs", "stories", slug+".md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return RoleIn{
		Store: store.Files{}, Board: filepath.Join(root, "docs"), ProjectDir: root,
		AgentKinds: []string{"code", "docs", "chore"}, EscalateAfter: 2, SonnetShare: 4,
		AgentsLog: filepath.Join(root, "agents.tsv"), AgentNameMax: 32,
	}
}

// roleWant runs Role on slug and fails the test unless it gives want.
func roleWant(t *testing.T, in RoleIn, slug, want, why string) {
	t.Helper()
	if got, err := Role(in, slug); err != nil || got != want {
		t.Errorf("%s: Role(%s) = %q, %v; want %q", why, slug, got, err, want)
	}
}

// If Role lost an arm or its order (escalate first, for an agent's kinds alone; a kind; code-risky; the
// sonnet sample), read easy: from the body or attempts: from anywhere, kept easy:'s trailing space,
// sampled by another CRC than POSIX cksum's (easy-0's cksum is 0 mod 4 where crc32.ChecksumIEEE's is
// not, and easy-4's the other way), sampled a slug agents.tsv already holds, passed by an attempts:
// the board state holds, or gave a role Roles leaves out, a row goes red.
func TestRole(t *testing.T) {
	in := roleBoard(t, map[string]string{
		"esc":       "---\nkind: docs\nattempts: 2\n---\n",
		"lead":      "---\nkind: lead\nattempts: 9\n---\n",
		"docs":      "---\nkind: docs\nattempts: 1\n---\n",
		"risky":     "---\nkind: code\nrisk: high\neasy: true\n---\n",
		"easy-0":    "---\neasy: true \r\n---\n",
		"easy-4":    "---\nkind: code\neasy: true\n---\n",
		"body-easy": "---\nkind: code\n---\neasy: true\nattempts: 5\n",
		"plain":     "---\nstatus: ready\n---\n",
	})
	for slug, want := range map[string]string{
		"esc": RoleEscalate, "lead": "lead", "docs": "docs", "risky": RoleRisky, "easy-0": RoleSonnet,
		"easy-4": RoleCode, "body-easy": RoleCode, "plain": RoleCode,
	} {
		roleWant(t, in, slug, want, "the arm")
		if want != "lead" && want != "docs" && !slices.Contains(Roles(), want) {
			t.Errorf("Roles() %q leaves out %s", Roles(), want)
		}
	}
	state := filepath.Join(in.ProjectDir, ".swarm", "board-state", "stories")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "plain"), []byte("attempts: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	roleWant(t, in, "plain", RoleEscalate, "attempts: from the board state")
	if err := os.WriteFile(in.AgentsLog, []byte("d\tcode\teasy-0\tclaude\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	roleWant(t, in, "easy-0", RoleCode, "a slug agents.tsv holds is not sampled again")
	in.SonnetShare = 0
	in.AgentsLog = ""
	roleWant(t, in, "easy-0", RoleCode, "sonnet_share 0 samples nothing")
}

// If Role passed a missing story or an attempts: that is not a whole number, or told either in other
// words than story_role's, a row goes red.
func TestRoleRefused(t *testing.T) {
	in := roleBoard(t, map[string]string{"bad": "---\nattempts: 01\n---\n", "neg": "---\nattempts: -1\n---\n"})
	for slug, want := range map[string]string{
		"bad":  in.Board + "/stories/bad.md: attempts must be a non-negative whole number, not '01'",
		"neg":  in.Board + "/stories/neg.md: attempts must be a non-negative whole number, not '-1'",
		"gone": "no story " + in.Board + "/stories/gone.md",
	} {
		if _, err := Role(in, slug); err == nil || err.Error() != want {
			t.Errorf("Role(%s) failed with %v, want %q", slug, err, want)
		}
	}
}
