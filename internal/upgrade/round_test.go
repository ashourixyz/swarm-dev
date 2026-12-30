package upgrade

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// roundCase is one case of testdata/round.json: the inputs the recorder gave bash's stubs, the steps
// it ran over one run folder, and what each printed, exited with and left in the folder.
// A case named "by hand: " was not recorded: its got is written from a case the upgrade
// or upgrade_backlog bash test held.
type roundCase struct {
	Case      string
	New       string
	Versions  map[string]string
	Epics     map[string]string
	Reviewers map[string]string
	Reads     []json.RawMessage
	Reopened  []int
	Fresh     [][]string
	List      [][]string
	Files     map[string]string
	Queues    map[string][]string
	Now       int64
	NapMs     int64 `json:"nap_ms"`
	GraceMs   int64 `json:"grace_ms"`
	Steps     []struct {
		Do     string
		End    int64
		Phrase string
	}
	Got []roundGot
}

// roundGot is what one step printed, its exit code, the summary, the run folder's files (but list
// and summary) as name=text, and the conductors still paused.
type roundGot struct {
	Out     string
	Code    int
	Summary string
	Files   []string
	Paused  []string
}

// roundFail is a recorded reread whose herdr read failed; roundHandDir is the recorder's handover
// folder, as its files name it; roundRound is the recorder's round, scaled 60 s.
const (
	roundFail    = "FAIL"
	roundHandDir = "$H/"
	roundRound   = 60000
)

// roundFake is the recorder's stubs in Go: each queue's values in turn, its last repeating.
type roundFake struct {
	c        roundCase
	out      *bytes.Buffer
	rec      *Record
	popped   map[string]int
	reads    int
	reopened bool
	copied   bool // the round's copy of herdr's list (UPGRADE_HERDR)
	lines    []ListLine
	read     bool
	hand     map[string]bool   // asked, and whether its handover file holds text
	handFile map[string]string // hand-'s text: the handover file's path
	ready    map[string]bool
	paused   map[string]bool
	now      int64
}

// roundLines turns recorded lines into the list's.
func roundLines(ls [][]string) []ListLine {
	var out []ListLine
	for _, l := range ls {
		out = append(out, ListLine{Name: l[0], Pane: l[1], Role: l[2], Old: l[3] == listOld})
	}
	return out
}

func (f *roundFake) log(format string, a ...any) { fmt.Fprintf(f.out, format+"\n", a...) }

// pop is the stubs' pop <key> <default>.
func (f *roundFake) pop(key, def string) string {
	q, ok := f.c.Queues[key]
	if !ok || len(q) == 0 {
		return def
	}
	i := min(f.popped[key], len(q)-1)
	f.popped[key]++
	return q[i]
}

func (f *roundFake) Reread(string, string) (bool, error) {
	f.reads++
	n := min(f.reads, len(f.c.Reads))
	f.log("[reread]")
	f.reopened = slices.Contains(f.c.Reopened, n)
	var fail string
	if json.Unmarshal(f.c.Reads[n-1], &fail) == nil && fail == roundFail {
		f.copied = false
		return false, nil
	}
	var ls [][]string
	if err := json.Unmarshal(f.c.Reads[n-1], &ls); err != nil {
		return false, err
	}
	f.lines, f.read, f.copied = roundLines(ls), true, true
	return true, nil
}

func (f *roundFake) Open(lines []ListLine) []ListLine {
	return (&List{ListDeps: ListDeps{Record: f.rec}}).Open(lines)
}

func (f *roundFake) Epic(name, _ string) string {
	if e, ok := f.c.Epics[name]; ok {
		return e
	}
	return listNoEpic
}

func (f *roundFake) Reviewer(name, _ string) string { return f.c.Reviewers[name] }
func (f *roundFake) roundLast() ([]ListLine, bool)  { return f.lines, f.read }
func (f *roundFake) roundForget()                   { f.copied = false }
func (f *roundFake) roundFresh(string, string) []ListLine {
	f.log("[list fresh]")
	return roundLines(f.c.Fresh)
}

func (f *roundFake) Asked(name string) bool { _, ok := f.hand[name]; return ok }
func (f *roundFake) Ready(name string) bool { return f.ready[name] }
func (f *roundFake) Unready(name string)    { delete(f.ready, name) }
func (f *roundFake) Written(name string) bool {
	return f.hand[name]
}

// roundNew builds the rounds over c's inputs, each func faked as the recorder's stub.
func roundNew(c roundCase) (*Round, *roundFake) {
	f := &roundFake{c: c, out: &bytes.Buffer{}, popped: map[string]int{}, hand: map[string]bool{},
		handFile: map[string]string{}, ready: map[string]bool{}, paused: map[string]bool{}, now: c.Now}
	f.rec = NewRecord(RecordDeps{New: c.New, Out: f.out, Version: func(name string) string {
		if v, ok := c.Versions[name]; ok {
			return v
		}
		return recordUnknown
	}})
	if c.List != nil {
		f.lines, f.read = roundLines(c.List), true
	}
	for file, v := range c.Files {
		mark, name, _ := strings.Cut(file, "-")
		if mark == ListMarkHand {
			f.hand[name], f.handFile[name], f.paused[name] = false, v, true
			continue
		}
		f.rec.Keep(mark, name, v)
	}
	return &Round{RoundDeps{
		Record: f.rec, List: f, Hand: f, Out: f.out, Err: f.out, RoundMs: roundRound, GraceMs: c.GraceMs,
		Now: func() int64 { return f.now },
		Nap: func(s float64) error {
			f.log("[nap %s]", strconv.FormatFloat(s, 'f', -1, 64))
			f.now += c.NapMs
			return nil
		},
		Reopened: func() bool { return f.reopened },
		Ask:      f.ask,
		Hold: func(e string, _ []ListLine, rev string) string {
			h := f.pop("hold-"+e+"-"+rev, "")
			f.log("[hold %s %s] %s", e, rev, h)
			return h
		},
		HeldWhy: func(e, h string) string { return "held-why " + e + " " + h },
		State: func(name, _ string) string {
			if !f.copied {
				f.log("[herdr read]")
			}
			st := f.pop("state-"+name, RoundIdle)
			f.log("[state %s] %s", name, st)
			return st
		},
		Merging: func(name, pane string) string {
			h := f.pop("merging-"+name, "")
			f.log("[merging %s %s] %s", name, pane, h)
			return h
		},
		PaneMerging: func(pane string) string {
			h := f.pop("pmerging-"+pane, "")
			f.log("[pane merging %s] %s", pane, h)
			return h
		},
		MergeWhy:      func(h string) string { return "merge-why " + h },
		Restart:       f.restart,
		Conductor:     f.conductor,
		Closed:        func(name, pane string) { f.log("[closed %s %s]", name, pane); f.rec.Mark(ListMarkClosed, name) },
		ConductorGone: f.conductorGone,
		Say: func(name, pane, text string) bool {
			rc := f.pop("say-"+name, "0")
			f.log("[say %s %s] %s", name, pane, text)
			return rc == "0"
		},
		Unpause: func(name string) { delete(f.paused, name) },
		Idle:    func(name, pane string, end int64) { f.log("[idle %s %s %d]", name, pane, end) },
	}}, f
}

// ask is the stubs' upgrade_ask: ready (its handover in, idle), written (in, still busy), done, or
// waiting.
func (f *roundFake) ask(name, pane, epic, version string) bool {
	a := f.pop("ask-"+name, "wait")
	f.log("[ask %s %s %s %s] %s", name, pane, epic, version, a)
	if _, ok := f.hand[name]; !ok {
		f.hand[name], f.handFile[name] = false, roundHandDir+name
	}
	f.paused[name] = true
	switch a {
	case "ready":
		f.hand[name], f.ready[name] = true, true
		return true
	case "written":
		f.hand[name] = true
	case "done":
		return true
	}
	delete(f.ready, name)
	return false
}

func (f *roundFake) restart(a ListLine, version string, end int64) bool {
	rc := f.pop("restart-"+a.Name, "0")
	f.log("[restart %s %s %s %s %d]", a.Name, a.Pane, a.Role, version, end)
	switch rc {
	case "0":
		f.rec.Moved(a.Name, a.Name+": "+f.rec.Version(a.Name)+" -> "+version)
	case "1":
		f.rec.Left(a.Name, "its restart failed")
	}
	return rc == "2"
}

func (f *roundFake) conductor(a ListLine, version string, end int64) bool {
	rc := f.pop("conductor-"+a.Name, "0")
	cur := listNew
	if a.Old {
		cur = listOld
	}
	f.log("[conductor %s %s %s %s %d]", a.Name, a.Pane, cur, version, end)
	switch rc {
	case "2":
		return true
	case "1":
		f.rec.Left(a.Name, "its restart failed")
	default:
		f.rec.Moved(a.Name, a.Name+": "+f.rec.Version(a.Name)+" -> "+version)
	}
	delete(f.paused, a.Name)
	return false
}

func (f *roundFake) conductorGone(name, pane string) {
	f.log("[conductor gone %s %s]", name, pane)
	delete(f.paused, name)
	delete(f.ready, name)
	f.rec.Mark(ListMarkClosed, name)
}

// got is what the step left, as the recorder read the run folder.
func (f *roundFake) got(code int) roundGot {
	var files []string
	for k, v := range f.rec.files {
		files = append(files, listFile(k.mark, k.name)+"="+v)
	}
	for n := range f.hand {
		files = append(files, listFile(ListMarkHand, n)+"="+f.handFile[n])
	}
	for n := range f.ready {
		files = append(files, listFile("ready", n)+"=")
	}
	slices.Sort(files)
	paused := slices.Sorted(maps.Keys(f.paused))
	return roundGot{Out: f.out.String(), Code: code, Summary: f.rec.SummaryText(), Files: files, Paused: paused}
}

// roundLoad reads testdata/round.json.
func roundLoad(t *testing.T) []roundCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "round.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Cases []roundCase }
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("testdata/round.json: %v", err)
	}
	return rec.Cases
}

// roundStep runs one recorded step and gives its exit code, as bash's function's.
func roundStep(t *testing.T, r *Round, c roundCase, i int) int {
	t.Helper()
	s := c.Steps[i]
	var err error
	switch s.Do {
	case "round":
		var done bool
		if done, err = r.Round(s.End); err == nil && !done {
			return 1
		}
	case "end":
		err = r.End()
	case "work":
		err = r.Work(s.End)
	case "stopped":
		r.Leftovers(s.Phrase)
		r.LeftoversNow(s.Phrase)
	default:
		t.Fatalf("step %d: no step %q", i, s.Do)
	}
	if err != nil {
		t.Fatalf("step %d (%s): %v", i, s.Do, err)
	}
	return 0
}

// TestRoundRecorded runs each case of testdata/round.json and checks every step's output, exit code,
// summary, run folder and pause markers against bash's. If a builder busy by its restart counted
// as moved, if a ready conductor's round did not read the agents again, if a gone builder waited on its
// busy review agent, if a round whose second read reopened a conductor counted as the last, or if the end
// kept a gone or busy conductor ready, a "by hand: " case goes red.
func TestRoundRecorded(t *testing.T) {
	cases := roundLoad(t)
	if len(cases) == 0 {
		t.Fatal("testdata/round.json has no cases")
	}
	for _, c := range cases {
		t.Run(c.Case, func(t *testing.T) {
			r, f := roundNew(c)
			for i, want := range c.Got {
				f.out.Reset()
				got := f.got(roundStep(t, r, c, i))
				roundCompare(t, i, c.Steps[i].Do, got, want)
			}
		})
	}
}

// roundCompare fails on each part of a step that differs from bash's.
func roundCompare(t *testing.T, i int, do string, got, want roundGot) {
	t.Helper()
	if got.Out != want.Out {
		t.Errorf("step %d (%s) printed\n%s\nbash printed\n%s", i, do, got.Out, want.Out)
	}
	if got.Code != want.Code {
		t.Errorf("step %d (%s) exited %d, bash %d", i, do, got.Code, want.Code)
	}
	if got.Summary != want.Summary {
		t.Errorf("step %d (%s) left the summary\n%s\nbash left\n%s", i, do, got.Summary, want.Summary)
	}
	if !slices.Equal(got.Files, want.Files) {
		t.Errorf("step %d (%s) left the files %q, bash %q", i, do, got.Files, want.Files)
	}
	if !slices.Equal(got.Paused, want.Paused) {
		t.Errorf("step %d (%s) left paused %q, bash %q", i, do, got.Paused, want.Paused)
	}
}

// TestRoundMs checks that a round is 60 s, scaled as nap is.
func TestRoundMs(t *testing.T) {
	for _, tc := range []struct {
		scale string
		want  int64
	}{{"", roundRound}, {"0.5", roundRound / 2}} {
		t.Setenv("SWARM_SLEEP_SCALE", tc.scale)
		got, err := RoundMs()
		if err != nil || got != tc.want {
			t.Errorf("RoundMs under scale %q = %d, %v; want %d", tc.scale, got, err, tc.want)
		}
	}
}

// TestRoundFresh checks the list's fresh read: the agents of a read made now, none for a read that
// fails, and a read the bound cut said so on Err.
func TestRoundFresh(t *testing.T) {
	herdr := `{"result": {"agents": [{"name": "b1", "pane_id": "w1:p1"}]}}`
	for _, tc := range []struct {
		name, err string
		read      error
		want      []ListLine
	}{
		{name: "read", want: []ListLine{{Name: "b1", Pane: "w1:p1", Role: "code", Old: true}}},
		{name: "failed", read: errors.New("herdr failed")},
		{name: "cut", read: ErrListCut, err: "herdr agent list did not answer within 2.500s, so this read of it failed\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errOut bytes.Buffer
			l := &List{ListDeps: ListDeps{Err: &errOut, ReadMs: 2500,
				Agents:    func() string { return "2026-12-24T10:00:00Z\tcode\tb1\tclaude\topus\thigh\tsess-b1\n" },
				ReadHerdr: func() ([]byte, error) { return []byte(herdr), tc.read },
				OwnPanes:  func() []string { return []string{"w1:p1"} },
				Version:   func(string) string { return "0.1.0" },
			}, Herdr: []byte(herdr)}
			got := l.roundFresh("", "0.2.0")
			if !slices.Equal(got, tc.want) || errOut.String() != tc.err {
				t.Errorf("roundFresh = %v, err %q; want %v, err %q", got, errOut.String(), tc.want, tc.err)
			}
			if l.roundForget(); l.Herdr != nil {
				t.Errorf("roundForget kept the round's copy of herdr's list")
			}
		})
	}
}
