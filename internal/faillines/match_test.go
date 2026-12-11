package faillines

import (
	"encoding/json"
	"os"
	"testing"
)

// matchJSON holds Covered's cases. Each want was recorded from fail_lines' own name_pat and file_pat
// in bin/lib/reports.sh, run with re.search over the body's lines that hold FAIL, so this test needs
// no Python.
const matchJSON = "testdata/match.json"

// matchCase is one case: the matchers NamePat and FilePat build from names and files, a PR body,
// and whether the Python found a FAIL line of it that one of them matches.
type matchCase struct {
	Why   string   `json:"why"`
	Names []string `json:"names"`
	Files []string `json:"files"`
	Body  string   `json:"body"`
	Want  bool     `json:"want"`
}

// matchCases reads matchJSON, failing the test when it holds no case of either want, so a file that
// lost its cases or its falses cannot pass.
func matchCases(t *testing.T) []matchCase {
	t.Helper()
	b, err := os.ReadFile(matchJSON)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []matchCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", matchJSON, err)
	}
	seen := map[bool]int{}
	for _, c := range f.Cases {
		seen[c.Want]++
	}
	if seen[true] == 0 || seen[false] == 0 {
		t.Fatalf("%s has %d true and %d false cases; want some of each", matchJSON, seen[true], seen[false])
	}
	return f.Cases
}

// TestCovered goes red when Covered answers a recorded case otherwise than the Python did: a name
// inside a longer word counting (the leading or trailing word check dropped, or \w read as ASCII), an
// expansion or an escaped dollar split wrong, a full stop after a path read as an extension, a path's
// tail inside another path counting, only the first split of the joins or the first place of a name
// tried, or a line split only at \n.
func TestCovered(t *testing.T) {
	for _, c := range matchCases(t) {
		var ms []Matcher
		for _, f := range c.Files {
			ms = append(ms, FilePat(f))
		}
		for _, n := range c.Names {
			ms = append(ms, NamePat(n))
		}
		if got := Covered(ms, c.Body); got != c.Want {
			t.Errorf("%s: Covered(names %q, files %q, body %q) = %v, want %v", c.Why, c.Names, c.Files, c.Body, got, c.Want)
		}
	}
}
