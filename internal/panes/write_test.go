package panes

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// writeCase is one of testdata/write.json's cases: the state folder's files and agents.tsv before,
// a bash call with its arguments, what herdr's tab list gave, and what bash gave back: its exit, its
// stdout, the files after and the arguments herdr got. A record argument is a name in state.
type writeCase struct {
	Name      string            `json:"name"`
	Call      []string          `json:"call"`
	Files     map[string]string `json:"files"`
	Agents    *string           `json:"agents"`
	Herdr     *writeHerdr       `json:"herdr"`
	Workspace string            `json:"workspace"`
	Exit      int               `json:"exit"`
	Stdout    string            `json:"stdout"`
	After     map[string]string `json:"after"`
	HerdrArgs string            `json:"herdr_args"`
}

// writeHerdr is what the stub herdr printed and its exit.
type writeHerdr struct {
	Stdout string `json:"stdout"`
	Exit   int    `json:"exit"`
}

// writeTabsFake is a herdr tab list that gives a case's output, failing for a non-zero exit, and
// logs each call's arguments as the bash's stub did.
type writeTabsFake struct {
	h    *writeHerdr
	args string
}

func (f *writeTabsFake) TabList(ws string) ([]byte, error) {
	f.args += "tab list --workspace " + ws + "\n"
	if f.h == nil || f.h.Exit != 0 {
		return []byte(""), errors.New("herdr failed")
	}
	return []byte(f.h.Stdout + "\n"), nil
}

// TestWriteRecordedBash replays testdata/write.json: each writer, check and tab read against what
// bin/lib/lifecycle.sh's function gave for the same files and herdr list. If the last line's drop
// kept an empty record, or label_record took a longer label (ce-foo for ce), or has_records took one,
// or record_kept recorded a pane no agents.tsv line names, or tab_ids read the wrong workspace or
// gave no ids for a failed list, its case goes red.
func TestWriteRecordedBash(t *testing.T) {
	data, err := os.ReadFile("testdata/write.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Cases []writeCase }
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Cases {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			state := filepath.Join(root, "state")
			writeFiles(t, state, c.Files)
			agents := filepath.Join(root, "agents.tsv")
			if c.Agents != nil {
				writeFiles(t, root, map[string]string{"agents.tsv": *c.Agents})
			}
			tabs := &writeTabsFake{h: c.Herdr}
			exit, stdout := writeRun(t, writeEnv{store.Files{}, tabs, state, agents, c.Workspace}, c.Call)
			if (exit == 0) != (c.Exit == 0) || exit == 0 && stdout != c.Stdout {
				t.Errorf("%v = exit %d, %q; bash gave exit %d, %q", c.Call, exit, stdout, c.Exit, c.Stdout)
			}
			if got := writeRead(t, state); !maps.Equal(got, c.After) {
				t.Errorf("%v left %q; bash left %q", c.Call, got, c.After)
			}
			if tabs.args != c.HerdrArgs {
				t.Errorf("%v ran herdr with %q; bash ran it with %q", c.Call, tabs.args, c.HerdrArgs)
			}
		})
	}
}

// writeEnv is what a replayed call runs against: the store, herdr's tabs, the state folder,
// agents.tsv and HERDR_WORKSPACE_ID.
type writeEnv struct {
	st                iface.Store
	tabs              iface.Tabs
	state, agents, ws string
}

// writeRun runs the Go for one bash call and gives the exit and stdout bash would.
func writeRun(t *testing.T, e writeEnv, call []string) (int, string) {
	t.Helper()
	exit := func(ok bool) int {
		if ok {
			return 0
		}
		return 1
	}
	path := func() string { return e.state + "/" + call[1] }
	switch call[0] {
	case "record_has":
		return exit(RecordHas(e.st, path(), call[2])), ""
	case "record_drop":
		return exit(RecordDrop(e.st, path(), call[2]) == nil), ""
	case "record_kept":
		ok, err := RecordKept(e.st, e.state, e.agents, Kept{Record: path(), Pane: call[2], Name: call[3], Agent: call[4]})
		if err != nil {
			t.Fatalf("RecordKept: %v", err)
		}
		return exit(ok), ""
	case "label_record":
		return exit(LabelRecord(e.state, path(), call[2])), ""
	case "has_records":
		return exit(HasRecords(e.st, e.state, call[1])), ""
	case "tab_ids":
		ids, err := TabIDs(e.st, e.tabs, path(), e.ws)
		return exit(err == nil), strings.Join(ids, " ") + "\n"
	}
	t.Fatalf("no Go for %s", call[0])
	return 0, ""
}

// writeFiles makes dir with each file in files.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for n, d := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(d), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// writeRead is each file in dir by name.
func writeRead(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[e.Name()] = string(b)
	}
	return got
}

// writeFailingRename is the real store, but its Rename fails.
type writeFailingRename struct{ iface.Store }

func (writeFailingRename) Rename(string, string) error { return errors.New("no rename") }

// If a drop whose rename failed left its temp file, or said nothing, the record would keep a pane
// close counted as dropped, and a later drop would rename the stale temp file over the record.
func TestRecordDropRenameFails(t *testing.T) {
	state := t.TempDir()
	writeFiles(t, state, map[string]string{"t1": "w1:p1 a\nw1:p2 b\n"})
	if err := RecordDrop(writeFailingRename{store.Files{}}, state+"/t1", "w1:p1"); err == nil {
		t.Errorf("RecordDrop() with a failing rename = nil; want an error")
	}
	if got, want := writeRead(t, state), map[string]string{"t1": "w1:p1 a\nw1:p2 b\n"}; !maps.Equal(got, want) {
		t.Errorf("RecordDrop() with a failing rename left %q; want %q", got, want)
	}
}
