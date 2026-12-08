package sections

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// eventsCase is one case of testdata/events.json: an events.tsv (as text, or as hex for bytes that
// are not UTF-8, or neither for a missing file), the zone it was read in, and what
// bin/lib/retro_report.py printed under each section's heading, run over bin/lib/retro_incidents.py
// and bin/lib/retro_reaped.py before this port deleted them. The PR that added this file shows the
// recording, with python3 3.14.7; python3 3.9.6 printed the same.
type eventsCase struct {
	Name      string
	TZ        string
	Offset    int `json:"utc_offset"`
	Events    *string
	EventsHex string `json:"events_hex"`
	Incidents string
	Reaped    string
}

// eventsRecord is testdata/events.json.
type eventsRecord struct {
	Recorded struct{ Python, Day, Events string }
	Cases    []eventsCase
}

// eventsStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var eventsStoryCases = []string{"scene", "no events.tsv", "line endings", "bad UTF-8", "stamps at UTC-5",
	"fields and spacing", "ties", "the window's local day"}

// eventsStore is a Store over an in-memory file tree; only Stat, IsFile and ReadFile are backed.
type eventsStore struct {
	iface.Store
	fsys fstest.MapFS
}

func (s eventsStore) name(path string) string { return strings.TrimPrefix(path, "/") }

func (s eventsStore) Stat(path string) (fs.FileInfo, error) { return fs.Stat(s.fsys, s.name(path)) }

func (s eventsStore) IsFile(path string) bool {
	info, err := s.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (s eventsStore) ReadFile(path string) ([]byte, error) { return fs.ReadFile(s.fsys, s.name(path)) }

// eventsRun runs section with the retro context of day and events, over store, and returns its code
// and streams.
func eventsRun(section func(Input) int, store iface.Store, day, events string) (int, string, string) {
	args := []string{"v0.1.0", day, "/p", "/p/docs", events, "/p/.swarm/findings.tsv", "/memory", "/open"}
	var out, errOut bytes.Buffer
	code := section(Input{Args: args, Getenv: func(string) string { return "" }, Store: store, Stdout: &out, Stderr: &errOut})
	return code, out.String(), errOut.String()
}

// If the incidents or reaped section reads a line, a time, a day, a field or an order other than
// retro_incidents.py or retro_reaped.py did, the case whose events.tsv holds it goes red: a stalled
// step-up dropped, a line before the window's local day kept, the lead-hand lines out of time order,
// a lone \r not ending a line, a bad byte kept or a naive time read as UTC in incidents, or reaped's
// counts not most first.
func TestRetroEventsAgainstPython(t *testing.T) {
	data, err := os.ReadFile("testdata/events.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec eventsRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded with python3 %s", rec.Recorded.Python)
	saved := time.Local
	t.Cleanup(func() { time.Local = saved })
	var names []string
	for _, c := range rec.Cases {
		names = append(names, c.Name)
		t.Run(c.Name, func(t *testing.T) {
			time.Local = time.FixedZone(c.TZ, c.Offset)
			fsys := fstest.MapFS{}
			switch {
			case c.EventsHex != "":
				b, err := hex.DecodeString(c.EventsHex)
				if err != nil {
					t.Fatal(err)
				}
				fsys[strings.TrimPrefix(rec.Recorded.Events, "/")] = &fstest.MapFile{Data: b}
			case c.Events != nil:
				fsys[strings.TrimPrefix(rec.Recorded.Events, "/")] = &fstest.MapFile{Data: []byte(*c.Events)}
			}
			for _, s := range []struct {
				name string
				run  func(Input) int
				want string
			}{{incidentsName, incidents, c.Incidents}, {reapedName, reaped, c.Reaped}} {
				code, out, errOut := eventsRun(s.run, eventsStore{fsys: fsys}, rec.Recorded.Day, rec.Recorded.Events)
				if code != 0 || out != s.want || errOut != "" {
					t.Errorf("%s: code %d, stderr %q, stdout:\n%s\nwant 0, nothing, stdout:\n%s", s.name, code, errOut, out, s.want)
				}
			}
		})
	}
	for _, want := range eventsStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("testdata/events.json has no case %q", want)
		}
	}
}

// If either section stops failing on an events.tsv it cannot read (fx_retro_lists_fail's folder, for
// incidents), prints to stdout there, or runs on the wrong number of arguments, this goes red. Python
// raised on the first, with a traceback, so it is no recorded case. A folder is no regular file to
// reaped, which prints its missing-file line for it.
func TestRetroEventsFailures(t *testing.T) {
	const events = "/p/.swarm/events.tsv"
	folder := eventsStore{fsys: fstest.MapFS{"p/.swarm/events.tsv": &fstest.MapFile{Mode: fs.ModeDir}}}
	code, out, errOut := eventsRun(incidents, folder, "2026-11-19", events)
	if want := "incidents: " + events + ": invalid argument\n"; code != 1 || out != "" || errOut != want {
		t.Errorf("incidents over a folder: code %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, errOut, want)
	}
	code, out, errOut = eventsRun(reaped, folder, "2026-11-19", events)
	if want := "no reap lines: " + events + " does not exist\n" + reapedFallback + "\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("reaped over a folder: code %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errOut, want)
	}
	for _, s := range []struct {
		name string
		run  func(Input) int
	}{{incidentsName, incidents}, {reapedName, reaped}} {
		var out, errOut bytes.Buffer
		code := s.run(Input{Args: make([]string, len(RetroKeys)-1), Stdout: &out, Stderr: &errOut, Store: folder})
		want := s.name + ": a retro section takes the 8 context arguments " + strings.Join(RetroKeys, " ") + ", and was given 7\n"
		if code != 2 || out.Len() != 0 || errOut.String() != want {
			t.Errorf("%s with 7 arguments: code %d, stdout %q, stderr %q; want 2, nothing, %q", s.name, code, out.String(), errOut.String(), want)
		}
	}
}
