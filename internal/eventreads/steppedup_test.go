package eventreads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSteppedUpRecorded replays each line of testdata/steppedup_bash.txt, which bash's stepped_up_since
// recorded over testdata/steppedup.tsv (the PR quotes the script): `stepped_up_since <file> <slug> <time> =
// <exit>`. steppedup.tsv holds ok escalate lines before, at and after the times asked, failed ones (one
// whose tail says ok), one with a tail, a story line, a `not ok` outcome and a line with no outcome.
// missing.tsv does not exist, where awk exits 2: no step-up.
func TestSteppedUpRecorded(t *testing.T) {
	data, err := os.ReadFile("testdata/steppedup_bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		call, want, _ := strings.Cut(l, " = ")
		f := strings.Fields(call)
		if len(f) != 4 || f[0] != "stepped_up_since" {
			t.Fatalf("steppedup_bash.txt line is no stepped_up_since call: %q", l)
		}
		if got := SteppedUpSince(eventreadsDisk{}, filepath.Join("testdata", f[1]), f[2], f[3]); got != (want == "0") {
			t.Errorf("%s: got %v", l, got)
		}
	}
}
