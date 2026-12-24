package agentslog

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// TestNewestIsTheAwks: testdata/newest.json holds agents.tsv texts and what upgrade_list's awk gave
// for each, recorded from the awk. Newest gives the same records in the same order, and Has agrees.
func TestNewestIsTheAwks(t *testing.T) {
	raw, err := os.ReadFile("testdata/newest.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Cases []struct {
			Case string
			Text string
			Want []Record
		}
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Cases) != 9 {
		t.Fatalf("testdata/newest.json holds %d cases, want 9", len(rec.Cases))
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) {
			got := Newest(c.Text)
			if len(got) != len(c.Want) || (len(got) > 0 && !reflect.DeepEqual(got, c.Want)) {
				t.Errorf("Newest = %v, want %v", got, c.Want)
			}
			for _, w := range c.Want {
				if !Has(c.Text, w.Name) {
					t.Errorf("Has(%q) = false, want true", w.Name)
				}
			}
			if Has(c.Text, "no-such-name") {
				t.Error("Has(no-such-name) = true")
			}
		})
	}
}
