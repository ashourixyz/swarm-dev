package starter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// These tests run an installed copy's download, its quarantine check and its update, with
// first_call_test.go's copy and stub gh.

const (
	fetchMark   = "com.apple.quarantine"
	fetchXattr  = "/usr/bin/xattr"
	fetchClean  = "" // a stub xattr's answer: no mark
	fetchFails  = "fails"
	fetchNone   = "missing"
	fetchSettle = 20 * time.Second // how long a signalled call may take to end
	fetchPoll   = 10 * time.Millisecond
)

var fetchZero = strings.Repeat("0", 64) // no file's SHA-256

// fetchHold is a stub's function: hold <what> <text> writes text to <what>.<pid>, then waits until the
// test makes <what>.<pid>.go.
const fetchHold = `#!/bin/sh
hold() { echo "$2" > "$STUB_DIR/$1.$$"; while [ ! -e "$STUB_DIR/$1.$$.go" ]; do sleep 0.05; done; }
`

// fetchStubMv holds each rename onto STUB_HOLD_MV, naming its source.
const fetchStubMv = fetchHold + `for a; do from=$to; to=$a; done
[ "$to" != "$STUB_HOLD_MV" ] || hold mv "$from"
exec "${0%/*}/../tools/mv" "$@"
`

// fetchStubXattr logs the file, and gives it STUB_XATTR as an attribute, or fails, when it is named
// STUB_MARKED.
const fetchStubXattr = `#!/bin/sh
echo "$*" >> "$STUB_DIR/xattr.log"
echo com.apple.provenance
[ "${1##*/}" = "$STUB_MARKED" ] || exit 0
[ "$STUB_XATTR" != ` + fetchFails + ` ] || exit 1
echo "$STUB_XATTR"
`

// fetchStubRan logs its own name and fails.
const fetchStubRan = `#!/bin/sh
echo "$0 $*" >> "$STUB_DIR/ran.log"
exit 1
`

func fetchSum(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }

// fetchShim adds the gh shim's binary to the release, with its line in SHA256SUMS, and gives its name. The
// stub gh attests one body, stubAsset, so a shim of those bytes is attested and any other is not.
func fetchShim(c *installedCopy, body, sum string) string {
	c.t.Helper()
	name := strings.Replace(c.asset, "swarm-", "ghshim-", 1)
	copyWrite(c.t, filepath.Join(c.state, "release", name), body)
	sums := filepath.Join(c.state, "release/SHA256SUMS")
	copyWrite(c.t, sums, copyRead(c.t, sums)+sum+"  "+name+"\n")
	return name
}

// fetchAfterDownload makes the stub gh go on with script once it has downloaded, dir being the folder.
func fetchAfterDownload(c *installedCopy, script string) {
	c.t.Helper()
	gh := filepath.Join(c.stubs, "gh")
	copyMust(c.t, os.Rename(gh, gh+"-release"))
	stubWrite(c.t, gh, fetchHold+`"$0-release" "$@" || exit
[ "$1 $2" = "release download" ] || exit 0
while [ $# -gt 1 ]; do [ "$1" != --dir ] || dir=$2; shift; done
`+script+"\n")
}

// fetchUntil waits until ok, and ends the test when it never is.
func fetchUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(copyTimeout); !ok(); time.Sleep(fetchPoll) {
		if time.Now().After(end) {
			t.Fatalf("never saw %s", what)
		}
	}
}

// fetchHeld waits until n stubs hold, or have held, on what, and gives their files.
func fetchHeld(c *installedCopy, what string, n int) []string {
	c.t.Helper()
	var held []string
	fetchUntil(c.t, fmt.Sprintf("%d of %s", n, what), func() bool {
		all, err := filepath.Glob(filepath.Join(c.state, what+".*[0-9]"))
		copyMust(c.t, err)
		held = slices.DeleteFunc(all, func(f string) bool { return copyRead(c.t, f) == "" })
		return len(held) == n
	})
	return held
}

// fetchLet lets a held stub go on.
func fetchLet(c *installedCopy, held string) {
	c.t.Helper()
	copyWrite(c.t, held+".go", "")
}

// fetchRun is a call that runs while the test goes on.
type fetchRun struct {
	cmd         *exec.Cmd
	out, errOut bytes.Buffer // read only once done is closed
	done        chan struct{}
}

// fetchStart starts the copy's swarm.sh status in a process group of its own. perl gives INT its default
// back, which a test run in the background has ignored, and bash could not trap it then.
func fetchStart(c *installedCopy) *fetchRun {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), copyTimeout)
	r := &fetchRun{done: make(chan struct{})}
	r.cmd = c.command(ctx, "perl", "-e", `$SIG{INT} = "DEFAULT"; exec @ARGV or exit 127`,
		"bash", filepath.Join(c.root, "bin/swarm.sh"), "status")
	r.cmd.Stdout, r.cmd.Stderr = &r.out, &r.errOut
	copyMust(c.t, r.cmd.Start())
	go func() {
		_ = r.cmd.Wait() // its end is read from ProcessState
		close(r.done)
	}()
	c.t.Cleanup(func() { cancel(); <-r.done })
	return r
}

// fetchGhCall runs a gh call through the copy's own shim, and gives the binary that took it, by its path
// in the copy, and its arguments but the shim's path.
func fetchGhCall(c *installedCopy) string {
	c.t.Helper()
	log, shim := filepath.Join(c.state, "asset.log"), filepath.Join(c.root, "bin/gh-shim/gh")
	copyMust(c.t, os.Remove(log))
	if got := c.run("", shim, "pr", "view", "7"); got.code != 0 || got.stderr != "" {
		c.t.Errorf("a gh call: %+v", got)
	}
	ran := slices.DeleteFunc(strings.Fields(copyRead(c.t, log)), func(f string) bool { return f == shim })
	if len(ran) == 0 {
		c.t.Fatal("a gh call started none of the copy's binaries")
	}
	rel, err := filepath.Rel(c.root, ran[0])
	copyMust(c.t, err)
	return strings.Join(append([]string{rel}, ran[1:]...), " ")
}

// If a first call left out the gh shim's binary, attested it less strictly than swarm's, or left its
// folder, or a second call asked, summed or installed anything again, this goes red.
func TestFetchInstallsBothOnce(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	shim := fetchShim(c, stubAsset, fetchSum(stubAsset))
	got := c.swarm("status")
	c.want(got, 0, "ran status\n", "ghshim swarm")
	if verbs := c.verbs(); got.stderr != "" || verbs != "download tag verify tag verify" {
		t.Fatalf("stderr %q, gh calls %s", got.stderr, verbs)
	}
	swarm, lean := c.calls()[2], c.calls()[4]
	if i := slices.Index(lean, filepath.Join(filepath.Dir(swarm[2]), shim)); i != 2 {
		t.Errorf("the second attestation is not of the shim: %q", lean)
	} else if !slices.Equal(swarm[3:], lean[3:]) {
		t.Errorf("the shim is attested with %q, want swarm's %q", lean[3:], swarm[3:])
	}
	if ran := fetchGhCall(c); ran != "ghshim pr view 7" {
		t.Errorf("a gh call ran %q", ran)
	}

	stat := func() (all [2]os.FileInfo) {
		for i, name := range []string{"swarm", "ghshim"} {
			info, err := os.Stat(filepath.Join(c.root, name))
			copyMust(t, err)
			all[i] = info
		}
		return all
	}
	for _, name := range []string{"gh", "uname", "sha256sum", "shasum"} {
		stubWrite(t, filepath.Join(c.stubs, name), fetchStubRan)
	}
	was := stat()
	c.want(c.swarm("status"), 0, "ran status\n", "ghshim swarm")
	for i, now := range stat() {
		if !os.SameFile(was[i], now) || !was[i].ModTime().Equal(now.ModTime()) {
			t.Errorf("the second call changed %s", now.Name())
		}
	}
	if ran := copyRead(t, filepath.Join(c.state, "ran.log")); ran != "" {
		t.Errorf("the second call started:\n%s", ran)
	}
}

// If a gh shim's binary that fails a check were installed, stopped the call, or left an earlier one beside
// the new swarm, a row goes red.
func TestFetchGoesOnWithNoShim(t *testing.T) {
	t.Parallel()
	const other = stubAsset + "# changed\n"
	for name, row := range map[string]struct{ body, sum, verbs, cause string }{
		"a wrong checksum":     {stubAsset, fetchZero, "download tag verify", "SHA-256"},
		"a failed attestation": {other, fetchSum(other), "download tag verify tag verify list", "verify failed"},
		"none in the release":  {verbs: "download tag verify"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			stubWrite(t, filepath.Join(c.root, "ghshim"), "#!/bin/sh\necho stale\n")
			shim := ""
			if row.body != "" {
				shim = fetchShim(c, row.body, row.sum)
			}
			got := c.swarm("status")
			c.want(got, 0, "ran status\n", "swarm")
			if row.cause != "" {
				c.wantLine(got.stderr, shim, row.cause)
			} else if got.stderr != "" {
				t.Errorf("stderr %q, want none", got.stderr)
			}
			if verbs := c.verbs(); verbs != row.verbs {
				t.Errorf("gh calls %q, want %q", verbs, row.verbs)
			}
			if ran := fetchGhCall(c); ran != "swarm _gh-shim pr view 7" {
				t.Errorf("a gh call ran %q", ran)
			}
		})
	}
}

// If a machine got another machine's binary, the download asked for more or less than its three files or
// in two calls, or scripts/build.sh named a release file otherwise, this goes red.
func TestFetchPicksTheAsset(t *testing.T) {
	t.Parallel()
	list, err := exec.Command("bash", filepath.Join(copyRepoRoot, "scripts/build.sh"), "--list").Output()
	copyMust(t, err)
	var published, named []string
	for line := range strings.Lines(string(list)) {
		switch f := strings.Split(strings.TrimSpace(line), "\t"); f[0] {
		case "asset":
			published = append(published, f[2])
		case "checksums":
			published = append(published, f[1])
		}
	}
	for _, row := range []struct{ os, arch, platform string }{
		{"Darwin", "arm64", "darwin-arm64"}, {"Darwin", "x86_64", "darwin-amd64"},
		{"Linux", "aarch64", "linux-arm64"}, {"Linux", "x86_64", "linux-amd64"},
	} {
		named = append(named, "swarm-"+row.platform, "ghshim-"+row.platform)
		t.Run(row.platform, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			c.env["STUB_OS"], c.env["STUB_ARCH"], c.asset = row.os, row.arch, "swarm-"+row.platform
			c.release(stubAsset)
			xattr := filepath.Join(c.state, "xattr")
			stubWrite(t, xattr, fetchStubXattr)
			c.constant("BINARY_XATTR", xattr)
			c.want(c.swarm("status"), 0, "ran status\n", "swarm")
			if verbs := c.verbs(); verbs != "download tag verify" {
				t.Fatalf("gh calls: %s", verbs)
			}
			call, asked := c.calls()[0], []string(nil)
			for i, arg := range call {
				if arg == "--pattern" {
					asked = append(asked, call[i+1])
				}
			}
			slices.Sort(asked)
			if want := []string{"SHA256SUMS", "ghshim-" + row.platform, "swarm-" + row.platform}; !slices.Equal(asked, want) {
				t.Errorf("gh was asked for %q, want %q", asked, want)
			}
			if repo := stubFlag(call, "--repo"); repo != "github.com/"+copyRepo || !slices.Contains(call, "v"+c.version) {
				t.Errorf("the download is %q, want v%s of github.com/%s", call, c.version, copyRepo)
			}
			if dir := stubFlag(call, "--dir"); filepath.Dir(dir) != c.root {
				t.Errorf("the download went to %s, want a folder in the copy", dir)
			}
		})
	}
	named = append(named, "SHA256SUMS")
	slices.Sort(named)
	slices.Sort(published)
	if !slices.Equal(published, named) {
		t.Errorf("scripts/build.sh publishes %q, and the starter asks for %q", published, named)
	}
}

// If a download with no one line of its own in SHA256SUMS, another sum there, or no program to sum it with
// were attested or installed, a row goes red.
func TestFetchChecksTheSum(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		sums   string // with SUM, ZERO and ASSET for their values
		causes string // between |s, "" for a download that passes
		noSum  bool
	}{
		"in binary mode, among others": {sums: "ZERO  swarm-plan9-arm64\nSUM *ASSET\nZERO  swarm-plan9-amd64\n"},
		"another sum":                  {sums: "ZERO  ASSET\n", causes: "SHA-256| ASSET"},
		"a name that ends like it":     {sums: "SUM  old-ASSET\n", causes: "SHA256SUMS| ASSET"},
		"a name that starts like it":   {sums: "SUM  ASSET-old\n", causes: "SHA256SUMS| ASSET"},
		"listed twice":                 {sums: "SUM  ASSET\nSUM *ASSET\n", causes: "SHA256SUMS| ASSET"},
		"not listed":                   {sums: "SUM  swarm-plan9-amd64\n", causes: "SHA256SUMS| ASSET"},
		"no sum program":               {sums: "SUM  ASSET\n", causes: "sha256sum|ASSET", noSum: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			fill := strings.NewReplacer("SHA256SUMS", "SHA256SUMS", "SUM", fetchSum(stubAsset), "ZERO", fetchZero, "ASSET", c.asset)
			copyWrite(t, filepath.Join(c.state, "release/SHA256SUMS"), fill.Replace(row.sums))
			fetchShim(c, stubAsset, fetchSum(stubAsset)) // a good one, which a refused swarm keeps out
			if row.noSum {
				for _, name := range []string{"sha256sum", "shasum"} {
					copyMust(t, os.RemoveAll(filepath.Join(c.stubs, "../tools", name))) // a machine may have one alone
				}
			}
			got := c.swarm("status")
			if row.causes == "" {
				c.want(got, 0, "ran status\n", "ghshim swarm")
				return
			}
			c.want(got, 1, "", "")
			c.wantLine(got.stderr, strings.Split(fill.Replace(row.causes), "|")...)
			if verbs := c.verbs(); verbs != "download" {
				t.Errorf("gh calls %q, want the download alone", verbs)
			}
		})
	}
}

// If a call ran a binary that carries macOS's mark or whose mark it could not read, or attested one, or
// asked for the mark on Linux, a row goes red. So does one where a caller's BINARY_XATTR or an xattr first
// on PATH, which both find every file clean, answers for macOS's own.
func TestFetchQuarantine(t *testing.T) {
	t.Parallel()
	for _, where := range []string{"download", "downloaded shim", "present", "present shim"} {
		for _, xattr := range []string{fetchClean, fetchMark, fetchMark + "x", fetchFails, fetchNone, "on Linux"} {
			if xattr == fetchNone && strings.HasSuffix(where, "shim") {
				continue // the swarm binary's own check stops the call first
			}
			t.Run(where+" "+xattr, func(t *testing.T) {
				t.Parallel()
				c := newCopy(t, copyMarket)
				linux := xattr == "on Linux"
				c.env["STUB_OS"], c.env["OSTYPE"], c.env["STUB_ARCH"], c.asset = "Darwin", "darwin24", "arm64", "swarm-darwin-arm64"
				c.env["STUB_XATTR"] = xattr
				if linux {
					c.env["STUB_OS"], c.env["OSTYPE"], c.asset, c.env["STUB_XATTR"] = "Linux", "linux-gnu", "swarm-linux-arm64", fetchMark
				}
				c.release(stubAsset)
				shim := fetchShim(c, stubAsset, fetchSum(stubAsset))
				c.env["STUB_MARKED"] = map[string]string{"download": c.asset, "downloaded shim": shim, "present": "swarm", "present shim": "ghshim"}[where]
				real, clean := filepath.Join(c.state, "xattr"), filepath.Join(c.stubs, "xattr")
				if xattr != fetchNone {
					stubWrite(t, real, fetchStubXattr)
				}
				stubWrite(t, clean, "#!/bin/sh\n")
				c.constant("BINARY_XATTR", real)
				c.env["BINARY_XATTR"] = clean

				code, stdout, added, verbs := 0, "ran status\n", "ghshim swarm", "download tag verify tag verify"
				refused := xattr == fetchMark || xattr == fetchFails || xattr == fetchNone
				if strings.HasPrefix(where, "present") {
					verbs = ""
					stubWrite(t, filepath.Join(c.root, "swarm"), stubAsset)
					stubWrite(t, filepath.Join(c.root, "ghshim"), stubAsset)
				}
				switch {
				case refused && where == "downloaded shim":
					added, verbs = "swarm", "download tag verify"
				case refused && where == "download":
					code, stdout, added, verbs = 1, "", "", "download"
				case refused:
					code, stdout = 1, ""
				}
				got := c.swarm("status")
				c.want(got, code, stdout, added)
				if got := c.verbs(); got != verbs {
					t.Errorf("gh calls %q, want %q", got, verbs)
				}
				switch {
				case xattr == fetchMark:
					c.wantLine(got.stderr, c.env["STUB_MARKED"], fetchMark)
				case refused:
					c.wantLine(got.stderr, c.env["STUB_MARKED"], real)
				case got.stderr != "":
					t.Errorf("stderr %q, want none", got.stderr)
				}
				asked := copyRead(t, filepath.Join(c.state, "xattr.log"))
				if (asked == "") != (linux || xattr == fetchNone) {
					t.Errorf("xattr was asked about %q", asked)
				}
			})
		}
	}
}

// If the starter did not see the mark a real xattr writes, or saw one on a clean file, this goes red. Only
// a file that is no program is ever marked: macOS holds the start of a marked program behind a dialog.
func TestFetchRealQuarantine(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS has the quarantine mark")
	}
	const inert, value = "not a program\x00\n", "0081;00000000;Safari;"
	t.Run("download", func(t *testing.T) {
		t.Parallel()
		c := newCopy(t, copyMarket)
		c.release(inert)
		fetchAfterDownload(c, "exec "+fetchXattr+" -w "+fetchMark+" '"+value+"' \"$dir/"+c.asset+`"`)
		got := c.swarm("status")
		c.want(got, 1, "", "")
		c.wantLine(got.stderr, c.asset, fetchMark)
		if verbs := c.verbs(); verbs != "download" {
			t.Errorf("gh calls %q, want the download alone", verbs)
		}
	})
	t.Run("present", func(t *testing.T) {
		t.Parallel()
		c := newCopy(t, copyMarket)
		file := filepath.Join(c.root, "swarm")
		stubWrite(t, file, inert)
		copyMust(t, exec.Command(fetchXattr, "-w", fetchMark, value, file).Run())
		got := c.swarm("status")
		c.want(got, 1, "", "swarm")
		c.wantLine(got.stderr, file, fetchMark)
		copyMust(t, exec.Command(fetchXattr, "-d", fetchMark, file).Run())
		stubWrite(t, file, stubAsset) // the same file, now a program
		c.want(c.swarm("status"), 0, "ran status\n", "swarm")
		if verbs := c.verbs(); verbs != "" {
			t.Errorf("gh calls %q, want none", verbs)
		}
	})
}

// If two calls at once shared a folder, or put swarm in before the shim, before it is a program or by a
// copy in place, this goes red. Both have downloaded before either installs, and each rename onto swarm is
// held.
func TestFetchTwoAtOnce(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	fetchShim(c, stubAsset, fetchSum(stubAsset))
	fetchAfterDownload(c, `hold download "$dir"`)
	stubWrite(t, filepath.Join(c.stubs, "mv"), fetchStubMv)
	swarm, shim := filepath.Join(c.root, "swarm"), filepath.Join(c.root, "ghshim")
	c.env["STUB_HOLD_MV"] = swarm
	runs := []*fetchRun{fetchStart(c), fetchStart(c)}
	downloads := fetchHeld(c, "download", 2)

	fetchLet(c, downloads[0])
	first := fetchHeld(c, "mv", 1)[0]
	if copyRead(t, shim) != stubAsset || copyRead(t, swarm) != "" {
		t.Error("at the first rename onto swarm, want the shim in and no swarm")
	}
	fetchLet(c, first)
	fetchUntil(t, "the first swarm", func() bool { return copyRead(t, swarm) != "" })

	fetchLet(c, downloads[1])
	both := fetchHeld(c, "mv", 2)
	second := both[1-slices.Index(both, first)]
	from := strings.TrimSpace(copyRead(t, second))
	info, err := os.Stat(from)
	copyMust(t, err)
	if info.Mode()&0o111 == 0 || copyRead(t, from) != stubAsset || !strings.HasPrefix(from, filepath.Join(c.root, ".fetch-")) {
		t.Errorf("the second rename is of %s, mode %s; want the whole program in a .fetch- folder", from, info.Mode())
	}
	if got := c.run("", swarm, "meanwhile"); got != (copyResult{0, "ran meanwhile\n", ""}) {
		t.Errorf("the first swarm, during the second rename: %+v", got)
	}
	fetchLet(c, second)

	<-runs[0].done
	<-runs[1].done // each removes its folder as it ends
	for _, r := range runs {
		c.want(copyResult{r.cmd.ProcessState.ExitCode(), r.out.String(), r.errOut.String()}, 0, "ran status\n", "ghshim swarm")
	}
	if copyRead(t, swarm) != stubAsset || copyRead(t, shim) != stubAsset {
		t.Error("two calls at once left a binary that is not the release's")
	}
}

// If the fetch ran this copy's gh shim, which would log the download as an agent's, this goes red.
func TestFetchSkipsItsOwnShim(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket)
	shim := filepath.Join(c.root, "bin/gh-shim")
	stubWrite(t, filepath.Join(shim, "gh"), fetchStubRan)
	c.path = shim + ":" + c.path
	c.want(c.swarm("status"), 0, "ran status\n", "swarm")
	if ran := copyRead(t, filepath.Join(c.state, "ran.log")); ran != "" {
		t.Errorf("the fetch ran the shim:\n%s", ran)
	}
}

// If a call stopped in its download went on, left gh or gh's child running, or left a file a later call
// would run or trip on, a row goes red. A stopped call may leave its folder.
func TestFetchStopped(t *testing.T) {
	t.Parallel()
	const child, alone = `sleep 600 & echo "$$ $!" > "$STUB_DIR/cut.$$"; wait`, `echo $$ > "$STUB_DIR/cut.$$"; ` + stubSleep
	for _, row := range []struct {
		sig    syscall.Signal
		group  bool
		script string // an INT is ignored by a child sh starts in the background, which no real gh does
	}{{syscall.SIGTERM, false, child}, {syscall.SIGINT, true, alone}, {syscall.SIGKILL, true, child}} {
		t.Run(row.sig.String(), func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			gh := filepath.Join(c.stubs, "gh")
			fetchAfterDownload(c, row.script)
			r := fetchStart(c)
			pids := strings.Fields(copyRead(t, fetchHeld(c, "cut", 1)[0]))
			to := r.cmd.Process.Pid
			if row.group {
				to = -to
			}
			copyMust(t, syscall.Kill(to, row.sig))
			select {
			case <-r.done:
				if r.cmd.ProcessState.Success() {
					t.Error("the stopped call exited 0")
				}
			case <-time.After(fetchSettle):
				t.Errorf("the call still ran %s after the signal", fetchSettle)
			}
			for _, pid := range pids {
				fetchGone(t, pid)
			}
			if left := copyRead(t, filepath.Join(c.root, "swarm")); left != "" {
				t.Errorf("the stopped call left a swarm:\n%s", left)
			}
			files, err := filepath.Glob(filepath.Join(c.root, ".fetch-*/*"))
			copyMust(t, err)
			for _, file := range files {
				if info, err := os.Stat(file); err != nil || info.Mode()&0o111 != 0 {
					t.Errorf("the stopped call left %s, a program (%v)", file, err)
				}
			}
			copyMust(t, os.Rename(gh+"-release", gh))
			if got := c.swarm("status"); got.code != 0 || got.stdout != "ran status\n" {
				t.Errorf("the next call: %+v", got)
			}
			if calls := c.calls(); len(calls) != 4 || stubFlag(calls[0], "--dir") == stubFlag(calls[1], "--dir") {
				t.Errorf("gh calls %q, want a second download into a folder of its own", calls)
			}
		})
	}
}

// fetchGone fails when a process is still there copyKillGap from now, and leaves none.
func fetchGone(t *testing.T, pid string) {
	t.Helper()
	n, err := strconv.Atoi(pid)
	copyMust(t, err)
	for end := time.Now().Add(copyKillGap); syscall.Kill(n, 0) == nil; time.Sleep(fetchPoll) {
		if time.Now().After(end) {
			_ = syscall.Kill(n, syscall.SIGKILL)
			t.Errorf("gh or its child, pid %s, was still running", pid)
			return
		}
	}
}

// If update did not fetch before it ran, ran claude itself, handed the binary's update SWARMDEV_BIN, which
// would reach the new copy, or read the plugin's ID from a path that only looks like Claude Code's or from
// its record of installs, a row goes red.
func TestFetchUpdateNamesItsPlugin(t *testing.T) {
	t.Parallel()
	const pre = copyMarket + "-pre"
	for at, want := range map[string]string{
		"plugins/cache":  "swarm-dev@" + pre + "\t" + pre + "\t1",
		"plugins/caches": "swarm-dev@swarm-dev\tswarm-dev\t",
		"xplugins/cache": "swarm-dev@swarm-dev\tswarm-dev\t",
	} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, pre)
			copyMust(t, os.Remove(filepath.Join(c.root, "go.mod"))) // with its source it would build outside the cache
			root := filepath.Join(filepath.Dir(c.stubs), at, pre, "swarm-dev", c.version)
			if root != c.root {
				copyMust(t, os.MkdirAll(filepath.Dir(root), 0o700))
				copyMust(t, os.Rename(c.root, root))
				c.root = root
			}
			copyWrite(t, filepath.Join(c.env["HOME"], ".claude/plugins/installed_plugins.json"),
				`{"version": 2, "plugins": {"swarm-dev@other": [{"scope": "user", "installPath": "/x"}]}}`)
			stubWrite(t, filepath.Join(c.stubs, "claude"), fetchStubRan)
			c.env["SWARM_UPDATE_WAIT"] = "7"
			c.want(c.swarm("update"), 0, "ran update\n", "swarm")
			if got, want := copyRead(t, filepath.Join(c.state, "asset.log")), filepath.Join(c.root, "swarm")+"\t\tupdate\t"+want+"\t7\t\n"; got != want {
				t.Errorf("the binary's path, SWARMDEV_BIN and arguments were %q, want %q", got, want)
			}
			if ran := copyRead(t, filepath.Join(c.state, "ran.log")); ran != "" {
				t.Errorf("the starter ran %s", ran)
			}
		})
	}
}

// If update with no binary to run called claude, failed, or did not say what to run by hand, this goes red.
func TestFetchUpdateWithNoBinary(t *testing.T) {
	t.Parallel()
	c := newCopy(t, copyMarket+"-pre")
	copyMust(t, os.Remove(filepath.Join(c.root, "go.mod")))
	stubWrite(t, filepath.Join(c.stubs, "claude"), fetchStubRan)
	c.env["STUB_DOWNLOAD_ERROR"] = "no such host"
	got := c.swarm("update")
	c.want(got, 0, got.stdout, "")
	c.wantLine(got.stderr, "no such host")
	if !runOneLine(got.stdout, "warning: ", "not updated", "swarm-dev@swarm-dev-pre") {
		t.Errorf("stdout %q, want one warning that names the plugin", got.stdout)
	}
	if ran := copyRead(t, filepath.Join(c.state, "ran.log")); ran != "" {
		t.Errorf("update ran %s", ran)
	}
}
