package upgradehand_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgradehand"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// holdCase is one case of testdata/hold.json or testdata/merging.json, recorded from
// bin/lib/lifecycle.sh's functions with their reads and prompts stubbed. In the run's folder, marks
// are empty files and keeps files with text; hand maps each asked conductor to its handover's text,
// null for a file not written. list is the run's list file (null: none read), open the list a hold is
// given, info each pane's process-info (none: the read fails), ps ps's output (null: the read fails).
// want's calls are the stubs' calls in order, its files the run's folder after the call, its paused the
// conductors whose pause marker is left. @ stands for the case's folder.
type holdCase struct {
	ID         string             `json:"id"`
	Fn         string             `json:"fn"`
	Args       []string           `json:"args"`
	New        string             `json:"new"`
	Marks      []string           `json:"marks"`
	Keeps      map[string]string  `json:"keeps"`
	Hand       map[string]*string `json:"hand"`
	List       []string           `json:"list"`
	Open       []string           `json:"open"`
	Stories    []string           `json:"stories"`
	StoryFiles map[string]string  `json:"story_files"`
	Claims     map[string]string  `json:"claims"`
	Live       []any              `json:"live"`
	States     map[string]string  `json:"states"`
	Versions   map[string]string  `json:"versions"`
	SayFail    []string           `json:"sayfail"`
	RestartRc  int                `json:"restart_rc"`
	Flags      bool               `json:"flags"`
	Panes      map[string]string  `json:"panes"`
	EpicOf     map[string]string  `json:"epic_of"`
	Info       map[string]string  `json:"info"`
	PS         *string            `json:"ps"`
	Paused     []string           `json:"paused"`
	Want       struct {
		Out     string   `json:"out"`
		Rc      int      `json:"rc"`
		Summary string   `json:"summary"`
		Calls   []string `json:"calls"`
		Files   []string `json:"files"`
		Paused  []string `json:"paused"`
	} `json:"want"`
}

// holdNew is the run's version the cases were recorded under, as cases with no new: give it.
const holdNew = "0.22.0"

// holdMarks are the run's marks a case's want names, as bash's files: each is checked for every
// agent the case names. ready- is the handovers', which no call changes.
var holdMarks = []string{
	upgrade.ListMarkDone, upgrade.ListMarkLeft, upgrade.ListMarkKept, upgrade.ListMarkClosed, upgrade.ListMarkStoryGone,
	upgrade.ListMarkGone, upgrade.RecordMarkNoAnswer, upgrade.RecordKeepUnanswered, upgrade.RecordKeepHint,
}

// holdLiveStore is the real store with Alive answered from the case's live pids, as kill -0 was stubbed.
type holdLiveStore struct {
	store.Files
	live map[int]bool
}

func (s holdLiveStore) Alive(pid int) bool { return s.live[pid] }

// holdHand is the case's handovers: hand- and ready-.
type holdHand struct {
	files map[string]string
	ready map[string]bool
}

func (h holdHand) Asked() []string {
	var n []string
	for k := range h.files {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}
func (h holdHand) Ready(name string) bool  { return h.ready[name] }
func (h holdHand) Kept(name string) string { return h.files[name] }

// holdRun is one case's Deps over a folder of its own, and what the call did.
type holdRun struct {
	d        upgradehand.Deps
	dir      string
	out      bytes.Buffer
	calls    []string
	unpaused []string
}

func holdLoad(t *testing.T, file string) []holdCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	var cs []holdCase
	if err := json.Unmarshal(data, &cs); err != nil {
		t.Fatal(err)
	}
	if len(cs) == 0 {
		t.Fatalf("testdata/%s holds no case", file)
	}
	return cs
}

func holdWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// holdLines splits list lines of space-separated fields into the run's list.
func holdLines(lines []string) []upgrade.ListLine {
	var out []upgrade.ListLine
	for _, l := range lines {
		f := strings.Fields(l)
		out = append(out, upgrade.ListLine{Name: f[0], Pane: f[1], Role: f[2], Old: f[3] == "old"})
	}
	return out
}

func holdSetup(t *testing.T, c holdCase) *holdRun {
	t.Helper()
	r := &holdRun{dir: t.TempDir()}
	proj := filepath.Join(r.dir, "proj")
	if c.New == "" {
		c.New = holdNew
	}
	live := map[int]bool{}
	for _, p := range c.Live {
		if n, err := strconv.Atoi(fmt.Sprint(p)); err == nil {
			live[n] = true
		}
	}
	rec := upgrade.NewRecord(upgrade.RecordDeps{Project: proj, New: c.New, Out: &r.out, Version: func(n string) string {
		if v, ok := c.Versions[n]; ok {
			return v
		}
		return "unknown"
	}})
	hand := holdHand{files: map[string]string{}, ready: map[string]bool{}}
	for _, m := range c.Marks {
		mark, name, _ := strings.Cut(m, "-")
		if mark == "ready" {
			hand.ready[name] = true
			continue
		}
		rec.Mark(mark, name)
	}
	for k, v := range c.Keeps {
		mark, name, _ := strings.Cut(k, "-")
		rec.Keep(mark, name, v)
	}
	for n, text := range c.Hand {
		f := filepath.Join(proj, ".swarm", "handover-"+n+".md")
		hand.files[n] = f
		if text != nil {
			holdWrite(t, f, *text)
		}
	}
	for s, text := range c.StoryFiles {
		holdWrite(t, filepath.Join(proj, "docs", "stories", s+".md"), text)
	}
	for p, text := range c.Claims {
		holdWrite(t, filepath.Join(proj, ".swarm", "merge-waiters", p), text)
	}
	var rows []upgraderound.Row
	for _, l := range c.Stories {
		f := strings.Fields(l)
		rows = append(rows, upgraderound.Row{Slug: f[0], Builder: f[1], Review: f[2], Epic: f[3]})
	}
	list := &upgrade.List{
		ListDeps: upgrade.ListDeps{Record: rec, ConductEpic: func(n string) string { return c.EpicOf[n] }},
		Lines:    holdLines(c.List), Read: c.List != nil, Rows: rows,
	}
	call := func(f string, a ...any) { r.calls = append(r.calls, fmt.Sprintf(f, a...)) }
	r.d = upgradehand.Deps{
		Store: holdLiveStore{live: live}, Project: proj, Board: filepath.Join(proj, "docs"), New: c.New,
		Record: rec, List: list, Hand: hand,
		State: func(n, p string) string {
			call("state|%s|%s", n, p)
			if st, ok := c.States[n]; ok {
				return st
			}
			return upgradestate.StateUnknown
		},
		Say: func(n, p, text string) error {
			call("say|%s|%s|%s", n, p, text)
			if slices.Contains(c.SayFail, n) {
				return errors.New("say failed")
			}
			return nil
		},
		Restart: func(n, p, role, v string, end int64, then string) int {
			call("restart|%s|%s|%s|%s|%d|%s", n, p, role, v, end, then)
			return c.RestartRc
		},
		Flags:   func(p string) bool { call("flags|%s", p); return c.Flags },
		Pane:    func(n string) string { return c.Panes[n] },
		Unpause: func(n string) { r.unpaused = append(r.unpaused, n) },
		PaneInfo: func(p string) ([]byte, error) {
			call("pinfo|%s", p)
			if info, ok := c.Info[p]; ok {
				return []byte(info), nil
			}
			return nil, errors.New("process-info failed")
		},
		Procs: func() (string, error) {
			call("ps")
			if c.PS == nil {
				return "", errors.New("ps failed")
			}
			return *c.PS, nil
		},
	}
	return r
}

// holdLine is a bash function's answer as echo prints it: with a line end, nothing for none.
func holdLine(s string) string {
	if s == "" {
		return ""
	}
	return s + "\n"
}

// holdCall runs the case's function, as the recorder ran bash's, giving what it printed and its code.
func holdCall(t *testing.T, r *holdRun, c holdCase) (string, int) {
	t.Helper()
	a := c.Args
	switch c.Fn {
	case "upgrade_hold":
		return holdLine(r.d.Hold(a[0], holdLines(c.Open), a[2])), 0
	case "upgrade_held_why":
		return holdLine(r.d.HeldWhy(a[0], a[1])), 0
	case "upgrade_conductor":
		end, err := strconv.ParseInt(a[4], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		rc := 0
		if r.d.Conductor(upgrade.ListLine{Name: a[0], Pane: a[1], Role: upgraderound.ConductRole, Old: a[2] == "old"}, a[3], end) {
			rc = 2 // upgrade_conductor's exit when busy by the end
		}
		return r.out.String(), rc
	case "upgrade_unwind":
		r.d.CarryOn(a[0])
		return r.out.String(), 0
	case "carry_on_late":
		r.d.CarryOnLate(a[0])
		return r.out.String(), 0
	case "upgrade_merging":
		return holdLine(r.d.Merging(a[0], a[1])), 0
	case "upgrade_pane_merging":
		return holdLine(r.d.PaneMerging(a[0])), 0
	case "upgrade_merge_why":
		return holdLine(upgradehand.MergeWhy(a[0])), 0
	}
	t.Fatalf("no function %s", c.Fn)
	return "", 0
}

// holdNames is every agent name the case's marks, keeps, handovers and want name.
func holdNames(c holdCase) []string {
	var n []string
	for _, m := range slices.Concat(c.Marks, c.Want.Files, slices.Collect(maps.Keys(c.Keeps))) {
		_, name, _ := strings.Cut(m, "-")
		name, _, _ = strings.Cut(name, "=")
		n = append(n, name)
	}
	n = append(n, slices.Collect(maps.Keys(c.Hand))...)
	return n
}

// holdCheck holds what the call did to the bash's: its output and code, its calls, its summary, the
// run's marks and the pause markers left.
func holdCheck(t *testing.T, r *holdRun, c holdCase, out string, rc int) {
	t.Helper()
	at := func(s string) string { return strings.ReplaceAll(s, r.dir, "@") }
	if got := at(out); got != c.Want.Out || rc != c.Want.Rc {
		t.Errorf("printed %q, exit %d; bash printed %q, exit %d", got, rc, c.Want.Out, c.Want.Rc)
	}
	var calls []string
	for _, l := range r.calls {
		calls = append(calls, at(l))
	}
	if !slices.Equal(calls, c.Want.Calls) {
		t.Errorf("calls\n%s\nbash's\n%s", strings.Join(calls, "\n"), strings.Join(c.Want.Calls, "\n"))
	}
	if got := at(r.d.Record.SummaryText()); got != c.Want.Summary {
		t.Errorf("summary %q; bash's %q", got, c.Want.Summary)
	}
	for _, name := range holdNames(c) {
		for _, m := range holdMarks {
			key := m + "-" + name
			want := slices.IndexFunc(c.Want.Files, func(f string) bool { return f == key || strings.HasPrefix(f, key+"=") })
			if got := r.d.Record.Marked(m, name); got != (want >= 0) {
				t.Errorf("mark %s: %v; bash's run folder holds it: %v", key, got, want >= 0)
				continue
			}
			if want < 0 {
				continue
			}
			if _, text, ok := strings.Cut(c.Want.Files[want], "="); ok {
				if got, _ := r.d.Record.Kept(m, name); strings.TrimRight(got, "\n") != text {
					t.Errorf("%s holds %q; bash's %q", key, got, text)
				}
			}
		}
	}
	var paused []string
	for _, n := range c.Paused {
		if !slices.Contains(r.unpaused, n) {
			paused = append(paused, n)
		}
	}
	if !slices.Equal(paused, c.Want.Paused) && (len(paused) > 0 || len(c.Want.Paused) > 0) {
		t.Errorf("paused %v; bash left %v paused", paused, c.Want.Paused)
	}
	for _, n := range r.unpaused {
		if !slices.Contains(c.Paused, n) {
			t.Errorf("unpaused %s, which bash's case never paused", n)
		}
	}
}

// TestHoldIsBashs: each case of testdata/hold.json (Hold, HeldWhy, ReviewBusy through Hold, Conductor,
// CarryOn and CarryOnLate) prints, calls, logs and marks what the bash did.
func TestHoldIsBashs(t *testing.T) {
	for _, c := range holdLoad(t, "hold.json") {
		t.Run(c.ID, func(t *testing.T) {
			r := holdSetup(t, c)
			out, rc := holdCall(t, r, c)
			holdCheck(t, r, c, out, rc)
		})
	}
}

// If the review agent's state were read once a run, its first answer would stand and the second Hold
// would still hold b1: this goes red. A review agent busy through the last round holds its idle builder,
// and once it reads idle at the end it holds nothing; HeldWhy still names it from the round's kept hold,
// which is what internal/upgrade's End leaves the builder with.
func TestHoldReadsTheReviewAgentEachTime(t *testing.T) {
	r := holdSetup(t, holdCase{List: []string{"review-b1 w:r review old", "b1 w:b1 code old"}, Marks: []string{"ready-conduct-e"}})
	states := []string{upgradestate.StateBusy, upgradestate.StateIdle}
	r.d.State = func(string, string) string {
		st := states[0]
		states = states[1:]
		return st
	}
	round, end := r.d.Hold("e", nil, "review-b1"), r.d.Hold("e", nil, "review-b1")
	if round != "review review-b1" || end != "" {
		t.Errorf("Hold gave %q while review-b1 was busy, then %q once idle; want %q, then none", round, end, "review review-b1")
	}
	if got, want := r.d.HeldWhy("e", round), "its review agent review-b1 stayed busy"; got != want {
		t.Errorf("HeldWhy of the round's hold = %q; want %q", got, want)
	}
}
