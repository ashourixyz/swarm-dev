package leadblock

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reset"
)

// blockProject is a temp project, its board in docs/, holding a ready story s1 with the kind: line
// given ("" for none). It gives a Writer over it, through st (store.Files when nil), whose lock always
// takes, and the project's folder.
func blockProject(t *testing.T, kindLine string, st iface.Store) (frontmatter.Writer, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs/stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if kindLine != "" {
		kindLine += "\n"
	}
	story := "---\nstatus: ready\n" + kindLine + "---\n\n# s1\n"
	if err := os.WriteFile(filepath.Join(dir, "docs/stories/s1.md"), []byte(story), 0o644); err != nil {
		t.Fatal(err)
	}
	if st == nil {
		st = store.Files{}
	}
	lock := func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }
	r := frontmatter.Reader{Store: st, Board: filepath.Join(dir, "docs"), ProjectDir: dir}
	return frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true}, dir
}

// blockRead is the file rel under dir, or "(none)" when it cannot be read (not there).
func blockRead(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		return "(none)"
	}
	return string(b)
}

const (
	blockFile = ".swarm/escalated/s1"
	stateFile = ".swarm/board-state/stories/s1"
)

// Each case is one recorded run of bash's lead_block: the count it printed, the block and the state file
// it left. If the PR list, the default or given none line, or NoKindLine for a story with no kind: line
// went wrong, a case goes red on its field.
func TestBlock(t *testing.T) {
	for _, tc := range []struct {
		name, kind string
		in         Input
		k          int
		block      string
		state      string
	}{
		{name: "PRs listed", kind: "kind: docs",
			in: Input{Slug: "s1", Text: "the text", PRs: `[{"url":"https://x/1"},{"url":"https://x/2"}]`},
			k:  2, block: "the text\n\nThe attempts' PRs:\n\n- https://x/1\n- https://x/2\n",
			state: "kind: lead\nkind@base: docs\nescalated_from: docs\nescalated_from@base:\n"},
		{name: "none with the default line", kind: "kind: code",
			in:    Input{Slug: "s1", Text: "held text", PRs: "[]"},
			block: "held text\n\nNo PR was found on story/s1.\n",
			state: "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n"},
		{name: "none with a given line", kind: "kind: code",
			in:    Input{Slug: "s1", Text: "imp text", PRs: "[]", None: "not listed, look"},
			block: "imp text\n\nnot listed, look\n",
			state: "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n"},
		{name: "an empty PR list reads as none", kind: "kind: code",
			in:    Input{Slug: "s1", Text: "imp text"},
			block: "imp text\n\nNo PR was found on story/s1.\n",
			state: "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n"},
		{name: "no kind: line", kind: "",
			in:    Input{Slug: "s1", Text: "text", PRs: "[]"},
			block: "text\n\nNo PR was found on story/s1.\n",
			state: "kind: lead\nkind@base:\nescalated_from: " + reset.NoKindLine + "\nescalated_from@base:\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, dir := blockProject(t, tc.kind, nil)
			k, err := Block(w, tc.in)
			if err != nil {
				t.Fatalf("Block: %v", err)
			}
			if k != tc.k {
				t.Errorf("count = %d, want %d", k, tc.k)
			}
			if got := blockRead(t, dir, blockFile); got != tc.block {
				t.Errorf("block = %q, want %q", got, tc.block)
			}
			if got := blockRead(t, dir, stateFile); got != tc.state {
				t.Errorf("state file = %q, want %q", got, tc.state)
			}
		})
	}
}

// failWrite is store.Files with the block's WriteAtomic failing with err (nil: written), and setting
// stateFirst when the story's state file was there before it, as a Set before the block leaves it.
type failWrite struct {
	store.Files
	err        error
	stateFirst *bool
	dir        string
}

func (f failWrite) WriteAtomic(path string, data []byte) error {
	if path != filepath.Join(f.dir, blockFile) {
		return f.Files.WriteAtomic(path, data)
	}
	if _, err := os.Stat(filepath.Join(f.dir, stateFile)); err == nil {
		*f.stateFirst = true
	}
	if f.err != nil {
		return f.err
	}
	return f.Files.WriteAtomic(path, data)
}

// Each case is one die bash's lead_block recorded: its text, and the story left as it was, with no
// state file and no block. If Block set kind before the block was in place, or gave another text, a
// case goes red.
func TestBlockFails(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		setup      func(t *testing.T, dir string)
		err        error
	}{
		{name: "a block folder that cannot be made", want: "s1: could not create %s for its block, so the story is left as it was",
			setup: func(t *testing.T, dir string) {
				if err := os.WriteFile(filepath.Join(dir, ".swarm/escalated"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "a temp file that cannot be made", want: "s1: could not write its block in %s, so the story is left as it was",
			err: &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}},
		{name: "a write that fails", want: "s1: could not write its block to %s/s1, so the story is left as it was",
			err: &os.LinkError{Op: "rename", Old: "a", New: "b", Err: fs.ErrPermission}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stateFirst bool
			st := &failWrite{err: tc.err, stateFirst: &stateFirst}
			w, dir := blockProject(t, "kind: code", st)
			st.dir = dir
			if err := os.MkdirAll(filepath.Join(dir, ".swarm"), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.setup != nil {
				tc.setup(t, dir)
			}
			_, err := Block(w, Input{Slug: "s1", Text: "text", PRs: "[]"})
			want := strings.Replace(tc.want, "%s", filepath.Join(dir, ".swarm/escalated"), 1)
			if err == nil || err.Error() != want {
				t.Fatalf("Block err = %v, want %q", err, want)
			}
			if got := blockRead(t, dir, stateFile); got != "(none)" {
				t.Errorf("state file = %q, want none: the story left as it was", got)
			}
			if got := blockRead(t, dir, blockFile); got != "(none)" {
				t.Errorf("block = %q, want none", got)
			}
			if stateFirst {
				t.Error("the state file was written before the block")
			}
		})
	}
}

// The block goes first: a story set kind: lead with no block would leave the lead nothing to decide
// from. If Block set kind before it wrote the block, the store sees a state file at the write and this
// goes red.
func TestBlockWritesBlockFirst(t *testing.T) {
	var stateFirst bool
	st := &failWrite{stateFirst: &stateFirst}
	w, dir := blockProject(t, "kind: code", st)
	st.dir = dir
	if _, err := Block(w, Input{Slug: "s1", Text: "text", PRs: "[]"}); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if stateFirst {
		t.Error("kind was set before the block was written")
	}
	if got := blockRead(t, dir, stateFile); !strings.HasPrefix(got, "kind: lead\n") {
		t.Errorf("state file = %q, want kind: lead", got)
	}
}

// A PR list that is not gh's (not a list, or a PR with no url) is refused before anything is written,
// as bash's json read failed before its mkdir.
func TestBlockBadPRs(t *testing.T) {
	for _, prs := range []string{"{}", `[{"number":1}]`, "not json"} {
		t.Run(prs, func(t *testing.T) {
			w, dir := blockProject(t, "kind: code", nil)
			_, err := Block(w, Input{Slug: "s1", Text: "text", PRs: prs})
			if err == nil || !strings.HasPrefix(err.Error(), "s1: could not read its PRs") {
				t.Fatalf("Block err = %v, want the PRs refused", err)
			}
			if got := blockRead(t, dir, blockFile) + blockRead(t, dir, stateFile); got != "(none)(none)" {
				t.Errorf("left %q, want nothing written", got)
			}
		})
	}
}
