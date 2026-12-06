package merge

import (
	"strings"
	"testing"
)

// Blob SHAs and modes for the lists the tests build.
const (
	carryZero  = "0000000000000000000000000000000000000000"
	carryBlobA = "8ba3a16384aacc37d01564b28401755ce8053f51"
	carryBlobB = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"
	carryFile  = "100644"
	carryExec  = "100755"
	carryNone  = "000000"
)

// carryRaw is a raw diff-tree -z list of entries, each <src mode> <dst mode> <src blob> <dst blob>
// <status> <path>, as git writes it.
func carryRaw(entries ...[6]string) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(":" + strings.Join(e[:5], " ") + "\x00" + e[5] + "\x00")
	}
	return b.String()
}

func carryParse(t *testing.T, raw string) []DiffEntry {
	t.Helper()
	got, err := ParseDiffTree(raw)
	if err != nil {
		t.Fatalf("ParseDiffTree(%q): %v", raw, err)
	}
	return got
}

// If someone drops a field from the parse, or reads the fields in another order, this goes red.
func TestParseDiffTreeReadsEachField(t *testing.T) {
	got := carryParse(t, carryRaw(
		[6]string{carryNone, carryFile, carryZero, carryBlobA, "A", "d1/new file"},
		[6]string{carryFile, carryExec, carryBlobA, carryBlobB, "M", "run.sh"},
	))
	want := []DiffEntry{
		{SrcMode: carryNone, DstMode: carryFile, SrcBlob: carryZero, DstBlob: carryBlobA, Status: "A", Path: "d1/new file"},
		{SrcMode: carryFile, DstMode: carryExec, SrcBlob: carryBlobA, DstBlob: carryBlobB, Status: "M", Path: "run.sh"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if empty := carryParse(t, ""); len(empty) != 0 {
		t.Errorf("an empty list parses to %+v, want no entries", empty)
	}
}

// If someone lets a malformed list through, so a list git did not write compares as a PR's diff, this
// goes red.
func TestParseDiffTreeRefusesMalformed(t *testing.T) {
	for name, raw := range map[string]string{
		"no NUL at the end":   ":" + strings.Join([]string{carryFile, carryFile, carryBlobA, carryBlobB, "M"}, " ") + "\x00f",
		"a head with no path": ":" + strings.Join([]string{carryFile, carryFile, carryBlobA, carryBlobB, "M"}, " ") + "\x00",
		"a head with no mark": strings.Join([]string{carryFile, carryFile, carryBlobA, carryBlobB, "M"}, " ") + "\x00f\x00",
		"four fields":         ":" + strings.Join([]string{carryFile, carryFile, carryBlobA, "M"}, " ") + "\x00f\x00",
		"a rename":            carryRaw([6]string{carryFile, carryFile, carryBlobA, carryBlobA, "R100", "f"}),
		"an empty path":       carryRaw([6]string{carryFile, carryFile, carryBlobA, carryBlobB, "M", ""}),
	} {
		if got, err := ParseDiffTree(raw); err == nil {
			t.Errorf("%s: ParseDiffTree(%q) = %+v, want an error", name, raw, got)
		}
	}
}

// Each case is a way the new head's own diff can part from the reviewed head's. If someone stops
// comparing a field, or the paths, this goes red.
func TestCarryReview(t *testing.T) {
	added := [6]string{carryNone, carryFile, carryZero, carryBlobA, "A", "d1/new"}
	edit := [6]string{carryFile, carryFile, carryBlobA, carryBlobB, "M", "f"}
	reviewed := carryParse(t, carryRaw(added, edit))
	with := func(e [6]string, field int, v string) [6]string { e[field] = v; return e }
	for _, c := range []struct {
		name    string
		head    string
		carried bool
		why     string
	}{
		{"the same diff", carryRaw(added, edit), true, ""},
		{"a new blob after", carryRaw(added, with(edit, 3, carryZero)), false, "its change to f is not the same"},
		{"a new blob before", carryRaw(added, with(edit, 2, carryZero)), false, "its change to f is not the same"},
		{"a new mode after", carryRaw(added, with(edit, 1, carryExec)), false, "its change to f is not the same"},
		{"a new mode before", carryRaw(added, with(edit, 0, carryExec)), false, "its change to f is not the same"},
		{"a new status", carryRaw(added, with(edit, 4, "T")), false, "its change to f is not the same"},
		{"a path it no longer changes", carryRaw(edit), false, "it no longer changes d1/new"},
		{"a path it now changes", carryRaw(added, [6]string{carryNone, carryFile, carryZero, carryBlobB, "A", "e"}, edit), false, "it now changes e"},
		{"the last path gone", carryRaw(added), false, "it no longer changes f"},
		{"a path added last", carryRaw(added, edit, [6]string{carryNone, carryFile, carryZero, carryBlobB, "A", "g"}), false, "it now changes g"},
		{"the path moved", carryRaw(with(added, 5, "d2/new"), edit), false, "it no longer changes d1/new"},
	} {
		carried, why := CarryReview(reviewed, carryParse(t, c.head))
		if carried != c.carried || why != c.why {
			t.Errorf("%s: CarryReview = %v, %q; want %v, %q", c.name, carried, why, c.carried, c.why)
		}
	}
	if carried, why := CarryReview(nil, nil); !carried || why != "" {
		t.Errorf("two empty diffs: CarryReview = %v, %q; want true, \"\"", carried, why)
	}
}
