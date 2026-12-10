package merge

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// contentsRecordFile holds what pr_contents gave for each of contentsCases, recorded by
// testdata/contents/record.sh over v0.43.0's bin/lib/merge.sh, whose pr_contents quotes through
// python3. Each line is the case, the exit code, stdout and stderr in base64, then each argument it
// ran gh with, none when it ran no gh. A Python traceback's stderr is its last line.
const contentsRecordFile = "testdata/contents/recorded.tsv"

// contentsFixtureDir, when set, makes TestContentsMatchesTheBash write every case to that folder for
// record.sh instead of testing. It is how contentsRecordFile was recorded:
//
//	go test ./internal/merge/ -run TestContentsMatchesTheBash -contents-fixtures /tmp/ct
//	git show v0.43.0:bin/lib/merge.sh > /tmp/ct/merge.sh
//	bash internal/merge/testdata/contents/record.sh /tmp/ct/merge.sh /tmp/ct > internal/merge/testdata/contents/recorded.tsv
var contentsFixtureDir = flag.String("contents-fixtures", "", "write the Contents cases to this folder for record.sh")

// contentsWait is the wait, in seconds, record.sh gives pr_contents for a case whose gh hangs, and
// contentsTookOver the line pr_contents prints when the wait cuts the read short.
const (
	contentsWait     = 1
	contentsTookOver = "gh api took over 1s"
)

// contentsRepo is the repo every case reads from.
const contentsRepo = "o/r"

// contentsSHA is the ref a case reads at when its ref is not what it tests.
const contentsSHA = "1111111111111111111111111111111111111111"

// contentsCase is one read: the path and ref asked for, and what gh wrote and how it ended.
type contentsCase struct {
	name           string
	path, ref      string
	stdout, stderr string
	exit           int
	hang           bool // gh never ends, so the wait cuts it short
}

// contentsCases are the reads TestContentsMatchesTheBash runs through Contents and the bash.
var contentsCases = []contentsCase{
	{name: "two-trailing-newlines", path: "docs/a.md", ref: contentsSHA, stdout: "---\nstatus: active\n---\n\n"},
	{name: "crlf", path: "docs/a.md", ref: contentsSHA, stdout: "---\r\nstatus: active\r\n---\r\n"},
	{name: "lone-cr", path: "docs/a.md", ref: contentsSHA, stdout: "one\rtwo\r"},
	{name: "not-utf8", path: "docs/a.md", ref: contentsSHA, stdout: "bytes \xff\xfe\xc3 here\n"},
	{name: "nul", path: "docs/a.md", ref: contentsSHA, stdout: "a\x00b\n"},
	{name: "no-trailing-newline", path: "docs/a.md", ref: contentsSHA, stdout: "no newline at the end"},
	{name: "empty", path: "docs/a.md", ref: contentsSHA},
	{name: "ok-with-stderr", path: "docs/a.md", ref: contentsSHA, stdout: "x\n", stderr: "a warning\n"},
	{name: "404", path: "docs/none.md", ref: contentsSHA, stdout: `{"message":"Not Found","status":"404"}` + "\n", stderr: "gh: Not Found (HTTP 404)\n", exit: 1},
	{name: "500", path: "docs/b.md", ref: contentsSHA, stdout: `{"message":"Server Error"}` + "\n", stderr: "gh: Internal Server Error (HTTP 500)\n", exit: 1},
	{name: "no-stderr", path: "docs/b.md", ref: contentsSHA, exit: 1},
	{name: "stderr-lines", path: "docs/b.md", ref: contentsSHA, stderr: "first\n  second\n\n\n", exit: 4},
	{name: "hang", path: "docs/b.md", ref: contentsSHA, hang: true},
	{name: "path-space-hash", path: "docs/a b#c.md", ref: contentsSHA, stdout: "spaced"},
	{name: "path-hash-query", path: "docs/a#b?c.md", ref: contentsSHA, stdout: "odd"},
	{name: "path-unicode", path: "docs/café ~ü+&=.md", ref: contentsSHA, stdout: "accents"},
	{name: "ref-slash-hash", path: "docs/a.md", ref: "feature/x#1", stdout: "branch"},
	{name: "ref-hash-plus", path: "docs/a.md", ref: "r#s+t", stdout: "refd"},
	// python3's quote fails before gh runs: record.sh keeps its traceback's last line.
	{name: "path-not-utf8", path: "docs/\xff.md", ref: contentsSHA},
}

// contentsHangLimit is how long contentsHost's hung gh waits for ctx at most, so a Contents that drops
// the caller's deadline fails the deadline check, not the test binary's timeout.
const contentsHangLimit = time.Second

// contentsHost is the gh of one case: it answers as the case's gh did, and records each call's args
// and the deadline its ctx carried. For a case whose gh hangs, it waits for ctx to end, or for
// contentsHangLimit, and is cut short.
type contentsHost struct {
	c        contentsCase
	calls    [][]string
	deadline time.Time
}

func (h *contentsHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	h.deadline, _ = ctx.Deadline()
	if h.c.hang {
		select {
		case <-ctx.Done():
		case <-time.After(contentsHangLimit):
		}
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Stdout: []byte(h.c.stdout), Stderr: []byte(h.c.stderr), Exit: h.c.exit}
}

// contentsRecord is one line of contentsRecordFile.
type contentsRecord struct {
	exit           int
	stdout, stderr []byte
	args           []string
}

// contentsRecords reads contentsRecordFile, by case.
func contentsRecords(t *testing.T) map[string]contentsRecord {
	t.Helper()
	data, err := os.ReadFile(contentsRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	recs := map[string]contentsRecord{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			t.Fatalf("%s: a line with %d fields: %q", contentsRecordFile, len(f), line)
		}
		var rec contentsRecord
		rec.exit, err = strconv.Atoi(f[1])
		if err == nil {
			rec.stdout, err = base64.StdEncoding.DecodeString(f[2])
		}
		if err == nil {
			rec.stderr, err = base64.StdEncoding.DecodeString(f[3])
		}
		if err != nil {
			t.Fatalf("%s: %q: %v", contentsRecordFile, line, err)
		}
		rec.args = f[4:]
		recs[f[0]] = rec
	}
	return recs
}

// contentsWriteFixtures writes cases.tsv to dir, one line per case (its name, path, ref, gh's exit
// code and the wait, - for none), and each case's <name>.out and <name>.err, with <name>.hang for a
// gh that hangs.
func contentsWriteFixtures(t *testing.T, dir string) {
	t.Helper()
	var tsv strings.Builder
	for _, c := range contentsCases {
		wait := "-"
		if c.hang {
			wait = strconv.Itoa(contentsWait)
			if err := os.WriteFile(filepath.Join(dir, c.name+".hang"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		fmt.Fprintf(&tsv, "%s\t%s\t%s\t%d\t%s\n", c.name, c.path, c.ref, c.exit, wait)
		for ext, text := range map[string]string{".out": c.stdout, ".err": c.stderr} {
			if err := os.WriteFile(filepath.Join(dir, c.name+ext), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "cases.tsv"), []byte(tsv.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// contentsExit is the exit code pr_contents gives for Contents's err: 0 for none, 1 for absent, 2 for
// a *ContentsError, and -1 for any other error, which Contents never gives.
func contentsExit(err error) int {
	var failed *ContentsError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrContentsAbsent):
		return 1
	case errors.As(err, &failed):
		return 2
	}
	return -1
}

// contentsPrinted is what pr_contents prints on stderr for Contents's err: a failure's Stderr and a
// newline, or nothing.
func contentsPrinted(err error) string {
	var failed *ContentsError
	if errors.As(err, &failed) && failed.Stderr != "" {
		return failed.Stderr + "\n"
	}
	return ""
}

// Each case's wants are the bash's, from contentsRecordFile. If Contents turns CRLF or a lone CR into
// LF, drops a NUL or a byte that is not UTF-8, reads a 404 as a failure or a 500 as absent, prints
// gh's error other than as bash's $(...) cuts it, quotes a path or a ref other than Python's quote,
// runs gh with a path that is not UTF-8, or drops the caller's deadline, a case goes red.
func TestContentsMatchesTheBash(t *testing.T) {
	if *contentsFixtureDir != "" {
		contentsWriteFixtures(t, *contentsFixtureDir)
		return
	}
	recs := contentsRecords(t)
	if len(recs) != len(contentsCases) {
		t.Fatalf("%s has %d cases, and contentsCases %d: record it again", contentsRecordFile, len(recs), len(contentsCases))
	}
	for _, c := range contentsCases {
		t.Run(c.name, func(t *testing.T) {
			rec, ok := recs[c.name]
			if !ok {
				t.Fatalf("%s has no line for %s: record it again", contentsRecordFile, c.name)
			}
			bound := time.Minute
			if c.hang {
				bound = 10 * time.Millisecond
			}
			ctx, cancel := context.WithTimeoutCause(context.Background(), bound, errors.New(contentsTookOver))
			defer cancel()
			deadline, _ := ctx.Deadline()
			host := &contentsHost{c: c}
			got, err := Contents(ctx, host, contentsRepo, c.path, c.ref)

			if exit := contentsExit(err); exit != rec.exit {
				t.Errorf("exit %d (err %v), want the bash's %d", exit, err, rec.exit)
			}
			if !bytes.Equal(got, rec.stdout) {
				t.Errorf("stdout %q, want the bash's %q", got, rec.stdout)
			}
			if printed := contentsPrinted(err); printed != string(rec.stderr) {
				t.Errorf("stderr %q, want the bash's %q", printed, rec.stderr)
			}
			var want [][]string
			if len(rec.args) > 0 {
				want = [][]string{rec.args}
			}
			if !slices.EqualFunc(host.calls, want, slices.Equal[[]string]) {
				t.Errorf("gh calls %q, want the bash's %q", host.calls, want)
			}
			if len(host.calls) > 0 && !host.deadline.Equal(deadline) {
				t.Errorf("gh ran with deadline %v, want the caller's %v", host.deadline, deadline)
			}
		})
	}
}

// contentsStartHost is a gh that cannot start.
type contentsStartHost struct{ why error }

func (h contentsStartHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Exit: -1, NoStart: h.why}
}

// The bash's words for these differ (bash's own "command not found", a shell's kill notice), so they
// are not recorded. If a gh that cannot start, or one a signal kills, reads as absent or as the file,
// or if its error loses why, this goes red.
func TestContentsGhThatDidNotExit(t *testing.T) {
	missing := errors.New(`exec: "gh": executable file not found in $PATH`)
	got, err := Contents(context.Background(), contentsStartHost{why: missing}, contentsRepo, "docs/a.md", "main")
	var failed *ContentsError
	if got != nil || !errors.As(err, &failed) || !errors.Is(err, missing) || failed.Stderr != "gh cannot start: "+missing.Error() {
		t.Errorf("no gh: %q, %v, want a *ContentsError wrapping %v", got, err, missing)
	}
	got, err = Contents(context.Background(), contentsSignalHost{stdout: "partial"}, contentsRepo, "docs/a.md", "main")
	if got != nil || contentsExit(err) != 2 || err.Error() != "gh was killed by signal 15 and wrote nothing on stderr" {
		t.Errorf("killed: %q, %v, want a *ContentsError naming the signal", got, err)
	}
}

// contentsSignalHost is a gh that a TERM kills after it wrote stdout.
type contentsSignalHost struct{ stdout string }

func (h contentsSignalHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(h.stdout), Exit: -1, Signal: 15}
}

// pr_contents's wait replaces gh's error with its own line before it looks for HTTP 404, so a read
// the bound cuts short fails, whatever gh had written. If Contents reads a cut-short read's stderr
// for the 404, or loses ctx's cause, this goes red.
func TestContentsCutShortIsNeverAbsent(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	stop := errors.New(contentsTookOver)
	cancel(stop)
	host := contentsCutHost{stderr: "gh: Not Found (HTTP 404)\n"}
	got, err := Contents(ctx, host, contentsRepo, "docs/a.md", "main")
	if got != nil || contentsExit(err) != 2 || !errors.Is(err, stop) || contentsPrinted(err) != contentsTookOver+"\n" {
		t.Errorf("cut short: %q, %v, want a *ContentsError wrapping %v", got, err, stop)
	}
}

// contentsCutHost is a gh that ctx cut short after it wrote stderr.
type contentsCutHost struct{ stderr string }

func (h contentsCutHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Stderr: []byte(h.stderr), Exit: -1, CutShort: true}
}
