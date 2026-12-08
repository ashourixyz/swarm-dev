package allowrule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// casesDir holds one folder per case: user.json, shared.json and local.json, each optional, become the
// user's, the project's shared and its local settings file; origin, optional, is the URL git remote
// get-url origin prints; and allowed is the exit code bash's merge_allowed gave on that case, recorded
// through swarm.sh init's merge-rule step before the port deleted it (0: allowed).
const casesDir = "testdata"

// wantCases is how many case folders casesDir holds.
const wantCases = 28

// The case files, by where they go.
var caseFiles = map[string]func(cc, proj string) string{
	"user.json":   func(cc, _ string) string { return filepath.Join(cc, "settings.json") },
	"shared.json": func(_, proj string) string { return filepath.Join(proj, ".claude", "settings.json") },
	"local.json":  func(_, proj string) string { return filepath.Join(proj, ".claude", "settings.local.json") },
}

// doubleRanSigner is the panic of a Repo double's RunSigner and LookPath: no double runs a signer
// program or reads PATH, so a call fails its test.
const doubleRanSigner = "a test double ran a signer program or read PATH"

// originRepo stands in for git: it prints url as git remote get-url origin does, or, with has false,
// exits 2 as git does for a project with no origin. It records each call.
type originRepo struct {
	url   string
	has   bool
	calls []iface.GitCall
}

func (r *originRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, call)
	if !r.has {
		return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
	}
	return iface.GitResult{Stdout: r.url + "\n"}, nil
}

func (*originRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (*originRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (*originRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// project makes a config dir and a project under a new temp folder, and returns a Reader over them
// with repo as its git.
func project(t *testing.T, repo iface.Repo) Reader {
	t.Helper()
	root := t.TempDir()
	r := Reader{Store: store.Files{}, Repo: repo, ConfigDir: filepath.Join(root, "cc"), Project: filepath.Join(root, "p")}
	for _, d := range []string{r.ConfigDir, filepath.Join(r.Project, ".claude")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// If someone changes how a rule, a settings file or the origin is read (the Bash( ) form, the :*
// suffix, the all-* refusal, the forms or the two probes, the UTF-8 or JSON reading, the
// permissions and allow lookups, or the origin's pattern), a case's answer stops being the one bash's
// merge_allowed gave, and this goes red naming the case.
func TestAllowedAsTheBashRecorded(t *testing.T) {
	dirs, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(casesDir, d.Name())
		want, err := os.ReadFile(filepath.Join(dir, "allowed"))
		if err != nil {
			t.Fatalf("%s: no recorded answer: %v", d.Name(), err)
		}
		repo := &originRepo{}
		if url, err := os.ReadFile(filepath.Join(dir, "origin")); err == nil {
			repo.url, repo.has = string(url), true
		}
		r := project(t, repo)
		for name, where := range caseFiles {
			if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				write(t, where(r.ConfigDir, r.Project), data)
			}
		}
		if got := r.Allowed(); got != (strings.TrimSpace(string(want)) == "0") {
			t.Errorf("%s: Allowed() = %v, but the bash's merge_allowed exited %s", d.Name(), got, strings.TrimSpace(string(want)))
		}
		ran++
	}
	// A lost folder must not pass by running less.
	if ran < wantCases {
		t.Errorf("ran %d cases from %s, want all %d", ran, casesDir, wantCases)
	}
}

// A settings file that is not UTF-8 made open(..., encoding="utf-8") raise UnicodeDecodeError, a
// ValueError the Python caught, so the file counted as no rule, though it held the rule (recorded on
// the bash: merge_allowed exited 1). Its bytes are built here, not kept under casesDir, since the
// tests that scan the tree with awk stop on a byte that is not UTF-8. If someone drops the UTF-8
// check, the rule is read past the bad byte and this goes red.
func TestAllowedNotUTF8(t *testing.T) {
	r := project(t, &originRepo{})
	write(t, r.Files()[0], []byte(`{"permissions": {"allow": ["Bash(swarm.sh merge *)", "`+"\xff"+`"]}}`+"\n"))
	if r.Allowed() {
		t.Error("Allowed() with a user file holding the rule and a byte that is not UTF-8 = true, but the bash's merge_allowed exited 1")
	}
}

// A file nested past every python3's limit made the Python raise RecursionError, which nothing
// caught, so merge_allowed exited 1 whatever the other files held (recorded on the bash beside a
// local file holding the rule). If someone skips such a file as broken instead, the rule in the local
// file counts and this goes red.
func TestAllowedTooDeep(t *testing.T) {
	const depth = 200000
	r := project(t, &originRepo{})
	write(t, r.Files()[0], []byte(`{"x": `+strings.Repeat("[", depth)+strings.Repeat("]", depth)+"}\n"))
	write(t, r.Files()[2], []byte(`{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}}`+"\n"))
	if r.Allowed() {
		t.Error("Allowed() with a user file nested 200000 deep = true, but the bash's merge_allowed exited 1")
	}
}

// If the files change order, lose one, or are joined in a way that cleans the path (a trailing / on
// the config dir, as bash's "${dir}/settings.json" keeps it), this goes red.
func TestFiles(t *testing.T) {
	r := Reader{ConfigDir: "/home/u/.claude/", Project: "/w/p"}
	want := []string{"/home/u/.claude//settings.json", "/w/p/.claude/settings.json", "/w/p/.claude/settings.local.json"}
	if got := r.Files(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Files() = %q, want %q", got, want)
	}
}

// Stop's line is merge_rule_stop's, written out here so a change to the Go's goes red. If Stop reads
// the files under merge = human (it would ask git, which it must not), stops under merge = human, or
// does not stop under merge = agent with no rule, this goes red. A config dir inside the project is
// named by its path under the project, as bash's ${f#"${PROJECT_DIR}/"} named it.
func TestStop(t *testing.T) {
	repo := &originRepo{}
	r := project(t, repo)
	line, stop := r.Stop("human")
	if stop || line != "" || len(repo.calls) != 0 {
		t.Errorf("Stop(human) = %q, %v with %d git calls; want no line, false and none", line, stop, len(repo.calls))
	}
	line, stop = r.Stop("agent")
	want := "no conductor started: merge = agent and no allow rule for swarm.sh merge in " + r.ConfigDir +
		"/settings.json, .claude/settings.json, .claude/settings.local.json; add \"Bash(swarm.sh merge *)\" to permissions.allow in one of them (swarm.sh init checks it)"
	if !stop || line != want {
		t.Errorf("Stop(agent) with no rule = %q, %v; want %q, true", line, stop, want)
	}
	inner := r
	inner.ConfigDir = filepath.Join(r.Project, "cc")
	if line, _ := inner.Stop("agent"); !strings.Contains(line, " in cc/settings.json, .claude/settings.json,") {
		t.Errorf("Stop(agent) with the config dir in the project = %q; want it named cc/settings.json", line)
	}
	write(t, r.Files()[1], []byte(`{"permissions": {"allow": ["`+Rule+`"]}}`))
	if line, stop := r.Stop("agent"); stop || line != "" {
		t.Errorf("Stop(agent) with the rule = %q, %v; want no line, false", line, stop)
	}
}

// If the origin is read from anywhere but git remote get-url origin in the project, with a bound, or
// a git that fails or runs past its bound is read as a GitHub origin, this goes red.
func TestOrigin(t *testing.T) {
	repo := &originRepo{url: "git@github.com:acme/widgets.git", has: true}
	r := project(t, repo)
	if got := r.origin(); got != [2]string{"acme", "widgets"} {
		t.Errorf("origin() of an ssh URL = %q, want acme/widgets", got)
	}
	if len(repo.calls) != 1 || repo.calls[0].Dir != r.Project || repo.calls[0].Bound <= 0 ||
		strings.Join(repo.calls[0].Args, " ") != "remote get-url origin" {
		t.Errorf("git calls = %+v; want one bounded git -C %s remote get-url origin", repo.calls, r.Project)
	}
	for _, res := range []iface.GitResult{
		{Stdout: "https://github.com/acme/widgets\n", Code: 1},
		{Stdout: "https://github.com/acme/widgets\n", TimedOut: true},
	} {
		r.Repo = fixedRepo(res)
		if got := r.origin(); got != noOrigin {
			t.Errorf("origin() of git %+v = %q, want o/r", res, got)
		}
	}
}

// fixedRepo is a git that gives one result to every call.
type fixedRepo iface.GitResult

func (f fixedRepo) Run(iface.GitCall) (iface.GitResult, error)           { return iface.GitResult(f), nil }
func (fixedRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (fixedRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (fixedRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// If the matcher stops matching the whole command (a prefix or a piece out of order passes), lets the
// first and last pieces overlap, or stops a * at a newline, a row goes red.
func TestGlobMatch(t *testing.T) {
	for _, c := range []struct {
		pat, s string
		want   bool
	}{
		{"swarm.sh merge *", "swarm.sh merge x", true},
		{"swarm.sh merge", "swarm.sh merge x", false},
		{"*merge", "swarm.sh merge x", false},
		{"a*b*c", "a-c-b", false},
		{"a*b*c", "abc", true},
		{"a**c", "ac", true},
		{"a*a", "a", false},
		{"x*y", "x\n\ny", true},
		{"swarm.sh merge *", "swarm.sh merge", false},
	} {
		if got := globMatch(c.pat, c.s); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", c.pat, c.s, got, c.want)
		}
	}
}
