package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	fixReadsTestOld  = "cccccccccccccccccccccccccccccccccccccccc"
	fixReadsTestLead = "dddddddddddddddddddddddddddddddddddddddd"
	fixReadsTestTail = " ~~ version=0.48.3"
)

// fixReadsTestLog is events.tsv: on o/r main, an old red that a main-green naming none cleared, then
// fixMainTestRed; then a red on o/t main. Each row has a tail.
const fixReadsTestLog = "T\tmain-red\t" + fixReadsTestOld + "\tw:me\to/r main test (failure)" + fixReadsTestTail + "\n" +
	"T\tmain-green\t" + fixMainTestGreen + "\tw:me\to/r main" + fixReadsTestTail + "\n" +
	"T\tmain-red\t" + fixMainTestRed + "\tw:me\to/r main lint (failure)" + fixReadsTestTail + "\n" +
	"T\tmain-red\t" + fixReadsTestLead + "\tw:me\to/t main test (failure)" + fixReadsTestTail + "\n"

// fixReadsTestWorld is fixMainTestSetup's project, its events.tsv holding log, with a ready fix-main story
// for fixMainTestRed and one escalated to the lead for fixReadsTestLead.
func fixReadsTestWorld(t *testing.T, log string) fixMainTestWorld {
	t.Helper()
	w := fixMainTestSetup(t)
	lead := strings.Replace(w.story, fixMainTestRed[:7], fixReadsTestLead[:7], 1)
	for path, text := range map[string]string{
		w.events: log, w.story: "---\nkind: code\nstatus: ready\n---\n", lead: "---\nkind: lead\nstatus: ready\n---\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// If an entry were wired to another rule or dropped its argument, a cleared red would hold merges, next would
// name a fix the lead has, or a red would be missed: this goes red.
func TestFixReadsPrintTheLog(t *testing.T) {
	w := fixReadsTestWorld(t, fixReadsTestLog)
	line := fixMainTestRed + " o/r main lint (failure)\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{fixReadsKeyRedsName, fixMainTestKey}, fixMainTestRed + "\n" + fixReadsTestOld + "\n"},
		{[]string{fixReadsKeyRedsName, fixMainTestKey, "live"}, fixMainTestRed + "\n"},
		{[]string{fixReadsKeyRedsName, "o/none main"}, ""},
		{[]string{fixReadsRedMainsName}, line + fixReadsTestLead + " o/t main test (failure)\n"},
		{[]string{fixReadsMainRedName}, line},
	} {
		if code, out, errs := w.run(t, c.args...); code != 0 || out != c.want || errs != "" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want 0 and %q", c.args, code, out, errs, c.want)
		}
	}
	if err := os.MkdirAll(filepath.Join(w.root, "proj-wt", "fix-main-"+fixMainTestRed[:7]), 0o700); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := w.run(t, fixReadsMainRedName); code != 0 || out != "" || errs != "" {
		t.Errorf("_main-red once the one ready fix's build began: exit %d, stdout %q, stderr %q; want 0 and nothing", code, out, errs)
	}
}

// If an events.tsv that cannot be read passed for one with no red, merge would go on over an open fix-main
// story; if one that is not there failed, a project with no red could not merge: this goes red.
func TestFixReadsUnreadLog(t *testing.T) {
	w := fixReadsTestWorld(t, "")
	if err := os.Remove(w.events); err != nil {
		t.Fatal(err)
	}
	entries := [][]string{{fixReadsKeyRedsName, fixMainTestKey}, {fixReadsKeyRedsName, fixMainTestKey, "live"}, {fixReadsRedMainsName}, {fixReadsMainRedName}}
	for _, args := range entries {
		if code, out, errs := w.run(t, args...); code != 0 || out != "" || errs != "" {
			t.Errorf("%q with no events.tsv: exit %d, stdout %q, stderr %q; want 0 and nothing", args, code, out, errs)
		}
	}
	if err := os.Mkdir(w.events, 0o700); err != nil { // a read of a directory fails for every user, root too
		t.Fatal(err)
	}
	for _, args := range entries {
		code, out, errs := w.run(t, args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: "+args[0]+": ") || !strings.Contains(errs, w.events) {
			t.Errorf("%q with an events.tsv it cannot read: exit %d, stdout %q, stderr %q; want 1 and one line that names the file", args, code, out, errs)
		}
	}
}

// If a red's key, the checks next and merge name, or the CI output they quote changed, one red main would be
// logged under two keys, or a story would hold what the code under test wrote raw: this goes red.
func TestFixReadsText(t *testing.T) {
	long := strings.Repeat("x", 300)
	for _, c := range []struct {
		stdin string
		args  []string
		want  string
	}{
		{"", []string{"_main-key", "Own/Repo", "Release/V1"}, "own/repo Release/V1\n"},
		{"", []string{"_red-names-only", "test (linux) (failure) https://x.example/1; lint (cancelled) None"}, "test (linux) (failure); lint (cancelled)\n"},
		{"", []string{"_red-names-only", ""}, "\n"},
		{"a\x1b[31m\tb\x7f\n" + long + "y\nz\n", []string{"_ci-data"}, "a[31mb\n" + long + "\nz\n"},
		{"\n", []string{"_ci-data"}, "\n"},
		{"", []string{"_ci-data"}, ""},
	} {
		got := runFixture(t, nil, c.stdin, c.args...)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%q over %q: exit %d, stdout %q, stderr %q, writes %q; want 0, %q and nothing else",
				c.args, c.stdin, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If an entry took a wrong argument in silence, a caller's slip would read as no red, or as every red where it
// asked for the live ones: this goes red.
func TestFixReadsRefuseWrongArguments(t *testing.T) {
	for _, args := range [][]string{
		{"_key-reds"}, {"_key-reds", "o/r main", "all"}, {"_key-reds", "o/r main", "live", "x"}, {"_red-mains", "x"}, {"_main-red", "x"},
		{"_main-key", "o/r"}, {"_main-key", "o/r", "main", "x"}, {"_ci-data", "x"}, {"_red-names-only"}, {"_red-names-only", "a", "b"},
	} {
		got := runFixture(t, handoff("", ""), "", args...)
		if got.code != exitUsage || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: "+args[0]+" takes ") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %d and what it takes", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}

// If a stream that failed left an entry at exit 0, a caller would take a lost line for no red or no text; if
// a line read beside an error were dropped, next would miss a fix it can build: this goes red.
func TestFixReadsSayAFailure(t *testing.T) {
	var out, errs strings.Builder
	run := func(stdin io.Reader, stdout io.Writer, act func(c *call) int) (int, string) {
		out.Reset()
		errs.Reset()
		code := act(&call{stdin: stdin, stdout: stdout, stderr: &errs, store: store.Files{}})
		return code, errs.String()
	}
	if code, said := run(costsDiffBroken{strings.NewReader("half")}, &out, fixReadsCIData); code != 1 || out.String() != "" || said != "swarm: _ci-data: input/output error\n" {
		t.Errorf("a stdin that fails part-way: exit %d, stdout %q, stderr %q; want 1 and one line", code, out.String(), said)
	}
	if code, said := run(strings.NewReader("a\n"), costsDiffBroken{}, fixReadsCIData); code != 1 || said != "swarm: _ci-data: cannot print: closed pipe\n" {
		t.Errorf("a stdout that takes nothing: exit %d, stderr %q; want 1 and one line", code, said)
	}
	beside := func(c *call) int { return fixReadsPrint(c, "_x", []string{"a"}, errors.New("b")) }
	if code, said := run(nil, &out, beside); code != 1 || out.String() != "a\n" || said != "swarm: _x: b\n" {
		t.Errorf("a line beside an error: exit %d, stdout %q, stderr %q; want 1, the line and the error", code, out.String(), said)
	}
}
