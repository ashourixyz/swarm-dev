package eventreads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// eventreadsNameMax is bash's AGENT_NAME_MAX, which testdata/bash.txt was recorded under.
const eventreadsNameMax = 32

// eventreadsDisk is the store: testdata's files, read from disk.
type eventreadsDisk struct{ iface.Store }

func (eventreadsDisk) ReadFile(p string) ([]byte, error) { return os.ReadFile(p) }

// TestRecorded replays each line of testdata/bash.txt, which bash's build_started and base_merged
// recorded over the fixture files in testdata (the PR quotes the script):
// `build_started <file> <slug> = <time>` and `base_merged <file> <slug|_> <sha> = <exit>`, _ for an
// empty slug. build.tsv holds story, escalate and agent lines (one under a cut agent name), failed
// lines and lines with a tail; merged.tsv holds base-merged lines with and without from, with a tail,
// for other slugs and other commands. missing.tsv does not exist.
func TestRecorded(t *testing.T) {
	data, err := os.ReadFile("testdata/bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for _, l := range lines {
		call, want, ok := strings.Cut(l, " = ")
		if !ok {
			call, want = strings.TrimSuffix(l, " ="), ""
		}
		f := strings.Fields(call)
		if len(f) < 3 || f[0] == "base_merged" && len(f) < 4 {
			t.Fatalf("bash.txt line has too few fields: %q", l)
		}
		path := filepath.Join("testdata", f[1])
		switch f[0] {
		case "build_started":
			got := BuildStarted(eventreadsDisk{}, path, f[2], agentnames.Cut(f[2], eventreadsNameMax))
			if got != want {
				t.Errorf("%s: got %q", l, got)
			}
		case "base_merged":
			slug := f[2]
			if slug == "_" {
				slug = ""
			}
			if got := BaseMerged(eventreadsDisk{}, path, slug, f[3]); got != (want == "0") {
				t.Errorf("%s: got %v", l, got)
			}
		default:
			t.Fatalf("bash.txt line names no reader: %q", l)
		}
	}
}
