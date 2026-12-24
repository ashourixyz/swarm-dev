package leadagents

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// queueProduce is record.sh's produce: the producer's out lines, then its die or rc status.
func (f *stuckFake) queueProduce(p string) ([]string, int) {
	var lines []string
	for _, v := range f.all("out") {
		if k, l, _ := strings.Cut(v, " "); k == p {
			lines = append(lines, l)
		}
	}
	for _, key := range []string{"die", "rc"} {
		if v := f.value(key, p); v != "" {
			rc, _ := strconv.Atoi(v)
			return lines, rc
		}
	}
	return lines, 0
}

// queueProducer is a producer that logs call and gives p's lines.
func (f *stuckFake) queueProducer(call, p string) QueueProducer {
	return func() ([]string, int) { f.log(call); return f.queueProduce(p) }
}

func (f *stuckFake) queueStory(story string) string {
	return strings.TrimSuffix(filepath.Base(story), ".md")
}

// queueDeps answers lead_queue's reads as record.sh's stubs do.
func (f *stuckFake) queueDeps() QueueDeps {
	board := f.root + "/board/stories"
	return QueueDeps{
		Store: store.Files{}, LeadSeen: f.root + "/.swarm/lead/seen",
		Warn: func(line string) { f.stderr.WriteString(line + "\n") },
		Holds: func(quiet bool) (string, int) {
			f.log("holds")
			f.holds++
			if fails, _ := strconv.Atoi(f.rest("holds-fail")); f.holds <= fails {
				if !quiet {
					f.stderr.WriteString("protected_holds: cannot read the holds\n")
				}
				rc := 1
				if v := f.rest("holds-rc"); v != "" {
					rc, _ = strconv.Atoi(v)
				}
				return "", rc
			}
			return strings.Join(f.all("holds"), "\n"), 0
		},
		Stories: func() []string {
			f.log("board stories")
			m, _ := filepath.Glob(board + "/*.md")
			return m
		},
		HeldFor: func(story string) (string, int) {
			f.log("get_fm " + f.rel(story) + " held_for")
			if v := f.value("heldfor-fail", f.queueStory(story)); v != "" {
				rc, _ := strconv.Atoi(v)
				return "", rc
			}
			b, _ := os.ReadFile(story)
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "held_for:"); ok {
					return strings.TrimLeft(v, " "), 0
				}
			}
			return "", 0
		},
		Escalated: func(story string) bool {
			f.log("escalated " + f.rel(story))
			return f.value("escalated", f.queueStory(story)) != ""
		},
		Review: func(holds string) ([]string, int) {
			f.log("review " + strings.ReplaceAll(holds+"\n", "\n", "|"))
			return f.queueProduce("review")
		},
		Idle: func(tail string) ([]string, error) {
			f.log("idle " + tail)
			if f.has("idle-fail") {
				return nil, errors.New("warning: the idle check failed (touches_rows.py --idle); " + tail)
			}
			lines, _ := f.queueProduce("idle")
			return lines, nil
		},
		NoAgent:    f.queueProducer("noagent record", "noagent"),
		Stop:       f.queueProducer("stop", "stop"),
		ReviewIdle: f.queueProducer("review-idle", "review-idle"),
		Plans:      f.queueProducer("plans", "plans"),
		Stuck: func() (Stuck, int) {
			f.log("stuck")
			var prs []string
			if v := f.rest("stuck-prs"); v != "" {
				prs = strings.Split(v, " ")
			}
			lines, rc := f.queueProduce("stuck")
			return Stuck{Lines: lines, PRs: prs}, rc
		},
		PRs: func(stuck, _ []string) ([]string, int) {
			call := "prs"
			for _, u := range stuck {
				call += " " + u
			}
			f.log(call)
			return f.queueProduce("prs")
		},
		QueueDropped: f.queueProducer("queue-dropped", "queue-dropped"),
		Restack:      f.queueProducer("restack", "restack"),
		MainRed:      f.queueProducer("main-red", "main-red"),
		Reported:     f.queueProducer("reported", "reported"),
		Sign:         f.queueProducer("sign", "sign"),
		Unpushed:     f.queueProducer("unpushed", "unpushed"),
		// No bash recorded an idle-builder: line, so it gives none and logs no call.
		IdleBuilder: func([]string) ([]string, int) { return nil, 0 },
		// No bash recorded a note: line, so the real read runs here and logs no call: a case with no
		// .swarm/inbox/to-lead-*.md gives none.
		ToLead: func() ([]string, int) { return ToLeadLines(store.Files{}, f.root), 0 },
	}
}

// TestQueueSlugIsBasename goes red if queueSlug names a story other than `basename <file> .md` does:
// the folder and the .md dropped, and a file named only .md kept whole.
func TestQueueSlugIsBasename(t *testing.T) {
	for in, want := range map[string]string{"/b/stories/a.md": "a", "a.md": "a", "/b/stories/.md": ".md", "/b/x.txt": "x.txt"} {
		if got := queueSlug(in); got != want {
			t.Errorf("queueSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestQueueSeenKeepsPrefix goes red if queueSeen keeps a line of LEAD_SEEN other than grep '^idle: '
// does, or fails on a file that is not there.
func TestQueueSeenKeepsPrefix(t *testing.T) {
	p := filepath.Join(t.TempDir(), "seen")
	if err := os.WriteFile(p, []byte("idle: a\nstuck: x idle: b\nidle: c"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := queueSeen(store.Files{}, p, queueIdle); !slices.Equal(got, []string{"idle: a", "idle: c"}) {
		t.Errorf("queueSeen = %q, want the two idle: lines", got)
	}
	if got := queueSeen(store.Files{}, p+".gone", queueIdle); got != nil {
		t.Errorf("queueSeen of no file = %q, want none", got)
	}
}

// queueToLeadDeps is a queue with no line from any producer but the notes to the lead under root.
func queueToLeadDeps(root string) QueueDeps {
	none := func() ([]string, int) { return nil, 0 }
	return QueueDeps{
		Store: store.Files{}, LeadSeen: root + "/.swarm/lead/seen", Warn: func(string) {},
		Holds:     func(bool) (string, int) { return "", 0 },
		Stories:   func() []string { return nil },
		HeldFor:   func(string) (string, int) { return "", 0 },
		Escalated: func(string) bool { return false },
		Review:    func(string) ([]string, int) { return nil, 0 },
		Idle:      func(string) ([]string, error) { return nil, nil },
		NoAgent:   none, Stop: none, ReviewIdle: none, Plans: none,
		Stuck:        func() (Stuck, int) { return Stuck{}, 0 },
		PRs:          func(_, _ []string) ([]string, int) { return nil, 0 },
		QueueDropped: none, Restack: none, MainRed: none, Reported: none, Sign: none, Unpushed: none,
		IdleBuilder: func([]string) ([]string, int) { return nil, 0 },
		ToLead:      func() ([]string, int) { return ToLeadLines(store.Files{}, root), 0 },
	}
}

// queueToLeadNote writes the note .swarm/inbox/to-lead-<name>.md under root and gives its path.
func queueToLeadNote(t *testing.T, root, name, text string) string {
	t.Helper()
	dir := filepath.Join(root, ".swarm", "inbox")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "to-lead-"+name+".md")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestQueueToLeadNotes goes red if the queue leaves out the conductors' notes to the lead (the ToLead
// producer dropped from Queue's list), or if a note's line does not name its file and its first line
// with text: a heading after blank lines, spaces cut, a note with no text saying so. A conductor's own
// inbox, which the lead writes to it, gives no line.
func TestQueueToLeadNotes(t *testing.T) {
	root := t.TempDir()
	a := queueToLeadNote(t, root, "e-refused", "\n  \n  # story x was refused  \nmore\n")
	b := queueToLeadNote(t, root, "e-wait", "needs the user's go\n")
	empty := queueToLeadNote(t, root, "f-blank", " \n\n")
	if err := os.WriteFile(filepath.Join(root, ".swarm", "inbox", "conduct-e.md"), []byte("a note to the conductor\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, rc := Queue(queueToLeadDeps(root))
	want := []string{
		"note: " + a + ": # story x was refused, exit: read it, then delete it",
		"note: " + b + ": needs the user's go, exit: read it, then delete it",
		"note: " + empty + ": (the note has no text), exit: read it, then delete it",
	}
	if rc != 0 || !slices.Equal(lines, want) {
		t.Errorf("Queue = %q, %d, want %q, 0", lines, rc, want)
	}
}

// TestQueueToLeadOnce goes red if a note already reported would wake the lead again before it changes,
// or not again once its first line changes or it comes back after a delete. wait --lead prints only a
// line its last poll did not see (lead_wake's LEAD_SEEN check), so a note is reported once when its
// line is the same on every poll, and again when the line differs.
func TestQueueToLeadOnce(t *testing.T) {
	root := t.TempDir()
	p := queueToLeadNote(t, root, "e-refused", "story x was refused\n")
	poll := func() []string { lines, _ := Queue(queueToLeadDeps(root)); return lines }
	first := poll()
	if len(first) != 1 {
		t.Fatalf("the first poll gave %q, want one note: line", first)
	}
	if again := poll(); !slices.Equal(again, first) {
		t.Errorf("a second poll over the same note gave %q, want the first poll's %q, so wait --lead prints nothing new", again, first)
	}
	queueToLeadNote(t, root, "e-refused", "story x was refused again\n")
	if changed := poll(); len(changed) != 1 || changed[0] == first[0] {
		t.Errorf("a poll after the note changed gave %q, want one line other than %q", changed, first)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if gone := poll(); gone != nil {
		t.Errorf("a poll after the lead deleted the note gave %q, want none", gone)
	}
}

// If Queue handed the PR lines the stuck URLs alone, or the unsettled set in the stuck URLs' place, a
// conflict no earlier heads pass read would print its conflict: line, or a stuck PR would print one
// beside its stuck: line: this goes red.
func TestQueueHandsUnsettledToPRs(t *testing.T) {
	d := queueToLeadDeps(t.TempDir())
	d.Stuck = func() (Stuck, int) {
		return Stuck{Lines: []string{"stuck: a"}, PRs: []string{"u1"}, Unsettled: []string{"u2"}}, 0
	}
	var gotStuck, gotUnsettled []string
	d.PRs = func(stuck, unsettled []string) ([]string, int) {
		gotStuck, gotUnsettled = stuck, unsettled
		return nil, 0
	}
	if _, rc := Queue(d); rc != 0 {
		t.Fatalf("Queue ended %d, want 0", rc)
	}
	if !slices.Equal(gotStuck, []string{"u1"}) || !slices.Equal(gotUnsettled, []string{"u2"}) {
		t.Errorf("PRs was given stuck %q, unsettled %q; want [u1], [u2]", gotStuck, gotUnsettled)
	}
}

// TestQueueIdleBuilder is lead-idle-builder's Done when (2): the idle-builder: lines run after the stuck:
// and unpushed: lines and before the note: lines, and get the slugs those lines named, so a builder one
// of them names gets only that line. It goes red if the producer is left out of the queue, runs out of
// that place, or is handed no slugs.
func TestQueueIdleBuilder(t *testing.T) {
	stuck := "stuck: fix-it https://github.com/o/r/pull/1 (findings pending 60 min), exit: swarm.sh tell fix-it resume <file>"
	unpushed := "unpushed: fix-it (codex clean 60 min ago, nothing pushed), exit: x"
	other := "unpushed: other (codex clean 60 min ago, nothing pushed), exit: x"
	cases := map[string]struct {
		stuck, unpushed []string
		want            []string
	}{
		"named by none":     {unpushed: []string{other}, want: []string{other, idlebuilderTestLine}},
		"named by stuck":    {stuck: []string{stuck}, want: []string{stuck}},
		"named by unpushed": {unpushed: []string{unpushed}, want: []string{unpushed}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			queueToLeadNote(t, root, "e-x", "a note\n")
			note := ToLeadLines(store.Files{}, root)
			f := idlebuilderNewFake(t)
			idlebuilderWrite(t, f.record(), idlebuilderRec(idlebuilderTestOwn, idlebuilderTestNow-idlebuilderTestDue))
			d := queueToLeadDeps(root)
			d.Stuck = func() (Stuck, int) { return Stuck{Lines: c.stuck}, 0 }
			d.Unpushed = func() ([]string, int) { return c.unpushed, 0 }
			d.IdleBuilder = func(named []string) ([]string, int) { f.named = named; return f.poll(), 0 }
			got, code := Queue(d)
			if want := append(c.want, note...); code != 0 || !slices.Equal(got, want) {
				t.Errorf("Queue = %q, %d; want %q, 0", got, code, want)
			}
		})
	}
}
