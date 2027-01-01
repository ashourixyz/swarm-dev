package shim

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/ghenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ghShimTestRun is one call the fake Through got: gh's arguments, the variables gh would inherit, and
// whether its stdout was the shim's own.
type ghShimTestRun struct {
	args      string
	env       string
	ownStdout bool
}

// ghShimTestThrough is a gh that answers a call with -i from replies, in turn, and any other with
// plain, its code exit; err fails every run as an sh that cannot start.
type ghShimTestThrough struct {
	t       *testing.T
	stdout  *os.File
	replies []string
	plain   string
	exit    int
	err     error
	runs    []ghShimTestRun
}

func (g *ghShimTestThrough) Through(_ string, args []string, files iface.GhFiles) (iface.GhExit, error) {
	env := []string{}
	// The names are written out, so one dropped from ghShimAgentVars shows here.
	for _, name := range []string{ghShimDepth, "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "AI_AGENT"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	g.runs = append(g.runs, ghShimTestRun{strings.Join(args, " "), strings.Join(env, " "), files.Stdout == g.stdout})
	if g.err != nil {
		return iface.GhExit{}, g.err
	}
	out := g.plain
	if args[len(args)-1] == "-i" || strings.HasPrefix(args[len(args)-1], "If-None-Match:") {
		if len(g.replies) == 0 {
			g.t.Errorf("a conditional run with no reply left: %q", args)
			return iface.GhExit{Code: 1}, nil
		}
		out, g.replies = g.replies[0], g.replies[1:]
	}
	if _, err := files.Stdout.WriteString(out); err != nil {
		g.t.Fatal(err)
	}
	return iface.GhExit{Code: g.exit}, nil
}

// ghShimTestSetup makes a real gh on PATH for RealGh, the shim's stdout and stderr, and its log, and
// clears every variable the shim reads.
func ghShimTestSetup(t *testing.T) (ghShimDeps, *ghShimTestThrough, string) {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	ghShimTestMust(t, os.MkdirAll(bin, 0o755))
	ghShimTestMust(t, os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", bin)
	for _, name := range []string{EnvEtag, EnvRate, agentenv.SwarmGhCaller, agentenv.SwarmAgent, agentenv.SwarmGhVia,
		ghShimDepth, ghShimTrimEvery, ghShimLogKeep, ghenv.API, "GH_HOST", "GH_REPO", "SWARM_DASH_NOW"} {
		t.Setenv(name, "")
		ghShimTestMust(t, os.Unsetenv(name))
	}
	t.Setenv(agentenv.SwarmGhLog, filepath.Join(root, "gh-calls.tsv"))
	files := iface.GhFiles{}
	for _, f := range []**os.File{&files.Stdin, &files.Stdout, &files.Stderr} {
		var err error
		*f, err = os.CreateTemp(root, "std")
		ghShimTestMust(t, err)
		t.Cleanup(func() { _ = (*f).Close() })
	}
	g := &ghShimTestThrough{t: t, stdout: files.Stdout}
	never := func(int, uint64) bool { return false }
	return ghShimDeps{store: store.Files{}, through: g, repo: git.Repo{}, files: files, pid: 42, chance: never}, g, root
}

func ghShimTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ghShimTestRead is what the shim printed on f since the last read, and the log's lines past their time.
func ghShimTestRead(t *testing.T, f *os.File, root string) (string, []string) {
	t.Helper()
	out, err := os.ReadFile(f.Name())
	ghShimTestMust(t, err)
	ghShimTestMust(t, f.Truncate(0))
	_, err = f.Seek(0, 0)
	ghShimTestMust(t, err)
	data, _ := os.ReadFile(filepath.Join(root, "gh-calls.tsv"))
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if _, rest, ok := strings.Cut(l, "\t"); ok {
			lines = append(lines, rest)
		}
	}
	return string(out), lines
}

// If the entry ran gh with the agent variables or without the raised depth, logged the wrong code, or
// stopped passing the caller's own stdout to a plain call, this would fail.
func TestGhShimPlain(t *testing.T) {
	d, g, root := ghShimTestSetup(t)
	g.plain, g.exit = "answer\n", 3
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
	t.Setenv("AI_AGENT", "claude")
	t.Setenv(ghShimDepth, "2")
	t.Setenv(agentenv.SwarmGhCaller, "b1")
	if code := ghShim(d, "/no/such/shim", []string{"pr", "view", "12"}); code != 3 {
		t.Errorf("exit = %d, want gh's 3", code)
	}
	out, lines := ghShimTestRead(t, d.files.Stdout, root)
	want := []ghShimTestRun{{"pr view 12", ghShimDepth + "=3", true}}
	if out != "answer\n" || strings.Join(lines, "|") != "b1\t-\tpr view\tgraphql\t-\t3" || len(g.runs) != 1 || g.runs[0] != want[0] {
		t.Errorf("out %q, log %q, runs %+v; want answer, b1's pr view line with 3, %+v", out, lines, g.runs, want)
	}
}

// If a log that cannot be written, or trimmed, failed the call or said so, this would fail.
func TestGhShimUnwritableLog(t *testing.T) {
	d, g, root := ghShimTestSetup(t)
	g.plain = "answer\n"
	d.chance = func(int, uint64) bool { return true }
	t.Setenv(agentenv.SwarmGhLog, filepath.Join(root, "no", "such", "folder", "log"))
	code := ghShim(d, "/no/such/shim", []string{"auth", "status"})
	out, _ := ghShimTestRead(t, d.files.Stdout, root)
	stderr, _ := ghShimTestRead(t, d.files.Stderr, root)
	if code != 0 || out != "answer\n" || stderr != "" || len(g.runs) != 1 {
		t.Errorf("exit %d, out %q, stderr %q, gh runs %d; want 0, gh's answer, nothing, 1", code, out, stderr, len(g.runs))
	}
}

// If a conditional read stopped keeping a 200, sending its ETag, serving a 304 from the kept answer
// with exit 0 and budget 304, or writing the REST line, this would fail.
func TestGhShimConditional(t *testing.T) {
	d, g, root := ghShimTestSetup(t)
	t.Setenv(EnvEtag, filepath.Join(root, "gh-etag"))
	t.Setenv(EnvRate, filepath.Join(root, "gh-rate"))
	rate := "X-Ratelimit-Remaining: 4999\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Reset: 1700000300\r\n"
	g.replies = []string{
		"HTTP/2.0 200 OK\r\nEtag: \"e1\"\r\n" + rate + "\r\n{\"v\":1}\n",
		"HTTP/2.0 304 Not Modified\r\nEtag: \"e1\"\r\n" + rate + "\r\n",
	}
	args := []string{"api", "repos/o/r/pulls/7"}
	var outs []string
	for i, wantCode := range []int{0, 0} {
		g.exit = i // the 304's gh exits 1 as gh does; the shim serves it with 0
		if code := ghShim(d, "/no/such/shim", args); code != wantCode {
			t.Errorf("call %d: exit = %d, want %d", i+1, code, wantCode)
		}
		out, _ := ghShimTestRead(t, d.files.Stdout, root)
		outs = append(outs, out)
	}
	_, lines := ghShimTestRead(t, d.files.Stdout, root)
	rateFile, _ := os.ReadFile(filepath.Join(root, "gh-rate"))
	gotRuns := []string{g.runs[0].args, g.runs[1].args}
	wantRuns := []string{"api repos/o/r/pulls/7 -i", "api repos/o/r/pulls/7 -i -H If-None-Match: \"e1\""}
	if strings.Join(outs, "|") != "{\"v\":1}\n|{\"v\":1}\n" || strings.Join(gotRuns, "|") != strings.Join(wantRuns, "|") ||
		strings.Join(lines, "|") != "-\t-\tapi repos/o/r/pulls/:id\trest\t-\t0|-\t-\tapi repos/o/r/pulls/:id\t304\t-\t0" ||
		string(rateFile) != "4999 5000 1700000300\n" {
		t.Errorf("outs %q, runs %q, log %q, rate %q", outs, gotRuns, lines, rateFile)
	}
	left, _ := filepath.Glob(filepath.Join(root, "gh-etag", ".42.*"))
	if len(left) != 0 {
		t.Errorf("temp files left: %q", left)
	}
}

// If a many-page answer were printed as -i gave it, not run again plainly, or its file not marked so
// the next call runs plainly at once, this would fail.
func TestGhShimPaged(t *testing.T) {
	d, g, root := ghShimTestSetup(t)
	t.Setenv(EnvEtag, filepath.Join(root, "gh-etag"))
	g.replies = []string{"HTTP/2.0 200 OK\r\nEtag: \"p1\"\r\nLink: <x?page=2>; rel=\"next\"\r\n\r\n[1]\n"}
	g.plain = "[1][2]\n"
	args := []string{"api", "--paginate", "repos/o/r/things"}
	for range 2 {
		if code := ghShim(d, "/no/such/shim", args); code != 0 {
			t.Errorf("exit = %d, want 0", code)
		}
	}
	out, _ := ghShimTestRead(t, d.files.Stdout, root)
	var runs []string
	for _, r := range g.runs {
		runs = append(runs, r.args)
	}
	want := "api --paginate repos/o/r/things -i|api --paginate repos/o/r/things|api --paginate repos/o/r/things"
	if out != "[1][2]\n[1][2]\n" || strings.Join(runs, "|") != want {
		t.Errorf("out %q, runs %q; want the plain answer twice and runs %q", out, runs, want)
	}
}

// If the entry ran gh past a refusal or with no gh on PATH, or lost an sh that cannot start, these
// would fail.
func TestGhShimRefusals(t *testing.T) {
	for _, c := range []struct {
		name, depth, path string
		err               error
		code              int
		line              string
	}{
		{"deep", "4", "", nil, ghShimRefused, "gh: shims are running inside one another 4 deep"},
		{"no gh", "", "/no/such/folder", nil, ghShimNoGh, "gh: command not found"},
		{"no sh", "", "", errors.New("fork failed"), ghShimCannotRun, "gh: fork failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, g, root := ghShimTestSetup(t)
			g.err = c.err
			t.Setenv(ghShimDepth, c.depth)
			if c.path != "" {
				t.Setenv("PATH", c.path)
			}
			code := ghShim(d, "/no/such/shim", []string{"pr", "list"})
			stderr, lines := ghShimTestRead(t, d.files.Stderr, root)
			ran := len(g.runs)
			if c.err != nil {
				ran--
			}
			if code != c.code || !strings.HasPrefix(stderr, c.line) || ran != 0 || (c.err == nil) != (len(lines) == 0) {
				t.Errorf("exit %d, stderr %q, gh runs %d, log %q; want %d, %q, none, a line only for a run",
					code, stderr, len(g.runs), lines, c.code, c.line)
			}
		})
	}
}

// If the entry stopped passing its first argument to Refuse as the shim itself, this would fail.
func TestGhShimSelf(t *testing.T) {
	d, g, _ := ghShimTestSetup(t)
	self := filepath.Join(filepath.SplitList(os.Getenv("PATH"))[0], "gh")
	code := ghShim(d, self, []string{"pr", "list"})
	stderr, _ := os.ReadFile(d.files.Stderr.Name())
	if code != ghShimRefused || !strings.Contains(string(stderr), "is this shim itself ("+self+")") || len(g.runs) != 0 {
		t.Errorf("exit %d, stderr %q, gh runs %d; want 1 naming %s and no run", code, stderr, len(g.runs), self)
	}
}

// If ghShimWhole took a sign, a leading zero, 0 or a word, as bash's ^[1-9][0-9]*$ does not, this
// would fail.
func TestGhShimWhole(t *testing.T) {
	for v, want := range map[string]int{"": 7, "5": 5, "1000": 1000, "0": 7, "05": 7, "+5": 7, "-5": 7, "x": 7, " 5": 7} {
		t.Setenv(ghShimTrimEvery, v)
		if got := ghShimWhole(ghShimTrimEvery, 7); got != want {
			t.Errorf("ghShimWhole(%q) = %d, want %d", v, got, want)
		}
	}
}
