package notes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// run runs the later check the last note started.
func (r *notesRig) run() {
	r.t.Helper()
	if len(r.starts) == 0 {
		r.t.Fatal("no later check was started")
	}
	Run(r.deps, notesName, r.base(), r.starts[len(r.starts)-1])
}

// write puts text in path, making its folder, with its mtime the rig's now.
func (r *notesRig) write(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chtimes(path, r.now, r.now); err != nil {
		r.t.Fatal(err)
	}
}

func TestNoteAfterTheTurnWakesOnce(t *testing.T) {
	r := newNotesRig(t)
	notesEq(t, "the noted line", "noted conduct-e, and prompted it to read its inbox now", r.note("start s2 first"))
	if len(r.sent) != 1 {
		t.Fatalf("want one prompt, got %d", len(r.sent))
	}
	b := r.base()
	notesEq(t, "the pane", "w:7", r.sent[0].pane)
	for _, want := range []string{
		"From swarm: the lead left you a note in " + b + ".md. Process your inbox now",
		"if " + b + ".reading.md is there, read it, act on it and delete it first; then mv the inbox to " + b + ".reading.md",
		"Then run swarm.sh unblock --startable e and start each story it prints as startable:",
		"Then end your turn, leaving any wait or watch you have running alone; start one only if none runs.",
	} {
		if !strings.Contains(r.sent[0].text, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, r.sent[0].text)
		}
	}
	notesEq(t, "the text ends as $(cat) gives it", false, strings.HasSuffix(r.sent[0].text, "\n"))
	notesEq(t, ".woke", "1797584400\n", r.read(b+".woke"))
	notesEq(t, "starts", []string{"1797584400.4242"}, r.starts)
	notesEq(t, ".later", "1797584400.4242\n", r.read(b+".later"))
}

func TestNoteBusyBetweenTurnsWakes(t *testing.T) {
	r := newNotesRig(t)
	r.state, r.between = notesBusy, true
	r.note("x")
	notesEq(t, "prompts", 1, len(r.sent))
}

func TestNoteToTheBacklogUnblocksTheBacklog(t *testing.T) {
	r := newNotesRig(t)
	r.epic = wakeBacklog
	r.note("x")
	if len(r.sent) != 1 || !strings.Contains(r.sent[0].text, "unblock --startable --backlog and") {
		t.Errorf("want one prompt naming --backlog, got %#v", r.sent)
	}
}

func TestTwoNotesInsideTheMinuteWakeOnceAndTheLaterCheckOnceMore(t *testing.T) {
	r := newNotesRig(t)
	r.note("one")
	r.now = r.now.Add(10 * time.Second)
	notesEq(t, "the second noted line", "noted conduct-e", r.note("two"))
	notesEq(t, "prompts after two notes", 1, len(r.sent))
	notesEq(t, "checks started", 1, len(r.starts))
	r.run()
	notesEq(t, "prompts after the later check", 2, len(r.sent))
	notesEq(t, "the check's wake time", notesAt.Add(60*time.Second), r.now)
	notesEq(t, ".later left", false, notesThere(r.base()+".later"))
}

func TestNoLaterWakeOnceTheInboxWasRead(t *testing.T) {
	r := newNotesRig(t)
	r.note("one")
	if err := os.Remove(r.base() + ".md"); err != nil {
		t.Fatal(err)
	}
	r.run()
	notesEq(t, "prompts", 1, len(r.sent))
}

func TestAWakeInsideTheChecksMinuteMovesItOnce(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	r.note("one")
	r.state = notesIdle
	// A wake 30 s into the check's minute: the check sleeps on to the end of that wake's minute.
	r.write(r.base()+".woke", "1797584430\n")
	r.run()
	notesEq(t, "prompts", 1, len(r.sent))
	notesEq(t, "the check's wake time", notesAt.Add(90*time.Second), r.now)
}

// The report is one written after the note landed, as Note refuses a conductor that has one: the later
// check finds it and sends nothing.
func TestAReportOrAFreshUpgradeSendsNone(t *testing.T) {
	t.Run("a report after the note", func(t *testing.T) {
		r := newNotesRig(t)
		r.state = notesBusy
		r.note("x")
		r.state = notesIdle
		r.write(filepath.Join(r.deps.Project, ".swarm", "conduct-e.report.md"), "done")
		r.run()
		notesEq(t, "prompts", 0, len(r.sent))
		notesEq(t, "the note landed", true, strings.Contains(r.read(r.base()+".md"), "x\n\n"))
	})
	old := notesAt.Add(-time.Hour)
	cases := []struct {
		name  string
		plant func(r *notesRig)
		want  int
	}{
		{"a fresh .upgrade", func(r *notesRig) { r.write(r.base()+".upgrade", "") }, 0},
		{"an hour-old .upgrade", func(r *notesRig) {
			r.write(r.base()+".upgrade", "")
			if err := os.Chtimes(r.base()+".upgrade", old, old); err != nil {
				r.t.Fatal(err)
			}
		}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newNotesRig(t)
			c.plant(r)
			r.note("x")
			notesEq(t, "prompts", c.want, len(r.sent))
			notesEq(t, "the note landed", true, strings.Contains(r.read(r.base()+".md"), "x\n\n"))
		})
	}
}

func TestAHeldLockWarnsAndStartsNoCheck(t *testing.T) {
	r := newNotesRig(t)
	lock := r.base() + ".lock"
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lock, r.now, r.now); err != nil {
		t.Fatal(err)
	}
	// The note that holds the lock lets go once this one's take has given up: that note keeps the
	// check, so this one starts none, though the lock is free by then.
	take := r.deps.Lock
	r.deps.Lock = func(base string) error {
		err := take(base)
		_ = os.Remove(lock)
		return err
	}
	notesEq(t, "the noted line", "noted conduct-e", r.note("x"))
	notesEq(t, "the warning", []string{"warning: conduct-e was not prompted to read its inbox (" + r.base() + ".lock is held); it reads it after its wait"}, r.said)
	notesEq(t, "prompts", 0, len(r.sent))
	notesEq(t, "checks started", 0, len(r.starts))
	notesEq(t, "the note landed", true, strings.Contains(r.read(r.base()+".md"), "x\n\n"))
}

func TestAFailedPromptWarnsAndLetsTheNextNotePrompt(t *testing.T) {
	r := newNotesRig(t)
	r.fail = 1
	notesEq(t, "the noted line", "noted conduct-e", r.note("one"))
	notesEq(t, "the warning", []string{"warning: conduct-e was not prompted to read its inbox; it reads it after its wait"}, r.said)
	notesEq(t, ".woke kept", false, notesThere(r.base()+".woke"))
	notesEq(t, "the next noted line", "noted conduct-e, and prompted it to read its inbox now", r.note("two"))
	notesEq(t, "prompts", 1, len(r.sent))
}

func TestTheLaterWakeReachesThePaneThatHoldsTheNameThen(t *testing.T) {
	r := newNotesRig(t)
	r.note("one")
	r.note("two")
	// A new conduct takes the name while the check sleeps.
	sleep := r.deps.Sleep
	r.deps.Sleep = func(d time.Duration) { r.pane = "w:9"; sleep(d) }
	r.run()
	if len(r.sent) != 2 {
		t.Fatalf("want two prompts, got %d", len(r.sent))
	}
	notesEq(t, "the later wake's pane", "w:9", r.sent[1].pane)
}

func TestTheLaterCheckKeepsAnotherTokensLater(t *testing.T) {
	r := newNotesRig(t)
	r.note("one")
	r.write(r.base()+".later", "1797584401.7\n")
	r.run()
	notesEq(t, ".later", "1797584401.7\n", r.read(r.base()+".later"))
}

func TestAKilledChecksLaterIsReplaced(t *testing.T) {
	for _, c := range []struct {
		later  string
		starts int
	}{
		{"1797584219.1\n", 1}, // 181 s old: past 2 x 60 s + 60 s, so killed
		{"1797584220.1\n", 0}, // 180 s old: still pending
	} {
		r := newNotesRig(t)
		r.state = notesBusy
		r.write(r.base()+".later", c.later)
		r.note("x")
		notesEq(t, "checks started over a .later of "+c.later, c.starts, len(r.starts))
	}
}

func TestAFailedStartRemovesItsLaterAndSaysSo(t *testing.T) {
	r := newNotesRig(t)
	r.state = notesBusy
	r.deps.StartLater = func(string, string, string) error { return errors.New("no fork") }
	r.note("x")
	notesEq(t, ".later left", false, notesThere(r.base()+".later"))
	if len(r.said) != 1 || !strings.Contains(r.said[0], "later wake check did not start (no fork); removed "+r.base()+".later") {
		t.Errorf("want the failed start said, got %#v", r.said)
	}
}

func TestDueAndLeftReadTheStamp(t *testing.T) {
	r := newNotesRig(t)
	notesEq(t, "Due with no stamp", true, Due(r.deps, r.base()))
	notesEq(t, "Left with no stamp", time.Minute, Left(r.deps, r.base()))
	r.write(r.base()+".woke", "1797584380\n")
	notesEq(t, "Due 20 s after a wake", false, Due(r.deps, r.base()))
	notesEq(t, "Left 20 s after a wake", 40*time.Second, Left(r.deps, r.base()))
	r.write(r.base()+".woke", "17975843x0\n")
	notesEq(t, "Due over a stamp that is not digits", true, Due(r.deps, r.base()))
}
