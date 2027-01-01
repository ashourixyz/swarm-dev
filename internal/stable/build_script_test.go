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
// package GO_FAIL_PKG names, and otherwise writes a file at its -o path that differs for each binary. Its
// go list prints GO_MODULES/<program>-<os>-<arch>, or nothing where there is no such file, and fails on the
// one GO_FAIL_LIST names.
const buildScriptGo = `#!/bin/sh
if [ "$1" = list ]; then
  for pkg; do :; done
  echo "GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED list $2 $pkg" >> "$GO_LOG"
  links="${pkg#./cmd/}-$GOOS-$GOARCH"
  [ ! -f "$GO_MODULES/$links" ] || cat "$GO_MODULES/$links"
  [ "$links" != "$GO_FAIL_LIST" ]
  exit
fi
echo "GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=$CGO_ENABLED $*" >> "$GO_LOG"
out=
while [ $# -gt 1 ]; do [ "$1" != -o ] || out=$2; shift; done
[ "$1" != "$GO_FAIL_PKG" ] && [ "$GOOS/$GOARCH" != "$GO_FAIL" ] || exit 1
echo "binary of $1 for $GOOS/$GOARCH" > "$out"
`

// buildScriptOthers are files in --out that build.sh did not write and must leave: the second is a name it
// might pick for a temporary file.
var buildScriptOthers = []string{"SHA256SUMS.tmp", "sentinel"}

// buildScriptLicences is the file of the linked modules' licences.
const buildScriptLicences = "THIRD-PARTY-LICENSES"

// buildScriptStub puts the stub go first on PATH, and gives the path of its log. swarm links one module,
// example.com/a v1.2.3, which has one licence file, on every platform, and ghshim links none.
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
	t.Setenv("GO_FAIL_LIST", "")
	t.Setenv("GO_MODULES", t.TempDir())
	a := buildScriptModule(t, "example.com/a", "v1.2.3", map[string]string{"LICENSE": "a's licence\n"})
	for _, asset := range buildScriptAssets(t) {
		if strings.HasPrefix(asset.Name, "swarm-") {
			buildScriptLinks(t, asset.Name, a)
		}
	}
	return log
}

// buildScriptModule writes a module's files, each by its slash path, into a new folder, and gives the
// line build.sh has go list print for a package of it.
func buildScriptModule(t *testing.T, path, version string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		buildScriptWrite(t, dir, name, text)
	}
	return path + "\t" + version + "\t" + dir + "\n"
}

// buildScriptLinks has the stub's go list print lines for binary, a <program>-<os>-<arch>.
func buildScriptLinks(t *testing.T, binary string, lines ...string) {
	t.Helper()
	buildScriptWrite(t, os.Getenv("GO_MODULES"), binary, strings.Join(lines, ""))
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

// If a build lost -trimpath or CGO_ENABLED=0, listed modules with cgo or without -deps, skipped a binary, wrote a wrong sum, or touched a file in
// --out that is not its own, this goes red. The first build makes --out, the second finds it there.
func TestBuildScriptBuild(t *testing.T) {
	log := buildScriptStub(t)
	out := filepath.Join(t.TempDir(), "out")
	var lists, builds strings.Builder
	files := append([]string{"SHA256SUMS", buildScriptLicences}, buildScriptOthers...)
	for _, a := range buildScriptAssets(t) {
		goos, goarch, _ := strings.Cut(a.Platform, "/")
		program, _, _ := strings.Cut(a.Name, "-")
		fmt.Fprintf(&lists, "GOOS=%s GOARCH=%s CGO_ENABLED=0 list -deps ./cmd/%s\n", goos, goarch, program)
		fmt.Fprintf(&builds, "GOOS=%s GOARCH=%s CGO_ENABLED=0 build -trimpath -o %s ./cmd/%s\n",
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
	if got, err := os.ReadFile(log); err != nil || string(got) != lists.String()+builds.String() {
		t.Errorf("go's calls (%v):\n%swant\n%s%s", err, got, lists.String(), builds.String())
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

// If the licences file lost a module that one program links on one platform alone, a licence file by its
// name's case, its folder or the rest of its name, any of a file's text, or its module's name and version,
// or took a file from testdata/ or a .go file, this goes red.
func TestBuildScriptLicences(t *testing.T) {
	buildScriptStub(t)
	a := buildScriptModule(t, "example.com/a", "v1.2.3", map[string]string{
		"LICENSE":                    "a's licence,\n\nwith no newline at its end",
		"LICENSE-3RD-PARTY.md":       "# The third parties\n",
		"PATENTS":                    "a's patents\n",
		"SQLITE-LICENSE":             "the blessing\n",
		"sub folder/deep/Licence":    "a licence two folders down\n",
		"sub folder/deep/a.go":       "package deep\n",
		"README.md":                  "not a licence\n",
		"license.go":                 "package a\n",
		"testdata/LICENSE":           "a test's file\n",
		"sub folder/testdata/NOTICE": "a test's file\n",
	})
	b := buildScriptModule(t, "example.com/b", "v0.0.0-20230129092748-24d4a6f8daec", map[string]string{
		"copying.txt": "b's copying\n", "COPYRIGHT": "b's copyright\n", "Notice": "b's notice\n",
	})
	for _, asset := range buildScriptAssets(t) {
		if strings.HasPrefix(asset.Name, "swarm-") {
			buildScriptLinks(t, asset.Name, a, a)
		}
	}
	buildScriptLinks(t, "ghshim-linux-amd64", b)
	out := t.TempDir()
	if _, stderr, code := buildScriptRun(t, "", "--out", out); code != 0 {
		t.Fatalf("the build exited %d\n%s", code, stderr)
	}
	const (
		headA = "===== example.com/a v1.2.3 "
		headB = "===== example.com/b v0.0.0-20230129092748-24d4a6f8daec "
		want  = headA + "LICENSE =====\n\na's licence,\n\nwith no newline at its end\n\n" +
			headA + "LICENSE-3RD-PARTY.md =====\n\n# The third parties\n\n\n" +
			headA + "PATENTS =====\n\na's patents\n\n\n" +
			headA + "SQLITE-LICENSE =====\n\nthe blessing\n\n\n" +
			headA + "sub folder/deep/Licence =====\n\na licence two folders down\n\n\n" +
			headB + "COPYRIGHT =====\n\nb's copyright\n\n\n" +
			headB + "Notice =====\n\nb's notice\n\n\n" +
			headB + "copying.txt =====\n\nb's copying\n\n\n"
	)
	if got, err := os.ReadFile(filepath.Join(out, buildScriptLicences)); err != nil || string(got) != want {
		t.Errorf("%s (%v) holds\n%s\nwant\n%s", buildScriptLicences, err, got, want)
	}
}

// If a failed build left a SHA256SUMS, its own or an older one, a release could ship with sums that do not
// cover it, or without a licence it must carry. The ghshim build fails after every swarm binary built.
func TestBuildScriptFailedBuild(t *testing.T) {
	const noSums = "build: no SHA256SUMS written\n"
	env := func(name, value string) func(*testing.T) { return func(t *testing.T) { t.Setenv(name, value) } }
	links := func(binary, line string) func(*testing.T) {
		return func(t *testing.T) { buildScriptLinks(t, binary, line) }
	}
	for _, tc := range []struct {
		name  string
		fault func(*testing.T)
		says  string
	}{
		{"a swarm build", env("GO_FAIL", "linux/arm64"), "build: swarm linux/arm64 failed; no SHA256SUMS written\n"},
		{"a ghshim build", env("GO_FAIL_PKG", "./cmd/ghshim"), "build: ghshim darwin/arm64 failed; no SHA256SUMS written\n"},
		{"swarm's go list", env("GO_FAIL_LIST", "swarm-linux-arm64"), "build: licences failed: go list for swarm linux/arm64\n" + noSums},
		{"ghshim's go list", env("GO_FAIL_LIST", "ghshim-linux-amd64"), "build: licences failed: go list for ghshim linux/amd64\n" + noSums},
		{"swarm links no module", links("swarm-linux-amd64", ""), "build: licences failed: swarm linux/amd64 links no module\n" + noSums},
		{"a module with no folder", links("swarm-linux-amd64", "example.com/b\tv1.0.0\t\n"),
			"build: licences failed: go list gives no folder for example.com/b v1.0.0\n" + noSums},
		{"a module whose folder is gone", links("swarm-linux-amd64", "example.com/b\tv1.0.0\t/no/such/folder\n"),
			"build: licences failed: cannot list the files of example.com/b v1.0.0\n" + noSums},
		{"a module with no licence file", func(t *testing.T) {
			buildScriptLinks(t, "ghshim-darwin-amd64", buildScriptModule(t, "example.com/b", "v1.0.0",
				map[string]string{"license.go": "package b\n", "testdata/LICENSE": "a test's file\n"}))
		}, "build: licences failed: example.com/b v1.0.0 has no licence file\n" + noSums},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buildScriptStub(t)
			tc.fault(t)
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
