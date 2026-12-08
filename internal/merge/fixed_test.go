package merge

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The commits these tests read: the head, its parent and the red commit.
var (
	fixedHead    = strings.Repeat("1", 40)
	fixedParent2 = strings.Repeat("2", 40)
	fixedRedSHA  = strings.Repeat("e", 40)
)

// fixedHost answers each gh call from answers, by its words joined with spaces. A call with no answer
// fails with the stderr line "no answer", which ends the run where python3's harness, whose gh raises
// that Err for any call it has no answer for, ends it too.
type fixedHost struct{ answers map[string]string }

func (h fixedHost) Run(_ context.Context, args ...string) iface.GhResult {
	if out, ok := h.answers[strings.Join(args, " ")]; ok {
		return answered(out)
	}
	return failed(1, "no answer\n")
}

// fixedShown is what fixed or admin gave, as the PR's python3 harness prints it: repr of the result,
// None for no why, "Err" and the Err's text, or "raised" and any other error's text.
func fixedShown(result any, err error) string {
	switch {
	case isErr(err):
		return "Err " + Repr(err.Error())
	case err != nil:
		return "raised " + err.Error()
	case result == "":
		return "None"
	}
	return Repr(result)
}

// fixedCommitPath is the read of commit sha's pages.
func fixedCommitPath(sha string) string { return "api --paginate repos/o/r/commits/" + sha }

// fixedRun runs fixed on the head, past the red, with board and no check names.
func fixedRun(answers map[string]string, board []string) string {
	c := fixedCall{repo: "o/r", sha: fixedHead, base: "main", red: fixedRedSHA, board: board}
	why, err := hostCalls{fixedHost{answers}}.fixed(context.Background(), c)
	return fixedShown(why, err)
}

// Each want is python3's on_board(f, board) on the same values (the PR shows the run, on 3.9 and
// 3.14). If fixedOnBoard read a filename that is not a string as anything but on_board's entries meet
// it in order (a folder's startswith fails, a file's == is false, a glob's len() fails on all but a
// list or an object, whose startswith fails once it is as long as the glob's text in characters), or
// wrote other words for those errors, this goes red.
func TestFixedOnBoardReadsAsPython(t *testing.T) {
	cases := []struct {
		f     string
		board []string
		want  string
	}{
		{`"board/a.md"`, []string{"x.md", "board/"}, "True"},
		{`5`, []string{"x.md", "board/"}, "raised 'int' object has no attribute 'startswith'"},
		{`5`, []string{"x.md"}, "False"},
		{`5`, []string{"*.md"}, "raised object of type 'int' has no len()"},
		{`[1]`, []string{"*.md"}, "False"},
		{`[1, 2, 3]`, []string{"*.md"}, "raised 'list' object has no attribute 'startswith'"},
		{`{"a": 1, "b": 2, "c": 3}`, []string{"retros/*.md"}, "False"},
		{`true`, []string{"x.md", "*.md"}, "raised object of type 'bool' has no len()"},
		{`1.5`, []string{"board/"}, "raised 'float' object has no attribute 'startswith'"},
		{`[1, 2]`, []string{"éé*"}, "raised 'list' object has no attribute 'startswith'"},
		{`[1]`, []string{"a*/"}, "raised 'list' object has no attribute 'startswith'"},
		{`[1]`, []string{"dir*/x.md"}, "False"},
		{`[1]`, nil, "False"},
	}
	for _, c := range cases {
		f, err := Loads(c.f)
		if err != nil {
			t.Fatalf("Loads(%s): %v", c.f, err)
		}
		on, err := fixedOnBoard(f, c.board)
		got := Repr(on)
		if err != nil {
			got = "raised " + err.Error()
		}
		if got != c.want {
			t.Errorf("fixedOnBoard(%s, %q) = %s, want python3's %s", c.f, c.board, got, c.want)
		}
	}
}

// Each want is python3's fixed on a board-only head whose parents are as given, and a parent that is a
// board-only root (the PR shows the run). It steps back to the parent only when the first parent
// object's sha is 40 lower-case hex digits. If fixedCommit read parents other than Python's loop over (parents
// or []), kept a parent that is not an object, or fixedParent took a sha with a capital, a newline, a
// character outside ASCII or one digit short, or stepped past a falsy one, this goes red. Python 3.14
// says "expected string or bytes-like object, got 'int'" for a sha of 5, and 3.9 leaves out the type,
// so the Go writes its own words there.
func TestFixedWalkReadsParentsAsPython(t *testing.T) {
	two := `[{"sha": "` + fixedParent2 + `"}]`
	letters := "abcdef" + fixedParent2[:34]
	cases := []struct{ parents, want string }{
		{two, `"2222222 changes only the board's files"`},
		{`"abc"`, `"1111111 changes only the board's files"`},
		{`5`, "raised 'int' object is not iterable"},
		{`{"sha": "` + fixedParent2 + `"}`, `"1111111 changes only the board's files"`},
		{`[5, {"sha": "` + fixedParent2 + `"}]`, `"2222222 changes only the board's files"`},
		{`null`, `"1111111 changes only the board's files"`},
		{`[]`, `"1111111 changes only the board's files"`},
		{`[{"sha": "` + letters + `"}]`, `"abcdef2 changes only the board's files"`},
		{`[{"sha": "` + strings.ToUpper(letters) + `"}]`, `"1111111 changes only the board's files"`},
		{`[{"sha": "` + fixedParent2[:39] + `"}]`, `"1111111 changes only the board's files"`},
		{`[{"sha": "` + fixedParent2 + `\n"}]`, `"1111111 changes only the board's files"`},
		{`[{"sha": "İ` + fixedParent2[:38] + `"}]`, `"1111111 changes only the board's files"`},
		{`[{"sha": 0}]`, `"1111111 changes only the board's files"`},
		{`[{}]`, `"1111111 changes only the board's files"`},
		{`[{"sha": 5}]`, "raised the first parent's sha is 5, which Python's re.fullmatch cannot read"},
	}
	for _, c := range cases {
		answers := map[string]string{
			fixedCommitPath(fixedHead):    `{"files": [{"filename": "board/a.md"}], "parents": ` + c.parents + `}`,
			fixedCommitPath(fixedParent2): `{"files": [{"filename": "board/b.md"}], "parents": []}`,
			fixedCommitPath(letters):      `{"files": [{"filename": "board/b.md"}], "parents": []}`,
		}
		if got := fixedRun(answers, []string{"board/"}); got != c.want {
			t.Errorf("fixed with parents %s = %s, want python3's %s", c.parents, got, c.want)
		}
	}
}

// Each want is python3's fixed on a head with these files, a board-only parent root and no answer to
// the history compare, which ends a run that judges a commit (the PR shows the run). A falsy filename
// is "", which only a board entry that takes "" holds, and no file is never board-only. If fixedCommit
// stopped reading a falsy filename as "", or read a file that is not an object, or fixedBoardOnly
// called a commit with no file board-only, this goes red.
func TestFixedReadsFilesAsPython(t *testing.T) {
	compare := func(sha string) string {
		return "Err 'gh api repos/o/r/compare/" + fixedRedSHA + "..." + sha + ": no answer'"
	}
	stepped := `"2222222 changes only the board's files"`
	cases := []struct {
		files string
		board []string
		want  string
	}{
		{`["board/a.md"]`, []string{"board/"}, "raised 'str' object has no attribute 'get'"},
		{`[{"filename": null}]`, []string{"board/"}, compare(fixedHead)},
		{`[{"filename": null}]`, []string{"*"}, stepped},
		{`[{"filename": null}]`, []string{""}, compare(fixedParent2)},
		{`[{"filename": ""}]`, []string{"*"}, stepped},
		{`[{"filename": 0}]`, []string{"*"}, stepped},
		{`[{}]`, []string{"*"}, stepped},
		{`[]`, []string{"*"}, compare(fixedHead)},
	}
	for _, c := range cases {
		answers := map[string]string{
			fixedCommitPath(fixedHead):    `{"files": ` + c.files + `, "parents": [{"sha": "` + fixedParent2 + `"}]}`,
			fixedCommitPath(fixedParent2): `{"files": [{"filename": "board/b.md"}], "parents": []}`,
		}
		if got := fixedRun(answers, c.board); got != c.want {
			t.Errorf("fixed with files %s on %q = %s, want python3's %s", c.files, c.board, got, c.want)
		}
	}
}

// Each want is python3's fixed on a code commit whose history compare with the red one answers this,
// and no answer to the checks' reads (the PR shows the run). A behind_by equal to 0 by Python's ==
// (0, 0.0, -0.0, false) holds the red commit, and the run goes on past the base's rules to the
// workflow runs. If fixedHolds compared behind_by other than by Python's ==, or read an answer that
// is not an object, this goes red.
func TestFixedHistoryCompareAsPython(t *testing.T) {
	read := "Err 'gh api --paginate repos/o/r/actions/runs?head_sha=" + fixedHead + "&per_page=100: no answer'"
	lacks := "'1111111 does not have the red eeeeeee in its history'"
	cases := []struct{ answer, want string }{
		{`{"behind_by": 0}`, read}, {`{"behind_by": 0.0}`, read}, {`{"behind_by": false}`, read}, {`{"behind_by": -0.0}`, read},
		{`{"behind_by": 1}`, lacks}, {`{"behind_by": null}`, lacks}, {`{}`, lacks}, {`{"behind_by": "0"}`, lacks},
		{`{"behind_by": NaN}`, lacks},
		{`[]`, "raised 'list' object has no attribute 'get'"}, {`"x"`, "raised 'str' object has no attribute 'get'"},
	}
	for _, c := range cases {
		answers := map[string]string{
			fixedCommitPath(fixedHead):                                 `{"files": [{"filename": "bin/x.sh"}], "parents": []}`,
			"api repos/o/r/compare/" + fixedRedSHA + "..." + fixedHead: c.answer,
		}
		if got := fixedRun(answers, []string{"board/"}); got != c.want {
			t.Errorf("fixed with the compare %s = %s, want python3's %s", c.answer, got, c.want)
		}
	}
}

// fixedGreenAnswers are the reads of a code head, the red commit itself, on a base that requires
// nothing, with one check that passed, named name (a JSON value), and the check test wanted.
func fixedGreenAnswers(name string) map[string]string {
	return map[string]string{
		fixedCommitPath(fixedHead):                                                      `{"files": [{"filename": "bin/x.sh"}], "parents": []}`,
		"api --paginate repos/o/r/rules/branches/main?per_page=100":                     "[]",
		"api --paginate repos/o/r/actions/runs?head_sha=" + fixedHead + "&per_page=100": `{"total_count": 0, "workflow_runs": []}`,
		"api --paginate repos/o/r/commits/" + fixedHead + "/check-runs?per_page=100":    `{"total_count": 1, "check_runs": [{"name": ` + name + `, "status": "completed", "conclusion": "success"}]}`,
		"api --paginate repos/o/r/commits/" + fixedHead + "/status?per_page=100":        `{"total_count": 0, "statuses": []}`,
	}
}

// Each want is python3's fixed on a green head whose one passing check has this name, on a base whose
// protection read fails, so none is required (the PR shows the run). If fixedMissing matched a check
// name other than by Python's set (5 is not "test"), or let a name Python's set cannot hold pass, this
// goes red. Python 3.14 says "cannot use 'list' as a set element (unhashable type: 'list')" and 3.9
// "unhashable type: 'list'", so the Go writes its own words.
func TestFixedPassedSetAsPython(t *testing.T) {
	cases := []struct{ name, want string }{
		{`"test"`, "None"},
		{`5`, "'test (no run that passed)'"},
		{`["test"]`, `raised a check that passed is named ['test'], which Python's set cannot hold`},
		{`{"a": 1}`, `raised a check that passed is named {'a': 1}, which Python's set cannot hold`},
	}
	for _, c := range cases {
		host := fixedHost{fixedGreenAnswers(c.name)}
		call := fixedCall{repo: "o/r", sha: fixedHead, base: "main", red: fixedHead, board: []string{"board/"}, names: []string{"test"}}
		why, err := hostCalls{host}.fixed(context.Background(), call)
		if got := fixedShown(why, err); got != c.want {
			t.Errorf("fixed with a passing check named %s = %s, want python3's %s", c.name, got, c.want)
		}
	}
}

// Each want is what the Python ci_gate's command line printed in the fixed arm, on python3 (the PR shows the run of its split
// and fixed): <board paths> is one entry a line, blank lines dropped. A head whose files are each on
// one of two entries walks back to its board-only root parent; "\n" is no board path, so a head is
// judged as it is, and the history compare, which has no answer, ends the run in error. If fixedMode
// split <board paths> anywhere but at newlines, kept a blank entry, or printed other than fixed's arm
// does, this goes red.
func TestFixedModeSplitsBoardPaths(t *testing.T) {
	cases := []struct {
		board, files string
		code         int
		want         string
	}{
		{"\nboard/\n\nretros/*.md\n", `[{"filename": "board/a.md"}, {"filename": "retros/v1.md"}]`, whyNot, "2222222 changes only the board's files\n"},
		{"board/\nretros/*.md", `[{"filename": "board/a.md"}, {"filename": "retros/x.sh"}]`, ciError,
			"error gh api repos/o/r/compare/" + fixedRedSHA + "..." + fixedHead + ": no answer\n"},
		{"\n", `[{"filename": null}]`, ciError, "error gh api repos/o/r/compare/" + fixedRedSHA + "..." + fixedHead + ": no answer\n"},
	}
	for _, c := range cases {
		host := fixedHost{map[string]string{
			fixedCommitPath(fixedHead):    `{"files": ` + c.files + `, "parents": [{"sha": "` + fixedParent2 + `"}]}`,
			fixedCommitPath(fixedParent2): `{"files": [{"filename": "board/b.md"}], "parents": []}`,
		}}
		var stdout, stderr bytes.Buffer
		code := CIGate(Deps{Host: host, Stdout: &stdout, Stderr: &stderr}, []string{"fixed", "o/r", fixedHead, "main", fixedRedSHA, c.board})
		if code != c.code || stdout.String() != c.want || stderr.Len() != 0 {
			t.Errorf("fixed with board paths %q = %d, %q, %q; want python3's %d, %q and no stderr", c.board, code, stdout.String(), stderr.String(), c.code, c.want)
		}
	}
}

// Each want is python3's admin on a strict base that requires nothing else, a green head and a compare
// that answers this (the PR shows the run, on 3.9 and 3.14). A falsy behind_by is no why, and %d
// prints a truthy one as Python does: a float's whole part, true as 1. If admin read behind_by other
// than as Python's ["behind_by"], took a falsy one as behind, printed the count other than %d does, or
// wrote other words for an infinity or a NaN, this goes red. For a behind_by that is a string or a
// list, Python's %d says "a number is required" on 3.9 and "a real number is required" on 3.14, so
// the Go writes its own words.
func TestAdminBehindByAsPython(t *testing.T) {
	line := func(n string) string {
		return "['main requires the head up to date, and it is " + n + " commit(s) behind main']"
	}
	cases := []struct{ answer, want string }{
		{`{"behind_by": 2}`, line("2")}, {`{"behind_by": 2.9}`, line("2")}, {`{"behind_by": -0.5}`, line("0")},
		{`{"behind_by": true}`, line("1")}, {`{"behind_by": 1e20}`, line("100000000000000000000")},
		{`{"behind_by": Infinity}`, "raised cannot convert float infinity to integer"},
		{`{"behind_by": -Infinity}`, "raised cannot convert float infinity to integer"},
		{`{"behind_by": NaN}`, "raised cannot convert float NaN to integer"},
		{`{"behind_by": "x"}`, `raised behind_by is 'x', which Python's %d cannot print`},
		{`{"behind_by": [1]}`, `raised behind_by is [1], which Python's %d cannot print`},
		{`{"behind_by": 0}`, "[]"}, {`{"behind_by": 0.0}`, "[]"}, {`{"behind_by": false}`, "[]"}, {`{"behind_by": ""}`, "[]"},
		{`{"behind_by": []}`, "[]"}, {`{"behind_by": null}`, "[]"},
		{`{}`, "raised 'behind_by'"},
		{`[]`, "raised list indices must be integers or slices, not str"},
		{`5`, "raised 'int' object is not subscriptable"},
	}
	for _, c := range cases {
		host := fixedHost{map[string]string{
			"api --paginate repos/o/r/rules/branches/main?per_page=100": `[{"type": "required_status_checks", "parameters": ` +
				`{"strict_required_status_checks_policy": true, "required_status_checks": []}}]`,
			"api --paginate repos/o/r/commits/" + fixedHead + "/check-runs?per_page=100": `{"total_count": 1, "check_runs": ` +
				`[{"name": "test", "status": "completed", "conclusion": "success"}]}`,
			"api --paginate repos/o/r/commits/" + fixedHead + "/status?per_page=100": `{"total_count": 0, "statuses": []}`,
			"api repos/o/r/compare/main..." + fixedHead:                              c.answer,
		}}
		why, err := hostCalls{fixedAdminHost{host}}.admin(context.Background(), adminCall{repo: "o/r", base: "main", sha: fixedHead, method: "squash"})
		var shown any = why
		if why == nil {
			shown = []string{}
		}
		if got := fixedShown(shown, err); got != c.want {
			t.Errorf("admin with the compare %s = %s, want python3's %s", c.answer, got, c.want)
		}
	}
}

// fixedAdminHost is fixedHost with no classic protection on main: gh's 404 for an unprotected branch.
type fixedAdminHost struct{ fixedHost }

func (h fixedAdminHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if strings.Join(args, " ") == "api repos/o/r/branches/main/protection" {
		return unprotectedAnswer
	}
	return h.fixedHost.Run(ctx, args...)
}
