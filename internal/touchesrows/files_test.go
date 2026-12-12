package touchesrows

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// filesTestEntries is Entries over touches alone, in a project folder that holds no file, so no part
// is read as a file the checkout has.
func filesTestEntries(t *testing.T, touches string) []Entry {
	t.Helper()
	return Entries(store.Files{}, map[string]string{"touches": touches}, filepath.Join(t.TempDir(), "proj"), "")
}

// If splitTouches cuts a "..." entry at its commas again, the issue-1937 entry splits into a bare
// values.yaml, which clashes with another story's bare values.yaml, and the first rows go red. If it
// reads ' as a quote, opens a quote mid-entry or with no closing one, or lets a " inside parentheses
// or an escaped \" close one (each gave a bare values.yaml), the rows after them go red.
func TestEntriesKeepsQuotedEntryWhole(t *testing.T) {
	for _, c := range []struct {
		name, touches string
		want          []Entry
	}{
		{"a quoted entry with commas, then a bare file", `["x (new): vendored chart, values.yaml, ...", values.yaml]`,
			[]Entry{{File: "x", Part: "vendored chart, values.yaml, ..."}, {File: "values.yaml"}}},
		{"the issue's entry, in a list where every entry is quoted",
			`["clusters/x/monitoring-a (new): vendored chart, values.yaml, templates/network.yaml", "docs/a.md:b, c"]`,
			[]Entry{{File: "clusters/x/monitoring-a", Part: "vendored chart, values.yaml, templates/network.yaml"}, {File: "docs/a.md", Part: "b, c"}}},
		{"an unquoted list", "[a.sh:f, b.sh]", []Entry{{File: "a.sh", Part: "f"}, {File: "b.sh"}}},
		{"an apostrophe parses as it did", "[tests/codex_test.sh:comments naming codex_review's functions, bin/lib/build.sh:review_brief]",
			[]Entry{{File: "tests/codex_test.sh", Part: "comments naming codex_review's functions"}, {File: "bin/lib/build.sh", Part: "review_brief"}}},
		{"single quotes are text, so their commas cut", "['a.sh, b.sh']", []Entry{{File: "'a.sh"}, {File: "b.sh'"}}},
		{"a quote mid-entry is text", `[d.md:the "a, b" part]`, []Entry{{File: "d.md", Part: `the "a`}, {File: "d.md", Part: `b" part`}}},
		{"an unclosed quote is text", `["a.sh, b.sh]`, []Entry{{File: `"a.sh`}, {File: "b.sh"}}},
		{"a quote inside parentheses inside a quote closes nothing", `["a.sh (the "a, values.yaml, b" part):f", z.sh]`,
			[]Entry{{File: "a.sh", Part: "f"}, {File: "z.sh"}}},
		{"an escaped quote inside parentheses inside a quote", `["a.sh (the \"a, values.yaml, b\" part):f"]`,
			[]Entry{{File: "a.sh", Part: "f"}}},
		{"an escaped quote inside a quote closes nothing", `["docs/a.md:the \"a, values.yaml, b\" section", z.sh]`,
			[]Entry{{File: "docs/a.md", Part: `the \"a, values.yaml, b\" section`}, {File: "z.sh"}}},
	} {
		if got := filesTestEntries(t, c.touches); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Entries(%s) = %+v, want %+v", c.name, c.touches, got, c.want)
		}
	}
}

// If a quoted entry is cut at its commas again, its tail reads as a bare values.yaml and Overlap
// finds the clash issue 1937 reported between two stories in different folders.
func TestQuotedEntryNoLongerClashesWithBareFile(t *testing.T) {
	es := filesTestEntries(t, `["clusters/x/monitoring-a (new): vendored chart, values.yaml, templates/network.yaml"]`)
	bare := Entry{File: "values.yaml"}
	for _, e := range es {
		if Overlap(e, bare) {
			t.Errorf("entry %+v clashes with a bare values.yaml", e)
		}
	}
	if len(es) != 1 {
		t.Errorf("got %d entries, want the one quoted entry: %+v", len(es), es)
	}
}
