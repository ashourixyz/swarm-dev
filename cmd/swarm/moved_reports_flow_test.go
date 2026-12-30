package main

// The cases tests/flow_test.sh held of flow's throughput and time_in_state sections, outcomes' ready
// wait and flow's own files. moved_reports_merge_ins_test.go, moved_reports_flaky_test.go and
// moved_reports_idle_test.go hold the rest.

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/report"
)

const movedReportsFlowURL = "https://github.com/o/r/pull"

// movedReportsFlowGh answers pr list with PRs #1 (a), #2 (e) and #4 and #3 (g), and pr view with each
// PR's createdAt.
const movedReportsFlowGh = `#!/bin/sh
U=` + movedReportsFlowURL + `
case "$1 $2 $3 $4" in
"pr list --head story/a") printf '%s/1\tOPEN\t\n' "$U" ;;
"pr list --head story/e") printf '%s/2\tOPEN\t\n' "$U" ;;
"pr list --head story/g") printf '%s/4\tOPEN\t\n%s/3\tCLOSED\t\n' "$U" "$U" ;;
"pr view $U/3 "*) echo 2026-10-01T14:10:00Z ;;
"pr view $U/4 "*) echo 2026-10-01T15:10:00Z ;;
"pr view "*) echo 2026-10-01T10:00:00Z ;;
esac
`

// movedReportsFlowSection is the lines of out's section name that are not blank.
func movedReportsFlowSection(out, name string) string {
	var got []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "## ") {
			in = l == "## "+name
		} else if in && l != "" {
			got = append(got, l)
		}
	}
	return strings.Join(got, "\n")
}

// movedReportsFlowBuild is an agents.tsv line: a builder of slug started on day, in session ("-" for no log).
func movedReportsFlowBuild(day, slug, session string) string {
	return day + "\tcode\t" + slug + "\tclaude\topus\thigh\t" + session + "\n"
}

// movedReportsFlowEvent is an events.tsv line: command on slug at the time at, with its outcome.
func movedReportsFlowEvent(at, command, slug, outcome string) string {
	return at + "\t" + command + "\t" + slug + "\tw:1\t" + outcome + "\n"
}

// movedReportsFlowLog writes session's log, of slug's worktree of the project root/proj, from its first
// entry to its last ("" for one entry alone), which names url.
func movedReportsFlowLog(t *testing.T, root, proj, session, slug, first, last, url string) {
	t.Helper()
	body := `{"cwd":"` + root + "/" + proj + "-wt/" + slug + `","timestamp":"` + first + `"}` + "\n"
	if last != "" {
		body += `{"timestamp":"` + last + `","message":{"content":"` + url + `"}}` + "\n"
	}
	tellWrite(t, root+"/projects/p/"+session+".jsonl", body)
}

// movedReportsFlowProject makes root's gh stub and the project root/repo, and gives its path. Epic e1 has
// a (10:00 to its close at 11:00), b (10:20 to its log's end at 12:00), which depends on a, and c and d,
// with no log or close. e2's e has a PR and findings but no review agent. e3's g was built twice: PR #3
// got no review before the retry's PR #4. e4's h is closed on 10-03, over i's build on 10-02.
func movedReportsFlowProject(t *testing.T, root string) string {
	t.Helper()
	p := root + "/repo"
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlowGh)
	// b's list is quoted with no space after the comma, as unblock also reads it.
	for _, s := range [][3]string{{"a", "e1", ""}, {"b", "e1", `"x",'a'`}, {"c", "e1", ""}, {"d", "e1", ""}, {"e", "e2", ""},
		{"g", "e3", ""}, {"h", "e4", ""}, {"i", "e4", ""}} {
		tellWrite(t, p+"/docs/stories/"+s[0]+".md", "---\nkind: code\nstatus: ready\nepic: "+s[1]+"\ndepends_on: ["+s[2]+"]\n---\n")
	}
	movedReportsGit(t, p, "init", "-q")
	var agents string
	for _, b := range []struct{ session, slug, day, first, last, pr string }{
		{"sa", "a", "2026-10-01", "10:00", "11:30", movedReportsFlowURL + "/1"}, {"sb", "b", "2026-10-01", "10:20", "12:00", ""},
		{"-", "c", "2026-10-01", "", "", ""}, {"-", "d", "2026-10-01", "", "", ""},
		{"se", "e", "2026-10-01", "13:00", "13:30", movedReportsFlowURL + "/2"},
		{"sg1", "g", "2026-10-01", "14:00", "14:30", movedReportsFlowURL + "/3"}, {"sg2", "g", "2026-10-01", "15:00", "15:30", movedReportsFlowURL + "/4"},
		{"sh", "h", "2026-10-01", "16:00", "16:30", ""}, {"si", "i", "2026-10-02", "12:00", "12:30", ""},
	} {
		agents += movedReportsFlowBuild(b.day, b.slug, b.session)
		if b.session != "-" {
			movedReportsFlowLog(t, root, "repo", b.session, b.slug, b.day+"T"+b.first+":00Z", b.day+"T"+b.last+":00Z", b.pr)
		}
	}
	tellWrite(t, p+"/.swarm/agents.tsv", agents+"2026-10-01\tconduct\tconduct-e1\tclaude\topus\thigh\t-\n")
	var events string
	for _, e := range [][3]string{{"2026-10-01T09:00:00Z", "stacked", "b"}, {"2026-10-01T09:30:00Z", "stacked", "c"},
		{"2026-10-01T10:20:00Z", "review-agent", "a"}, {"2026-10-01T10:50:00Z", "tell:findings", "e"},
		{"2026-10-01T11:00:00Z", "close:met", "a"}, {"2026-10-01T15:20:00Z", "review-agent", "g"},
		{"2026-10-01T15:30:00Z", "close", "g"}, {"2026-10-03T09:00:00Z", "stacked", "d"}, {"2026-10-03T09:00:00Z", "close", "h"}} {
		events += movedReportsFlowEvent(e[0], e[1], e[2], "ok")
	}
	tellWrite(t, p+"/.swarm/events.tsv", events)
	return p
}

// movedReportsFlowHead is the throughput section's header.
const movedReportsFlowHead = "epic\tbuilds\tbuilders_mean\tbuilders_max\tstories\tlongest_chain\tstories_per_chain\treview_wait_min\tproxy_review_wait_min\tstacked"

// flow's throughput over the fixture. If a build ran past its close or stopped before its log's end, the
// means change; if a close after --until ended no build, h misses i's day; if a retry's review counted
// for the first build's PR, or a proxy for a review, the waits change; if --since, --until or --epic let
// other rows in, its case fails. If the default run left the section out, the first case fails.
func TestMovedReportsFlowThroughput(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := movedReportsFlowProject(t, root)
	before, err := os.ReadFile(p + "/.swarm/events.tsv")
	tellMust(t, err)
	e2 := "\ne2\t1\t1.00\t1\t1\t1\t1.0\t\t50\t0"
	rows := func(args ...string) []string {
		_, out := movedReportsRun(t, p, movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=throughput"), append([]string{"flow"}, args...)...)
		return append(strings.Split(movedReportsFlowSection(out, "throughput"), "\n"), "", "", "", "", "", "")
	}
	code, whole := movedReportsRun(t, p, movedReportsEnv(t, root), "flow")
	if code != 0 || strings.Contains(whole, "\nerror: ") {
		t.Errorf("flow with every section: exit %d; want 0 and no error: line, in:\n%s", code, whole)
	}
	movedReportsIs(t, "per epic builders at once, stories per chain, review waits and stacked starts", movedReportsFlowSection(whole, "throughput"),
		movedReportsFlowHead+"\ne1\t4\t1.33\t2\t4\t2\t2.0\t20\t\t3"+e2+"\ne3\t2\t0.67\t1\t1\t1\t1.0\t10\t\t0\ne4\t2\t1.01\t2\t2\t1\t2.0\t\t\t0\nall\t9\t0.97\t2\t8\t2\t4.0\t15\t50\t3")
	until := rows("--until", "2026-10-02")
	movedReportsIs(t, "--until drops the events after its date", until[1], "e1\t4\t1.33\t2\t4\t2\t2.0\t20\t\t2")
	movedReportsIs(t, "a close after --until still ends its build, at the cutoff", until[4], "e4\t2\t1.02\t2\t2\t1\t2.0\t\t\t0")
	movedReportsIs(t, "--since keeps the builds and events from its date", strings.Join(rows("--since", "2026-10-02"), "\n"),
		movedReportsFlowHead+"\ne4\t1\t1.00\t1\t1\t1\t1.0\t\t\t0\nall\t1\t1.00\t1\t1\t1\t1.0\t\t\t1")
	movedReportsIs(t, "--epic prints that epic's row alone", strings.Join(rows("--epic", "e2"), "\n"), movedReportsFlowHead+e2)
	after, err := os.ReadFile(p + "/.swarm/events.tsv")
	tellMust(t, err)
	movedReportsIs(t, "flow adds no line to events.tsv", string(after), string(before))
	for _, gone := range []string{"decisions", "export"} {
		code, out := movedReportsRun(t, p, movedReportsEnv(t, root), gone)
		if code != exitUsage || !strings.Contains(out, "swarm.sh flow") {
			t.Errorf("%s: exit %d; want %d and the usage, in:\n%s", gone, code, exitUsage, out)
		}
	}
}

// movedReportsFlowReady is each story of epic e1 and its ready_wait_min in out, outcomes' table.
func movedReportsFlowReady(out string) string {
	var got []string
	at := map[string]int{}
	for i, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if i == 0 {
			for j, name := range f {
				at[name] = j
			}
		} else if len(f) > at["ready_wait_min"] && f[at["epic"]] == "e1" {
			got = append(got, f[at["slug"]]+" "+f[at["ready_wait_min"]])
		}
	}
	return strings.Join(got, "\n")
}

// How long a ready story waited, and what is no review start. If a wait ran from the wrong event, or went
// below 0 for a build before its unblock, outcomes' numbers change; if time_in_state counted a stepped-up
// story again by its rung, its median and p90 do; if a review-agent:next round were read as a start, a's
// review wait or review_loops' starts change.
func TestMovedReportsFlowReadyWait(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := movedReportsFlowProject(t, root)
	events, agents := p+"/.swarm/events.tsv", p+"/.swarm/agents.tsv"
	sections := func(names string) string {
		_, out := movedReportsRun(t, p, movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS="+names), "flow")
		return out
	}
	waits := func() string {
		var got []string
		for _, l := range strings.Split(movedReportsFlowSection(sections("time_in_state"), "time_in_state"), "\n") {
			if f := strings.Split(l, "\t"); len(f) > 5 && (f[0] == "epic" || f[0] == "e1" || f[0] == "all") {
				got = append(got, f[0]+"\t"+f[4]+"\t"+f[5])
			}
		}
		return strings.Join(got, "\n")
	}
	plain := sections("throughput review_loops")
	if !strings.Contains(plain, "## review_loops\n") {
		t.Fatalf("no review_loops section in:\n%s", plain)
	}
	base, err := os.ReadFile(events)
	tellMust(t, err)
	movedReportsAppend(t, events, movedReportsFlowEvent("2026-10-01T10:05:00Z", "review-agent:next", "a", "ok (round 2)")+
		movedReportsFlowEvent("2026-10-01T10:10:00Z", "review-agent:next", "a", "ok (round 3)"))
	movedReportsIs(t, "review-agent next rounds are no review starts", sections("throughput review_loops"), plain)

	tellWrite(t, events, string(base)+movedReportsFlowEvent("2026-10-01T09:52:00Z", "unblock", "a", "ok")+movedReportsFlowEvent("2026-10-01T10:30:00Z", "unblock", "b", "ok"))
	_, out := movedReportsRun(t, p, movedReportsEnv(t, root), "outcomes")
	movedReportsIs(t, "a story readied 8 minutes before its build waited 8, and one built before it was readied 0", movedReportsFlowReady(out), "a 8\nb 0\nc \nd ")
	want := "epic\tready_wait_median\tready_wait_p90\ne1\t4\t8\nall\t4\t8"
	movedReportsIs(t, "time_in_state gives each epic's median and p90 ready wait", waits(), want)
	movedReportsFlowLog(t, root, "repo", "sa2", "a", "2026-10-01T11:00:00Z", "2026-10-01T11:30:00Z", "")
	movedReportsAppend(t, agents, strings.Replace(movedReportsFlowBuild("2026-10-01", "a", "sa2"), "opus", "fable", 1))
	movedReportsAppend(t, events, movedReportsFlowEvent("2026-10-01T10:59:00Z", "escalate", "a", "ok (stalled: opus -> fable)"))
	movedReportsIs(t, "a stepped-up story counts once, by its first build", waits(), want)
}

// Local days and odd rows. If --until cut at the UTC day, j's build and event late on its local day would
// go; if a build whose date does not parse were kept, the counts grow; if the project's row and an epic
// named all shared a key, one of the two rows would go.
func TestMovedReportsFlowLocalDays(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	q := root + "/q"
	tellWrite(t, q+"/docs/stories/j.md", "---\nkind: code\nstatus: ready\nepic: all\n---\n")
	movedReportsGit(t, q, "init", "-q")
	movedReportsFlowLog(t, root, "q", "sj", "j", "2026-10-03T03:00:00Z", "2026-10-03T03:30:00Z", "")
	tellWrite(t, q+"/.swarm/agents.tsv", movedReportsFlowBuild("2026-10-02", "j", "sj")+movedReportsFlowBuild("2026-10-01x", "k", "-"))
	tellWrite(t, q+"/.swarm/events.tsv", movedReportsFlowEvent("2026-10-03T03:10:00Z", "stacked", "j", "ok"))
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlowGh)
	_, out := movedReportsRun(t, q, movedReportsEnv(t, root, "TZ=America/Los_Angeles", "SWARM_FLOW_SECTIONS=throughput"), "flow", "--until", "2026-10-02")
	row := "\nall\t1\t1.00\t1\t1\t1\t1.0\t\t\t1"
	movedReportsIs(t, "an epic named all keeps its row, and a build late on --until's local day counts", movedReportsFlowSection(out, "throughput"), movedReportsFlowHead+row+row)
}

// Which close ends which build. m's first build takes its own close, and its log-less retry starts there
// and takes the next, beside z. n's two log-less builds take a close each. p's log-less retries have no
// close after its first build: they must not start at 00:00 and take the stray one at 08:00. If a close
// ended two builds, or a retry started at its day's start, the builders at once change.
func TestMovedReportsFlowCloses(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	r := root + "/r"
	for slug, epic := range map[string]string{"m": "e6", "z": "e6", "n": "e7", "p": "e8"} {
		tellWrite(t, r+"/docs/stories/"+slug+".md", "---\nkind: code\nstatus: ready\nepic: "+epic+"\n---\n")
	}
	movedReportsGit(t, r, "init", "-q")
	for _, l := range [][3]string{{"m", "10:00", "11:50"}, {"z", "12:00", "15:30"}, {"p", "10:00", "11:00"}} {
		movedReportsFlowLog(t, root, "r", "s"+l[0], l[0], "2026-10-01T"+l[1]+":00Z", "2026-10-01T"+l[2]+":00Z", "")
	}
	var agents, events string
	for _, b := range [][2]string{{"m", "sm"}, {"m", "-"}, {"z", "sz"}, {"n", "-"}, {"n", "-"}, {"p", "sp"}, {"p", "-"}, {"p", "-"}} {
		agents += movedReportsFlowBuild("2026-10-01", b[0], b[1])
	}
	for _, e := range [][2]string{{"08:00", "p"}, {"12:00", "m"}, {"12:00", "n"}, {"15:30", "m"}, {"18:00", "n"}} {
		events += movedReportsFlowEvent("2026-10-01T"+e[0]+":00Z", "close", e[1], "ok")
	}
	tellWrite(t, r+"/.swarm/agents.tsv", agents)
	tellWrite(t, r+"/.swarm/events.tsv", events)
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlowGh)
	_, out := movedReportsRun(t, r, movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=throughput"), "flow")
	movedReportsIs(t, "each close goes to one build of its slug, and a log-less retry starts when the build before it ended", movedReportsFlowSection(out, "throughput"),
		movedReportsFlowHead+"\ne6\t3\t1.64\t2\t2\t1\t2.0\t\t\t0\ne7\t2\t1.00\t1\t1\t1\t1.0\t\t\t0\ne8\t3\t1.00\t1\t1\t1\t1.0\t\t\t0\nall\t8\t1.56\t3\t4\t1\t4.0\t\t\t0")
}

// flow keeps its gh state file under TMPDIR for the run alone. If it stayed after a clean run, or after
// one whose section fails, TMPDIR would hold it; if a failed section left the exit 0, the last case fails.
func TestMovedReportsFlowLeavesNoStateFile(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p, tmp := movedReportsFlowProject(t, root), root+"/flow-tmp"
	tellMust(t, os.Mkdir(tmp, 0o755))
	for names, want := range map[string]int{"throughput": 0, "fail_fixture throughput": 1} {
		code, out := movedReportsRun(t, p, movedReportsEnv(t, root, "TMPDIR="+tmp, "SWARM_FLOW_SECTIONS="+names), "flow")
		left, err := os.ReadDir(tmp)
		tellMust(t, err)
		if code != want || len(left) != 0 || !strings.Contains(out, "## throughput\n") {
			t.Errorf("flow with the sections %q: exit %d, %d files left in TMPDIR; want exit %d, none and the throughput section, in:\n%s", names, code, len(left), want, out)
		}
	}
}

// flow's no-agent table over a story no agent works on, still waiting, and one a woken lead ended, its close
// logged under its cut name. If flow handed the section no start commands, story kinds or name limit, one of
// the two would be missing or left open.
func TestMovedReportsFlowLeadQueue(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := root + "/p"
	long := "a-slug-longer-than-an-agent-name-may-be"
	for _, slug := range []string{"open", long} {
		tellWrite(t, p+"/docs/stories/"+slug+".md", "---\nkind: docs\nstatus: ready\n---\n")
	}
	movedReportsGit(t, p, "init", "-q")
	var events string
	for _, e := range [][3]string{{"10:00", "story", "open"}, {"10:00", "story", long}, {"11:00", "close", report.AgentName(long)}, {"11:20", "lead-woken", long}, {"12:00", "close", "open"}} {
		outcome := "ok"
		if e[1] == "lead-woken" {
			outcome = "ok (no-agent)"
		}
		events += movedReportsFlowEvent("2026-10-01T"+e[0]+":00Z", e[1], e[2], outcome)
	}
	events += movedReportsFlowEvent("2026-10-01T18:00:00Z", "no-agent", "open", "ok")
	tellWrite(t, p+"/.swarm/events.tsv", events)
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedReportsFlowGh)
	_, out := movedReportsRun(t, p, movedReportsEnv(t, root, "SWARM_FLOW_SECTIONS=lead_queue"), "flow", "--since", "2026-10-01", "--until", "2026-10-01")
	movedReportsIs(t, "the no-agent table counts both stories", movedReportsFlowSection(out, "lead_queue"),
		"day\titems\tmedian_min\tmax_min\topen\nno_agent_day\titems\tmedian_min\tmax_min\twoken_while_working\topen\n2026-10-01\t2\t370\t720\t0\tno-agent:open\n"+
			"items\tmedian_min\tp90_min\tmax_min\n-\t-\t-\t-")
}
