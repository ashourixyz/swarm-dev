package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// movedRestartGone leaves s started and its builder's pane gone, as a close before a restart does: herdr
// lists no agent, and Claude Code no session. ps lists one process, not the machine's own, where another
// test's swarm.sh on a story named s would answer for this one.
const movedRestartGone = `: > "$R/agents"; echo '[]' > "$R/claude.json"; echo "1 init" > "$R/ps"
printf '2026-10-01T09:0%s:00Z\t%s\ts\tw:1\tok\n' 0 story 1 close > "$P/.swarm/events.tsv"
`

// movedRestartSession records s's session: the command that resumes it, and its log, with the brief it took.
const movedRestartSession = `D="$CLAUDE_CONFIG_DIR/swarm-dev/resume"; mkdir -p "$D"
printf '%s\n' env /plug/swarm _restore "$D/sess-s.restore" claude --resume sess-s --model sonnet --effort high > "$D/sess-s.argv"
echo '{"type":"user","message":{"role":"user","content":"Implement the story."}}' > "$R/projects/p/sess-s.jsonl"
`

// `swarm.sh restart s` starts one builder in s's worktree: its recorded session in the epic's tab, with
// that session reported to herdr and no new agents.tsv line, or, with none to resume, a fresh one in a tab
// of its own, with one and a handover brief. Each logs one restart line, and next, which named s's build as
// one with no agent before it, no longer does: a one-off's step is then to wait for its agent. If a restart
// opens another tab or session, records or logs another line, or next still calls the build gone, a case
// goes red.
func TestMovedRestart(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	for _, c := range []struct {
		name, epic, before, tab string
		says                    []string // in herdr's calls and s's brief
		event, agents, next     string   // the restart lines' outcomes, agents.tsv's lines for s, and next's step after
	}{
		{"a recorded session", `"epic: ep"`, movedRestartSession, "ep",
			[]string{"agent start s --kind claude --pane w:11 --timeout 60000 -- --resume sess-s --model sonnet --effort high\n",
				" --agent-session-id sess-s -- env /plug/swarm _restore ", "agent prompt w:11 swarm.sh restart reopened this session"},
			"ok (resumed session sess-s)", "code-sonnet sonnet sess-s", "done"},
		{"no session to resume", "", "", "s",
			[]string{"agent start s --kind claude --pane w:11 --timeout 60000 -- --session-id ", " --model sonnet --effort high", "!--resume sess-s",
				"\n## Handover\n", "from a builder on sonnet, started again on sonnet by swarm.sh restart", "+work\n"},
			"ok (fresh on sonnet: no session to resume)", "code-sonnet sonnet sess-s,code-sonnet sonnet new", "resume s"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, "", "sonnet")
			r.sh(movedRestartGone + `story s "kind: code" ` + c.epic + "\n" + c.before)
			named := func() string {
				r.sh(`rm -f "$P/.swarm/lead/next-seen"`) // next names a story once, so the last run's record would silence this one
				_, out := r.run(nil, "next")
				step, _, _ := strings.Cut(out, "\n")
				return fmt.Sprint(step, ", names s: ", strings.Contains(out, "swarm.sh restart s"))
			}
			r.is("next before the restart", named(), "no-agent s, names s: true")
			r.write("herdr.log", "")
			if code, out := r.run(nil, "restart", "s"); code != 0 {
				t.Fatalf("restart s: exit %d: %s", code, out)
			}
			r.says(r.read("herdr.log")+r.read("proj/.swarm/briefs/s.md"), append(c.says, "tab create --workspace w --cwd "+r.wt+" --label "+c.tab+" ")...)
			r.is("the starts", fmt.Sprint(r.calls("agent start")), "1")
			r.is("the worktree's branch", r.sh(`g -C "$W" rev-parse --abbrev-ref HEAD`), "story/s")
			r.is("the restart lines", r.events("restart", "s"), c.event)
			r.is("agents.tsv", movedRestartAgents(r), c.agents)
			r.is("next after the restart", named(), c.next+", names s: false")
		})
	}
}

// movedRestartAgents is each agents.tsv line for s: its role, model and session, new for any but sess-s.
func movedRestartAgents(r *movedAgentsRig) string {
	var got []string
	for line := range strings.Lines(r.read("proj/.swarm/agents.tsv")) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) < 7 || f[2] != "s" {
			continue
		}
		if f[6] != "sess-s" {
			f[6] = "new"
		}
		got = append(got, f[1]+" "+f[4]+" "+f[6])
	}
	return strings.Join(got, ",")
}

// A restart of a story whose step-up lock a live process holds is refused, starts and logs nothing, and
// leaves that process its lock. If it takes the lock over or frees it, two starts work in one worktree,
// and this goes red.
func TestMovedRestartLocked(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "", "sonnet")
	pid := fmt.Sprint(os.Getpid())
	r.sh(movedRestartGone + movedRestartSession + `mkdir -p "$P/.swarm/locks/step-up-s"; echo ` + pid + ` > "$P/.swarm/locks/step-up-s/pid"`)
	code, out := r.run(nil, "restart", "s")
	r.says(out, "restart: a step-up, restart or top-rung hold of s is running")
	r.is("the refusal", fmt.Sprint(code, " starts ", r.calls("agent start", "tab create"), " ok ", strings.Contains(r.events("restart", "s"), "ok")), "1 starts 0 ok false")
	r.is("the lock's holder", strings.TrimSpace(r.read("proj/.swarm/locks/step-up-s/pid")), pid)
}
