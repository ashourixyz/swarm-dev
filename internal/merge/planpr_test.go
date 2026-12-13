package merge

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// planFake is HLDLookups for the plan-PR tests. HLDDue, EpicsLast and Grants answer from its maps, keyed
// by the HLD file, or fail with its errors. HLDTop, HLDLines, EpicLinks and FrontMatter are small Go
// copies of hld_top, hld_lines, epic_links and get_fm, enough for these files. It logs the lines each
// EpicLinks call got and each Grants call.
type planFake struct {
	due       map[string]string
	dueErr    error
	last      map[string]bool
	lastErr   error
	grants    map[string][]string
	grantsErr error
	links     [][]string
	grantsFor []string
}

func (f *planFake) Grants(hld string) ([]string, error) {
	f.grantsFor = append(f.grantsFor, hld)
	return f.grants[hld], f.grantsErr
}

func (f *planFake) HLDDue(hld string) (string, error) { return f.due[hld], f.dueErr }

func (f *planFake) EpicsLast(hld string) (bool, error) { return f.last[hld], f.lastErr }

// HLDLines drops the planned: lines inside the front matter, the first two --- lines' span.
func (f *planFake) HLDLines(text []byte) []string {
	var out []string
	delims := 0
	for _, l := range planLines(text) {
		if l == "---" && delims < 2 {
			delims++
		}
		if delims == 1 && strings.HasPrefix(l, "planned:") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// HLDTop is HLDLines up to the last body line that is exactly ## Epics.
func (f *planFake) HLDTop(text []byte) []string {
	lines, end, delims := f.HLDLines(text), 0, 0
	for i, l := range lines {
		if l == "---" {
			delims++
		}
		if delims >= 2 && l == "## Epics" {
			end = i + 1
		}
	}
	return lines[:end]
}

// planFakeLink is epic_links' link line.
var planFakeLink = regexp.MustCompile(`^- \[([A-Za-z0-9._-]+)\]\(\.\./epics/([A-Za-z0-9._-]+)\.md\)$`)

func (f *planFake) EpicLinks(lines []string, epic func(string) bool) bool {
	f.links = append(f.links, slices.Clone(lines))
	for _, l := range lines {
		if strings.Trim(l, " \t") == "" {
			continue
		}
		m := planFakeLink.FindStringSubmatch(l)
		if m == nil || m[1] != m[2] || !epic(m[2]) {
			return false
		}
	}
	return true
}

func (f *planFake) FrontMatter(text []byte, key string) string {
	delims := 0
	for _, l := range planLines(text) {
		if l == "---" {
			if delims++; delims == 2 {
				return ""
			}
			continue
		}
		if v, ok := strings.CutPrefix(l, key+":"); ok && delims == 1 {
			return strings.TrimLeft(v, " ")
		}
	}
	return ""
}

// planMapView is a PlanView over a map of board-relative paths to text.
type planMapView map[string]string

func (v planMapView) File(rel string) ([]byte, bool) {
	t, ok := v[rel]
	return []byte(t), ok
}

// The board's HLD before its plan PR, and its body after ## Epics in the PR's head.
const (
	planBoardHLD = "---\ntitle: Plan\nstatus: agreed\ngrants: [merge]\n---\n\n# Plan\n\n## Design\n\nthe design\n\n## Epics\n"
	planLinks    = "\n- [p-one](../epics/p-one.md)\n- [p-two](../epics/p-two.md)\n"
	planToday    = "planned: 2026-12-10"
	planDraftFM  = "---\nstatus: draft\nhld: plan\n---\n\n# An epic\n"
	planActiveFM = "---\nstatus: active\nhld: plan\n---\n\n# An epic\n"
)

// planHeadHLD is the board's HLD as a plan PR's head has it: planned with the planned lines given, which
// go last in its front matter, and the links under ## Epics.
func planHeadHLD(planned ...string) string {
	fm, body, _ := strings.Cut(planBoardHLD, "---\n\n")
	for _, p := range planned {
		fm += p + "\n"
	}
	return fm + "---\n\n" + body + planLinks
}

// planBoardFor writes a board of HLD files, name to text, under a temp dir, and gives the PlanBoard
// over it, its Prefix docs/, with look.
func planBoardFor(t *testing.T, look *planFake, hlds map[string]string) PlanBoard {
	t.Helper()
	board := filepath.Join(t.TempDir(), "docs")
	if err := os.MkdirAll(filepath.Join(board, "hld"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range hlds {
		if err := os.WriteFile(filepath.Join(board, "hld", name+".md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return PlanBoard{Files: store.Files{}, Look: look, Board: board, Prefix: "docs/"}
}

// planPRFiles are the files of the plan PR the PlanRides cases use, each under the board's prefix.
var planPRFiles = []string{"docs/epics/p-one.md", "docs/epics/p-two.md", "docs/hld/plan.md"}

// If plan_hld's Go takes a PR whose files are anything but one modified HLD and at least one added
// epic under the board's prefix (a plan PR that deletes its HLD or an epic among them), or an HLD that
// is not on the board, not agreed, or has a section after ## Epics, a row goes red. So does one that
// refuses the plan, names another file than the board's, or drops an error from EpicsLast.
func TestPlanHLD(t *testing.T) {
	agreed := planBoardHLD
	draft := strings.Replace(planBoardHLD, "status: agreed", "status: draft", 1)
	look := &planFake{last: map[string]bool{}}
	b := planBoardFor(t, look, map[string]string{"plan": agreed, "draft": draft, "notlast": agreed, "a.b": agreed})
	for _, name := range []string{"plan", "draft", "a.b"} {
		look.last[b.Board+"/hld/"+name+".md"] = true
	}
	plan := b.Board + "/hld/plan.md"
	for _, c := range []struct {
		name   string
		prefix string
		status []string
		want   string
	}{
		{"the plan: the HLD modified and epics added", "docs/", []string{"added docs/epics/p-one.md", "added docs/epics/p-two.md", "modified docs/hld/plan.md"}, plan},
		{"the HLD's line first", "docs/", []string{"modified docs/hld/plan.md", "added docs/epics/p-one.md"}, plan},
		{"an HLD name with a dot", "docs/", []string{"modified docs/hld/a.b.md", "added docs/epics/p-one.md"}, b.Board + "/hld/a.b.md"},
		{"a board at the repo's root", "", []string{"modified hld/plan.md", "added epics/p-one.md"}, plan},
		{"no epic", "docs/", []string{"modified docs/hld/plan.md"}, ""},
		{"no HLD", "docs/", []string{"added docs/epics/p-one.md"}, ""},
		{"no files", "docs/", nil, ""},
		{"the HLD added", "docs/", []string{"added docs/hld/plan.md", "added docs/epics/p-one.md"}, ""},
		{"the HLD renamed", "docs/", []string{"renamed docs/hld/plan.md", "added docs/epics/p-one.md"}, ""},
		{"a plan PR deleting its HLD", "docs/", []string{"removed docs/hld/plan.md", "added docs/epics/p-one.md"}, ""},
		{"a plan PR deleting an epic", "docs/", []string{"modified docs/hld/plan.md", "added docs/epics/p-one.md", "removed docs/epics/p-two.md"}, ""},
		{"an epic modified", "docs/", []string{"modified docs/hld/plan.md", "modified docs/epics/p-one.md"}, ""},
		{"two HLDs", "docs/", []string{"modified docs/hld/plan.md", "modified docs/hld/a.b.md", "added docs/epics/p-one.md"}, ""},
		{"a story beside the epics", "docs/", []string{"modified docs/hld/plan.md", "added docs/epics/p-one.md", "added docs/stories/s.md"}, ""},
		{"an epic outside the board", "docs/", []string{"modified docs/hld/plan.md", "added epics/stray.md"}, ""},
		{"an epic in a folder under epics/", "docs/", []string{"modified docs/hld/plan.md", "added docs/epics/x/p-one.md"}, ""},
		{"an HLD in a folder under hld/", "docs/", []string{"modified docs/hld/x/plan.md", "added docs/epics/p-one.md"}, ""},
		{"an empty line among the files", "docs/", []string{"modified docs/hld/plan.md", "added docs/epics/p-one.md", ""}, ""},
		{"a line with no status", "", []string{"hld/plan.md", "added epics/p-one.md"}, ""},
		{"two spaces after the status", "", []string{"modified  hld/plan.md", "added epics/p-one.md"}, ""},
		{"a draft HLD", "docs/", []string{"modified docs/hld/draft.md", "added docs/epics/p-one.md"}, ""},
		{"an HLD the board does not have", "docs/", []string{"modified docs/hld/gone.md", "added docs/epics/p-one.md"}, ""},
		{"## Epics not the HLD's last section", "docs/", []string{"modified docs/hld/notlast.md", "added docs/epics/p-one.md"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := b
			b.Prefix = c.prefix
			if got, err := b.PlanHLD(c.status); err != nil || got != c.want {
				t.Errorf("PlanHLD(%q) = %q, %v; want %q", c.status, got, err, c.want)
			}
		})
	}
	t.Run("EpicsLast's error", func(t *testing.T) {
		look.lastErr = errors.New("epics_last: cannot list the board's epics")
		if got, err := b.PlanHLD([]string{"modified docs/hld/plan.md", "added docs/epics/p-one.md"}); got != "" || !errors.Is(err, look.lastErr) {
			t.Errorf("PlanHLD = %q, %v; want \"\" and EpicsLast's error", got, err)
		}
	})
}

// planRidesRun is PlanRides over planPRFiles. It fails t when the Held breaks its rule: set exactly
// when PlanRides gives false with no error.
func planRidesRun(t *testing.T, b PlanBoard, plan string, view planMapView) (bool, Held, error) {
	t.Helper()
	ok, held, err := b.PlanRides(plan, planPRFiles, view)
	if set := held != (Held{}); set != (!ok && err == nil) {
		t.Errorf("PlanRides = %v, %q, %v; a Held comes exactly with false and no error", ok, held, err)
	}
	return ok, held, err
}

// The reasons PlanRides gives for the plan PR the cases use, its board under docs/.
const (
	planHeldPlanned  = "docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
	planHeldDue      = "docs/hld/plan.md is not due a plan, as it is planned already or an epic names it"
	planHeldTop      = "the PR changes docs/hld/plan.md above its last ## Epics"
	planHeldLinks    = "the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
	planHeldNotDraft = "epic docs/epics/p-two.md is not a draft at the PR's head, and docs/hld/plan.md does not grant epics"
	planHeldGoneHLD  = "the PR's head deletes docs/hld/plan.md, a board file the PR changes"
	planHeldGoneEpic = "the PR's head deletes docs/epics/p-two.md, a board file the PR changes"
)

// If PlanRides lets a plan PR ride its HLD when the head changes the HLD's text above ## Epics (its
// front matter or its body), writes a planned: line that is not one exact date (none, two, a word, one
// in the body), plans an HLD that hld_due does not say is due a plan, adds anything after ## Epics but
// links to the view's epics, deletes its HLD or an epic it adds (linked or not, with the epics grant
// too), or adds an epic that is not a draft without the epics grant, its case goes red. So does a case
// where a plan the HLD grants epics to, or one adding only drafts, is refused, where the links handed
// to EpicLinks are not the lines after the board's top, or where Grants is read, or its error
// dropped, out of pr_hld's order. Each refused case goes red when its Held does not name its cause
// (the file it deletes, the epic that is not a draft), and any case goes red when a Held comes with
// a ride or an error, or none comes with a refusal.
func TestPlanRides(t *testing.T) {
	epics := map[string]string{"epics/p-one.md": planDraftFM, "epics/p-two.md": planDraftFM, "epics/b-old.md": planActiveFM}
	view := func(hld string, over map[string]string) planMapView {
		v := planMapView{"hld/plan.md": hld}
		for k, text := range epics {
			v[k] = text
		}
		for k, text := range over {
			if text == "" {
				delete(v, k)
			} else {
				v[k] = text
			}
		}
		return v
	}
	planned := planHeadHLD(planToday)
	unlinked := strings.Replace(planned, "- [p-two](../epics/p-two.md)\n", "", 1)
	for _, c := range []struct {
		name   string
		due    string
		grants []string
		view   planMapView
		want   bool
		held   string
	}{
		{"the plan, every epic a draft", "plan", []string{"merge"}, view(planned, nil), true, ""},
		{"with the epics grant, an active epic rides", "plan", []string{"merge", "epics"}, view(planned, map[string]string{"epics/p-two.md": planActiveFM}), true, ""},
		{"without the epics grant, an active epic rides not", "plan", []string{"merge"}, view(planned, map[string]string{"epics/p-two.md": planActiveFM}), false, planHeldNotDraft},
		{"a grant named like epics is not it", "plan", []string{"epics-all", " epics"}, view(planned, map[string]string{"epics/p-two.md": planActiveFM}), false, planHeldNotDraft},
		{"an epic with no status", "plan", nil, view(planned, map[string]string{"epics/p-two.md": "# An epic\n"}), false, planHeldNotDraft},
		{"two planned: lines", "plan", []string{"merge"}, view(planHeadHLD(planToday, planToday), nil), false, planHeldPlanned},
		{"no planned: line", "plan", []string{"merge"}, view(planHeadHLD(), nil), false, planHeldPlanned},
		{"planned: a word", "plan", []string{"merge"}, view(planHeadHLD("planned: today"), nil), false, planHeldPlanned},
		{"planned: with a time", "plan", []string{"merge"}, view(planHeadHLD(planToday+"T10:00"), nil), false, planHeldPlanned},
		{"planned: in the body only", "plan", []string{"merge"}, view(planHeadHLD()+planToday+"\n", nil), false, planHeldPlanned},
		{"hld_due says finish", "finish", []string{"merge"}, view(planned, nil), false, planHeldDue},
		{"hld_due says nothing", "", []string{"merge"}, view(planned, nil), false, planHeldDue},
		{"a body line above ## Epics changed", "plan", []string{"merge"}, view(strings.Replace(planned, "the design", "another design", 1), nil), false, planHeldTop},
		{"the status changed in the head", "plan", []string{"merge"}, view(strings.Replace(planned, "status: agreed", "status: superseded", 1), nil), false, planHeldTop},
		{"the grants changed in the head", "plan", []string{"merge"}, view(strings.Replace(planned, "grants: [merge]", "grants: [merge, release]", 1), nil), false, planHeldTop},
		{"a line dropped above ## Epics", "plan", []string{"merge"}, view(strings.Replace(planned, "the design\n", "", 1), nil), false, planHeldTop},
		{"a section after the links", "plan", []string{"merge"}, view(planned+"\n## After\n", nil), false, planHeldLinks},
		{"a link to an epic the view does not have", "plan", []string{"merge"}, view(planned+"- [p-three](../epics/p-three.md)\n", nil), false, planHeldLinks},
		{"a link to an epic on the board", "plan", []string{"merge"}, view(planned+"- [b-old](../epics/b-old.md)\n", nil), true, ""},
		{"the head deletes the HLD", "plan", []string{"merge", "epics"}, view("", map[string]string{"hld/plan.md": ""}), false, planHeldGoneHLD},
		{"the head deletes an epic it links", "plan", []string{"merge", "epics"}, view(planned, map[string]string{"epics/p-two.md": ""}), false, planHeldGoneEpic},
		{"an epic it adds and does not link", "plan", []string{"merge", "epics"}, view(unlinked, nil), true, ""},
		{"the head deletes an epic it does not link", "plan", []string{"merge", "epics"}, view(unlinked, map[string]string{"epics/p-two.md": ""}), false, planHeldGoneEpic},
	} {
		t.Run(c.name, func(t *testing.T) {
			look := &planFake{}
			b := planBoardFor(t, look, map[string]string{"plan": planBoardHLD})
			plan := b.Board + "/hld/plan.md"
			look.due = map[string]string{plan: c.due}
			look.grants = map[string][]string{plan: c.grants}
			if got, held, err := planRidesRun(t, b, plan, c.view); err != nil || got != c.want || held.String() != c.held {
				t.Errorf("PlanRides = %v, %q, %v; want %v, %q", got, held, err, c.want, c.held)
			}
		})
	}

	t.Run("EpicLinks gets the head's lines after the board's top", func(t *testing.T) {
		look := &planFake{}
		b := planBoardFor(t, look, map[string]string{"plan": planBoardHLD})
		plan := b.Board + "/hld/plan.md"
		look.due = map[string]string{plan: "plan"}
		if _, _, err := planRidesRun(t, b, plan, view(planned, nil)); err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"", "- [p-one](../epics/p-one.md)", "- [p-two](../epics/p-two.md)"}}
		if !slices.EqualFunc(look.links, want, slices.Equal[[]string]) {
			t.Errorf("EpicLinks got %q, want %q", look.links, want)
		}
	})

	t.Run("Grants is read only for a head that plans the HLD", func(t *testing.T) {
		look := &planFake{grantsErr: errors.New("plan.md:4: grants: a bad value")}
		b := planBoardFor(t, look, map[string]string{"plan": planBoardHLD})
		plan := b.Board + "/hld/plan.md"
		look.due = map[string]string{plan: "plan"}
		if got, held, err := planRidesRun(t, b, plan, view(planHeadHLD(planToday, planToday), nil)); got || err != nil || held.String() != planHeldPlanned || len(look.grantsFor) != 0 {
			t.Errorf("a head that plans nothing: PlanRides = %v, %q, %v, Grants read for %q; want false, %q, no error, none", got, held, err, look.grantsFor, planHeldPlanned)
		}
		if got, held, err := planRidesRun(t, b, plan, view(planned, nil)); got || held != (Held{}) || !errors.Is(err, look.grantsErr) || !slices.Equal(look.grantsFor, []string{plan}) {
			t.Errorf("the plan: PlanRides = %v, %q, %v, Grants read for %q; want false, no Held and Grants' error, read for %s", got, held, err, look.grantsFor, plan)
		}
	})

	t.Run("HLDDue's error", func(t *testing.T) {
		look := &planFake{dueErr: errors.New("hld_due: cannot read the events log")}
		b := planBoardFor(t, look, map[string]string{"plan": planBoardHLD})
		if got, held, err := planRidesRun(t, b, b.Board+"/hld/plan.md", view(planned, nil)); got || held != (Held{}) || !errors.Is(err, look.dueErr) {
			t.Errorf("PlanRides = %v, %q, %v; want false, no Held and HLDDue's error", got, held, err)
		}
	})
}

// If planned_lines' Go reads a planned: line outside the front matter (before its first --- or after
// the second), one that does not start the line, or a CR line as a delimiter, or drops or rewrites a
// planned: line, a row goes red.
func TestPlannedLines(t *testing.T) {
	for _, c := range []struct {
		name string
		text string
		want []string
	}{
		{"one line", "---\ntitle: T\nplanned: 2026-12-10\n---\nbody\n", []string{"planned: 2026-12-10"}},
		{"each line as it is", "---\nplanned:x\nplanned: [a] # b \n---\n", []string{"planned:x", "planned: [a] # b "}},
		{"after the second ---", "---\ntitle: T\n---\nplanned: 2026-12-10\n---\nplanned: 2026-12-11\n", nil},
		{"before the first ---", "planned: 2026-12-10\n---\nplanned: 2026-12-11\n---\n", []string{"planned: 2026-12-11"}},
		{"not at the start of its line", "---\n planned: 2026-12-10\nx planned: 2026-12-11\n---\n", nil},
		{"a CR line is no delimiter", "---\r\nplanned: 2026-12-10\n---\n", nil},
		{"no newline at the end", "---\nplanned: 2026-12-10", []string{"planned: 2026-12-10"}},
		{"no front matter", "planned: 2026-12-10\n", nil},
		{"empty", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := plannedLines([]byte(c.text)); !slices.Equal(got, c.want) {
				t.Errorf("plannedLines(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}
