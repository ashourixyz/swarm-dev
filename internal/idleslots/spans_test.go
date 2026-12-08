package idleslots

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// spansRecordedZone is the TZ python3 ran under when testdata/spans.json was recorded: the scene's
// agents.tsv days and its one naive event time read in it.
const spansRecordedZone = "America/New_York"

// The scene's folder: events.tsv and the report files sit in it.
const (
	spansTestDir    = "/p/.swarm"
	spansTestEvents = spansTestDir + "/events.tsv"
)

// spansRecording is testdata/spans.json: the scene flow_idle_slots.py read, and what its own code
// gave over it (lines 1-222 run as flow_report.py runs the file, then each function called).
type spansRecording struct {
	Recorded   struct{ Python, TZ string }
	EventsTSV  string           `json:"events_tsv"`
	Mtimes     map[string]int64 `json:"report_mtime_ns"`
	Backlog    string
	Hi         float64
	Rows       []map[string]string
	Full       map[string]string
	Events     [][]any
	Readies    map[string][]float64
	Reviews    map[string][]float64
	Closes     map[string][]float64
	Stops      map[string][]float64
	Conducts   map[string][]float64
	Reports    map[string][]float64
	Starts     map[string][]float64
	Builds     [][]any
	EpicOf     map[string]string `json:"epic_of"`
	Ready      [][]any
	Runs       map[string][][]float64
	Readied    map[string][]float64
	BuiltSince [][]any `json:"built_since"`
	BadWait    struct {
		Rows  []map[string]string
		Error string
	} `json:"bad_wait"`
}

// spansStore is a Store that knows events.tsv and the report files; every other path is missing.
type spansStore struct {
	iface.Store
	events []byte
	mtimes map[string]int64
}

type spansTestInfo struct {
	fs.FileInfo
	mod time.Time
}

func (i spansTestInfo) ModTime() time.Time { return i.mod }

func (s spansStore) Stat(path string) (fs.FileInfo, error) {
	if ns, ok := s.mtimes[filepath.Base(path)]; ok && filepath.Dir(path) == spansTestDir {
		return spansTestInfo{mod: time.Unix(0, ns)}, nil
	}
	if path == spansTestEvents {
		return spansTestInfo{}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
}

func (s spansStore) ReadFile(path string) ([]byte, error) {
	if path == spansTestEvents {
		return s.events, nil
	}
	return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

// spansLoad reads the recording and sets time.Local to the zone it was made in, until the test ends.
func spansLoad(t *testing.T) spansRecording {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "spans.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r spansRecording
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != spansRecordedZone {
		t.Fatalf("spans.json was recorded under TZ=%s, want %s", r.Recorded.TZ, spansRecordedZone)
	}
	zone, err := time.LoadLocation(spansRecordedZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r
}

// spansRows is the recording's rows as SpansRead takes them.
func spansRows(rows []map[string]string) []SpansRow {
	out := make([]SpansRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, SpansRow{Slug: r["slug"], Started: r["started"], Date: r["date"], Epic: r["epic"], ReadyWaitMin: r["ready_wait_min"]})
	}
	return out
}

// spansScene reads the recording's scene through SpansEvents and SpansRead, with Python's own full.
func spansScene(t *testing.T, r spansRecording, rows []map[string]string) (*Spans, []SpansEvent, error) {
	t.Helper()
	st := spansStore{events: []byte(r.EventsTSV), mtimes: r.Mtimes}
	evs, err := SpansEvents(st, spansTestEvents)
	if err != nil {
		t.Fatal(err)
	}
	full := func(n string) string {
		f, ok := r.Full[n]
		if !ok {
			t.Fatalf("full(%q): the recording has no full name for it", n)
		}
		return f
	}
	s, err := SpansRead(SpansInput{Store: st, ReportDir: spansTestDir, Events: evs, Rows: spansRows(rows),
		Full: full, Backlog: r.Backlog, Hi: r.Hi})
	return s, evs, err
}

// spansSpans is a recorded list of [key, from, to] as SpansSpans.
func spansSpans(t *testing.T, rec [][]any) []SpansSpan {
	t.Helper()
	out := make([]SpansSpan, 0, len(rec))
	for _, x := range rec {
		out = append(out, SpansSpan{Key: x[0].(string), From: x[1].(float64), To: x[2].(float64)})
	}
	return out
}

// spansNonEmpty drops the keys whose list is empty, as the recording leaves them out.
func spansNonEmpty(m map[string][]float64) map[string][]float64 {
	out := map[string][]float64{}
	for k, v := range m {
		if len(v) > 0 {
			out[k] = v
		}
	}
	return out
}

// Each want below is what flow_idle_slots.py gave over the scene (testdata/spans.json; the PR shows
// the recording). If two stops in one second are taken as one, twin's second build runs to the
// window's end; if a stop at the next build's start goes to the later build, retry's second build
// ends at its start; if the builder's close after a review counts as sending the story back, rev's
// Readied gains it; if a kept event and its close in one second stop sharing it, kept's does.
func TestSpansMatchPython(t *testing.T) {
	r := spansLoad(t)
	s, evs, err := spansScene(t, r, r.Rows)
	if err != nil {
		t.Fatalf("SpansRead: %v", err)
	}
	gotEvs := make([][]any, 0, len(evs))
	for _, e := range evs {
		gotEvs = append(gotEvs, []any{e.Time, e.Cmd, e.Target, e.Outcome})
	}
	if !reflect.DeepEqual(gotEvs, r.Events) {
		t.Errorf("SpansEvents:\n got %v\nwant %v", gotEvs, r.Events)
	}
	maps := []struct {
		name      string
		got, want map[string][]float64
	}{
		{"Readies", s.Readies, r.Readies}, {"Reviews", s.Reviews, r.Reviews}, {"Closes", s.Closes, r.Closes},
		{"Stops", s.Stops, r.Stops}, {"Conducts", s.Conducts, r.Conducts}, {"Reports", s.Reports, r.Reports},
		{"Starts", s.Starts, r.Starts},
	}
	for _, m := range maps {
		if got := spansNonEmpty(m.got); !reflect.DeepEqual(got, m.want) {
			t.Errorf("%s:\n got %v\nwant %v", m.name, got, m.want)
		}
	}
	if want := spansSpans(t, r.Builds); !reflect.DeepEqual(s.Builds, want) {
		t.Errorf("Builds:\n got %v\nwant %v", s.Builds, want)
	}
	if want := spansSpans(t, r.Ready); !reflect.DeepEqual(s.Ready, want) {
		t.Errorf("Ready:\n got %v\nwant %v", s.Ready, want)
	}
	if !reflect.DeepEqual(s.EpicOf, r.EpicOf) {
		t.Errorf("EpicOf:\n got %v\nwant %v", s.EpicOf, r.EpicOf)
	}
	for key, want := range r.Runs {
		got := [][]float64{}
		for _, run := range s.ConductorRuns(key) {
			got = append(got, []float64{run.From, run.To})
		}
		if len(want) == 0 {
			want = [][]float64{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ConductorRuns(%q) = %v, want %v", key, got, want)
		}
	}
	for slug, want := range r.Readied {
		got := s.Readied(slug)
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Readied(%q) = %v, want %v", slug, got, want)
		}
	}
	for _, p := range r.BuiltSince {
		slug, at, day, want := p[0].(string), p[1].(float64), p[2].(string), p[3].(bool)
		if got := s.BuiltSince(slug, at, day); got != want {
			t.Errorf("BuiltSince(%q, %v, %q) = %v, want %v", slug, at, day, got, want)
		}
	}
}

// If a ready_wait_min that int() does not read stops failing, or fails with words of its own, this
// goes red: idle-switch prints the error as the Python's raise prints it.
func TestSpansBadReadyWait(t *testing.T) {
	r := spansLoad(t)
	_, _, err := spansScene(t, r, r.BadWait.Rows)
	if err == nil || err.Error() != r.BadWait.Error {
		t.Fatalf("SpansRead's error = %v, want %q", err, r.BadWait.Error)
	}
}
