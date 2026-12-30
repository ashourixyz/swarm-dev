package main

// The cases of the bash tests of a builder's start and of reconcile that no Go test caught through the
// command: what `swarm.sh story` does about another epic's open story and about a slug swarm.sh keeps, a story
// built again, what reconcile does with a build once its PR merged or closed, and where the board is from the
// project. The rules have their own tests in internal/touchesrows, agentnames, fixmain, story, reconcile and
// framefields.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// movedStoryCommandRival puts story o of epic e2 on the board, open unless a case's before says otherwise, and
// n of epic e1, which touches the same function.
const movedStoryCommandRival = `mkdir -p "$P/.swarm/board-state/stories"
story o "kind: code" "epic: e2" "touches: [bin/x.sh:f (kinds)]"; echo "status: review" > "$P/.swarm/board-state/stories/o"
story n "kind: code" "epic: e1" "touches: [bin/x.sh:f, docs/x.md]"
`

// movedStoryCommandReady makes o ready, its builder open in pane w:3.
const movedStoryCommandReady = `rm "$P/.swarm/board-state/stories/o"
echo "o w:3 idle" >> "$R/agents"; echo "w:3 o" > "$P/.swarm/state/o"
`

// movedStoryCommandMade is what a start of slug made: its worktree, its branch and its agent.
func movedStoryCommandMade(r *movedAgentsRig, slug string) string {
	return r.sh(strings.ReplaceAll(`[ ! -e "$P-wt/N" ] || echo worktree
g -C "$P" for-each-ref --format=branch refs/heads/story/N
! grep -qs "^agent start N " "$R/herdr.log" || echo agent`, "N", slug))
}

// `swarm.sh story` says another epic's open story touches what this one does, and starts it all the same; with
// --strict, before or after the slug, it refuses and makes nothing. If the command drops the clash, --strict,
// the open builder, a list or a board it could not read, the money line or the fix-main check, or reads two stories
// with no epic as one epic's, a case goes red.
func TestMovedStoryCommandOverlap(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const (
		open    = "o (epic e2) is open and touches bin/x.sh:f; start n after it merges"
		unknown = "cannot tell whether the builder of o (epic e2), which touches bin/x.sh:f, is open (herdr cannot list its agents); retry n"
		unread  = "cannot read the board's touches, so cannot tell whether another epic's open story overlaps n; retry n once they can be read"
		fixMain = `story fix-main-abc1234 "kind: code"` + "\n"
		kept    = "fix-main-abc1234 starts with fix-main-, which swarm.sh keeps for its own fix-main-<short sha> stories"
		redLine = `printf '2026-12-07T00:00:00Z\tmain-red\tabc1234def5678\t-\tO/R main ci\n' >> "$P/.swarm/events.tsv"` + "\n"
	)
	for _, c := range []struct{ name, before, args, says string }{ // says after "warning: " starts the story, after "swarm: " refuses it
		{"a warning", "", "n", "warning: " + open + "\n"},
		{"--strict", "", "--strict n", "swarm: n: " + open + "\n"},
		{"--strict after the slug", "", "n --strict", "swarm: n: " + open + "\n"},
		{"an open story that costs money", `story o "kind: code" "epic: e2" "costs: money" "touches: [bin/x.sh:f]"` + "\n", "n", "warning: " + open + " (costs money)\n"},
		{"a ready story's open builder", movedStoryCommandReady, "--strict n", "swarm: n: " + open + "\n"},
		{"herdr cannot list its agents", movedStoryCommandReady + `echo "exit 1" > "$R/on-agent-list"` + "\n", "--strict n", "swarm: n: " + unknown + "\n"},
		{"touches that cannot be read", `mkdir "$P/docs/stories/x.md"` + "\n", "--strict n", "swarm: n: " + unread + "\n"},
		{"two stories with no epic", `story o "kind: code" "touches: [bin/x.sh:f]"; story n "kind: code" "touches: [bin/x.sh:f]"` + "\n", "n", "warning: " + strings.Replace(open, "e2", "none", 1) + "\n"},
		{"a planner's fix-main slug", fixMain, "--strict fix-main-abc1234", "swarm: " + kept},
		{"a story fix_main wrote", fixMain + redLine, "--strict fix-main-abc1234", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, "", "sonnet")
			r.sh(movedStoryCommandRival + c.before)
			slug, code, made := strings.TrimSpace(strings.Replace(c.args, storyStrict, "", 1)), 0, "worktree\nbranch\nagent"
			if strings.HasPrefix(c.says, "swarm: ") {
				code, made = 1, ""
			}
			got, out := r.run(nil, append([]string{"story"}, strings.Fields(c.args)...)...)
			r.is("the exit and what it made", fmt.Sprint(got, " ", movedStoryCommandMade(r, slug)), fmt.Sprint(code, " ", made))
			r.says(out, c.says)
			if c.says == "" {
				r.says(out, "!warning: ", "!swarm: ")
			}
			if strings.Contains(r.events("story", slug), "ok") != (code == 0) || r.events("story", slug) == "" {
				t.Errorf("events.tsv's story line on %s says %q after exit %d", slug, r.events("story", slug), code)
			}
		})
	}
}

// A story built, closed with --drop and built again starts at origin's main as it is by then, with nothing of
// its first build, and by the role its failed builds give it. If its worktree is cut from another commit, or the
// command starts it by another role, this goes red.
func TestMovedStoryCommandRebuild(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "", "sonnet")
	r.sh(`story n "kind: code" "attempts: 1"`)
	const heads = `g -C "$P-wt/n" rev-parse HEAD; g -C "$R/origin.git" rev-parse main`
	build := func() {
		t.Helper()
		if code, out := r.run(nil, "story", "n"); code != 0 {
			t.Fatalf("story n: exit %d: %s", code, out)
		}
		if head, main, _ := strings.Cut(r.sh(heads), "\n"); head != main {
			t.Errorf("the worktree is at %s; want origin's main, %s", head, main)
		}
	}
	build()
	r.sh(`g -C "$P-wt/n" commit -q --allow-empty -m first; g -C "$P-wt/n" push -q origin story/n; g -C "$W" push -q origin story/s:main`)
	if code, out := r.run(nil, "close", "n", "--drop"); code != 0 || movedStoryCommandMade(r, "n") != "agent" {
		t.Fatalf("close n --drop: exit %d, left %q: %s", code, movedStoryCommandMade(r, "n"), out)
	}
	build()
	var roles []string
	for line := range strings.Lines(r.read("proj/.swarm/agents.tsv")) {
		if f := strings.Split(line, "\t"); f[2] == "n" {
			roles = append(roles, f[1])
		}
	}
	r.is("the roles of its builds", strings.Join(roles, " "), "code escalate")
}

// With goal on and the story on origin in the project's own repo, the goal names the worktree's copy of the
// story, as the brief does. If it names the main checkout's file, which the builder's PR does not delete, this
// goes red.
func TestMovedStoryCommandGoalPath(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "goal = 5\n", "sonnet")
	r.sh(`story n "kind: code"; g -C "$P" add docs; g -C "$P" commit -qm n; g -C "$P" push -q origin main; echo busy > "$R/after"` + "\n" + movedAgentsQuick)
	if code, out := r.run([]string{"SWARM_PROMPT_TIMEOUT_MS=20000"}, "story", "n"); code != 0 {
		t.Fatalf("story n: exit %d: %s", code, out)
	}
	r.says(r.read("proj/.swarm/briefs/n.md"), "Implement docs/stories/n.md. Its **Done when** is the acceptance.\n")
	r.says(r.read("proj/.swarm/briefs/n.goal.md"), " in docs/stories/n.md (your brief's story")
	r.says(r.read("herdr.log"), " /goal ", " in docs/stories/n.md (your brief's story")
}

// movedStoryCommandReview puts slug in review with PR n in its board state, as swarm.sh review does, and
// gives the PR's state on GitHub, where nobody is named as who closed it.
func movedStoryCommandReview(f *movedClose, slug string, n int, state string) {
	f.write(f.proj+"/.swarm/board-state/stories/"+slug, fmt.Sprint("status: review\nprs: ", movedCloseURL, n, "\n"))
	f.write(fmt.Sprint(f.stub, "/pr-", n), `{"state":"`+state+`"}`)
	f.write(f.stub+"/gh-hook", `case "$*" in "api repos/"*/issues/*) echo '{"closed_by":null}' ;; esac`+"\n")
	f.write(f.stub+"/hook", `echo "$*" >> herdr.log`+"\n")
}

// Reconcile ends the build of a story whose PR merged before it pulls the story off the board, and one whose
// PR closed unmerged only once no builder is open. If it pulls first, clears a build someone may be in, keeps
// one nobody is in, or calls herdr with nothing to do or outside it, a case goes red.
func TestMovedStoryCommandReconcile(t *testing.T) {
	unmerged := func(set func(f *movedClose), left string, says ...string) func(f *movedClose) {
		return func(f *movedClose) {
			f.build("s")
			movedStoryCommandReview(f, "s", 12, "CLOSED")
			set(f)
			f.from("w:me", 0, "reconcile")
			f.eq(left+"|ready", f.left("s")+"|"+f.fm("s", "status"))
			f.says(append(says, "back to ready: s (closed without merging: #12)\n")...)
		}
	}
	movedCloseRun(t, []movedCloseCase{
		{"merged, goal on, the review not committed", func(f *movedClose) {
			f.write(f.proj+"/.claude/swarm/config", "goal = 5\n")
			f.item("qy", "status: ready", "kind: code", "epic: qe")
			f.item("qz", "status: ready", "kind: code")
			f.git(f.proj, "add", "docs")
			f.git(f.proj, "commit", "-q", "-m", "board")
			f.git(f.proj, "push", "-q", "-u", "origin", "main")
			f.start("qz")
			f.builder("qz")
			f.git(f.worktree("qz"), "rm", "-q", "docs/stories/qz.md")
			f.git(f.worktree("qz"), "commit", "-q", "-m", "qz")
			f.git(f.worktree("qz"), "push", "-q", "origin", "story/qz", "story/qz:main") // its PR, merged
			movedStoryCommandReview(f, "qz", 15, "MERGED")
			f.from("w:me", 0, "reconcile")
			f.says("merged: qz\n")
			f.eq("w:b|||", f.closed()+"|"+f.left("qz")+"|"+f.read(f.proj+"/docs/stories/qz.md")+"|"+f.closedPRs())
			f.eq(f.git(f.root+"/origin.git", "rev-parse", "main"), f.git(f.proj, "rev-parse", "HEAD"))
			f.write(f.stub+"/herdr.log", "")
			f.agents = nil
			f.from("w:me", 0, "reconcile")
			f.eq("||ready", f.out+"|"+f.read(f.stub+"/herdr.log")+"|"+f.fm("qy", "status"))
		}},
		{"merged, outside herdr", func(f *movedClose) {
			f.build("s")
			movedStoryCommandReview(f, "s", 14, "MERGED")
			f.eq("0", fmt.Sprint(f.run([]string{"HERDR_ENV="}, "reconcile")))
			f.eq("pane||", f.left("s")+"|"+f.read(f.proj+"/docs/stories/s.md")+"|"+f.read(f.stub+"/herdr.log"))
		}},
		{"closed unmerged, its builder open", unmerged(func(*movedClose) {}, "branch origin pane worktree",
			"build kept: s's builder is still open, so its worktree and story/s stay\n")},
		{"closed unmerged, herdr cannot list its agents", unmerged(func(f *movedClose) { f.fail("agent-list", true) }, "branch origin pane worktree",
			"build kept: s's builder may be open (herdr cannot list its agents), so its worktree and story/s stay\n")},
		{"closed unmerged, no builder open", unmerged(func(f *movedClose) { f.agents = nil }, "pane")},
	})
}

// The frame's board_rel is where the config's board_dir is from the project's root: nothing for the root, the
// real path where board_dir has a .. in it, and the full path outside the project. If a nested board loses its
// parent folder, or a .. stays in the path, a case goes red.
func TestMovedStoryCommandBoardRel(t *testing.T) {
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj, env := root+"/proj", mainEnv(root, "SWARMDEV_HOME="+mainPlugin(t))
	for _, dir := range []string{proj + "/.claude/swarm", proj + "/docs", proj + "/a/b", proj + "/x", root + "/vault"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ config, want string }{
		{"", "docs/"},
		{"board_dir = .\n", ""},
		{"board_dir = a/b\n", "a/b/"},
		{"board_dir = x/../docs\n", "docs/"},
		{"board_dir = docs/..\n", ""},
		{"board_dir = " + root + "/vault\n", root + "/vault/"},
	} {
		tellWrite(t, proj+"/.claude/swarm/config", c.config)
		if got := mainRunIn(t, proj, env, os.Args[0], "wrapper-fixture"); !strings.Contains(got, "\nboard_rel = "+c.want+"\n") {
			t.Errorf("wrapper-fixture with config %q prints %q; want board_rel = %q", c.config, got, c.want)
		}
	}
}
