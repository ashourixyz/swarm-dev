package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readerContentsHang is a stub answer for a gh that never answers: it ends only when ctx does.
const readerContentsHang = "hang"

// readerContentsUnbound is what a hanging stub prints, as a read, when its context has no deadline,
// so a form that drops the bound fails the test at once instead of hanging it.
const readerContentsUnbound = "ran with no bound"

// readerContentsStub is a gh that gives one canned result, or hangs, and keeps what it was asked and
// whether its context had a deadline.
type readerContentsStub struct {
	result      iface.GhResult
	hang        string
	args        [][]string
	hadDeadline bool
}

func (h *readerContentsStub) Run(ctx context.Context, args ...string) iface.GhResult {
	h.args = append(h.args, args)
	_, h.hadDeadline = ctx.Deadline()
	if h.hang == readerContentsHang {
		if !h.hadDeadline {
			return iface.GhResult{Stdout: []byte(readerContentsUnbound)}
		}
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return h.result
}

// readerContentsCall runs `_reader contents args...` against host, under a frame, and gives the exit
// code, stdout and stderr.
func readerContentsCall(host iface.CodeHost, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: "/proj", board: "/proj/docs"}}
	return readerContentsRun(c, host), out.String(), errs.String()
}

// If the form swapped the ref and the path, dropped a byte of the file, printed gh's 404 body,
// exited 1 for an absent file (binary_run's die code, which pr_contents must read as a failure) or
// read a failure as a read, a row goes red. The codes are written out here, not taken from the
// constants, so a change there goes red too.
func TestReaderContents(t *testing.T) {
	const ask = "repos/o/r/contents/docs/a%23b%3Fc.md?ref=r%23s%2Bt"
	for _, tc := range []struct {
		name           string
		result         iface.GhResult
		code           int
		stdout, stderr string
	}{
		{"a read", iface.GhResult{Stdout: []byte("---\r\n\x00\xff\n\n")}, 0, "---\r\n\x00\xff\n\n", ""},
		{"a 404", iface.GhResult{Stdout: []byte(`{"message":"Not Found","status":"404"}` + "\n"),
			Stderr: []byte("gh: Not Found (HTTP 404)\n"), Exit: 1}, 3, "", ""},
		{"a 500", iface.GhResult{Stdout: []byte(`{"message":"Server Error"}` + "\n"),
			Stderr: []byte("gh: Internal Server Error (HTTP 500)\n"), Exit: 1}, 2, "", "gh: Internal Server Error (HTTP 500)\n"},
		{"a failure with nothing on stderr", iface.GhResult{Exit: 4}, 2, "", ""},
		{"a gh that cannot start", iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}, 2, "", "gh cannot start: no gh\n"},
	} {
		host := &readerContentsStub{result: tc.result}
		code, out, errs := readerContentsCall(host, "o/r", "r#s+t", "docs/a#b?c.md")
		if code != tc.code || out != tc.stdout || errs != tc.stderr {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.stdout, tc.stderr)
		}
		want := [][]string{{"api", "-H", "Accept: application/vnd.github.raw", ask}}
		if !slices.EqualFunc(host.args, want, slices.Equal) {
			t.Errorf("%s: gh was asked %q; want %q", tc.name, host.args, want)
		}
		if host.hadDeadline {
			t.Errorf("%s: with no <wait>, gh ran under a deadline; want none, as pr_contents had none", tc.name)
		}
	}
}

// If a <wait> did not bound the read, or a read it cut short passed for a read or for an absent file,
// or lost pr_contents's line, this goes red. An empty <wait> is no bound, as pr_contents's
// [[ -z "${4:-}" ]] made it.
func TestReaderContentsWait(t *testing.T) {
	host := &readerContentsStub{hang: readerContentsHang}
	code, out, errs := readerContentsCall(host, "o/r", "main", "a.md", "1")
	if code != 2 || out != "" || errs != "gh api took over 1s\n" {
		t.Errorf("a hung gh with <wait> 1: code %d, stdout %q, stderr %q; want 2, nothing, %q", code, out, errs, "gh api took over 1s\n")
	}
	if !host.hadDeadline {
		t.Error("<wait> 1: gh ran with no deadline; want one")
	}
	host = &readerContentsStub{result: iface.GhResult{Stdout: []byte("x")}}
	if code, out, _ := readerContentsCall(host, "o/r", "main", "a.md", ""); code != 0 || out != "x" || host.hadDeadline {
		t.Errorf("an empty <wait>: code %d, stdout %q, deadline %v; want 0, %q, none", code, out, host.hadDeadline, "x")
	}
}

// If a <wait> under a second ran for less, as within floors it at 1, or a fraction were dropped, or
// text that is no number gave a bound, a row goes red.
func TestReaderContentsBound(t *testing.T) {
	for _, tc := range []struct {
		text string
		want time.Duration
		ok   bool
	}{
		{"60", 60 * time.Second, true},
		{"2.5", 2500 * time.Millisecond, true},
		{"0.2", time.Second, true},
		{"0", time.Second, true},
		{"-3", time.Second, true},
		{"abc", 0, false},
		{"NaN", 0, false},
		{"Inf", 0, false},
		{"@1767225600", 0, false},
	} {
		got, ok := readerContentsBound(tc.text)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%q: %s, %v; want %s, %v", tc.text, got, ok, tc.want, tc.ok)
		}
	}
}

// If a call with the wrong number of arguments, or a <wait> that is no number, ran gh, or failed with
// any code but exitUsage, a row goes red: each must stop in one line and print nothing on stdout.
func TestReaderContentsRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"two arguments", []string{"o/r", "main"},
			"swarm: _reader contents takes <owner/repo> <ref> <path> [wait], and was given 2 argument(s)\n"},
		{"five arguments", []string{"o/r", "main", "a.md", "5", "x"},
			"swarm: _reader contents takes <owner/repo> <ref> <path> [wait], and was given 5 argument(s)\n"},
		{"a wait that is no number", []string{"o/r", "main", "a.md", "soon"},
			"swarm: _reader contents: 'soon' is not a wait in seconds\n"},
	} {
		host := &readerContentsStub{result: iface.GhResult{Stdout: []byte("x")}}
		code, out, errs := readerContentsCall(host, tc.args...)
		if code != exitUsage || out != "" || errs != tc.want || len(host.args) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, gh calls %d; want %d, nothing, %q, none",
				tc.name, code, out, errs, len(host.args), exitUsage, tc.want)
		}
	}
}
