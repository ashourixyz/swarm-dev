package upgrade

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// recordCase is one case of testdata/record.json: the version files, the steps the recorder ran over
// one run folder, what each printed and exited with, and the summary and files bash's folder held at
// the end.
type recordCase struct {
	Case     string
	New      string
	Versions map[string]string
	Steps    []struct {
		Do, Mark, Name, Value string
		Args                  []string
	}
	Got []struct {
		Out, Err string
		Code     int
	}
	Summary string
	Files   map[string]string
}

// recordVersions is the recorder's versions folder.
const recordVersions = "/project/.swarm/versions"

// recordStore is a store that reads only the recorded version files.
type recordStore struct {
	iface.Store
	files map[string]string
}

func (s recordStore) ReadFile(path string) ([]byte, error) {
	if v, ok := s.files[path]; ok {
		return []byte(v), nil
	}
	return nil, fs.ErrNotExist
}

// recordLoad reads testdata/record.json.
func recordLoad(t *testing.T) []recordCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Cases []recordCase }
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("testdata/record.json: %v", err)
	}
	return rec.Cases
}

// recordStep runs one recorded step as the recorder ran bash's function, and gives its exit code.
func recordStep(r *Record, st iface.Store, c recordCase, i int, out *bytes.Buffer) int {
	s := c.Steps[i]
	switch s.Do {
	case "mark":
		r.Mark(s.Mark, s.Name)
	case "keep":
		r.Keep(s.Mark, s.Name, s.Value)
	case "moved":
		r.Moved(s.Name, s.Args[0])
	case "left":
		r.Left(s.Name, s.Args[0])
	case "pending":
		if !r.Pending(s.Name) {
			return 1
		}
	case "hint":
		out.WriteString(r.Hint(s.Name))
	case "about":
		out.WriteString(r.About(s.Name, s.Args[0]) + "\n")
	case "tally":
		rc, _ := strconv.Atoi(s.Args[1])
		r.Tally(s.Args[0], rc)
	case "rc":
		out.WriteString(strconv.Itoa(r.Rc()) + "\n")
	case "version":
		out.WriteString(Version(st, recordVersions, s.Name) + "\n")
	}
	return 0
}

// recordFiles is the record as bash's folder names its files, less the summary.
func recordFiles(r *Record) map[string]string {
	out := map[string]string{}
	for k, v := range r.files {
		out[listFile(k.mark, k.name)] = v
	}
	return out
}

// TestRecordIsBashs replays each case of testdata/record.json, recorded from bash's upgrade_moved,
// upgrade_left, upgrade_pending, upgrade_hint, upgrade_about, upgrade_tally, upgrade_rc and
// agent_version over one run folder. Each step prints and exits as bash's did, and at the end the
// summary and the folder's files are bash's. If Left kept an agent on an older version, left one
// already on the new one, or kept one whose fresh start had not finished; if Moved did not print its
// line at once, or wrote every ` -> ` as ` to `; if Tally counted a line with no ` -> `, said none for
// a list never read, or named the left out of order; if Rc ignored the list's mark; if Pending held
// for a story-gone agent; if About named the conductor or another epic's builder; or if Version kept
// a line end or gave an empty file's text, a case goes red.
func TestRecordIsBashs(t *testing.T) {
	cases := recordLoad(t)
	if len(cases) < 16 {
		t.Fatalf("testdata/record.json holds %d cases, want at least 16", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Case, func(t *testing.T) {
			var out bytes.Buffer
			files := map[string]string{}
			for n, v := range c.Versions {
				files[recordVersions+"/"+n] = v
			}
			st := recordStore{files: files}
			r := NewRecord(RecordDeps{
				Project: "/project", New: c.New, Out: &out,
				Version: func(name string) string { return Version(st, recordVersions, name) },
			})
			for i, want := range c.Got {
				out.Reset()
				code := recordStep(r, st, c, i, &out)
				if out.String() != want.Out || code != want.Code {
					t.Errorf("step %d (%s %s): got exit %d, stdout %q; bash gave %d, %q",
						i+1, c.Steps[i].Do, c.Steps[i].Name, code, out.String(), want.Code, want.Out)
				}
			}
			if r.SummaryText() != c.Summary {
				t.Errorf("summary %q, bash gave %q", r.SummaryText(), c.Summary)
			}
			if got := recordFiles(r); !maps.Equal(got, c.Files) {
				t.Errorf("files %q, bash left %q", got, c.Files)
			}
		})
	}
}

// TestRecordAboutConductor: About leaves out the conductor conductor.Name gives the epic, which for
// the backlog is the project's backlog conductor and not conduct-backlog. If About built the name
// itself, the backlog's conductor would be named among its builders.
func TestRecordAboutConductor(t *testing.T) {
	var out bytes.Buffer
	r := NewRecord(RecordDeps{Project: "/work/p", New: "0.22.0", Out: &out, Version: func(string) string { return "0.21.0" }})
	c := conductor.Name("/work/p", conductor.Backlog)
	for _, n := range []string{c, "b1"} {
		r.Keep(ListKeepEpic, n, conductor.Backlog)
		r.Moved(n, n+": 0.21.0 -> 0.22.0")
	}
	want := "Builders restarted on swarm-dev 0.22.0: b1. Left on their old version: none."
	if got := r.About(conductor.Backlog, "0.22.0"); got != want {
		t.Errorf("About(backlog) = %q, want %q", got, want)
	}
}

// TestRecordVersionUnread: a version file the store cannot read gives unknown, as cat's failure does.
func TestRecordVersionUnread(t *testing.T) {
	st := recordUnread{}
	if got := Version(st, recordVersions, "b1"); got != recordUnknown {
		t.Errorf("Version = %q, want %q", got, recordUnknown)
	}
}

// recordUnread is a store whose every read fails part way, with bytes read.
type recordUnread struct{ iface.Store }

func (recordUnread) ReadFile(string) ([]byte, error) {
	return []byte("0.21.0\n"), errors.New("read failed")
}
