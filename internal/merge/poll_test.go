package merge

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"
)

// pgHead is the head every poll test judges.
const pgHead = "abc1234def5678"

// pgArgs is poll's gh call for PR 7 of o/r at pgHead.
var pgArgs = []string{"api", "graphql", "-f", "o=o", "-f", "r=r", "-F", "n=7", "-f", "h=" + pgHead,
	"-f", "query=" + pollGQLQuery(true)}

// pgAnswer is a poll answer at pgHead: the budget's remaining, then the commit's contexts as JSON.
func pgAnswer(remaining, contexts string) string {
	return `{"data":{"rateLimit":{"remaining":` + remaining + `,"limit":5000,"resetAt":"2026-12-08T03:00:00Z"},` +
		`"repository":{"pullRequest":{"headRefOid":"` + pgHead + `","mergeable":"MERGEABLE","baseRefName":"main",` +
		`"state":"OPEN","changedFiles":3,"headRefName":"story/s"},"object":{"oid":"` + pgHead + `",` +
		`"statusCheckRollup":{"contexts":` + contexts + `},"checkSuites":{"totalCount":0,"nodes":[]}}}}}`
}

// pgRun runs `poll o/r 7 <pgHead> - -` with gh answering answer, and returns what it printed.
func pgRun(t *testing.T, answer string, args ...string) (printed, *scriptHost) {
	t.Helper()
	host := &scriptHost{t: t, answers: []recorded{{args: pgArgs, result: answered(answer)}}}
	var stdout, stderr bytes.Buffer
	if args == nil {
		args = []string{"poll", "o/r", "7", pgHead, "-", "-"}
	}
	code := CIGate(Deps{Host: host, Stdout: &stdout, Stderr: &stderr}, args)
	return printed{code: code, stdout: stdout.String(), stderr: stderr.String()}, host
}

// If poll sorted check runs by anything but their id, highest first, or let two with one id swap,
// wait-pr would judge the runs in another order than REST lists them, and its lines would differ from
// the REST read's; if it took ids Python cannot compare (a null among two, an int beside a string) as
// orderable, an answer the Python read by REST would be judged. Each goes red.
func TestPollGQLNewestFirstAsPythonSorts(t *testing.T) {
	for _, c := range []struct {
		name, ids, want string // want: the runs' names in order, or "unpolled"
	}{
		{"highest id first", `[5, 9, 7]`, "b c a"},
		{"a tie keeps its order", `[5, 5, 9]`, "c a b"},
		{"a float among ints", `[5, 5.5, 6]`, "c b a"},
		{"one null id has nothing to compare", `[null]`, "a"},
		{"two null ids cannot compare", `[null, null]`, "unpolled"},
		{"an int beside a string", `[5, "6"]`, "unpolled"},
	} {
		list, err := Loads(c.ids)
		if err != nil {
			t.Fatal(err)
		}
		var nodes []string
		for i, id := range list.([]any) {
			nodes = append(nodes, `{"__typename":"CheckRun","databaseId":`+Dumps(id)+`,"name":"`+string(rune('a'+i))+
				`","status":"COMPLETED","conclusion":"SUCCESS","permalink":"u"}`)
		}
		v, err := Loads(`{"oid":"x","statusCheckRollup":{"contexts":{"totalCount":` + strconv.Itoa(len(nodes)) + `,"nodes":[` +
			strings.Join(nodes, ",") + `]}},"checkSuites":{"totalCount":0,"nodes":[]}}`)
		if err != nil {
			t.Fatal(err)
		}
		runs, _, _, err := pollGQLChecks(v.(*Object))
		got, un := "unpolled", (*unpolled)(nil)
		if !errors.As(err, &un) {
			var names []string
			for _, r := range runs {
				names = append(names, Str(pyGet(r, "name")))
			}
			got = strings.Join(names, " ")
			if err != nil {
				got = "error: " + err.Error()
			}
		}
		if got != c.want {
			t.Errorf("%s: runs %s; want %s", c.name, got, c.want)
		}
	}
}

// If poll took a budget only as an Int, refusing the bool Python's isinstance(x, int) takes, or printed
// a bool other than as %d does (1), it would read by REST where the Python judged, or print another
// budget line. This goes red.
func TestPollGQLTakesABoolBudgetAsPythonDoes(t *testing.T) {
	got, _ := pgRun(t, pgAnswer("true", `{"totalCount":0,"nodes":[]}`))
	want := "1 5000 1796698800\n" + pgHead + " MERGEABLE main OPEN 3 story/s\nno check runs\n"
	if got.code != headWaiting || got.stdout != want {
		t.Errorf("a budget of true: exit %d, %q; want %d, %q", got.code, got.stdout, headWaiting, want)
	}
}

// If poll read a failure the Python did not catch as unpolled (exit 5), wait-pr would quietly read by
// REST past a bug, where the Python ended the run in error (exit 3) and said why. Each goes red: the
// wrong number of arguments, a repo that is not <owner>/<name> (before any gh call), an answer nested
// past maxDepth (Python's RecursionError), and an infinite count past the page (its OverflowError).
func TestPollGQLEndsInErrorWherePythonDid(t *testing.T) {
	deep := strings.Repeat("[", maxDepth+1) + strings.Repeat("]", maxDepth+1)
	for _, c := range []struct {
		name, answer string
		args         []string
		calls        int
	}{
		{"three arguments", "", []string{"poll", "o/r", "7", pgHead, "-"}, 0},
		{"seven arguments", "", []string{"poll", "o/r", "7", pgHead, "-", "-", "main", "3", "x"}, 0},
		{"a repo with no /", "", []string{"poll", "o", "7", pgHead, "-", "-"}, 0},
		{"an answer nested too deep", deep, nil, 1},
		{"an infinite count past the page", pgAnswer("4990", `{"totalCount":Infinity,"nodes":[]}`), nil, 1},
	} {
		got, host := pgRun(t, c.answer, c.args...)
		if got.code != ciError || !strings.HasPrefix(got.stdout, "error ") && !strings.Contains(got.stdout, "\nerror ") ||
			len(host.calls) != c.calls {
			t.Errorf("%s: exit %d, %q, %d gh calls; want %d, an error line, %d", c.name, got.code, got.stdout,
				len(host.calls), ciError, c.calls)
		}
	}
}

// If poll judged the rollup as the newest run of each check, wait-pr would end red on an old failed run
// after a newer one passed (issue 3089); if it passed the check while the newer run still goes, or once
// the runs could not be read, a PR would merge unchecked. Each goes red.
func TestPollGQLJudgesACheckByItsNewestRun(t *testing.T) {
	node := func(id int, conclusion string) string {
		return `{"__typename":"CheckRun","databaseId":` + strconv.Itoa(id*100) + `,"name":"label","status":"COMPLETED","conclusion":"` + conclusion +
			`","permalink":"https://github.com/o/r/actions/runs/` + strconv.Itoa(id) + `/job/1"}`
	}
	run := func(id int, status string) string {
		return strings.Replace(newestRun(id, "label.yml", prEvent, status), `"abc"`, `"`+pgHead+`"`, 1)
	}
	runs := func(newer string) recorded {
		r := newestRuns(run(1, "completed"), run(2, newer))
		r.args = []string{"api", "--paginate", "repos/o/r/actions/runs?head_sha=" + pgHead + "&per_page=100"}
		return r
	}
	unread := runs("completed")
	unread.result = failed(1, "HTTP 502\n")
	answer := pgAnswer("4990", `{"totalCount":2,"nodes":[`+node(1, "FAILURE")+","+node(2, "SUCCESS")+`]}`)
	for _, c := range []struct {
		name string
		runs recorded
		code int
		want string
	}{
		{"the newer run passed", runs("completed"), 0, "label (success)"},
		{"the newer run still goes", runs("in_progress"), headWaiting, "label (in_progress)"},
		{"the runs cannot be read", unread, headRed, "label (failure) https://github.com/o/r/actions/runs/1/job/1"},
	} {
		host := &scriptHost{t: t, answers: []recorded{{args: pgArgs, result: answered(answer)}, c.runs}}
		var out bytes.Buffer
		code := CIGate(Deps{Host: host, Stdout: &out}, []string{"poll", "o/r", "7", pgHead, "-", "-"})
		if code != c.code || !strings.HasSuffix(out.String(), "story/s\n"+c.want+"\n") {
			t.Errorf("%s: poll exited %d printing %q; want %d and %q", c.name, code, out.String(), c.code, c.want)
		}
	}
}
