package stalls

import (
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// now is the tests' clock; old is long past queue_minutes before it.
const (
	now = 1_000_000.0
	old = now - 3*60*60 - 5*60 // 3h05m before now
)

const passFile = "head: abc\n\n## Findings\n\nnone\n"

// story is a story file's front matter, last changed at old.
func story(fm ...string) Story {
	m := map[string]string{}
	for _, kv := range fm {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return Story{FM: m, Changed: old}
}

// board is a board at now with queue_minutes 30 and the stories given.
func board(stories map[string]Story) Board {
	return Board{Now: now, QueueMinutes: 30, Stories: stories, Epics: map[string]string{},
		EpicFM: map[string]map[string]string{}, Events: map[touchesrows.EventKey][]float64{}, Reports: map[string]bool{}}
}

// epic puts an epic of this front matter on b.
func epic(b Board, slug string, fm ...string) {
	b.EpicFM[slug] = story(fm...).FM
	b.Epics[slug] = b.EpicFM[slug]["status"]
}

// conducted logs an ok conduct line for epic at t.
func conducted(b Board, epic string, t float64) {
	b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}] = []float64{t}
}

// If blockedLines reads only the story's own depends_on, a story whose epic still waits on an emptied
// epic gets the unblock line that unblock ignores, and this goes red; so it does if the line stops
// naming the epic to finish, or stays once that epic is done.
func TestBlockedByItsEpicsDependency(t *testing.T) {
	b := board(map[string]Story{"s": story("status=blocked", "depends_on=[gone]", "epic=e")})
	epic(b, "e", "status=active", "depends_on=[dep, p]", "parent=p")
	epic(b, "p", "status=split") // its parent, open while e is: never what e waits on
	epic(b, "dep", "status=active")
	conducted(b, "dep", now-50*60)
	want := []string{
		"idle: s is blocked by its epic's dependency dep, for 3h05m, exit: swarm.sh finish dep",
		"idle: epic dep has no stories left, for 50m, exit: swarm.sh finish dep",
	}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("an emptied epic dependency:\n got %q\nwant %q", got, want)
	}
	epic(b, "dep", "status=done")
	want = []string{"idle: s is blocked but every story it depends on has merged, for 3h05m, exit: swarm.sh unblock"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("once the dependency is done:\n got %q\nwant %q", got, want)
	}
}

// If epicOpen reads a split epic as open whatever its children, a story that depends on one whose
// children are all done never gets its unblock line; if it reads it closed, one with an open child
// does. Either way this goes red.
func TestSplitEpicIsOpenWhileAChildIs(t *testing.T) {
	b := board(map[string]Story{
		"s":  story("status=blocked", "depends_on=[sp]"),
		"c1": story("status=ready", "kind=lead", "epic=child"), // kind lead: no ready line of its own
	})
	epic(b, "sp", "status=split")
	epic(b, "child", "status=active", "parent=sp")
	epic(b, "loop", "status=split", "parent=sp") // a parent: cycle with sp must end
	b.EpicFM["sp"]["parent"] = "loop"
	if got := Lines(b); len(got) != 0 {
		t.Fatalf("a split epic with an open child left %q", got)
	}
	epic(b, "child", "status=done", "parent=sp")
	want := []string{"idle: s is blocked but every story it depends on has merged, for 3h05m, exit: swarm.sh unblock"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("a split epic whose child is done:\n got %q\nwant %q", got, want)
	}
}

// If emptyEpic stops flagging an active epic a conductor emptied, or flags one whose only story is
// an after: lead story waiting on it, one nobody planned yet, or one split into a child, this goes
// red. An after:-only epic also reads as done to a story that depends on it, as open_item has it.
func TestEmptyEpicHasAFinishLine(t *testing.T) {
	b := board(map[string]Story{})
	epic(b, "e", "status=active")
	conducted(b, "e", now-90*60)
	b.Events[touchesrows.EventKey{Command: "report", Target: "e"}] = []float64{now - 20*60}
	epic(b, "unplanned", "status=active")
	epic(b, "parted", "status=active")
	conducted(b, "parted", old)
	epic(b, "part", "status=draft", "parent=parted")
	want := []string{"idle: epic e has no stories left, for 20m, exit: swarm.sh finish e"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("an emptied epic:\n got %q\nwant %q", got, want)
	}
	b.Stories["after"] = story("status=ready", "kind=lead", "epic=e", "after=e")
	b.Stories["s"] = story("status=blocked", "depends_on=[e]")
	want = []string{"idle: s is blocked but every story it depends on has merged, for 3h05m, exit: swarm.sh unblock"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("an epic whose only story waits on it with after::\n got %q\nwant %q", got, want)
	}
}

func TestEachKindHasItsLine(t *testing.T) {
	reviewed := story("status=ready", "kind=code")
	reviewed.PR, reviewed.Review = &PR{URL: "https://github.com/o/r/pull/7", Head: "abc"}, &Review{Text: passFile, MTime: old}
	b := board(map[string]Story{
		"ready":   story("status=ready", "kind=code"),
		"blocked": story("status=blocked", "depends_on=[gone]"),
		"passed":  reviewed,
	})
	want := []string{
		"idle: blocked is blocked but every story it depends on has merged, for 3h05m, exit: swarm.sh unblock",
		"unmerged: passed https://github.com/o/r/pull/7, for 3h05m, exit: swarm.sh review passed --head abc https://github.com/o/r/pull/7",
		"idle: ready is ready with no build, for 3h05m, exit: swarm.sh story --strict ready",
	}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("Lines:\n got %q\nwant %q", got, want)
	}
}

func TestQuietBoardHasNoLine(t *testing.T) {
	recent := story("status=ready", "kind=code")
	recent.Changed = now - 60
	building := story("status=ready", "kind=code")
	building.Worktree = true
	b := board(map[string]Story{
		"recent":   recent,
		"building": building,
		"lead":     story("status=ready", "kind=lead"),
		"waiting":  story("status=blocked", "depends_on=[open]"),
		"open":     story("status=review"),
		"hand":     story("status=blocked", "depends_on=[operator:step]"),
	})
	if got := Lines(b); len(got) != 0 {
		t.Fatalf("Lines on a board with no stall: %q", got)
	}
}

func TestBlockedAgeRunsFromTheLastMerge(t *testing.T) {
	b := board(map[string]Story{"b": story("status=blocked", "depends_on=[x, y]")})
	b.Events[touchesrows.EventKey{Command: "merge", Target: "x"}] = []float64{now - 40*60}
	b.Events[touchesrows.EventKey{Command: "merge", Target: "y"}] = []float64{now - 90*60}
	got := Lines(b)
	if len(got) != 1 || !strings.Contains(got[0], ", for 40m, ") {
		t.Fatalf("Lines: %q, want one line for 40m", got)
	}
	b.Epics["y"] = "active"
	if got := Lines(b); len(got) != 0 {
		t.Fatalf("a dependency that is an open epic left %q", got)
	}
}

func TestUnmergedNeedsAPassOnTheHead(t *testing.T) {
	for name, tc := range map[string]struct {
		text, merge, status string
		want                string
	}{
		"another head":  {"head: def\n## Findings\nnone\n", "", "ready", ""},
		"head moved":    {passFile + "head moved: def\n", "", "ready", ""},
		"no findings":   {"head: abc\n", "", "ready", ""},
		"handed over":   {passFile, "", "review", ""},
		"merge = agent": {passFile, "agent", "ready", "exit: swarm.sh review s --head abc u, then swarm.sh merge --head abc u"},
		"findings open": {"head: abc\n## Findings\n- a bug\n", "", "ready", "exit: triage .swarm/reviews/s.md, then swarm.sh review s --head abc u once every finding is declined"},
	} {
		s := story("status="+tc.status, "kind=code")
		s.Worktree = true // its build started, so no ready line
		s.PR, s.Review = &PR{URL: "u", Head: "abc"}, &Review{Text: tc.text, MTime: old}
		b := board(map[string]Story{"s": s})
		b.Merge = tc.merge
		got := strings.Join(Lines(b), "\n")
		if tc.want == "" && got != "" || tc.want != "" && !strings.HasSuffix(got, tc.want) {
			t.Errorf("%s: got %q, want a line ending %q", name, got, tc.want)
		}
	}
}

func TestIdleConductorTakesItsReadyLines(t *testing.T) {
	epic := "a-very-long-epic-slug-past-the-cut"
	cut := "conduct-a-very-long-epic-slug-pa" // herdr's name, cut at 32
	b := board(map[string]Story{
		"r1": story("status=ready", "kind=code", "epic="+epic),
		"r2": story("status=ready", "kind=code", "epic="+epic),
	})
	b.Epics[epic] = "active"
	b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}] = []float64{old}
	busy := Lines(b)
	if len(busy) != 2 || !strings.HasSuffix(busy[0], "exit: swarm.sh tell "+cut+" note <file>") {
		t.Fatalf("with no herdr read: %q", busy)
	}
	b.Conductors = []Agent{{Name: cut, Status: "working"}}
	if got := Lines(b); !slices.Equal(got, busy) {
		t.Fatalf("a working conductor changed the lines: %q", got)
	}
	b.Conductors = []Agent{{Name: cut, Status: "idle"}}
	want := []string{"idle: conductor " + cut + " is idle with r1, r2 startable, for 3h05m, exit: swarm.sh tell " + cut + " note <file>"}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("an idle conductor:\n got %q\nwant %q", got, want)
	}
	// herdr reads done a conductor whose turn ended on its own swarm.sh watch (issue 1502): the line and
	// its tell <name> note exit are the idle one's, and that tell now prompts it (cmd/swarm's TestMovedTellNoteWakes).
	b.Conductors = []Agent{{Name: cut, Status: "done"}}
	if got := Lines(b); !slices.Equal(got, want) {
		t.Fatalf("a conductor herdr reads done:\n got %q\nwant %q", got, want)
	}
}

func TestReadyClashWithARunningBuild(t *testing.T) {
	mine := story("status=ready", "kind=code")
	mine.Entries = []touchesrows.Entry{{File: "x.sh", Part: "f"}}
	theirs := story("status=review")
	theirs.Entries = []touchesrows.Entry{{File: "x.sh", Part: "f"}}
	if got := Lines(board(map[string]Story{"a": mine, "b": theirs})); len(got) != 0 {
		t.Fatalf("a story clashing with one in review got %q", got)
	}
}

func TestReadHelpers(t *testing.T) {
	if got := OwnPanes([]string{"w1:p2\nnot a pane\nw1:p3 tab extra\n"}); !slices.Equal(got, []string{"w1:p2"}) {
		t.Errorf("OwnPanes: %q", got)
	}
	list := `{"result":{"agents":[{"name":"conduct-e","pane_id":"w1:p2","agent_status":"idle"},
		{"name":"conduct-e-done2","pane_id":"w1:p2","agent_status":"idle"},
		{"name":"conduct-f","pane_id":"w9:p9","agent_status":"idle"},{"name":"e","pane_id":"w1:p2"}]}}`
	got, err := Conductors([]byte(list), []string{"w1:p2"})
	if err != nil || !slices.Equal(got, []Agent{{Name: "conduct-e", Status: "idle"}}) {
		t.Errorf("Conductors: %v %v", got, err)
	}
	prs, err := OpenPRs([]byte(`[{"url":"u","headRefName":"story/s","headRefOid":"abc"},{"url":"v","headRefName":"main","headRefOid":"d"},
		{"url":"w","headRefName":"story/s","headRefOid":"fork","isCrossRepository":true}]`))
	if err != nil || len(prs) != 1 || prs["s"] != (PR{URL: "u", Head: "abc"}) {
		t.Errorf("OpenPRs: %v %v", prs, err)
	}
	for in, want := range map[string]string{"https://github.com/o/r.git\n": "o/r", "git@github.com:o/r": "o/r", "https://gitlab.com/o/r": ""} {
		if got, _ := RepoOf(in); got != want {
			t.Errorf("RepoOf(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Age(59*60) + " " + Age(125*60) + " " + Age(-5); got != "59m 2h05m 0m" {
		t.Errorf("Age: %q", got)
	}
}

// One budget alone still reads the PRs by its own form, so stalls and the lead's drive that stopped on it
// would miss a passed PR for up to an hour. With both spent they stop, until the sooner reset.
func TestSpentTakesBothBudgets(t *testing.T) {
	for _, rate := range []string{
		"10 5000 2000000\n", "graphql 0 5000 2000000\n", "10 5000 2000000\ngraphql 4000 5000 2000000\n", "4000 5000 2000000\ngraphql 0 5000 2000000\n",
		"10 5000 10\ngraphql 0 5000 2000000\n", "10 5000 2000000\ngraphql 0 5000 10\n", "10 5000 2000000\ngraphql none\n", "",
	} {
		if got := Spent(rate, now); got != "" {
			t.Errorf("Spent(%q) = %q, want none: a budget has room, or its reset has passed", rate, got)
		}
	}
	const want = "GitHub's API budgets are both spent until 1970-01-24T03:33:20Z, when the sooner resets (10 of 5000 REST calls and 0 of 5000 GraphQL points left)"
	for _, rate := range []string{"10 5000 2000000\ngraphql 0 5000 2003600\n", "10 5000 2003600\ngraphql 0 5000 2000000\n"} {
		if got := Spent(rate, now); got != want {
			t.Errorf("Spent(%q) = %q, want %q", rate, got, want)
		}
	}
}

// unreadEpic is a board with story r ready in epic e, whose conductor conduct-e runs, and the note in
// its inbox written minutes before now.
func unreadEpic(minutes float64) Board {
	b := board(map[string]Story{"r": story("status=ready", "kind=code", "epic=e")})
	b.Epics["e"] = "active"
	conducted(b, "e", old)
	b.Inboxes = map[string]float64{"conduct-e": now - minutes*60}
	return b
}

// If the unread-note check goes, a conductor that has not read a note for an hour gets no line and
// the lead sends it note after note, so the 61-minute case goes red. If it fires inside the hour, or
// for a conductor with no inbox, the other two do. cmd/swarm's TestStallsUnreadNote reads the files.
func TestUnreadNoteLine(t *testing.T) {
	want := "unread-note: conduct-e (note 1h01m old, not read), exit: swarm.sh close conduct-e, then swarm.sh conduct e"
	if got := Lines(unreadEpic(61)); !slices.Contains(got, want) {
		t.Errorf("a note 61 minutes old:\n got %q\nwant a line %q", got, want)
	}
	for name, b := range map[string]Board{"59 minutes old": unreadEpic(59), "no inbox": unreadEpic(0)} {
		if name == "no inbox" {
			b.Inboxes = map[string]float64{}
		}
		for _, l := range Lines(b) {
			if strings.HasPrefix(l, "unread-note: ") {
				t.Errorf("%s: got %q", name, l)
			}
		}
	}
	// The backlog's conductor restarts with conduct --backlog.
	b := board(map[string]Story{})
	b.Backlog = "conduct-backlog-proj-abc123"
	b.Events[touchesrows.EventKey{Command: "conduct", Target: "--backlog"}] = []float64{old}
	b.Inboxes = map[string]float64{b.Backlog: now - 2*60*60}
	want = "unread-note: conduct-backlog-proj-abc123 (note 2h00m old, not read), exit: swarm.sh close conduct-backlog-proj-abc123, then swarm.sh conduct --backlog"
	if got := Lines(b); !slices.Equal(got, []string{want}) {
		t.Errorf("the backlog's unread note:\n got %q\nwant %q", got, want)
	}
}

// If the ready line keeps offering a note to a conductor that has not read the last one, or an idle
// conductor's line still takes the story, this goes red: the story's own line ends with the restart.
func TestUnreadNoteRestartsInPlaceOfANote(t *testing.T) {
	restart := "idle: r is ready with no build, for 3h05m, exit: swarm.sh close conduct-e, then swarm.sh conduct e"
	for _, status := range []string{"working", "idle"} {
		b := unreadEpic(61)
		b.Conductors = []Agent{{Name: "conduct-e", Status: status}}
		if got := Lines(b); len(got) != 2 || got[1] != restart {
			t.Errorf("conductor %s with an unread note:\n got %q\nwant the unread-note line, then %q", status, got, restart)
		}
	}
	if got := Lines(unreadEpic(59)); !slices.Equal(got, []string{"idle: r is ready with no build, for 3h05m, exit: swarm.sh tell conduct-e note <file>"}) {
		t.Errorf("a note inside the hour: %q, want the tell exit", got)
	}
}

// If a ready story under the lead's hold (Held) gets a ready-with-no-build line, is named startable to
// its idle conductor or has its failed step-up offered, though each exit refuses it, this goes red. So
// it does if a hold on it hides another story's line, or if its lines stay away once it is released.
func TestLeadHoldHasNoIdleLine(t *testing.T) {
	stepped := story("status=ready", "kind=code")
	stepped.StepUp, stepped.Worktree = &StepUp{Failed: true, Since: old}, true
	b := board(map[string]Story{
		"a": story("status=ready", "kind=code"),
		"r": story("status=ready", "kind=code", "epic=e"),
		"u": stepped,
	})
	epic(b, "e", "status=active")
	conducted(b, "e", old)
	b.Conductors = []Agent{{Name: "conduct-e", Status: "idle"}}
	lines := []string{
		"idle: u's step-up failed to start, for 3h05m, exit: swarm.sh step-up --resume u",
		"idle: a is ready with no build, for 3h05m, exit: swarm.sh story --strict a",
		"idle: conductor conduct-e is idle with r startable, for 3h05m, exit: swarm.sh tell conduct-e note <file>",
	}
	for _, tc := range []struct {
		name string
		held map[string]bool
		want []string
	}{
		{"all held", map[string]bool{"a": true, "r": true, "u": true}, nil},
		{"a held", map[string]bool{"a": true}, []string{lines[0], lines[2]}},
		{"released", nil, lines},
	} {
		b.Held = tc.held
		if got := Lines(b); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}
