package main

import (
	"os"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// movedLeadFilePs is a ps that lists the pids of the two made-up sessions, each with one start.
const movedLeadFilePs = "#!/bin/sh\nprintf ' 4242 Sat Dec 13 10:00:00 2026\\n 6161 Sat Dec 13 11:00:00 2026\\n'\n"

// A side session, one that never ran swarm.sh lead, may still run next and status in the lead's
// project. If either claimed the lead for the session that runs it, the real lead would read superseded
// at its next tick: the lead file must be as the lead's own claim left it.
func TestMovedLeadFileSideSessionTakesNothing(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	project := root + "/proj"
	tellWrite(t, project+"/.claude/swarm/config", "board_dir = docs\n")
	tellWrite(t, project+"/docs/stories/a.md", "---\nstatus: later\nkind: code\n---\n")
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	for name, body := range map[string]string{"herdr": "#!/bin/sh\nexit 1\n", "gh": "#!/bin/sh\nexit 1\n", "ps": movedLeadFilePs} {
		writeExecutable(t, root+"/bin/"+name, body)
	}
	run := func(session, pid, command string) {
		t.Helper()
		env := movedReportsEnv(t, root, leadfile.EnvSession+"="+session, leadfile.EnvPid+"="+pid)
		if code, out := movedReportsRun(t, project, env, command); code != 0 || out == "" {
			t.Fatalf("%s as %s: exit %d, printed %q; want 0 and its lines", command, session, code, out)
		}
	}
	run("sess-a", "4242", "lead")
	want, err := os.ReadFile(leadfile.Path(project))
	tellMust(t, err)
	for _, command := range []string{"next", "status"} {
		run("sess-c", "6161", command)
		got, err := os.ReadFile(leadfile.Path(project))
		tellMust(t, err)
		if string(got) != string(want) {
			t.Errorf("after a side session's %s the lead file is %q, want %q", command, got, want)
		}
	}
}
