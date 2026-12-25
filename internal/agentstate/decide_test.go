package agentstate

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// decideCasesFile holds what hooks/agent-state.sh did on each case, run by sh with no swarm binary.
const decideCasesFile = "testdata/decide.json"

// The placeholders decide.json writes for the seq after --seq and the hook's pid in a file name.
const (
	decideSeqMark = "<seq>"
	decidePidMark = "<pid>"
	decidePid     = 4242
)

// decideOldMarker is what a case's marker holds before the hook runs, at 0600.
const decideOldMarker = "old-0\n"

// decideFile is one regular file the hook left, its content and its octal mode.
type decideFile struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
}

// decideCase is one recorded run: the hook's state, its stdin, the resume file it starts with (at
// 0644), the marker's age in seconds when there is one, whether a folder takes the temp file's
// name, then the args herdr got (its first is `pane`) and every regular file the folder holds.
type decideCase struct {
	Name      string                `json:"name"`
	State     string                `json:"state"`
	Input     string                `json:"input"`
	Resume    string                `json:"resume"`
	MarkerAge *int                  `json:"marker_age"`
	BlockTemp bool                  `json:"block_temp"`
	Herdr     []string              `json:"herdr"`
	Files     map[string]decideFile `json:"files"`
}

// Each case goes red when Decide drops a rule the hook keeps: the marker only for the pane's own
// session, its age, its removal, the rewrite of each line after --resume through a temp file renamed
// over the argv (a failed write leaves the argv as it was), the LF awk ends an unterminated last line
// with, the move making the new id the pane's session, and release only on prompt_input_exit or logout.
func TestDecideAsTheHookDid(t *testing.T) {
	raw, err := os.ReadFile(decideCasesFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Cases []decideCase }
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Cases) == 0 {
		t.Fatal(decideCasesFile + " holds no case")
	}
	for _, c := range rec.Cases {
		t.Run(c.Name, func(t *testing.T) { decideRun(t, c) })
	}
}

// decideRun sets the case's folder up, runs Decide on it and checks herdr's args and the files.
func decideRun(t *testing.T, c decideCase) {
	dir := t.TempDir()
	argv := filepath.Join(dir, "agent.argv")
	now := time.Unix(1765000000, 0)
	decideWrite(t, argv, c.Resume, 0o644)
	if c.MarkerAge != nil {
		marker := filepath.Join(dir, "agent.clearing")
		decideWrite(t, marker, decideOldMarker, 0o600)
		at := now.Add(-time.Duration(*c.MarkerAge) * time.Second)
		if err := os.Chtimes(marker, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if c.BlockTemp {
		block := argv + "." + strconv.Itoa(decidePid)
		if err := os.Mkdir(block, 0o755); err != nil {
			t.Fatal(err)
		}
		decideWrite(t, filepath.Join(block, "x"), "", 0o644)
	}
	got := Decide(store.Files{}, Input{Fields: hookinput.Fields([]byte(c.Input)), Resume: c.Resume, Pane: idlePane,
		State: c.State, Seq: idleSeq}, DecidePlace{Path: argv, Pid: decidePid, Now: now})
	want := Result{Kind: Nothing}
	if c.Herdr != nil {
		args := slices.Clone(c.Herdr[1:])
		args[slices.Index(args, decideSeqMark)] = strconv.FormatInt(idleSeq, 10)
		want = Result{Kind: Herdr, Args: args}
	}
	if got.Kind != want.Kind || !slices.Equal(got.Args, want.Args) {
		t.Errorf("got %v %q, want %v %q", got.Kind, got.Args, want.Kind, want.Args)
	}
	if files := decideFiles(t, dir); !maps.Equal(files, c.Files) {
		t.Errorf("files: got %v, want %v", files, c.Files)
	}
}

// decideWrite makes path hold content at mode, whatever the umask.
func decideWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// decideFiles is each regular file in dir, named as decide.json names it, with its content and mode.
func decideFiles(t *testing.T, dir string) map[string]decideFile {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]decideFile{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.ReplaceAll(e.Name(), strconv.Itoa(decidePid), decidePidMark)
		files[name] = decideFile{Content: string(content), Mode: fmt.Sprintf("%04o", info.Mode().Perm())}
	}
	return files
}
