package handover

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// treesFile holds the trees TestCopyTree builds, and the cases kept was asked about. copyFile holds
// what handover.py gave for each: KEEP and KEEP_MEMORY as it holds them, kept's answers, os.strerror's
// text for each errno a listing can give, and copy_tree's answer over each tree. A script built each
// tree in a temp folder and called copy_tree on it, once, with python3 -I (Python 3.14.7); the PR that
// added them shows the script and its run. This test starts no python3, so it outlives the .py. A
// file's bytes are latin-1 text, one code point per byte.
const (
	treesFile = "testdata/copy/trees.json"
	copyFile  = "testdata/copy/recorded.json"
)

// treeEntry is one file, folder or symlink a tree holds, by its path under the case's root. A
// folder's mode is set once every entry is made.
type treeEntry struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Data   string `json:"data"`
	Mode   string `json:"mode"`
	Mtime  int64  `json:"mtime"`
	Target string `json:"target"`
}

// treeCase is one copy_tree call over a tree. Src is the folder under the case's root that is
// copied, which is also its label. Keep names the allowlist: swarm (KEEP), memory (KEEP_MEMORY) or
// any (every file).
type treeCase struct {
	Name         string      `json:"name"`
	Src          string      `json:"src"`
	Label        string      `json:"label"`
	Machine      bool        `json:"machine"`
	Keep         string      `json:"keep"`
	Known        []string    `json:"known"`
	Slugs        []string    `json:"slugs"`
	Unprivileged bool        `json:"unprivileged"` // root reads what this tree makes unreadable
	Entries      []treeEntry `json:"entries"`
}

type trees struct {
	Kept struct {
		Slugs []string `json:"slugs"`
		Cases [][]any  `json:"cases"`
	} `json:"kept"`
	Cases []treeCase `json:"cases"`
}

// copied is one path the copy left under its destination. A folder has only its path and kind.
type copied struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Data  string `json:"data,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Mtime int64  `json:"mtime,omitempty"`
}

// keepRecord is one entry of KEEP or KEEP_MEMORY; a null folder is ANY_DEPTH.
type keepRecord struct {
	Folder  []string `json:"folder"`
	Pattern string   `json:"pattern"`
}

type copyRecord struct {
	RecordedWith string `json:"recorded_with"`
	Constants    struct {
		Slug       string `json:"SLUG"`
		GHRepo     string `json:"GH_REPO"`
		GHRepoName string `json:"GH_REPO_NAME"`
		NotKept    string `json:"NOT_KEPT"`
	} `json:"constants"`
	Keep       []keepRecord      `json:"keep"`
	KeepMemory []keepRecord      `json:"keep_memory"`
	Strerror   map[string]string `json:"strerror"`
	Kept       []struct {
		Keep  string   `json:"keep"`
		Parts []string `json:"parts"`
		Name  string   `json:"name"`
		Slugs []string `json:"slugs"`
		Want  bool     `json:"want"`
	} `json:"kept"`
	Cases []struct {
		Name    string     `json:"name"`
		Logs    *int       `json:"logs"` // null when copy_tree raised
		Skipped [][]string `json:"skipped"`
		Copied  []copied   `json:"copied"`
		Error   *struct {
			Errno string `json:"errno"`
			Path  string `json:"path"` // under the case's root
		} `json:"error"`
	} `json:"cases"`
}

// decodeStrict reads file into v, failing on a key v's shape does not name.
func decodeStrict(t *testing.T, file string, v any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

// loadCopy reads treesFile and copyFile, failing on an empty table, which would let a case pass
// unchecked.
func loadCopy(t *testing.T) (trees, copyRecord) {
	t.Helper()
	var tr trees
	var r copyRecord
	decodeStrict(t, treesFile, &tr)
	decodeStrict(t, copyFile, &r)
	sizes := []int{len(tr.Cases), len(r.Keep), len(r.KeepMemory), len(r.Strerror), len(r.Kept), len(r.Cases)}
	if slices.Contains(sizes, 0) {
		t.Fatalf("%s or %s has an empty table: sizes %v", treesFile, copyFile, sizes)
	}
	for _, c := range tr.Cases {
		caseClash(t, c)
	}
	return tr, r
}

// caseClash fails on two of c's paths, or folders above them, that differ only in case. The
// recording ran on macOS, whose file system takes them as one path, so its answer would hold one
// file where Linux makes two.
func caseClash(t *testing.T, c treeCase) {
	t.Helper()
	seen := map[string]string{}
	for _, e := range c.Entries {
		parts := strings.Split(e.Path, "/")
		for i := range parts {
			p := strings.Join(parts[:i+1], "/")
			if first, ok := seen[strings.ToLower(p)]; ok && first != p {
				t.Fatalf("%s: %s and %s differ only in case, which macOS takes as one path", c.Name, first, p)
			}
			seen[strings.ToLower(p)] = p
		}
	}
}

// slugSet is names as a Slugs.
func slugSet(names []string) Slugs {
	s := Slugs{}
	for _, n := range names {
		s[n] = true
	}
	return s
}

// anyFile keeps every file, as the recording's keep "any" did: ((ANY_DEPTH, re.compile(".+")),).
var anyFile = []KeepEntry{{AnyDepth: true, Name: regexp.MustCompile(`\A(?:.+)\z`)}}

// keeps is each keep a case names, by its name in the recording.
var keeps = map[string][]KeepEntry{"swarm": Keep, "memory": KeepMemory, "any": anyFile}

// goPattern is the Go form of Python pattern p as copy.go writes it: anchored at both ends, as
// re.fullmatch matches, with \d as \p{Nd}. It fails on any other escape but \. and on a $, whose Go
// forms it does not know.
func goPattern(t *testing.T, p string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		switch {
		case p[i] == '$':
			t.Fatalf("%q holds a $, which Python and Go read apart: write its Go form", p)
		case p[i] != '\\':
			b.WriteByte(p[i])
		case i+1 < len(p) && p[i+1] == 'd':
			b.WriteString(`\p{Nd}`)
			i++
		case i+1 < len(p) && p[i+1] == '.':
			b.WriteString(`\.`)
			i++
		default:
			t.Fatalf("%q holds an escape whose Go form this test does not know", p)
		}
	}
	return `\A(?:` + b.String() + `)\z`
}

// If someone changes a KEEP entry in one language only, or drops one, this goes red.
func TestKeepIsHandoverPys(t *testing.T) {
	_, r := loadCopy(t)
	c := r.Constants
	if Slug != c.Slug || GHRepo != c.GHRepo || NotKept != c.NotKept {
		t.Errorf("a constant differs from handover.py's: %+v", c)
	}
	if got, want := ghRepoName.String(), goPattern(t, c.GHRepoName); got != want {
		t.Errorf("ghRepoName = %s, handover.py's GH_REPO_NAME in Go %s", got, want)
	}
	for _, k := range []struct {
		name      string
		goEntries []KeepEntry
		pyEntries []keepRecord
	}{{"Keep", Keep, r.Keep}, {"KeepMemory", KeepMemory, r.KeepMemory}} {
		if len(k.goEntries) != len(k.pyEntries) {
			t.Errorf("%s has %d entries, handover.py's %d", k.name, len(k.goEntries), len(k.pyEntries))
			continue
		}
		for i, e := range k.goEntries {
			p := k.pyEntries[i]
			if e.AnyDepth != (p.Folder == nil) || (!e.AnyDepth && !slices.Equal(e.Folder, p.Folder)) {
				t.Errorf("%s[%d]'s folder is %q (any depth %v), handover.py's %q", k.name, i, e.Folder, e.AnyDepth, p.Folder)
			}
			if got, want := e.Name.String(), goPattern(t, p.Pattern); got != want {
				t.Errorf("%s[%d] = %s, handover.py's %q in Go %s", k.name, i, got, p.Pattern, want)
			}
		}
	}
}

// If Kept matches a folder or name part loosely (a prefix, ASCII digits for Python's \d), this goes
// red.
func TestKept(t *testing.T) {
	_, r := loadCopy(t)
	for _, c := range r.Kept {
		a := Allowlist{Entries: keeps[c.Keep], Slugs: slugSet(c.Slugs)}
		if got := a.Kept(c.Parts, c.Name); got != c.Want {
			t.Errorf("Kept(%q, %q) under %s = %v, handover.py %v", c.Parts, c.Name, c.Keep, got, c.Want)
		}
	}
}

// errnos is each errno the recording has os.strerror's text for, by its name.
var errnos = map[string]syscall.Errno{
	"EACCES": syscall.EACCES, "EPERM": syscall.EPERM, "ENOENT": syscall.ENOENT, "ENOTDIR": syscall.ENOTDIR,
	"ELOOP": syscall.ELOOP, "EMFILE": syscall.EMFILE, "ENAMETOOLONG": syscall.ENAMETOOLONG, "EIO": syscall.EIO,
}

// If a key of pyStrerror is not the text Go gives its errno on this platform, this goes red.
func TestStrerrorIsPythons(t *testing.T) {
	_, r := loadCopy(t)
	if len(r.Strerror) != len(errnos) || len(pyStrerror) != len(errnos) {
		t.Fatalf("the recording has %d errnos, pyStrerror %d, this test %d", len(r.Strerror), len(pyStrerror), len(errnos))
	}
	for name, want := range r.Strerror {
		e, ok := errnos[name]
		if !ok {
			t.Fatalf("no errno %s in this test", name)
		}
		if got := strerror(&fs.PathError{Op: "open", Path: "x", Err: e}); got != want {
			t.Errorf("strerror(%s) = %q, os.strerror %q", name, got, want)
		}
	}
	if got, want := strerror(&fs.PathError{Op: "open", Path: "x", Err: syscall.EBUSY}), syscall.EBUSY.Error(); got != want {
		t.Errorf("strerror(EBUSY), which pyStrerror does not hold, = %q, want Go's own %q", got, want)
	}
}

// buildTree makes c's entries under root as the recording script made them, and makes every folder
// it set a mode on open again when the test ends, so the temp folder can be removed.
func buildTree(t *testing.T, root string, c treeCase) {
	t.Helper()
	var dirModes []treeEntry
	for _, e := range c.Entries {
		p := filepath.Join(root, e.Path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		var err error
		switch e.Kind {
		case "file":
			err = os.WriteFile(p, latin1(t, e.Data), 0o600)
			if err == nil {
				err = os.Chmod(p, fileMode(t, e.Mode))
			}
			if err == nil {
				err = os.Chtimes(p, time.Unix(0, e.Mtime), time.Unix(0, e.Mtime))
			}
		case "dir":
			err = os.MkdirAll(p, 0o755)
			dirModes = append(dirModes, e)
		case "symlink":
			err = os.Symlink(e.Target, p)
		default:
			t.Fatalf("no such kind %q in %s", e.Kind, treesFile)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range slices.Backward(dirModes) {
		p := filepath.Join(root, e.Path)
		if err := os.Chmod(p, fileMode(t, e.Mode)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
	}
}

// fileMode is the octal mode s.
func fileMode(t *testing.T, s string) fs.FileMode {
	t.Helper()
	m, err := strconv.ParseUint(s, 8, 32)
	if err != nil {
		t.Fatalf("mode %q: %v", s, err)
	}
	return fs.FileMode(m)
}

// listCopy is every path under out, sorted, as the recording lists it.
func listCopy(t *testing.T, out string) []copied {
	t.Helper()
	got := []copied{}
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == out {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		if d.IsDir() {
			got = append(got, copied{Path: rel, Kind: "dir"})
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		runes := make([]rune, len(data))
		for i, b := range data {
			runes[i] = rune(b)
		}
		got = append(got, copied{Path: rel, Kind: "file", Data: string(runes),
			Mode: strconv.FormatUint(uint64(info.Mode().Perm()), 8), Mtime: info.ModTime().UnixNano()})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b copied) int { return strings.Compare(a.Path, b.Path) })
	return got
}

// recordingStore is the store adapter, failing the test when CopyTree opens a file handover.py never
// opened, or lists a folder handover.py skipped without listing it. Paths are judged under root, the
// case's root, where each is its label's path too, as every case's src is its label.
type recordingStore struct {
	iface.Store
	t       *testing.T
	root    string
	reads   map[string]bool // each file handover.py copied, and the one it failed on
	skipped map[string]string
	noList  []string // each folder handover.py skipped unlisted: by its name, as LOCAL or a symlink
}

func newRecordingStore(t *testing.T, root string, c treeCase, skipped [][]string, copies []copied, failed string) *recordingStore {
	s := &recordingStore{Store: store.Files{}, t: t, root: root, reads: map[string]bool{}, skipped: map[string]string{}}
	for _, cp := range copies {
		if cp.Kind == "file" {
			s.reads[c.Src+"/"+cp.Path] = true
		}
	}
	if failed != "" {
		s.reads[failed] = true
	}
	for _, sk := range skipped {
		s.skipped[sk[0]] = sk[1]
		if dir, ok := strings.CutSuffix(sk[0], "/"); ok && !strings.HasPrefix(sk[1], "could not be read") {
			s.noList = append(s.noList, dir)
		}
	}
	return s
}

func (s *recordingStore) rel(p string) string {
	rel, err := filepath.Rel(s.root, p)
	if err != nil {
		s.t.Fatalf("%s is not under %s", p, s.root)
	}
	return filepath.ToSlash(rel)
}

func (s *recordingStore) ReadFile(p string) ([]byte, error) {
	rel := s.rel(p)
	if !s.reads[rel] {
		why := "a file handover.py did not copy"
		switch name := filepath.Base(rel); {
		case SessionLog.MatchString(name) || slices.Contains(strings.Split(rel, "/"), SessionsDir):
			why = "a session log"
		case s.skipped[rel] == whyCredential:
			why = "a credential-named file"
		case s.skipped[rel] == NotKept:
			why = "a file no KEEP entry matches"
		}
		s.t.Errorf("CopyTree read %s, %s", rel, why)
	}
	return s.Store.ReadFile(p)
}

func (s *recordingStore) ReadDir(p string) ([]fs.DirEntry, error) {
	rel := s.rel(p)
	for _, d := range s.noList {
		if rel == d || strings.HasPrefix(rel, d+"/") {
			s.t.Errorf("CopyTree listed %s, in %s, which handover.py skipped unlisted (%s)", rel, d, s.skipped[d+"/"])
		}
	}
	return s.Store.ReadDir(p)
}

// If CopyTree follows a symlinked folder, reads a session log or a file before its name is judged,
// drops a folder it cannot list, lets a credential-named folder through, keeps agents.tsv's session
// column, keeps a file no KEEP entry names, or makes a folder with nothing copied into it, this goes
// red.
func TestCopyTree(t *testing.T) {
	tr, r := loadCopy(t)
	if len(tr.Cases) != len(r.Cases) {
		t.Fatalf("%s has %d trees, %s %d", treesFile, len(tr.Cases), copyFile, len(r.Cases))
	}
	for i, c := range tr.Cases {
		want := r.Cases[i]
		if want.Name != c.Name {
			t.Fatalf("tree %d is %q in %s, %q in %s", i, c.Name, treesFile, want.Name, copyFile)
		}
		t.Run(c.Name, func(t *testing.T) {
			if c.Unprivileged && os.Geteuid() == 0 {
				t.Skip("root reads what this tree makes unreadable")
			}
			root := t.TempDir()
			buildTree(t, root, c)
			failed := ""
			if want.Error != nil {
				failed = want.Error.Path
			}
			st := newRecordingStore(t, root, c, want.Skipped, want.Copied, failed)
			out := filepath.Join(root, "out")
			logs, skipped, err := CopyTree(st, Copy{Src: filepath.Join(root, c.Src), Dest: out, Label: c.Label,
				Keep: Allowlist{Entries: keeps[c.Keep], Slugs: slugSet(c.Slugs)}, Machine: c.Machine, Known: slugSet(c.Known)})
			switch {
			case want.Error != nil:
				if e := errnos[want.Error.Errno]; !errors.Is(err, e) || !strings.Contains(err.Error(), filepath.Join(root, want.Error.Path)) {
					t.Errorf("CopyTree's error = %v, handover.py raised %s on %s", err, want.Error.Errno, want.Error.Path)
				}
			case err != nil:
				t.Errorf("CopyTree failed: %v", err)
			case logs != *want.Logs:
				t.Errorf("CopyTree counted %d session logs, handover.py %d", logs, *want.Logs)
			}
			wantSkipped := []Skip{}
			for _, s := range want.Skipped {
				wantSkipped = append(wantSkipped, Skip{Path: s[0], Why: s[1]})
			}
			if skipped == nil {
				skipped = []Skip{}
			}
			if !slices.Equal(skipped, wantSkipped) {
				t.Errorf("CopyTree skipped\n%q\nhandover.py\n%q", skipped, wantSkipped)
			}
			if got := listCopy(t, out); !slices.Equal(got, want.Copied) {
				t.Errorf("CopyTree left\n%+v\nhandover.py\n%+v", got, want.Copied)
			}
		})
	}
}

// If CopyTree copied the store, its journal or its lock as a plain file, or told the user to copy one by hand,
// this goes red. So it does if a store moved aside as damaged, a file of the same name further down or one in
// the memory folder left the skipped list, where that advice is right.
func TestCopyTreeLeavesTheStoreOut(t *testing.T) {
	src := t.TempDir()
	if err := os.Mkdir(filepath.Join(src, "lead"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"events.tsv", "store.db", "store.db-journal", "store.lock", "store.db.damaged-20270102T030405Z", "lead/store.db"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for machine, want := range map[bool][]string{
		true:  {"store.db.damaged-20270102T030405Z", "lead/store.db"},
		false: {"store.db", "store.db-journal", "store.db.damaged-20270102T030405Z", "store.lock", "lead/store.db"},
	} {
		out := filepath.Join(t.TempDir(), "out")
		_, skipped, err := CopyTree(store.Files{}, Copy{Src: src, Dest: out, Label: SwarmLabel, Keep: Allowlist{Entries: Keep}, Machine: machine})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range skipped {
			got = append(got, strings.TrimPrefix(s.Path, SwarmLabel+"/"))
		}
		if !slices.Equal(got, want) {
			t.Errorf("machine %v: CopyTree skipped %q, want %q", machine, got, want)
		}
		if left := listCopy(t, out); len(left) != 1 || left[0].Path != "events.tsv" {
			t.Errorf("machine %v: CopyTree copied %+v, want events.tsv alone", machine, left)
		}
	}
}

// If a KEEP entry took notified.tsv, a new machine would count as shown what only the old one's desktop
// showed, and its user would not hear of it: this goes red.
func TestCopyTreeLeavesNotifiedBehind(t *testing.T) {
	src, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	for _, name := range []string{"events.tsv", "notified.tsv"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, skipped, err := CopyTree(store.Files{}, Copy{Src: src, Dest: out, Label: SwarmLabel, Keep: Allowlist{Entries: Keep}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Skip{{Path: SwarmLabel + "/notified.tsv", Why: NotKept}}; !slices.Equal(skipped, want) {
		t.Errorf("CopyTree skipped %q, want %q", skipped, want)
	}
	if _, err := os.Stat(filepath.Join(out, "events.tsv")); err != nil {
		t.Errorf("events.tsv was not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "notified.tsv")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("notified.tsv's stat in the copy = %v, want none there", err)
	}
}
