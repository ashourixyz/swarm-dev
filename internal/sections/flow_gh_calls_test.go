package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// flowGHCallsTestAgents names b1 a builder and c1 a conductor.
const flowGHCallsTestAgents = "2026-10-01\tcode\tb1\tclaude\topus\thigh\ts1\n2026-10-01\tconduct\tc1\tclaude\topus\thigh\ts2\n"

// flowGHCallsTestTwice names b1 a builder, then a conductor.
const flowGHCallsTestTwice = "2026-10-01\tcode\tb1\tclaude\topus\thigh\ts1\n2026-10-01\tconduct\tb1\tclaude\topus\thigh\ts2\n"

// flowGHCallsTestLog is two hours' calls. The first line is past the 09-20 line, which ends the walk from
// the end; the agent all is no (all) row, and the config get spends no budget. The torn lines, one of them
// with a - for its time, neither count nor end the walk.
var flowGHCallsTestLog = "2026-10-01T10:30:00Z\tb1\t-\tpr list\tgraphql\t-\t0\n" +
	"2026-09-20T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n" +
	"2026-09-30T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n" +
	strings.Repeat("2026-10-01T10:05:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n", 6) +
	strings.Repeat("2026-10-01T10:06:00Z\tb1\tswarm.sh wait-pr\tapi graphql\tgraphql\t-\t0\n", 4) +
	strings.Repeat("2026-10-01T10:10:00Z\tc1\t-\tpr checks\tgraphql\twatch\t0\n", 4) +
	"2026-10-01T10:20:00Z\t-\tswarm.sh merge\tapi repos/o/r/pulls/:id/files\trest\tpaginate\t0\n" +
	"2026-10-01T10:25:00Z\tall\t-\trun list\trest\t-\t0\n" +
	"2026-10-01T10:26:00Z\tb1\t-\tconfig get\tnone\t-\t0\n" +
	"-\tb1\t-\tpr view\tgraphql\t-\t0\n" +
	"2026-10-01T10:27:00Z\tb1\t-\tpr vi\n" +
	strings.Repeat("2026-10-01T11:00:00Z\tc1\t-\tpr view\tgraphql\t-\t1\n", 8) +
	"garbage\n"

// flowGHCallsTestStop has a line on the stop day, two days before the window, which the walk from the end
// reads on past, and one from the day before, which ends it.
const flowGHCallsTestStop = "2026-10-01T09:00:00Z\tb1\t-\tpr list\tgraphql\t-\t0\n" +
	"2026-09-28T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n" +
	"2026-10-01T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n" +
	"2026-09-29T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n"

const (
	flowGHCallsTestRole = "hour\tapi\trole\truns\tmany\tshare\n"
	flowGHCallsTestSub  = "\nhour\tapi\tsubcommand\truns\tmany\tshare\n"
)

// flowGHCallsTestTables is what flowGHCallsTestLog prints under the heading.
const flowGHCallsTestTables = flowGHCallsTestRole + `2026-10-01 10:00	graphql	(all)	14	4	0.3%
2026-10-01 10:00	graphql	code	10	0	0.2%
2026-10-01 10:00	graphql	conduct	4	4	0.1%
2026-10-01 10:00	none	(all)	1	0	-
2026-10-01 10:00	none	code	1	0	-
2026-10-01 10:00	rest	(all)	2	1	<0.1%
2026-10-01 10:00	rest	-	1	1	<0.1%
2026-10-01 10:00	rest	all	1	0	<0.1%
2026-10-01 11:00	graphql	(all)	8	0	0.2%
2026-10-01 11:00	graphql	conduct	8	0	0.2%
` + flowGHCallsTestSub + `2026-10-01 10:00	graphql	(all)	14	4	0.3%
2026-10-01 10:00	graphql	pr view	6	0	0.1%
2026-10-01 10:00	graphql	api graphql via swarm.sh wait-pr	4	0	0.1%
2026-10-01 10:00	graphql	pr checks	4	4	0.1%
2026-10-01 10:00	none	(all)	1	0	-
2026-10-01 10:00	none	config get	1	0	-
2026-10-01 10:00	rest	(all)	2	1	<0.1%
2026-10-01 10:00	rest	api repos/o/r/pulls/:id/files via swarm.sh merge	1	1	<0.1%
2026-10-01 10:00	rest	run list	1	0	<0.1%
2026-10-01 11:00	graphql	(all)	8	0	0.2%
2026-10-01 11:00	graphql	pr view	8	0	0.2%
`

// If the section stops counting by role or by subcommand, putting each hour and budget's (all) row first,
// ordering by runs, counting the many-request runs, or printing a share under 0.1% as <0.1% and a free
// run's as -, this goes red. So it does if a torn line counts or ends the walk, the walk stops at the
// stop day or never stops, an agent keeps its first role, or a missing log or an empty window is not said.
func TestFlowGHCalls(t *testing.T) {
	saved := time.Local
	t.Cleanup(func() { time.Local = saved })
	time.Local = time.UTC
	for _, c := range []struct{ name, day, agents, log, want string }{
		{"both tables", "2026-10-01", flowGHCallsTestAgents, flowGHCallsTestLog, flowGHCallsHeading + "\n" + flowGHCallsTestTables},
		{"the stop day, and an agent named twice", "2026-10-01", flowGHCallsTestTwice, flowGHCallsTestStop, flowGHCallsHeading + "\n" +
			flowGHCallsTestRole + "2026-10-01 10:00\tgraphql\t(all)\t1\t0\t<0.1%\n2026-10-01 10:00\tgraphql\tconduct\t1\t0\t<0.1%\n" +
			flowGHCallsTestSub + "2026-10-01 10:00\tgraphql\t(all)\t1\t0\t<0.1%\n2026-10-01 10:00\tgraphql\tpr view\t1\t0\t<0.1%\n"},
		{"no log yet", "2026-10-01", "", "", "no gh calls logged: no /p/.swarm/gh-calls.tsv yet (bin/gh-shim writes it once swarm.sh or an agent it started runs gh)\n"},
		{"no line in the window", "2026-10-05", flowGHCallsTestAgents, flowGHCallsTestLog, "no gh calls logged in the window (2026-10-05 to 2026-10-05)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := fstest.MapFS{}
			for name, text := range map[string]string{"agents.tsv": c.agents, flowGHCallsLog: c.log} {
				if text != "" {
					files["p/.swarm/"+name] = &fstest.MapFile{Data: []byte(text)}
				}
			}
			args := make([]string, len(FlowKeys))
			args[0], args[1], args[3], args[4] = c.day, c.day, "/p/.swarm/agents.tsv", "/p/.swarm/events.tsv"
			var out, errOut bytes.Buffer
			code := flowGHCalls(Input{Name: flowGHCallsName, Args: args, Getenv: func(string) string { return "" },
				Store: eventsStore{fsys: files}, Stdout: &out, Stderr: &errOut})
			if code != 0 || out.String() != c.want || errOut.String() != "" {
				t.Errorf("exit %d, stderr %q, stdout\n%swant\n%s", code, errOut.String(), out.String(), c.want)
			}
		})
	}
}
