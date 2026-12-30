package sections

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// flowCostTestStore is eventsStore with Glob, which finds the session logs. Its other methods are nil,
// so a cost section that writes a file panics.
type flowCostTestStore struct{ eventsStore }

func (s flowCostTestStore) Glob(dir, pattern string) ([]string, error) {
	sub, err := fs.Sub(s.fsys, s.name(dir))
	if err != nil {
		return nil, err
	}
	paths, err := fs.Glob(sub, pattern)
	for i := range paths {
		paths[i] = dir + "/" + paths[i]
	}
	return paths, err
}

// Where the runs below keep the logs: the agents' sessions, the lead's own and close's copies.
const (
	flowCostTestLogs = "c/projects/p/"
	flowCostTestOwn  = "c/projects/-p/"
	flowCostTestKept = "p/.swarm/sessions/"
)

// What the section prints around its role rows, and in place of the per-rung table when no build
// stepped up.
const (
	flowCostTestHead = "| role | agents | model | input | cache write | cache read | output | est. $ |\n|---|---|---|---|---|---|---|---|\n"
	flowCostTestFoot = "\nList prices; on a subscription this is plan usage, not a bill. Codex agents are not priced.\n"
	flowCostTestNone = "\n### per rung\n\nnone\n"
)

// flowCostTestTurn is one line of a session log: message id on model with its input, cache write, cache
// read and output tokens, stamped at unless that is empty.
func flowCostTestTurn(at, id, model string, in, write, read, out int) string {
	if at != "" {
		at = `"timestamp":"` + at + `",`
	}
	return fmt.Sprintf(`{%s"message":{"id":%q,"model":"claude-%s-5","usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,`+
		`"cache_read_input_tokens":%d,"output_tokens":%d}}}`+"\n", at, id, model, in, write, read, out)
}

// flowCostTestOut is a log of one unstamped opus message with n million output tokens, $20 each.
func flowCostTestOut(id string, n int) string {
	return flowCostTestTurn("", id, "opus", 0, 0, 0, n*1000000)
}

// flowCostTestGzip is text as close's copy of a session log holds it.
func flowCostTestGzip(t *testing.T, text string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// flowCostTestIn is one run: its arguments ("" for no --since, --until, --epic or calling pane), the
// zone's hours east of UTC, agents.tsv's lines, the other files by path, and outcomes' rows.
type flowCostTestIn struct {
	since, until, epic, lead string
	east                     int
	agents                   []string
	files                    map[string]string
	rows                     []string
}

// flowCostTestRun is what the section prints for in.
func flowCostTestRun(t *testing.T, in flowCostTestIn) string {
	t.Helper()
	saved := time.Local
	t.Cleanup(func() { time.Local = saved })
	time.Local = time.FixedZone("test", in.east*60*60)
	fsys := fstest.MapFS{"p/.swarm/agents.tsv": &fstest.MapFile{Data: []byte(strings.Join(in.agents, "\n") + "\n")}}
	for path, text := range in.files {
		fsys[path] = &fstest.MapFile{Data: []byte(text)}
	}
	args := []string{"0000-00-00", "9999-12-30", in.epic, "/p/.swarm/agents.tsv", "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv", "",
		"code code-sonnet escalate", "/c/projects", "/p/.swarm/sessions", in.lead, "/c/projects/-p"}
	if in.since != "" {
		args[0] = in.since
	}
	if in.until != "" {
		args[1] = in.until
	}
	env := map[string]string{envRows: strings.Join(in.rows, "\n")}
	var out, errOut bytes.Buffer
	code := flowCost(Input{Name: flowCostName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: flowCostTestStore{eventsStore{fsys: fsys}}, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q; want exit 0 and no stderr", code, errOut.String())
	}
	return out.String()
}

// flowCostTestWant fails when got is not want.
func flowCostTestWant(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the section printed:\n%s\nwant:\n%s", got, want)
	}
}

// flowCostTestAgents is a builder with a message logged twice, a surveyor who only read the cache, a
// codex agent with no session, and a builder from before 2026-09-15.
var flowCostTestAgents = []string{
	"2026-09-29\tcode\tstory-a\tclaude\topus\thigh\ts-code",
	"2026-09-29\tsurvey\tsurvey-lands\tclaude\tsonnet\thigh\ts-survey",
	"2026-09-29\tcodex\tcodex\tcodex\tdefault\thigh\t-",
	"2026-09-01\tcode\tstory-old\tclaude\topus\thigh\ts-old",
}

// flowCostTestLive is flowCostTestAgents' session logs.
func flowCostTestLive() map[string]string {
	code := flowCostTestTurn("", "m1", "opus", 1000000, 0, 0, 1000000)
	return map[string]string{
		flowCostTestLogs + "s-code.jsonl":   code + code,
		flowCostTestLogs + "s-survey.jsonl": flowCostTestTurn("", "m2", "sonnet", 0, 0, 10000000, 0),
		flowCostTestLogs + "s-old.jsonl":    flowCostTestTurn("", "m3", "opus", 5000000, 0, 0, 0),
	}
}

// flowCostTestSince is the role rows of flowCostTestAgents since 2026-09-15.
const flowCostTestSince = "| code | 1 | claude-opus-5 | 1.0M | 0k | 0k | 1.0M | 24.00 |\n" +
	"| survey | 1 | claude-sonnet-5 | 0k | 0k | 10.0M | 0k | 2.00 |\n" +
	"| codex | 1 (1 not in the logs) | - | 0k | 0k | 0k | 0k | 0.00 |\n" +
	"| **total** | 3 | | 1.0M | 0k | 10.0M | 1.0M | 26.00 |\n"

// If a message logged twice counts twice, a cache read is not priced, a codex agent is priced or left
// out, an agent outside --since or --until counts, --epic changes a number or says nothing, or the
// split critic shares the critic's row or takes a builder of that name with it, this goes red.
func TestFlowCostRoles(t *testing.T) {
	split := []string{
		"2026-09-29\tcritic\tsplit-critic\tclaude\topus\thigh\ts-split",
		"2026-09-29\tcritic\tcritic\tclaude\topus\thigh\ts-critic",
		"2026-09-29\tcode\tsplit-critic\tclaude\topus\thigh\ts-builder",
	}
	splitLogs := map[string]string{
		flowCostTestLogs + "s-split.jsonl":   flowCostTestOut("m9", 1),
		flowCostTestLogs + "s-critic.jsonl":  flowCostTestOut("m10", 2),
		flowCostTestLogs + "s-builder.jsonl": flowCostTestOut("m11", 4),
	}
	for _, c := range []struct {
		name string
		in   flowCostTestIn
		want string
	}{
		{"since", flowCostTestIn{since: "2026-09-15", agents: flowCostTestAgents, files: flowCostTestLive()},
			flowCostTestSince + flowCostTestFoot},
		{"until", flowCostTestIn{until: "2026-09-28", agents: flowCostTestAgents, files: flowCostTestLive()},
			"| code | 1 | claude-opus-5 | 5.0M | 0k | 0k | 0k | 20.00 |\n| **total** | 1 | | 5.0M | 0k | 0k | 0k | 20.00 |\n" + flowCostTestFoot},
		{"epic", flowCostTestIn{since: "2026-09-15", epic: "e1", agents: flowCostTestAgents, files: flowCostTestLive()},
			flowCostTestSince + flowCostTestFoot + "Every agent in the window, not only epic e1's.\n"},
		{"no log of a claude agent", flowCostTestIn{agents: flowCostTestAgents[:1]},
			"| code | 1 (1 not in the logs) | - | 0k | 0k | 0k | 0k | 0.00 |\n| **total** | 1 | | 0k | 0k | 0k | 0k | 0.00 |\n" + flowCostTestFoot},
		{"split critic", flowCostTestIn{agents: split, files: splitLogs},
			"| code | 1 | claude-opus-5 | 0k | 0k | 0k | 4.0M | 80.00 |\n| critic | 1 | claude-opus-5 | 0k | 0k | 0k | 2.0M | 40.00 |\n" +
				"| split-critic | 1 | claude-opus-5 | 0k | 0k | 0k | 1.0M | 20.00 |\n| **total** | 3 | | 0k | 0k | 0k | 7.0M | 140.00 |\n" + flowCostTestFoot},
	} {
		t.Run(c.name, func(t *testing.T) {
			flowCostTestWant(t, flowCostTestRun(t, c.in), flowCostTestHead+c.want+flowCostTestNone)
		})
	}
}

// If close's copies are not read once the live logs are gone, or are read beside a live log, this goes
// red. s-code's copy holds another message than its live log, so reading both would add it.
func TestFlowCostArchive(t *testing.T) {
	kept := map[string]string{}
	for path, text := range flowCostTestLive() {
		session := strings.TrimSuffix(strings.TrimPrefix(path, flowCostTestLogs), ".jsonl")
		kept[flowCostTestKept+"2026-09-30-x-"+session+".jsonl.gz"] = flowCostTestGzip(t, text)
	}
	in := flowCostTestIn{since: "2026-09-15", agents: flowCostTestAgents, files: kept}
	t.Run("copies alone", func(t *testing.T) {
		flowCostTestWant(t, flowCostTestRun(t, in), flowCostTestHead+flowCostTestSince+flowCostTestFoot+flowCostTestNone)
	})
	t.Run("a live log beside its copy", func(t *testing.T) {
		kept[flowCostTestLogs+"s-code.jsonl"] = flowCostTestOut("m4", 1)
		want := "| code | 1 | claude-opus-5 | 0k | 0k | 0k | 1.0M | 20.00 |\n| survey | 1 | claude-sonnet-5 | 0k | 0k | 10.0M | 0k | 2.00 |\n" +
			"| codex | 1 (1 not in the logs) | - | 0k | 0k | 0k | 0k | 0.00 |\n| **total** | 3 | | 0k | 0k | 10.0M | 1.0M | 22.00 |\n"
		flowCostTestWant(t, flowCostTestRun(t, in), flowCostTestHead+want+flowCostTestFoot+flowCostTestNone)
	})
}

// The lead's own sessions: s-code, which agents.tsv names; s-lead, whose first line has no time and whose
// first time is 10:00 UTC on 2026-09-20; s-late, from 23:30 UTC that day; and s-none, with no time at all.
// If one agents.tsv names counts as the lead's too, a session's day is not its first timestamp's local
// one, one with no time counts under --since or never, or the calling pane's session counts twice, or
// outside its window, this goes red. The pane's session s-code is a conductor's own.
func TestFlowCostLead(t *testing.T) {
	const day = "2026-09-20T"
	turn := func(at, id string) string { return flowCostTestTurn(at, id, "opus", 0, 0, 0, 1000000) }
	files := map[string]string{
		flowCostTestOwn + "s-code.jsonl": turn(day+"09:00:00.000Z", "m6"),
		flowCostTestOwn + "s-lead.jsonl": `{"type":"summary"}` + "\n" + turn(day+"10:00:00.000Z", "m5"),
		flowCostTestOwn + "s-late.jsonl": turn(day+"23:30:00.000Z", "m7"),
		flowCostTestOwn + "s-none.jsonl": turn("", "m8"),
	}
	row := func(role string, n int) string {
		return fmt.Sprintf("| %s | %d | claude-opus-5 | 0k | 0k | 0k | %d.0M | %d.00 |\n", role, n, n, 20*n)
	}
	code := row("code", 1)
	for _, c := range []struct {
		name string
		in   flowCostTestIn
		rows string
		n    int
	}{
		{"since the 15th, all but the one with no time", flowCostTestIn{since: "2026-09-15"}, row("lead", 2) + code, 3},
		{"since the 21st, in UTC", flowCostTestIn{since: "2026-09-21"}, code, 1},
		{"since the 21st, in Paris", flowCostTestIn{since: "2026-09-21", east: 2}, code + row("lead", 1), 2},
		{"no since, so the one with no time too", flowCostTestIn{until: "2026-12-31"}, row("lead", 3) + code, 4},
		{"called in a pane agents.tsv names", flowCostTestIn{since: "2026-09-15", lead: "s-code"}, row("lead", 2) + code, 3},
		{"called in the lead's pane", flowCostTestIn{since: "2026-09-15", lead: "s-lead"}, row("lead", 2) + code, 3},
		{"called in the lead's pane, before the window", flowCostTestIn{since: "2026-09-21", lead: "s-lead"}, code, 1},
		{"called in a pane with no time in its log", flowCostTestIn{since: "2026-09-21", lead: "s-none"}, code, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.in.agents, c.in.files = flowCostTestAgents[:1], files
			total := fmt.Sprintf("| **total** | %d | | 0k | 0k | 0k | %d.0M | %d.00 |\n", c.n, c.n, 20*c.n)
			flowCostTestWant(t, flowCostTestRun(t, c.in), flowCostTestHead+c.rows+total+flowCostTestFoot+flowCostTestNone)
		})
	}
}

// The per-rung block. s-a steps up and merges, s-b is held for the lead, and s-c never steps up. s-d's
// fable rung has no log, and s-d closes unmerged. s-e steps up in two attempts: the first fails, and the
// second, on the 2nd, is open. s-f has no row and no builder line yet, and s-old's step-up is before the
// window. If a rung's tokens or dollars, the '-' of one with no log, an ending or a share changes, a
// story's attempts stop adding up, or --until lets in a step-up, a build or a session after it, this goes
// red.
func TestFlowCostPerRung(t *testing.T) {
	build := func(day, role, slug, model, session string) string {
		return strings.Join([]string{day, role, slug, "claude", model, "high", session}, "\t")
	}
	event := func(at, command, slug, outcome string) string {
		return strings.Join([]string{at, command, slug, "-", outcome}, "\t") + "\n"
	}
	const first, second = "2026-10-01", "2026-10-02"
	in := flowCostTestIn{since: "2026-09-15",
		agents: []string{
			build(first, "code-sonnet", "s-a", "sonnet", "r1"), build(first, "code", "s-a", "opus", "r2"),
			build(first, "code", "s-b", "opus", "r3"), build(first, "escalate", "s-b", "fable", "r4"),
			build(first, "code-sonnet", "s-c", "sonnet", "r5"),
			build(first, "code", "s-d", "opus", "r6"), build(first, "escalate", "s-d", "fable", "r7"),
			build(first, "code", "s-e", "opus", "r8"), build(first, "escalate", "s-e", "fable", "r9"),
			build(second, "code", "s-e", "opus", "r10"), build(second, "escalate", "s-e", "fable", "r11"),
		},
		files: map[string]string{"p/.swarm/events.tsv": event("2026-09-01T10:00:00Z", "escalate", "s-old", "ok (no-pr: sonnet -> opus)") +
			event(first+"T08:00:00Z", "escalate", "s-a", "ok (findings-3: sonnet -> opus)") +
			event(first+"T08:30:00Z", "escalate", "s-b", "ok (stalled: opus -> fable)") +
			event(first+"T09:30:00Z", "escalate", "s-d", "ok (ci-red-2: opus -> fable)") +
			event(first+"T10:00:00Z", "escalate", "s-e", "ok (findings-3: opus -> fable)") +
			event(first+"T11:00:00Z", "escalate", "s-f", "ok (no-pr: opus -> fable)") +
			event(first+"T12:00:00Z", "held", "s-b", "ok (top-rung: findings round 2 on fable)") +
			event(second+"T13:00:00Z", "escalate", "s-e", "ok (findings-3: opus -> fable)")},
		rows: []string{"date\tslug\tmodel\tattempts\tpr_state\tstory_merged\tcloses\tclose_cause",
			first + "\ts-a\tsonnet\t1\tMERGED\ttrue\t1\tstep-up:findings-3", first + "\ts-a\topus\t1\tMERGED\ttrue\t0\t",
			first + "\ts-b\topus\t1\tOPEN\tfalse\t1\tstep-up:stalled", first + "\ts-b\tfable\t1\tOPEN\tfalse\t0\t",
			first + "\ts-c\tsonnet\t1\tOPEN\tfalse\t0\t",
			first + "\ts-d\topus\t1\tCLOSED\tfalse\t1\tstep-up:ci-red-2", first + "\ts-d\tfable\t1\tCLOSED\tfalse\t1\t",
			first + "\ts-e\topus\t1\tOPEN\tfalse\t1\tstep-up:findings-3", first + "\ts-e\tfable\t1\tOPEN\tfalse\t1\t",
			second + "\ts-e\topus\t2\tOPEN\tfalse\t1\tstep-up:findings-3", second + "\ts-e\tfable\t2\tOPEN\tfalse\t0\t"},
	}
	for session, v := range map[string]struct {
		model string
		out   int
	}{"r1": {"sonnet", 1000000}, "r2": {"opus", 1000000}, "r3": {"opus", 2000000}, "r4": {"fable", 1000000},
		"r5": {"sonnet", 500000}, "r6": {"opus", 1000000}, "r8": {"opus", 400000}, "r10": {"opus", 1000000}} {
		in.files[flowCostTestLogs+session+".jsonl"] = flowCostTestTurn("", "m-"+session, v.model, 0, 0, 0, v.out)
	}
	const head = "### per rung\n\n| story | trigger | step-up | tokens per rung | outcome |\n|---|---|---|---|---|\n" +
		"| s-a | findings-3 | sonnet -> opus | sonnet 1.0M $10.00, opus 1.0M $20.00 | merged |\n" +
		"| s-b | stalled | opus -> fable | opus 2.0M $40.00, fable 1.0M $20.00 | lead |\n" +
		"| s-d | ci-red-2 | opus -> fable | opus 1.0M $20.00, fable - | failed |\n"
	const pending = "| s-f | no-pr | opus -> fable | - | open |\n"
	const reach = "\n| rung | builds | share |\n|---|---|---|\n"
	for _, c := range []struct{ name, until, want string }{
		{"the whole window", "", head + "| s-e | findings-3 | opus -> fable | opus 1.4M $28.00, fable - | failed |\n" + pending +
			"| s-e | findings-3 | opus -> fable | opus 1.4M $28.00, fable - | open |\n" +
			reach + "| sonnet | 2 | 33% |\n| opus | 5 | 83% |\n| fable | 4 | 67% |\n"},
		{"until the 1st", first, head + "| s-e | findings-3 | opus -> fable | opus 400k $8.00, fable - | failed |\n" + pending +
			reach + "| sonnet | 2 | 40% |\n| opus | 4 | 80% |\n| fable | 3 | 60% |\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in.until = c.until
			out := flowCostTestRun(t, in)
			_, rungs, _ := strings.Cut(out, flowCostTestFoot+"\n")
			flowCostTestWant(t, rungs, c.want)
		})
	}
}
