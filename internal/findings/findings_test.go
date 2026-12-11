package findings

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// testSHA is the PR head the fake gh serves, and testURL the PR's URL.
const (
	testSHA = "abcdef0123456789abcdef0123456789abcdef01"
	testURL = "https://github.com/o/r/pull/7"
)

// testDoubleRan is the panic of the Repo double's methods findings never calls.
const testDoubleRan = "findings ran a signer program, read PATH or ran a probe"

// testHost stands in for gh: each call, its arguments joined by spaces, gets its answer from answers,
// and any other fails as a 404. It records each call, and whether its context had a deadline no later
// than findingsGhSeconds from the call.
type testHost struct {
	answers map[string]iface.GhResult
	calls   []string
	bounded []bool
}

func (h *testHost) Run(ctx context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls = append(h.calls, key)
	d, ok := ctx.Deadline()
	h.bounded = append(h.bounded, ok && time.Until(d) <= findingsGhSeconds*time.Second)
	if r, ok := h.answers[key]; ok {
		return r
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
}

// testRepo stands in for git: remote get-url origin prints url, or with url empty fails as git does
// for a repo with no origin.
type testRepo struct{ url string }

func (r testRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if !slices.Equal(call.Args, []string{"remote", "get-url", "origin"}) || call.Bound <= 0 {
		return iface.GitResult{Code: 129, Stderr: "unexpected git call\n"}, nil
	}
	if r.url == "" {
		return iface.GitResult{Code: 2, Stderr: "error: No such remote 'origin'\n"}, nil
	}
	return iface.GitResult{Stdout: r.url + "\n"}, nil
}

func (testRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(testDoubleRan) }
func (testRepo) LookPath(string) (string, error)                        { panic(testDoubleRan) }
func (testRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(testDoubleRan) }

// testOK is a gh answer that exits 0 with out.
func testOK(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }

// testFail is a gh answer that exits 1 with why on stderr.
func testFail(why string) iface.GhResult { return iface.GhResult{Exit: 1, Stderr: []byte(why + "\n")} }

// The calls a full run makes, in order, before the stacked parents.
var testCalls = []string{
	"repo view https://github.com/o/r.git --json nameWithOwner",
	"api repos/o/r/pulls/7",
	"api repos/o/r/commits/" + testSHA + "/check-runs?per_page=100",
	"api repos/o/r/check-runs/101/annotations?per_page=100",
	"api repos/o/r/check-runs/102/annotations?per_page=100",
	"api repos/o/r/code-scanning/alerts?ref=refs/pull/7/merge&state=open&per_page=100",
	"pr view 7 --repo o/r --json body,url",
	"pr diff 7 --repo o/r",
}

// testDiff adds TestAdd, which the body's FAIL line covers, and TestSub, which it does not.
const testDiff = `diff --git a/foo_test.go b/foo_test.go
--- /dev/null
+++ b/foo_test.go
@@ -0,0 +1,3 @@
+package foo
+func TestAdd(t *testing.T) {}
+func TestSub(t *testing.T) {}
`

// testAnswers is a PR with three check runs (two with notes), two open alerts, a body and testDiff.
func testAnswers() map[string]iface.GhResult {
	return map[string]iface.GhResult{
		testCalls[0]: testOK(`{"nameWithOwner":"o/r"}`),
		testCalls[1]: testOK(`{"head":{"sha":"` + testSHA + `"}}`),
		testCalls[2]: testOK(`{"check_runs":[
 {"id":101,"name":"lint","conclusion":"success","output":{"annotations_count":2}},
 {"id":102,"name":"test","conclusion":null,"output":{"annotations_count":1}},
 {"id":103,"name":"build","conclusion":"success","output":{"annotations_count":0}}]}`),
		testCalls[3]: testOK(`[{"annotation_level":"warning","path":"a.sh","start_line":null,"message":"unused\r\nsecond line"},
 {"annotation_level":"notice","path":"b.go","start_line":12,"message":"shadowed"}]`),
		testCalls[4]: testOK(`[{"annotation_level":"failure","path":"c_test.go","start_line":3,"message":""}]`),
		testCalls[5]: testOK(`[{"number":4,"rule":{"id":"go/sqli","security_severity_level":"high","severity":"error"},
  "most_recent_instance":{"location":{"path":"db.go","start_line":9},"message":{"text":"tainted\nquery"}}},
 {"number":5,"rule":{"id":"sh/unquoted","security_severity_level":null,"severity":"warning"},
  "most_recent_instance":{"location":{"path":"x.sh","start_line":2},"message":{"text":"unquoted"}}}]`),
		testCalls[6]: testOK(`{"url":"` + testURL + `","body":"--- FAIL: TestAdd (0.00s)"}`),
		testCalls[7]: testOK(testDiff),
	}
}

// testOut is what a full run over testAnswers prints, its last line from faillines.Unchecked. The note
// with an empty message ends in a space, as Python's "%s" of "" left it.
const testOut = `o/r#7 at abcdef0
  check lint (success): warning a.sh:None unused
  check lint (success): notice b.go:12 shadowed
  check test (None): failure c_test.go:3 ` + `
  alert #4 high go/sqli db.go:9 tainted
  alert #5 warning sh/unquoted x.sh:2 unquoted
  rules-unchecked: TestSub has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ` + testURL + ` …)
`

// testRun is one findings run: what it printed and gave, and the gh calls it made.
type testRun struct {
	code           int
	die            string
	stdout, stderr string
	host           *testHost
}

// testFindings runs findings over a project with repos proj (origin url) and noorigin beside it,
// with name and pr as given and gh answering from answers.
func testFindings(t *testing.T, answers map[string]iface.GhResult, url, name, pr string) testRun {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"proj/.git", "noorigin/.git"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h := &testHost{answers: answers}
	var out, errs bytes.Buffer
	code, die := Run(Input{Name: name, PR: pr, Project: filepath.Join(root, "proj"), ReposDir: root,
		Host: h, Repo: testRepo{url}, Store: store.Files{}, Stdout: &out, Stderr: &errs})
	die = strings.ReplaceAll(die, root, "<root>")
	return testRun{code, die, out.String(), errs.String(), h}
}

// If a note, an alert or the FAIL-line check is dropped or printed out of order, a None stops printing
// as None, a message's later lines leak in, a call changes or loses its deadline, or a gh call's
// stderr is not passed on, this goes red.
func TestFindingsPrintsEveryPart(t *testing.T) {
	got := testFindings(t, testAnswers(), "https://github.com/o/r.git", "proj", "7")
	if got.code != 0 || got.die != "" || got.stdout != testOut || got.stderr != "" {
		t.Errorf("findings: code %d, die %q, stderr %q, stdout:\n%s\nwant 0, no die, no stderr, stdout:\n%s", got.code, got.die, got.stderr, got.stdout, testOut)
	}
	if !slices.Equal(got.host.calls, testCalls) {
		t.Errorf("findings' gh calls:\n got  %q\n want %q", got.host.calls, testCalls)
	}
	if slices.Contains(got.host.bounded, false) {
		t.Errorf("findings made a gh call with no deadline within %ds: %v", findingsGhSeconds, got.host.bounded)
	}
}

// If code scanning that cannot be read stops printing its not-available line, or its gh stderr stops
// being dropped, this goes red.
func TestFindingsNoCodeScanning(t *testing.T) {
	a := testAnswers()
	a[testCalls[5]] = testFail("gh: Advanced Security must be enabled (HTTP 403)")
	got := testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	want := strings.Replace(testOut, "  alert #4 high go/sqli db.go:9 tainted\n  alert #5 warning sh/unquoted x.sh:2 unquoted\n",
		"  code scanning: not available on o/r\n", 1)
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("findings with no code scanning: code %d, stderr %q, stdout:\n%s\nwant 0, no stderr, stdout:\n%s", got.code, got.stderr, got.stdout, want)
	}
}

// If a diff gh refuses stops leaving the not-checked line and exit 0, or its stderr is dropped, this
// goes red.
func TestFindingsDiffRefused(t *testing.T) {
	a := testAnswers()
	a[testCalls[7]] = testFail("gh: HTTP 406: diff exceeded the maximum number of lines")
	got := testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	want := strings.Replace(testOut, "  rules-unchecked: TestSub has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked "+testURL+" …)\n",
		"  FAIL lines: not checked, gh pr diff failed on o/r#7 (a diff over 20,000 lines or 300 files is refused)\n", 1)
	if got.code != 0 || got.stdout != want || got.stderr != "gh: HTTP 406: diff exceeded the maximum number of lines\n" {
		t.Errorf("findings with the diff refused: code %d, stderr %q, stdout:\n%s\nwant 0, gh's line, stdout:\n%s", got.code, got.stderr, got.stdout, want)
	}
}

// If a check-runs read that fails stops the run, or a notes read that fails stops being an exit 1
// that says which run, this goes red: bash went on past the first and exited 1 on the second.
func TestFindingsFailedNoteReads(t *testing.T) {
	a := testAnswers()
	a[testCalls[2]] = testFail("gh: boom")
	got := testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	if got.code != 0 || strings.Contains(got.stdout, "  check ") || !strings.Contains(got.stdout, "rules-unchecked: TestSub") || got.stderr != "gh: boom\n" {
		t.Errorf("findings with check-runs unread: code %d, stderr %q, stdout:\n%s\nwant 0, gh's line, no notes, the rest", got.code, got.stderr, got.stdout)
	}
	a = testAnswers()
	a[testCalls[4]] = testOK("not json")
	got = testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	wantOut := strings.Join(strings.Split(testOut, "\n")[:3], "\n") + "\n"
	if got.code != 1 || got.die != "findings: cannot read the notes of check run 102 on o/r" || got.stdout != wantOut {
		t.Errorf("findings with run 102's notes not JSON: code %d, die %q, stdout:\n%s\nwant 1, the run named, stdout:\n%s", got.code, got.die, got.stdout, wantOut)
	}
}

// If a refusal changes its line or its exit, or a run that refuses goes on to read more, this goes red.
func TestFindingsRefusals(t *testing.T) {
	pulls8 := map[string]iface.GhResult{testCalls[0]: testOK(`{"nameWithOwner":"o/r"}`)}
	cases := []struct {
		why, url, name, pr string
		answers            map[string]iface.GhResult
		die, stderr        string
		calls              []string
	}{
		{"an unknown repo", "https://github.com/o/r.git", "nosuch", "7", testAnswers(),
			"findings: no repo at <root>/nosuch", "", nil},
		{"a PR that is not a number", "https://github.com/o/r.git", "proj", "7x", testAnswers(),
			"findings: not a PR number: 7x", "", nil},
		{"a repo with no origin", "", "noorigin", "7", testAnswers(),
			"no GitHub origin for <root>/noorigin", "error: No such remote 'origin'\ngh: Not Found (HTTP 404)\n",
			[]string{"repo view  --json nameWithOwner"}},
		{"a PR gh cannot read", "https://github.com/o/r.git", "proj", "8", pulls8,
			"cannot read o/r#8", "gh: Not Found (HTTP 404)\n", []string{testCalls[0], "api repos/o/r/pulls/8"}},
	}
	for _, c := range cases {
		got := testFindings(t, c.answers, c.url, c.name, c.pr)
		if got.code != 1 || got.die != c.die || got.stdout != "" || got.stderr != c.stderr || !slices.Equal(got.host.calls, c.calls) {
			t.Errorf("findings on %s: code %d, die %q, stdout %q, stderr %q, calls %q; want 1, %q, no stdout, %q, %q",
				c.why, got.code, got.die, got.stdout, got.stderr, got.host.calls, c.die, c.stderr, c.calls)
		}
	}
}

// If a stacked parent's tests stop being skipped, its reads change, or a parent gh cannot read stops
// getting its line, this goes red.
func TestFindingsStackedParents(t *testing.T) {
	const p5, p6 = "https://github.com/o/r/pull/5", "https://github.com/o/r/pull/6"
	view5 := "pr view " + p5 + ` --json baseRefName,headRefOid --jq .baseRefName + " " + .headRefOid`
	mb5 := "api --jq .merge_base_commit.sha repos/o/r/compare/p5556..." + testSHA
	diff5 := "api -H Accept: application/vnd.github.diff repos/o/r/compare/main...p5555"
	a := testAnswers()
	a[testCalls[6]] = testOK(`{"url":"` + testURL + `","body":"--- FAIL: TestAdd\nMerge after ` + p5 + `, ` + p6 + `"}`)
	a[view5] = testOK("main p5556\n")
	a[mb5] = testOK("p5555\n")
	a[diff5] = testOK("diff --git a/foo_test.go b/foo_test.go\n--- /dev/null\n+++ b/foo_test.go\n@@ -0,0 +1,1 @@\n+func TestSub(t *testing.T) {}\n\n")
	got := testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	want := strings.Replace(testOut, "  rules-unchecked: TestSub has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked "+testURL+" …)\n",
		"  FAIL lines: stacked parent "+p6+" not read (gh pr view failed), so its new tests count as this PR's\n", 1)
	wantCalls := append(slices.Clone(testCalls), view5, mb5, diff5,
		"pr view "+p6+` --json baseRefName,headRefOid --jq .baseRefName + " " + .headRefOid`)
	if got.code != 0 || got.stdout != want || !slices.Equal(got.host.calls, wantCalls) {
		t.Errorf("findings on a stacked PR: code %d, stdout:\n%s\ncalls %q\nwant 0, stdout:\n%s\ncalls %q", got.code, got.stdout, got.host.calls, want, wantCalls)
	}
	delete(a, diff5)
	got = testFindings(t, a, "https://github.com/o/r.git", "proj", "7")
	if !strings.Contains(got.stdout, "  FAIL lines: stacked parent "+p5+" not read (gh api compare failed), so its new tests count as this PR's\n") ||
		!strings.Contains(got.stdout, "rules-unchecked: TestSub") {
		t.Errorf("findings with parent 5's diff unread: stdout:\n%s\nwant its compare line and TestSub as the PR's own", got.stdout)
	}
}
