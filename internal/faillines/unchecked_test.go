package faillines

import (
	"slices"
	"strings"
	"testing"
)

// uncheckedURL is the PR every case's lines name.
const uncheckedURL = "https://github.com/o/r/pull/7"

// uncheckedDiff joins a diff's lines, one a line.
func uncheckedDiff(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// uncheckedLine is the line Unchecked gives for name.
func uncheckedLine(name string) string {
	return "  rules-unchecked: " + name + " has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked " + uncheckedURL + " …)"
}

// uncheckedCase is one PR and the tests Unchecked must list for it, in order.
type uncheckedCase struct {
	why  string
	pr   PR
	want []string
}

// uncheckedGoFile is a diff that adds a Go test file with TestMain, TestAdd and TestSub.
var uncheckedGoFile = uncheckedDiff(
	"diff --git a/foo_test.go b/foo_test.go",
	"--- /dev/null",
	"+++ b/foo_test.go",
	"@@ -0,0 +1,4 @@",
	"+package foo",
	"+func TestMain(m *testing.M) { os.Exit(m.Run()) }",
	"+func TestAdd(t *testing.T) {}",
	"+func TestSub(t *testing.T) {}",
)

// uncheckedNewSh is a diff that creates tests/new_test.sh with two checks.
var uncheckedNewSh = uncheckedDiff(
	"diff --git a/tests/new_test.sh b/tests/new_test.sh",
	"new file mode 100755",
	"--- /dev/null",
	"+++ b/tests/new_test.sh",
	"@@ -0,0 +1,3 @@",
	"+#!/usr/bin/env bash",
	`+check "first check" 1 1`,
	`+check "second check" 1 1`,
)

// uncheckedCases are Unchecked's rules one at a time, each case's why the regression it catches.
var uncheckedCases = []uncheckedCase{
	{"if TestMain counts as a test, or a FAIL line stops covering its test, this goes red",
		PR{Diff: uncheckedGoFile, Body: "Proofs:\n    --- FAIL: TestAdd (0.00s)", URL: uncheckedURL},
		[]string{uncheckedLine("TestSub")}},
	{"if a line without FAIL counts as a proof, this goes red",
		PR{Diff: uncheckedGoFile, Body: "TestAdd and TestSub were run by hand", URL: uncheckedURL},
		[]string{uncheckedLine("TestAdd"), uncheckedLine("TestSub")}},
	{"if a test a removed test line names stops being exempt, this goes red",
		PR{Diff: uncheckedDiff(
			"diff --git a/foo_test.go b/foo_test.go",
			"--- a/foo_test.go",
			"+++ b/foo_test.go",
			"@@ -1,2 +1,2 @@",
			" package foo",
			"-func TestOld(t *testing.T) {}",
			"+func TestOld(t *testing.T) { t.Parallel() }",
		), URL: uncheckedURL},
		nil},
	{"if a test name a removed line has in another file stops being exempt (a moved test), or is exempt only once, this goes red",
		PR{Diff: uncheckedDiff(
			"diff --git a/a_test.go b/a_test.go",
			"--- a/a_test.go",
			"+++ b/a_test.go",
			"@@ -1,1 +1,2 @@",
			" package a",
			"+func TestMoved(t *testing.T) {}",
			"diff --git a/b_test.go b/b_test.go",
			"--- a/b_test.go",
			"+++ b/b_test.go",
			"@@ -1,2 +1,1 @@",
			" package a",
			"-func TestMoved(t *testing.T) {}",
			"diff --git a/c_test.go b/c_test.go",
			"--- a/c_test.go",
			"+++ b/c_test.go",
			"@@ -1,1 +1,2 @@",
			" package c",
			"+func TestMoved(t *testing.T) {}",
		), URL: uncheckedURL},
		nil},
	{"if a new tests/*_test.sh file stops being one test, named by its path, this goes red",
		PR{Diff: uncheckedNewSh, Body: "no proofs", URL: uncheckedURL},
		[]string{uncheckedLine("tests/new_test.sh")}},
	{"if a FAIL line with the new file's bare name stops covering it, this goes red",
		PR{Diff: uncheckedNewSh, Body: "FAIL new_test.sh 3s", URL: uncheckedURL},
		nil},
	{"if a FAIL line naming one of a new file's checks stops covering the file, this goes red",
		PR{Diff: uncheckedNewSh, Body: "FAIL second check: want 'yes'", URL: uncheckedURL},
		nil},
	{"if a test a stacked parent adds in the same file counts as the PR's own, or its file as new, this goes red",
		PR{
			Diff: uncheckedDiff(
				"diff --git a/foo_test.go b/foo_test.go",
				"--- a/foo_test.go",
				"+++ b/foo_test.go",
				"@@ -1,1 +1,3 @@",
				" package foo",
				"+func TestParent(t *testing.T) {}",
				"+func TestChild(t *testing.T) {}",
				"diff --git a/bar_test.go b/bar_test.go",
				"--- a/bar_test.go",
				"+++ b/bar_test.go",
				"@@ -1,1 +1,2 @@",
				" package foo",
				"+func TestParent(t *testing.T) {}",
				"diff --git a/tests/p_test.sh b/tests/p_test.sh",
				"--- /dev/null",
				"+++ b/tests/p_test.sh",
				"@@ -0,0 +1,2 @@",
				`+check "parent check" 1 1`,
				`+check "child check" 1 1`,
			),
			Parents: uncheckedDiff(
				"diff --git a/foo_test.go b/foo_test.go",
				"--- a/foo_test.go",
				"+++ b/foo_test.go",
				"@@ -1,1 +1,2 @@",
				" package foo",
				"+func TestParent(t *testing.T) {}",
				"diff --git a/tests/p_test.sh b/tests/p_test.sh",
				"--- /dev/null",
				"+++ b/tests/p_test.sh",
				"@@ -0,0 +1,1 @@",
				`+check "parent check" 1 1`,
			),
			URL: uncheckedURL,
		},
		[]string{uncheckedLine("TestChild"), uncheckedLine("TestParent"), uncheckedLine("child check")}},
	{"if a check the diff removes from a heredoc fixture or a doc exempts the same check added as a live one, this goes red",
		PR{Diff: uncheckedDiff(
			"diff --git a/tests/a_test.sh b/tests/a_test.sh",
			"--- a/tests/a_test.sh",
			"+++ b/tests/a_test.sh",
			"@@ -1,1 +1,3 @@",
			" x=1",
			`+check "was a fixture" 1 1`,
			`+check "was in a doc" 1 1`,
			"diff --git a/tests/b_test.sh b/tests/b_test.sh",
			"--- a/tests/b_test.sh",
			"+++ b/tests/b_test.sh",
			"@@ -1,3 +1,2 @@",
			" cat > fixture <<'END'",
			`-check "was a fixture" 1 1`,
			" END",
			"diff --git a/docs/x.md b/docs/x.md",
			"--- a/docs/x.md",
			"+++ b/docs/x.md",
			"@@ -1,1 +0,0 @@",
			`-check "was in a doc" 1 1`,
		), URL: uncheckedURL},
		[]string{uncheckedLine("was a fixture"), uncheckedLine("was in a doc")}},
	{"if a name added in two files is listed twice, this goes red",
		PR{Diff: uncheckedDiff(
			"diff --git a/a_test.go b/a_test.go",
			"--- a/a_test.go",
			"+++ b/a_test.go",
			"@@ -1,1 +1,2 @@",
			" package a",
			"+func TestTwice(t *testing.T) {}",
			"diff --git a/b_test.go b/b_test.go",
			"--- a/b_test.go",
			"+++ b/b_test.go",
			"@@ -1,1 +1,2 @@",
			" package b",
			"+func TestTwice(t *testing.T) {}",
		), URL: uncheckedURL},
		[]string{uncheckedLine("TestTwice")}},
	{"if a file that is no test file has its funcs read as tests, this goes red",
		PR{Diff: uncheckedDiff(
			"diff --git a/foo.go b/foo.go",
			"--- a/foo.go",
			"+++ b/foo.go",
			"@@ -1,1 +1,2 @@",
			" package foo",
			"+func TestLooksLikeATest() {}",
		), URL: uncheckedURL},
		nil},
}

// uncheckedGoTest is a diff that adds rec_test.go with one test, TestRec, whose body is body, a line
// each, below its func line. A body line that starts with @@ is a hunk header, as it is.
func uncheckedGoTest(body ...string) string {
	lines := []string{
		"diff --git a/rec_test.go b/rec_test.go",
		"--- /dev/null",
		"+++ b/rec_test.go",
		"@@ -0,0 +1,9 @@",
		"+package rec",
		"+func TestRec(t *testing.T) {",
	}
	for _, b := range body {
		if !strings.HasPrefix(b, "@@") {
			b = "+" + b
		}
		lines = append(lines, b)
	}
	return uncheckedDiff(append(lines, "+}")...)
}

// uncheckedRecorderCases are the recorder rule's cases: a Go test that starts by skipping unless a
// flag is set needs no FAIL line, and every other test still does.
var uncheckedRecorderCases = []uncheckedCase{
	{"if a test that skips unless a flag.String is set needs a FAIL line, this goes red",
		PR{Diff: uncheckedGoTest(`	if *recFrom == "" {`, `		t.Skip("set -rec-from to record")`, "	}", "	record(t)"), URL: uncheckedURL},
		nil},
	{"if a test that skips unless a flag.Bool is set, past a comment and a blank line, needs a FAIL line, this goes red",
		PR{Diff: uncheckedGoTest("	// Records the fixture.", "", "	if !*record {", `		t.Skipf("set -record")`, "	}"), URL: uncheckedURL},
		nil},
	{"if a test that skips on testing.Short() counts as a recorder, this goes red",
		PR{Diff: uncheckedGoTest("	if testing.Short() {", `		t.Skip("short")`, "	}"), URL: uncheckedURL},
		[]string{uncheckedLine("TestRec")}},
	{"if a flag check that is not the body's first statement counts as a recorder, this goes red",
		PR{Diff: uncheckedGoTest("	got := run()", "	if !*record {", "		t.SkipNow()", "	}"), URL: uncheckedURL},
		[]string{uncheckedLine("TestRec")}},
	{"if a flag check with no Skip call after it counts as a recorder, this goes red",
		PR{Diff: uncheckedGoTest("	if !*record {", `		t.Log("not recording")`, "	}"), URL: uncheckedURL},
		[]string{uncheckedLine("TestRec")}},
	{"if a body the diff does not show (past a hunk header) counts as a recorder, this goes red",
		PR{Diff: uncheckedGoTest("@@ -9,0 +9,3 @@", "	if !*record {", "		t.SkipNow()"), URL: uncheckedURL},
		[]string{uncheckedLine("TestRec")}},
}

func TestUnchecked(t *testing.T) {
	for _, c := range append(uncheckedCases, uncheckedRecorderCases...) {
		if got := Unchecked(c.pr); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got  %q\n want %q", c.why, got, c.want)
		}
	}
}

// If Splitlines stops cutting a message as str.splitlines does (\r\n as one break, no empty last
// line), a note's first line is wrong, and this goes red.
func TestSplitlines(t *testing.T) {
	got := Splitlines("first\r\nsecond\u2028third\n")
	if want := []string{"first", "second", "third"}; !slices.Equal(got, want) {
		t.Errorf("Splitlines: got %q, want %q", got, want)
	}
}
