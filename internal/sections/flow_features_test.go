package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// flowFeaturesTestNow pins the clock to 2026-12-10T12:00:00Z, so the last 30 days start on 2026-11-10,
// in UTC and in UTC-7.
const flowFeaturesTestNow = "1796904000"

// flowFeaturesTestLog is `git log`'s answer in the features file's repo, /plugin, newest first: #7
// merged five days ago, #2 in 2020.
const flowFeaturesTestLog = "2026-12-05 New feature (#7)\n2026-12-05 A later fix\n2020-01-01 Old feature (#2)\n"

// flowFeaturesTestRepo answers the section's two git queries in /plugin: its log, and the day each epic
// left its board, board/. Any other call fails, as git does outside a repo.
type flowFeaturesTestRepo struct{ iface.Repo }

func (flowFeaturesTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	const gone = "log -1 --diff-filter=D --format=%cs HEAD -- board/epics/"
	answers := map[string]string{
		"log --format=%cs %s HEAD": flowFeaturesTestLog,
		gone + "old-gone-epic.md":  "2020-01-01\n",
		gone + "new-gone-epic.md":  "2026-12-05\n",
		gone + "no-such-epic.md":   "",
	}
	out, ok := answers[strings.Join(call.Args, " ")]
	if !ok || call.Dir != "/plugin" {
		return iface.GitResult{Code: 128, Stderr: "fatal: not a git repository\n"}, nil
	}
	return iface.GitResult{Stdout: out}, nil
}

// flowFeaturesTestRun is one run of the section: the features file's rows and the project's events.tsv,
// agents.tsv, findings.tsv and outcomes rows (each `<date>\t<slug>`), then what it is run with.
type flowFeaturesTestRun struct {
	features, events, agents, findings, builds []string
	since, until, list, goal                   string // defaults: flow's own, /plugin/docs/features.tsv, no goal
}

// run runs the section over r with stall_minutes 30, and gives its stdout and stderr. A section that
// fails, or writes a file (eventsStore backs no write), fails the test.
func (r flowFeaturesTestRun) run(t *testing.T) (string, string) {
	t.Helper()
	file := func(lines []string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(strings.Join(lines, "\n") + "\n")}
	}
	store := eventsStore{fsys: fstest.MapFS{
		"plugin/docs/features.tsv":          file(append([]string{"feature\tlanded\tmetric\tbaseline\tuses"}, r.features...)),
		"plugin/.claude/swarm/config":       file([]string{"board_dir = board"}),
		"plugin/board/epics/some-epic.md":   file([]string{"# Some epic"}),
		"p/.swarm/events.tsv":               file(r.events),
		"p/.swarm/agents.tsv":               file(r.agents),
		"p/.swarm/findings.tsv":             file(r.findings),
		"p/docs/epics/old-gone-epic.md":     file(nil), // the reported project's board is never read
		"p/docs/epics/no-such-epic.md":      file(nil),
		"plugin/docs/epics/no-such-epic.md": file(nil), // nor is a board the config does not name
	}}
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1] = or(r.since, flowFeaturesNoSince), or(r.until, flowFeaturesNoUntil)
	args[3], args[4], args[5] = "/p/.swarm/agents.tsv", "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv"
	args[6] = or(r.list, "/plugin/docs/features.tsv")
	env := map[string]string{envRows: strings.Join(append([]string{"date\tslug"}, r.builds...), "\n"),
		flowFeaturesEnvStall: "30", flowFeaturesEnvGoal: r.goal}
	var out, errOut bytes.Buffer
	code := flowFeatures(Input{Name: flowFeaturesName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Repo: flowFeaturesTestRepo{}, Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("the section exited %d; stdout %q, stderr %q", code, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

// flowFeaturesTestSetup pins the clock and sets the local zone, offset seconds east of UTC, for t.
func flowFeaturesTestSetup(t *testing.T, offset int) {
	t.Helper()
	t.Setenv("SWARM_DASH_NOW", flowFeaturesTestNow)
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex lead")
	saved := time.Local
	time.Local = time.FixedZone("test", offset)
	t.Cleanup(func() { time.Local = saved })
}

// Each feature's uses in the window, and delete? for one unused in the last 30 days or with no metric:
//   - a use is an ok event by its local day, a role or agent start, or a finding's reviewer, so the
//     interrupted tidy is none; an unlogged feature is judged on its metric alone;
//   - one landed in the last 30 days (a date, a #PR's oldest day, an epic that left the board then) or
//     whose epic is on the board is never stale, and one landed in 2020, or by an epic that was never
//     there, is;
//   - a landed value that is none of these warns once on stderr and is judged by its uses.
//
// The verdict reads the last 30 days whatever the window. If the section counts by the UTC day, the
// zone's row shows 1; with 60 days for the 30, edge shows 1 in UTC-7 too.
func TestFlowFeaturesVerdicts(t *testing.T) {
	const m = "\tflow: stacked\t0 (flow)\t"
	const old = "\t2020-01-01"
	base := flowFeaturesTestRun{
		features: []string{
			"used" + old + m + "event:story",
			"stale" + old + m + "event:drop",
			"unmeasured" + old + "\t\t0 (flow)\tevent:story",
			"read-only" + old + "\tflow: builds\t0 (flow)\tunlogged: read-only",
			"others" + old + "\tcost: total\t0 (cost)\trole:code agent:conduct-e reviewer:codex",
			"fresh\t2026-12-05" + m + "event:drop",
			"pending\tsome-epic" + m + "event:stacked",
			"refused" + old + m + "event:tidy",
			"old-pr\t#2" + m + "event:stacked",
			"new-pr\t#7" + m + "event:stacked",
			"old-gone\told-gone-epic" + m + "event:stacked",
			"new-gone\tnew-gone-epic" + m + "event:stacked",
			"never\tno-such-epic" + m + "event:stacked",
			"bad-date\t2026-02-30" + m + "event:stacked",
			"edge" + old + m + "event:edgecmd",
			"landed-31\t2026-11-09" + m + "event:stacked",
			"landed-30\t2026-11-10" + m + "event:stacked",
		},
		events: []string{
			"2026-12-10T10:00:00Z\tstory\ta\tw:1\tok", "2026-12-10T11:00:00Z\tstory\tb\tw:1\tok",
			"2020-01-01T10:00:00Z\tdrop\ta\tw:1\tok (gone)", "2026-12-10T12:00:00Z\ttidy\t-\tw:1\tinterrupted",
			// 03:00Z on the first of the 30 days is the day before in UTC-7.
			"2026-11-10T03:00:00Z\tedgecmd\t-\tw:1\tok",
		},
		agents:   []string{"2026-12-10\tcode\ta\tclaude\topus\thigh\t-", "2026-12-10\tconduct\tconduct-e\tclaude\topus\thigh\t-"},
		findings: []string{"2026-12-10\tnit\to/r#1\tt\tdeclined\tcodex"},
	}
	// table is the section's text with these uses of used, stale, unmeasured, others and edge, and edge's
	// verdict: no other cell moves with the window or the zone.
	table := func(used, stale, unmeasured, others, edge, edgeVerdict string) string {
		return strings.Join([]string{
			"feature\tuses\tmetric\tbaseline\tverdict",
			"used\t" + used + m, "stale\t" + stale + m + "delete?", "unmeasured\t" + unmeasured + "\t\t0 (flow)\tdelete?",
			"read-only\t-\tflow: builds\t0 (flow)\t", "others\t" + others + "\tcost: total\t0 (cost)\t",
			"fresh\t" + stale + m, "pending\t0" + m, "refused\t0" + m + "delete?", "old-pr\t0" + m + "delete?", "new-pr\t0" + m,
			"old-gone\t0" + m + "delete?", "new-gone\t0" + m, "never\t0" + m + "delete?", "bad-date\t0" + m + "delete?",
			"edge\t" + edge + m + edgeVerdict, "landed-31\t0" + m + "delete?", "landed-30\t0" + m,
		}, "\n") + "\n"
	}
	const warned = "swarm.sh flow: features: bad-date: landed '2026-02-30' is not a date, a #PR git log knows, or an epic; judged by its uses\n"
	for _, c := range []struct {
		name               string
		offset             int
		since, until, list string
		want, wantErr      string
	}{
		{name: "the last 30 days", want: table("2", "0", "2", "3", "1", ""), wantErr: warned},
		{name: "UTC-7", offset: -7 * 60 * 60, want: table("2", "0", "2", "3", "0", "delete?"), wantErr: warned},
		{name: "since 2020", since: "2020-01-01", want: table("2", "1", "2", "3", "1", ""), wantErr: warned},
		{name: "until 2020, since 2020", since: "2020-01-01", until: "2020-01-01", want: table("0", "1", "0", "0", "0", ""), wantErr: warned},
		{name: "the 30 days up to until", until: "2020-01-31", want: table("0", "1", "0", "0", "0", ""), wantErr: warned},
		{name: "31 days up to until", until: "2020-02-01", want: table("0", "0", "0", "0", "0", ""), wantErr: warned},
		{name: "no features file", list: "/none.tsv", want: "no feature list at /none.tsv\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			flowFeaturesTestSetup(t, c.offset)
			r := base
			r.since, r.until, r.list = c.since, c.until, c.list
			if out, errOut := r.run(t); out != c.want || errOut != c.wantErr {
				t.Errorf("stdout:\n%s\nwant:\n%s\nstderr %q, want %q", out, c.want, errOut, c.wantErr)
			}
		})
	}
}

// An effect: row shows what its feature did in place of a use count: effect:stall the stalls caught, the
// nudges sent and the nudged builds that moved within stall_minutes, effect:goal the builds that met their
// goal, off while goal is off. It is marked delete? when it is on, settled and did nothing, when it has no
// metric, or when it names no effect.
//   - a stall and the step-up it ran count once;
//   - a1's PR opened 10 minutes after its nudge, a3 ran codex-review in the same second on the next line,
//     and the PR of the story whose agent name is cut at 32 characters opened under its full slug: each
//     moved. a2's PR went green 40 minutes after, which is too late;
//   - a5 was nudged, restarted in a fresh session and nudged again: two builds, and only the second moved.
func TestFlowFeaturesEffects(t *testing.T) {
	const long = "a-story-slug-well-past-thirty-two-characters"
	builds := func(slugs ...string) []string {
		var rows []string
		for _, s := range slugs {
			rows = append(rows, "2026-12-10\t"+s)
		}
		return rows
	}
	event := func(at, command, target, outcome string) string {
		return "2026-12-10T" + at + "Z\t" + command + "\t" + target + "\tw:1\t" + outcome
	}
	features := []string{
		"stall\t2020-01-01\tm\t0\teffect:stall", "goal\t2020-01-01\tm\t0\teffect:goal", "fresh-stall\t2026-12-05\tm\t0\teffect:stall",
		"no-metric\t2020-01-01\t\t0\teffect:stall", "unknown\t2020-01-01\tm\t0\teffect:nosuch",
	}
	did := []string{
		event("07:00:00", "story", "a5", "ok"), event("07:00:00", "story", long, "ok"),
		event("08:00:00", "incident", "a4", "stalled: working 31 min with no commit ~~ slug=a4 bg=0 test=0 sign=0"),
		event("08:00:01", "escalate", "a4", "ok (stalled: opus -> fable) ~~ bg=0 test=0 sign=0"),
		event("09:00:00", "nudge", "a1", "ok"), event("09:10:00", "pr-opened", "a1", "ok ~~ url=https://github.com/o/r/pull/1"),
		event("09:00:00", "tell:nudge", "a2", "ok"), event("09:40:00", "first-green", "a2", "ok ~~ sha=abc"),
		event("09:00:00", "nudge", "a3", "ok"), event("09:00:00", "codex-review", "main", "ok ~~ slug=a3 codex=reviewed"),
		event("09:00:00", "nudge", "a5", "ok"), event("09:20:00", "restart", "a5", "ok (fresh on opus: no session to resume)"),
		event("09:22:00", "nudge", "a5", "ok"), event("09:25:00", "pr-opened", "a5", "ok"),
		event("09:00:00", "nudge", long[:32], "ok"), event("09:15:00", "pr-opened", long, "ok"),
		event("11:00:00", "close:met", "a1", "ok"), event("11:00:00", "close:bound", "a2", "ok"),
	}
	const caught = "1 stall caught, 6 nudges sent over 7 builds (14 and 86 per 100 builds); 4 of 6 nudged builds moved within 30 min"
	const none = "0 stalls caught, 0 nudges sent over 4 builds (0 and 0 per 100 builds); no build nudged"
	for _, c := range []struct {
		name, goal     string
		events, builds []string
		want           []string
	}{
		{"goal off", "off", did, builds("a1", "a2", "a3", "a4", "a5", "a5", long[:32]), []string{
			"stall\t" + caught + "\tm\t0\t", "goal\t-\tm\t0\toff", "fresh-stall\t" + caught + "\tm\t0\t",
			"no-metric\t" + caught + "\t\t0\tdelete?", "unknown\tno effect named 'nosuch'\tm\t0\tdelete?"}},
		{"goal on", "3", did, builds("a1", "a2", "a3", "a4", "a5", "a5", long[:32]), []string{
			"stall\t" + caught + "\tm\t0\t", "goal\t1 of 2 builds closed under a goal met it (1 bound, 0 impossible)\tm\t0\t",
			"fresh-stall\t" + caught + "\tm\t0\t", "no-metric\t" + caught + "\t\t0\tdelete?", "unknown\tno effect named 'nosuch'\tm\t0\tdelete?"}},
		{"on with no effect", "3", did[len(did)-1:], builds("a1", "a2", "a3", "a4"), []string{
			"stall\t" + none + "\tm\t0\tdelete?", "goal\t0 of 1 build closed under a goal met it (1 bound, 0 impossible)\tm\t0\tdelete?",
			"fresh-stall\t" + none + "\tm\t0\t", "no-metric\t" + none + "\t\t0\tdelete?", "unknown\tno effect named 'nosuch'\tm\t0\tdelete?"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			flowFeaturesTestSetup(t, 0)
			out, errOut := flowFeaturesTestRun{features: features, events: c.events, builds: c.builds, goal: c.goal}.run(t)
			if want := flowFeaturesHeader + "\n" + strings.Join(c.want, "\n") + "\n"; out != want || errOut != "" {
				t.Errorf("stdout:\n%s\nwant:\n%s\nstderr %q, want none", out, want, errOut)
			}
		})
	}
}
