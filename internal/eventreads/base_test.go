package eventreads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBaseRecorded replays each line of testdata/base_bash.txt, which bash's base_merged_from,
// base_accepted_from and base_resolved recorded over testdata/base.tsv and a missing missing.tsv (the PR
// quotes the script): `<function> <file> <slug|_> <sha> = <exit> <stdout>` for the two from-readers and
// `base_resolved <file> <sha> = <exit>`, _ for an empty slug. base.tsv holds merge lines with and without
// from, with a tail, for another slug and an empty one, two for one sha (the newest wins), an older
// alphanumeric head then a newer one that is not, a head followed by a word, and the outcome only in the
// tail; base-accepted lines in the same forms; base-resolved lines under several slugs and the empty one;
// and each line under a command its reader does not read.
func TestBaseRecorded(t *testing.T) {
	data, err := os.ReadFile("testdata/base_bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		call, want, ok := strings.Cut(l, " = ")
		f := strings.Fields(call)
		if !ok || len(f) < 3 {
			t.Fatalf("base_bash.txt line is no recorded call: %q", l)
		}
		code, out, _ := strings.Cut(want, " ")
		path := filepath.Join("testdata", f[1])
		switch f[0] {
		case "base_merged_from", "base_accepted_from":
			if len(f) != 4 || code != "0" {
				t.Fatalf("base_bash.txt line is no from-reader's: %q", l)
			}
			read := BaseMergedFrom
			if f[0] == "base_accepted_from" {
				read = BaseAcceptedFrom
			}
			if got := read(eventreadsDisk{}, path, baseSlug(f[2]), f[3]); got != out {
				t.Errorf("%s: got %q", l, got)
			}
		case "base_resolved":
			found, err := BaseResolved(eventreadsDisk{}, path, f[2])
			if got := baseExit(found, err); got != code {
				t.Errorf("%s: got exit %s", l, got)
			}
		default:
			t.Fatalf("base_bash.txt line names no reader: %q", l)
		}
	}
}

// baseSlug is a recorded slug, "" for _.
func baseSlug(s string) string {
	if s == "_" {
		return ""
	}
	return s
}

// baseExit is the exit bash's base_resolved gave for a read: 0 found, 1 not, 2 where awk could not
// read the file.
func baseExit(found bool, err error) string {
	switch {
	case err != nil:
		return "2"
	case found:
		return "0"
	}
	return "1"
}
