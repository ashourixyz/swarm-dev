package main

// The tests of a review agent's start, its rounds and its hand-off that were bash until this file. Each
// starts review-s through the real command, in movedAgentsRig's project with movedMergeGatesFix's gh, and
// then runs what the written brief says to run, from the review agent's own pane. The rules behind each
// step have their own tests in internal/reviewagent, internal/review and internal/brief.

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const movedReviewAgentURL = movedMergeGatesURL

// movedReviewAgentSkip is the sentence that passes a codex skip on, which a risk: high story's brief leaves out.
const movedReviewAgentSkip = "A `codex skipped: <why>` line passes this gate too, though no codex reviewed the diff"

// movedReviewAgentRig is movedAgentsRig whose origin GitHub knows as o/r, with story s's PR 7 at the
// worktree's head, answered by hub's gh.
type movedReviewAgentRig struct {
	*movedAgentsRig
	hub  *movedMergeGatesFix
	call string // the brief's swarm.sh call, the project named in front
}

// movedReviewAgentNew makes the project under config, with lines added to story s of epic e.
func movedReviewAgentNew(t *testing.T, bin, config string, lines ...string) *movedReviewAgentRig {
	t.Helper()
	r := &movedReviewAgentRig{movedAgentsRig: movedAgentsNew(t, bin, config, "sonnet"), hub: movedMergeGatesNew(t)}
	r.call = "SWARM_PROJECT=" + r.proj + " " + watchTestSwarm(t) + " "
	r.sh(`story s "kind: code" "epic: e" ` + strings.Join(lines, " ") + `
mkdir -p "$P/docs/epics" "$R/o" "$R/hub" "$R/else"; printf -- '---\nstatus: active\n---\n' > "$P/docs/epics/e.md"
g clone -q --bare "$R/origin.git" "$R/o/r.git"; g -C "$P" remote set-url origin "$R/o/r.git"; g clone -q "$R/o/r.git" "$R/r"`)
	gh, err := os.ReadFile(r.hub.bin + "/gh")
	tellMust(t, err)
	writeExecutable(t, r.root+"/hub/gh", string(gh))
	r.env = append(r.env, "PATH="+r.root+"/hub:"+bin+":"+os.Getenv("PATH"), mergePollVar+"=0", mergeReadWaitVar+"=0", mergeGraceVar+"=0", mergeCISecondsVar+"=60")
	r.pushed()
	return r
}

// pushed makes the worktree's head PR 7's, green, and gives it.
func (r *movedReviewAgentRig) pushed() string {
	r.t.Helper()
	head := r.sh(`g -C "$W" push -q -f origin HEAD:refs/pull/7/head HEAD:refs/heads/story/s; git -C "$W" rev-parse HEAD`)
	r.hub.set("head", head, head+".checks", movedMergeGatesGreen, "workflows."+head, "[]")
	return head
}

// commit puts a commit of the builder's in the worktree and pushes it.
func (r *movedReviewAgentRig) commit() string {
	r.t.Helper()
	r.sh(`g -C "$W" commit -q --allow-empty -m fix`)
	return r.pushed()
}

// start runs review-agent s and gives what it printed and the brief it wrote.
func (r *movedReviewAgentRig) start() (out, brief string) {
	r.t.Helper()
	code, out := r.run(nil, "review-agent", "s", movedReviewAgentURL)
	if code != 0 {
		r.t.Fatalf("review-agent s: exit %d:\n%s", code, out)
	}
	brief = r.read("proj/.swarm/briefs/review-s.md")
	return out, brief
}

// row is review-s's agents.tsv line, its session last.
func (r *movedReviewAgentRig) row() []string {
	for line := range strings.Lines(r.read("proj/.swarm/agents.tsv")) {
		if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) > 6 && f[2] == "review-s" {
			return f
		}
	}
	r.t.Fatal("agents.tsv has no review-s")
	return nil
}

// pane runs command with sh as review-s does: from its pane w:11, in s's worktree, with no project in the
// environment, so the brief's own SWARM_PROJECT= is what names it. Every process it started has ended.
func (r *movedReviewAgentRig) pane(dir, command string) (int, string) {
	r.t.Helper()
	held, hold, err := os.Pipe()
	tellMust(r.t, err)
	defer func() { _ = held.Close() }()
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.ExtraFiles = dir, []*os.File{hold}
	cmd.Env = append(slices.DeleteFunc(slices.Clone(r.env), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM_PROJECT=") || strings.HasPrefix(kv, "PWD=")
	}), "HERDR_PANE_ID=w:11", "SWARM_AGENT=review-s")
	out, err := cmd.CombinedOutput()
	_ = hold.Close()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		r.t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(time.Minute))
	if _, err := io.Copy(io.Discard, held); err != nil {
		r.t.Errorf("a process %q started still runs a minute after it ended: %v", command, err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// step runs the one backquoted command of text that starts with the brief's swarm.sh call and form, each
// old text in fill, in turn, replaced by the next one, and fails the test unless it exits 0.
func (r *movedReviewAgentRig) step(text, form string, fill ...string) string {
	r.t.Helper()
	command := r.command(text, form, fill...)
	code, out := r.pane(r.wt, command)
	if code != 0 {
		r.t.Fatalf("%s: exit %d:\n%s", command, code, out)
	}
	return out
}

// command is step's command.
func (r *movedReviewAgentRig) command(text, form string, fill ...string) string {
	r.t.Helper()
	var got []string
	for _, m := range regexp.MustCompile("`[^`]+`").FindAllString(strings.Join(strings.Fields(text), " "), -1) {
		if m = strings.Trim(m, "`"); strings.HasPrefix(m, r.call+form) && !slices.Contains(got, m) {
			got = append(got, m)
		}
	}
	if len(got) != 1 {
		r.t.Fatalf("the text has the commands %q that start %q, want one", got, r.call+form)
	}
	return strings.NewReplacer(fill...).Replace(got[0])
}

// passFile writes s's review file as a pass of head.
func (r *movedReviewAgentRig) passFile(head string) {
	r.write("proj/.swarm/reviews/s.md", "head: "+head+"\n## Findings\nnone\n## Handled by the review agent\nnone\n")
}

// reviews is every file under .swarm/reviews with its text.
func (r *movedReviewAgentRig) reviews() string {
	return r.sh(`cd "$P/.swarm/reviews" && grep -r "" . | sort`)
}

// head is the head .swarm/reviews/s.head records.
func (r *movedReviewAgentRig) head() string {
	return strings.TrimSpace(r.read("proj/.swarm/reviews/s.head"))
}

// state is s's board-state file, where a command puts its status.
func (r *movedReviewAgentRig) state() string { return r.read("proj/.swarm/board-state/stories/s") }

// If a start opened its tab elsewhere, ran on another model, left out the agents.tsv row, the round on
// its event or the head for watch and next, kept an old findings file a wait would end on, or wrote a
// swarm.sh call that names no project, this goes red.
func TestMovedReviewAgentStart(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "")
	head := r.pushed()
	r.write("proj/.swarm/reviews/s.md", "head: STALE\n")
	out, brief := r.start()
	r.says(out, "review-s w:11 claude:opus:high")
	r.says(r.read("herdr.log"), "tab create --workspace w --cwd "+r.wt+" --label e", "agent start review-s ")
	row := r.row()
	r.is("review-s's agents.tsv row", strings.Join([]string{row[1], row[3], row[4], row[5]}, " "), "review claude opus high")
	r.is("the head it reviews", r.head(), head)
	r.is("the findings file of an earlier head", r.read("proj/.swarm/reviews/s.md")+r.read("proj/.swarm/reviews/s.md.prev"), "")
	line := regexp.MustCompile(`\treview-agent\ts\t[^\t]*\tok ~~ (.*)`).FindStringSubmatch(r.read("proj/.swarm/events.tsv"))
	if line == nil || !slices.Contains(strings.Fields(line[1]), "round=1") {
		t.Errorf("review-agent's events line is %q, want ok with round=1", line)
	}
	r.says(brief, "Review "+movedReviewAgentURL+", the PR of story s, at its head "+head)
	// finding_rule names two commands as where a finding came from, which are no calls.
	bare := regexp.MustCompile(`\S*swarm\.sh \S+`).FindAllString(strings.ReplaceAll(brief, r.call, ""), -1)
	slices.Sort(bare)
	r.is("the swarm.sh mentions that name no project", strings.Join(slices.Compact(bare), " "), "`swarm.sh codex-review` `swarm.sh findings`")
}

// If the start stopped reading the log for the round or the stack, the story for its risk, or the config
// for the ladder, the brief would review another round, call a parent's code a finding, pass an unread
// risky diff on, or say nothing of a stepped-up build: red here.
func TestMovedReviewAgentBriefReads(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const stacked, ladder, round = "This story is stacked on p", "it also prints `stepped up: s`", "This is review round "
	const hold = "stopped: no reviewer read the diff of a risk: high story"
	for _, c := range []struct {
		name, config, line, events string
		want                       []string
	}{
		{name: "plain", want: []string{round + "1 ", movedReviewAgentSkip, "!" + hold, "!This story is stacked", "!" + ladder}},
		{name: "stacked", events: "2026-10-16T10:00:00Z\tstacked\ts\t-\tok (on p)\n2026-10-16T10:01:00Z\tstory\ts\t-\tok\n", want: []string{round + "1 ", stacked}},
		{name: "after findings", events: "2026-10-16T09:00:00Z\ttell:findings\ts\t-\tok\n2026-10-16T10:00:00Z\tstory\ts\t-\tok\n2026-10-16T10:30:00Z\ttell:findings\ts\t-\tok\n",
			want: []string{round + "2 "}},
		{name: "risk: high", line: "'risk: high'", want: []string{round + "1 ", hold, "!" + movedReviewAgentSkip}},
		{name: "a ladder", config: movedAgentsLadder, want: []string{round + "1 ", ladder}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedReviewAgentNew(t, bin, c.config, c.line)
			r.write("proj/.swarm/events.tsv", c.events)
			_, brief := r.start()
			r.says(strings.Join(strings.Fields(brief), " "), c.want...)
		})
	}
}

// --recheck reads CI as wait-pr does: a head whose one check is green, with no run of a workflow every
// pull_request starts, has not finished. If its CI read lost the PR's base, number or file count, it
// would pass that head: red here. With the run there it passes.
func TestMovedReviewAgentRecheckWaitsForEachWorkflow(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "")
	r.sh(`printf 'one\ntwo\n' > "$W/doc.md"; g -C "$W" add doc.md; g -C "$W" commit -qm doc`)
	old := r.pushed()
	r.start()
	r.write("proj/.swarm/reviews/s.round.md", "head: "+old+"\n## Findings\n- codex: doc.md:2 misstates it\n")
	r.sh(`printf 'one\n2\n' > "$W/doc.md"; g -C "$W" commit -qam fix`)
	head := r.pushed()
	r.hub.set("files", `[{"filename":"doc.md","status":"modified"}]`, "workflows."+head, movedMergeGatesListing("pr"),
		"wf.pr.yml", "name: pr\non: pull_request\n", head+".runs", `{"total_count":0,"workflow_runs":[]}`)
	recheck, was := r.call+"review-agent --recheck s "+movedReviewAgentURL+" "+old+" doc.md:2", r.reviews()
	code, out := r.pane(r.wt, recheck)
	if want := "CI on " + head[:7] + " has not finished: .github/workflows/pr.yml"; code != 1 || !strings.Contains(out, want) {
		t.Errorf("--recheck with no run of pr.yml: exit %d, want 1 and %q:\n%s", code, want, out)
	}
	r.is(".swarm/reviews after the refusal", r.reviews(), was)
	r.hub.set(head+".runs", movedMergeGatesRun("pr", "pull_request", head, "completed", `"success"`))
	if code, out = r.pane(r.wt, recheck); code != 0 || r.head() != head {
		t.Errorf("--recheck with pr.yml's run green: exit %d, s.head %s, want 0 and %s:\n%s", code, r.head(), head, out)
	}
}

// A findings round and the hand-off, each step the brief's own command from the review pane. If the
// brief's tell, its wait for the fix, --next, review or merge stops doing its step, or the merge loses
// the head it is pinned to, this goes red.
func TestMovedReviewAgentRound(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "merge = agent\n")
	h1 := r.pushed()
	_, brief := r.start()
	r.write("claude.json", `[{"sessionId":"sess-s","status":"idle"},{"sessionId":"`+r.row()[6]+`","status":"idle"}]`)

	r.write("proj/.swarm/reviews/s.round.md", "head: "+h1+"\n## Findings\n- codex: work.txt:1 FIX-ME\n")
	r.step(brief, "tell s findings ")
	r.is("the tell's outcome", r.events("tell:findings", "s"), "ok")
	r.says(r.read("herdr.log"), "FIX-ME")

	h2 := r.commit()
	fixed := r.command(brief[strings.Index(brief, "Once the findings are"):], "wait --stall --past ", "<HEAD before the tell>", h1)
	if code, out := r.pane(r.wt, fixed+" 20000"); code != 0 || strings.TrimSpace(out) != "pushed "+h2 {
		t.Errorf("%s: exit %d, %q, want 0 and pushed %s", fixed, code, out, h2)
	}
	r.says(r.step(brief, "review-agent --next "), "Review round 2 of story s: review "+movedReviewAgentURL+" at its new head "+h2)
	r.is("--next's outcome", r.events("review-agent:next", "s"), "ok (round 2)")

	if code, out := r.run(nil, "wait", "review-s", "300"); code != 1 || !strings.Contains(out, "idle with no findings file") {
		t.Errorf("wait review-s before the pass: exit %d, want 1, no findings file:\n%s", code, out)
	}
	r.passFile(h2)
	if code, out := r.run(nil, "wait", "review-s", "20000"); code != 0 || strings.TrimSpace(out) != "idle" {
		t.Errorf("wait review-s with the pass file there: exit %d, %q, want 0 and idle", code, out)
	}
	r.step(brief, "review s --head "+h1, h1, h2)
	r.says(r.state(), "status: review")
	r.step(brief, "merge --head "+h1, h1, h2)
	merges := r.hub.calls("pr merge ")
	if len(merges) != 1 || !strings.Contains(merges[0]+" ", " --match-head-commit "+h2+" ") {
		t.Errorf("the brief's merge made the gh merge calls %q, want one pinned to %s", merges, h2)
	}
}

// The brief's two log-finding lines, run from a folder outside the project with no project in the
// environment, each log one row here. If a line loses its SWARM_PROJECT, a flag or its reason, red here.
func TestMovedReviewAgentLogsFindings(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "")
	_, brief := r.start()
	fill := strings.NewReplacer("<who>", "codex", "<n>", "1", "<kind>", "brief-kind", "<PR URL>", movedReviewAgentURL, "<reason>", "nit")
	var got []string
	for line := range strings.Lines(brief) {
		if !strings.HasPrefix(line, "    "+r.call+"log-finding ") {
			continue
		}
		line, _, _ = strings.Cut(fill.Replace(strings.TrimSpace(line)), `"<`)
		if code, out := r.pane(r.root+"/else", line+`"text"`); code != 0 {
			t.Errorf("%s: exit %d:\n%s", line, code, out)
		}
		rows := strings.Split(strings.TrimSpace(r.read("proj/.swarm/findings.tsv")), "\n")
		if len(rows) != len(got)+1 {
			t.Fatalf("%s: findings.tsv has %d rows, want %d", line, len(rows), len(got)+1)
		}
		f := strings.Split(rows[len(got)], "\t")
		got = append(got, f[4]+" "+f[5])
	}
	r.is("the rows' outcome and reviewer", strings.Join(got, ", "), "fixed codex, declined codex")
}

// A head pushed before any findings went out is followed in the same session: the green step on it,
// --next (round 1 again), the dropped-lines check --next prints, then the hand-off. If --next refused the
// new head, called it round 2 or named the old one, or a pass of the old head were left, red here.
func TestMovedReviewAgentFollowsAPush(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "")
	h1 := r.pushed()
	_, brief := r.start()
	r.passFile(h1)
	h2 := r.commit()
	r.step(brief, "wait-pr --head <that head, ", "<that head, from git rev-parse HEAD>", h2)
	next := r.step(brief, "review-agent --next ")
	r.says(next, "Review round 1 of story s again: "+movedReviewAgentURL+"'s head moved from "+h1+" to "+h2)
	r.is("--next's outcome", r.events("review-agent:next", "s"), "ok (round 1)")
	r.says(r.command(next, "dropped-lines "), " o/r 7 "+h2+" main")
	r.step(next, "dropped-lines ")
	r.passFile(h2)
	r.step(brief, "review s --head "+h1, h1, h2)
	r.is("s.head", r.head(), h2)
	r.says(r.state(), "status: review")
	for head, want := range map[string]int{h1: 1, h2: 0} {
		if code, out := r.run(nil, "_review-pass", "s", head); code != want || out != "" {
			t.Errorf("_review-pass s %s: exit %d, %q, want %d and nothing", head, code, out, want)
		}
	}
}

// GitHub merged the base into the PR on origin alone, and no builder is there to pull it. If --next
// stopped fast-forwarding the clean worktree, or told anyone, this goes red.
func TestMovedReviewAgentFastForwards(t *testing.T) {
	t.Parallel()
	r := movedReviewAgentNew(t, movedAgentsBin(t), "")
	h1 := r.pushed()
	_, brief := r.start()
	h2 := r.sh(`O="$R/o/r.git"; H=$(git -C "$W" rev-parse HEAD); g -C "$W" push -q origin HEAD:refs/heads/story/s
B=$(g -C "$O" commit-tree "main^{tree}" -p main -m gained)
M=$(g -C "$O" commit-tree "$H^{tree}" -p "$H" -p "$B" -m "Merge branch main into story/s")
g -C "$O" update-ref refs/heads/story/s "$M"; echo "$M"`)
	r.hub.set("head", h2)
	prompts := r.calls("agent prompt", "agent start")
	r.says(r.step(brief, "review-agent --next "), "review-agent --next: fast-forwarded "+r.wt+" from "+h1+" to the PR's head "+h2,
		"Review round 1 of story s again: "+movedReviewAgentURL+"'s head moved from "+h1+" to "+h2)
	r.is("the worktree and s.head", r.sh(`git -C "$W" rev-parse HEAD`)+" "+r.head(), h2+" "+h2)
	if n := r.calls("agent prompt", "agent start"); n != prompts || strings.Contains(r.read("proj/.swarm/events.tsv"), "\ttell:") {
		t.Errorf("--next made %d agent prompts and starts, want none, and no tell:\n%s", n-prompts, r.read("proj/.swarm/events.tsv"))
	}
}
