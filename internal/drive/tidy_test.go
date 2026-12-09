package drive

import "testing"

// tidyWt is the worktree folder the stub agents run in, as worktree_for lays it out.
const tidyWt = "/w/proj-wt/"

// tidyStub is the stub board: story on-board and epic live-epic are on it, and nothing else. lost
// finds unpushed work in the worktree of story unpushed alone, and records each folder it is asked
// about.
type tidyStub struct {
	asked []string
	reads int
	known bool
}

// rule is the rule over the stub, for the project /w/proj.
func (s *tidyStub) rule() Tidy { return Tidy{Project: "/w/proj", Board: s.board, Lost: s.lost} }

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
		{"done builder, story gone", DoneAgent{"gone", "epic-a", tidyWt + "gone", "done"}, whyStoryLeft, true, tidyWt + "gone"},
		{"idle reviewer, story gone", DoneAgent{"review-gone", "epic-a", tidyWt + "gone", "idle"}, whyStoryLeft, true, tidyWt + "gone"},
		{"done conductor, epic gone", DoneAgent{"conductor", "old-epic", "/w/proj", "done"}, whyEpicLeft, true, ""},
		{"conductor's second tab, epic gone", DoneAgent{"conductor", "old-epic-3", "/w/proj", "done"}, whyEpicLeft, true, ""},
		{"builder, story still on the board", DoneAgent{"on-board", "epic-a", tidyWt + "on-board", "done"}, "", false, ""},
		{"reviewer, story still on the board", DoneAgent{"review-on-board", "epic-a", tidyWt + "on-board", "idle"}, "", false, ""},
		{"conductor, epic still on the board", DoneAgent{"conductor", "live-epic", "/w/proj", "done"}, "", false, ""},
		{"conductor's second tab, epic still on the board", DoneAgent{"conductor", "live-epic-2", "/w/proj", "done"}, "", false, ""},
		{"working builder, story gone", DoneAgent{"gone", "epic-a", tidyWt + "gone", "working"}, "", false, ""},
		{"backlog conductor", DoneAgent{"conductor", "conduct-backlog-proj-a7d806", "/w/proj", "done"}, "", false, ""},
		{"backlog conductor in its second tab", DoneAgent{"conductor", "conduct-backlog-proj-a7d806-2", "/w/proj", "done"}, "", false, ""},
		{"an epic named like a backlog conductor, gone", DoneAgent{"conductor", "conduct-backlog-cleanup", "/w/proj", "done"}, whyEpicLeft, true, ""},
		{"older backlog conductor", DoneAgent{"conductor", "backlog", "/w/proj", "done"}, "", false, ""},
		{"older backlog conductor in its second tab", DoneAgent{"conductor", "backlog-2", "/w/proj", "done"}, "", false, ""},
		{"the lead", DoneAgent{"lead", "epic-a", "/w/proj", "done"}, "", false, ""},
		{"a planner in a worktree it is not named for", DoneAgent{"skeptic-gone", "epic-a", tidyWt + "gone", "done"}, "", false, ""},
		{"a builder outside a -wt folder", DoneAgent{"gone", "epic-a", "/w/other/gone", "done"}, "", false, ""},
		{"no cwd", DoneAgent{"gone", "epic-a", "", "done"}, "", false, ""},
		{"done builder with unpushed work", DoneAgent{"unpushed", "epic-a", tidyWt + "unpushed", "done"},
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
		{"gone", "epic-a", tidyWt + "gone", "done"},
		{"conductor", "old-epic", "/w/proj", "idle"},
	} {
		s := &tidyStub{}
		why, closes := s.rule().DoneOffBoard(a)
		if why != whyUnread || closes || len(s.asked) != 0 {
			t.Errorf("%s with the board unread: %q, %v, lost asked %q; want %q, false, none", a.Record, why, closes, s.asked, whyUnread)
		}
	}
	s := &tidyStub{known: true}
	if why, _ := s.rule().DoneOffBoard(DoneAgent{"lead", "epic-a", "/w/proj", "done"}); why != "" || s.reads != 0 {
		t.Errorf("the lead: %q, board read %d times; want \"\", 0", why, s.reads)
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
