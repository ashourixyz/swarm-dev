package conductornote

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// storyTestData holds the cases of record.sh and the rows bash gave for them. Its header says how
// to read both.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/conductornote/testdata/story/record.sh
const storyTestData = "testdata/story/"

// storyTestRow is what a case gave: bash's exit status, its stdout, and the notes conductor_note was
// given, each "<group>|<ready>|<finish>|<what>|<text>".
type storyTestRow struct {
	status        int
	stdout, notes string
}

var errStoryTestRead = errors.New("the test's read fails")

// storyTestStore is the real store, but that reads of the files in left fail once that many have passed.
type storyTestStore struct {
	store.Files
	left map[string]int
}

func (s storyTestStore) ReadFile(path string) ([]byte, error) {
	if n, ok := s.left[path]; ok {
		if n == 0 {
			return nil, errStoryTestRead
		}
		s.left[path] = n - 1
	}
	return s.Files.ReadFile(path)
}

// storyTestCase is one cases.tsv row, laid out under a new root.
type storyTestCase struct {
	rule, name string
	arg        map[string]string // the fields that are no file, over record.sh's defaults
	d          StoryNoteDeps
	got        storyTestRow
	warned     []error
	tmp        string
}

// TestStoryRecorded runs StoryNote and ReviewNote over each case record.sh ran the bash over, and wants
// bash's status, stdout and notes. A case's name in cases.tsv says what rule it holds. It also wants no
// note left in the temp folder.
func TestStoryRecorded(t *testing.T) {
	want := map[string]storyTestRow{}
	for _, f := range storyTestLines(t, "expected.tsv") {
		status, err := strconv.Atoi(f[2])
		out, err1 := strconv.Unquote(`"` + f[3] + `"`)
		notes, err2 := strconv.Unquote(`"` + f[4] + `"`)
		if err := errors.Join(err, err1, err2); err != nil {
			t.Fatalf("expected.tsv: %q: %v", f, err)
		}
		want[f[0]+" "+f[1]] = storyTestRow{status, out, notes}
	}
	cases := storyTestLines(t, "cases.tsv")
	if len(cases) == 0 || len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for _, f := range cases {
		t.Run(f[0]+"-"+f[1], func(t *testing.T) {
			w, ok := want[f[0]+" "+f[1]]
			if !ok {
				t.Fatal("expected.tsv has no row for it")
			}
			c := storyTestNew(t, f)
			c.run()
			if c.got != w {
				t.Errorf("got  %+v\nwant %+v", c.got, w)
			}
			if left, _ := os.ReadDir(c.tmp); len(left) != 0 {
				t.Errorf("the temp folder still holds %v", left)
			}
		})
	}
}

// If a read that the note went on without is not handed to Warn, or one that went well is, this goes red.
func TestStoryWarns(t *testing.T) {
	for _, f := range storyTestLines(t, "cases.tsv") {
		c := storyTestNew(t, f)
		c.run()
		want := slices.Contains([]string{"epic-deps-unread", "deps-unread", "deps-unread-backlog", "fix-main-deps-unread"}, c.name)
		if got := len(c.warned) > 0; got != want {
			t.Errorf("%s %s: warned %v; want a warning: %v", c.rule, c.name, c.warned, want)
		}
		for _, err := range c.warned {
			if !errors.Is(err, errStoryTestRead) {
				t.Errorf("%s %s: warned %v; want the read's error", c.rule, c.name, err)
			}
		}
	}
}

// run calls the case's rule and keeps its status.
func (c *storyTestCase) run() {
	if c.rule == "r" {
		ReviewNote(c.d, c.arg["slug"], c.arg["group"], c.arg["url"])
		return
	}
	if err := StoryNote(c.d, StoryMerged{URL: c.arg["url"], Slug: c.arg["slug"], Epic: c.arg["group"], Why: c.arg["why"]}); err != nil {
		c.got.status = 1
	}
}

// storyTestNew lays the case in fields f out as record.sh does, with the stubs it names as fakes.
func storyTestNew(t *testing.T, f []string) *storyTestCase {
	t.Helper()
	root := t.TempDir()
	project := root + "/project"
	board := project + "/docs"
	c := &storyTestCase{rule: f[0], name: f[1], tmp: root + "/tmp", arg: map[string]string{
		"slug": "s", "group": "e", "url": "https://github.com/o/r/pull/7"}}
	st := storyTestStore{left: map[string]int{}}
	for _, dir := range []string{board + "/stories", board + "/epics", project + "/.swarm/board-state/stories", project + "/.git", c.tmp} {
		storyTestMkdir(t, dir)
	}
	var stories, epics []string
	for _, kv := range f[2:] {
		key, v, _ := strings.Cut(kv, "=")
		kind, slug, _ := strings.Cut(key, ":")
		lines := strings.ReplaceAll(v, ";", "\n") + "\n"
		switch kind {
		case "story":
			stories = append(stories, board+"/stories/"+slug+".md")
			storyTestWrite(t, stories[len(stories)-1], "---\n"+lines+"---\n")
		case "epic":
			epics = append(epics, board+"/epics/"+slug+".md")
			storyTestWrite(t, epics[len(epics)-1], "---\n"+lines+"---\n")
		case "state":
			storyTestWrite(t, project+"/.swarm/board-state/stories/"+slug, lines)
		case "wt":
			for _, s := range strings.Fields(v) {
				storyTestMkdir(t, root+"/project-wt/"+s)
			}
		default:
			c.arg[key] = v
		}
	}
	if v := c.arg["unreadable"]; v != "" {
		st.left[board+"/"+v] = 0
	}
	if c.arg["deps"] != "" {
		for _, s := range stories {
			st.left[s] = 2 // its epic: and status:
		}
	}
	if c.arg["epicdeps"] != "" {
		for _, e := range epics {
			st.left[e] = 1 // its status:
		}
	}
	if c.arg["tmp"] == "gone" {
		c.tmp += "/gone"
	}
	c.d = StoryNoteDeps{
		Graph: graph.Graph{Reader: frontmatter.Reader{Store: st, Board: board, ProjectDir: project}},
		Store: st, Tmp: c.tmp, Agent: c.arg["agent"],
		Note: func(r StoryNoteRequest) {
			text, err := os.ReadFile(r.File)
			if err != nil {
				t.Errorf("the note cannot be read: %v", err)
			}
			finish := ""
			if r.Finish {
				finish = "1"
			}
			c.got.notes += strings.Join([]string{r.Group, r.Ready, finish, r.What, string(text)}, "|")
		},
		NoteGroup: func(slug, epic string) string {
			if strings.HasPrefix(slug, "fix-main-") && c.arg["owner"] != "" {
				return c.arg["owner"]
			}
			if epic == "" {
				return "-"
			}
			return epic
		},
		OneOffStarted: func(slug string) bool { return slices.Contains(strings.Fields(c.arg["started"]), slug) },
		AgentKind:     func(kind string) bool { return slices.Contains([]string{"", "code", "docs", "chore"}, kind) },
		RepoDir:       func(name string) (string, error) { return base.RepoDir(st, project, root+"/repos", name) },
		Conductor: func(group string) string {
			if group == "-" {
				return "conduct-backlog"
			}
			return "conduct-" + group
		},
		Say:  func(line string) { c.got.stdout += line + "\n" },
		Warn: func(err error) { c.warned = append(c.warned, err) },
	}
	return c
}

// storyTestLines is the fields of each line of a storyTestData file, but for its # lines.
func storyTestLines(t *testing.T, name string) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(storyTestData, name))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if !strings.HasPrefix(l, "#") {
			out = append(out, strings.Split(l, "\t"))
		}
	}
	return out
}

func storyTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func storyTestMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
