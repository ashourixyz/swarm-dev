package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// newerData is testdata/newer.json: the python3 compare bin/swarm.sh's show_version ran, run on each
// case and recorded.
const newerData = "newer.json"

// newerRecord is newer.json.
type newerRecord struct {
	Cases []struct {
		Why    string `json:"why"`
		Have   string `json:"have"`
		Latest string `json:"latest"`
		Newer  bool   `json:"newer"`
	} `json:"cases"`
}

// TestNewerAsPythonCompared: on each recorded case, Newer gives what the python3 compare exited with.
// If someone compares three fields only, compares text, or warns where int() refused a field, the case
// for it goes red.
func TestNewerAsPythonCompared(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(testdata, newerData))
	if err != nil {
		t.Fatal(err)
	}
	var rec newerRecord
	if err := json.Unmarshal(b, &rec); err != nil || len(rec.Cases) == 0 {
		t.Fatalf("%s holds no cases: %v", newerData, err)
	}
	for _, c := range rec.Cases {
		t.Run(c.Why, func(t *testing.T) {
			if got := Newer(c.Have, c.Latest); got != c.Newer {
				t.Errorf("Newer(%q, %q) gives %v; the python3 compare gave %v", c.Have, c.Latest, got, c.Newer)
			}
		})
	}
}
