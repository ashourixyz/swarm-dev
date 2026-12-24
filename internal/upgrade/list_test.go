package upgrade

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// listBuilderRoles is bash's BUILDER_ROLES, as the recorder set it.
var listBuilderRoles = []string{"code", "code-risky", "code-sonnet", "docs", "chore", "escalate", "verify"}

// listFail is what a recorded read or Gone gives for one that fails, and listCutRead for a read the
// bound cut off.
const (
	listFail    = "FAIL"
	listCutRead = "CUT"
)

// listCase is one case of testdata/list.json: the inputs the recorder gave bash's functions, the
// steps it ran, and what each printed, exited with and left in the run's list file.
type listCase struct {
	Case     string
	Agents   string
	Panes    []string
	Lead     string
	Versions map[string]string
	Version  string
	Want     string
	Rows     [][]string
	Reads    []string
	Gone     []json.RawMessage
	Close    []string
	Repo     string
	ReadMs   int `json:"read_ms"`
	Steps    []struct{ Do, Name, Role, Mark string }
	Got      []struct {
		Out, Err, List string
		Code           int
	}
	Summary string
	Marks   []string
}

// listRecord is the run's record as bash's folder held it: its marks and kept values as file names,
// its summary, and Left as the recorder's stub printed and marked it.
type listRecord struct {
	files   map[string]string
	summary strings.Builder
	out     *bytes.Buffer
}

func listFile(mark, name string) string {
	if name == "" {
		return mark
	}
	return mark + "-" + name
}

func (r *listRecord) Marked(mark, name string) bool {
	_, ok := r.files[listFile(mark, name)]
	return ok
}
func (r *listRecord) Mark(mark, name string) { r.files[listFile(mark, name)] = "" }
func (r *listRecord) Kept(key, name string) (string, bool) {
	v, ok := r.files[listFile(key, name)]
	return v, ok
}
func (r *listRecord) Keep(key, name, value string) { r.files[listFile(key, name)] = value }
func (r *listRecord) Summary(line string)          { r.summary.WriteString(line + "\n") }
func (r *listRecord) Left(name, why string) {
	r.out.WriteString("[left " + name + ": " + why + "]\n")
	r.Mark(ListMarkLeft, name)
}

// listFakes builds a List over c's inputs, faking each func as the recorder's bash stubs did.
func listFakes(c listCase, out, errOut *bytes.Buffer) *List {
	rec := &listRecord{files: map[string]string{}, out: out}
	reads, gones := 0, 0
	d := ListDeps{
		Record: rec, Out: out, Err: errOut, LeadPane: c.Lead, ReadMs: c.ReadMs, BuilderRoles: listBuilderRoles,
		Agents:   func() string { return c.Agents },
		OwnPanes: func() []string { return c.Panes },
		Version: func(name string) string {
			if v, ok := c.Versions[name]; ok {
				return v
			}
			return "unknown"
		},
		ReadHerdr: func() ([]byte, error) {
			r := c.Reads[reads]
			reads++
			switch r {
			case listFail:
				return nil, errors.New("herdr failed")
			case listCutRead:
				return nil, ErrListCut
			}
			return []byte(r), nil
		},
		Stories: func() ([]upgraderound.Row, error) {
			if c.Rows == nil {
				return nil, errors.New("no table")
			}
			var rows []upgraderound.Row
			for _, r := range c.Rows {
				rows = append(rows, upgraderound.Row{Slug: r[0], Builder: r[1], Review: r[2], Epic: r[3]})
			}
			return rows, nil
		},
		Gone: func([]ListLine, []upgraderound.Row) ([]string, error) {
			g := c.Gone[gones]
			gones++
			var names []string
			if json.Unmarshal(g, &names) != nil {
				return nil, errors.New("gone failed")
			}
			return names, nil
		},
		ConductEpic: func(name string) string { return "epic-of-" + name },
		SkipClosed: func(want string, _ []byte, _ []ListLine) {
			out.WriteString("[closed check: " + want + "]\n")
			for _, n := range c.Close {
				rec.Mark(ListMarkClosed, n)
			}
		},
		Reopen:  func([]ListLine) { out.WriteString("[reopen]\n") },
		Unpause: func(name string) { out.WriteString("[unpause " + name + "]\n") },
		WhatsNew: func(old, version string) string {
			if c.Repo == "" {
				return ""
			}
			return "What changed from " + old + " to " + version + " in " + c.Repo + "\n  - a line"
		},
		ScarReview: func(block string) string {
			var b strings.Builder
			for _, l := range strings.SplitAfter(strings.TrimSuffix(block, "\n"), "\n") {
				b.WriteString("scar: " + strings.TrimSuffix(l, "\n") + "\n")
			}
			return b.String()
		},
	}
	return &List{ListDeps: d}
}

// listStep runs one recorded step, as the recorder ran bash's function, and gives its exit code.
func listStep(l *List, c listCase, i int, out, errOut *bytes.Buffer) int {
	s := c.Steps[i]
	switch s.Do {
	case "reread":
		ok, err := l.Reread(c.Want, c.Version)
		if err != nil {
			errOut.WriteString("swarm: " + err.Error() + "\n") // as upgrade's die prints it
		}
		if !ok {
			return 1
		}
	case "epic":
		out.WriteString(l.Epic(s.Name, s.Role) + "\n")
	case "reviewer":
		if r := l.Reviewer(s.Name, s.Role); slices.Contains(listBuilderRoles, s.Role) {
			out.WriteString(r + "\n") // bash echoes it for a builder role only
		}
	case "mark":
		l.Record.Mark(s.Mark, s.Name)
	}
	return 0
}

// listLoad reads testdata/list.json.
func listLoad(t *testing.T) (cases []listCase, wants []struct {
	Case, Epic, Out string
	Stories         [][]string
}) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "list.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Cases     []listCase
		WantCases []struct {
			Case, Epic, Out string
			Stories         [][]string
		} `json:"want_cases"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("testdata/list.json: %v", err)
	}
	return rec.Cases, rec.WantCases
}

// TestListIsBashs replays each case of testdata/list.json, recorded from bash's upgrade_reread and
// the functions it runs, with every other function stubbed as listFakes fakes it. Each step prints
// what bash printed, on stdout and stderr, exits as it did and leaves the same list; at the end the
// summary and the run's marks are bash's. If List chose the kind before the newest record, listed
// another project's pane or the lead's, read a 6-field line, or lost a name's first place; if Reread
// printed the not-known line on every failure, the cut line wrongly, or ran the closed check before
// the `will move:` line; if an agent that left the list were forgotten; if SkipGone skipped a paused
// conductor or one twice, or skipped any on a Gone that failed; if WhatsNewOnce printed twice, with
// every agent on the version, or after `will move:`; or if Epic or Reviewer read the table wrongly, a
// case goes red.
func TestListIsBashs(t *testing.T) {
	cases, _ := listLoad(t)
	if len(cases) < 18 {
		t.Fatalf("testdata/list.json holds %d cases, want at least 18", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Case, func(t *testing.T) {
			var out, errOut bytes.Buffer
			l := listFakes(c, &out, &errOut)
			for i, want := range c.Got {
				out.Reset()
				errOut.Reset()
				code := listStep(l, c, i, &out, &errOut)
				if out.String() != want.Out || errOut.String() != want.Err || code != want.Code {
					t.Errorf("step %d (%s): got exit %d, stdout %q, stderr %q; bash gave %d, %q, %q",
						i+1, c.Steps[i].Do, code, out.String(), errOut.String(), want.Code, want.Out, want.Err)
				}
				if got := listText(l); got != want.List {
					t.Errorf("step %d (%s): list %q, bash left %q", i+1, c.Steps[i].Do, got, want.List)
				}
			}
			rec := l.Record.(*listRecord)
			if rec.summary.String() != c.Summary {
				t.Errorf("summary %q, bash gave %q", rec.summary.String(), c.Summary)
			}
			var marks []string
			for f := range rec.files {
				marks = append(marks, f)
			}
			slices.Sort(marks)
			if !slices.Equal(marks, c.Marks) {
				t.Errorf("marks %q, bash left %q", marks, c.Marks)
			}
		})
	}
}

// listText is the run's list as bash's list file holds it: "" before the first read that worked.
func listText(l *List) string {
	var b strings.Builder
	for _, x := range l.Lines {
		b.WriteString(x.String() + "\n")
	}
	return b.String()
}

// TestWantIsBashs: testdata/list.json's want cases hold what bash's upgrade_want printed for an epic,
// the backlog and no epic over one board, its conductor_name stubbed as conduct-<epic>. If Want
// dropped the review agent, matched backlog to a story whose epic: says backlog, did not cut a long
// slug, or gave a name for no epic, a case goes red.
func TestWantIsBashs(t *testing.T) {
	_, wants := listLoad(t)
	if len(wants) != 4 {
		t.Fatalf("testdata/list.json holds %d want cases, want 4", len(wants))
	}
	for _, w := range wants {
		t.Run(w.Case, func(t *testing.T) {
			var stories []upgraderound.Story
			for _, s := range w.Stories {
				stories = append(stories, upgraderound.Story{Slug: s[0], Epic: s[1]})
			}
			got := Want(w.Epic, "conduct-"+w.Epic, stories)
			if got != "" {
				got += "\n"
			}
			if got != w.Out {
				t.Errorf("Want(%q) = %q, bash gave %q", w.Epic, got, w.Out)
			}
		})
	}
}
