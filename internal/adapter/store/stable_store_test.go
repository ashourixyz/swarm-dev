package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// stableStoreTestBound is the bound a stub contract runs under: long enough for bash to start on a
// loaded machine, and short enough that a stub that sleeps is cut well before the test's own limit.
const stableStoreTestBound = 2 * time.Second

// stableStoreTestRoot makes a plugin root whose scripts/build.sh is body, and gives the root.
func stableStoreTestRoot(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "build.sh"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// If ReleaseContract ran another script, passed another argument than --list (a bare build.sh builds
// every binary), or mixed bash's stderr into the answer, swarm.sh stable would read a contract the
// plugin does not have: this goes red.
func TestReleaseContractGivesTheScriptsStdout(t *testing.T) {
	root := stableStoreTestRoot(t, "printf 'arg:%s\\n' \"$@\"\necho noise >&2\n")
	got, err := (Files{}).ReleaseContract(root, stableStoreTestBound)
	if err != nil || string(got) != "arg:--list\n" {
		t.Errorf("ReleaseContract = %q, %v; want %q and nil", got, err, "arg:--list\n")
	}
}

// If ReleaseContract built the script's path some other way than root/scripts/build.sh, the real
// tree's contract would not be found: this goes red.
func TestReleaseContractReadsTheTreesContract(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Files{}).ReleaseContract(root, stableStoreTestBound)
	if err != nil || !strings.Contains(string(got), "\nsigner\t") {
		t.Errorf("ReleaseContract(%s) = %q, %v; want the contract, with its signer line", root, got, err)
	}
}

// If ReleaseContract gave a failed script's output as an answer, a contract cut off half way would
// read as a whole one: this goes red.
func TestReleaseContractFailedScriptIsAnError(t *testing.T) {
	root := stableStoreTestRoot(t, "echo 'asset\tdarwin/arm64\tswarm-darwin-arm64'\nexit 3\n")
	got, err := (Files{}).ReleaseContract(root, stableStoreTestBound)
	if err == nil || got != nil || errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "build.sh --list") {
		t.Errorf("ReleaseContract = %q, %v; want no answer and an error naming the script, not a cut", got, err)
	}
}

// If ReleaseContract waited for a script that never ends, swarm.sh stable would hang with it; if it
// gave the cut as some other error, its caller could not say it was cut: this goes red.
func TestReleaseContractCutAtItsBound(t *testing.T) {
	root := stableStoreTestRoot(t, "exec sleep 30\n")
	bound := 200 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := (Files{}).ReleaseContract(root, bound)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "build.sh --list") {
			t.Errorf("ReleaseContract = %v; want an error naming the script that wraps context.DeadlineExceeded", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ReleaseContract did not return within 10 s of a 200 ms bound")
	}
}

// If ReleaseContract started bash with no root, or with no time left, it would run a scripts/build.sh
// under the cwd, or one no bound holds: this goes red.
func TestReleaseContractStartsNothingWithoutRootOrBound(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	root := stableStoreTestRoot(t, "touch '"+mark+"'\necho the cwd contract\n")
	t.Chdir(root)
	if got, err := (Files{}).ReleaseContract("", stableStoreTestBound); err == nil || got != nil {
		t.Errorf("ReleaseContract(\"\") = %q, %v; want no answer and an error", got, err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("ReleaseContract(\"\") ran the cwd's scripts/build.sh")
	}
	if _, err := (Files{}).ReleaseContract(root, 0); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ReleaseContract with a bound of 0 = %v; want context.DeadlineExceeded", err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("ReleaseContract with a bound of 0 ran the script")
	}
}

// stableStoreTestMasks are the umasks CreatePrivateDir is tested under: none at all, the usual 022, and
// 0277, which takes the owner's own write and run bits.
var stableStoreTestMasks = []int{0, 0o022, 0o277}

// If CreatePrivateDir made the folder wider than 0700 at first and narrowed it after (a mkdir at 0777,
// then a chmod), another user could put a file or a symlink in it under a umask of 0 before the chmod;
// if it dropped the chmod, a umask of 0277 would leave the folder 0500: this goes red.
func TestCreatePrivateDirIs0700FromTheStart(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	gap := privateDirGap
	t.Cleanup(func() { privateDirGap = gap })
	for _, mask := range stableStoreTestMasks {
		dir := filepath.Join(t.TempDir(), "swarm-stable.1.0")
		var atGap fs.FileMode
		privateDirGap = func(path string) { atGap = privatePerm(t, path) }
		syscall.Umask(mask)
		err := (Files{}).CreatePrivateDir(dir)
		syscall.Umask(privateFixtureMask)
		if err != nil {
			t.Fatalf("umask %04o: CreatePrivateDir = %v, want nil", mask, err)
		}
		if atGap&0o077 != 0 {
			t.Errorf("umask %04o: the folder was %v before its chmod, want no bit for the group or others", mask, atGap)
		}
		if got := privatePerm(t, dir); got != privateDirMode {
			t.Errorf("umask %04o: the folder is %v, want %v", mask, got, fs.FileMode(privateDirMode))
		}
	}
}

// If CreatePrivateDir took a folder that was already there, it could hand on files another run, or
// another user, put in it; if it followed a symlink, it would chmod the folder the link names; if it
// made a parent, a folder under a removed one would come back: this goes red.
func TestCreatePrivateDirRefusesWhatIsThere(t *testing.T) {
	privateUmask(t, privateFixtureMask)
	root := t.TempDir()
	dir, file, link, dangling := filepath.Join(root, "dir"), filepath.Join(root, "file"), filepath.Join(root, "link"), filepath.Join(root, "dangling")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "gone"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, file, link, dangling} {
		if err := (Files{}).CreatePrivateDir(path); !errors.Is(err, fs.ErrExist) {
			t.Errorf("CreatePrivateDir(%s) = %v, want an error wrapping fs.ErrExist", filepath.Base(path), err)
		}
	}
	if got := privatePerm(t, dir); got != 0o755 {
		t.Errorf("the folder there before is %v, want its 0755 kept", got)
	}
	if _, err := os.Lstat(filepath.Join(root, "gone")); err == nil {
		t.Error("CreatePrivateDir made the folder a dangling symlink names")
	}
	under := filepath.Join(root, "missing", "dir")
	if err := (Files{}).CreatePrivateDir(under); err == nil || errors.Is(err, fs.ErrExist) {
		t.Errorf("CreatePrivateDir(%s) = %v, want the os error for a missing parent", under, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "missing")); err == nil {
		t.Error("CreatePrivateDir made a missing parent")
	}
}
