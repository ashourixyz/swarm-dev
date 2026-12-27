package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readOnlyHome is the plugin's folder from this package's directory, where go test runs.
const readOnlyHome = "../.."

// readOnlyBashArms is the read-only names that are still arms of bin/swarm.sh's dispatch, with no entry. The
// lead allowed these by name on 2026-12-27 (board PR #2945). The list only shrinks: a name leaves it when
// it gains its entry or is deleted, and frame-go-wire needs it empty.
var readOnlyBashArms = []string{
	"_api-stopped", "_board-rel", "_close-idle-start", "_epic-planned", "_lead-reads", "_lead-starts",
	"_mtime", "_name", "_next-reads", "_pane", "_record-incident", "_restack-children", "_target", "_trusted",
}

// readOnlyBad lists, sorted, each of names that is a fixture of table, or has no entry there and is not in
// arms, and each of arms that has an entry or is not in names.
func readOnlyBad(names []string, table map[string]entry, arms []string) []string {
	var bad []string
	for _, name := range names {
		e, held := table[name]
		if e.fixture {
			bad = append(bad, name+" is a fixture, not a command")
		}
		if !held && !slices.Contains(arms, name) {
			bad = append(bad, name+" has no entry in the table")
		}
	}
	for _, name := range arms {
		if _, held := table[name]; held {
			bad = append(bad, name+" has an entry now: take it off readOnlyBashArms")
		}
		if !slices.Contains(names, name) {
			bad = append(bad, name+" is not read-only: take it off readOnlyBashArms")
		}
	}
	slices.Sort(bad)
	return bad
}

// If readOnly or bin/readonly/ names a command the binary lacks or a fixture, or a bash arm gains its entry
// and stays on the list, this goes red. So it does when bin/readonly/ is left unread, as some arms are there.
func TestReadOnlyNamesAreEntries(t *testing.T) {
	for _, bad := range readOnlyBad(readOnlyNames(store.Files{}, readOnlyHome), entries, readOnlyBashArms) {
		t.Error(bad)
	}
}

// If the check above stops catching any one of its cases, this goes red.
func TestReadOnlyCheckCatchesEachCase(t *testing.T) {
	table := map[string]entry{"real": {}, "fix": {fixture: true}}
	for _, tc := range []struct {
		name        string
		names, arms []string
		want        []string
	}{
		{"an entry and a listed arm", []string{"real", "arm"}, []string{"arm"}, nil},
		{"a name with no entry", []string{"real", "gone"}, nil, []string{"gone has no entry in the table"}},
		{"a fixture", []string{"fix"}, nil, []string{"fix is a fixture, not a command"}},
		{"an arm with an entry", []string{"real"}, []string{"real"},
			[]string{"real has an entry now: take it off readOnlyBashArms"}},
		{"an arm that is not read-only", []string{"real"}, []string{"arm"},
			[]string{"arm is not read-only: take it off readOnlyBashArms"}},
	} {
		if got := readOnlyBad(tc.names, table, tc.arms); !slices.Equal(got, tc.want) {
			t.Errorf("%s: readOnlyBad = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// If readOnly loses its order or holds a name twice, this goes red.
func TestReadOnlyIsSorted(t *testing.T) {
	if want := slices.Compact(slices.Sorted(slices.Values(readOnly))); !slices.Equal(readOnly, want) {
		t.Errorf("readOnly = %q, want each name once, sorted: %q", readOnly, want)
	}
}

// If isReadOnly leaves bin/readonly/ unread, or takes a name there that bin/swarm.sh's glob does not, this
// goes red.
func TestIsReadOnly(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin", "readonly")
	if err := os.MkdirAll(filepath.Join(dir, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"_in-folder", "README.md", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("writes nothing\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("_in-folder", filepath.Join(dir, "_link")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"status": true, "_in-folder": true, "_link": true,
		"README.md": false, ".hidden": false, "folder": false, "merge": false, "": false,
		"../readonly/_in-folder": false,
	} {
		if got := isReadOnly(store.Files{}, home, name); got != want {
			t.Errorf("isReadOnly(%q) = %v, want %v", name, got, want)
		}
	}
	if none := t.TempDir(); !isReadOnly(store.Files{}, none, "status") || isReadOnly(store.Files{}, none, "_in-folder") {
		t.Error("with no bin/readonly/, isReadOnly is not true for readOnly's names alone")
	}
}
