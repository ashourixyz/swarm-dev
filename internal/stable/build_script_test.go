package stable

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// These tests run the real scripts/build.sh, the release contract, under the bash on PATH with a stub go.
// go.yml's build contract step builds the real binaries.

// buildScriptGo is the stub go. It logs each call to GO_LOG, fails on the platform GO_FAIL names or the
// package GO_FAIL_PKG names, and otherwise writes a file at its -o path that differs for each binary.
const buildScriptGo = `#!/bin/sh
echo "GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED $*" >> "$GO_LOG"
out=
while [ $# -gt 1 ]; do [ "$1" != -o ] || out=$2; shift; done
[ "$1" != "$GO_FAIL_PKG" ] && [ "$GOOS/$GOARCH" != "$GO_FAIL" ] || exit 1
echo "binary of $1 for $GOOS/$GOARCH" > "$out"
`

// buildScriptOthers are files in --out that build.sh did not write and must leave: the second is a name it
// might pick for a temporary file.
var buildScriptOthers = []string{"SHA256SUMS.tmp", "sentinel"}

// buildScriptStub puts the stub go first on PATH, and gives the path of its log.
func buildScriptStub(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "go.log")
	// The lock keeps a child forked meanwhile from holding the stub open, when Linux refuses to run it.
	syscall.ForkLock.RLock()
	err := os.WriteFile(filepath.Join(dir, "go"), []byte(buildScriptGo), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GO_LOG", log)
	t.Setenv("GO_FAIL", "")
	t.Setenv("GO_FAIL_PKG", "")
	return log
}

// buildScriptRun runs scripts/build.sh with args in dir, and gives its stdout, stderr and exit code.
func buildScriptRun(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	script, err := filepath.Abs(answersTestBuild)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), answersTestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{script}, args...)...)
	var out, errOut strings.Builder
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &errOut
	var exit *exec.ExitError
	if err := cmd.Run(); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("build.sh %v did not run to its end: %v, %v\n%s", args, err, ctx.Err(), errOut.String())
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// buildScriptAssets gives the platform and name of each asset the contract names, in its order.
func buildScriptAssets(t *testing.T) []ContractAsset {
	t.Helper()
	c, err := ParseContract([]byte(answersTestContract))
	if err != nil {
		t.Fatal(err)
	}
	return c.Assets
}

// buildScriptWrite writes text to the file name in dir.
func buildScriptWrite(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// buildScriptWantOthers checks that each of buildScriptOthers still holds its own name in dir.
func buildScriptWantOthers(t *testing.T, dir string) {
	t.Helper()
	for _, name := range buildScriptOthers {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != name {
			t.Errorf("%s, which build.sh did not write, holds %q (%v), want it left alone", name, got, err)
		}
	}
}

// If --list named another platform, program, checksum file or signer, or ran go, this goes red.
func TestBuildScriptList(t *testing.T) {
	log := buildScriptStub(t)
	got, stderr, code := buildScriptRun(t, "", "--list")
	if got != answersTestContract || code != 0 {
		t.Errorf("--list exited %d and printed\n%swant\n%s%s", code, got, answersTestContract, stderr)
	}
	if calls, err := os.ReadFile(log); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--list ran go: %s (%v)", calls, err)
	}
	if _, err := os.Stat("../../.github/workflows/release.yml"); err != nil {
		t.Errorf("the signer workflow: %v", err)
	}
}

// If --list needed go, or any program but bash and dirname, an installed copy with no Go could not read it.
func TestBuildScriptListNoGo(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"bash", "dirname"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	got, stderr, code := buildScriptRun(t, "", "--list")
	if got != answersTestContract || code != 0 {
		t.Errorf("--list with no go on PATH exited %d and printed\n%swant\n%s%s", code, got, answersTestContract, stderr)
	}
}

// If a build lost -trimpath or CGO_ENABLED=0, skipped a binary, wrote a wrong sum, or touched a file in
// --out that is not its own, this goes red. The first build makes --out, the second finds it there.
func TestBuildScriptBuild(t *testing.T) {
	log := buildScriptStub(t)
	out := filepath.Join(t.TempDir(), "out")
	var calls strings.Builder
	files := append([]string{"SHA256SUMS"}, buildScriptOthers...)
	for _, a := range buildScriptAssets(t) {
		goos, goarch, _ := strings.Cut(a.Platform, "/")
		program, _, _ := strings.Cut(a.Name, "-")
		fmt.Fprintf(&calls, "GOOS=%s GOARCH=%s CGO_ENABLED=0 build -trimpath -o %s ./cmd/%s\n",
			goos, goarch, filepath.Join(out, a.Name), program)
		files = append(files, a.Name)
	}
	if _, stderr, code := buildScriptRun(t, "", "--out", out); code != 0 {
		t.Fatalf("a build into a missing --out exited %d\n%s", code, stderr)
	}
	for _, name := range buildScriptOthers {
		buildScriptWrite(t, out, name, name)
	}
	buildScriptWrite(t, filepath.Dir(log), filepath.Base(log), "")
	if _, stderr, code := buildScriptRun(t, "", "--out", out); code != 0 {
		t.Fatalf("a build into an --out that is there exited %d\n%s", code, stderr)
	}
	if got, err := os.ReadFile(log); err != nil || string(got) != calls.String() {
		t.Errorf("go's calls (%v):\n%swant\n%s", err, got, calls.String())
	}
	buildScriptWantOthers(t, out)
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(files)
	if !slices.Equal(got, files) {
		t.Errorf("--out holds %v, want %v", got, files)
	}
	buildScriptWantSums(t, out)
}

// buildScriptWantSums checks dir's SHA256SUMS: a "<sha256>  <asset>" line for each asset, in --list's order.
func buildScriptWantSums(t *testing.T, dir string) {
	t.Helper()
	var want strings.Builder
	for _, a := range buildScriptAssets(t) {
		binary, err := os.ReadFile(filepath.Join(dir, a.Name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&want, "%x  %s\n", sha256.Sum256(binary), a.Name)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS")); err != nil || string(got) != want.String() {
		t.Errorf("SHA256SUMS (%v) holds\n%swant\n%s", err, got, want.String())
	}
}

// If a failed build left a SHA256SUMS, its own or an older one, a release could ship with sums that do not
// cover it. The ghshim build fails after every swarm binary built.
func TestBuildScriptFailedBuild(t *testing.T) {
	for _, tc := range []struct{ fail, value, says string }{
		{"GO_FAIL", "linux/arm64", "build: swarm linux/arm64 failed; no SHA256SUMS written\n"},
		{"GO_FAIL_PKG", "./cmd/ghshim", "build: ghshim darwin/arm64 failed; no SHA256SUMS written\n"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			buildScriptStub(t)
			t.Setenv(tc.fail, tc.value)
			out := t.TempDir()
			for _, name := range append([]string{"SHA256SUMS"}, buildScriptOthers...) {
				buildScriptWrite(t, out, name, name)
			}
			_, stderr, code := buildScriptRun(t, "", "--out", out)
			if code == 0 || !strings.HasSuffix(stderr, tc.says) {
				t.Errorf("the build exited %d, want a failure that ends %q\n%s", code, tc.says, stderr)
			}
			if _, err := os.Stat(filepath.Join(out, "SHA256SUMS")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the failed build left a SHA256SUMS (%v)", err)
			}
			buildScriptWantOthers(t, out)
		})
	}
}

// If a relative --out were taken from the repo root, not the current directory, this goes red.
func TestBuildScriptRelativeOut(t *testing.T) {
	buildScriptStub(t)
	cwd := t.TempDir()
	if _, stderr, code := buildScriptRun(t, cwd, "--out", "rel"); code != 0 {
		t.Fatalf("the build exited %d\n%s", code, stderr)
	}
	buildScriptWantSums(t, filepath.Join(cwd, "rel"))
}

// If an unknown argument passed, a misspelt --list would build or do nothing and exit 0.
func TestBuildScriptUnknownArgument(t *testing.T) {
	buildScriptStub(t)
	if _, stderr, code := buildScriptRun(t, "", "--bogus"); code != 2 {
		t.Errorf("--bogus exited %d, want 2\n%s", code, stderr)
	}
}
