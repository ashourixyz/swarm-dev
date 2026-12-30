package main

// The case of two projects under one herdr that each run a backlog conductor, bash until this file. Each
// step runs the command itself, as moved_agents_test.go's do.

import (
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/conductor"
)

// movedBacklogNamesHerdr makes the workspace a conductor's start asks for, lists each open agent's tab
// under the agent's name, and closes that tab's agent alone.
var movedBacklogNamesHerdr = map[string]string{
	"on-workspace-create": `echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"w:t0"}}}'; exit` + "\n",
	"on-tab-list": `sep=""; printf '{"result":{"tabs":['
while read -r n p s; do printf '%s{"tab_id":"w:t%s","label":"%s"}' "$sep" "${p#w:}" "$n"; sep=,; done < "$H/agents"
echo ']}}'; exit
`,
	"on-tab-close": `grep -v " w:${3#w:t} " "$H/agents" > "$H/agents.x"; mv "$H/agents.x" "$H/agents"; exit` + "\n",
}

// Two projects whose folders share a name each start a backlog conductor in one herdr, and next, wait,
// status and close in each find its own and never the other's. next still collects a conductor that has
// reported once its brief is gone. If a name lost its path hash, or a command read herdr's list without its
// own project's records, one project's lead would wait on, collect or close the other's conductor.
func TestMovedBacklogNames(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	a, b := movedAgentsNew(t, bin, "", "sonnet"), movedAgentsNew(t, bin, "", "sonnet")
	b.env = append(b.env, "MOVED_AGENTS_ROOT="+a.root) // one herdr for both
	for name, body := range movedBacklogNamesHerdr {
		a.write(name, body)
	}
	a.write("agents", "")
	a.write("prs.json", "[]")
	for _, r := range []*movedAgentsRig{a, b} {
		r.sh(`rm "$P/.swarm/state/s"`) // its builder is gone, so the story is there to build
		if code, out := r.run(nil, "conduct", "--backlog"); code != 0 {
			t.Fatalf("conduct --backlog in %s: exit %d:\n%s", r.proj, code, out)
		}
	}
	an, bn := conductor.Name(a.proj, conductor.Backlog), conductor.Name(b.proj, conductor.Backlog)
	a.is("herdr's agents", a.read("agents"), an+" w:11 idle\n"+bn+" w:12 idle\n")
	next := func(r *movedAgentsRig, want ...string) {
		t.Helper()
		_, out := r.run(nil, "next")
		lines := strings.SplitN(out, "\n", len(want)+1)
		for i, w := range want {
			if i >= len(lines) || !strings.HasPrefix(lines[i], w) {
				t.Errorf("next in %s, line %d: want %q first in:\n%s", r.proj, i+1, w, out)
			}
		}
	}
	next(a, "wait "+an)
	next(b, "wait "+bn)

	a.write("proj/.swarm/conduct-backlog.report.md", "reported\n")
	collect := []string{"idle: conductor " + an + " has reported (", "collect " + an}
	next(a, collect...)
	next(b, "wait "+bn)
	a.sh(`rm "$P/.swarm/briefs/conduct-backlog.md"`)
	next(a, collect...)

	if code, out := a.run(nil, "wait", an, "2000"); code != 0 {
		t.Errorf("wait on its own conductor: exit %d:\n%s", code, out)
	}
	code, out := a.run(nil, "wait", bn, "2000")
	if a.says(out, "no agent this project started holds this name"); code != 1 {
		t.Errorf("wait on the other project's conductor: exit %d, want 1:\n%s", code, out)
	}
	_, out = a.run(nil, "status", "--all")
	a.says(out, an, "!"+bn)
	_, out = b.run(nil, "status", "--all")
	b.says(out, bn, "!"+an)

	a.run(nil, "close", bn)
	a.is("herdr's agents after a close of the other project's", a.read("agents"), an+" w:11 idle\n"+bn+" w:12 idle\n")
	a.run(nil, "close", an)
	a.is("herdr's agents after a close of its own", a.read("agents"), bn+" w:12 idle\n")
}
