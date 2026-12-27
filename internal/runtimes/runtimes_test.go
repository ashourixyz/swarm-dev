package runtimes

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fakeStore is a project whose .swarm/ is there when dir is, a machine at load avg, and the lines a run
// appended, "<path>: <line>" each. Any other method panics on the nil Store.
type fakeStore struct {
	iface.Store
	files    fstest.MapFS
	avg      float64
	loadErr  error
	writeErr error
	lines    []string
}

func (s *fakeStore) LoadAverage() (float64, error) { return s.avg, s.loadErr }

func (s *fakeStore) Stat(path string) (fs.FileInfo, error) { return s.files.Stat(path[1:]) }

func (s *fakeStore) AppendLine(path, line string) error {
	if s.writeErr == nil {
		s.lines = append(s.lines, path+": "+line)
	}
	return s.writeErr
}

// TestRun: a run that exits 0 logs one row, and each run that must log none logs none. Every run keeps its
// entry's exit code. The case names what breaks when it goes red.
func TestRun(t *testing.T) {
	folder := fstest.MapFS{"p/.swarm": &fstest.MapFile{Mode: fs.ModeDir}}
	// 01:30 in a zone two hours ahead, so a row that kept the zone's own hours goes red.
	start := time.Date(2026, 12, 27, 1, 30, 5, 0, time.FixedZone("", 2*60*60))
	const at = "/p/.swarm/run-times.tsv: 2026-12-26T23:30:05Z\tnext\t"
	for _, c := range []struct {
		name   string
		store  fakeStore
		nested bool
		took   time.Duration
		code   int
		want   string // the one line, or "" for none
	}{
		{name: "the load as uptime prints it", store: fakeStore{files: folder, avg: 1.5}, took: 2 * time.Second, want: at + "2.000\t1.50"},
		{name: "a load of ten or more", store: fakeStore{files: folder, avg: 45.527}, took: time.Second, want: at + "1.000\t45.53"},
		{name: "an idle machine's load", store: fakeStore{files: folder}, took: time.Second, want: at + "1.000\t0.00"},
		{name: "a load no read gives", store: fakeStore{files: folder, loadErr: errors.New("no load")}, took: time.Second, want: at + "1.000\t-"},
		{name: "the seconds cut to the millisecond", store: fakeStore{files: folder}, took: 61*time.Second + 7999*time.Microsecond, want: at + "61.007\t0.00"},
		{name: "the nested skip", store: fakeStore{files: folder}, nested: true},
		{name: "the failed-run skip", store: fakeStore{files: folder}, code: 3},
		{name: "the missing .swarm/ skip", store: fakeStore{files: fstest.MapFS{}}},
		{name: "a .swarm that is a file", store: fakeStore{files: fstest.MapFS{"p/.swarm": &fstest.MapFile{}}}},
		{name: "a write that fails", store: fakeStore{files: folder, writeErr: errors.New("disk full")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			now := start
			d := Deps{Nested: c.nested, Store: &c.store, Now: func() time.Time { return now }}
			runs := 0
			code := Run("next", "/p", d, func() int { runs++; now = now.Add(c.took); return c.code })
			if code != c.code || runs != 1 {
				t.Errorf("Run = %d over %d runs of the entry; want %d over 1", code, runs, c.code)
			}
			switch {
			case c.want == "" && len(c.store.lines) != 0:
				t.Errorf("logged %q; want no row", c.store.lines)
			case c.want != "" && (len(c.store.lines) != 1 || c.store.lines[0] != c.want):
				t.Errorf("logged %q; want one row %q", c.store.lines, c.want)
			}
		})
	}
}
