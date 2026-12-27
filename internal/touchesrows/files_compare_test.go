package touchesrows

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// filesTree is the frozen tree the file-reader cases read, in place of @ROOT@ in pyFiles: proj, a
// project with a Makefile, and bare, one without; repos, with a repo that has a Makefile and one that
// has not; state, the board's state files; and events. A .keep holds a folder a case needs empty of
// files, as git keeps no empty folder. The bytes matter: CRLF, lone CRs and bad UTF-8 are cases.
const filesTree = "testdata/py/tree"

// fcase is one file-reader input and Want, the answer touches_rows.py gave: "error" for a reader that
// raised. Op names the reader: front (Path, State), entries (FM, Project, Repos), front_entries
// (entries over front's result), events (Path) and time (Text, through strptime and timegm alone).
type fcase struct {
	Name, Op       string
	Path, State    string
	FM             map[string]string
	Project, Repos string
	Text           string
	Want           json.RawMessage
}

// pyFloat is f as Python's repr writes it, for the values ok_events gives: a shortest form that
// reads back, in fixed point with at least one decimal, and in exponent form past 1e16 or below 1e-4.
func pyFloat(f float64) string {
	if a := max(f, -f); a != 0 && (a < 1e-4 || a >= 1e16) {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// goFiles runs c through the Go readers.
func goFiles(t *testing.T, c fcase) string {
	t.Helper()
	st := store.Files{}
	entries := func(es []Entry) string {
		q := make([]string, len(es))
		for i, e := range es {
			q[i] = pyList([]string{e.Repo, e.File, e.Part})
		}
		return "[" + strings.Join(q, ", ") + "]"
	}
	switch c.Op {
	case "front":
		fm, err := Front(st, c.Path, c.State)
		if err != nil {
			return `"error"`
		}
		return pyMap(fm)
	case "entries":
		return entries(Entries(st, c.FM, c.Project, c.Repos))
	case "front_entries":
		fm, err := Front(st, c.Path, c.State)
		if err != nil {
			return `"error"`
		}
		return entries(Entries(st, fm, c.Project, c.Repos))
	case "events":
		ev, err := OkEvents(st, c.Path)
		if err != nil {
			return `"error"`
		}
		return pyEvents(ev)
	case "time":
		if secs, ok := parseTime(c.Text); ok {
			return strconv.FormatInt(secs, 10)
		}
		return "null"
	}
	t.Fatalf("case %q: unknown op %q", c.Name, c.Op)
	return ""
}

// pyEvents is ok_events' map as it was recorded: [command, target, [secs, ...]] rows sorted.
func pyEvents(ev map[EventKey][]float64) string {
	keys := make([]EventKey, 0, len(ev))
	for k := range ev {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Command != keys[j].Command {
			return keys[i].Command < keys[j].Command
		}
		return keys[i].Target < keys[j].Target
	})
	rows := make([]string, len(keys))
	for i, k := range keys {
		ts := make([]string, len(ev[k]))
		for j, f := range ev[k] {
			ts[j] = pyFloat(f)
		}
		rows[i] = "[" + pyString(k.Command) + ", " + pyString(k.Target) + ", [" + strings.Join(ts, ", ") + "]]"
	}
	return "[" + strings.Join(rows, ", ") + "]"
}

// TestFilesMatchPython runs every file-reader case through the Go over the frozen tree and wants what
// touches_rows.py printed for it over the same files, byte for byte.
func TestFilesMatchPython(t *testing.T) {
	root, err := filepath.Abs(filesTree)
	if err != nil {
		t.Fatal(err)
	}
	var cs []fcase
	pyLoad(t, pyFiles, root, &cs)
	if len(cs) == 0 {
		t.Fatalf("%s holds no case", pyFiles)
	}
	t.Logf("%d cases", len(cs))
	for _, c := range cs {
		if g := goFiles(t, c); g != string(c.Want) {
			t.Errorf("case %q (%s): python %s, go %s", c.Name, c.Op, clip(string(c.Want)), clip(g))
		}
	}
}
