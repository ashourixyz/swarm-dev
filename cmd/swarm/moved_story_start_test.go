package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/goal"
)

// `swarm.sh story n` with goal on, for a ready story whose repo: is another one: its worktree on story/n
// at that repo's main, one agent started there and recorded, its brief sent, then its goal, once, on one
// line, naming the story file the brief names. If a step is not wired to the command, or the goal is not
// sent or names another file, this goes red.
func TestMovedStoryStart(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "goal = 7\n", "sonnet")
	r.sh(`g -C "$R" init -q --bare svc.git; g clone -q "$R/svc.git" "$R/svc" 2>/dev/null
g -C "$R/svc" commit -q --allow-empty -m init; g -C "$R/svc" push -q origin main
story n "kind: code" "repo: svc"; echo busy > "$R/after"` + "\n" + movedAgentsQuick)
	code, out := r.run([]string{"SWARM_PROMPT_TIMEOUT_MS=20000"}, "story", "n")
	if code != 0 {
		t.Fatalf("story n: exit %d: %s", code, out)
	}
	wt := r.root + "/svc-wt/n"
	r.is("the worktree", r.sh(`g -C "$R/svc-wt/n" rev-parse --abbrev-ref HEAD; g -C "$R/svc-wt/n" rev-parse HEAD`), "story/n\n"+r.sh(`g -C "$R/svc" rev-parse origin/main`))
	log := r.read("herdr.log")
	r.says(log, "tab create --workspace w --cwd "+wt+" --label n", "agent start n --kind claude --pane w:11 ")
	r.is("the agents started", strings.Join(regexp.MustCompile(`(?m)^agent start \S+`).FindAllString(log, -1), ","), "agent start n")
	lines := strings.Split(strings.TrimSpace(r.read("proj/.swarm/agents.tsv")), "\n")
	r.is("its agents.tsv line", strings.Join(strings.Split(lines[len(lines)-1], "\t")[1:6], " "), "code n claude opus high")

	const briefs = "proj/.swarm/briefs/n"
	story := r.proj + "/docs/stories/n.md"
	r.says(r.read(briefs+".md"), "Implement "+story+" (this worktree is svc). Its **Done when** is the acceptance.\n", brief.ReplySentence())
	condition := r.read(briefs + ".goal.md")
	r.says(condition, " in "+story+" (your brief's story", brief.ReplySentence(), "or stop after 7 more turns")
	r.is("the prompts sent", strings.Join(regexp.MustCompile(`(?m)^agent prompt \S+ (/goal )?`).FindAllString(log, -1), ","), "agent prompt w:11 ,agent prompt w:11 /goal ")
	r.says(log, "\nagent prompt w:11 "+goal.Message(condition)+"\n")
}
