package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fakes' values: the repo, tag, commits, file names and the pid that names the temp folder.
const (
	stableReadsTestRepo    = "o/r"
	stableReadsTestTag     = "v1.2.3"
	stableReadsTestStable  = "1111111111111111111111111111111111111111"
	stableReadsTestCommit  = "2222222222222222222222222222222222222222"
	stableReadsTestSums    = "SHA256SUMS"
	stableReadsTestSigner  = ".github/workflows/release.yml"
	stableReadsTestPid     = 4242
	stableReadsTestProject = "/project"
	stableReadsTestRoot    = "/plugin"
)

// stableReadsTestAssets is the two binaries the fakes' contract names.
var stableReadsTestAssets = []string{"swarm-darwin-arm64", "swarm-linux-amd64"}

// stableReadsTestCall is one gh call the fake host saw: its arguments, whether its context had a
// deadline, and how long was left then.
type stableReadsTestCall struct {
	args     []string
	deadline bool
	left     time.Duration
	dirMode  os.FileMode // the --dir folder's mode, for a release download
}

// stableReadsTestHost is the fake gh. A call whose arguments start with a key of results gives that
// key's result. Otherwise a release download writes the file stableReadsTestFile names into --dir,
// unless skip names the file, and every other call prints stableReadsTestAnswer.
type stableReadsTestHost struct {
	calls   *[]stableReadsTestCall
	results map[string]iface.GhResult
	skip    string
}

// stableReadsTestFile is what the fake gh downloads as name, and stableReadsTestAnswer what it prints
// for a call: each names the call, so a read that gave another call's answer goes red.
func stableReadsTestFile(name string) []byte { return []byte("the bytes of " + name + "\n") }

func stableReadsTestAnswer(args []string) []byte {
	return []byte(`{"answer to":"` + strings.Join(args, " ") + `"}`)
}

func (h stableReadsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	got := stableReadsTestCall{args: slices.Clone(args)}
	if dl, ok := ctx.Deadline(); ok {
		got.deadline, got.left = true, time.Until(dl)
	}
	download := len(args) > 1 && args[0] == "release" && args[1] == "download"
	var dir, name string
	if download {
		name, dir = stableReadsTestFlag(args, "--pattern"), stableReadsTestFlag(args, "--dir")
		if info, err := os.Stat(dir); err == nil {
			got.dirMode = info.Mode().Perm()
		}
	}
	*h.calls = append(*h.calls, got)
	for key, res := range h.results {
		if strings.HasPrefix(strings.Join(args, " "), key) {
			return res
		}
	}
	if download {
		if name != h.skip {
			if err := os.WriteFile(filepath.Join(dir, name), stableReadsTestFile(name), 0o600); err != nil {
				return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
			}
		}
		return iface.GhResult{}
	}
	return iface.GhResult{Stdout: stableReadsTestAnswer(args)}
}

// stableReadsTestFlag is the value after flag in args, or "".
func stableReadsTestFlag(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// stableReadsTestGit is the fake git: it logs each call and gives res and err.
type stableReadsTestGit struct {
	calls *[]iface.GitCall
	res   iface.GitResult
	err   error
}

func (g stableReadsTestGit) Run(call iface.GitCall) (iface.GitResult, error) {
	*g.calls = append(*g.calls, call)
	return g.res, g.err
}
func (stableReadsTestGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("stable's reads ran a signer")
}
func (stableReadsTestGit) LookPath(string) (string, error) {
	panic("stable's reads looked up a program")
}
func (stableReadsTestGit) Probe(iface.Probe, time.Duration) (bool, error) {
	panic("stable's reads ran a probe")
}

// stableReadsTestStore is the real store, with a fake release contract that logs each root it is
// asked for. It logs each folder it makes too, by the method that made it, so a read that made its
// folder wide and narrowed it after (MakeDir, then MakePrivateDir) shows.
type stableReadsTestStore struct {
	store.Files
	roots *[]string
	dirs  *[]string
	out   []byte
	err   error
}

func (s stableReadsTestStore) ReleaseContract(root string, bound time.Duration) ([]byte, error) {
	*s.roots = append(*s.roots, root+" "+bound.String())
	return s.out, s.err
}

func (s stableReadsTestStore) CreatePrivateDir(path string) error {
	*s.dirs = append(*s.dirs, "CreatePrivateDir "+path)
	return s.Files.CreatePrivateDir(path)
}

func (s stableReadsTestStore) MakeDir(path string) error {
	*s.dirs = append(*s.dirs, "MakeDir "+path)
	return s.Files.MakeDir(path)
}

func (s stableReadsTestStore) MakePrivateDir(path string) error {
	*s.dirs = append(*s.dirs, "MakePrivateDir "+path)
	return s.Files.MakePrivateDir(path)
}

// stableReadsTestFakes is one test's fakes and what they saw.
type stableReadsTestFakes struct {
	reads stableReads
	gh    *[]stableReadsTestCall
	git   *[]iface.GitCall
	roots *[]string
	dirs  *[]string
	tmp   string
}

// stableReadsTestNew gives reads over fakes: host's fail and skip, git's answer, and a temp folder
// of the test's own as TMPDIR.
func stableReadsTestNew(t *testing.T, host stableReadsTestHost, git stableReadsTestGit, st stableReadsTestStore) stableReadsTestFakes {
	t.Helper()
	f := stableReadsTestFakes{gh: &[]stableReadsTestCall{}, git: &[]iface.GitCall{}, roots: &[]string{}, dirs: &[]string{}, tmp: t.TempDir()}
	host.calls, git.calls, st.roots, st.dirs = f.gh, f.git, f.roots, f.dirs
	if git.res.Stdout == "" && git.res.Code == 0 && !git.res.TimedOut && git.err == nil {
		git.res.Stdout = "the refs\n"
	}
	f.reads = stableReads{gh: host, git: git, store: st, root: stableReadsTestRoot, repo: stableReadsTestRepo,
		project: stableReadsTestProject, tmp: f.tmp, pid: stableReadsTestPid}
	return f
}

// stableReadsTestDir is the temp folder Files makes first under tmp.
func stableReadsTestDir(tmp string) string {
	return filepath.Join(tmp, "swarm-stable."+strconv.Itoa(stableReadsTestPid)+".0")
}

// stableReadsTestFilesCalls is every gh call a good Files makes, in order, with dir its folder.
func stableReadsTestFilesCalls(dir string) [][]string {
	var want [][]string
	for _, name := range append(slices.Clone(stableReadsTestAssets), stableReadsTestSums) {
		want = append(want, []string{"release", "download", stableReadsTestTag, "--repo", "github.com/o/r", "--pattern", name, "--dir", dir})
	}
	for _, name := range stableReadsTestAssets {
		want = append(want, []string{"attestation", "verify", filepath.Join(dir, name), "--hostname", "github.com", "--repo", "o/r",
			"--signer-workflow", "github.com/o/r/.github/workflows/release.yml", "--source-ref", "refs/heads/main", "--format", "json"})
	}
	return want
}

// stableReadsTestEmpty fails the test unless the folder tmp holds nothing: Files left its temp folder.
func stableReadsTestEmpty(t *testing.T, tmp string) {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("TMPDIR holds %v (%v) after the read, want nothing: the temp folder was left", names, err)
	}
}

// stableReadsTestArgs is each call's arguments.
func stableReadsTestArgs(calls []stableReadsTestCall) [][]string {
	var got [][]string
	for _, c := range calls {
		got = append(got, c.args)
	}
	return got
}

// stableReadsTestDeadlines fails the test for a gh call whose context had no deadline, or one past
// the longest bound a read gives: a call with none could wait for ever on a network that drops packets.
func stableReadsTestDeadlines(t *testing.T, calls []stableReadsTestCall) {
	t.Helper()
	for _, c := range calls {
		if !c.deadline || c.left <= 0 || c.left > stableReadsDownloadBound {
			t.Errorf("gh %s ran with deadline %v and %v left, want a deadline of at most %v", strings.Join(c.args, " "), c.deadline, c.left, stableReadsDownloadBound)
		}
	}
}

// If a read sent another call than the one the story names (a flag dropped, a host left to GH_HOST, the
// wrong ref or endpoint), or gave another answer than its call's, swarm.sh stable would judge a release
// on the wrong bytes: this goes red.
func TestStableReadsGiveTheFakesBytes(t *testing.T) {
	f := stableReadsTestNew(t, stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{out: []byte("the contract\n")})
	ctx := context.Background()

	if got, err := f.reads.Contract(); err != nil || string(got) != "the contract\n" {
		t.Errorf("Contract = %q, %v; want the store's answer", got, err)
	}
	if want := []string{stableReadsTestRoot + " " + stableReadsContractBound.String()}; !slices.Equal(*f.roots, want) {
		t.Errorf("Contract asked the store for %q, want %q", *f.roots, want)
	}

	apis := []struct {
		name string
		read func() ([]byte, error)
		args []string
	}{
		{"Release", func() ([]byte, error) { return f.reads.Release(ctx, stableReadsTestTag) },
			[]string{"api", "--hostname", "github.com", "--method", "GET", "repos/o/r/releases/tags/v1.2.3"}},
		{"Rulesets", func() ([]byte, error) { return f.reads.Rulesets(ctx) },
			[]string{"api", "--hostname", "github.com", "--method", "GET", "repos/o/r/rulesets?per_page=100"}},
		{"Compare", func() ([]byte, error) { return f.reads.Compare(ctx, stableReadsTestStable, stableReadsTestCommit) },
			[]string{"api", "--hostname", "github.com", "--method", "GET", "repos/o/r/compare/" + stableReadsTestStable + "..." + stableReadsTestCommit}},
	}
	for _, a := range apis {
		*f.gh = nil
		got, err := a.read()
		if err != nil || string(got) != string(stableReadsTestAnswer(a.args)) {
			t.Errorf("%s = %q, %v; want %q", a.name, got, err, stableReadsTestAnswer(a.args))
		}
		if calls := stableReadsTestArgs(*f.gh); !slices.EqualFunc(calls, [][]string{a.args}, slices.Equal) {
			t.Errorf("%s ran gh %q, want %q", a.name, calls, a.args)
		}
		stableReadsTestDeadlines(t, *f.gh)
	}

	got, err := f.reads.Refs(stableReadsTestTag)
	if err != nil || string(got) != "the refs\n" {
		t.Errorf("Refs = %q, %v; want the fake git's stdout", got, err)
	}
	wantGit := iface.GitCall{Dir: stableReadsTestProject, Env: []string{"GIT_TERMINAL_PROMPT=0"}, Bound: stableReadsCallBound,
		Args: []string{"ls-remote", "https://github.com/o/r.git", "refs/heads/stable", "refs/heads/prerelease", "refs/tags/v1.2.3", "refs/tags/v1.2.3^{}"}}
	if len(*f.git) != 1 || !stableReadsTestSameGit((*f.git)[0], wantGit) {
		t.Errorf("Refs ran git %+v, want only %+v", *f.git, wantGit)
	}

	*f.gh = nil
	files, err := f.reads.Files(ctx, stableReadsTestTag, stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner)
	if err != nil {
		t.Fatalf("Files = %v, want nil", err)
	}
	dir := stableReadsTestDir(f.tmp)
	if calls := stableReadsTestArgs(*f.gh); !slices.EqualFunc(calls, stableReadsTestFilesCalls(dir), slices.Equal) {
		t.Errorf("Files ran gh\n%q\nwant\n%q", calls, stableReadsTestFilesCalls(dir))
	}
	stableReadsTestDeadlines(t, *f.gh)
	if want := []string{"CreatePrivateDir " + dir}; !slices.Equal(*f.dirs, want) {
		t.Errorf("Files made its folder by %q, want %q: one mkdir at 0700, never a wider one narrowed after", *f.dirs, want)
	}
	for _, c := range (*f.gh)[:len(stableReadsTestAssets)+1] {
		if c.dirMode != 0o700 {
			t.Errorf("gh %s downloaded into a folder of mode %v, want 0700", strings.Join(c.args, " "), c.dirMode)
		}
	}
	for _, name := range append(slices.Clone(stableReadsTestAssets), stableReadsTestSums) {
		sum := sha256.Sum256(stableReadsTestFile(name))
		if want := hex.EncodeToString(sum[:]); files.Sums[name] != want {
			t.Errorf("Files gave %s's sha256 as %q, want %q", name, files.Sums[name], want)
		}
	}
	if len(files.Sums) != len(stableReadsTestAssets)+1 {
		t.Errorf("Files gave %d sums, want %d: %v", len(files.Sums), len(stableReadsTestAssets)+1, files.Sums)
	}
	if string(files.Checksums) != string(stableReadsTestFile(stableReadsTestSums)) {
		t.Errorf("Files gave the checksum file as %q, want %q", files.Checksums, stableReadsTestFile(stableReadsTestSums))
	}
	for i, name := range stableReadsTestAssets {
		want := stableReadsTestAnswer(stableReadsTestFilesCalls(dir)[len(stableReadsTestAssets)+1+i])
		if string(files.Attestations[name]) != string(want) {
			t.Errorf("Files gave %s's attestation answer as %q, want %q", name, files.Attestations[name], want)
		}
	}
	if len(files.Attestations) != len(stableReadsTestAssets) {
		t.Errorf("Files gave %d attestation answers, want %d", len(files.Attestations), len(stableReadsTestAssets))
	}
	stableReadsTestEmpty(t, f.tmp)
}

// stableReadsTestSameGit reports whether two git calls are the same.
func stableReadsTestSameGit(a, b iface.GitCall) bool {
	return a.Dir == b.Dir && a.Bound == b.Bound && a.Stdin == b.Stdin && slices.Equal(a.Env, b.Env) && slices.Equal(a.Args, b.Args)
}

// The results a failed gh call gives the fake: a failed exit, a cut at the deadline, no start, and a
// kill.
var (
	stableReadsTestExit   = iface.GhResult{Exit: 1, Stderr: []byte("\ngh: Not Found (HTTP 404)\x1b[2J\n")}
	stableReadsTestCutGh  = iface.GhResult{Exit: -1, CutShort: true}
	stableReadsTestNoGh   = iface.GhResult{Exit: -1, NoStart: errors.New("exec: \"gh\": executable file not found in $PATH")}
	stableReadsTestKilled = iface.GhResult{Exit: -1, Signal: 9}
)

// If a read gave a failed call's output as its answer, or an error that does not say which read failed
// or that it was cut, swarm.sh stable could pass a release it never read, or say nothing a person can
// act on; if Files left its temp folder on a failed path, every failed run would leave a download
// behind: this goes red.
func TestStableReadsFailuresNameTheRead(t *testing.T) {
	ctx := context.Background()
	gh := func(key string, res iface.GhResult) stableReadsTestHost {
		return stableReadsTestHost{results: map[string]iface.GhResult{key: res}}
	}
	files := func(r stableReads) ([]byte, error) {
		got, err := r.Files(ctx, stableReadsTestTag, stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner)
		if got.Sums != nil || got.Checksums != nil || got.Attestations != nil {
			return []byte("a part answer"), err
		}
		return nil, err
	}
	release := func(r stableReads) ([]byte, error) { return r.Release(ctx, stableReadsTestTag) }
	rulesets := func(r stableReads) ([]byte, error) { return r.Rulesets(ctx) }
	compare := func(r stableReads) ([]byte, error) {
		return r.Compare(ctx, stableReadsTestStable, stableReadsTestCommit)
	}
	refs := func(r stableReads) ([]byte, error) { return r.Refs(stableReadsTestTag) }
	contract := func(r stableReads) ([]byte, error) { return r.Contract() }
	const (
		releaseRead  = "gh api repos/o/r/releases/tags/v1.2.3: "
		download     = "release download v1.2.3 --repo github.com/o/r --pattern swarm-linux-amd64"
		downloadRead = "gh release download v1.2.3 swarm-linux-amd64: "
		verify       = "attestation verify"
		verifyRead   = "gh attestation verify swarm-darwin-arm64: "
		refsRead     = "git ls-remote https://github.com/o/r.git: "
	)
	cases := []struct {
		name  string
		host  stableReadsTestHost
		git   stableReadsTestGit
		store stableReadsTestStore
		read  func(stableReads) ([]byte, error)
		want  string // the error's start: the read, then why
		cut   bool
	}{
		{"release gh fails", gh("api", stableReadsTestExit), stableReadsTestGit{}, stableReadsTestStore{}, release,
			releaseRead + `gh exited 1: "gh: Not Found (HTTP 404)\x1b[2J"`, false},
		{"release cut", gh("api", stableReadsTestCutGh), stableReadsTestGit{}, stableReadsTestStore{}, release, releaseRead + "no answer within 60 s", true},
		{"release no gh", gh("api", stableReadsTestNoGh), stableReadsTestGit{}, stableReadsTestStore{}, release, releaseRead + "gh could not start", false},
		{"release gh killed", gh("api", stableReadsTestKilled), stableReadsTestGit{}, stableReadsTestStore{}, release, releaseRead + "gh was killed by signal 9", false},
		{"rulesets gh fails", gh("api", stableReadsTestExit), stableReadsTestGit{}, stableReadsTestStore{}, rulesets, "gh api repos/o/r/rulesets?per_page=100: gh exited 1", false},
		{"rulesets cut", gh("api", stableReadsTestCutGh), stableReadsTestGit{}, stableReadsTestStore{}, rulesets, "gh api repos/o/r/rulesets?per_page=100: no answer within 60 s", true},
		{"compare gh fails", gh("api", stableReadsTestExit), stableReadsTestGit{}, stableReadsTestStore{}, compare, "gh api repos/o/r/compare/" + stableReadsTestStable + "..." + stableReadsTestCommit + ": gh exited 1", false},
		{"compare cut", gh("api", stableReadsTestCutGh), stableReadsTestGit{}, stableReadsTestStore{}, compare, "gh api repos/o/r/compare/" + stableReadsTestStable + "..." + stableReadsTestCommit + ": no answer within 60 s", true},
		{"download fails", gh(download, stableReadsTestExit), stableReadsTestGit{}, stableReadsTestStore{}, files, downloadRead + "gh exited 1", false},
		{"download cut", gh(download, stableReadsTestCutGh), stableReadsTestGit{}, stableReadsTestStore{}, files, downloadRead + "no answer within 300 s", true},
		{"download leaves no file", stableReadsTestHost{skip: "swarm-linux-amd64"}, stableReadsTestGit{}, stableReadsTestStore{}, files, downloadRead + "it left no swarm-linux-amd64", false},
		{"verify fails", gh(verify, stableReadsTestExit), stableReadsTestGit{}, stableReadsTestStore{}, files, verifyRead + "gh exited 1", false},
		{"verify cut", gh(verify, stableReadsTestCutGh), stableReadsTestGit{}, stableReadsTestStore{}, files, verifyRead + "no answer within 60 s", true},
		{"ls-remote fails", stableReadsTestHost{}, stableReadsTestGit{res: iface.GitResult{Code: 128, Stdout: "partial\n", Stderr: "fatal: repository not found\n"}}, stableReadsTestStore{}, refs,
			refsRead + `git exited 128: "fatal: repository not found"`, false},
		{"ls-remote cut", stableReadsTestHost{}, stableReadsTestGit{res: iface.GitResult{Code: -9, Stdout: "partial\n", TimedOut: true}}, stableReadsTestStore{}, refs, refsRead + "no answer within 60 s", true},
		{"ls-remote killed", stableReadsTestHost{}, stableReadsTestGit{res: iface.GitResult{Code: -9, Stdout: "partial\n"}}, stableReadsTestStore{}, refs, refsRead + "git was killed by signal 9", false},
		{"no git", stableReadsTestHost{}, stableReadsTestGit{err: errors.New("exec: \"git\": executable file not found in $PATH")}, stableReadsTestStore{}, refs, refsRead + "git could not start", false},
		{"contract fails", stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{out: []byte("partial\n"), err: errors.New("bash /plugin/scripts/build.sh --list: exit status 1")}, contract,
			"the release contract: bash /plugin/scripts/build.sh --list: exit status 1", false},
		{"contract cut", stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{err: context.DeadlineExceeded}, contract, "the release contract: ", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := stableReadsTestNew(t, tc.host, tc.git, tc.store)
			got, err := tc.read(f.reads)
			var named *stableReadsError
			if got != nil || !errors.As(err, &named) || !strings.HasPrefix(err.Error(), tc.want) {
				t.Errorf("the read gave %q, %v; want no answer and a *stableReadsError starting %q", got, err, tc.want)
			}
			if cut := errors.Is(err, context.DeadlineExceeded); cut != tc.cut {
				t.Errorf("the read's error %v wraps context.DeadlineExceeded: %v, want %v", err, cut, tc.cut)
			}
			stableReadsTestEmpty(t, f.tmp)
		})
	}
}

// If a read built a call from an input it had not checked, a tag such as v1/../x would reach the
// endpoint path, a glob in a file name would fetch other files, and an empty signer would let any of
// the repo's workflows pass: this goes red.
func TestStableReadsBadInputsMakeNoCall(t *testing.T) {
	ctx := context.Background()
	files := func(tag string, assets []string, sums, signer string) func(stableReads) error {
		return func(r stableReads) error {
			_, err := r.Files(ctx, tag, assets, sums, signer)
			return err
		}
	}
	good, sums, signer := stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner
	cases := []struct {
		name string
		read func(stableReads) error
		want string
	}{
		{"release v1/../x", func(r stableReads) error { _, err := r.Release(ctx, "v1/../x"); return err }, `the tag "v1/../x" is not`},
		{"release v1.2", func(r stableReads) error { _, err := r.Release(ctx, "v1.2"); return err }, `the tag "v1.2" is not`},
		{"release with a LF", func(r stableReads) error { _, err := r.Release(ctx, "v1.2.3\n"); return err }, `the tag "v1.2.3\n" is not`},
		{"refs v1/../x", func(r stableReads) error { _, err := r.Refs("v1/../x"); return err }, `the tag "v1/../x" is not`},
		{"files v1/../x", files("v1/../x", good, sums, signer), `the tag "v1/../x" is not`},
		{"compare 39 hex", func(r stableReads) error {
			_, err := r.Compare(ctx, stableReadsTestStable[1:], stableReadsTestCommit)
			return err
		}, "is not a commit"},
		{"compare in capitals", func(r stableReads) error {
			_, err := r.Compare(ctx, stableReadsTestStable, strings.Repeat("A", 40))
			return err
		}, "is not a commit"},
		{"a glob name", files(stableReadsTestTag, []string{"swarm-*"}, sums, signer), `"swarm-*" is not a plain name`},
		{"a path name", files(stableReadsTestTag, []string{"../x"}, sums, signer), `"../x" is not a plain name`},
		{"an empty sums name", files(stableReadsTestTag, good, "", signer), `"" is not a plain name`},
		{"a name twice", files(stableReadsTestTag, []string{"swarm-a", "swarm-a"}, sums, signer), `"swarm-a" is named twice`},
		{"no binary", files(stableReadsTestTag, nil, sums, signer), "no binary was named"},
		{"an empty signer", files(stableReadsTestTag, good, sums, ""), `the signer workflow "" is not`},
		{"a signer up the tree", files(stableReadsTestTag, good, sums, "../x/release.yml"), `the signer workflow "../x/release.yml" is not`},
		{"a signer ending in /", files(stableReadsTestTag, good, sums, ".github/workflows/"), `the signer workflow ".github/workflows/" is not`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := stableReadsTestNew(t, stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{})
			err := tc.read(f.reads)
			var named *stableReadsError
			if !errors.As(err, &named) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the read gave %v, want a *stableReadsError holding %q", err, tc.want)
			}
			if len(*f.gh) != 0 || len(*f.git) != 0 {
				t.Errorf("the read made calls: gh %q, git %+v; want none", stableReadsTestArgs(*f.gh), *f.git)
			}
			stableReadsTestEmpty(t, f.tmp)
		})
	}
}

// stableReadsTestChanges gives why one gh or git call could change something, or "" for a read: a
// gh call with a field or an input, a gh api call that is not one --method GET, a gh call but api,
// release download and attestation verify, and a git call but ls-remote.
func stableReadsTestChanges(program string, args []string) string {
	if program == "git" {
		if len(args) == 0 || args[0] != "ls-remote" {
			return "a git call but ls-remote"
		}
		return ""
	}
	for _, a := range args {
		for _, flag := range []string{"-f", "-F", "--field", "--raw-field", "--input"} {
			if a == flag || strings.HasPrefix(a, flag+"=") || (len(flag) == 2 && strings.HasPrefix(a, flag)) {
				return "a gh call with " + a
			}
		}
	}
	switch {
	case len(args) > 0 && args[0] == "api":
		methods := 0
		for i, a := range args {
			if a == "-X" || a == "--method" || strings.HasPrefix(a, "-X") || strings.HasPrefix(a, "--method=") {
				methods++
				if a != "--method" || i+1 >= len(args) || args[i+1] != "GET" {
					return "a gh api call whose method is not GET"
				}
			}
		}
		if methods != 1 {
			return "a gh api call without one --method GET"
		}
	case len(args) > 1 && args[0] == "release" && args[1] == "download", len(args) > 1 && args[0] == "attestation" && args[1] == "verify":
	default:
		return "a gh call but api, release download and attestation verify"
	}
	return ""
}

// If a read gained a gh call with a field or an input, a gh api call that is not a GET, or a git call
// but ls-remote, swarm.sh stable could change a ruleset or push a ref: this walks every call the reads
// make and goes red. The checker is shown to catch each kind first, so it cannot pass by checking
// nothing.
func TestStableReadsCallsChangeNothing(t *testing.T) {
	bad := []struct {
		program string
		args    []string
	}{
		{"gh", []string{"api", "--method", "GET", "-f", "enforcement=disabled", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "--method", "GET", "-Fenforcement=disabled", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "--method", "GET", "--field=enforcement=disabled", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "--method", "GET", "--raw-field", "x=y", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "--method", "GET", "--input", "body.json", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "--method", "PUT", "repos/o/r/rulesets/1"}},
		{"gh", []string{"api", "-X", "GET", "repos/o/r/rulesets"}},
		{"gh", []string{"api", "repos/o/r/rulesets"}},
		{"gh", []string{"pr", "merge", "1"}},
		{"git", []string{"push", "origin", "x:refs/heads/stable"}},
	}
	for _, b := range bad {
		if stableReadsTestChanges(b.program, b.args) == "" {
			t.Errorf("the checker passed %s %q, which could change something", b.program, b.args)
		}
	}

	f := stableReadsTestNew(t, stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{out: []byte("c\n")})
	ctx := context.Background()
	if _, err := f.reads.Contract(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Release(ctx, stableReadsTestTag); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Rulesets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Compare(ctx, stableReadsTestStable, stableReadsTestCommit); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Refs(stableReadsTestTag); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Files(ctx, stableReadsTestTag, stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner); err != nil {
		t.Fatal(err)
	}
	if want := 3 + 2*len(stableReadsTestAssets) + 1; len(*f.gh) != want || len(*f.git) != 1 {
		t.Fatalf("the reads made %d gh and %d git calls, want %d and 1", len(*f.gh), len(*f.git), want)
	}
	for _, c := range *f.gh {
		if why := stableReadsTestChanges("gh", c.args); why != "" {
			t.Errorf("gh %q: %s", c.args, why)
		}
	}
	for _, c := range *f.git {
		if why := stableReadsTestChanges("git", c.Args); why != "" {
			t.Errorf("git %q: %s", c.Args, why)
		}
	}
}

// If stableReadsFrom took a repo from anywhere but the plugin's plugin.json, or let through one whose
// owner is .., the reads would ask about another repo or reach another endpoint; if it left TMPDIR
// unread, the temp folder would not go where the run's other temp files go: this goes red.
func TestStableReadsFrom(t *testing.T) {
	home := t.TempDir()
	write := func(repo string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(home, ".claude-plugin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".claude-plugin", "plugin.json"), []byte(`{"repository": "`+repo+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	callFor := func(home string) *call { return &call{frame: frame{home: home, project: stableReadsTestProject}} }
	st := stableReadsTestStore{roots: &[]string{}}

	if _, err := stableReadsFrom(callFor(home), stableReadsTestHost{}, stableReadsTestGit{}, st); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("stableReadsFrom with no plugin.json = %v, want an error that says it cannot be read", err)
	}
	if _, err := stableReadsFrom(callFor(""), stableReadsTestHost{}, stableReadsTestGit{}, st); err == nil || !strings.Contains(err.Error(), "no plugin root") {
		t.Errorf("stableReadsFrom with no home = %v, want an error naming the plugin root", err)
	}
	write("https://gitlab.com/o/r")
	if _, err := stableReadsFrom(callFor(home), stableReadsTestHost{}, stableReadsTestGit{}, st); err == nil || !strings.Contains(err.Error(), "names no GitHub repo") {
		t.Errorf("stableReadsFrom with a GitLab repo = %v, want an error", err)
	}
	write("https://github.com/../x")
	if _, err := stableReadsFrom(callFor(home), stableReadsTestHost{}, stableReadsTestGit{}, st); err == nil || !strings.Contains(err.Error(), `"../x", not owner/name`) {
		t.Errorf("stableReadsFrom with ../x = %v, want an error naming it", err)
	}

	write("https://github.com/Owner/Repo.git")
	t.Setenv("TMPDIR", "/run/tmp")
	r, err := stableReadsFrom(callFor(home), stableReadsTestHost{}, stableReadsTestGit{}, st)
	if err != nil || r.repo != "owner/repo" || r.root != home || r.project != stableReadsTestProject || r.tmp != "/run/tmp" || r.pid != os.Getpid() {
		t.Errorf("stableReadsFrom = %+v, %v; want owner/repo from %s, TMPDIR and this pid", r, err, home)
	}
	t.Setenv("TMPDIR", "")
	if r, err := stableReadsFrom(callFor(home), stableReadsTestHost{}, stableReadsTestGit{}, st); err != nil || r.tmp != "/tmp" {
		t.Errorf("stableReadsFrom with TMPDIR empty gave tmp %q, %v; want /tmp", r.tmp, err)
	}
}

// If Files took a temp folder that is already there (another run's, or one a killed run left with
// files in it), it could hand on a file it never downloaded; if it took a relative TMPDIR, a file's
// path could start with a - and reach gh as a flag: this goes red.
func TestStableReadsTempFolder(t *testing.T) {
	ctx := context.Background()
	f := stableReadsTestNew(t, stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{})
	stale := stableReadsTestDir(f.tmp)
	if err := os.Mkdir(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reads.Files(ctx, stableReadsTestTag, stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner); err != nil {
		t.Fatalf("Files = %v, want nil", err)
	}
	next := filepath.Join(f.tmp, "swarm-stable."+strconv.Itoa(stableReadsTestPid)+".1")
	if got := stableReadsTestFlag((*f.gh)[0].args, "--dir"); got != next {
		t.Errorf("Files downloaded into %s, want %s, the first name nothing held", got, next)
	}
	if entries, err := os.ReadDir(f.tmp); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(stale) {
		t.Errorf("TMPDIR holds %v (%v) after the read, want only the folder that was there before", entries, err)
	}

	f = stableReadsTestNew(t, stableReadsTestHost{}, stableReadsTestGit{}, stableReadsTestStore{})
	f.reads.tmp = "-tmp"
	_, err := f.reads.Files(ctx, stableReadsTestTag, stableReadsTestAssets, stableReadsTestSums, stableReadsTestSigner)
	if err == nil || !strings.Contains(err.Error(), `TMPDIR is "-tmp", not an absolute path`) || len(*f.gh) != 0 {
		t.Errorf("Files with TMPDIR -tmp = %v after gh %q, want an error and no call", err, stableReadsTestArgs(*f.gh))
	}
}

// If Rulesets gave a full page of rulesets as the whole list, a ruleset named locked on the next page
// would go unseen, and swarm.sh stable could pass with no lock, or with two: this goes red.
func TestStableReadsRulesetsFullPageIsAnError(t *testing.T) {
	list := func(n int) []byte {
		items := make([]string, n)
		for i := range items {
			items[i] = `{"id":` + strconv.Itoa(i+1) + `,"name":"r` + strconv.Itoa(i+1) + `"}`
		}
		return []byte("[" + strings.Join(items, ",") + "]")
	}
	for _, n := range []int{0, 1, stableReadsRulesetsPage - 1, stableReadsRulesetsPage, stableReadsRulesetsPage + 1} {
		answer := list(n)
		f := stableReadsTestNew(t, stableReadsTestHost{results: map[string]iface.GhResult{"api": {Stdout: answer}}}, stableReadsTestGit{}, stableReadsTestStore{})
		got, err := f.reads.Rulesets(context.Background())
		if n < stableReadsRulesetsPage {
			if err != nil || string(got) != string(answer) {
				t.Errorf("Rulesets over %d rulesets = %.40q, %v; want the answer as it is", n, got, err)
			}
			continue
		}
		want := "gh api repos/o/r/rulesets?per_page=100: it lists " + strconv.Itoa(n) + " rulesets, a full page"
		var named *stableReadsError
		if got != nil || !errors.As(err, &named) || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("Rulesets over %d rulesets = %.40q, %v; want no answer and an error starting %q", n, got, err, want)
		}
	}
}
