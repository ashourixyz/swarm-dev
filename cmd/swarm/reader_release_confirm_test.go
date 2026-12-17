package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// readerReleaseConfirmSHA and readerReleaseConfirmOther are two commits: the release's merge commit,
// and another.
const (
	readerReleaseConfirmSHA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	readerReleaseConfirmOther = "2222222222222222222222222222222222222222"
)

// readerReleaseConfirmContract is build.sh --list's stdout: one asset and the checksums file.
const readerReleaseConfirmContract = "asset\tlinux/amd64\tswarm-linux-amd64\nchecksums\tSHA256SUMS\tsha256\n"

// readerReleaseConfirmFakeHost answers gh api reads by their path, and an empty failed read for any other.
type readerReleaseConfirmFakeHost map[string]string

func (h readerReleaseConfirmFakeHost) Run(_ context.Context, args ...string) iface.GhResult {
	if body, ok := h[args[len(args)-1]]; ok {
		return iface.GhResult{Stdout: []byte(body)}
	}
	return iface.GhResult{Exit: 1}
}

// readerReleaseConfirmPlugin is build.sh: it records the call and the ctx it got, and prints the
// contract.
type readerReleaseConfirmPlugin struct {
	calls *[]iface.StartCall
	ctxs  *[]context.Context
}

func (p readerReleaseConfirmPlugin) Claude(context.Context, iface.StartCall) iface.StartResult {
	return iface.StartResult{Exit: -1}
}

func (p readerReleaseConfirmPlugin) Script(ctx context.Context, call iface.StartCall) iface.StartResult {
	*p.calls = append(*p.calls, call)
	*p.ctxs = append(*p.ctxs, ctx)
	return iface.StartResult{Output: []byte(readerReleaseConfirmContract)}
}

func (p readerReleaseConfirmPlugin) Fetch(context.Context, string) ([]byte, error) { return nil, nil }

// readerReleaseConfirmReads is v1.3.0 of o/r done: its tag and prerelease on the merge commit, its
// release published with both files uploaded.
func readerReleaseConfirmReads() readerReleaseConfirmFakeHost {
	ref := `{"object":{"sha":"` + readerReleaseConfirmSHA + `"}}`
	return readerReleaseConfirmFakeHost{
		"repos/o/r/git/ref/tags/v1.3.0":                       ref,
		"repos/o/r/git/ref/heads/prerelease":                  ref,
		"repos/o/r/releases/tags/v1.3.0":                      `{"draft":false,"assets":[{"name":"swarm-linux-amd64","state":"uploaded"},{"name":"SHA256SUMS","state":"uploaded"}]}`,
		"repos/o/r/compare/main..." + readerReleaseConfirmSHA: `{"status":"behind"}`,
	}
}

// The form's wiring, over a fake gh and build.sh: what it prints and exits for each answer, that
// build.sh runs as <home>/scripts/build.sh --list with its stdout alone and the stop as its ctx, and
// that <exact>, <wait> and <poll> reach Confirmed as given. If the form printed on a confirmed
// release, named the unmet otherwise than release_upgrade reads it, exited 0 on an unmet one, ran
// another build.sh, dropped <exact> (the later tag would pass), or read <wait> as anything but whole
// seconds, a row goes red.
func TestReaderReleaseConfirm(t *testing.T) {
	home := t.TempDir()
	build := filepath.Join(home, "scripts", "build.sh")
	if err := os.MkdirAll(filepath.Dir(build), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(build, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	later := readerReleaseConfirmReads()
	later["repos/o/r/git/ref/tags/v1.3.0"] = `{"object":{"sha":"` + readerReleaseConfirmOther + `"}}`
	later["repos/o/r/git/ref/heads/prerelease"] = later["repos/o/r/git/ref/tags/v1.3.0"]
	later["repos/o/r/compare/"+readerReleaseConfirmSHA+"..."+readerReleaseConfirmOther] = `{"status":"ahead"}`
	later["repos/o/r/compare/main..."+readerReleaseConfirmOther] = `{"status":"behind"}`
	draft := readerReleaseConfirmReads()
	draft["repos/o/r/releases/tags/v1.3.0"] = `{"draft":true,"assets":[]}`
	lacks := readerReleaseConfirmReads()
	lacks["repos/o/r/releases/tags/v1.3.0"] = `{"draft":false,"assets":[{"name":"SHA256SUMS","state":"open"}]}`
	for _, tc := range []struct {
		name         string
		host         readerReleaseConfirmFakeHost
		exact, wait  string
		code         int
		out, errPart string
	}{
		{"confirmed", readerReleaseConfirmReads(), "", "0", 0, "", ""},
		{"a tag on a later commit of the base", later, "", "0", 0, "", ""},
		{"that tag through a merge queue", later, readerReleaseConfirmSHA, "0", 1, "failed: other " + readerReleaseConfirmOther + "\n", ""},
		{"a draft", draft, "", "0", 1, "failed: tag\n", ""},
		{"files not uploaded", lacks, "", "0", 1, "failed: files swarm-linux-amd64, SHA256SUMS\n", ""},
		{"a wait that is no whole seconds", readerReleaseConfirmReads(), "", "1.5", 1, "failed: tag\n", `swarm: _reader release-confirmed: the release wait "1.5" is not a whole number of seconds` + "\n"},
	} {
		var calls []iface.StartCall
		var ctxs []context.Context
		var out, errs strings.Builder
		c := &call{stdout: &out, stderr: &errs, frame: frame{home: home}}
		d := release.Deps{Host: tc.host, Store: store.Files{}, Clock: time.Now}
		stop, cancel := context.WithCancel(context.Background())
		code := readerReleaseConfirmRun(c, d, readerReleaseConfirmPlugin{&calls, &ctxs}, stop,
			[]string{"o/r", readerReleaseConfirmSHA, "1.3.0", "main", tc.exact, tc.wait, "0"})
		cancel()
		if code != tc.code || out.String() != tc.out || errs.String() != tc.errPart {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out.String(), errs.String(), tc.code, tc.out, tc.errPart)
		}
		want := iface.StartCall{Path: home + "/scripts/build.sh", Args: []string{"--list"}, Output: iface.OutputStdout}
		if len(calls) != 1 || calls[0].Path != want.Path || strings.Join(calls[0].Args, " ") != "--list" || calls[0].Output != want.Output || ctxs[0] != stop {
			t.Errorf("%s: build.sh ran as %+v; want once, as %+v, under the stop", tc.name, calls, want)
		}
	}
}

// No arguments, six, or a head with no --: each stops with exitUsage, one line on stderr and nothing
// on stdout, which release_confirmed reads as tag through release_reader's failed line. If the form
// ran Confirmed for one of them, a row goes red.
func TestReaderReleaseConfirmRefuses(t *testing.T) {
	head := []string{"_reader", readerReleaseConfirmForm, "", "-", "0"}
	six := []string{"o/r", readerReleaseConfirmSHA, "1.3.0", "main", "", ""}
	for _, tc := range []struct {
		name string
		argv []string
	}{
		{"no arguments", append(append([]string{}, head...), "--")},
		{"six arguments", append(append(append([]string{}, head...), six...), "--")},
		{"no --", append(append(append([]string{}, head...), six...), "0")},
	} {
		code, out, errs := readerRun(t.TempDir(), tc.argv...)
		if code != exitUsage || out != "" || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line", tc.name, code, out, errs, exitUsage)
		}
	}
}

// readerReleaseConfirmSlowHost answers no read, and says on read when it is first asked.
type readerReleaseConfirmSlowHost struct{ read chan struct{} }

func (h readerReleaseConfirmSlowHost) Run(context.Context, ...string) iface.GhResult {
	select {
	case h.read <- struct{}{}:
	default:
	}
	return iface.GhResult{Exit: 1}
}

// A stop during the sleep between polls ends the form at once with the last poll's unmet, not after
// the 30 s poll. If the form slept on the real clock's Sleep alone, it would run the whole poll and
// this goes red.
func TestReaderReleaseConfirmStopsTheSleep(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "scripts", "build.sh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var calls []iface.StartCall
	var ctxs []context.Context
	var out, errs strings.Builder
	c := &call{stdout: &out, stderr: &errs, frame: frame{home: home}}
	host := readerReleaseConfirmSlowHost{read: make(chan struct{}, 1)}
	d := release.Deps{Host: host, Store: store.Files{}, Clock: time.Now}
	stop, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-host.read
		time.Sleep(300 * time.Millisecond) // past the poll's check of the stop, into its sleep
		cancel()
	}()
	start := time.Now()
	code := readerReleaseConfirmRun(c, d, readerReleaseConfirmPlugin{&calls, &ctxs}, stop,
		[]string{"o/r", readerReleaseConfirmSHA, "1.3.0", "main", "", "60", "30"})
	if took := time.Since(start); took > 10*time.Second || code != 1 || out.String() != "failed: tag\n" {
		t.Errorf("a stop in the sleep: took %v, code %d, stdout %q; want under 10s, 1, %q", took, code, out.String(), "failed: tag\n")
	}
}

// The form's gh runs in a process group of its own, so the end of a read's bound kills all it started,
// as bash's within did. A gh stub first on PATH records its pid and its group for the tag read; the
// stub must lead its group. If the form read through a gh with no group of its own, the stub would be
// in this test's group and this goes red.
func TestReaderReleaseConfirmGhGroup(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	contract := "printf 'asset\\tlinux/amd64\\tswarm-linux-amd64\\nchecksums\\tSHA256SUMS\\tsha256\\n'\n"
	if err := os.WriteFile(filepath.Join(home, "scripts", "build.sh"), []byte(contract), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "groups")
	stub := "#!/bin/sh\necho \"$$ $(ps -o pgid= -p $$)\" >> '" + log + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	code, out, _ := readerRun(home, "_reader", readerReleaseConfirmForm, "", "-", "0",
		"o/r", readerReleaseConfirmSHA, "1.3.0", "main", "", "0", "0", "--")
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the gh stub never ran (code %d, stdout %q): %v", code, out, err)
	}
	f := strings.Fields(string(got))
	if code != 1 || out != "failed: tag\n" || len(f) != 2 || f[0] != f[1] {
		t.Errorf("code %d, stdout %q, gh's pid and group %q; want 1, %q, one gh that leads its own group", code, out, got, "failed: tag\n")
	}
}
