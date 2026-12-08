package review

import (
	"strings"
	"testing"
)

const (
	heldTestHead = "cccccccccccccccccccccccccccccccccccccccc"
	heldTestURL  = "https://github.com/o/svc/pull/10"
)

// If Held stops writing a part, or ParseHeld stops reading one back, a held review's record no longer
// names the PR, the head or the parents, and this goes red.
func TestHeldRoundTripsAFullRecord(t *testing.T) {
	text, err := Held("vh", heldTestURL, heldTestHead, "vp vq")
	if err != nil {
		t.Fatalf("Held: %v", err)
	}
	want := "slug: vh\npr: " + heldTestURL + "\nhead: " + heldTestHead + "\nheld_by: vp vq\n"
	if text != want {
		t.Errorf("Held gave %q, want %q", text, want)
	}
	got, err := ParseHeld(text)
	if err != nil {
		t.Fatalf("ParseHeld(Held's record): %v", err)
	}
	if w := (HeldRecord{Slug: "vh", URL: heldTestURL, Head: heldTestHead, Parents: "vp vq"}); got != w {
		t.Errorf("ParseHeld gave %+v, want %+v", got, w)
	}
}

// If ParseHeld takes a record with a short head, no PR URL or nothing in it, a later pass could be
// recorded on a guessed head, and this goes red.
func TestParseHeldRefusesARecordItCannotTrust(t *testing.T) {
	full := "slug: vh\npr: " + heldTestURL + "\nhead: " + heldTestHead + "\nheld_by: vp\n"
	cases := map[string]struct{ text, says string }{
		"a short head":        {strings.Replace(full, heldTestHead, heldTestHead[:7], 1), "40-character"},
		"no PR URL":           {strings.Replace(full, heldTestURL, "", 1), "PR URL"},
		"no pr line":          {strings.Replace(full, "pr: "+heldTestURL+"\n", "", 1), "lines"},
		"an empty file":       {"", "empty"},
		"a non-PR URL":        {strings.Replace(full, heldTestURL, "https://example.com/x", 1), "PR URL"},
		"keys out of order":   {"pr: " + heldTestURL + "\nslug: vh\nhead: " + heldTestHead + "\nheld_by: vp\n", "line 1"},
		"no parents":          {strings.Replace(full, "held_by: vp", "held_by: ", 1), "parents"},
		"events.tsv held row": {"2026-12-08T00:00:00Z\treview\tvh\t-\theld: vh waits for vp to merge ~~ round=1 verdict=held\n", "lines"},
	}
	for name, c := range cases {
		r, err := ParseHeld(c.text)
		if err == nil {
			t.Errorf("%s: ParseHeld took it as %+v, want it refused", name, r)
			continue
		}
		if !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: ParseHeld's error %q does not say %q", name, err, c.says)
		}
	}
}

// If Held writes a record it is handed bad parts for, ParseHeld refuses what it wrote, and this goes red.
func TestHeldRefusesPartsParseHeldWouldRefuse(t *testing.T) {
	cases := map[string][4]string{
		"a short head":  {"vh", heldTestURL, heldTestHead[:7], "vp"},
		"no PR URL":     {"vh", "", heldTestHead, "vp"},
		"a slug with /": {"../vh", heldTestURL, heldTestHead, "vp"},
		"no parents":    {"vh", heldTestURL, heldTestHead, ""},
	}
	for name, c := range cases {
		if text, err := Held(c[0], c[1], c[2], c[3]); err == nil {
			t.Errorf("%s: Held gave %q, want it refused", name, text)
		}
	}
}
