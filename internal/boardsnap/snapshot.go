package boardsnap

import (
	"errors"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The parts of a board path the snapshot reads: each item is <board>/<folder>/<name>.md, and its
// board state is <project>/.swarm/board-state/<folder>/<name> (bash's BOARD_STATE_DIR).
const (
	snapSuffix   = ".md"
	snapReadme   = "README.md"
	snapStateDir = "/.swarm/board-state"
	snapDelim    = "---"
	snapBase     = "@base"
)

// snapFolder is one board folder the snapshot reads: its name, the kind letter board_snap_var gives
// its files, and whether its items have board state (an HLD has none).
type snapFolder struct {
	dir   string
	kind  string
	state bool
}

var (
	snapStories = snapFolder{dir: "stories", kind: "s", state: true}
	snapEpics   = snapFolder{dir: "epics", kind: "e", state: true}
	snapHLD     = snapFolder{dir: "hld", kind: "h"}
	// snapTaken is the order board_snapshot reads the folders in; snapRecorded is board_snap_records'.
	snapTaken    = []snapFolder{snapStories, snapEpics, snapHLD}
	snapRecorded = []snapFolder{snapEpics, snapStories}
)

// Rule is which reader a snapshot answer follows.
type Rule int

const (
	// RuleFM is fm's rule (bash's F): a key's first line anywhere in the file.
	RuleFM Rule = iota
	// RuleGetFM is get_fm's rule (bash's G): a key's first line inside the front matter.
	RuleGetFM
)

// snapItem names one file in the snapshot: its folder's kind letter and its file name.
type snapItem struct {
	kind, name string
}

// snapFile is what the snapshot read of one file: each key's first value anywhere and inside the
// front matter, and from its state file each key's first value and first @base value.
type snapFile struct {
	anywhere, front, state, base map[string]string
}

// Snapshot is one report's read of the board. It is not safe for concurrent use: Written changes it.
type Snapshot struct {
	reader  frontmatter.Reader
	setKeys []string
	// items is nil while no snapshot is live: none was taken, or a write ended it.
	items map[snapItem]snapFile
}

// Take is board_snapshot: one read, through r's store, of each story, epic and HLD file under
// r.Board whose name is letters, digits, ., _ and - with .md (a dot name is never listed), that is a
// regular file and can be read, with its state file under r.ProjectDir's board state. An item whose
// state file is there but cannot be read is left out, so it is read as before. A board with no such
// file takes no snapshot. The error is a board or state folder that is not an absolute path, as bash
// refuses it; the snapshot it returns then holds nothing, so every read goes to the files.
func Take(r frontmatter.Reader) (*Snapshot, error) {
	s := &Snapshot{reader: r, setKeys: frontmatter.SetFMKeys()}
	state := r.ProjectDir + snapStateDir
	if !strings.HasPrefix(r.Board, "/") || !strings.HasPrefix(state, "/") {
		return s, errors.New("boardsnap: the board " + r.Board + " and its state " + state + " must be absolute paths")
	}
	items := map[snapItem]snapFile{}
	for _, folder := range snapTaken {
		// The pattern is fixed, so Glob cannot fail: its one error is a bad pattern.
		paths, _ := r.Store.Glob(r.Board+"/"+folder.dir, "*"+snapSuffix)
		for _, p := range paths {
			name := p[strings.LastIndexByte(p, '/')+1:]
			if f, ok := snapRead(r, folder, state, p, name); ok {
				items[snapItem{kind: folder.kind, name: name}] = f
			}
		}
	}
	if len(items) > 0 {
		s.items = items
	}
	return s, nil
}

// snapRead reads one board file p, named name, in folder, and its state file under state. ok is
// false for a file board_snapshot leaves out.
func snapRead(r frontmatter.Reader, folder snapFolder, state, p, name string) (snapFile, bool) {
	if !snapName(name) || !r.Store.IsFile(p) {
		return snapFile{}, false
	}
	md, err := r.Store.ReadFile(p)
	if err != nil {
		return snapFile{}, false
	}
	f := snapScanItem(md)
	if !folder.state {
		return f, true
	}
	sp := state + "/" + folder.dir + "/" + strings.TrimSuffix(name, snapSuffix)
	if !r.Store.IsFile(sp) {
		return f, true
	}
	b, err := r.Store.ReadFile(sp)
	if err != nil {
		return snapFile{}, false
	}
	f.state, f.base = snapScanState(b)
	return f, true
}

// snapLines is b's lines as awk reads them: split at each newline, a last line with none kept.
func snapLines(b []byte) []string {
	lines := strings.Split(string(b), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// snapScanItem is board_snapshot's read of a board file: for each line that starts with a plain
// name and a colon, the first value of that key anywhere, and the first between the first two ---
// lines. A value is the rest of the line, its leading spaces off.
func snapScanItem(md []byte) snapFile {
	f := snapFile{anywhere: map[string]string{}, front: map[string]string{}}
	delims := 0
	for _, line := range snapLines(md) {
		if line == snapDelim {
			delims++
			continue
		}
		key, rest, ok := strings.Cut(line, ":")
		if !ok || !snapPlainKey(key) {
			continue
		}
		value := strings.TrimLeft(rest, " ")
		if _, held := f.anywhere[key]; !held {
			f.anywhere[key] = value
		}
		if _, held := f.front[key]; !held && delims == 1 {
			f.front[key] = value
		}
	}
	return f
}

// snapScanState is board_snapshot's read of a state file: for each line with a colon after at least
// one byte, the first value of the key before it, or of its <key>@base form as that key's base.
func snapScanState(b []byte) (state, base map[string]string) {
	state, base = map[string]string{}, map[string]string{}
	for _, line := range snapLines(b) {
		key, rest, ok := strings.Cut(line, ":")
		if !ok || key == "" {
			continue
		}
		into := state
		if strings.HasSuffix(key, snapBase) {
			key, into = strings.TrimSuffix(key, snapBase), base
		}
		if _, held := into[key]; !held {
			into[key] = strings.TrimLeft(rest, " ")
		}
	}
	return state, base
}

// snapName is board_snap_var's test of a file name: letters, digits, ., _ and -, then .md.
func snapName(name string) bool {
	stem, ok := strings.CutSuffix(name, snapSuffix)
	if !ok || stem == "" {
		return false
	}
	for i := 0; i < len(stem); i++ {
		if c := stem[i]; !snapWordByte(c) && c != '.' && c != '-' {
			return false
		}
	}
	return true
}

// snapPlainKey is a plain name: a letter or _, then letters, digits and _.
func snapPlainKey(key string) bool {
	if key == "" || (key[0] >= '0' && key[0] <= '9') {
		return false
	}
	for i := 0; i < len(key); i++ {
		if !snapWordByte(key[i]) {
			return false
		}
	}
	return true
}

// snapWordByte is an ASCII letter, digit or _.
func snapWordByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// snapAnswer is the snapshot's value of key for f under rule, and whether it holds one. A state
// value wins for a key the board state holds (SET_FM_KEYS) when its base, if any, is still the file's
// front-matter value; an empty state value is then no value. Otherwise the file's value answers.
func (s *Snapshot) snapAnswer(f snapFile, rule Rule, key string) (string, bool) {
	if v, ok := f.state[key]; ok && slices.Contains(s.setKeys, key) {
		if b, has := f.base[key]; !has || b == f.front[key] {
			return v, v != ""
		}
	}
	if rule == RuleFM {
		v, ok := f.anywhere[key]
		return v, ok
	}
	v, ok := f.front[key]
	return v, ok
}

// snapLookup finds file in the snapshot: a story, epic or HLD file directly under the board's
// folder (its path cut at the last /, never cleaned), that is still there, and that the snapshot read.
func (s *Snapshot) snapLookup(file string) (snapFile, bool) {
	i := strings.LastIndexByte(file, '/')
	if s.items == nil || i < 0 {
		return snapFile{}, false
	}
	for _, folder := range snapTaken {
		if file[:i] != s.reader.Board+"/"+folder.dir {
			continue
		}
		if _, err := s.reader.Store.Stat(file); err != nil {
			return snapFile{}, false
		}
		f, ok := s.items[snapItem{kind: folder.kind, name: file[i+1:]}]
		return f, ok
	}
	return snapFile{}, false
}

// Read is board_snap_read: key's value for file from the snapshot under rule, with a newline, or
// nothing for a key it has no value of, and true. It is false, so the caller reads file itself,
// while no snapshot is live, for a file not in it (new since, gone since, or not a board file it
// read) and for a key that is not a plain name.
func (s *Snapshot) Read(rule Rule, file, key string) (out []byte, ok bool) {
	if !snapPlainKey(key) {
		return nil, false
	}
	f, ok := s.snapLookup(file)
	if !ok {
		return nil, false
	}
	if v, set := s.snapAnswer(f, rule, key); set {
		return []byte(v + "\n"), true
	}
	return nil, true
}

// FM is fm: Read under RuleFM, else the reader's FM over the file and its board state.
func (s *Snapshot) FM(file, key string) (out []byte, printed bool, err error) {
	if out, ok := s.Read(RuleFM, file, key); ok {
		return out, len(out) > 0, nil
	}
	return s.reader.FM(file, key)
}

// GetFMOrGone is get_fm_or_gone: Read under RuleGetFM, else the reader's GetFMOrGone.
func (s *Snapshot) GetFMOrGone(file, key string) (out []byte, printed bool, err error) {
	if out, ok := s.Read(RuleGetFM, file, key); ok {
		return out, len(out) > 0, nil
	}
	return s.reader.GetFMOrGone(file, key)
}

// GetFM is get_fm: GetFMOrGone, with a file that is gone read as no value.
func (s *Snapshot) GetFM(file, key string) (out []byte, printed bool, err error) {
	out, printed, err = s.GetFMOrGone(file, key)
	if errors.Is(err, frontmatter.ErrGone) {
		return nil, false, nil
	}
	return out, printed, err
}

// Records is board_snap_records: for each epic and then each story file on the board now, README.md
// aside, that the snapshot holds, one line per plain-name key: `<e|s> <file name> <key>`, a tab, the
// key's get_fm value (empty for none) and a newline. A file new or gone since has no line. It is ""
// while no snapshot is live.
func (s *Snapshot) Records(keys ...string) string {
	if s.items == nil {
		return ""
	}
	var b strings.Builder
	for _, folder := range snapRecorded {
		paths, _ := s.reader.Store.Glob(s.reader.Board+"/"+folder.dir, "*"+snapSuffix)
		for _, p := range paths {
			name := p[strings.LastIndexByte(p, '/')+1:]
			f, held := s.items[snapItem{kind: folder.kind, name: name}]
			if _, err := s.reader.Store.Stat(p); err != nil || name == snapReadme || !held {
				continue
			}
			for _, k := range keys {
				if !snapPlainKey(k) {
					continue
				}
				v, _ := s.snapAnswer(f, RuleGetFM, k)
				b.WriteString(folder.kind + " " + name + " " + k + "\t" + v + "\n")
			}
		}
	}
	return b.String()
}

// Live is board_snap_live: true while the snapshot stands, false once Written ended it or when none
// was taken.
func (s *Snapshot) Live() bool { return s.items != nil }

// Written is board_snap_written: after a board-state write this process makes during the report, it
// ends the snapshot, so every later read goes to the files and sees the write. A write another
// process makes does not end it.
func (s *Snapshot) Written() { s.items = nil }
