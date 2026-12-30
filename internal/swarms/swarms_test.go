package swarms

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// swarmsTestSep and swarmsTestRecord are build.sh's WORKSPACE_SEP and agents.sh's
	// LEAD_AGENTS_RECORD, which the recorder ran the bash with.
	swarmsTestSep    = " · "
	swarmsTestRecord = "agents-workspace"
	// swarmsTestRoot and swarmsTestHash stand for the fixture root and a path's hash in testdata/.
	swarmsTestRoot = "@ROOT@"
	swarmsTestHash = "@HASH:"
	// swarmsTestLink starts a tree.tsv line that makes its path a symlink to the rest.
	swarmsTestLink = "@LINK "
	// swarmsTestUnhashed is the test hash func's answer for a path the recorder hashed none of: it is
	// no label's hash, so a fits that hashes the wrong path finds no match.
	swarmsTestUnhashed = "unhashed"
)

// swarmsTestStore is the real store, with no swarm config outside the fixture root, so a test
// temp folder inside a swarm project or a story worktree reads as the recorder's root did.
type swarmsTestStore struct {
	iface.Store
	root string
}

func (s swarmsTestStore) IsFile(path string) bool {
	return strings.HasPrefix(path, s.root+"/") && s.Store.IsFile(path)
}

// swarmsTestRows is testdata/<name>'s rows split at tabs, its # lines left out.
func swarmsTestRows(t *testing.T, name string, fields int) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		row := strings.SplitN(line, "\t", fields)
		if len(row) != fields {
			t.Fatalf("testdata/%s: %q has %d fields, want %d", name, line, len(row), fields)
		}
		rows = append(rows, row)
	}
	return rows
}

// swarmsTestTree builds tree.tsv's files and symlinks under a new real temp folder, as the recorder does, and
// returns it.
func swarmsTestTree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range swarmsTestRows(t, "tree.tsv", 2) {
		path := filepath.Join(root, row[0])
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if target, ok := strings.CutPrefix(row[1], swarmsTestLink); ok {
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			continue
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := f.WriteString(row[1] + "\n")
		if cerr := f.Close(); werr != nil || cerr != nil {
			t.Fatal(werr, cerr)
		}
	}
	return root
}

// swarmsTestUnquote is a recorded output, Go-quoted without its quotes.
func swarmsTestUnquote(t *testing.T, s string) string {
	t.Helper()
	out, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("%q does not unquote: %v", s, err)
	}
	return out
}

// TestSwarmsMatchesTheBash replays each case the recorder ran agents.sh's swarms over, and wants its
// stdout, or its stop as "swarm: <error>" and exit 1, as the bash printed it. If a label part fits by
// a prefix of the lead's label or the dir's name, prefix-label goes red. If the first board_dir line
// wins, or ~ is not read as HOME, by-board goes red. If a board_dir's .. is taken before the symlink
// ahead of it is resolved, board-link goes red. If fits hashes the dir's name, or no hash is
// tried, by-hash goes red. If the record is not read, or its label is not matched, by-record goes red.
// If a worktree of a repo with no config counts as a dir, unconfigured-worktree goes red.
func TestSwarmsMatchesTheBash(t *testing.T) {
	root := swarmsTestTree(t)
	hashes := map[string]string{}
	for _, row := range swarmsTestRows(t, "hashes.tsv", 2) {
		hashes[row[0]] = row[1]
	}
	hash := func(dir string) string {
		if h, ok := hashes[strings.TrimPrefix(dir, root+"/")]; ok {
			return h
		}
		return swarmsTestUnhashed
	}
	fill := func(text string) []byte {
		for rel, h := range hashes {
			text = strings.ReplaceAll(text, swarmsTestHash+rel+"@", h)
		}
		return []byte(strings.ReplaceAll(text, swarmsTestRoot, root))
	}
	cases := swarmsTestRows(t, "cases.tsv", 4)
	expected := swarmsTestRows(t, "expected.tsv", 4)
	if len(cases) != len(expected) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows: change both by hand", len(cases), len(expected))
	}
	for i, c := range cases {
		want := expected[i]
		if want[0] != c[0] {
			t.Fatalf("expected.tsv row %d is %s, not %s: change both by hand", i, want[0], c[0])
		}
		t.Run(c[0], func(t *testing.T) {
			out, err := Swarms(In{
				Store:      swarmsTestStore{store.Files{}, root},
				Home:       root + "/home",
				Sep:        swarmsTestSep,
				Record:     swarmsTestRecord,
				Hash:       hash,
				Workspaces: fill(c[1]),
				Panes:      fill(c[2]),
				Agents:     fill(c[3]),
			})
			rc, stderr := "0", ""
			if err != nil {
				rc, stderr = "1", "swarm: "+err.Error()+"\n"
			}
			out = strings.ReplaceAll(out, root, swarmsTestRoot)
			if rc != want[1] || out != swarmsTestUnquote(t, want[2]) || stderr != swarmsTestUnquote(t, want[3]) {
				t.Errorf("exit %s, stdout %q, stderr %q; want exit %s, stdout %q, stderr %q",
					rc, out, stderr, want[1], swarmsTestUnquote(t, want[2]), swarmsTestUnquote(t, want[3]))
			}
		})
	}
}

// TestSwarmsStopsOnWhatTheBashCrashedOn wants a stop that names the field or file where the bash
// raised: a label or cwd that is not a string, and a lead-agents record that is not UTF-8. If a field
// that is not a string read as "", the label and cwd rows would print a swarm and go red; if a bad
// record read as no record, the record row would print one.
func TestSwarmsStopsOnWhatTheBashCrashedOn(t *testing.T) {
	root := swarmsTestTree(t)
	record := filepath.Join(root, "e/rec/.swarm/lead", swarmsTestRecord)
	lead := `{"result": {"workspaces": [{"workspace_id": "w-lead", "label": "swarm-lead · rec"}]}}`
	pane := `{"result": {"panes": [{"pane_id": "w-lead:p1", "cwd": "` + root + `/e/rec"}]}}`
	cases := []struct {
		name, workspaces, panes, want string
		badRecord                     bool
	}{
		{"label", `{"result": {"workspaces": [{"workspace_id": "w-lead", "label": 5}]}}`, pane,
			"swarms: herdr gave a workspace list with a label that is not a string", false},
		{"cwd", lead, `{"result": {"panes": [{"pane_id": "w-lead:p1", "cwd": ["a"]}]}}`,
			"swarms: herdr gave a pane list with a cwd that is not a string", false},
		{"record", lead, pane,
			"swarms: " + record + ": 'utf-8' codec can't decode byte 0xff in position 0: invalid start byte", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.badRecord {
				if err := os.WriteFile(record, []byte("\xff\tw-lead\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out, err := Swarms(In{
				Store: swarmsTestStore{store.Files{}, root}, Home: root + "/home", Sep: swarmsTestSep,
				Record: swarmsTestRecord, Hash: func(string) string { return swarmsTestUnhashed },
				Workspaces: []byte(c.workspaces), Panes: []byte(c.panes), Agents: []byte(`{"result": {"agents": []}}`),
			})
			if err == nil || err.Error() != c.want {
				t.Errorf("Swarms = %q, %v; want the stop %q", out, err, c.want)
			}
		})
	}
}
