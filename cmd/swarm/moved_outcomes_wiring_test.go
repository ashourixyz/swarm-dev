package main

// Which of a project's files outcomes and dataset read, run as main() runs them. The packages under
// internal/ hold what each command makes of a file; these hold that the frame's path to it gets there.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// movedOutcomesWiringURL is the pull URL of the fixture's PRs, by number.
const movedOutcomesWiringURL = "https://github.com/o/r/pull/"

// movedOutcomesWiringGh is the gh stub. It logs each call to $ROOT/gh.log and answers outcomes' PR list
// of a story from $ROOT/<slug>.tsv, rework's search with no PR and gh auth status with a pass. The rest
// fail, dataset's own merged list among them.
const movedOutcomesWiringGh = `#!/bin/sh
echo "$*" >> "$ROOT/gh.log"
case "$1 $2 $3 $5 $6" in
  "pr list --head --state all") cat "$ROOT/${4#story/}.tsv" 2>/dev/null; exit 0 ;;
  "pr list -R "*) echo '[]' ;;
  "auth status "*) exit 0 ;;
  *) exit 1 ;;
esac
`

// movedOutcomesWiringLog is a session log of a turn of model over 1M input tokens, after line's fields.
func movedOutcomesWiringLog(id, model, more string) string {
	return `{` + more + `"message":{"id":"` + id + `","model":"` + model + `","usage":{"input_tokens":1000000,"output_tokens":0}}}` + "\n"
}

// movedOutcomesWiringSetup makes root's gh stub and the project root/repo with a board of one ready
// story, waiting, and gives the root, the project and the environment, its gh cache on under root.
func movedOutcomesWiringSetup(t *testing.T) (root, p string, env []string) {
	t.Helper()
	root = movedReportsRoot(t)
	p = root + "/repo"
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedOutcomesWiringGh)
	movedReportsGit(t, root, "init", "-q", "repo")
	tellWrite(t, p+"/.gitignore", ".swarm/\n")
	tellWrite(t, p+"/docs/stories/waiting.md", "---\nkind: code\nstatus: ready\n---\n\n# waiting\n")
	return root, p, movedReportsEnv(t, root, "ROOT="+root, "SWARM_GH_CACHE="+root+"/gh-cache")
}

// movedOutcomesWiringRow is the columns names of slug's row in out, outcomes' table, joined by spaces.
func movedOutcomesWiringRow(out, slug string, names ...string) string {
	lines := strings.Split(out, "\n")
	head := strings.Split(lines[0], "\t")
	for _, l := range lines[1:] {
		f := strings.Split(l, "\t")
		if len(f) != len(head) || f[1] != slug {
			continue
		}
		at := map[string]string{}
		for i, h := range head {
			at[h] = f[i]
		}
		var got []string
		for _, n := range names {
			got = append(got, at[n])
		}
		return strings.Join(got, " ")
	}
	return "no row of " + slug
}

// If outcomes stops reading findings.tsv, the kind fixed on three PRs has no line in the recurring block.
// If it stops reading close's copies in .swarm/sessions/, the one log of this build, its cost and its
// subagent's are empty.
func TestMovedOutcomesWiringLogs(t *testing.T) {
	t.Parallel()
	_, p, env := movedOutcomesWiringSetup(t)
	tellWrite(t, p+"/.swarm/agents.tsv", movedReportsFlowBuild("2026-10-04", "kept", "s-kept"))
	tellWrite(t, p+"/.swarm/sessions/2026-10-04-kept-s-kept.jsonl.gz", dsTestGzip(t, movedOutcomesWiringLog("own", "claude-opus-5-5", "")+
		movedOutcomesWiringLog("sub", "claude-haiku-4-5", `"isSidechain":true,`)))
	today := time.Now().UTC().Format(time.DateOnly)
	for _, n := range []string{"1", "2", "3"} {
		movedReportsAppend(t, p+"/.swarm/findings.tsv", today+"\tvacuous-test\to/r#"+n+"\tx\tfixed\tcodex\n")
	}
	code, out := movedReportsRun(t, p, env, "outcomes")
	if code != 0 {
		t.Errorf("outcomes: exit %d; want 0", code)
	}
	if !strings.Contains(out, "\nvacuous-test\t3\t") {
		t.Errorf("outcomes has no recurring line of the kind fixed on three PRs, in:\n%s", out)
	}
	want := "4.00 1000000 1.00 haiku:1.00 1000000"
	if got := movedOutcomesWiringRow(out, "kept", "cost_usd", "tokens", "subagent_cost_usd", "subagent_cost_by_model", "subagent_tokens"); got != want {
		t.Errorf("the build whose only log is close's copy has the costs %q; want %q, in:\n%s", got, want, out)
	}
}

// One merged story, built, stepped up and planned by a lead whose log is in the Claude projects folder.
// outcomes runs first, then dataset. If dataset's writer reads another file as events.tsv, the step-up
// goes; if outcomes does within it, the findings round does; with no findings.tsv, the fixed finding;
// with no projects folder, the cost or the planner's model. If dataset does not read the PRs outcomes
// kept, it asks gh for the merged story's again. If it stops being read-only, events.tsv grows.
func TestMovedOutcomesWiringDataset(t *testing.T) {
	t.Parallel()
	root, p, env := movedOutcomesWiringSetup(t)
	tellWrite(t, p+"/docs/stories/done.md", "---\nkind: code\nstatus: ready\nepic: e1\n---\n\n# done\n")
	movedReportsGit(t, p, "add", "-A")
	movedReportsGit(t, p, "commit", "-qm", "Plan e1 (#1)")
	movedReportsGit(t, p, "rm", "-q", "docs/stories/done.md")
	tellWrite(t, p+"/a.txt", "1\n2\n3\n")
	movedReportsGit(t, p, "add", "-A")
	movedReportsGit(t, p, "commit", "-qm", "Done (#2)")
	const merged = "2026-10-04T12:00:00Z"
	tellWrite(t, root+"/done.tsv", strings.Join([]string{movedOutcomesWiringURL + "2", "MERGED", merged, "2026-10-04T11:00:00Z", "0", "", "",
		merged, "0", movedReportsGit(t, p, "rev-parse", "HEAD"), "Done"}, "\t")+"\n")
	tellWrite(t, root+"/projects/p/s-lead.jsonl", `{"message":{"content":"write .swarm/e1/lead.json"}}`+"\n")
	tellWrite(t, root+"/projects/p/s-done.jsonl", movedOutcomesWiringLog("own", "claude-opus-5-5",
		`"cwd":"`+root+`/repo-wt/done","timestamp":"2026-10-04T10:00:00Z",`)+`{"message":{"content":"`+movedOutcomesWiringURL+`2"}}`+"\n")
	tellWrite(t, p+"/.swarm/agents.tsv", "2026-10-03\tlead\tlead\tclaude\tfable\thigh\ts-lead\n"+
		movedReportsFlowBuild("2026-10-04", "done", "s-done")+movedReportsFlowBuild("2026-10-04", "waiting", "-"))
	events := movedReportsFlowEvent("2026-10-04T10:30:00Z", "escalate", "done", "ok (stalled: sonnet -> opus) ~~ k=v") +
		movedReportsFlowEvent("2026-10-04T11:30:00Z", "tell:findings", "done", "ok")
	tellWrite(t, p+"/.swarm/events.tsv", events)
	tellWrite(t, p+"/.swarm/findings.tsv", "2026-10-04\tbug\to/r#2\tx\tfixed\tcodex\n")

	if code, out := movedReportsRun(t, p, env, "outcomes"); code != 0 {
		t.Fatalf("outcomes: exit %d; want 0, in:\n%s", code, out)
	}
	tellWrite(t, root+"/gh.log", "")
	if code, out := movedReportsRun(t, p, env, "dataset"); code != 0 {
		t.Fatalf("dataset: exit %d; want 0, in:\n%s", code, out)
	}
	data, err := os.ReadFile(p + "/.swarm/dataset.jsonl")
	tellMust(t, err)
	var got struct {
		Slug   string
		Inputs struct {
			Planner string `json:"planner_model"`
		}
		Results struct {
			Rounds      int                 `json:"findings_rounds"`
			Fixed       int                 `json:"substantive_findings"`
			Cost        float64             `json:"cost_usd"`
			Escalations []map[string]string `json:"escalations"`
		}
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("dataset.jsonl is %q, %v; want one JSON line", data, err)
	}
	steps := got.Results.Escalations
	if len(steps) != 1 || steps[0]["trigger"] != "stalled" || steps[0]["from"] != "sonnet" || steps[0]["to"] != "opus" {
		t.Errorf("escalations %v; want the one step-up of events.tsv, stalled, sonnet to opus", steps)
	}
	if got.Slug != "done" || got.Results.Rounds != 1 || got.Results.Fixed != 1 || got.Results.Cost != 4 || got.Inputs.Planner != "fable" {
		t.Errorf("dataset.jsonl's line is %s; want done with 1 round, 1 finding fixed, a cost of 4 and the planner fable", data)
	}
	calls, err := os.ReadFile(root + "/gh.log")
	tellMust(t, err)
	if n := strings.Count(string(calls), "pr list --head story/"); n != 1 || !strings.Contains(string(calls), "pr list --head story/waiting ") {
		t.Errorf("after outcomes, dataset asked gh for the PRs of %d stories; want only waiting's, in:\n%s", n, calls)
	}
	after, err := os.ReadFile(p + "/.swarm/events.tsv")
	tellMust(t, err)
	movedReportsIs(t, "outcomes and dataset add no line to events.tsv", string(after), events)
}
