package boardstate

// This file runs bash's epic_stories, epic_has_stories, epic_built, epic_report_stale, hld_pr_open,
// worktree_for, conductor_report and repo_dir over epic_test.go's fixture board, in one bash process
// that loads bin/swarm.sh without its last line (main "$@"; exit), and checks each answer against
// cases.json's want and the Go's. So the bash copies next still calls cannot drift from the Go. A
// function gone from bash skips its cases, which epic_test.go then checks on the recorded wants alone.
// It reaches inside the bash, so docs/port/tests.tsv lists it.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
)

// The checkout's files the loader is made from, from this package's folder.
const (
	epicCheckout = "../.."
	epicSwarmSh  = "bin/swarm.sh"
	epicLastLine = `main "$@"; exit`
)

// epicLoaderDirs are the folders of the checkout's bin/ that swarm.sh sources and reads beside itself,
// which the loader copies.
var epicLoaderDirs = []string{"lib", "settings", "readonly", "ported"}

// epicListsTxt is the agents' environment lists, which the loader copies beside its bin/.
const epicListsTxt = "internal/agentenv/lists.txt"

// The bash run's bounds: the build of the binary bash's helpers run, and the one run over every case.
const (
	epicBuildBound   = 5 * time.Minute
	epicCompareBound = 5 * time.Minute
)

// epicSkip is what the runner writes for a case whose function bash no longer defines.
const epicSkip = "skip"

// epicRunner loads the swarm.sh copy at $1, stubs conduct_epic as epic_test.go's epicConductStubFn
// does, then runs each case: from $3 on, a function name, a count n and n arguments. Case i's output
// goes to $2/<i>.out and its exit status to $2/<i>.rc, or "skip" when bash defines no such function.
// Each runs left of ||, as its callers run it in a test, so errexit is off inside it.
const epicRunner = `L="$1" O="$2"; shift 2; cases=("$@"); set --; source "${L}"
conduct_epic() { printf 'e-%s\n' "$1"; }
set -- "${cases[@]}"; i=0
while (($# > 0)); do
  fn="$1" n="$2"; shift 2; args=("${@:1:n}"); shift "${n}"
  if declare -F "${fn}" > /dev/null; then
    rc=0; "${fn}" ${args[@]+"${args[@]}"} > "${O}/${i}.out" 2> "${O}/${i}.err" < /dev/null || rc=$?
    printf '%s\n' "${rc}" > "${O}/${i}.rc"
  else
    printf 'skip\n' > "${O}/${i}.rc"
  fi
  i=$((i + 1))
done`

// epicBashCase is one call the runner makes, and how its answer is checked.
type epicBashCase struct {
	fn    string
	args  []string
	check func(t *testing.T, out string, rc int)
}

// epicBinary is a swarm binary for bash's helpers to run: SWARMDEV_BIN when make test set it, else
// one built from the checkout into dir.
func epicBinary(t *testing.T, checkout, dir string) string {
	t.Helper()
	if p := os.Getenv("SWARMDEV_BIN"); p != "" {
		return p
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go to build the binary with, and no SWARMDEV_BIN")
	}
	out := dir + "/swarm"
	ctx, cancel := context.WithTimeout(context.Background(), epicBuildBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, "build", "-o", out, "./cmd/swarm")
	cmd.Dir = checkout
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return out
}

// epicLoader writes swarm.sh less its last line to dir/bin/swarm.sh, beside copies of the checkout's
// bin/lib and the rest of epicLoaderDirs, and gives its path. It copies them, never links them, so Go
// reads each file and go test's cache keys on it: a change to bash alone runs the compare again.
func epicLoader(t *testing.T, checkout, dir string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(checkout, epicSwarmSh))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSuffix(string(src), "\n")
	cut := strings.LastIndexByte(text, '\n')
	if text[cut+1:] != epicLastLine {
		t.Skipf("%s sources no bin/lib command any more, so there is no bash to compare; epic_test.go checks the recorded wants", epicSwarmSh)
	}
	loader := dir + "/" + epicSwarmSh
	epicWrite(t, loader, text[:cut+1])
	for _, d := range epicLoaderDirs {
		epicCopyDir(t, filepath.Join(checkout, "bin", d), dir+"/bin/"+d)
	}
	// bin/lib/agents.sh reads the agents' environment lists from internal/agentenv/lists.txt, beside
	// bin/, when it is sourced, and stops without them.
	lists, err := os.ReadFile(filepath.Join(checkout, epicListsTxt))
	if err != nil {
		t.Fatal(err)
	}
	epicWrite(t, dir+"/"+epicListsTxt, string(lists))
	return loader
}

// epicCopyDir copies the regular files right under src to dst, each with its mode; a folder under src
// (bin/lib's __pycache__) is left out.
func epicCopyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	epicMkdir(t, dst)
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst+"/"+e.Name(), b, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
}

// epicBashEnv is the test's environment without any SWARM_, SWARMDEV_ or HERDR_ setting, so the run
// reaches only the fixture project, with SWARM_PROJECT naming it and SWARMDEV_BIN the binary.
func epicBashEnv(project, bin string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "SWARMDEV_") && !strings.HasPrefix(kv, "HERDR_") {
			env = append(env, kv)
		}
	}
	return append(env, "SWARM_PROJECT="+project, "SWARMDEV_BIN="+bin)
}

// epicBashCases are cases.json's cases as runner calls, each checked against its want and the Go's.
func epicBashCases(f epicFixture, c epicCases) []epicBashCase {
	b := f.epicBoard()
	yes := func(rc int) bool { return rc == 0 }
	var out []epicBashCase
	add := func(fn string, check func(t *testing.T, out string, rc int), args ...string) {
		out = append(out, epicBashCase{fn: fn, args: args, check: check})
	}
	for _, tc := range c.Stories {
		add("epic_stories", func(t *testing.T, o string, rc int) {
			var lines []string // one path a line, as bash prints them; a path may hold a space
			if o != "" {
				lines = strings.Split(strings.TrimSuffix(o, "\n"), "\n")
			}
			got := epicSlugs(lines)
			goGot, _ := b.EpicStories(tc.Epic)
			if rc != 0 || !slices.Equal(got, tc.Want) || !slices.Equal(epicSlugs(goGot), got) {
				t.Errorf("epic_stories %q (%s): bash printed %q, exit %d; recorded %q; Go gave %q", tc.Epic, tc.Why, got, rc, tc.Want, epicSlugs(goGot))
			}
		}, tc.Epic)
	}
	for _, tc := range c.HasStories {
		add("epic_has_stories", func(t *testing.T, _ string, rc int) {
			goGot, _ := b.EpicHasStories(tc.Epic, tc.But)
			if yes(rc) != tc.Want || goGot != yes(rc) {
				t.Errorf("epic_has_stories %q %q (%s): bash exited %d; recorded %v; Go gave %v", tc.Epic, tc.But, tc.Why, rc, tc.Want, goGot)
			}
		}, tc.Epic, tc.But)
	}
	for _, tc := range c.Built {
		add("epic_built", func(t *testing.T, _ string, rc int) {
			goGot, _ := b.EpicBuilt(tc.Epic)
			if yes(rc) != tc.Want || goGot != yes(rc) {
				t.Errorf("epic_built %q (%s): bash exited %d; recorded %v; Go gave %v", tc.Epic, tc.Why, rc, tc.Want, goGot)
			}
		}, tc.Epic)
	}
	for _, tc := range c.Stale {
		add("epic_report_stale", func(t *testing.T, _ string, rc int) {
			if goGot := b.EpicReportStale(tc.Epic); yes(rc) != tc.Want || goGot != yes(rc) {
				t.Errorf("epic_report_stale %q (%s): bash exited %d; recorded %v; Go gave %v", tc.Epic, tc.Why, rc, tc.Want, goGot)
			}
		}, tc.Epic)
	}
	for _, tc := range c.Tree {
		add("worktree_for", func(t *testing.T, o string, rc int) {
			got, want := strings.TrimSuffix(o, "\n"), f.epicExpand(tc.Want)
			if goGot := WorktreeFor(f.epicExpand(tc.Repo), tc.Slug); rc != 0 || got != want || goGot != got {
				t.Errorf("worktree_for %q %q: bash printed %q, exit %d; recorded %q; Go gave %q", tc.Repo, tc.Slug, got, rc, want, goGot)
			}
		}, f.epicExpand(tc.Repo), tc.Slug)
	}
	for _, tc := range c.HLDPR {
		add("hld_pr_open", func(t *testing.T, _ string, rc int) {
			if goGot := HLDPROpen(store.Files{}, f.project, tc.HLD, tc.Kind); yes(rc) != tc.Want || goGot != yes(rc) {
				t.Errorf("hld_pr_open %q %q (%s): bash exited %d; recorded %v; Go gave %v", tc.HLD, tc.Kind, tc.Why, rc, tc.Want, goGot)
			}
		}, tc.HLD, tc.Kind)
	}
	for _, tc := range c.Report {
		add("conductor_report", func(t *testing.T, o string, rc int) {
			got, want := strings.TrimSuffix(o, "\n"), f.epicExpand(tc.Want)
			if goGot := ConductorReport(f.project, epicConductStubFn, tc.Agent); rc != 0 || got != want || goGot != got {
				t.Errorf("conductor_report %q: bash printed %q, exit %d; recorded %q; Go gave %q", tc.Agent, got, rc, want, goGot)
			}
		}, tc.Agent)
	}
	for _, tc := range c.Repo {
		add("repo_dir", func(t *testing.T, o string, rc int) {
			// repo_dir prints the folder, or on a failure why there is none, and exits 1.
			want, wantRC := f.epicExpand(tc.Want), 0
			if tc.Err != "" {
				want, wantRC = f.epicExpand(tc.Err), 1
			}
			goGot, err := base.RepoDir(store.Files{}, f.project, f.root, tc.Name)
			if err != nil {
				goGot = err.Error()
			}
			if got := strings.TrimSuffix(o, "\n"); rc != wantRC || got != want || goGot != got {
				t.Errorf("repo_dir %q (%s): bash printed %q, exit %d; recorded %q, exit %d; Go gave %q", tc.Name, tc.Why, got, rc, want, wantRC, goGot)
			}
		}, tc.Name)
	}
	return out
}

// TestEpicCompare runs each bash function over the fixture beside the Go. It goes red when bash and
// the Go answer a case differently, or when bash no longer gives the recorded want: a rule changed on
// one side only. A function bash no longer has skips its cases (a subtest each). It reads swarm.sh,
// the bin/ folders it copies and cases.json with os.ReadFile, so go test's cache keys on them.
func TestEpicCompare(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	checkout, err := filepath.Abs(epicCheckout)
	if err != nil {
		t.Fatal(err)
	}
	f := epicBuild(t)
	c := epicReadCases(t)
	tmp := t.TempDir()
	bin := epicBinary(t, checkout, tmp)
	loader := epicLoader(t, checkout, tmp+"/loader")
	outDir := tmp + "/out"
	epicMkdir(t, outDir)
	cases := epicBashCases(f, c)
	args := []string{"-c", epicRunner, "_", loader, outDir}
	for _, bc := range cases {
		args = append(append(args, bc.fn, strconv.Itoa(len(bc.args))), bc.args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), epicCompareBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	cmd.Dir, cmd.Env = f.project, epicBashEnv(f.project, bin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	for i, bc := range cases {
		t.Run(bc.fn, func(t *testing.T) {
			rcText, err := os.ReadFile(outDir + "/" + strconv.Itoa(i) + ".rc")
			if err != nil {
				t.Fatalf("case %d: no exit status: %v\n%s", i, err, stderr.String())
			}
			if strings.TrimSpace(string(rcText)) == epicSkip {
				t.Skipf("bash has no %s: its cases run on cases.json alone (TestEpicReads)", bc.fn)
			}
			rc, err := strconv.Atoi(strings.TrimSpace(string(rcText)))
			if err != nil {
				t.Fatalf("case %d: exit status %q", i, rcText)
			}
			out, _ := os.ReadFile(outDir + "/" + strconv.Itoa(i) + ".out")
			bc.check(t, string(out), rc)
		})
	}
}
