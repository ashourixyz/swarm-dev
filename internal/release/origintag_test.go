package release

import (
	"errors"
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

// The stand-in origin's answers: two commits, an annotated tag's object, and origin's URL.
const (
	originTagsTestA      = "1111111111111111111111111111111111111111"
	originTagsTestB      = "2222222222222222222222222222222222222222"
	originTagsTestObject = "3333333333333333333333333333333333333333"
	originTagsTestURL    = "https://x-access-token:secret-token@github.com/o/r.git"
	originTagsTestKept   = "https://github.com/o/r.git"
)

// originTagsTestRepo answers the reads OriginTagRead makes: origin's URL, origin/<base>'s commit (base
// unless it is set), and ls-remote with out, or with code when it is not 0, or cut when cut is set.
// It keeps every call.
type originTagsTestRepo struct {
	out, base string
	code      int
	cut       bool
	calls     []iface.GitCall
	config    string // core.sshCommand, for originTagsSSHRepo
}

func (r *originTagsTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, call)
	switch call.Args[0] {
	case "remote":
		return iface.GitResult{Stdout: originTagsTestURL + "\n"}, nil
	case "rev-parse":
		base := r.base
		if base == "" {
			base = originTagsTestA
		}
		return iface.GitResult{Stdout: base + "\n"}, nil
	case "ls-remote":
		if r.cut {
			return iface.GitResult{Code: -9, TimedOut: true}, nil
		}
		return iface.GitResult{Code: r.code, Stdout: r.out}, nil
	}
	return iface.GitResult{Code: 1}, nil
}

func (*originTagsTestRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("the read runs no signer")
}
func (*originTagsTestRepo) LookPath(string) (string, error) { panic("the read looks up no program") }
func (*originTagsTestRepo) Probe(iface.Probe, time.Duration) (bool, error) {
	panic("the read probes nothing")
}

// lsRemotes is how many ls-remote calls r was given.
func (r *originTagsTestRepo) lsRemotes() int {
	n := 0
	for _, c := range r.calls {
		if c.Args[0] == "ls-remote" {
			n++
		}
	}
	return n
}

// TestReadOriginTags checks the one read of origin's tags against a stand-in git: a lightweight tag at
// its commit, an annotated tag at its peeled commit and never its tag object, no tags, and every
// failure (an exit, a cut, a git that cannot start, a line ls-remote should not give, no time left) as
// an error with no answer. The call asks origin for refs/tags/v*, never prompts (no credential prompt,
// ssh in batch mode), and runs within the bound passed in. It goes red if the peeled line stops
// winning, a failure reads as no tags, or the bound or either no-prompt setting is dropped.
func TestReadOriginTags(t *testing.T) {
	const bound = 7 * time.Second
	t.Setenv("GIT_SSH_COMMAND", "")
	for _, tc := range []struct {
		name string
		repo originTagsTestRepo
		want []OriginTag
		err  string
	}{
		{name: "a lightweight tag", repo: originTagsTestRepo{out: originTagsTestA + "\trefs/tags/v1.2.0\n"},
			want: []OriginTag{{Name: "v1.2.0", Commit: originTagsTestA}}},
		{name: "an annotated tag",
			repo: originTagsTestRepo{out: originTagsTestA + "\trefs/tags/v1.2.0\n" + originTagsTestObject + "\trefs/tags/v1.3.0\n" +
				originTagsTestB + "\trefs/tags/v1.3.0^{}\n"},
			want: []OriginTag{{Name: "v1.2.0", Commit: originTagsTestA}, {Name: "v1.3.0", Commit: originTagsTestB}}},
		{name: "no tags", repo: originTagsTestRepo{}, want: nil},
		{name: "an exit", repo: originTagsTestRepo{code: 128}, err: "git ls-remote origin refs/tags/v* exited 128"},
		{name: "a cut", repo: originTagsTestRepo{cut: true}, err: "git ls-remote origin refs/tags/v* ran past 7 s"},
		{name: "a line that is no tag", repo: originTagsTestRepo{out: originTagsTestA + "\trefs/heads/main\n"},
			err: "git ls-remote origin refs/tags/v* gave a line that is not <sha> TAB refs/tags/<name>"},
		{name: "a line with no sha", repo: originTagsTestRepo{out: "not-a-sha\trefs/tags/v1.2.0\n"},
			err: "git ls-remote origin refs/tags/v* gave a line that is not <sha> TAB refs/tags/<name>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := tc.repo
			got, err := ReadOriginTags(&repo, "/p", bound)
			if (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
				t.Fatalf("error %v, want %q", err, tc.err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("tags %+v, want %+v", got, tc.want)
			}
			want := iface.GitCall{Dir: "/p", Env: []string{"GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"},
				Bound: bound, Args: []string{"ls-remote", "origin", "refs/tags/v*"}}
			n := len(repo.calls)
			if n != 2 || !slices.Equal(repo.calls[0].Args, []string{"config", "core.sshCommand"}) ||
				repo.calls[1].Dir != want.Dir || repo.calls[1].Bound != want.Bound ||
				!slices.Equal(repo.calls[1].Env, want.Env) || !slices.Equal(repo.calls[1].Args, want.Args) {
				t.Errorf("git calls %+v, want git config core.sshCommand, then %+v", repo.calls, want)
			}
		})
	}
	t.Run("no time left", func(t *testing.T) {
		var repo originTagsTestRepo
		if _, err := ReadOriginTags(&repo, "/p", 0); err == nil || len(repo.calls) != 0 {
			t.Errorf("error %v and %d git calls, want an error and none", err, len(repo.calls))
		}
	})
	t.Run("the user's ssh command", func(t *testing.T) {
		for _, tc := range []struct{ env, config, want string }{
			{env: "ssh -i env-key", want: "ssh -i env-key -o BatchMode=yes"},
			{config: "ssh -i config-key\n", want: "ssh -i config-key -o BatchMode=yes"},
		} {
			t.Setenv("GIT_SSH_COMMAND", tc.env)
			repo := &originTagsSSHRepo{config: tc.config}
			if _, err := ReadOriginTags(repo, "/p", bound); err != nil {
				t.Fatal(err)
			}
			last := repo.calls[len(repo.calls)-1]
			if !slices.Contains(last.Env, "GIT_SSH_COMMAND="+tc.want) || tc.env != "" && len(repo.calls) != 1 {
				t.Errorf("env %q, core.sshCommand %q: git calls %+v, want ls-remote alone with GIT_SSH_COMMAND=%s where the env names one",
					tc.env, tc.config, repo.calls, tc.want)
			}
		}
	})
	t.Run("a git that cannot start", func(t *testing.T) {
		_, err := ReadOriginTags(originTagsNoStart{&originTagsTestRepo{}}, "/p", bound)
		if err == nil || !strings.HasPrefix(err.Error(), "git ls-remote origin refs/tags/v* could not start: ") {
			t.Errorf("error %v, want one that says git could not start", err)
		}
	})
}

// originTagsSSHRepo answers core.sshCommand with config, when it is set, and ls-remote with no tags.
type originTagsSSHRepo struct{ originTagsTestRepo }

func (r *originTagsSSHRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "config" && r.config != "" {
		r.calls = append(r.calls, call)
		return iface.GitResult{Stdout: r.config}, nil
	}
	return r.originTagsTestRepo.Run(call)
}

// originTagsNoStart is a git that never starts.
type originTagsNoStart struct{ *originTagsTestRepo }

func (originTagsNoStart) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{}, errors.New("no git")
}

// TestReadOriginTagsRealGit reads a real origin through the real git: a lightweight tag, and an
// annotated one pushed from another clone, so this clone never fetched its tag object. ls-remote's
// pattern must list the annotated tag's peeled line, or its commit would be the object's. It goes red
// if the pattern stops matching the ^{} line.
func TestReadOriginTagsRealGit(t *testing.T) {
	nonfixRulesUnsetGit(t)
	root := t.TempDir()
	env := nonfixRulesEnv(os.DevNull)
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(env, "GIT_AUTHOR_DATE=1768471200 +0000", "GIT_COMMITTER_DATE=1768471200 +0000",
			"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=tag.gpgSign", "GIT_CONFIG_VALUE_0=false",
			"GIT_CONFIG_KEY_1=commit.gpgSign", "GIT_CONFIG_VALUE_1=false")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin, proj, other := filepath.Join(root, "origin.git"), filepath.Join(root, "proj"), filepath.Join(root, "other")
	run(root, "init", "-q", "--bare", origin)
	run(root, "init", "-q", proj)
	run(proj, "commit", "-q", "--allow-empty", "-m", "one")
	run(proj, "tag", "v1.2.0")
	run(proj, "remote", "add", "origin", origin)
	run(proj, "push", "-q", "--tags", "origin", "HEAD:refs/heads/main")
	run(root, "clone", "-q", "-b", "main", origin, other)
	run(other, "commit", "-q", "--allow-empty", "-m", "two")
	run(other, "tag", "-a", "-m", "v1.3.0", "v1.3.0")
	run(other, "push", "-q", "--tags", "origin", "HEAD:refs/heads/main")
	lightweight, annotated := run(proj, "rev-parse", "HEAD"), run(other, "rev-parse", "HEAD")
	got, err := ReadOriginTags(git.Repo{}, proj, OriginTagsWait)
	want := []OriginTag{{Name: "v1.2.0", Commit: lightweight}, {Name: "v1.3.0", Commit: annotated}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("tags %+v, error %v; want %+v", got, err, want)
	}
}

// originTagsTestRead is an OriginTagRead over repo in a project at dir with .swarm/, the clock at now.
func originTagsTestRead(dir string, repo iface.Repo, now time.Time) *OriginTagRead {
	return &OriginTagRead{Repo: repo, Store: store.Files{}, Clock: func() time.Time { return now }, ProjectDir: dir}
}

// TestOriginTagReadKeeps checks the kept answer in .swarm/origin-tags: it holds origin's URL with its
// user and password left out, origin/<base>'s commit and each tag; a run under originTagsKeep after
// the file was written reads it, and one at originTagsKeep, or for another base commit, reads origin
// again. A failed read keeps nothing, so the next run reads again, while within one run its answer
// stands, so two steps make one read. With no .swarm/ nothing is kept. It goes red if a token reaches
// the file, a failure is kept, a stale or another base's answer is read, or one run reads twice.
func TestOriginTagReadKeeps(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, fixesSwarmDir), 0o755); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, fixesSwarmDir, originTagsFile)
	at := time.Unix(1768471200, 0)
	age := func() {
		t.Helper()
		if err := os.Chtimes(kept, at, at); err != nil {
			t.Fatal(err)
		}
	}
	repo := &originTagsTestRepo{out: originTagsTestA + "\trefs/tags/v1.2.0\n"}
	want := []OriginTag{{Name: "v1.2.0", Commit: originTagsTestA}}
	if got, err := originTagsTestRead(dir, repo, at).Tags("main"); err != nil || !slices.Equal(got, want) {
		t.Fatalf("first read: %+v, %v; want %+v", got, err, want)
	}
	b, err := os.ReadFile(kept)
	if wantFile := originTagsTestKept + "\n" + originTagsTestA + "\n" + originTagsTestA + " refs/tags/v1.2.0\n"; err != nil || string(b) != wantFile {
		t.Errorf("the kept file holds %q (%v), want %q", b, err, wantFile)
	}
	repo.out = originTagsTestB + "\trefs/tags/v1.3.0\n"
	age()
	if got, _ := originTagsTestRead(dir, repo, at.Add(originTagsKeep-time.Second)).Tags("main"); !slices.Equal(got, want) || repo.lsRemotes() != 1 {
		t.Errorf("a run %v after the keep read %+v with %d ls-remote calls, want the kept %+v and one call", originTagsKeep-time.Second, got, repo.lsRemotes(), want)
	}
	moved := []OriginTag{{Name: "v1.3.0", Commit: originTagsTestB}}
	if got, _ := originTagsTestRead(dir, repo, at.Add(originTagsKeep)).Tags("main"); !slices.Equal(got, moved) || repo.lsRemotes() != 2 {
		t.Errorf("a run %v after the keep read %+v with %d ls-remote calls, want origin's %+v and two calls", originTagsKeep, got, repo.lsRemotes(), moved)
	}
	age()
	repo.base, repo.out = originTagsTestB, originTagsTestA+"\trefs/tags/v1.2.0\n"
	if got, _ := originTagsTestRead(dir, repo, at).Tags("main"); !slices.Equal(got, want) || repo.lsRemotes() != 3 {
		t.Errorf("a run on another base commit read %+v with %d ls-remote calls, want origin's %+v and three calls", got, repo.lsRemotes(), want)
	}

	t.Run("a failed read", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, fixesSwarmDir), 0o755); err != nil {
			t.Fatal(err)
		}
		repo := &originTagsTestRepo{code: 128}
		run := originTagsTestRead(dir, repo, at)
		for i := range 2 {
			if got, err := run.Tags("main"); err == nil || got != nil {
				t.Errorf("call %d: %+v, %v; want no tags and an error", i+1, got, err)
			}
		}
		if repo.lsRemotes() != 1 {
			t.Errorf("one run made %d ls-remote calls, want one", repo.lsRemotes())
		}
		if _, err := os.Stat(filepath.Join(dir, fixesSwarmDir, originTagsFile)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a failed read left .swarm/%s (%v), want none", originTagsFile, err)
		}
		repo.code, repo.out = 0, originTagsTestA+"\trefs/tags/v1.2.0\n"
		if got, err := originTagsTestRead(dir, repo, at).Tags("main"); err != nil || !slices.Equal(got, want) || repo.lsRemotes() != 2 {
			t.Errorf("the next run read %+v, %v with %d ls-remote calls; want %+v and two calls", got, err, repo.lsRemotes(), want)
		}
	})

	t.Run("no .swarm", func(t *testing.T) {
		dir := t.TempDir()
		repo := &originTagsTestRepo{out: originTagsTestA + "\trefs/tags/v1.2.0\n"}
		if _, err := originTagsTestRead(dir, repo, at).Tags("main"); err != nil {
			t.Fatal(err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("the read wrote %v, want nothing with no .swarm/", entries)
		}
	})
}

// TestOriginTagReadBound checks the bound OriginTagRead hands ReadOriginTags: the time left to the
// report's deadline under a report, OriginTagsWait outside one, and no read at all once the deadline
// has passed. It goes red if the read stops keeping to the report's deadline, or runs unbounded
// outside one.
func TestOriginTagReadBound(t *testing.T) {
	now := time.Unix(1768471200, 0)
	for _, tc := range []struct {
		name  string
		end   time.Time
		bound time.Duration // 0 for no ls-remote
	}{
		{name: "outside a report", bound: OriginTagsWait},
		{name: "under a report", end: now.Add(42 * time.Second), bound: 42 * time.Second},
		{name: "past the report's deadline", end: now.Add(-time.Second)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &originTagsTestRepo{}
			read := &OriginTagRead{Repo: repo, Clock: func() time.Time { return now }, ProjectDir: "/p", End: tc.end}
			_, err := read.Tags("main")
			var bounds []time.Duration
			for _, c := range repo.calls {
				if c.Args[0] == "ls-remote" {
					bounds = append(bounds, c.Bound)
				}
			}
			switch {
			case tc.bound == 0 && (err == nil || len(bounds) != 0):
				t.Errorf("error %v and ls-remote bounds %v, want an error and no ls-remote", err, bounds)
			case tc.bound != 0 && (err != nil || !slices.Equal(bounds, []time.Duration{tc.bound})):
				t.Errorf("error %v and ls-remote bounds %v, want one within %v", err, bounds, tc.bound)
			}
		})
	}
}

// TestOriginTagsURL checks the URL the kept answer is keyed on: a user and password after a scheme's
// :// are left out, and a URL with no scheme is kept whole. It goes red if a token reaches the file.
func TestOriginTagsURL(t *testing.T) {
	for in, want := range map[string]string{
		originTagsTestURL:            originTagsTestKept,
		"https://github.com/o/r.git": "https://github.com/o/r.git",
		"ssh://git@github.com/o/r":   "ssh://github.com/o/r",
		"https://u:p@host":           "https://host",
		"git@github.com:o/r.git":     "git@github.com:o/r.git",
		"/tmp/origin.git":            "/tmp/origin.git",
		"file:///tmp/origin.git":     "file:///tmp/origin.git",
		"https://u@p@host/a@b/c":     "https://host/a@b/c",
	} {
		if got := originTagsURL(in); got != want {
			t.Errorf("originTagsURL(%q) = %q, want %q", in, got, want)
		}
	}
}
