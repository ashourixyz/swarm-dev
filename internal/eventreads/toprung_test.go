package eventreads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// TestTopRungSinceRecorded replays each line of testdata/toprung_bash.txt, which bash's
// top_rung_since recorded over testdata/toprung.tsv (the PR quotes the script):
// `top_rung_since <file> <slug> = <time>`. toprung.tsv holds resets after a build started (s1, and
// s8's after its agent line) and before it (s2), a reset:held (s3), a reset whose outcome has a tail
// and failed resets whose tails hold ok (s4), a reset with no build (s6), a failed one (s7), another
// slug's (s1x), an outcome that starts with ok as a word does (s9's okay) and no line at all (s5).
// missing.tsv does not exist.
func TestTopRungSinceRecorded(t *testing.T) {
	data, err := os.ReadFile("testdata/toprung_bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		call, want, _ := strings.Cut(l, " = ")
		f := strings.Fields(call)
		if len(f) != 3 || f[0] != "top_rung_since" {
			t.Fatalf("toprung_bash.txt line is not top_rung_since <file> <slug>: %q", l)
		}
		got := TopRungSince(eventreadsDisk{}, filepath.Join("testdata", f[1]), f[2], agentnames.Cut(f[2], eventreadsNameMax))
		if got != want {
			t.Errorf("%s: got %q", l, got)
		}
	}
}
