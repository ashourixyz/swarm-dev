package drive

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// tidyWt is the worktree folder the stub agents run in, as worktree_for lays it out.
const tidyWt = "/w/proj-wt/"

// tidyAgent is a done agent with the record, tab, cwd and herdr word given, named for its record and
// with no session herdr names.
func tidyAgent(record, tab, cwd, state string) DoneAgent {
	return DoneAgent{Record: record, Tab: tab, Cwd: cwd, State: state, Name: record}
}

// The session log lines the stub logs are made of: a turn's end, and a background Bash call with its
// launch, each by its tool_use id and task id.
const tidyTurnEnd = `{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}`

func tidyBgCall(use, command string) string {
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"` + use +
		`","name":"Bash","input":{"command":"` + command + `","run_in_background":true}}]}}`
}

func tidyBgLaunch(use, task, out string) string {
	text := "Command running in background with ID: " + task
	if out != "" {
		text += ". Output is being written to: " + out + ". You will be notified when it completes"
	}
	return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + use +
		`","content":"` + text + `"}]},"toolUseResult":{"backgroundTaskId":"` + task + `"}}`
}

// tidyLog is a session log that launched one background Bash task running command, then ended its turn.
func tidyLog(command, out string) []string {
	return []string{tidyBgCall("u1", command), tidyBgLaunch("u1", "b1", out), tidyTurnEnd}
}

// tidyEndedOut is the output file of a task that has ended: no process holds it.
const tidyEndedOut = "/tmp/x/tasks/b1.output"

// tidyRunner says no process holds tidyEndedOut, and fails for any other file, so a task with any
// other output file named counts as live.
type tidyRunner struct{ iface.AgentRunner }

func (tidyRunner) FileHeld(path string, _ time.Duration) (bool, error) {
	if path == tidyEndedOut {
		return false, nil
	}
	return false, errors.New("not asked for in this test")
}

// tidyStub is the stub board: story on-board and epic live-epic are on it, and nothing else. lost
// finds unpushed work in the worktree of story unpushed alone, and records each folder it is asked
// about. An agent's session log is logs[its name], or a turn's end with no task when logs has no
// entry for it; an entry of nil is a log that cannot be read. Each name whose log is read is recorded.
type tidyStub struct {
	asked []string
	reads int
	known bool
	logs  map[string][]string
	read  []string
}

// rule is the rule over the stub, for the project /w/proj.
func (s *tidyStub) rule() Tidy {
	return Tidy{Project: "/w/proj", Board: s.board, Lost: s.lost, Log: s.log, Runner: tidyRunner{}}
}

func (s *tidyStub) log(a DoneAgent) ([]string, bool) {
	s.read = append(s.read, a.Name)
	lines, ok := s.logs[a.Name]
	if !ok {
		return []string{tidyTurnEnd}, true
	}
	return lines, lines != nil
}

func (s *tidyStub) board() OriginBoard {
	s.reads++
	return OriginBoard{Stories: map[string]bool{"on-board": true}, Epics: map[string]bool{"live-epic": true}, Known: s.known}
}

func (s *tidyStub) lost(dir string) string {
	s.asked = append(s.asked, dir)
	if dir == tidyWt+"unpushed" {
		return "its worktree has commits not on origin"
	}
	return ""
}

// Each row is one pane of a stub herdr list. The three done agents whose item left the board are
// closed; each of the others is left alone, or kept and named. If DoneOffBoard stopped checking the
// board, on-board's builder and reviewer and live-epic's conductors would close. If it stopped asking
// lost, unpushed would close. If it read herdr's working as done, the working builder would close. If
// it dropped the backlog check, the backlog conductor would close. If it took any record for a builder,
// the lead and the planner would close. If the record had to match the folder for a reviewer only, or
// the -wt parent were not checked, a row below goes red.
func TestDoneOffBoard(t *testing.T) {
	for _, c := range []struct {
		name  string
		a     DoneAgent
		why   string
		close bool
		asked string // the folder lost must be asked about, "" for none
	}{
		{"done builder, story gone", tidyAgent("gone", "epic-a", tidyWt+"gone", "done"), whyStoryLeft, true, tidyWt + "gone"},
		{"idle reviewer, story gone", tidyAgent("review-gone", "epic-a", tidyWt+"gone", "idle"), whyStoryLeft, true, tidyWt + "gone"},
		{"done conductor, epic gone", tidyAgent("conductor", "old-epic", "/w/proj", "done"), whyEpicLeft, true, ""},
		{"conductor's second tab, epic gone", tidyAgent("conductor", "old-epic-3", "/w/proj", "done"), whyEpicLeft, true, ""},
		{"builder, story still on the board", tidyAgent("on-board", "epic-a", tidyWt+"on-board", "done"), "", false, ""},
		{"reviewer, story still on the board", tidyAgent("review-on-board", "epic-a", tidyWt+"on-board", "idle"), "", false, ""},
		{"conductor, epic still on the board", tidyAgent("conductor", "live-epic", "/w/proj", "done"), "", false, ""},
		{"conductor's second tab, epic still on the board", tidyAgent("conductor", "live-epic-2", "/w/proj", "done"), "", false, ""},
		{"working builder, story gone", tidyAgent("gone", "epic-a", tidyWt+"gone", "working"), "", false, ""},
		{"backlog conductor", tidyAgent("conductor", "conduct-backlog-proj-a7d806", "/w/proj", "done"), "", false, ""},
		{"backlog conductor in its second tab", tidyAgent("conductor", "conduct-backlog-proj-a7d806-2", "/w/proj", "done"), "", false, ""},
		{"an epic named like a backlog conductor, gone", tidyAgent("conductor", "conduct-backlog-cleanup", "/w/proj", "done"), whyEpicLeft, true, ""},
		{"older backlog conductor", tidyAgent("conductor", "backlog", "/w/proj", "done"), "", false, ""},
		{"older backlog conductor in its second tab", tidyAgent("conductor", "backlog-2", "/w/proj", "done"), "", false, ""},
		{"the lead", tidyAgent("lead", "epic-a", "/w/proj", "done"), "", false, ""},
		{"a planner in a worktree it is not named for", tidyAgent("skeptic-gone", "epic-a", tidyWt+"gone", "done"), "", false, ""},
		{"a builder outside a -wt folder", tidyAgent("gone", "epic-a", "/w/other/gone", "done"), "", false, ""},
		{"no cwd", tidyAgent("gone", "epic-a", "", "done"), "", false, ""},
		{"done builder with unpushed work", tidyAgent("unpushed", "epic-a", tidyWt+"unpushed", "done"),
			whyStoryLeft + ", but its worktree has commits not on origin", false, tidyWt + "unpushed"},
	} {
		s := &tidyStub{known: true}
		why, closes := s.rule().DoneOffBoard(c.a)
		if why != c.why || closes != c.close {
			t.Errorf("%s: DoneOffBoard = %q, %v; want %q, %v", c.name, why, closes, c.why, c.close)
		}
		want := 0
		if c.asked != "" {
			want = 1
		}
		if len(s.asked) != want || (want == 1 && s.asked[0] != c.asked) {
			t.Errorf("%s: lost was asked about %q; want %q", c.name, s.asked, c.asked)
		}
	}
}

// With origin's board unread, a builder or conductor is kept and named, never closed, and an agent
// the rule does not cover reads no board. If an unread board read as empty, both would close; if the
// board were read for every done agent, a tidy with none off the board would run git for nothing.
func TestDoneOffBoardUnread(t *testing.T) {
	for _, a := range []DoneAgent{
		tidyAgent("gone", "epic-a", tidyWt+"gone", "done"),
		tidyAgent("conductor", "old-epic", "/w/proj", "idle"),
	} {
		s := &tidyStub{}
		why, closes := s.rule().DoneOffBoard(a)
		if why != whyUnread || closes || len(s.asked) != 0 {
			t.Errorf("%s with the board unread: %q, %v, lost asked %q; want %q, false, none", a.Record, why, closes, s.asked, whyUnread)
		}
	}
	s := &tidyStub{known: true}
	if why, _ := s.rule().DoneOffBoard(tidyAgent("lead", "epic-a", "/w/proj", "done")); why != "" || s.reads != 0 {
		t.Errorf("the lead: %q, board read %d times; want \"\", 0", why, s.reads)
	}
}

// A done or idle agent off the board closes only while its session log shows it between turns. If
// DoneOffBoard stopped reading the log, the merge, the test run, the unread log and the turn under
// way would close; if it read an unreadable log, or one Scan errors on, as between turns, those rows
// would; if it named every keep alike, the reasons would not match. A watch or a wait-pr live, or a
// merge whose output file no process holds, still closes, and so does a conductor between turns. A
// pane the board or lost keeps never has its log read, so a tidy reads no log for nothing.
func TestDoneOffBoardLiveTasks(t *testing.T) {
	gone := func(name string) DoneAgent { return tidyAgent(name, "epic-a", tidyWt+name, "done") }
	review := tidyAgent("review-gone", "epic-a", tidyWt+"gone", "idle")
	conductor := tidyAgent("conductor", "old-epic", "/w/proj", "done")
	scanErr := append(tidyLog("make test", ""), `{"type":"user","message":"taskId"}`, tidyTurnEnd)
	for _, c := range []struct {
		name  string
		a     DoneAgent
		log   []string
		why   string
		close bool
		read  bool // whether the log must be read
	}{
		{"only a swarm.sh watch live", gone("gone"), tidyLog("swarm.sh watch --epic e", ""), whyStoryLeft, true, true},
		{"only a swarm.sh wait-pr live", review, tidyLog("swarm.sh wait-pr --head abc https://github.com/o/r/pull/1", ""), whyStoryLeft, true, true},
		{"a conductor with only its watch live", conductor, tidyLog("swarm.sh watch --epic old-epic", ""), whyEpicLeft, true, true},
		{"a live swarm.sh merge", review, tidyLog("swarm.sh merge https://github.com/o/r/pull/1", ""),
			whyStoryLeft + whyBut + bgtasks.BetweenWhyMerge, false, true},
		{"a merge whose output file no process holds has ended", review, tidyLog("swarm.sh merge https://github.com/o/r/pull/1", tidyEndedOut),
			whyStoryLeft, true, true},
		{"a conductor with a live merge", conductor, tidyLog("swarm.sh merge https://github.com/o/r/pull/1", ""),
			whyEpicLeft + whyBut + bgtasks.BetweenWhyMerge, false, true},
		{"a live make test", gone("gone"), tidyLog("make test", ""), whyStoryLeft + whyBut + bgtasks.BetweenWhyTask, false, true},
		{"a turn under way", gone("gone"), tidyLog("swarm.sh watch", "")[:2], whyStoryLeft + whyBut + bgtasks.BetweenWhyTurn, false, true},
		{"a log that cannot be read", gone("gone"), nil, whyStoryLeft + whyBut + whyNoLog, false, true},
		{"a log Scan errors on", gone("gone"), scanErr, whyStoryLeft + whyBut + whyBadLog, false, true},
		{"unpushed work: lost decides, the log is not read", gone("unpushed"), tidyLog("make test", ""),
			whyStoryLeft + whyBut + "its worktree has commits not on origin", false, false},
		{"story on the board: the log is not read", tidyAgent("on-board", "epic-a", tidyWt+"on-board", "done"), nil, "", false, false},
	} {
		s := &tidyStub{known: true, logs: map[string][]string{c.a.Name: c.log}}
		why, closes := s.rule().DoneOffBoard(c.a)
		if why != c.why || closes != c.close {
			t.Errorf("%s: DoneOffBoard = %q, %v; want %q, %v", c.name, why, closes, c.why, c.close)
		}
		if read := len(s.read) == 1 && s.read[0] == c.a.Name; read != c.read || len(s.read) > 1 {
			t.Errorf("%s: logs read for %q; want one read for %s: %v", c.name, s.read, c.a.Name, c.read)
		}
	}
}

// BacklogConductor against bash's conductor_name backlog, run on each path with LC_ALL=C. If the
// checksum differed from POSIX cksum (Go's reflected CRC-32, or the length left out), every hash goes
// red; if the folder's name were not sanitized, or not cut at 25, the last two rows would.
func TestBacklogConductor(t *testing.T) {
	for _, c := range []struct{ project, want string }{
		{"/w/proj", "conduct-backlog-proj-a7d806"},
		{"/tmp/a b/\u00e9", "conduct-backlog----819ed7"},
		{"/w/A-Very-Long-Project-Folder-Name", "conduct-backlog-a-very-lo-2e0442"},
	} {
		if got := BacklogConductor(c.project); got != c.want {
			t.Errorf("BacklogConductor(%q) = %q, want %q", c.project, got, c.want)
		}
	}
}

// The drive's tidy is `tidy --yes` and nothing more. If KindTidy's Args gained tidy --stop-old-lead or
// --delete-origin, which only a person types, or lost --yes, this goes red.
func TestKindTidyArgs(t *testing.T) {
	if got := (Action{Kind: KindTidy}).Args(); !slices.Equal(got, []string{"tidy", "--yes"}) {
		t.Errorf("KindTidy's Args = %q, want [tidy --yes]", got)
	}
}
