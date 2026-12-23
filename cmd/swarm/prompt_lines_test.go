package main

// These tests check the wiring of _prompt-lines and _resend-busy: their arguments, the process list
// handed in, the read budget, the bridge answers and what a failed one gives, the manual mark's session,
// and _resend-busy's exits. The rules are internal/leadprompt's and internal/noagent's, whose tests
// replay what bash printed; tests/wait_lead_test.sh, tests/stuck_work_watch_test.sh and
// tests/lead_queue_wait_test.sh drive the entries through wait --lead, and tests/diff_fixtures_prompt_*.sh
// compare them with the bash.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The screens a pane read gives in these tests.
const (
	promptLinesTestPrompt = "⏺ Running the tests.\n────\n Bash command\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n Esc to cancel · Tab to amend\n"
	promptLinesTestManual = "⏺ Pushed the fix.\n\n────\n❯ \n────\n  ⏸ manual mode on · ? for shortcuts\n"
	promptLinesTestLogin  = "⏺ Login expired · Please run /login\n────\n❯ \n────\n"
	promptLinesTestSleep  = "⏺ Running the tests.\n⏺ API Error: Your computer went to sleep mid-response. The response above may be incomplete.\n\n────\n❯ Resend your message to try again\n────\n"
)

// promptLinesTestAgent is one agent of a test poll: its name, pane, herdr status, the screen resend_pass
// read from its pane ("" for none), and its agents.tsv kind and session.
type promptLinesTestAgent struct {
	name, pane, status, screen string
	kind, session              string
}

// promptLinesTestPoll is a project under a new folder with the agents in agents.tsv and, for each with a
// screen, its read in the reads folder; it gives the root and herdr's agent list.
func promptLinesTestPoll(t *testing.T, agents ...promptLinesTestAgent) (string, string) {
	t.Helper()
	root := noAgentTestProject(t)
	var log strings.Builder
	var list []string
	for _, a := range agents {
		kind := a.kind
		if kind == "" {
			kind = "claude"
		}
		log.WriteString("2026-12-01\tcode\t" + a.name + "\t" + kind + "\topus\thigh\t" + a.session + "\n")
		list = append(list, `{"name":"`+a.name+`","pane_id":"`+a.pane+`","agent_status":"`+a.status+`"}`)
		if a.screen != "" {
			nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "reads", a.pane), a.screen)
		}
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "agents.tsv"), log.String())
	return root, `{"result":{"agents":[` + strings.Join(list, ",") + `]}}` + "\n"
}

// promptLinesTestArgs is _prompt-lines' arguments for a poll whose herdr list answered over panes,
// with <seconds left> left, then extra (the ps file).
func promptLinesTestArgs(root, panes, left string, extra ...string) []string {
	return append([]string{noAgentListed, panes, "hld epic", "conduct-backlog-x", noAgentTestAsks, "60", "10", left,
		filepath.Join(root, ".swarm", "lead", "reads")}, extra...)
}

// promptLinesTestCall is a call of _prompt-lines in the project at root, with a plugin root at home.
func promptLinesTestCall(root, home, stdin string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	c, out, errs := noAgentTestCall(root, home, stdin, args...)
	c.frame.agentsLog = filepath.Join(root, ".swarm", "agents.tsv")
	c.frame.claudeProjects = filepath.Join(root, "projects")
	c.frame.agentNameMax = "32"
	return c, out, errs
}

// promptLinesTestPS writes a process list to a file under root and gives its path.
func promptLinesTestPS(t *testing.T, root, ps string) string {
	t.Helper()
	p := filepath.Join(root, "ps.txt")
	nextTestWrite(t, p, ps)
	return p
}

// If _prompt-lines took an argument from the wrong place, or let one through that bash never hands it
// (a count it cannot read, no reads folder), a poll would read with the wrong budget or write its reads
// anywhere: this goes red.
func TestPromptLinesArgs(t *testing.T) {
	good := []string{"1", "w:p1", "hld epic", "conduct-backlog-x", "tell", "60", "10", "", "/r"}
	q, err := promptLinesArgsRead(good)
	if err != nil || !q.listed || q.own != "w:p1" || q.roles != "hld epic" || q.backlog != "conduct-backlog-x" ||
		len(q.asks) != 1 || q.questionMinutes != 60 || q.readBound.Seconds() != 10 || q.left != nil || q.readsDir != "/r" || q.psFile != "" {
		t.Errorf("good arguments read as %+v, %v", q, err)
	}
	q, err = promptLinesArgsRead(append(append([]string{}, good[:7]...), "-3", "/r", "/ps"))
	if err != nil || q.left == nil || q.left.Seconds() != -3 || q.psFile != "/ps" {
		t.Errorf("a spent budget and a ps file read as %+v, %v", q, err)
	}
	for _, b := range []struct {
		at  int
		bad string
	}{{0, "yes"}, {5, "0"}, {6, "x"}, {7, "x"}, {8, ""}} {
		args := append([]string{}, good...)
		args[b.at] = b.bad
		if _, err := promptLinesArgsRead(args); err == nil {
			t.Errorf("argument %d as %q was taken", b.at+1, b.bad)
		}
	}
	c, _, _ := promptLinesTestCall(t.TempDir(), "", "", good[:8]...)
	if code := promptLinesCmd(c); code != exitUsage {
		t.Errorf("eight arguments: exit %d, want %d", code, exitUsage)
	}
}

// If _prompt-lines read ps itself when resend_pass handed it this poll's list, an agent a tell is being
// delivered to as the poll began would be read and get a line, and wait --lead would start a second ps:
// this goes red. The list here names a tell to pla, so pla is skipped and plb, read too, gets its line.
func TestPromptLinesTakesTheHandedList(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "pla", pane: "w:p1", status: "blocked", screen: promptLinesTestPrompt, session: "s-a"},
		promptLinesTestAgent{name: "plb", pane: "w:p2", status: "blocked", screen: promptLinesTestPrompt, session: "s-b"})
	ps := promptLinesTestPS(t, root, "/bin/bash /x/bin/swarm.sh tell pla nudge /tmp/n.md\n")
	c, out, errs := promptLinesTestCall(root, leadLinesTestHome(t, "exit 1"), list, promptLinesTestArgs(root, "w:p1 w:p2", "20", ps)...)
	want := "prompt: plb (prompt), exit: the user answers it in pane w:p2\n"
	if code := promptLinesCmd(c); code != 0 || out.String() != want || errs.String() != "" {
		t.Errorf("exit %d, printed %q, said %q; want 0, %q and nothing", code, out.String(), errs.String(), want)
	}
}

// If the poll's first read of its own were dropped once the budget is spent, a loaded machine whose
// resend pass used the budget would read no pane on any poll; if a second read went too, a hung herdr
// would hold the poll past it: this goes red. With 0 seconds left, plr's pane is read and pls's is not.
func TestPromptLinesReadsOncePastTheBudget(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plr", pane: "w:p5", status: "blocked", session: "s-r"},
		promptLinesTestAgent{name: "pls", pane: "w:p6", status: "blocked", session: "s-s"})
	bin := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "screen.txt"), promptLinesTestPrompt)
	calls := filepath.Join(root, "herdr.log")
	nextTestWrite(t, filepath.Join(bin, "herdr"), "#!/bin/sh\necho \"$*\" >> '"+calls+"'\nexec cat '"+filepath.Join(root, "screen.txt")+"'\n")
	if err := os.Chmod(filepath.Join(bin, "herdr"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ps := promptLinesTestPS(t, root, "")
	c, out, _ := promptLinesTestCall(root, leadLinesTestHome(t, "exit 1"), list, promptLinesTestArgs(root, "w:p5 w:p6", "0", ps)...)
	want := "prompt: plr (prompt), exit: the user answers it in pane w:p5\n"
	if code := promptLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
	if got, _ := os.ReadFile(calls); string(got) != "agent read w:p5 --source recent-unwrapped\n" {
		t.Errorf("herdr was called %q; want one read of w:p5", got)
	}
}

// If the Bedrock login's three exits ran together, a not-ready builder would be sent through the restart
// rule (which refuses it), or an agent that is no builder would be handed to the user: this goes red. A
// ready story's builder (plx, its story ready with a worktree) has its pane closed then the restart, a
// builder of no ready story (ply) goes to the user, and plz, no builder, is started again by the restart
// rule. manual-slug is asked once for each.
func TestPromptLinesBedrockLoginExits(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plx", pane: "w:p1", status: "idle", screen: promptLinesTestLogin, session: "s-x"},
		promptLinesTestAgent{name: "ply", pane: "w:p2", status: "idle", screen: promptLinesTestLogin, session: "s-y"},
		promptLinesTestAgent{name: "plz", pane: "w:p3", status: "idle", screen: promptLinesTestLogin, session: "s-z"})
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "plx.md"), "---\nkind: code\nstatus: ready\n---\n\n# plx\n")
	if err := os.MkdirAll(noAgentTestWorktree(root, "plx"), 0o755); err != nil {
		t.Fatal(err)
	}
	asked := filepath.Join(root, "asked.log")
	home := leadLinesTestHome(t, `echo "$2 $3" >> '`+asked+`'
case "$2 $3" in
  "manual-slug plx") printf 'manual-slug\tplx\tplx\t0\n' ;;
  "manual-slug ply") printf 'manual-slug\tply\t-\t0\n' ;;
  "manual-slug plz") printf 'manual-slug\tplz\t-\t1\n' ;;
  "builder-model plx") printf 'builder-model\tplx\topus\n' ;;
  *) exit 1 ;;
esac`)
	t.Setenv(promptLinesBedrock, "true")
	c, out, errs := promptLinesTestCall(root, home, list, promptLinesTestArgs(root, "w:p1 w:p2 w:p3", "20", promptLinesTestPS(t, root, ""))...)
	want := "prompt: plx (login), exit: herdr pane close w:p1 then swarm.sh restart plx, or swarm.sh hold plx <reason>\n" +
		"prompt: ply (login), exit: tell the user: /login renews no Bedrock token, and no command starts a fresh builder for a story that is not ready\n" +
		"prompt: plz (login), exit: start plz again by the restart rule in commands/swarm.md, which closes its pane first\n"
	if code := promptLinesCmd(c); code != 0 || out.String() != want || errs.String() != "" {
		t.Errorf("exit %d, printed\n%s\nsaid %q; want 0,\n%s\nand nothing", code, out.String(), errs.String(), want)
	}
	if got, _ := os.ReadFile(asked); string(got) != "manual-slug plx\nbuilder-model plx\nmanual-slug ply\nmanual-slug plz\n" {
		t.Errorf("the bridge was asked %q", got)
	}
}

// If a bridge read that fails gave an exit that acts (a pane closed, a restart, a resume taken as gone),
// or said nothing, a broken bash would have the lead close panes or resume agents twice unseen: this
// goes red. Every read fails here: the manual builder's mode is the user's to turn off, the Bedrock
// login goes to the user, the sleep stop has the lead read the pane first, and stderr names each read.
func TestPromptLinesBridgeFails(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plm", pane: "w:p1", status: "idle", screen: promptLinesTestManual, session: "s-m"},
		promptLinesTestAgent{name: "pll", pane: "w:p2", status: "idle", screen: promptLinesTestLogin, session: "s-l"},
		promptLinesTestAgent{name: "plq", pane: "w:p3", status: "idle", screen: promptLinesTestSleep, session: "s-q"})
	t.Setenv(promptLinesBedrock, "1")
	c, out, errs := promptLinesTestCall(root, leadLinesTestHome(t, "exit 1"), list, promptLinesTestArgs(root, "w:p1 w:p2 w:p3", "20", promptLinesTestPS(t, root, ""))...)
	want := "prompt: plm (manual), exit: the user turns manual mode off in pane w:p1\n" +
		"prompt: pll (login), exit: tell the user: /login renews no Bedrock token, and no command starts a fresh builder for a story that is not ready\n" +
		"prompt: plq (sleep), exit: herdr agent read plq, then swarm.sh tell plq resume <file> only if it is still on the sleep stop, since wait --lead could not tell whether its resume went\n"
	if code := promptLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("exit %d, printed\n%s\nwant 0 and\n%s", code, out.String(), want)
	}
	for _, w := range []string{"_lead-reads manual-slug exited 1, so plm was taken for a builder of no ready story",
		"_lead-reads manual-slug exited 1, so pll was taken", "_lead-starts sleep-exit exited 1, so whether plq's resume went is not known"} {
		if !strings.Contains(errs.String(), w) {
			t.Errorf("stderr %q does not say %q", errs.String(), w)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".swarm", "lead", "manual", "plm")); err == nil {
		t.Errorf("plm was marked for a fresh restart on a manual-slug read that failed")
	}
}

// If the no-agent exit took a failed builder_model read for a builder on record, or said nothing of it,
// the lead would be told to restart a story with no builder, or not know why only the hold is offered:
// this goes red. plm builds ready story plm with a worktree; builder-model fails, so its manual line
// closes the pane then offers the hold alone, and stderr names the read.
func TestPromptLinesExitFailedRead(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plm", pane: "w:p1", status: "idle", screen: promptLinesTestManual, session: "s-m"})
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "plm.md"), "---\nkind: code\nstatus: ready\n---\n\n# plm\n")
	if err := os.MkdirAll(noAgentTestWorktree(root, "plm"), 0o755); err != nil {
		t.Fatal(err)
	}
	home := leadLinesTestHome(t, `[ "$2" = manual-slug ] || exit 1; printf 'manual-slug\tplm\tplm\t0\n'`)
	c, out, errs := promptLinesTestCall(root, home, list, promptLinesTestArgs(root, "w:p1", "20", promptLinesTestPS(t, root, ""))...)
	want := "prompt: plm (manual), exit: herdr pane close w:p1 then swarm.sh hold plm <reason>\n"
	if code := promptLinesCmd(c); code != 0 || out.String() != want {
		t.Errorf("exit %d, printed %q; want 0 and %q", code, out.String(), want)
	}
	if !strings.Contains(errs.String(), promptLinesEntry+": _lead-reads "+leadReadsModelKind) || !strings.Contains(errs.String(), "read as no value") {
		t.Errorf("stderr %q does not say the builder-model read failed and was read as no value", errs.String())
	}
}

// If the manual mark took its session the way sessions.SessionID does (only a claude line of seven
// fields), a codex builder's mark would hold - and restart_build, whose awk reads the newest line's
// seventh field, would resume the session the mark meant to restart fresh: this goes red. plm's newest
// line is a codex one with session c-2, after a claude one with s-1.
func TestPromptLinesMarkTakesTheNewestLine(t *testing.T) {
	root, list := promptLinesTestPoll(t,
		promptLinesTestAgent{name: "plm", pane: "w:p1", status: "idle", screen: promptLinesTestManual, session: "s-1"})
	log := filepath.Join(root, ".swarm", "agents.tsv")
	old, _ := os.ReadFile(log)
	nextTestWrite(t, log, string(old)+"2026-12-02\tcode\tplm\tcodex\tgpt\thigh\tc-2\n")
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "plm.md"), "---\nkind: code\nstatus: ready\n---\n\n# plm\n")
	home := leadLinesTestHome(t, `case "$2" in manual-slug) printf 'manual-slug\tplm\tplm\t0\n' ;; builder-model) printf 'builder-model\tplm\topus\n' ;; *) exit 1 ;; esac`)
	c, _, _ := promptLinesTestCall(root, home, list, promptLinesTestArgs(root, "w:p1", "20", promptLinesTestPS(t, root, ""))...)
	if code := promptLinesCmd(c); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got, err := os.ReadFile(filepath.Join(root, ".swarm", "lead", "manual", "plm")); err != nil || string(got) != "c-2\n" {
		t.Errorf("plm's mark holds %q (%v), want c-2", got, err)
	}
}

// If the poll stopped reading the upgrade's holder, the restarts an upgrade makes would read as stops
// and wake the lead; if it read every upgrade.pid as a running upgrade, a dead one's file would keep
// the poll from reading any pane: this goes red. With .swarm/upgrade.pid naming a pid ps lists as
// swarm.sh upgrade (pidlock.UpgradeHolder, read in-process), the poll keeps LEAD_SEEN's prompt: line
// and reads no pane; with it naming a pid that runs something else, pla's pane is read.
func TestPromptLinesUpgradeRunning(t *testing.T) {
	pidLockTestPS(t)
	for _, tc := range []struct {
		pid  string
		want func(out string) bool
	}{
		{pidLockTestUpgrade, func(out string) bool { return out == promptLinesTestSeen+"\n" }},
		{pidLockTestOther, func(out string) bool { return strings.Contains(out, "prompt: pla (prompt)") }},
	} {
		root, list := promptLinesTestPoll(t,
			promptLinesTestAgent{name: "pla", pane: "w:p1", status: "blocked", screen: promptLinesTestPrompt, session: "s-a"})
		nextTestWrite(t, filepath.Join(root, ".swarm", "upgrade.pid"), tc.pid+" - log\n")
		nextTestWrite(t, filepath.Join(root, ".swarm", "lead", "seen"), promptLinesTestSeen+"\nstuck: other\n")
		c, out, errs := promptLinesTestCall(root, leadLinesTestHome(t, "exit 1"), list, promptLinesTestArgs(root, "w:p1", "20", promptLinesTestPS(t, root, ""))...)
		if code := promptLinesCmd(c); code != 0 || !tc.want(out.String()) {
			t.Errorf("upgrade.pid naming %s: exit %d, printed %q, said %q", tc.pid, code, out.String(), errs.String())
		}
	}
}

// promptLinesTestSeen is a prompt: line the last poll printed, for a pane no agent of the test is in.
const promptLinesTestSeen = "prompt: old (prompt), exit: the user answers it in pane w:p9"

// If _resend-busy's exits ran together, resend_busy would read a check that failed as no delivery and
// send an Enter while a tell types its brief: this goes red. A tell to pla is busy (0), none to plb is
// not (1), --backlog counts only with the flag, and bad arguments exit exitUsage.
func TestResendBusyExits(t *testing.T) {
	ps := "/bin/bash /x/bin/swarm.sh tell pla nudge /tmp/n.md\n/bin/bash /x/bin/swarm.sh conduct --backlog\n"
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{noAgentTestAsks, "pla"}, 0},
		{[]string{noAgentTestAsks, "plb", ""}, promptLinesNotBusy},
		{[]string{noAgentTestAsks, "conduct-backlog-x", promptLinesBusyFlag}, 0},
		{[]string{noAgentTestAsks, "conduct-backlog-x", ""}, promptLinesNotBusy},
		{[]string{noAgentTestAsks, "pla", "yes"}, exitUsage},
		{[]string{noAgentTestAsks}, exitUsage},
	} {
		c, _, _ := promptLinesTestCall(t.TempDir(), "", ps, tc.args...)
		if got := promptLinesBusyCmd(c); got != tc.want {
			t.Errorf("_resend-busy %q: exit %d, want %d", tc.args, got, tc.want)
		}
	}
	c, _, _ := promptLinesTestCall(t.TempDir(), "", ps, noAgentTestAsks, "pla")
	c.frame.agentNameMax = ""
	if got := promptLinesBusyCmd(c); got != exitUsage {
		t.Errorf("no AGENT_NAME_MAX: exit %d, want %d", got, exitUsage)
	}
}
