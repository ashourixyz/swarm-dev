package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runMainEnv makes the test binary run as the program, so a test sees its real exit code and output.
const runMainEnv = "RELEASEPLAN_TEST_MAIN"

// runBound is how long one git call or one run of the program may take, on a slow machine.
const runBound = 60 * time.Second

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(99) // main exits, so this is a main that returned
	}
	os.Exit(m.Run())
}

// writeProgram writes body to path as a program, holding syscall.ForkLock so no child another test forks
// holds it open for writing while it is run.
func writeProgram(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// fixture is a checkout with two commits, a stub gh and the file GITHUB_OUTPUT names.
type fixture struct {
	repo, bin, out string
	base, bump     string // the commits of version 1.0.0 and version 1.1.0
}

func (f fixture) git(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", f.repo}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f fixture) commit(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(f.repo, ".claude-plugin", "plugin.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"name": "p", "version": "`+version+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", "-A")
	f.git(t, "commit", "-qm", version)
	return f.git(t, "rev-parse", "HEAD")
}

// newFixture makes the checkout, whose build.sh lists one binary and the checksums file, and a gh whose
// prerelease is behind the bump and which gives tag and releases for v1.1.0's: each a line of sh.
func newFixture(t *testing.T, tag, releases string) fixture {
	t.Helper()
	dir := t.TempDir()
	f := fixture{repo: filepath.Join(dir, "repo"), bin: filepath.Join(dir, "bin"), out: filepath.Join(dir, "out")}
	writeProgram(t, filepath.Join(f.repo, "scripts", "build.sh"),
		"[ \"$*\" = --list ] || exit 1\nprintf 'asset\\tlinux/amd64\\tswarm-linux-amd64\\nchecksums\\tSHA256SUMS\\tsha256\\n'\n")
	f.git(t, "init", "-q")
	f.base, f.bump = f.commit(t, "1.0.0"), f.commit(t, "1.1.0")
	writeProgram(t, filepath.Join(f.bin, "gh"), `#!/bin/sh
BUMP=`+f.bump+`
case "$*" in
  "api repos/o/r/git/ref/heads/prerelease") echo '{"ref": "refs/heads/prerelease", "object": {"type": "commit", "sha": "`+f.base+`"}}' ;;
  "api repos/o/r/compare/`+f.base+`...`+f.bump+`") echo '{"status": "ahead"}' ;;
  "api repos/o/r/git/ref/tags/v1.1.0") `+tag+` ;;
  "api --paginate repos/o/r/releases?per_page=100") `+releases+` ;;
  *) echo "no answer for gh $*" >&2; exit 1 ;;
esac
`)
	if err := os.WriteFile(f.out, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// run runs the program in the checkout for the push of the bump, writing to output, and gives its exit
// code, its stdout and its stderr.
func (f fixture) run(t *testing.T, output string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Dir = f.repo
	cmd.Env = append(os.Environ(), runMainEnv+"=1", "PATH="+f.bin+":"+os.Getenv("PATH"),
		"REPO=o/r", "SHA="+f.bump, "BEFORE="+f.base, "REF=", "GITHUB_OUTPUT="+output)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("running %s: %v", os.Args[0], err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

func (f fixture) output(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(f.out)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const (
	absent = `echo 'gh: Not Found (HTTP 404)' >&2; exit 1`
	tagged = `echo '{"ref": "refs/tags/v1.1.0", "object": {"type": "commit", "sha": "'$BUMP'"}}'`
	whole  = `echo '[{"tag_name": "v1.1.0", "draft": false, "assets": [{"name": "swarm-linux-amd64", "state": "uploaded"}, {"name": "SHA256SUMS", "state": "uploaded"}]}]'`
)

// TestReleaseplanWritesThePlan goes red when main drops a variable the plan needs, reads git, gh or
// scripts/build.sh --list from anywhere but the folder it runs in, or writes GITHUB_OUTPUT any other
// lines than the plan's.
func TestReleaseplanWritesThePlan(t *testing.T) {
	for _, c := range []struct{ name, tag, releases, steps, why string }{
		{"a new release", absent, `echo '[]'`, "draft attach publish move", "has no tag and no release"},
		{"a release left before its move", tagged, whole, "move", "is published with every file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, c.tag, c.releases)
			code, stdout, stderr := f.run(t, f.out)
			want := "publish-release: steps=" + c.steps + " (v1.1.0 at " + f.bump[:7] + " " + c.why + "; prerelease at " + f.base[:7] + " is behind it)\n"
			if code != 0 || stdout != want || stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
			}
			if got, want := f.output(t), "steps="+c.steps+"\ntag=v1.1.0\n"; got != want {
				t.Errorf("GITHUB_OUTPUT holds %q; want %q", got, want)
			}
		})
	}
}

// TestReleaseplanPlansNoneWithNoBump goes red when main drops BEFORE, which would make every push to main
// a bump: its plan would then call gh, and refuse on a version already released.
func TestReleaseplanPlansNoneWithNoBump(t *testing.T) {
	f := newFixture(t, absent, `echo '[]'`)
	f.base = f.bump // the version at BEFORE is the pushed commit's
	writeProgram(t, filepath.Join(f.bin, "gh"), "#!/bin/sh\necho \"gh $*\"\nexit 1\n")
	code, stdout, stderr := f.run(t, f.out)
	want := "publish-release: steps=none (the version \"1.1.0\" at " + f.bump[:7] + " is BEFORE's: no bump)\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if got := f.output(t); got != "steps=none\n" {
		t.Errorf("GITHUB_OUTPUT holds %q; want steps=none alone", got)
	}
}

// TestReleaseplanRefusesWithNoOutput goes red when a refusal exits 0, says nothing or writes a line to
// GITHUB_OUTPUT.
func TestReleaseplanRefusesWithNoOutput(t *testing.T) {
	f := newFixture(t, tagged, `echo '[]'`)
	code, stdout, stderr := f.run(t, f.out)
	want := "publish-release: the tag v1.1.0 is at " + f.bump[:7] + " with no published release (no release), and plan publishes only a release whose tag does not exist yet\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, want)
	}
	if got := f.output(t); got != "" {
		t.Errorf("GITHUB_OUTPUT holds %q; want nothing", got)
	}
}

// TestReleaseplanRefusesAnOutputItCannotWrite goes red when a plan that never reached GITHUB_OUTPUT
// exits 0, which would leave the workflow with no steps and a green job.
func TestReleaseplanRefusesAnOutputItCannotWrite(t *testing.T) {
	f := newFixture(t, absent, `echo '[]'`)
	code, stdout, stderr := f.run(t, filepath.Join(f.repo, "missing", "out"))
	if want := "publish-release: cannot write the plan to GITHUB_OUTPUT\n"; code != 1 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, want)
	}
}
