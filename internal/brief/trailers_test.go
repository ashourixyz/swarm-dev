package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// trailersDir holds bash's recorded brief_trailers runs: a case is <case>.config (commit_trailers) and
// <case>.md (the project's brief), either missing for none, and <case>.out, what it printed. The recorder
// there wrote each .out.
const trailersDir = "testdata/trailers"

// trailersRead is the case file name's text, empty for none.
func trailersRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(trailersDir, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// Each recorded case prints what bash's brief_trailers printed for it. If the once-each filter goes, a
// colon is let into a name, the config's trailers come second, a placeholder counts or a match runs over
// a line's end, a case goes red.
func TestBriefTrailersAsBashPrintedThem(t *testing.T) {
	outs, err := filepath.Glob(trailersDir + "/*.out")
	if err != nil || len(outs) == 0 {
		t.Fatalf("no recorded case under %s (%v)", trailersDir, err)
	}
	for _, out := range outs {
		name := strings.TrimSuffix(filepath.Base(out), ".out")
		t.Run(name, func(t *testing.T) {
			setting := strings.TrimSuffix(trailersRead(t, name+".config"), "\n")
			want := trailersRead(t, name+".out")
			if got := BriefTrailers(setting, trailersRead(t, name+".md")); got != want {
				t.Errorf("BriefTrailers = %q, bash printed %q", got, want)
			}
		})
	}
}
