package reviewers

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zone, wherever the test runs
)

// codexRecordedZone is the TZ python3 ran under when testdata/codex.json was recorded.
const codexRecordedZone = "America/New_York"

// codexCase is one case of testdata/codex.json: the block's inputs, and what flow_reviewers.py's
// block printed over them or the error it raised.
type codexCase struct {
	Name, Since, Until string
	Missing            bool   // no events.tsv
	Events             string // events.tsv, when its bytes are UTF-8
	EventsHex          string `json:"events_hex"` // else its bytes in hex
	Rows               []map[string]string
	Out, Error         string
}

// codexStoryCases are the cases the story names, so a re-recording that drops one fails.
var codexStoryCases = []string{
	"review_yield's v to z", "review_yield's v to z in an empty window", "a run before the PR's first build",
	"a pending slug on another pane", "a merge near local midnight",
}

func codexLoad(t *testing.T) []codexCase {
	t.Helper()
	b, err := os.ReadFile("testdata/codex.json")
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Recorded struct{ Python, TZ string }
		Cases    []codexCase
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != codexRecordedZone {
		t.Fatalf("codex.json was recorded under TZ=%s, want %s", r.Recorded.TZ, codexRecordedZone)
	}
	zone, err := time.LoadLocation(codexRecordedZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r.Cases
}

// codexEvents is a case's events.tsv bytes, nil when it has none.
func codexEvents(t *testing.T, c codexCase) []byte {
	t.Helper()
	switch {
	case c.Missing:
		return nil
	case c.EventsHex != "":
		b, err := hex.DecodeString(c.EventsHex)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	return []byte(c.Events)
}

// TestCodexMatchesPython goes red if the merged-without-codex block prints, or fails with, other than
// flow_reviewers.py's block did over the same events and rows: a codex-review line with no codex=
// that takes a slug pending on another pane, a run before the PR's first build (its date read at UTC
// midnight, or in a form strptime refuses) that counts, a PR one of whose runs codex reviewed that is
// listed, a merge placed on its UTC day, or ties sorted other than by day, slug and the rows' order.
func TestCodexMatchesPython(t *testing.T) {
	cases := codexLoad(t)
	var names []string
	for _, c := range cases {
		names = append(names, c.Name)
		t.Run(c.Name, func(t *testing.T) {
			out, err := CodexBlock(CodexInput{Events: codexEvents(t, c), Rows: c.Rows, Since: c.Since, Until: c.Until})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.Error {
				t.Fatalf("error %q, want Python's %q", got, c.Error)
			}
			if out != c.Out {
				t.Errorf("printed\n%q\nwant Python's\n%q", out, c.Out)
			}
		})
	}
	for _, want := range codexStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("codex.json has no case %q", want)
		}
	}
}
