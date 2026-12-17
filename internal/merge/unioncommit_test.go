package merge

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixture's branch, message and trailer, and how long its setup git calls may take.
const (
	unionCommitTestBranch  = "story/s"
	unionCommitTestMessage = "Merge main into story/s, keeping both sides of docs/port/x.tsv\n\n" +
		"GitHub could not merge main in: it conflicted only in append-only list files."
	unionCommitTestTrailer = "Co-Authored-By: Test Bot <bot@example.com>"
	unionCommitTestBound   = 30 * time.Second
)

// unionCommitTestGPG is the stub gpg the clone signs with, as tests/merge_base_moved_test.sh's: it
// logs its arguments, fails while <sign>/fail is there, and hangs while <sign>/slow is there. %s is
// the sign folder.
const unionCommitTestGPG = `#!/bin/sh
D='%s'
echo "$*" >> "$D/log"; cat > /dev/null
[ ! -e "$D/fail" ] || { echo "gpg: signing failed: No secret key" >&2; exit 2; }
[ ! -e "$D/slow" ] || sleep 60
printf '[GNUPG:] KEY_CONSIDERED STUB 0\n[GNUPG:] SIG_CREATED D 1 8 00 1 STUB\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\nc3R1Yg==\n-----END PGP SIGNATURE-----\n'
`

// unionCommitTestHook is the origin's pre-receive hook: it hangs while the file %s is there.
const unionCommitTestHook = `#!/bin/sh
cat > /dev/null
[ ! -e '%s' ] || sleep 60
`

// unionCommitTestShort matches the short commit a push error names, and the rest of its line.
var unionCommitTestShort = regexp.MustCompile(`^git (?:cannot|did not) push ([0-9a-f]{7}) to origin's story/s(.*)$`)

// unionCommitFixture is a bare origin whose main is the base tip and whose story/s is the PR's head,
// and a clone of it that signs with the stub gpg.
type unionCommitFixture struct {
	t         *testing.T
	root      string // the temp folder everything is in
	origin    string // the bare origin
	work      string // the repo head and tip were made in
	clone     string // the clone UnionCommit runs in
	sign      string // the stub gpg's folder: its log, and the fail and slow flags
	head, tip string // the PR's head and the base tip
	tree      string // the tree UnionCommit commits: the tip's
}

// unionCommitStart makes the fixture, with no GIT_ variable of the caller's and no global or system
// git config, so nothing signs but the stub.
func unionCommitStart(t *testing.T) *unionCommitFixture {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	f := &unionCommitFixture{t: t, root: root, origin: filepath.Join(root, "o.git"), work: filepath.Join(root, "w"),
		clone: filepath.Join(root, "r"), sign: filepath.Join(root, "sign")}
	f.git(root, "init", "-q", "-b", "main", f.work)
	f.commit("base")
	f.git(f.work, "branch", unionCommitTestBranch)
	f.tip = f.commit("tip")
	f.git(f.work, "checkout", "-q", unionCommitTestBranch)
	f.head = f.commit("head")
	f.tree = f.git(f.work, "rev-parse", f.tip+"^{tree}")
	f.git(root, "init", "-q", "--bare", f.origin)
	f.git(f.work, "push", "-q", f.origin, "main", unionCommitTestBranch)
	f.git(root, "clone", "-q", f.origin, f.clone)
	for _, kv := range [][2]string{{"user.name", "Swarm Test"}, {"user.email", "swarm@example.com"},
		{"gpg.format", "openpgp"}, {"gpg.program", filepath.Join(f.sign, "gpg")}} {
		f.git(f.clone, "config", kv[0], kv[1])
	}
	if err := os.Mkdir(f.sign, 0o755); err != nil {
		t.Fatal(err)
	}
	f.write(filepath.Join(f.sign, "gpg"), strings.Replace(unionCommitTestGPG, "%s", f.sign, 1))
	f.write(filepath.Join(f.origin, "hooks", "pre-receive"), strings.Replace(unionCommitTestHook, "%s", f.flag("push-slow"), 1))
	return f
}

// git runs git -C dir with args as a plain committer, and gives its stdout with the ends trimmed; any
// failure ends the test.
func (f *unionCommitFixture) git(dir string, args ...string) string {
	f.t.Helper()
	return strings.TrimSpace(f.raw(dir, args...))
}

// raw is git's stdout as git wrote it.
func (f *unionCommitFixture) raw(dir string, args ...string) string {
	f.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: unionCommitTestBound,
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgSign=false"}, args...)})
	if err != nil || got.TimedOut || got.Code != 0 {
		f.t.Fatalf("git %q: %v %+v", args, err, got)
	}
	return got.Stdout
}

// commit commits a file named name, holding name, on the work repo's branch, and gives the commit.
func (f *unionCommitFixture) commit(name string) string {
	f.t.Helper()
	f.write(filepath.Join(f.work, name), name+"\n")
	f.git(f.work, "add", name)
	f.git(f.work, "commit", "-q", "-m", name)
	return f.git(f.work, "rev-parse", "HEAD")
}

// write makes path an executable file holding data.
func (f *unionCommitFixture) write(path, data string) {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

// flag is the path of the fixture's flag file name.
func (f *unionCommitFixture) flag(name string) string {
	return filepath.Join(f.root, name)
}

// call is the UnionCommit call over the fixture, with the trailer and a minute for each wait.
func (f *unionCommitFixture) call() UnionCommitCall {
	return UnionCommitCall{Dir: f.clone, Tree: f.tree, Head: f.head, Tip: f.tip, Message: unionCommitTestMessage,
		Trailers: unionCommitTestTrailer + "\n", SignWait: time.Minute, PushWait: time.Minute, Branch: unionCommitTestBranch}
}

// run runs UnionCommit over the real git, its bounds killing git's whole group, as the switch will.
func (f *unionCommitFixture) run(call UnionCommitCall) (string, error) {
	return UnionCommit(git.Repo{Group: true}, call)
}

// originBranch is where origin's story/s is.
func (f *unionCommitFixture) originBranch() string {
	f.t.Helper()
	return f.git(f.origin, "rev-parse", "refs/heads/"+unionCommitTestBranch)
}

// TestUnionCommitPushes checks a commit made and pushed: origin's story/s is the commit it gives,
// whose parents are the head then the tip, whose tree is the one passed, whose message is the one
// passed then a blank line and the trailer, and which carries the stub's signature. It goes red if -S
// is dropped or the parents are swapped.
func TestUnionCommitPushes(t *testing.T) {
	f := unionCommitStart(t)
	got, err := f.run(f.call())
	if err != nil {
		t.Fatalf("UnionCommit: %v", err)
	}
	if on := f.originBranch(); on != got {
		t.Errorf("origin's %s is %s, not the new commit %s", unionCommitTestBranch, on, got)
	}
	if parents, want := f.git(f.origin, "rev-list", "--parents", "-n", "1", got), got+" "+f.head+" "+f.tip; parents != want {
		t.Errorf("commit and parents %q, want %q (the head, then the tip)", parents, want)
	}
	if tree := f.git(f.origin, "rev-parse", got+"^{tree}"); tree != f.tree {
		t.Errorf("tree %s, want %s", tree, f.tree)
	}
	if msg, want := f.git(f.origin, "log", "-1", "--format=%B", got), unionCommitTestMessage+"\n\n"+unionCommitTestTrailer; msg != want {
		t.Errorf("message %q, want %q", msg, want)
	}
	if raw := f.git(f.origin, "cat-file", "commit", got); !strings.Contains(raw, "\ngpgsig -----BEGIN PGP SIGNATURE-----") {
		t.Errorf("the commit carries no signature:\n%s", raw)
	}
	if log, err := os.ReadFile(filepath.Join(f.sign, "log")); err != nil || !strings.Contains(string(log), "-bsau") {
		t.Errorf("the stub gpg did not sign: %q %v", log, err)
	}
}

// TestUnionCommitNoTrailers checks that trailers of only newlines add nothing to the message, as bash's
// empty $(brief_trailers) adds nothing: the commit ends with the message and the one newline git adds.
// It goes red if the trailers' newlines are kept, as git stores a message's trailing newlines.
func TestUnionCommitNoTrailers(t *testing.T) {
	f := unionCommitStart(t)
	call := f.call()
	call.Trailers = "\n\n"
	got, err := f.run(call)
	if err != nil {
		t.Fatalf("UnionCommit: %v", err)
	}
	if raw := f.raw(f.origin, "cat-file", "commit", got); !strings.HasSuffix(raw, "\n\n"+unionCommitTestMessage+"\n") {
		t.Errorf("the commit does not end with the message alone:\n%s", raw)
	}
}

// TestUnionCommitSignFails checks a signer that fails: no commit, the words on one line, and origin's
// story/s still the head. git's last stderr line follows the colon; git 2.56 ends its stderr with a
// blank line, so there, as in bash's $(tail -n 1), nothing does.
func TestUnionCommitSignFails(t *testing.T) {
	f := unionCommitStart(t)
	f.write(filepath.Join(f.sign, "fail"), "")
	got, err := f.run(f.call())
	const want = "git cannot make the signed merge commit: "
	if got != "" || err == nil || !strings.HasPrefix(err.Error(), want) || strings.Contains(err.Error(), "\n") {
		t.Errorf("UnionCommit gave %q, %v; want %q then git's last line", got, err, want)
	}
	if on := f.originBranch(); on != f.head {
		t.Errorf("origin's %s moved to %s", unionCommitTestBranch, on)
	}
}

// TestUnionCommitSignWait checks a signer that hangs past the sign wait: the wait's words, within the
// wait and not the signer's minute, and origin's story/s still the head.
func TestUnionCommitSignWait(t *testing.T) {
	f := unionCommitStart(t)
	f.write(filepath.Join(f.sign, "slow"), "")
	call := f.call()
	call.SignWait = time.Second
	start := time.Now()
	got, err := f.run(call)
	const want = "git did not sign the merge commit within 1s (a locked signing key?)"
	if got != "" || err == nil || err.Error() != want {
		t.Errorf("UnionCommit gave %q, %v; want %q", got, err, want)
	}
	if took := time.Since(start); took > unionCommitTestBound {
		t.Errorf("UnionCommit took %v, past the sign wait", took)
	}
	if on := f.originBranch(); on != f.head {
		t.Errorf("origin's %s moved to %s", unionCommitTestBranch, on)
	}
}

// TestUnionCommitPushRefused checks a branch that moved on origin: the plain push is refused, naming
// the signed commit it made and git's last line, and origin's story/s stays where it moved. It goes
// red if the push is forced.
func TestUnionCommitPushRefused(t *testing.T) {
	f := unionCommitStart(t)
	moved := f.commit("moved")
	f.git(f.work, "push", "-q", f.origin, unionCommitTestBranch)
	got, err := f.run(f.call())
	if got != "" || err == nil {
		t.Fatalf("UnionCommit gave %q, %v; want a refused push", got, err)
	}
	m := unionCommitTestShort.FindStringSubmatch(err.Error())
	if m == nil || !strings.HasPrefix(err.Error(), "git cannot push ") || !strings.HasPrefix(m[2], ": ") || len(m[2]) == len(": ") {
		t.Errorf("error %q, want git cannot push <short> to origin's %s: <git's last line>", err, unionCommitTestBranch)
	} else if parents := f.git(f.clone, "rev-list", "--parents", "-n", "1", m[1]); !strings.HasSuffix(parents, " "+f.head+" "+f.tip) {
		t.Errorf("the commit the error names, %s, is not the merge of the head and the tip", parents)
	}
	if on := f.originBranch(); on != moved {
		t.Errorf("origin's %s is %s, not %s where it moved", unionCommitTestBranch, on, moved)
	}
}

// TestUnionCommitPushWait checks a push that hangs past the push wait: the words that say the commit
// may yet land, within the wait and not the hook's minute, and origin's story/s still the head.
func TestUnionCommitPushWait(t *testing.T) {
	f := unionCommitStart(t)
	f.write(f.flag("push-slow"), "")
	call := f.call()
	call.PushWait = time.Second
	start := time.Now()
	got, err := f.run(call)
	if got != "" || err == nil {
		t.Fatalf("UnionCommit gave %q, %v; want a push past its wait", got, err)
	}
	const rest = " within 1s, so it may yet land there: pull the branch before any push"
	if m := unionCommitTestShort.FindStringSubmatch(err.Error()); m == nil || !strings.HasPrefix(err.Error(), "git did not push ") || m[2] != rest {
		t.Errorf("error %q, want git did not push <short> to origin's %s%s", err, unionCommitTestBranch, rest)
	}
	if took := time.Since(start); took > unionCommitTestBound {
		t.Errorf("UnionCommit took %v, past the push wait", took)
	}
	if on := f.originBranch(); on != f.head {
		t.Errorf("origin's %s moved to %s", unionCommitTestBranch, on)
	}
}

// TestUnionCommitLines checks the two bash forms of a last line: $(tail -n 1) keeps a final blank
// line's emptiness, and ${out##*$'\n'} on a $( ) drops every trailing newline first.
func TestUnionCommitLines(t *testing.T) {
	for _, c := range []struct{ out, tail, last string }{
		{"", "", ""},
		{"one", "one", "one"},
		{"one\ntwo\n", "two", "two"},
		{"one\ntwo\n\n", "", "two"},
	} {
		if got := unionCommitTail(c.out); got != c.tail {
			t.Errorf("unionCommitTail(%q) = %q, want %q", c.out, got, c.tail)
		}
		if got := unionCommitLastLine(c.out); got != c.last {
			t.Errorf("unionCommitLastLine(%q) = %q, want %q", c.out, got, c.last)
		}
	}
}
