package leadstop

import (
	"os"
	"strings"
	"testing"
)

// namesFile holds, for each slug of tests/lead_stop_test.sh's name drift check (and the empty one),
// the name hooks/lead-stop.sh's name() gave it, recorded by running that function once.
const namesFile = "testdata/started/names.tsv"

// recordedCut is a cut that answers from namesFile's records: the cut agentnames.Cut must give, which
// the caller passes. It fails the test on a name or a max the hook never cut.
func recordedCut(t *testing.T) Cutter {
	t.Helper()
	data, err := os.ReadFile(namesFile)
	if err != nil {
		t.Fatal(err)
	}
	cuts := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		slug, name, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("%s: no tab in %q", namesFile, line)
		}
		cuts[slug] = name
	}
	return func(name string, max int) string {
		got, ok := cuts[name]
		if !ok || max != NameMax {
			t.Errorf("cut(%q, %d): the hook never cut that; want one of namesFile's slugs at %d", name, max, NameMax)
		}
		return got
	}
}

// TestName pins Name to the hook's name(), case for case. If Name passes the cut another max, or a
// slug it changed, the recorded cut fails it, and the agent the hook looks for is not the one
// swarm.sh started.
func TestName(t *testing.T) {
	cut := recordedCut(t)
	data, err := os.ReadFile(namesFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		slug, want, _ := strings.Cut(line, "\t")
		if got := Name(slug, cut); got != want {
			t.Errorf("Name(%q) = %q, want %q", slug, got, want)
		}
	}
}
