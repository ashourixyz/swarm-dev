package closepanes

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
)

// panesTestCases is the folder of the cases testdata/panes/record.sh recorded from the bash, and
// panesTestRoleCases the Go's own cases of a conduct- name with a role in agents.tsv, which the bash
// never read.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/closepanes/testdata/panes/record.sh
const (
	panesTestCases     = "testdata/panes"
	panesTestRoleCases = "testdata/conduct-roles"
)

// panesTestBacklog is the backlog conductor's name record.sh's conductor_name gives.
const panesTestBacklog = "conduct-backlog-myproject-abc123"

// panesTestAll is the run line's word that sets all, as CLOSE_ALL=1.
const panesTestAll = "all"

// panesTestOverflow is a numbered overflow's suffix, as label_record matches it.
var panesTestOverflow = regexp.MustCompile(`^-[0-9]+$`)

// panesFake is one case's project and the stand-ins record.sh gives the bash.
type panesFake struct {
	t       *testing.T
	dir, w  string
	calls   []string
	out, er bytes.Buffer
}

// path is the project's .swarm/<parts>.
func (f *panesFake) path(parts ...string) string {
	return filepath.Join(append([]string{f.w, ".swarm"}, parts...)...)
}

// lines is the case file name's lines, and false when it is missing.
func (f *panesFake) lines(name string) ([]string, bool) {
	data, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"), true
}

func (f *panesFake) log(format string, a ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
}

// allWord is CLOSE_ALL as record.sh logs it.
func allWord(all bool) string {
	if all {
		return "1"
	}
	return ""
}

// dash is a word as bash's ${x:--} gives it.
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// deps is PanesDeps over the case's project, its funcs the stand-ins.
func (f *panesFake) deps() PanesDeps {
	st := store.Files{}
	state := f.path("state")
	labelRecord := func(rec, label string) bool {
		base := filepath.Base(rec)
		return filepath.Dir(rec) == state && strings.HasPrefix(base, label) &&
			(base == label || panesTestOverflow.MatchString(strings.TrimPrefix(base, label)))
	}
	return PanesDeps{
		Store: st, State: state, Briefs: f.path("briefs"), Stories: filepath.Join(f.w, "board", "stories"),
		Zdotdir: f.path("zdotdir"), Backlog: panesTestBacklog, Max: closeagent.CutLen,
		Out: &f.out, Err: &f.er,
		List: func() Listing {
			f.log("lists")
			var l Listing
			if lines, ok := f.lines("panes"); ok {
				for _, line := range lines {
					l.Panes = append(l.Panes, strings.Fields(line)[0])
				}
			}
			lines, ok := f.lines("agents")
			l.AgentsOK = ok
			for _, line := range lines {
				w := strings.Fields(line)
				l.Agents = append(l.Agents, ListedAgent{Pane: w[0], Name: w[2]})
			}
			return l
		},
		Names: func() []string {
			var r closeagent.Records
			for _, rec := range f.globNames(state, "*") {
				if !strings.Contains(filepath.Base(rec), ".") {
					data, _ := os.ReadFile(rec)
					r.Tabs = append(r.Tabs, string(data))
				}
			}
			for _, md := range append(f.globNames(f.path("briefs"), "*.md"), f.globNames(filepath.Join(f.w, "board", "stories"), "*.md")...) {
				r.Files = append(r.Files, strings.TrimSuffix(filepath.Base(md), ".md"))
			}
			return closeagent.Names(r)
		},
		CloseTabs: func(label, pane string, all bool) { f.log("close_tabs %s %s all=%s", label, dash(pane), allWord(all)) },
		CloseTab: func(rec string, ids []string, pane string, all bool) {
			f.log("close_tab %s %s %s all=%s", filepath.Base(rec), strings.Join(ids, " "), dash(pane), allWord(all))
			panesNoErr(f.t, os.Remove(rec))
			fmt.Fprintf(&f.out, "closed %s\n", filepath.Base(rec))
		},
		TabIDs: func(rec string) ([]string, error) {
			f.log("tab_ids %s", filepath.Base(rec))
			lines, _ := f.lines("tabs")
			for _, line := range lines {
				w := strings.Fields(line)
				if w[0] != filepath.Base(rec) {
					continue
				}
				if slices.Equal(w[1:], []string{"fail"}) {
					return nil, errors.New("herdr could not list")
				}
				return w[1:], nil
			}
			return nil, nil
		},
		HasRecords: func(label string) bool {
			for _, rec := range append([]string{filepath.Join(state, label)}, f.globNames(state, "*")...) {
				if st.IsFile(rec) && labelRecord(rec, label) {
					return true
				}
			}
			return false
		},
		LabelRecord: labelRecord,
		RecordHas: func(rec, pane string) bool {
			data, _ := os.ReadFile(rec)
			return slices.ContainsFunc(strings.Split(string(data), "\n"), func(line string) bool { return panesTestLine(line, pane) })
		},
		RecordDrop: func(rec, pane string) error {
			data, err := os.ReadFile(rec)
			if err != nil {
				return err
			}
			kept := slices.DeleteFunc(strings.SplitAfter(string(data), "\n"), func(line string) bool {
				return panesTestLine(strings.TrimSuffix(line, "\n"), pane)
			})
			if strings.Join(kept, "") == "" {
				return os.Remove(rec)
			}
			return os.WriteFile(rec, []byte(strings.Join(kept, "")), 0o600)
		},
		PaneClose: func(pane string) Reply {
			f.log("pane_close %s", pane)
			lines, _ := f.lines("herdr")
			for _, line := range lines {
				if w := strings.Fields(line); len(w) == 2 && w[0] == pane {
					switch w[1] {
					case "gone":
						return Reply{Err: "pane_not_found\n", Failed: true}
					case "open":
						return Reply{Failed: true}
					}
				}
			}
			return Reply{}
		},
		PaneClosed: func(pane, name, recorded string) { f.log("pane_closed %s %s %s", pane, name, dash(recorded)) },
		Archive:    func(name string) { f.log("archive %s", name) },
		Role: func(name string) string {
			lines, _ := f.lines("roles")
			for _, line := range lines {
				if w := strings.Fields(line); len(w) == 2 && w[0] == name {
					return w[1]
				}
			}
			return ""
		},
	}
}

// panesTestLine is record_has' awk for one line: two fields or fewer, the first pane.
func panesTestLine(line, pane string) bool {
	w := strings.Fields(line)
	return len(w) > 0 && len(w) <= 2 && w[0] == pane
}

// globNames is the paths in dir that pattern matches, sorted.
func (f *panesFake) globNames(dir, pattern string) []string {
	paths, err := filepath.Glob(filepath.Join(dir, pattern))
	panesNoErr(f.t, err)
	return paths
}

// run runs the case's run line, as record.sh does, and returns its outcome.
func (f *panesFake) run(d PanesDeps) Outcome {
	lines, ok := f.lines("run")
	if !ok {
		f.t.Fatal("the case has no run file")
	}
	w := append(strings.Fields(lines[0]), "", "", "", "")
	switch w[0] {
	case "shut":
		return d.Shut(w[1], w[2] == panesTestAll)
	case "close_panes":
		return d.ClosePanes(w[1], w[2] == panesTestAll)
	case "close_pane":
		rec := ""
		if w[3] != "" && w[3] != "-" {
			rec = f.path("state", w[3])
		}
		return d.ClosePane(PaneTarget{Pane: w[1], Name: w[2], Record: rec, Alone: w[4] != ""}, false)
	}
	f.t.Fatalf("unknown run line %q", lines[0])
	return Outcome{}
}

// tree is each folder and file under .swarm/state and .swarm/zdotdir in byte order, a file's lines
// indented, as record.sh's tree prints them.
func (f *panesFake) tree() string {
	var paths []string
	for _, top := range []string{"state", "zdotdir"} {
		_ = filepath.WalkDir(f.path(top), func(p string, _ fs.DirEntry, err error) error {
			if err == nil {
				rel, _ := filepath.Rel(f.path(), p)
				paths = append(paths, rel)
			}
			return nil
		})
	}
	slices.Sort(paths)
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p + "\n")
		if data, err := os.ReadFile(f.path(p)); err == nil {
			for _, line := range strings.SplitAfter(string(data), "\n") {
				if line != "" {
					b.WriteString("  " + line)
				}
			}
		}
	}
	return b.String()
}

// panesCopy copies the case's folder from to the project's to, when the case has one.
func panesCopy(t *testing.T, from, to string) {
	_ = filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		panesNoErr(t, err)
		rel, _ := filepath.Rel(from, p)
		if e.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		}
		data, err := os.ReadFile(p)
		panesNoErr(t, err)
		return os.WriteFile(filepath.Join(to, rel), data, 0o600)
	})
}

// TestPanesRecorded runs each case record.sh recorded from the bash: a builder's pane, a tab's last
// pane closing its tab, alone, a conductor with its epic's tabs, all passed to CloseTabs, the backlog
// conductor, a long name refused under its cut, a conductor not found with no herdr list (die), a pane
// herdr cannot close (kept, the archive skipped), a pane no record holds, a pane herdr has no longer
// and the rest. Its exit, stdout, stderr, the stand-ins' calls and the records left must each equal
// the bash's.
func TestPanesRecorded(t *testing.T) { panesRunCases(t, panesTestCases) }

// A builder of story conduct-x, recorded as a code builder, closes its own pane alone: had close read
// its conduct- name as a conductor's, it would close epic x's tabs too, and the builder case goes red.
// A conductor recorded as conduct still closes its epic's tabs with its own. A close by the cut of a story
// conduct-<x>, which has a brief as a conductor does, leaves the tab of an epic <x> alone.
func TestPanesConductRoles(t *testing.T) { panesRunCases(t, panesTestRoleCases) }

// panesRunCases runs each case under dir: its exit, stdout, stderr, the stand-ins' calls and the
// records left must each equal its want.
func panesRunCases(t *testing.T, dir string) {
	entries, err := os.ReadDir(dir)
	panesNoErr(t, err)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			f := &panesFake{t: t, dir: filepath.Join(dir, e.Name()), w: t.TempDir()}
			panesNoErr(t, os.MkdirAll(f.path("state"), 0o700))
			panesNoErr(t, os.MkdirAll(filepath.Join(f.w, "board", "stories"), 0o700))
			for _, d := range []string{"state", "briefs", "zdotdir"} {
				if _, err := os.Stat(filepath.Join(f.dir, d)); err == nil {
					panesCopy(t, filepath.Join(f.dir, d), f.path(d))
				}
			}
			if _, err := os.Stat(filepath.Join(f.dir, "stories")); err == nil {
				panesCopy(t, filepath.Join(f.dir, "stories"), filepath.Join(f.w, "board", "stories"))
			}
			o := f.run(f.deps())
			if o.Die != "" {
				fmt.Fprintf(&f.er, "swarm: %s\n", o.Die)
			}
			got := fmt.Sprintf("exit %d\n--- out\n%s--- err\n%s--- calls\n%s--- tree\n%s",
				o.Exit(), f.out.String(), strings.ReplaceAll(f.er.String(), f.w, "<project>"),
				panesJoin(f.calls), f.tree())
			want, err := os.ReadFile(filepath.Join(f.dir, "want"))
			panesNoErr(t, err)
			if got != string(want) {
				t.Errorf("Go differs from the case's want\n--- got\n%s--- want\n%s", got, want)
			}
		})
	}
}

// If ClosePanes gave no Missing for a name with no pane or record, or gave one for a name whose own pane,
// tab record or epic's tabs it closed, or for a cut that two recorded names share, a row goes red. With no
// agent list from herdr, the line says the pane may still be open.
func TestPanesMissing(t *testing.T) {
	const cut = "conduct-a-very-long-epic-name-th"
	none := "close: no pane or record was found for %s, so nothing was closed; swarm.sh status lists the names"
	for _, tc := range []struct {
		label, name string
		files       map[string]string // under .swarm
		agents      string            // "" for no agent list
		want        string
	}{
		{"a mistyped name", "skeptic-x", map[string]string{"state/scope-e": "w:p1 skeptic-x-e\n"}, "w:p1 idle skeptic-x-e", none},
		{"a mistyped conductor", "conduct-x", map[string]string{"state/e": "w:p1 conductor\n"}, "w:p1 idle conduct-e", none},
		{"no agent list", "skeptic-x", nil, "", "close: no record was found for %s and herdr gave no agent list, so nothing was closed and its pane may still be open; swarm.sh status lists the names"},
		{"its pane on record", "a", map[string]string{"state/e": "w:p1 a\nw:p2 b\n"}, "w:p1 idle a", ""},
		{"its pane in herdr's list alone", "a", map[string]string{"state/e": "w:p1\nw:p2 b\n"}, "w:p1 idle a", ""},
		{"its tab record alone", "a", map[string]string{"state/a": "w:p2 b\n"}, "w:p2 idle b", ""},
		{"a conductor's epic's tabs alone", "conduct-e", map[string]string{"state/e-2": "w:p2 b\n"}, "w:p2 idle b", ""},
		{"a conductor's cut of two names", cut, map[string]string{"briefs/" + cut + "at-one.md": "", "briefs/" + cut + "at-two.md": ""}, "w:p2 idle b", ""},
	} {
		f := &panesFake{t: t, dir: t.TempDir(), w: t.TempDir()}
		panesNoErr(t, os.MkdirAll(f.path("state"), 0o700))
		panesNoErr(t, os.MkdirAll(f.path("briefs"), 0o700))
		for name, body := range tc.files {
			panesNoErr(t, os.WriteFile(f.path(name), []byte(body), 0o600))
		}
		if tc.agents != "" {
			panesNoErr(t, os.WriteFile(filepath.Join(f.dir, "agents"), []byte(tc.agents+"\n"), 0o600))
		}
		want := tc.want
		if want != "" {
			want = fmt.Sprintf(want, tc.name)
		}
		if o := f.deps().ClosePanes(tc.name, false); o.Missing != want || o.Exit() != ExitClosed {
			t.Errorf("%s: Missing %q, exit %d; want %q, %d", tc.label, o.Missing, o.Exit(), want, ExitClosed)
		}
	}
}

// panesJoin is lines each ended by a newline.
func panesJoin(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// If Exit ranked a weaker outcome over a stronger one, or gave any outcome the wrong code, a row goes red.
func TestPanesExit(t *testing.T) {
	for _, tc := range []struct {
		o    Outcome
		want int
	}{
		{Outcome{}, ExitClosed},
		{Outcome{NoRecord: true}, ExitNoRecord},
		{Outcome{Kept: true}, ExitKept},
		{Outcome{Kept: true, Refused: "r"}, ExitRefused},
		{Outcome{Kept: true, Die: "d"}, ExitDieKept},
	} {
		if got := tc.o.Exit(); got != tc.want {
			t.Errorf("%+v: Exit() = %d, want %d", tc.o, got, tc.want)
		}
	}
	if got := []int{ExitClosed, ExitNoRecord, ExitKept, ExitRefused, ExitDieKept}; !slices.Equal(got, []int{0, 1, 3, 4, 5}) {
		t.Errorf("exit codes = %v, want 0 1 3 4 5", got)
	}
}

// panesNoErr stops the test on err.
func panesNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
