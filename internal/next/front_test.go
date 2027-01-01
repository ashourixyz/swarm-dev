package next

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/collected"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// frontFiles is a project as rel path → text, under a temp root whose board is docs/.
type frontFiles map[string]string

// frontItem is a board item file's text: its front matter lines.
func frontItem(lines ...string) string { return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# x\n" }

// frontRun writes fs under a new temp project and returns Front's lines over it. An epic has a report
// when fs holds .swarm/conduct-<epic>.report.md, and Front reads .swarm/events.tsv's rows and the
// lead's holds in it (FrontLeadHolds), as next's wiring gives them.
func frontRun(t *testing.T, fs frontFiles) []string {
	t.Helper()
	root := t.TempDir()
	for rel, text := range fs {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st := store.Files{}
	o, err := unblockscan.NewOpener(unblockscan.Board{
		Reader: frontmatter.Reader{Store: st, Board: root + "/docs", ProjectDir: root},
		Planned: func(e string) (bool, error) {
			if slices.Contains(strings.Fields(fs[frontPlanned]), e) {
				return true, nil
			}
			t.Errorf("Planned(%q) was called", e)
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	records, err := FrontReadRecords(st, root+"/.swarm/state")
	if err != nil {
		t.Fatal(err)
	}
	reported := func(e string) bool { _, ok := fs[".swarm/conduct-"+e+".report.md"]; return ok }
	_, heldOnly := fs[frontHeldOnly]
	lines, err := Front(FrontBoard{Opener: o, Records: records, Reported: reported, HeldOnly: heldOnly,
		Events: FrontEventRows([]byte(fs[frontEvents])), Held: FrontLeadHolds([]byte(fs[frontEvents]))})
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

const (
	frontSt    = "docs/stories/"
	frontEp    = "docs/epics/"
	frontState = ".swarm/state/"
	frontOv    = ".swarm/board-state/stories/"
	// frontHeldOnly, as a file in a case, runs Front with HeldOnly set.
	frontHeldOnly = "held-only"
	frontEvents   = ".swarm/events.tsv"
	// frontPlanned, as a file in a case, names the epics Planned (the board's history) holds for; a
	// call for any other epic fails the case.
	frontPlanned = "planned"
	// frontConductedG is events.tsv with an ok conduct line for epic g, whose conductor has run.
	frontConductedG = "2026-12-10T09:00:00Z\tconduct\tg\t-\tok\n"
	frontFinishG    = "finish g" + FrontFinishWhy
	// frontLeadHoldS is events.tsv with swarm.sh hold --lead's line for story s, and frontReleaseS
	// with hold --release's line after it.
	frontLeadHoldS = "2026-12-14T09:00:00Z\thold\ts\tlead\tlead (the user's call)\n"
	frontReleaseS  = frontLeadHoldS + "2026-12-14T10:00:00Z\thold\ts\tlead\treleased\n"
)

// TestFront is one case per rule Front reads. If someone drops a rule, its case's lines change.
func TestFront(t *testing.T) {
	ready := frontItem("status: ready", "kind: code", "epic: e")
	cases := []struct {
		name string
		fs   frontFiles
		want []string
	}{
		{"an active epic with closed deps and no conductor record gets a conduct line", frontFiles{
			frontEp + "e.md": frontItem("status: active", "depends_on: [gone, d]"),
			frontEp + "d.md": frontItem("status: done"),
			frontSt + "s.md": ready,
		}, []string{"conduct e"}},
		{"one with a conductor record gets none", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontState + "e": "w1:p1 conductor\n",
		}, nil},
		{"a record in its tab past the first counts", frontFiles{
			frontEp + "e.md":   frontItem("status: active"),
			frontSt + "s.md":   ready,
			frontState + "e-2": "w1:p1 b1\nw1:p2 conductor\n",
		}, nil},
		{"a child epic's record is in its own tab, not its parent's", frontFiles{
			frontEp + "p.md": frontItem("status: split"),
			frontEp + "e.md": frontItem("status: active", "parent: p"),
			frontEp + "f.md": frontItem("status: active", "parent: p"),
			frontSt + "s.md": ready,
			frontSt + "t.md": frontItem("status: ready", "kind: code", "epic: f"),
			frontState + "e": "w1:p1 conductor\n",
			frontState + "p": "w1:p2 conductor\n",
		}, []string{"conduct f"}},
		{"a numbered tab named for another epic is that epic's", frontFiles{
			frontEp + "e.md":   frontItem("status: active"),
			frontEp + "e-2.md": frontItem("status: active"),
			frontSt + "s.md":   ready,
			frontSt + "t.md":   frontItem("status: ready", "kind: code", "epic: e-2"),
			frontState + "e-2": "w1:p1 conductor\n",
		}, []string{"conduct e"}},
		{"its parent is no dependency", frontFiles{
			frontEp + "p.md": frontItem("status: split"),
			frontEp + "e.md": frontItem("status: active", "parent: p", "depends_on: [p]"),
			frontSt + "s.md": ready,
		}, []string{"conduct e"}},
		{"a record naming conduct-<epic>, in any tab, counts", frontFiles{
			frontEp + "e.md":  frontItem("status: active"),
			frontSt + "s.md":  ready,
			frontState + "zz": "w1:p1 conduct-e\n",
		}, nil},
		{"an epic whose conductor left a report gets none", frontFiles{
			frontEp + "e.md":                 frontItem("status: active"),
			frontSt + "s.md":                 ready,
			".swarm/conduct-e.report.md":     "report\n",
			".swarm/conduct-other.report.md": "report\n",
		}, nil},
		{"an epic whose only ready story is under a lead hold gets none", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontEvents:      frontLeadHoldS,
		}, nil},
		{"released, it gets one", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontEvents:      frontReleaseS,
		}, []string{"conduct e"}},
		{"a held story leaves its epic's other ready story to count", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontSt + "t.md": ready,
			frontEvents:      frontLeadHoldS,
		}, []string{"conduct e"}},
		{"a builder's record, another epic's conductor, a codex brief and e-x are no record of its", frontFiles{
			frontEp + "e.md":              frontItem("status: active"),
			frontSt + "s.md":              ready,
			frontState + "e":              "w1:p1 s\nw1:p8 conduct-ee\n",
			frontState + "e-x":            "w1:p2 conductor\n",
			frontState + "ee":             "w1:p3 conductor\n",
			frontState + "brief-e.md":     "w1:p4 conductor\n",
			frontState + "e-3":            "conductor\n",
			frontState + "watch-seen.tmp": "w1:p7 conductor\n",
		}, []string{"conduct e"}},
		{"one with an open dependency epic gets none", frontFiles{
			frontEp + "e.md": frontItem("status: active", "depends_on: [d]"),
			frontEp + "d.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontSt + "t.md": frontItem("status: ready", "epic: d"),
			frontState + "d": "w1:p1 conductor\n",
		}, nil},
		{"a dependency that is no slug is open", frontFiles{
			frontEp + "e.md": frontItem("status: active", "depends_on: [user:sign-off]"),
			frontSt + "s.md": ready,
		}, nil},
		{"an epic that is not active gets none", frontFiles{
			frontEp + "e.md": frontItem("status: later"),
			frontSt + "s.md": ready,
		}, nil},
		{"an epic its board state makes active counts", frontFiles{
			frontEp + "e.md":             frontItem("status: later"),
			".swarm/board-state/epics/e": "status: active\n",
			frontSt + "s.md":             ready,
		}, []string{"conduct e"}},
		{"an epic with no ready story an agent builds gets none", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontEp + "f.md": frontItem("status: active"),
			frontSt + "s.md": frontItem("status: blocked", "kind: code", "epic: f"),
			frontSt + "r.md": frontItem("status: review", "kind: code", "epic: f"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: f"),
			frontSt + "v.md": frontItem("status: ready", "kind: verify", "epic: f"),
		}, []string{
			"lead l is ready and holds f, exit: do its steps, then swarm.sh finish l",
			"lead v is ready and holds f, exit: do its steps, then swarm.sh finish v",
		}},
		{"a ready story with no kind:, or a docs one, is an agent's", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontEp + "f.md": frontItem("status: active"),
			frontSt + "s.md": frontItem("status: ready", "epic: e"),
			frontSt + "t.md": frontItem("status: ready", "kind: docs", "epic: f"),
		}, []string{"conduct e", "conduct f"}},
		{"every epic that can start gets its own line, and one whose conductor runs gets none", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active"),
			frontEp + "c.md":  frontItem("status: active"),
			frontSt + "a1.md": frontItem("status: ready", "kind: code", "epic: a"),
			frontSt + "b1.md": frontItem("status: ready", "kind: code", "epic: b"),
			frontSt + "c1.md": frontItem("status: ready", "kind: code", "epic: c"),
			frontState + "c":  "w1:p1 conductor\n",
		}, []string{"conduct a", "conduct b"}},
		{"a held story gets a held line, from its board state", frontFiles{
			frontSt + "h.md":    frontItem("status: ready", "kind: lead"),
			frontOv + "h":       "kind: lead\nheld_for: top-rung\n",
			frontSt + "free.md": frontItem("status: ready", "kind: code"),
		}, []string{"held h (top-rung), exit: swarm.sh reset h <reason>"}},
		{"with HeldOnly (a red main's fix-main is due) only the held lines come", frontFiles{
			frontSt + "a.md": frontItem("status: ready", "kind: lead", "held_for: paused"),
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontHeldOnly:    "",
		}, []string{"held a (paused), exit: swarm.sh reset a <reason>"}},
		{"an active epic with no story left, once conducted, gets a finish line after the conduct lines, before the held lines", frontFiles{
			frontSt + "a.md": frontItem("status: ready", "kind: lead", "held_for: paused"),
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontEp + "g.md": frontItem("status: active"),
			frontEvents:      frontConductedG,
		}, []string{"conduct e", frontFinishG, "held a (paused), exit: swarm.sh reset a <reason>"}},
		{"an ok conduct line with a detail counts, and its epic's board state makes it active", frontFiles{
			frontEp + "g.md":             frontItem("status: later"),
			".swarm/board-state/epics/g": "status: active\n",
			frontEvents:                  "2026-12-10T09:00:00Z\tconduct\tg\t-\tok (started) ~~ pane=w1:p1\n",
		}, []string{frontFinishG}},
		{"an epic with a story left gets no finish line, whatever the story's status", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontEp + "h.md": frontItem("status: active"),
			frontSt + "s.md": frontItem("status: done", "kind: code", "epic: g"),
			frontSt + "l.md": frontItem("status: blocked", "kind: code", "epic: h"),
			frontEvents:      frontConductedG + "2026-12-10T09:00:00Z\tconduct\th\t-\tok\n",
		}, nil},
		{"an epic whose planned stories have all merged gets a finish line though a follow-up (an after: lead story of it) is left", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontSt + "f.md": frontItem("status: blocked", "kind: lead", "epic: g", "after: [g]"),
			frontEvents:      frontConductedG,
			frontPlanned:     "g",
		}, []string{frontFinishG}},
		{"an after: story holds the finish when it is no lead story or its after: names another epic", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontEp + "h.md": frontItem("status: active"),
			frontSt + "c.md": frontItem("status: blocked", "kind: code", "epic: g", "after: g"),
			frontSt + "o.md": frontItem("status: blocked", "kind: lead", "epic: h", "after: g"),
			frontEvents:      frontConductedG + "2026-12-10T09:00:00Z\tconduct\th\t-\tok\n",
		}, nil},
		{"an epic nobody conducted gets no finish line: it is not planned yet", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontEvents: "2026-12-10T09:00:00Z\tconduct\tg\t-\trefused: no story\n" +
				"2026-12-10T09:00:00Z\tconduct\tgg\t-\tok\n2026-12-10T09:00:00Z\tclose\tg\t-\tok\n",
		}, nil},
		{"an epic with a child epic gets no finish line", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontEp + "c.md": frontItem("status: later", "parent: g"),
			frontEvents:      frontConductedG,
		}, nil},
		{"an epic whose conductor is at work gets no finish line", frontFiles{
			frontEp + "g.md":  frontItem("status: active"),
			frontState + "zz": "w1:p1 conduct-g\n",
			frontEvents:       frontConductedG,
		}, nil},
		{"an epic whose conductor's tab is there gets no finish line", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontState + "g": "w1:p1 conductor\n",
			frontEvents:      frontConductedG,
		}, nil},
		{"an epic whose conductor's report waits to be collected gets no finish line", frontFiles{
			frontEp + "g.md":             frontItem("status: active"),
			".swarm/conduct-g.report.md": "report\n",
			frontEvents:                  frontConductedG,
		}, nil},
		{"an epic that is not active gets no finish line", frontFiles{
			frontEp + "g.md": frontItem("status: review"),
			frontEvents:      frontConductedG,
		}, nil},
		{"a split epic with no child epic left gets a finish line, with no conduct line in events.tsv", frontFiles{
			frontEp + "g.md": frontItem("status: split"),
			frontEp + "h.md": frontItem("status: active", "parent: other"),
			frontSt + "s.md": frontItem("status: blocked", "kind: code", "epic: h"),
		}, []string{"finish g: no child epic left on the board"}},
		{"a split epic with a child epic on the board gets none, whatever the child's status", frontFiles{
			frontEp + "g.md": frontItem("status: split"),
			frontEp + "c.md": frontItem("status: done", "parent: g"),
			frontEp + "h.md": frontItem("status: split"),
			frontEp + "d.md": frontItem("status: later", "parent: h"),
		}, nil},
		{"a split epic with a story on the board gets none, whatever the story's status", frontFiles{
			frontEp + "g.md": frontItem("status: split"),
			frontSt + "s.md": frontItem("status: done", "kind: code", "epic: g"),
			frontEp + "h.md": frontItem("status: split"),
			frontSt + "l.md": frontItem("status: blocked", "kind: lead", "epic: h"),
		}, nil},
		{"with HeldOnly a split epic's finish line is left out too", frontFiles{
			frontEp + "g.md": frontItem("status: split"),
			frontHeldOnly:    "",
		}, nil},
		{"with HeldOnly the finish lines are left out too", frontFiles{
			frontEp + "g.md": frontItem("status: active"),
			frontEvents:      frontConductedG,
			frontHeldOnly:    "",
		}, nil},
		{"a ready lead story names the epics that wait on it, directly, through a parent and down a chain", frontFiles{
			frontEp + "c.md":     frontItem("status: active", "parent: p"),
			frontEp + "d.md":     frontItem("status: done", "depends_on: [c]"),
			frontEp + "p.md":     frontItem("status: split"),
			frontEp + "q.md":     frontItem("status: later", "depends_on: [p]"),
			frontEp + "r.md":     frontItem("status: draft", "depends_on: [q]"),
			frontEp + "s.md":     frontItem("status: active", "depends_on: [l]"),
			frontEp + "u.md":     frontItem("status: active", "depends_on: [other]"),
			frontEp + "v.md":     frontItem("status: active", "parent: c", "depends_on: [c]"),
			frontSt + "l.md":     frontItem("status: ready", "kind: lead", "epic: c"),
			frontSt + "other.md": frontItem("status: blocked", "kind: code"),
		}, []string{"lead l is ready and holds c p q r s, exit: do its steps, then swarm.sh finish l"}},
		{"an epic with a story that waits on the lead story waits too, and so does one after it", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active"),
			frontEp + "c.md":  frontItem("status: active"),
			frontEp + "z.md":  frontItem("status: later", "depends_on: [b]"),
			frontEp + "y.md":  frontItem("status: active"),
			frontSt + "l.md":  frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "b1.md": frontItem("status: blocked", "kind: code", "epic: b", "depends_on: [l]"),
			frontSt + "l2.md": frontItem("status: ready", "kind: lead"),
			frontSt + "c1.md": frontItem("status: blocked", "kind: code", "epic: c", "depends_on: [l2]"),
			frontSt + "y1.md": frontItem("status: done", "kind: code", "epic: y", "depends_on: [l]"),
		}, []string{
			"lead l is ready and holds a b z (1 agent story waits on it), exit: do its steps, then swarm.sh finish l",
			"lead l2 is ready and holds c (1 agent story waits on it), exit: do its steps, then swarm.sh finish l2",
		}},
		{"a story whose epic waits on the lead story waits too, and so does an epic after that story", frontFiles{
			frontEp + "a.md": frontItem("status: active"),
			frontEp + "b.md": frontItem("status: active", "depends_on: [a]"),
			frontEp + "c.md": frontItem("status: active", "depends_on: [s]"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "s.md": frontItem("status: blocked", "kind: code", "epic: b"),
		}, []string{"lead l is ready and holds a b c (1 agent story waits on it), exit: do its steps, then swarm.sh finish l"}},
		{"an after: story that waits on the lead story holds up no epic", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active"),
			frontSt + "l.md":  frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "ba.md": frontItem("status: blocked", "kind: lead", "epic: b", "after: [b]", "depends_on: [l]"),
			frontSt + "bc.md": frontItem("status: ready", "kind: code", "epic: b"),
		}, []string{"conduct b", "lead l is ready and holds a, exit: do its steps, then swarm.sh finish l"}},
		{"an after: story waits when its own epic does, and so do the epics after it", frontFiles{
			frontEp + "a.md":      frontItem("status: active"),
			frontEp + "b.md":      frontItem("status: active", "depends_on: [post-a]"),
			frontSt + "l.md":      frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "post-a.md": frontItem("status: ready", "kind: lead", "epic: a", "after: [a]"),
		}, []string{"lead l is ready and holds a b, exit: do its steps, then swarm.sh finish l"}},
		{"an after: that names another epic is ignored", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: e", "after: [other]"),
			frontSt + "m.md": frontItem("status: ready", "kind: lead", "epic: e", "after: []"),
		}, []string{
			"lead l is ready and holds e, exit: do its steps, then swarm.sh finish l",
			"lead m is ready and holds e, exit: do its steps, then swarm.sh finish m",
		}},
		{"a lead story that holds only epics the user holds gets no line", frontFiles{
			frontEp + "ed.md": frontItem("status: draft"),
			frontEp + "el.md": frontItem("status: later", "depends_on: [ed]"),
			frontSt + "l.md":  frontItem("status: ready", "kind: lead"),
			frontSt + "x.md":  frontItem("status: blocked", "kind: code", "epic: ed", "depends_on: [l]"),
		}, nil},
		{"a lead story whose own or epic's dependencies are open gets no line", frontFiles{
			frontEp + "d.md": frontItem("status: active"),
			frontEp + "e.md": frontItem("status: active", "depends_on: [d]"),
			frontEp + "f.md": frontItem("status: active"),
			frontSt + "t.md": frontItem("status: blocked", "kind: code", "epic: d"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: e"),
			frontSt + "m.md": frontItem("status: ready", "kind: lead", "epic: f", "depends_on: [t]"),
		}, nil},
		{"an after: story whose epic counts as done holds the epics after it", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active", "depends_on: [l]"),
			frontEp + "g.md":  frontItem("status: active", "depends_on: [m]"),
			frontSt + "a1.md": frontItem("status: done", "kind: code", "epic: a"),
			frontSt + "l.md":  frontItem("status: ready", "kind: lead", "epic: a", "after: [a]"),
			frontSt + "m.md":  frontItem("status: ready", "kind: lead", "epic: gone", "after: [gone]"),
		}, []string{
			"lead l is ready and holds b, exit: do its steps, then swarm.sh finish l",
			"lead m is ready and holds g, exit: do its steps, then swarm.sh finish m",
		}},
		{"a lead story's board state readies it", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "l.md": frontItem("status: blocked", "kind: lead", "epic: e"),
			frontOv + "l":    "status: ready\n",
		}, []string{"lead l is ready and holds e, exit: do its steps, then swarm.sh finish l"}},
		{"no lead line for a lead story blocked, after:, escalated, held, in a held epic or holding nothing", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontEp + "g.md": frontItem("status: later"),
			frontEp + "h.md": frontItem("status: draft"),
			frontSt + "b.md": frontItem("status: blocked", "kind: lead", "epic: e", "depends_on: [x]"),
			frontSt + "a.md": frontItem("status: ready", "kind: lead", "epic: e", "after: [e]"),
			frontSt + "x.md": frontItem("status: ready", "kind: lead", "epic: e", "escalated_from: code"),
			frontSt + "k.md": frontItem("status: ready", "kind: lead", "epic: e", "held_for: paused"),
			frontSt + "m.md": frontItem("status: ready", "kind: lead", "epic: g"),
			frontSt + "n.md": frontItem("status: ready", "kind: lead", "epic: h"),
			frontSt + "o.md": frontItem("status: ready", "kind: lead"),
			frontSt + "w.md": frontItem("status: ready", "kind: lead", "epic: gone"),
		}, []string{"held k (paused), exit: swarm.sh reset k <reason>"}},
		{"with HeldOnly the lead lines come too", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: e"),
			frontHeldOnly:    "",
		}, []string{"lead l is ready and holds e, exit: do its steps, then swarm.sh finish l"}},
		{"lead lines come after the conduct and held lines", frontFiles{
			frontSt + "a.md": frontItem("status: ready", "kind: lead", "held_for: paused"),
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: e"),
		}, []string{"conduct e", "held a (paused), exit: swarm.sh reset a <reason>", "lead l is ready and holds e, exit: do its steps, then swarm.sh finish l"}},
		{"conduct lines come before held lines", frontFiles{
			frontSt + "a.md": frontItem("status: ready", "kind: lead", "held_for: paused"),
			frontEp + "e.md": frontItem("status: active"),
			frontSt + "s.md": ready,
		}, []string{"conduct e", "held a (paused), exit: swarm.sh reset a <reason>"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := frontRun(t, c.fs); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Front = %q, want %q", got, c.want)
			}
		})
	}
}

// TestFrontReadRecordsNoFolder: a project with no .swarm/state has no records, and no error. If
// someone fails the read on a missing folder, next on a new project warns on every run.
func TestFrontReadRecordsNoFolder(t *testing.T) {
	r, err := FrontReadRecords(store.Files{}, t.TempDir()+"/.swarm/state")
	if err != nil || len(r.Tabs) != 0 || len(r.Names) != 0 {
		t.Errorf("FrontReadRecords = %v, %v; want no records and no error", r, err)
	}
}

// TestFrontReportOutstanding is report_collected's rule, negated. If someone counts a report as
// collected by any close, or by one before the report, a report waiting on the lead is hidden and
// next names a conductor for its epic; if someone counts none, a collected report hides the epic.
func TestFrontReportOutstanding(t *testing.T) {
	const at = "2026-12-01T10:00:00Z"
	row := func(when, kind, name, outcome string) string {
		return when + "\t" + kind + "\t" + name + "\t-\t" + outcome + "\n"
	}
	cases := []struct {
		name   string
		events string
		want   bool
	}{
		{"no line: outstanding", "", true},
		{"an ok close after the report collects it", row("2026-12-01T10:05:00Z", "close", "conduct-e", "ok"), false},
		{"an ok close with a key=value tail collects it", row("2026-12-01T10:05:00Z", "close", "conduct-e", "ok ~~ pane=w:1"), false},
		{"a close at the report's second collects it", row(at, "close:collect", "conduct-e", "ok"), false},
		{"a close-when-idle that closed it collects it", row("2026-12-01T10:05:00Z", "close-when-idle", "conduct-e", "closed after 3 polls"), false},
		{"a close before the report does not", row("2026-12-01T09:59:59Z", "close", "conduct-e", "ok"), true},
		{"a refused close does not", row("2026-12-01T10:05:00Z", "close", "conduct-e", "refused: working"), true},
		{"another conductor's close does not", row("2026-12-01T10:05:00Z", "close", "conduct-ee", "ok"), true},
		{"a closer kind's line does not", row("2026-12-01T10:05:00Z", "closed", "conduct-e", "ok"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FrontReportOutstanding([]byte(c.events), "conduct-e", at); got != c.want {
				t.Errorf("FrontReportOutstanding = %v, want %v", got, c.want)
			}
		})
	}
}

// TestFrontUncollected is the idle line for a conductor's report the lead has not collected. If someone
// drops the line, prints it for a collected report, loses the report's time, or names no report path or
// close in its exit, a case goes red.
func TestFrontUncollected(t *testing.T) {
	at := time.Date(2026, 12, 7, 17, 34, 5, 0, time.FixedZone("x", 3600))
	reports := []collected.Report{{Conductor: "conduct-e", File: "/p/.swarm/conduct-e.report.md", Time: at}}
	idle := "idle: conductor conduct-e has reported (2026-12-07T16:34:05Z), exit: read /p/.swarm/conduct-e.report.md and relay it, then swarm.sh close conduct-e"
	held := "held h (paused), exit: swarm.sh reset h <reason>"
	cases := []struct {
		name     string
		events   string
		heldOnly bool
		want     []string
	}{
		{"a report with no close since gets an idle line with its time, after the held lines", "", false, []string{held, idle}},
		{"a close before the report does not collect it", "2026-12-07T16:34:04Z\tclose\tconduct-e\t-\tok\n", false, []string{held, idle}},
		{"an ok close since the report collects it: no idle line", "x\ty\n2026-12-07T16:40:00Z\tclose\tconduct-e\t-\tok ~~ version=0.40.0\n", false, []string{held}},
		{"HeldOnly keeps the idle line", "", true, []string{held, idle}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, frontSt), 0o755); err != nil {
				t.Fatal(err)
			}
			h := frontItem("status: ready", "kind: lead", "held_for: paused")
			if err := os.WriteFile(filepath.Join(root, frontSt, "h.md"), []byte(h), 0o644); err != nil {
				t.Fatal(err)
			}
			o, err := unblockscan.NewOpener(unblockscan.Board{Reader: frontmatter.Reader{Store: store.Files{}, Board: root + "/docs", ProjectDir: root}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := Front(FrontBoard{Opener: o, Reported: func(string) bool { return false }, HeldOnly: c.heldOnly,
				Reports: reports, Events: FrontEventRows([]byte(c.events))})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Front = %q, want %q", got, c.want)
			}
		})
	}
}

// TestFrontConductAfterReport is the conduct line for an epic whose conductor reported while a story
// of it was blocked, and the story turned ready since. If someone drops the rule, the first case loses
// its conduct line, and the lead collects the report with nobody to build the ready story. If someone
// counts a story ready before the report, one under the lead's hold, or one another conductor still
// runs for, a case gains a conduct line that starts a conductor with nothing new to do.
func TestFrontConductAfterReport(t *testing.T) {
	at := time.Date(2026, 12, 14, 10, 0, 0, 500_000_000, time.UTC) // the report, part way through its second
	// idle is the report's idle line; its <file> stands in for the case's report path.
	const idle = "idle: conductor conduct-e has reported (2026-12-14T10:00:00Z), exit: read <file> and relay it, then swarm.sh close conduct-e"
	held := "held h (paused), exit: swarm.sh reset h <reason>"
	row := func(when, cmd, target, outcome string) string {
		return when + "\t" + cmd + "\t" + target + "\tw1:p2\t" + outcome + " ~~ version=0.47.3\n"
	}
	after := row("2026-12-14T10:00:01Z", "unblock", "s", "ok")
	cases := []struct {
		name     string
		events   string
		report   bool // e's conductor left a report the lead has not collected
		heldOnly bool
		want     []string
		drive    []string // FrontConducts: the epics the drive starts a conductor for
	}{
		{"a story readied a second after the report: its conduct line follows the idle line", after, true, false,
			[]string{"conduct f", held, idle, "conduct e"}, []string{"e", "f"}},
		{"a story readied before the report: no conduct line", row("2026-12-14T09:59:59Z", "unblock", "s", "ok"), true, false,
			[]string{"conduct f", held, idle}, []string{"f"}},
		{"a story readied in the report's own second: no conduct line, as it may have come first",
			row("2026-12-14T10:00:00Z", "unblock", "s", "ok"), true, false, []string{"conduct f", held, idle}, []string{"f"}},
		{"a story readied after the report but under the lead's hold: no conduct line",
			after + row("2026-12-14T10:00:02Z", "hold", "s", "lead (waits on the user)"), true, false, []string{"conduct f", held, idle}, []string{"f"}},
		{"a lead hold released again counts the story", after + row("2026-12-14T10:00:02Z", "hold", "s", "lead (x)") +
			row("2026-12-14T10:00:03Z", "hold", "s", "released"), true, false, []string{"conduct f", held, idle, "conduct e"}, []string{"e", "f"}},
		{"a reset:held after the report readies it too", row("2026-12-14T10:05:00Z", "reset:held", "s", "ok (lifted)"), true, false,
			[]string{"conduct f", held, idle, "conduct e"}, []string{"e", "f"}},
		{"an unblock that failed readies nothing", row("2026-12-14T10:05:00Z", "unblock", "s", "unblock: stopped after 180s"), true, false,
			[]string{"conduct f", held, idle}, []string{"f"}},
		{"a story of another epic readied after the report: no conduct line for e",
			row("2026-12-14T10:05:00Z", "unblock", "t", "ok"), true, false, []string{"conduct f", held, idle}, []string{"f"}},
		{"HeldOnly leaves the conduct line out and keeps the idle line", after, true, true, []string{held, idle}, []string{"e", "f"}},
		{"a conductor with a record and no report still holds its epic", after, false, false, []string{"conduct f", held}, []string{"f"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			files := frontFiles{
				frontEp + "e.md":    frontItem("status: active"),
				frontEp + "f.md":    frontItem("status: active"),
				frontSt + "s.md":    frontItem("status: ready", "kind: code", "epic: e"),
				frontSt + "t.md":    frontItem("status: ready", "kind: code", "epic: f"),
				frontSt + "h.md":    frontItem("status: ready", "kind: lead", "held_for: paused"),
				frontState + "e":    "w1:p1 conductor\n", // the reported conductor's record stays until it is closed
				".swarm/events.tsv": c.events,
			}
			for rel, text := range files {
				p := filepath.Join(root, rel)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			st := store.Files{}
			o, err := unblockscan.NewOpener(unblockscan.Board{Reader: frontmatter.Reader{Store: st, Board: root + "/docs", ProjectDir: root}})
			if err != nil {
				t.Fatal(err)
			}
			records, err := FrontReadRecords(st, root+"/.swarm/state")
			if err != nil {
				t.Fatal(err)
			}
			var reports []collected.Report
			if c.report {
				reports = []collected.Report{{Conductor: "conduct-e", File: root + "/.swarm/conduct-e.report.md", Time: at}}
			}
			b := FrontBoard{Opener: o, Records: records, Reported: func(e string) bool { return c.report && e == "e" },
				HeldOnly: c.heldOnly, Reports: reports, Events: FrontEventRows([]byte(c.events))}
			got, err := Front(b)
			if err != nil {
				t.Fatal(err)
			}
			for i, l := range got {
				got[i] = strings.Replace(l, root+"/.swarm/conduct-e.report.md", "<file>", 1)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Front = %q, want %q", got, c.want)
			}
			// The drive starts what FrontConducts names, whatever HeldOnly says.
			epics, err := FrontConducts(b)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(epics, c.drive) {
				t.Errorf("FrontConducts = %q, want %q", epics, c.drive)
			}
		})
	}
}
