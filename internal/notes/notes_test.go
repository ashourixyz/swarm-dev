package notes

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// notesAt is the stopped clock's start, a whole second: epoch 1797584400.
var notesAt = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// notesName is the conductor every case notes.
const notesName = "conduct-e"

// notesSent is one prompt Deliver was given.
type notesSent struct{ pane, text string }

// notesRig is Deps over a temp project and the real store, a stopped clock that each sleep moves on,
// tells.Dir's lock, and fakes for the bridged reads that record what they were asked.
type notesRig struct {
	t       *testing.T
	now     time.Time
	state   string
	cut     bool
	between bool
	epic    string
	pane    string
	fail    int
	sent    []notesSent
	starts  []string
	said    []string
	deps    Deps
}

func newNotesRig(t *testing.T) *notesRig {
	r := &notesRig{t: t, now: notesAt, state: notesIdle, epic: "e", pane: "w:7"}
	proj := t.TempDir()
	dir := tells.Dir{Store: store.Files{}, Path: filepath.Join(proj, ".swarm", "tells"),
		Now: func() time.Time { return r.now }, Sleep: func(d time.Duration) { r.now = r.now.Add(d) }}
	r.deps = Deps{
		Store: store.Files{}, Now: dir.Now, Sleep: dir.Sleep, Project: proj, WakeSecs: 60,
		Lock: dir.Lock, Unlock: dir.Unlock,
		UpgradeState: func(string, string) (string, bool) { return r.state, r.cut },
		Between:      func(string) bool { return r.between },
		ConductEpic:  func(string) string { return r.epic },
		Deliver: func(_, pane, text string) error {
			if r.fail > 0 {
				r.fail--
				return errors.New("herdr could not send it the prompt")
			}
			r.sent = append(r.sent, notesSent{pane, text})
			return nil
		},
		Pane:       func(string) string { return r.pane },
		StartLater: func(_, _, tok string) error { r.starts = append(r.starts, tok); return nil },
		Rand:       func() int { return 4242 },
		Say:        func(line string) { r.said = append(r.said, line) },
	}
	return r
}

// base is the conductor's inbox, less its .md.
func (r *notesRig) base() string { return r.deps.Inbox(notesName) }

// file writes text to a file under the project and gives its path.
func (r *notesRig) file(rel, text string) string {
	r.t.Helper()
	p := filepath.Join(r.deps.Project, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return p
}

// note sends a note holding text and gives tell's line.
func (r *notesRig) note(text string) string {
	r.t.Helper()
	line, err := Note(r.deps, notesName, r.pane, r.file("note", text))
	if err != nil {
		r.t.Fatalf("Note: %v", err)
	}
	return line
}

// read gives path's text, "" when it is missing.
func (r *notesRig) read(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

// notesEq fails the test, naming what, when got is not want.
func notesEq(t *testing.T, what string, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: want %#v, got %#v", what, want, got)
	}
}

// notesThere says whether path exists.
func notesThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestNoteMidTurnLandsWithNoPrompt(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	notesEq(t, "the noted line", "noted conduct-e", r.note("start s2 first\n"))
	notesEq(t, "the inbox", "From the lead (2026-12-18T09:00:00Z):\n\nstart s2 first\n\n", r.read(r.base()+".md"))
	notesEq(t, "prompts", 0, len(r.sent))
	notesEq(t, "a .woke", false, notesThere(r.base()+".woke"))
}

func TestNoteAppendsToTheInbox(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	r.note("one\n\n\n")
	r.now = r.now.Add(time.Second)
	r.note("two")
	notesEq(t, "the inbox", "From the lead (2026-12-18T09:00:00Z):\n\none\n\nFrom the lead (2026-12-18T09:00:01Z):\n\ntwo\n\n", r.read(r.base()+".md"))
}

// notesMover is the real store, but the conductor takes its inbox during each of the first moves appends to
// it, between the open and the write: it moves it, reads it and deletes it. Then next, when set, is a note
// that starts the new inbox. It counts the appends to the inbox and keeps what the conductor read. With err
// set, the append after those moves fails.
type notesMover struct {
	store.Files
	t     *testing.T
	inbox string
	moves int
	next  string
	err   error
	tries int
	took  string
}

func (s *notesMover) AppendLine(path, line string) error {
	if path != s.inbox {
		return s.Files.AppendLine(path, line)
	}
	s.tries++
	if s.tries > s.moves {
		if s.err != nil {
			return s.err
		}
		return s.Files.AppendLine(path, line)
	}
	must := func(err error) {
		s.t.Helper()
		if err != nil {
			s.t.Fatal(err)
		}
	}
	must(s.MkdirAll(filepath.Dir(path)))
	f, err := s.OpenOutput(path, false)
	must(err)
	reading := strings.TrimSuffix(path, ".md") + ".reading.md"
	must(os.Rename(path, reading))
	got, err := os.ReadFile(reading)
	must(err)
	s.took += string(got)
	must(os.Remove(reading))
	if s.next != "" {
		must(s.Files.AppendLine(path, s.next))
	}
	_, err = f.Write([]byte(line + "\n"))
	must(err)
	return f.Close()
}

// notesMoving is a rig mid-turn whose inbox holds an old note and moves as s says.
func notesMoving(t *testing.T, s *notesMover) *notesRig {
	r := newNotesRig(t)
	r.state = notesBusy
	s.t, s.inbox = t, r.file(".swarm/inbox/"+notesName+".md", "old\n")
	r.deps.Store = s
	return r
}

// A note whose inbox is moved, read and deleted between the open and the write is in the new inbox, once,
// whether another note started that one or not. With one write alone, this goes red: no inbox holds it.
func TestANoteLandsWhenTheInboxMovesMidWrite(t *testing.T) {
	const want = "From the lead (2026-12-18T09:00:00Z):\n\nstart s2\n\n"
	for name, c := range map[string]struct {
		s    notesMover
		want string
	}{
		"no new inbox":                  {notesMover{moves: 1}, want},
		"a new inbox with another note": {notesMover{moves: 1, next: "start s9\n"}, "start s9\n\n" + want},
		"it moves until the last try":   {notesMover{moves: notesLandTries - 1}, want},
	} {
		t.Run(name, func(t *testing.T) {
			r := notesMoving(t, &c.s)
			notesEq(t, "the noted line", "noted conduct-e", r.note("start s2"))
			notesEq(t, "what the conductor read before", "old\n", c.s.took)
			notesEq(t, "the new inbox", c.want, r.read(c.s.inbox))
			notesEq(t, "the writes", c.s.moves+1, c.s.tries)
		})
	}
}

// A note to an inbox that does not move is written once.
func TestANoteIsWrittenOnceWhenTheInboxStays(t *testing.T) {
	s := &notesMover{}
	r := notesMoving(t, s)
	r.note("start s2")
	notesEq(t, "the writes", 1, s.tries)
	notesEq(t, "the inbox", "old\nFrom the lead (2026-12-18T09:00:00Z):\n\nstart s2\n\n", r.read(s.inbox))
}

// A note that did not land is no noted line: a write that fails, the first or the one after a move, and an
// inbox that moves during every try, which stops at the last.
func TestANoteThatDidNotLandIsNotNoted(t *testing.T) {
	full := errors.New("disk full")
	for name, c := range map[string]struct {
		s     notesMover
		tries int
		want  string
	}{
		"the write fails":              {notesMover{err: full}, 1, "disk full"},
		"the write after a move fails": {notesMover{moves: 1, err: full}, 2, "disk full"},
		"it moves every time": {notesMover{moves: notesLandTries + 1}, notesLandTries,
			"moved during each of 5 writes, so it may have missed the note; send it again"},
	} {
		t.Run(name, func(t *testing.T) {
			r := notesMoving(t, &c.s)
			line, err := Note(r.deps, notesName, r.pane, r.file("note", "start s2"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Note's error = %v, want one that says %q", err, c.want)
			}
			notesEq(t, "the noted line", "", line)
			notesEq(t, "the writes", c.tries, c.s.tries)
			notesEq(t, "a later check", 0, len(r.starts))
		})
	}
}

// A note with a Sender is headed with it, and the next, with none, with the lead.
func TestNoteIsHeadedWithItsSender(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	r.deps.Sender = "conduct-f"
	r.note("one")
	r.deps.Sender = ""
	r.note("two")
	notesEq(t, "the inbox", "From conduct-f (2026-12-18T09:00:00Z):\n\none\n\nFrom the lead (2026-12-18T09:00:00Z):\n\ntwo\n\n", r.read(r.base()+".md"))
}

func TestAGoneConductorIsRefusedBeforeTheNoteLands(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesGone
	_, err := Note(r.deps, notesName, r.pane, r.file("note", "x"))
	if !errors.Is(err, ErrGone) {
		t.Errorf("Note: want ErrGone, got %v", err)
	}
	notesEq(t, "an inbox", false, notesThere(r.base()+".md"))
}

// A note to a conductor that has written its report is refused with the exit before it writes anything: no
// inbox, no watch-seen and no .told.
func TestAReportedConductorIsRefusedBeforeTheNoteLands(t *testing.T) {
	for epic, arg := range map[string]string{"e": "e", wakeBacklog: "--backlog"} {
		t.Run(epic, func(t *testing.T) {
			r := newNotesRig(t)
			r.epic = epic
			report := r.file(".swarm/conduct-"+epic+".report.md", "done")
			line, err := Note(r.deps, notesName, r.pane, r.file(".swarm/reviews/s1.stop.md", "x"))
			want := "it has written its report (" + report + "), so it reads no more notes; read the report, run swarm.sh close conduct-e, " +
				"then swarm.sh conduct " + arg
			if !errors.Is(err, ErrReported) || err.Error() != want || line != "" {
				t.Errorf("Note = %q, %v; want the refusal %q", line, err, want)
			}
			for _, p := range []string{r.base() + ".md", r.base() + ".later", filepath.Join(r.deps.Project, ".swarm", "state", "watch-seen"),
				filepath.Join(r.deps.Project, ".swarm", "reviews", "s1.stop.told")} {
				notesEq(t, p+" is there", false, notesThere(p))
			}
			notesEq(t, "prompts and checks", 0, len(r.sent)+len(r.starts))
		})
	}
}

// Another epic's report refuses nothing.
func TestAnotherEpicsReportRefusesNoNote(t *testing.T) {
	r := newNotesRig(t)
	r.file(".swarm/conduct-f.report.md", "done")
	notesEq(t, "the noted line", "noted conduct-e, and prompted it to read its inbox now", r.note("x"))
	notesEq(t, "the inbox", true, strings.Contains(r.read(r.base()+".md"), "x\n\n"))
}

func TestACutStateSendsNoneAndTheNoteLands(t *testing.T) {
	r := newNotesRig(t)
	r.state, r.cut, r.between = notesGone, true, true
	notesEq(t, "the noted line", "noted conduct-e", r.note("x"))
	notesEq(t, "prompts", 0, len(r.sent))
	notesEq(t, "the inbox", true, strings.Contains(r.read(r.base()+".md"), "x\n\n"))
}

func TestAQueuedLinesHeadReachesWatchSeenOnce(t *testing.T) {
	r := newNotesRig(t)
	text := "queued: s1 https://x/pull/1 with no review on abc1234 (green 40m)\n" +
		"queued: s2 with no review on abc1234\n" +
		"queued: s3 with no review on old with no review on def5678 more\n" +
		"queued: with no review on 1111111\n" +
		"not queued: with no review on 9999999\n"
	r.note(text)
	r.note(text)
	notesEq(t, "watch-seen", "queued abc1234\nqueued def5678\n",
		r.read(filepath.Join(r.deps.Project, ".swarm", "state", "watch-seen")))
}

func TestQueuedSentMakesWatchSeenWithNoQueuedLine(t *testing.T) {
	r := newNotesRig(t)
	QueuedSent(r.deps, r.file("note", "hello"))
	notesEq(t, "watch-seen made", true, notesThere(filepath.Join(r.deps.Project, ".swarm", "state", "watch-seen")))
}

func TestAStopNoteGetsItsTold(t *testing.T) {
	r := newNotesRig(t)
	if _, err := Note(r.deps, notesName, r.pane, r.file(".swarm/reviews/s1.stop.md", "stopped")); err != nil {
		t.Fatal(err)
	}
	notesEq(t, "the .told", "conduct-e\n", r.read(filepath.Join(r.deps.Project, ".swarm", "reviews", "s1.stop.told")))

	if _, err := Note(r.deps, notesName, r.pane, r.file("s1.stop.md", "stopped")); err != nil {
		t.Fatal(err)
	}
	notesEq(t, "a .told outside .swarm/reviews", false, notesThere(filepath.Join(r.deps.Project, "s1.stop.told")))
}

// Two notes handed to the lead in the same second are two files, each with its whole text under a first line
// that names the conductor, the sender and why, and wait --lead's reader gives a line for each. With one name
// for both, this goes red.
func TestToLeadGivesEachNoteItsOwnFile(t *testing.T) {
	r := newNotesRig(t)
	r.deps.Sender = "review-s1"
	texts := []string{"start s2\n\n  then s3\n\n\n", "s4 is held"}
	var paths []string
	for _, text := range texts {
		p, err := ToLead(r.deps, "conduct-e-done", "it has retired", []byte(text))
		if err != nil {
			t.Fatalf("ToLead: %v", err)
		}
		paths = append(paths, p)
	}
	dir := filepath.Join(r.deps.Project, ".swarm", "inbox")
	notesEq(t, "the files", []string{dir + "/to-lead-conduct-e-done-20261218T090000Z.md", dir + "/to-lead-conduct-e-done-20261218T090000Z-2.md"}, paths)
	const head = "Note for conduct-e-done from review-s1, not delivered: it has retired"
	for i, p := range paths {
		notesEq(t, p, head+"\n\n"+texts[i], r.read(p))
	}
	lines := leadagents.ToLeadLines(store.Files{}, r.deps.Project)
	notesEq(t, "the note: lines", 2, len(lines))
	for _, p := range paths {
		notesEq(t, "a line for "+p, true, strings.Contains(strings.Join(lines, "\n"), "note: "+p+": "+head+", exit: "))
	}
}

// A slash in the name a sender typed picks no folder outside the inbox's.
func TestToLeadKeepsInsideTheInbox(t *testing.T) {
	r := newNotesRig(t)
	p, err := ToLead(r.deps, "conduct-/../../x", "why", []byte("text"))
	notesEq(t, "the error", nil, err)
	notesEq(t, "the folder", filepath.Join(r.deps.Project, ".swarm", "inbox"), filepath.Dir(p))
}

// A hand-off that cannot be written gives the error and no path.
func TestToLeadSaysAFailedWrite(t *testing.T) {
	r := newNotesRig(t)
	r.file(".swarm/inbox", "a file where the folder goes")
	if p, err := ToLead(r.deps, notesName, "why", []byte("text")); err == nil || p != "" {
		t.Errorf("ToLead = %q, %v; want no path and an error", p, err)
	}
}

// Senders reads each sender once, in order, from the headers Note writes, and only from those.
func TestSendersReadsTheHeaders(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	for _, who := range []string{"review-s1", "", "review-s1"} {
		r.deps.Sender = who
		r.note("From a friend (today):\n")
	}
	notesEq(t, "the senders", "review-s1, the lead", Senders([]byte(r.read(r.base()+".md"))))
	notesEq(t, "with no header", "an unnamed sender", Senders([]byte("text\n")))
}
