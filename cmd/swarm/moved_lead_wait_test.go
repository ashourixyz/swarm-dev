package main

// The cases of the bash tests of wait --lead, its drive and its outage resumes, and of a wait on herdr's
// event stream, that no other Go test holds. The first five run the form in-process over lead_wait_test.go's
// stub project; the rest run this checkout's commands over moved_tell_test.go's and moved_wait_test.go's stubs.

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// If the queue lost a story a builder turned kind: lead with no question on it, or gave it another line, the
// lead would sleep on while the story waits on it: this goes red.
func TestMovedLeadWaitEscalated(t *testing.T) {
	f := newLeadWaitTestFix(t)
	f.story(t, "c", "status: ready\n")
	if code, out, errs := f.run(t, nil, "0"); code != 1 || out != "" {
		t.Fatalf("before the story turned: code %d, stdout %q, stderr %q; want 1 and nothing printed", code, out, errs)
	}
	nextTestWrite(t, f.path("docs/stories/c.md"), "---\nkind: lead\nstatus: ready\nescalated_from: code\n---\n")
	if code, out, errs := f.run(t, nil, "0"); code != 0 || out != "escalated: c\n" {
		t.Errorf("a story turned kind: lead: code %d, stdout %q, stderr %q; want 0 and its escalated: line alone", code, out, errs)
	}
}

// If a review that passed, with a key=value tail on its row, left the hold a merge had logged before it, the
// lead would never hear that the story's review agent stopped: this goes red. With the hold standing, the PR
// waits on the user's merge, so the note gets no line.
func TestMovedLeadWaitStoppedSinceReview(t *testing.T) {
	f := newLeadWaitTestFix(t)
	t.Setenv(leadPlansStopGraceEnv, "0")
	f.story(t, "b", "status: review\n")
	nextTestWrite(t, f.path(".swarm/reviews/b.stop.md"), "review-b stopped\n")
	rows := ""
	for _, c := range []struct {
		row  string
		want bool
	}{
		{"2026-12-01T00:00:00Z\tmerge\tb\tw:b\theld: it costs money, so the user merges it ~~ k=v\n", false},
		{"2026-12-01T00:01:00Z\treview\tb\tw:b\tok (https://github.com/o/r/pull/1) ~~ k=v\n", true},
	} {
		rows += c.row
		nextTestWrite(t, f.path(".swarm/events.tsv"), rows)
		_, out, errs := f.run(t, nil, "0", envCfgPrefix+"merge=agent", leadWaitHerdrEnv+"=1")
		if got := strings.Contains("\n"+out, "\nstopped: b (review-b stopped), exit: "); got != c.want {
			t.Errorf("after %q: a stopped: line is %v, want %v; stdout %q, stderr %q", c.row, got, c.want, out, errs)
		}
	}
}

// If the form did not read SWARM_LEAD_POLL or SWARM_LEAD_HEADS_EVERY, or took 0 for one, it would poll at
// another pace than asked, or without a pause: this goes red.
func TestMovedLeadWaitZeroSettings(t *testing.T) {
	f := newLeadWaitTestFix(t)
	for _, name := range []string{leadEnvPoll, leadEnvHeadsEvery} {
		code, out, errs := f.run(t, nil, "0", name+"=0")
		if code != 1 || out != "wait-failed: exit 1, exit: swarm.sh wait --lead\n" || !strings.Contains(errs, name+" is whole seconds, at least 1, not '0'") {
			t.Errorf("%s=0: code %d, stdout %q, stderr %q; want 1, the wait-failed: line alone and why", name, code, out, errs)
		}
	}
}

// movedLeadWaitDrive is lead_wait_test.go's fixture over d's board, with the drive on.
func movedLeadWaitDrive(t *testing.T, d driveFixture) *leadWaitTestFix {
	t.Helper()
	f := newLeadWaitTestFix(t)
	tellMust(t, os.Rename(f.path(".git"), d.proj+"/.git"))
	tellMust(t, os.RemoveAll(f.proj))
	tellMust(t, os.Rename(d.proj, f.proj)) // a rename keeps the files' times, which the drive reads
	f.env = append(f.env, leadEnvDrive+"=on", envCfgPrefix+"tidy_minutes=60", envCfgPrefix+reposDirKey+"="+f.root)
	return f
}

// If the form dropped the exit of the drive's tick, a line that needs a person would be printed to a lead
// that sleeps on: this goes red.
func TestMovedLeadWaitDriveNeed(t *testing.T) {
	f := movedLeadWaitDrive(t, newDriveFixture(t, map[string]string{"docs/stories/l.md": "---\nstatus: ready\nepic: x\nkind: lead\n---\n\n# l\n"},
		driveRow(time.Now(), "tidy", "-", "-", "ok")))
	code, out, errs := f.run(t, nil, "1100")
	if want := "need: lead: l is a ready kind: lead story, an owner's decision\n"; code != 0 || out != want {
		t.Errorf("a tick with a need: line: code %d, stdout %q, stderr %q; want 0 and %q alone", code, out, errs, want)
	}
}

// If the form did not tell the tick that the machine is over max_load, or said so with max_load off, a
// loaded machine would take a conductor or an idle one none: this goes red.
func TestMovedLeadWaitDriveLoad(t *testing.T) {
	for _, c := range []struct{ load, want string }{{"0.0001", ""}, {"off", "conduct a\n"}} {
		f := movedLeadWaitDrive(t, driveEpicsBoard(t))
		// A build started just now counts as load, so a machine at rest is over 0.0001 too.
		nextTestWrite(t, f.path(".swarm/events.tsv"), f.read(".swarm/events.tsv")+driveRow(time.Now(), "story", "z", "-", "ok"))
		_, out, errs := f.run(t, nil, "0", envCfgPrefix+leadWaitMaxLoadKey+"="+c.load)
		got := ""
		for l := range strings.Lines(leadWaitTestLog(f.root, "swarm.log")) {
			if strings.HasPrefix(l, "conduct ") {
				got += l
			}
		}
		if got != c.want {
			t.Errorf("max_load %s: the tick started %q, want %q; stdout %q, stderr %q", c.load, got, c.want, out, errs)
		}
	}
}

// movedLeadWaitNet is the environment of an agent whose API is at a port on this machine: down is a port
// nothing listens on, and up one that takes each connection.
func movedLeadWaitNet(t *testing.T) (down, up []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	tellMust(t, err)
	t.Cleanup(func() { _ = l.Close() })
	at := func(addr string) []string {
		return []string{"ANTHROPIC_BASE_URL=http://" + addr, "CLAUDE_CODE_USE_BEDROCK=", "CLAUDE_CODE_USE_VERTEX=",
			"CLAUDE_CODE_USE_FOUNDRY=", "HTTP_PROXY=", "http_proxy="}
	}
	return at("127.0.0.1:1"), at(l.Addr().String()) // port 1 is never handed out, so no other test's listener takes it
}

// movedLeadWaitOutage is a pane whose turn ended on a network error.
const movedLeadWaitOutage = "❯ Read the brief and follow it.\n⏺ Running the tests.\n" +
	"⏺ API Error: Can't reach the API server (ENOTFOUND)\n\n────────\n❯ \n────────\n"

// If wait --lead took the network for up while it is down, its one resume of an agent stopped by an outage
// would end on the same error; if it took it for down once it is back, the agent would sit there: this goes red.
func TestMovedLeadWaitOutageResume(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	f.idle()
	f.write("screen", movedLeadWaitOutage)
	down, up := movedLeadWaitNet(t)
	for _, c := range []struct {
		name, line string
		env        []string
		resumes    int
	}{
		{"the network down", "prompt: b1 (api-error), exit: herdr agent read b1, then tell the user what it shows", down, 0},
		{"the network back", "prompt: b1 (outage), exit: none, wait --lead resumed it (swarm.sh tell b1 resume <file>)", up, 1},
	} {
		out, _ := f.swarm(c.env, "wait", "--lead", "0")
		f.settle()
		if !strings.Contains("\n"+out+"\n", "\n"+c.line+"\n") {
			t.Errorf("%s: wait --lead printed %q, want the line %q", c.name, out, c.line)
		}
		f.expect(c.name+": the resumes b1's pane took", f.prompts("w:9"), c.resumes)
	}
}

// If tell took the network for down once it is back, a resume would wait on a turn that has already ended;
// if it took it for up while it is down, the resume would end on the same error: this goes red.
func TestMovedLeadWaitOutageTell(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	f.write("screen", movedLeadWaitOutage)
	f.write("msg", "Carry on.\n")
	down, up := movedLeadWaitNet(t)
	for _, c := range []struct {
		name, want string
		env        []string
	}{{"the network back", "told b1", up}, {"the network down", movedTellQueued, down}} {
		out, _ := f.swarm(c.env, "tell", "b1", "resume", f.root+"/msg")
		f.expect("a resume to a busy b1 stopped by an outage, "+c.name, out, c.want)
	}
	f.expect("the resumes b1's pane took", f.prompts("w:9"), 1)
}

// If wait read herdr's socket from another variable, it would never hear the agent turn idle there and would
// run herdr agent wait in its place: this goes red.
func TestMovedLeadWaitEventStream(t *testing.T) {
	t.Parallel()
	f := movedWaitSetup(t, movedWaitStubFile(t), map[string]string{
		"proj/.swarm/state/t": "w:9 a\n", "agents.json": movedWaitAgents("a working w:9")})
	_, socket := movedWaitServe(t, func(s *movedWaitServer, method string, _ int) {
		if method == "events.subscribe" {
			s.status = "idle"
		}
	})
	code, out, errs := f.run(t, []string{"HERDR_SOCKET_PATH=" + socket, "SWARM_STALL_POLL_MS=60000"}, "wait", "a", "120000")
	if n := f.calls("herdr agent wait"); code != 0 || out != "idle\n" || n != 0 {
		t.Errorf("the wait ended %q|%d after %d herdr agent wait calls, want idle|0 after none; stderr %q", out, code, n, errs)
	}
}
