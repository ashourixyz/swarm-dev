package starter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests run the real bin/swarm.sh of an installed copy of the plugin that has no binary yet, under
// the bash on PATH, with a stub gh, uname and go. Nothing here reaches the network.

const (
	copyRepoRoot = "../.."
	copyRepo     = "ashourixyz/swarm-dev"
	copyMarket   = "swarm-dev"
	copyMainRef  = "refs/heads/main"
	// copyCommit is where the release's tag is. The other two are other releases' commits.
	copyCommit  = "1366655d122831b7f3c404a933541bc144d52efb"
	copyOther   = "e8ffb92e936e0b82d23fd821f88a6a7889ceed04"
	copyAnother = "097c6ca7ed0f8b4e5f091046fd916fc19fc33bb6"
	// copyTimeout ends a call that never would. A hung stub sleeps for longer (stubSleep).
	copyTimeout = 2 * time.Minute
	copyKillGap = 5 * time.Second
)

// stubSleep is how a stub hangs: past copyTimeout, so a call that waits for it fails its test.
const stubSleep = "exec sleep 600\n"

// stubGh plays gh for one release, as the STUB_ names in its environment say, and logs each call's
// arguments, each with a tab after it. As in gh, attestation verify checks a flag only when it is given,
// and an unknown flag fails. It takes only the two --jq programs it can answer. It ignores ALRM, as a Go
// program does.
const stubGh = `#!/bin/sh
{ printf '%s\t' "$@"; echo; } >> "$STUB_DIR/gh.log"
[ "$1" != --version ] || { echo "gh version $STUB_GH_VERSION (2026-09-15)"; exit 0; }
pos= host= repo= signer= digest= ref= format= jq= dir= names=
while [ $# -gt 0 ]; do
  case "$1" in
    --hostname) host=$2 ;; --repo) repo=$2 ;; --signer-workflow) signer=$2 ;; --source-digest) digest=$2 ;;
    --source-ref) ref=$2 ;; --format) format=$2 ;; --jq) jq=$2 ;; --dir) dir=$2 ;; --pattern) names="$names $2" ;;
    -*) exit 1 ;;
    *) pos="$pos $1"; shift; continue ;;
  esac
  shift 2
done
set -- $pos
if [ "$1 $2" = "release download" ]; then
  [ -z "$STUB_DOWNLOAD_ERROR" ] || { echo "$STUB_DOWNLOAD_ERROR" >&2; exit 1; }
  [ "$repo" = "github.com/$STUB_REPO" ] || exit 1
  for n in $names; do [ ! -f "$STUB_DIR/release/$n" ] || cp "$STUB_DIR/release/$n" "$dir/" || exit 1; done
  exit 0
fi
echo "noise from gh" >&2
trap '' ALRM
if [ "$1" = "$STUB_HANG" ]; then
  [ -z "$STUB_DEAF" ] || trap '' TERM
  echo $$ > "$STUB_DIR/gh.pid"
  ` + stubSleep + `fi
[ "$host" = github.com ] || exit 1
case "$1 $2" in
  "api repos/$STUB_REPO/git/ref/tags/"*)
    [ -n "$STUB_TAG" ] && [ "$jq" = "$STUB_TAG_JQ" ] || exit 1
    echo "$STUB_TAG" ;;
  "attestation verify")
    cmp -s "$3" "$STUB_DIR/genuine" && [ "$repo" = "$STUB_REPO" ] || exit 1
    [ "${signer:-$STUB_SIGNER}" = "$STUB_SIGNER" ] && [ "${ref:-$STUB_REF}" = "$STUB_REF" ] || exit 1
    [ "$STUB_VERIFY_FAILS" != all ] && [ -z "$STUB_VERIFY_FAILS" -o -z "$digest" ] || exit 1
    found=
    for c in $STUB_ATTESTED; do [ "${digest:-$c}" != "$c" ] || found="$found $c"; done
    [ -n "$found" ] || exit 1
    [ -n "$format$jq" ] || exit 0
    [ "$format" = json ] && [ "$jq" = "$STUB_LIST_JQ" ] || exit 1
    printf '%s\n' $found ;;
  *) exit 1 ;;
esac
`

// The two --jq programs stubGh answers: the tag's object, and the commits of the attestations verified.
const (
	stubTagJQ  = `.object.type + " " + .object.sha`
	stubListJQ = `[.[].verificationResult.signature.certificate.sourceRepositoryDigest] | unique | .[]`
)

const stubUname = `#!/bin/sh
case "$1" in -s) echo "$STUB_OS" ;; -m) echo "$STUB_ARCH" ;; *) exit 1 ;; esac
`

// stubGo logs each call. Its build writes a script to -o, fails (STUB_GO=fail), or hangs with half a file
// written (STUB_GO=hold).
const stubGo = `#!/bin/sh
echo "$*" >> "$STUB_DIR/go.log"
[ "$1" = build ] && [ "$STUB_GO" != fail ] || exit 1
out=
while [ $# -gt 1 ]; do [ "$1" != -o ] || out=$2; shift; done
if [ "$STUB_GO" = hold ]; then
  echo '#!/bin/sh' > "$out"; echo held > "$STUB_DIR/held"
  ` + stubSleep + `fi
printf '#!/bin/sh\necho "built $1"\n' > "$out" && chmod +x "$out"
`

// stubAsset is the release's binary. It logs its own path, SWARMDEV_BIN and its arguments, and answers the
// guard hook as the guard does when it refuses a call.
const stubAsset = `#!/bin/sh
{ printf '%s\t' "$0" "$SWARMDEV_BIN" "$@"; echo; } >> "$STUB_DIR/asset.log"
case "$1" in
  version) ;;
  _guard) echo "merge-guard: ` + stubAnswer + `" >&2; exit 2 ;;
  *) echo "ran $1" ;;
esac
`

const stubAnswer = "refused by the release's binary"

// copyMainGo is the source a copy builds its binary from. It prints what stubGo's build prints.
const copyMainGo = `package main

import "os"

func main() { os.Stdout.WriteString("built " + os.Args[1] + "\n") }
`

// copyTools are the programs the starter, the hook and the stubs run. A copy's PATH is the stubs and these
// alone, so no other gh or go is ever found. A machine has one of the last two or both.
var copyTools = []string{"bash", "cat", "chmod", "cmp", "cp", "dirname", "mkdir", "mktemp", "mv", "perl", "ps", "rm",
	"sleep", "sha256sum", "shasum"}

// copyHostile is what a caller's environment gives the constants of bin/binary.sh: values that would drop a
// check if the file read them. A constant it does not name gets "x".
var copyHostile = map[string]string{
	"BINARY_ATTEST_SECONDS": "600",
	"BINARY_WITHIN_GRACE":   "600",
	"BINARY_GH_MIN":         "0.0.0",
	"BINARY_SOURCE_REF":     "refs/heads/other",
	"BINARY_COMMIT_RE":      ".",
	"BINARY_NAME_RE":        ".",
	"BINARY_CANNOT":         "1",
}

// installedCopy is one installed copy of the plugin, and the release and stubs its calls meet.
type installedCopy struct {
	t       *testing.T
	root    string            // the copy: <tmp>/plugins/cache/<marketplace>/swarm-dev/<version>
	stubs   string            // the folder of the stub programs
	state   string            // STUB_DIR: the release, and the stubs' logs
	path    string            // PATH
	asset   string            // the release's file for this machine
	version string            // plugin.json's
	env     map[string]string // every variable a call gets
	files   []string          // the names in root before any call
}

// copyMust ends the test on an error of its own setup.
func copyMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// stubWrite writes a program. The lock keeps a child forked meanwhile from holding it open, when Linux
// refuses to run it.
func stubWrite(t *testing.T, path, body string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	copyMust(t, err)
}

// copyWrite writes a plain file, and its folder.
func copyWrite(t *testing.T, path, body string) {
	t.Helper()
	copyMust(t, os.MkdirAll(filepath.Dir(path), 0o700))
	copyMust(t, os.WriteFile(path, []byte(body), 0o600))
}

// copyRead gives a file's text, and "" when it is not there.
func copyRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// copySigner is the signer workflow the real scripts/build.sh --list names.
func copySigner(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("bash", filepath.Join(copyRepoRoot, "scripts/build.sh"), "--list").Output()
	copyMust(t, err)
	for line := range strings.Lines(string(out)) {
		if f := strings.Split(strings.TrimSuffix(line, "\n"), "\t"); f[0] == "signer" {
			return f[1]
		}
	}
	t.Fatalf("scripts/build.sh --list names no signer:\n%s", out)
	return ""
}

// newCopy installs this tree's plugin from market, with no .git and no binary, and a good release of its
// version for this machine.
func newCopy(t *testing.T, market string) *installedCopy {
	t.Helper()
	tmp := t.TempDir()
	var plugin struct{ Version string }
	copyMust(t, json.Unmarshal([]byte(copyRead(t, filepath.Join(copyRepoRoot, ".claude-plugin/plugin.json"))), &plugin))
	c := &installedCopy{t: t, version: plugin.Version, asset: "swarm-" + runtime.GOOS + "-" + runtime.GOARCH,
		root:  filepath.Join(tmp, "plugins/cache", market, "swarm-dev", plugin.Version),
		stubs: filepath.Join(tmp, "stubs"), state: filepath.Join(tmp, "state")}
	tools := filepath.Join(tmp, "tools")
	for _, dir := range []string{c.root, c.stubs, c.state, tools, filepath.Join(tmp, "home"), filepath.Join(tmp, "work")} {
		copyMust(t, os.MkdirAll(dir, 0o700))
	}
	syscall.ForkLock.RLock() // the hook is run by its path, as stubWrite's programs are
	var err error
	for _, dir := range []string{"bin", "hooks", ".claude-plugin"} {
		err = errors.Join(err, os.CopyFS(filepath.Join(c.root, dir), os.DirFS(filepath.Join(copyRepoRoot, dir))))
	}
	syscall.ForkLock.RUnlock()
	copyMust(t, err)
	for _, name := range []string{"scripts/build.sh", "go.mod"} {
		copyWrite(t, filepath.Join(c.root, name), copyRead(t, filepath.Join(copyRepoRoot, name)))
	}
	copyWrite(t, filepath.Join(c.root, "cmd/swarm/main.go"), copyMainGo)
	c.files = c.names()

	for name, body := range map[string]string{"gh": stubGh, "uname": stubUname, "go": stubGo} {
		stubWrite(t, filepath.Join(c.stubs, name), body)
	}
	for _, name := range copyTools {
		if at, err := exec.LookPath(name); err == nil {
			copyMust(t, os.Symlink(at, filepath.Join(tools, name)))
		} else if !strings.HasPrefix(name, "sha") {
			t.Fatal(err)
		}
	}
	c.path = c.stubs + ":" + tools
	c.release(stubAsset)
	copyWrite(t, filepath.Join(c.state, "genuine"), stubAsset)

	c.env = map[string]string{"HOME": filepath.Join(tmp, "home"), "TMPDIR": tmp, "PWD": filepath.Join(tmp, "work"),
		"STUB_DIR": c.state, "STUB_REPO": copyRepo, "STUB_GH_VERSION": "2.68.0",
		"STUB_OS":     map[string]string{"darwin": "Darwin", "linux": "Linux"}[runtime.GOOS],
		"STUB_ARCH":   map[string]string{"amd64": "x86_64", "arm64": "arm64"}[runtime.GOARCH],
		"STUB_SIGNER": "github.com/" + copyRepo + "/" + copySigner(t),
		"STUB_TAG":    "commit " + copyCommit, "STUB_ATTESTED": copyCommit, "STUB_REF": copyMainRef,
		"STUB_TAG_JQ": stubTagJQ, "STUB_LIST_JQ": stubListJQ}
	constants := regexp.MustCompile(`(?m)^(BINARY_[A-Z_]+)=`).FindAllStringSubmatch(copyRead(t, c.binarySh()), -1)
	if len(constants) == 0 {
		t.Fatal("bin/binary.sh sets no constant, so the environment tests nothing")
	}
	for _, m := range constants {
		c.env[m[1]] = "x"
		if v, ok := copyHostile[m[1]]; ok {
			c.env[m[1]] = v
		}
	}
	return c
}

func (c *installedCopy) binarySh() string { return filepath.Join(c.root, "bin/binary.sh") }

// release sets the bytes of the release's binary, and its line in SHA256SUMS.
func (c *installedCopy) release(body string) {
	c.t.Helper()
	copyWrite(c.t, filepath.Join(c.state, "release", c.asset), body)
	copyWrite(c.t, filepath.Join(c.state, "release/SHA256SUMS"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(body)), c.asset))
}

// constant rewrites the one line of the copy's bin/binary.sh that sets name. The line must hold a plain
// value: one read from the environment would pass unseen once it is rewritten.
func (c *installedCopy) constant(name, value string) {
	c.t.Helper()
	text, line := copyRead(c.t, c.binarySh()), regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(name)+`=[^$\n]*$`)
	if n := len(line.FindAllString(text, -1)); n != 1 {
		c.t.Fatalf("bin/binary.sh has %d lines that set %s to a plain value, want 1", n, name)
	}
	copyWrite(c.t, c.binarySh(), line.ReplaceAllLiteralString(text, name+"="+value))
}

// names gives the names in the copy's root.
func (c *installedCopy) names() []string {
	c.t.Helper()
	entries, err := os.ReadDir(c.root)
	copyMust(c.t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// added gives the names calls have added to the copy's root: "swarm" is its binary, and any other is a
// leftover.
func (c *installedCopy) added() string {
	c.t.Helper()
	return strings.Join(slices.DeleteFunc(c.names(), func(n string) bool { return slices.Contains(c.files, n) }), " ")
}

// copyResult is how a call ended.
type copyResult struct {
	code           int
	stdout, stderr string
}

// command is a program with the copy's PATH and environment and nothing of this process's own, in a process
// group of its own that ctx's end kills.
func (c *installedCopy) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = c.env["PWD"], []string{"PATH=" + c.path}
	for k, v := range c.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = copyKillGap
	return cmd
}

// run runs a program to its end, with stdin.
func (c *installedCopy) run(stdin, name string, args ...string) copyResult {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), copyTimeout)
	defer cancel()
	cmd := c.command(ctx, name, args...)
	var out, errOut bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errOut
	var exit *exec.ExitError
	if err := cmd.Run(); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		c.stubGone()
		c.t.Fatalf("%s %v did not end on its own: %v\n%s", name, args, err, errOut.String())
	}
	return copyResult{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

// swarm runs the copy's bin/swarm.sh.
func (c *installedCopy) swarm(args ...string) copyResult {
	c.t.Helper()
	return c.run("", "bash", append([]string{filepath.Join(c.root, "bin/swarm.sh")}, args...)...)
}

// stubGone fails when the gh that hung is still there, or never ran, and leaves none.
func (c *installedCopy) stubGone() {
	c.t.Helper()
	if c.env["STUB_HANG"] == "" {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(copyRead(c.t, filepath.Join(c.state, "gh.pid"))))
	if err != nil {
		c.t.Errorf("no gh hung: %v", err)
	} else if syscall.Kill(pid, syscall.SIGKILL) == nil {
		c.t.Errorf("gh, pid %d, was still running", pid)
	}
}

// calls gives the arguments of each gh call but --version.
func (c *installedCopy) calls() [][]string {
	c.t.Helper()
	var calls [][]string
	for line := range strings.Lines(copyRead(c.t, filepath.Join(c.state, "gh.log"))) {
		if args := strings.Split(strings.TrimSuffix(line, "\t\n"), "\t"); args[0] != "--version" {
			calls = append(calls, args)
		}
	}
	return calls
}

// verbs names the gh calls in order: download, tag, verify, and list for a verify that asks which commits.
func (c *installedCopy) verbs() string {
	c.t.Helper()
	var verbs []string
	for _, args := range c.calls() {
		verb := map[string]string{"release": "download", "api": "tag", "attestation": "verify"}[args[0]]
		if slices.Contains(args, "--format") {
			verb = "list"
		}
		verbs = append(verbs, verb)
	}
	return strings.Join(verbs, " ")
}

// goCalls gives the log of the stub go.
func (c *installedCopy) goCalls() string {
	c.t.Helper()
	return copyRead(c.t, filepath.Join(c.state, "go.log"))
}

// want checks how a call ended and what it left in the copy.
func (c *installedCopy) want(got copyResult, code int, stdout, added string) {
	c.t.Helper()
	if got.code != code || got.stdout != stdout || c.added() != added {
		c.t.Errorf("exit %d, stdout %q, added %q; want %d, %q, %q\nstderr: %s",
			got.code, got.stdout, c.added(), code, stdout, added, got.stderr)
	}
}

// wantLine checks that stderr is one line of the starter's that names each cause.
func (c *installedCopy) wantLine(stderr string, causes ...string) {
	c.t.Helper()
	if !strings.HasPrefix(stderr, "binary: ") || strings.Index(stderr, "\n") != len(stderr)-1 {
		c.t.Errorf("stderr is not one line that starts `binary: `:\n%s", stderr)
	}
	for _, cause := range causes {
		if !strings.Contains(stderr, cause) {
			c.t.Errorf("stderr does not name %q:\n%s", cause, stderr)
		}
	}
}

// stubFlag gives the value of a flag in a gh call, "" when it is not there.
func stubFlag(args []string, name string) string {
	if i := slices.Index(args, name); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// If the first call ran the download with no attestation, or read the tag or verified with another
// repository, signer, commit or ref than the release's, this goes red.
func TestFirstCallVerifiesTheRelease(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	c.want(c.swarm("status"), 0, "ran status\n", "swarm")
	binary := filepath.Join(c.root, "swarm")
	if got, want := copyRead(t, filepath.Join(c.state, "asset.log")), binary+"\t"+binary+"\tstatus\t\n"; got != want {
		t.Errorf("the binary's path, SWARMDEV_BIN and arguments were %q, want %q", got, want)
	}
	if got := c.verbs(); got != "download tag verify" {
		t.Fatalf("gh calls: %s", got)
	}
	calls := c.calls()
	if want := "repos/" + copyRepo + "/git/ref/tags/v" + c.version; !slices.Contains(calls[1], want) {
		t.Errorf("the tag read is %q, want it of %s", calls[1], want)
	}
	for flag, want := range map[string]string{"--hostname": "github.com", "--repo": copyRepo,
		"--signer-workflow": c.env["STUB_SIGNER"], "--source-digest": copyCommit, "--source-ref": copyMainRef} {
		if got := stubFlag(calls[2], flag); got != want {
			t.Errorf("gh attestation verify %s is %q, want %q", flag, got, want)
		}
	}
}

// If a download that fails a check were installed, run, or built around with go, a row goes red.
func TestFirstCallRefusesAnUnprovenBinary(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		env    map[string]string
		body   string // the release's binary, when not the attested one
		badSum bool
		verbs  string
		causes []string
	}{
		"attested at another commit": {env: map[string]string{"STUB_ATTESTED": copyOther},
			verbs: "download tag verify list", causes: []string{copyOther, copyCommit}},
		"attested at two other commits": {env: map[string]string{"STUB_ATTESTED": copyAnother + " " + copyOther},
			verbs: "download tag verify list", causes: []string{copyOther, copyAnother, copyCommit}},
		"built from another branch": {env: map[string]string{"STUB_REF": "refs/heads/other"},
			verbs: "download tag verify list", causes: []string{"verify failed", copyCommit}},
		"gh fails": {env: map[string]string{"STUB_VERIFY_FAILS": "all"},
			verbs: "download tag verify list", causes: []string{"verify failed", copyCommit}},
		"the verify fails, the list names the tag's commit": {env: map[string]string{"STUB_VERIFY_FAILS": "gate"},
			verbs: "download tag verify list", causes: []string{"verify failed", copyCommit}},
		"not the release's bytes": {body: stubAsset + "# changed\n",
			verbs: "download tag verify list", causes: []string{"verify failed"}},
		"the tag read fails": {env: map[string]string{"STUB_TAG": ""}, verbs: "download tag", causes: []string{"tag"}},
		"a short commit": {env: map[string]string{"STUB_TAG": "commit " + copyCommit[:12]},
			verbs: "download tag", causes: []string{"commit " + copyCommit[:12]}},
		"an annotated tag": {env: map[string]string{"STUB_TAG": "tag " + copyCommit},
			verbs: "download tag", causes: []string{"tag " + copyCommit}},
		"a wrong checksum": {badSum: true, verbs: "download", causes: []string{"SHA-256"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			maps.Copy(c.env, row.env)
			if row.body != "" {
				c.release(row.body)
			}
			if row.badSum {
				copyWrite(t, filepath.Join(c.state, "release/SHA256SUMS"), strings.Repeat("0", 64)+"  "+c.asset+"\n")
			}
			got := c.swarm("status")
			c.want(got, 1, "", "")
			c.wantLine(got.stderr, row.causes...)
			if verbs := c.verbs(); verbs != row.verbs || c.goCalls() != "" {
				t.Errorf("gh calls %q and go calls %q, want %q and none", verbs, c.goCalls(), row.verbs)
			}
		})
	}
}

// If a hung gh were left to run, or the limit or the grace came from the caller's environment, a row goes
// red. A deaf gh ignores TERM, so only the KILL ends it.
func TestFirstCallStopsAHungGh(t *testing.T) {
	t.Parallel()
	for _, row := range []struct{ hang, deaf, verbs string }{
		{"api", "", "download tag"}, {"api", "deaf", "download tag"},
		{"attestation", "", "download tag verify"}, {"attestation", "deaf", "download tag verify"},
	} {
		t.Run(row.hang+row.deaf, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			c.constant("BINARY_ATTEST_SECONDS", "1")
			c.constant("BINARY_WITHIN_GRACE", "1")
			c.env["STUB_HANG"], c.env["STUB_DEAF"] = row.hang, row.deaf
			got := c.swarm("status")
			c.stubGone()
			c.want(got, 1, "", "")
			c.wantLine(got.stderr, "no answer")
			if verbs := c.verbs(); verbs != row.verbs {
				t.Errorf("gh calls %q, want %q", verbs, row.verbs)
			}
		})
	}
}

// If a version that is no plain name reached the tag read, whose path it would change, or a copy with none
// did not say to reinstall the plugin it was installed as, this goes red.
func TestFirstCallRefusesABadVersion(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		market, plugin string
		causes         []string
	}{
		"a path":              {copyMarket, `{"version": "0.31.91/../../x"}`, []string{"0.31.91/../../x"}},
		"none":                {copyMarket, `{"name": "swarm-dev"}`, []string{"reinstall", "swarm-dev@swarm-dev,"}},
		"none, in a pre copy": {copyMarket + "-pre", `{"name": "swarm-dev"}`, []string{"reinstall", "swarm-dev@swarm-dev-pre,"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, row.market)
			copyWrite(t, filepath.Join(c.root, ".claude-plugin/plugin.json"), row.plugin)
			got := c.swarm("status")
			c.want(got, 1, "", "")
			c.wantLine(got.stderr, row.causes...)
			if verbs := c.verbs(); strings.Contains(verbs, "tag") || strings.Contains(verbs, "verify") {
				t.Errorf("gh calls: %s", verbs)
			}
		})
	}
}

// If version printed more than its line, left the copy with no binary, ran an older version's gh shim, or
// failed when the download does, this goes red.
func TestFirstCallVersion(t *testing.T) {
	t.Parallel()
	t.Run("fetches", func(t *testing.T) {
		t.Parallel()
		c := newCopy(t, copyMarket)
		shim := filepath.Join(t.TempDir(), "swarm-dev/0.30.0/bin/gh-shim")
		copyMust(t, os.MkdirAll(shim, 0o700))
		stubWrite(t, filepath.Join(shim, "gh"), "#!/bin/sh\necho \"$*\" >> \"$STUB_DIR/shim.log\"\nexit 1\n")
		c.path = shim + ":" + c.path
		got := c.swarm("version")
		c.want(got, 0, "swarm-dev "+c.version+"\n", "swarm")
		if calls := copyRead(t, filepath.Join(c.state, "shim.log")); got.stderr != "" || calls != "" {
			t.Errorf("stderr %q and the old shim's calls %q, want none", got.stderr, calls)
		}
	})
	t.Run("download fails", func(t *testing.T) {
		t.Parallel()
		c := newCopy(t, copyMarket)
		c.env["STUB_DOWNLOAD_ERROR"], c.env["STUB_GO"] = "no such host", "fail"
		got := c.swarm("version")
		c.want(got, 0, "swarm-dev "+c.version+"\n", "")
		c.wantLine(got.stderr, "download", "no such host")
	})
}

// If a download that cannot work here did not build the source beside it, or did not say so and why, a row
// goes red. So does one where go fails or is absent and the call does not name what it needs.
func TestFirstCallBuildsFromSource(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		env    map[string]string
		noGh   bool
		verbs  string
		causes []string
	}{
		"offline": {env: map[string]string{"STUB_DOWNLOAD_ERROR": "dial tcp: lookup api.github.com: no such host"},
			verbs: "download", causes: []string{"no such host"}},
		"not logged in": {env: map[string]string{"STUB_DOWNLOAD_ERROR": "To get started with GitHub CLI, please run:  gh auth login\nAlternatively, populate GH_TOKEN"},
			verbs: "download", causes: []string{"gh auth login"}},
		"no asset": {env: map[string]string{"STUB_DOWNLOAD_ERROR": "no assets to download"},
			verbs: "download", causes: []string{"no assets"}},
		"riscv64":    {env: map[string]string{"STUB_OS": "Linux", "STUB_ARCH": "riscv64"}, causes: []string{"linux/riscv64"}},
		"gh too old": {env: map[string]string{"STUB_GH_VERSION": "2.67.0"}, causes: []string{"2.67.0"}},
		"gh odd":     {env: map[string]string{"STUB_GH_VERSION": "DEV"}, causes: []string{"gh version DEV"}},
		"no gh":      {noGh: true, causes: []string{"gh is not on PATH"}},
	} {
		for _, goDoes := range []string{"builds", "fail", "absent"} {
			t.Run(name+", go "+goDoes, func(t *testing.T) {
				t.Parallel()
				c := newCopy(t, copyMarket)
				maps.Copy(c.env, row.env)
				c.env["STUB_GO"] = goDoes
				if row.noGh {
					copyMust(t, os.Remove(filepath.Join(c.stubs, "gh")))
				}
				if goDoes == "absent" {
					copyMust(t, os.Remove(filepath.Join(c.stubs, "go")))
				}
				got := c.swarm("status")
				if goDoes == "builds" {
					c.want(got, 0, "built status\n", "swarm")
					c.wantLine(got.stderr, append(row.causes, "from source")...)
				} else {
					c.want(got, 1, "", "")
					c.wantLine(got.stderr, append(row.causes, copyGoVersion(t))...)
				}
				if verbs := c.verbs(); verbs != row.verbs {
					t.Errorf("gh calls %q, want %q", verbs, row.verbs)
				}
				if built := strings.HasPrefix(c.goCalls(), "build "); built != (goDoes != "absent") {
					t.Errorf("go %s, and its calls were %q", goDoes, c.goCalls())
				}
			})
		}
	}
}

// copyGoVersion is the version go.mod's go line names, as a line of the starter's writes it.
func copyGoVersion(t *testing.T) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^go (\S+)$`).FindStringSubmatch(copyRead(t, filepath.Join(copyRepoRoot, "go.mod")))
	if m == nil {
		t.Fatal("go.mod has no go line")
	}
	return "Go " + m[1]
}

// If the build the starter runs were one the real go refuses, this goes red.
func TestFirstCallBuildsWithTheRealGo(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	goBin, err := exec.LookPath("go")
	copyMust(t, err)
	cache, err := exec.Command(goBin, "env", "GOCACHE").Output()
	copyMust(t, err)
	stub := filepath.Join(c.stubs, "go")
	copyMust(t, os.Remove(stub))
	copyMust(t, os.Symlink(goBin, stub))
	c.env["GOCACHE"], c.env["STUB_DOWNLOAD_ERROR"] = strings.TrimSpace(string(cache)), "no such host"
	got := c.swarm("status")
	c.want(got, 0, "built status\n", "swarm")
	c.wantLine(got.stderr, "from source")
}

// If a build went into a folder where the binary belongs, this goes red.
func TestFirstCallBuildsIntoNoFolder(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	folder := filepath.Join(c.root, "swarm")
	copyMust(t, os.Mkdir(folder, 0o700))
	c.env["STUB_DOWNLOAD_ERROR"] = "no such host"
	got := c.swarm("status")
	c.want(got, 1, "", "swarm")
	c.wantLine(got.stderr, "no such host", folder)
	left, err := os.ReadDir(folder)
	if err != nil || len(left) != 0 || c.goCalls() != "" {
		t.Errorf("the folder holds %v (%v), and go's calls were %q; want nothing and none", left, err, c.goCalls())
	}
}

// If a KILL in the middle of a build left half a binary where the next call runs it, this goes red.
func TestFirstCallKilledMidBuild(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	c.env["STUB_DOWNLOAD_ERROR"], c.env["STUB_GO"] = "no such host", "hold"
	ctx, cancel := context.WithTimeout(t.Context(), copyTimeout)
	defer cancel()
	cmd := c.command(ctx, "bash", filepath.Join(c.root, "bin/swarm.sh"), "status")
	copyMust(t, cmd.Start())
	for copyRead(t, filepath.Join(c.state, "held")) == "" {
		if ctx.Err() != nil {
			t.Fatal("the call never got to its build")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel() // KILLs the call's group
	if err := cmd.Wait(); err == nil {
		t.Fatal("the call ended on its own")
	}
	if left := strings.Fields(c.added()); slices.Contains(left, "swarm") || len(left) != 1 {
		t.Errorf("the KILL left %q, want the build's own file and no swarm", left)
	}
	c.env["STUB_GO"] = ""
	if got := c.swarm("status"); got.code != 0 || got.stdout != "built status\n" {
		t.Errorf("the next call: exit %d, stdout %q\n%s", got.code, got.stdout, got.stderr)
	}
}

// If a call left the copy's merge-guard hook without the binary, or the hook looked for it in another place
// than the starter puts it, this goes red: the hook would then refuse by word. update runs the new copy's
// version, and upgrade and an agent start fetch through swarm.sh as status does.
func TestFirstCallLeavesTheGuardItsBinary(t *testing.T) {
	t.Parallel()
	for _, call := range []string{"status", "version"} {
		t.Run(call, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			if got := c.swarm(call); got.code != 0 {
				t.Fatalf("swarm.sh %s: exit %d\n%s", call, got.code, got.stderr)
			}
			copyMust(t, os.Remove(filepath.Join(c.state, "asset.log")))
			got := c.run(`{"tool_name": "Bash", "tool_input": {"command": "gh pr merge 7"}}`, filepath.Join(c.root, "hooks/merge-guard.sh"))
			if got.code != 2 || got.stdout != "" || got.stderr != "merge-guard: "+stubAnswer+"\n" {
				t.Errorf("the hook: exit %d, stdout %q, stderr %q; want the binary's own answer", got.code, got.stdout, got.stderr)
			}
			want := filepath.Join(c.root, "swarm") + "\t\t_guard\tmerge\t" + c.root + "\t\n"
			if ran := copyRead(t, filepath.Join(c.state, "asset.log")); ran != want {
				t.Errorf("the hook ran %q, want %q", ran, want)
			}
		})
	}
}
