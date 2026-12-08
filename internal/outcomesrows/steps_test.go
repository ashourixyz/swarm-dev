package outcomesrows

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// stepsDir holds one folder per case: agents.tsv and events.tsv, the session logs outcomes_rows.py
// read under projects/, and want.<zone>.tsv, what it printed with TZ set to that zone (a / in the
// zone's name is a - in the file's). testdata/steps/README.md says how they were recorded.
const stepsDir = "testdata/steps"

// escalateModel is the escalate role's model every case was recorded with.
const escalateModel = "fable"

// The want columns: the slug and start the build came in with, then what the pairing sets.
const (
	wantSlug    = 0
	wantStarted = 6
	wantCols    = 15
)

// TestPair runs the pairing over each case, in each zone it was recorded in, and compares every
// column it sets to what outcomes_rows.py printed, byte for byte. If a refused tell is counted, a
// step-up's replaced build gets no close, a rung counts as an attempt, or any other rule of the
// pairing drifts from the Python, a case goes red.
func TestPair(t *testing.T) {
	wants, err := filepath.Glob(filepath.Join(stepsDir, "*", "want.*.tsv"))
	if err != nil || len(wants) == 0 {
		t.Fatalf("no recorded cases under %s: %v", stepsDir, err)
	}
	for _, want := range wants {
		dir := filepath.Dir(want)
		zone := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(want), "want."), ".tsv"), "-", "/")
		t.Run(filepath.Base(dir)+"/"+zone, func(t *testing.T) {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatalf("zone %s: %v", zone, err)
			}
			rows := Lines(read(t, want))
			agents := Lines(read(t, filepath.Join(dir, "agents.tsv")))
			if len(rows) != len(agents) {
				t.Fatalf("%d agents.tsv lines but %d recorded rows", len(agents), len(rows))
			}
			var builds []*Build
			for i, line := range agents {
				w := strings.Split(rows[i], "\t")
				if len(w) != wantCols {
					t.Fatalf("recorded row %d has %d columns, not %d", i+1, len(w), wantCols)
				}
				builds = append(builds, NewBuild(strings.Split(line, "\t"), w[wantSlug], w[wantStarted], loc))
			}
			Rules{EscalateModel: escalateModel, Loc: loc}.Pair(builds, Lines(read(t, filepath.Join(dir, "events.tsv"))))
			var got []string
			for _, b := range builds {
				cols := append([]string{b.Slug}, b.Counts()...)
				cols = append(cols, strconv.Itoa(b.N), b.Started, b.Cause)
				cols = append(cols, b.Steps()...)
				got = append(got, strings.Join(append(cols, strings.Join(b.SlugTimes, " ")), "\t"))
			}
			if g, w := strings.Join(got, "\n")+"\n", string(read(t, want)); g != w {
				t.Errorf("the pairing differs from outcomes_rows.py's\n got:\n%s\nwant:\n%s", g, w)
			}
		})
	}
}

// TestLines reads a file as Python's open(path, errors="ignore") does. If someone splits on \n
// alone, keeps a byte that is not UTF-8, or drops a real U+FFFD, this goes red.
func TestLines(t *testing.T) {
	got := strings.Join(Lines([]byte("a\r\nb\rc\xff\n\xef\xbf\xbd\n\nd")), "|")
	if want := "a|b|c|�||d"; got != want {
		t.Errorf("Lines = %q, want %q", got, want)
	}
	if got := Lines(nil); got != nil {
		t.Errorf("Lines(nil) = %q, want no lines", got)
	}
}

// read is a testdata file's bytes.
func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
