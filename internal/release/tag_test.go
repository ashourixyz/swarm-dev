package release

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// tagJSON holds Tag's cases, each want recorded from bin/lib/merge.sh's release_tag under bash 3.2
// on the fixture tagBuild makes, and that fixture's commit SHAs in the recording run, which docs.json's
// cases read too. A fixture that no longer builds the same commits fails before any case runs.
const tagJSON = "testdata/tag.json"

// tagFixtureEnv, when set, names a folder TestTag builds the fixture in and keeps, with its SHAs in
// shas.tsv there, for the recording run: it then checks nothing.
const tagFixtureEnv = "TAG_FIXTURE"

// tagMissing is a SHA no fixture object has.
const tagMissing = "0123456789abcdef0123456789abcdef01234567"

type tagCase struct {
	Name     string `json:"name"`
	NoOrigin bool   `json:"no_origin,omitempty"` // run in the repo whose origin cannot be read
	Base     string `json:"base"`
	Commit   string `json:"commit"` // the fixture commit RELEASE_BASE is
	Version  string `json:"version"`
	Hint     string `json:"hint"`
	WantSHA  string `json:"want_sha"`
	WantWhy  string `json:"want_why"`
}

type tagData struct {
	Commits map[string]string `json:"commits"`
	Cases   []tagCase         `json:"cases"`
}

// tagFixture is the project's clone, with origin a bare repo beside it, and a repo whose origin
// names no repo at all.
type tagFixture struct {
	proj     *nonfixRulesRepo
	noOrigin string
}

// tagRead reads tagJSON, failing the test when it has no cases or commits, or a case has no want.
func tagRead(t *testing.T) tagData {
	t.Helper()
	b, err := os.ReadFile(tagJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d tagData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", tagJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", tagJSON, len(d.Cases), len(d.Commits))
	}
	for _, c := range d.Cases {
		if c.WantSHA == "" && c.WantWhy == "" {
			t.Fatalf("%s: case %q has no recorded want", tagJSON, c.Name)
		}
	}
	return d
}

// tagBuild makes the fixture under root. main is one commit per docs case, each changing the paths
// the case diffs; origin has v1.0.0, a lightweight tag at init, v1.1.0, an annotated tag at bin, and
// v0.9.0 at a commit on side, which is not on main.
func tagBuild(t *testing.T, root string) *tagFixture {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := nonfixRulesEnv(cfg)
	origin := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "origin.git"), env: env}
	none := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "noorigin"), env: env}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: env, shas: map[string]string{}}
	for _, r := range []*nonfixRulesRepo{origin, none, f} {
		if err := os.MkdirAll(r.dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	origin.git("init", "-q", "--bare")
	none.git("init", "-q")
	none.git("remote", "add", "origin", filepath.Join(root, "missing.git"))
	f.git("init", "-q")
	for _, p := range []string{"README.md", "AGENTS.md", "docs/guide.md", "docs/stories/README.md", "docs/retros/v0.md",
		"bin/a", "commands/x.md", "hooks/h", "cmd/c.go", "internal/i.go", "go.mod", "other/o"} {
		f.write(p, p+"\n")
	}
	f.commit("init")
	f.git("tag", "v1.0.0")
	tagCommits(f)
	f.git("tag", "-a", "-m", "v1.1.0", "v1.1.0", f.shas["bin"])
	f.tick++
	side := f.git("commit-tree", "-p", f.shas["init"], "-m", "side", f.shas["init"]+"^{tree}")
	f.shas["side"], f.order = side, append(f.order, "side")
	f.git("branch", "side", side)
	f.git("tag", "v0.9.0", side)
	f.git("remote", "add", "origin", origin.dir)
	f.git("push", "-q", "origin", "main", "side", "--tags")
	return &tagFixture{proj: f, noOrigin: none.dir}
}

// tagCommits makes main's commits after init, each named for what the docs case on it diffs.
func tagCommits(f *nonfixRulesRepo) {
	for _, c := range []struct {
		name  string
		paths []string
	}{
		{"bin", []string{"bin/a"}},
		{"bindoc", []string{"bin/a", "docs/guide.md"}},
		{"nocode", []string{"other/o"}},
		{"cmd", []string{"commands/x.md"}},
		{"cmdsub", []string{"commands/sub/x.md"}},
		{"cmdhook", []string{"commands/y.md", "hooks/h"}},
		{"cmdutf", []string{"commands/é.md"}},
		{"gotree", []string{"internal/i.go", "go.mod"}},
		{"board", []string{"bin/a", "docs/stories/s.md", "docs/epics/e.md", "docs/hld/h.md", "docs/Board.base", "docs/.obsidian/x.json", "docs/retros/v1.md"}},
		{"retrosh", []string{"bin/a", "docs/retros/x.sh"}},
	} {
		for _, p := range c.paths {
			f.write(p, c.name+"\n")
		}
		f.commit(c.name)
	}
}

// tagFixtureFor builds the fixture in a temp dir and checks it made the recorded commits.
func tagFixtureFor(t *testing.T, commits map[string]string) *tagFixture {
	t.Helper()
	fx := tagBuild(t, t.TempDir())
	for name, want := range commits {
		if got := fx.proj.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(fx.proj.shas) != len(commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(fx.proj.shas), len(commits))
	}
	return fx
}

// tagSetup is the test's git environment, set for its rest: no GIT_ variable from the caller, and git
// reading no config but one of its own, as the recording run read only the fixture's.
func tagSetup(t *testing.T) {
	t.Helper()
	nonfixRulesUnsetGit(t)
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(cfg, []byte("[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// tagRecordFixture builds the fixture in root and keeps it, for the recording run, with shas.tsv:
// each commit's name and SHA, a tab between, oldest first.
func tagRecordFixture(t *testing.T, root string) {
	t.Helper()
	fx := tagBuild(t, root)
	var b strings.Builder
	for _, n := range fx.proj.order {
		b.WriteString(n + "\t" + fx.proj.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tagCallRepo is the real git, but a call whose args match cut is cut as a git past gitBound is. It
// keeps each call it was given.
type tagCallRepo struct {
	git.Repo
	cut   func(args []string) bool
	calls *[]iface.GitCall
}

func (r tagCallRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.calls = append(*r.calls, call)
	if r.cut != nil && r.cut(call.Args) {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// tagCheckCalls fails t for any call that ran outside dir, past gitBound or with stdin.
func tagCheckCalls(t *testing.T, name, dir string, calls []iface.GitCall) {
	t.Helper()
	for _, call := range calls {
		if call.Bound != gitBound || call.Dir != dir || call.Stdin != "" {
			t.Errorf("case %s: git %q ran in %q within %v with stdin %q; want %q within %v, no stdin",
				name, call.Args, call.Dir, call.Bound, call.Stdin, dir, gitBound)
		}
	}
}

// TestTag runs Tag over every recorded case, each answer as bash's release_tag gave it: a lightweight
// tag's commit, an annotated tag's peeled commit (never its tag object), no tag on origin, origin
// unreadable, and a tag off the base, the hint after each refusal that takes one. It goes red when Tag
// takes the tag object's SHA, reads a tag only this clone has, or names the wrong why. Each git call
// runs in the project within gitBound. The cut subtest checks a merge-base check cut at gitBound reads
// as the tag off the base, the line bash gives when that check fails.
func TestTag(t *testing.T) {
	tagSetup(t)
	if root := os.Getenv(tagFixtureEnv); root != "" {
		tagRecordFixture(t, root)
		return
	}
	data := tagRead(t)
	fx := tagFixtureFor(t, data.Commits)
	for _, c := range data.Cases {
		dir := fx.proj.dir
		if c.NoOrigin {
			dir = fx.noOrigin
		}
		var calls []iface.GitCall
		d := Deps{Repo: tagCallRepo{calls: &calls}, ProjectDir: dir}
		sha, err := d.Tag(c.Base, fx.proj.shas[c.Commit], c.Version, c.Hint)
		why := ""
		if err != nil {
			why = err.Error()
		}
		if sha != c.WantSHA || why != c.WantWhy {
			t.Errorf("case %s: got %q, %q; want %q, %q", c.Name, sha, why, c.WantSHA, c.WantWhy)
		}
		if !slices.ContainsFunc(calls, func(g iface.GitCall) bool { return slices.Contains(g.Args, "ls-remote") }) {
			t.Errorf("case %s: Tag read no ls-remote", c.Name)
		}
		tagCheckCalls(t, c.Name, dir, calls)
	}
	t.Run("cut", func(t *testing.T) {
		var calls []iface.GitCall
		cut := func(a []string) bool { return slices.Contains(a, "merge-base") }
		d := Deps{Repo: tagCallRepo{cut: cut, calls: &calls}, ProjectDir: fx.proj.dir}
		sha, err := d.Tag("main", fx.proj.shas["retrosh"], "1.0.0", "!")
		want := "the tag v1.0.0 is not on origin/main, so the changes since it are unknown: retag v1.0.0 on main!"
		if sha != "" || err == nil || err.Error() != want {
			t.Errorf("merge-base cut: got %q, %v; want the error %q", sha, err, want)
		}
	})
}
