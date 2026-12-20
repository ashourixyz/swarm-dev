package conductornote

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// readyTestData holds record.sh, its cases, the rows bash gave for them and the git fixture both sides
// run. record.sh's header says how to read them.
const readyTestData = "testdata/ready/"

// readyTestBound is the bound ReadyTell must give herdr's list.
const readyTestBound = 7 * time.Second

// readyTestName finds the agents' names in readyTestCase.list's answer.
var readyTestName = regexp.MustCompile(`"name":"([^"]*)"`)

// readyTestRow is what a case gave: bash's exit status and its stdout, in which each stub that acts
// printed what it was given.
type readyTestRow struct {
	status int
	stdout string
}

// readyTestCase is one cases.tsv row: its board files and its other fields, over record.sh's defaults.
type readyTestCase struct {
	t     *testing.T
	root  string
	files []string
	v     map[string]string
	out   strings.Builder
}

// TestReadyRecorded runs ReadyTell over each case record.sh ran the bash over, on a fixture repo made the
// same way, and wants bash's status and stdout. A case's name says what rule it holds. It also wants
// nothing left in the temp folder.
func TestReadyRecorded(t *testing.T) {
	want := map[string]readyTestRow{}
	for _, f := range readyTestLines(t, "expected.tsv") {
		status, err := strconv.Atoi(f[1])
		out, err1 := strconv.Unquote(`"` + f[2] + `"`)
		if err := errors.Join(err, err1); err != nil {
			t.Fatalf("expected.tsv: %q: %v", f, err)
		}
		want[f[0]] = readyTestRow{status, out}
	}
	cases := readyTestLines(t, "cases.tsv")
	if len(cases) == 0 || len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows: run record.sh", len(cases), len(want))
	}
	for _, f := range cases {
		t.Run(f[0], func(t *testing.T) {
			t.Parallel()
			w, ok := want[f[0]]
			if !ok {
				t.Fatal("expected.tsv has no row for it: run record.sh")
			}
			c := readyTestNew(t, f[1:])
			if got := c.run(); got != w {
				t.Errorf("got  %+v\nwant %+v", got, w)
			}
			if left, _ := os.ReadDir(c.root + "/tmp"); len(left) != 0 {
				t.Errorf("the temp folder still holds %v", left)
			}
		})
	}
}

// readyTestNew is a case with the given cases.tsv fields.
func readyTestNew(t *testing.T, fields []string) *readyTestCase {
	t.Helper()
	c := &readyTestCase{t: t, root: t.TempDir(), v: map[string]string{
		"rel": "docs/", "pulled": "yes", "upstream": "yes", "reconcile": "0", "list": "ok", "tmp": "tmp"}}
	for _, f := range fields {
		k, v, _ := strings.Cut(f, "=")
		if strings.Contains(k, ":") {
			c.files = append(c.files, f)
		} else {
			c.v[k] = v
		}
	}
	return c
}

// run makes the case's repo and runs ReadyTell over it.
func (c *readyTestCase) run() readyTestRow {
	c.t.Helper()
	args := append([]string{readyTestData + "fixture.sh", c.root, c.v["rel"], c.v["pulled"]}, c.files...)
	made, err := exec.Command("bash", args...).Output()
	if err != nil {
		c.t.Fatalf("fixture.sh: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(made), "\n"), "\n")
	oid, row := lines[0], readyTestRow{}
	err = ReadyTell(c.deps(), BoardMerged{URL: "https://github.com/o/r/pull/7", OID: oid, Prev: oid + "^1",
		Files: lines[1:], Before: c.list("before", ";")})
	if err != nil {
		row.status = 1
	}
	row.stdout = strings.NewReplacer(c.root, "ROOT", oid[:7], "OID").Replace(c.out.String())
	return row
}

// deps is the case's ReadyTellDeps: the real store and git, and record.sh's stubs as fakes.
func (c *readyTestCase) deps() ReadyTellDeps {
	project := c.root + "/project"
	return ReadyTellDeps{
		FM:    frontmatter.Reader{Store: store.Files{}, Board: strings.TrimSuffix(project+"/"+c.v["rel"], "/"), ProjectDir: project},
		Store: store.Files{}, Repo: git.Repo{}, BoardRel: c.v["rel"], Tmp: c.root + "/" + c.v["tmp"], Bound: readyTestBound,
		AgentKind:         func(kind string) bool { return slices.Contains([]string{"", "code", "docs", "chore"}, kind) },
		HasUpstream:       func() bool { return c.v["upstream"] == "yes" },
		Reconcile:         c.reconcile,
		Record:            func(command, target, outcome string) { c.say("EVENT " + command + " " + target + " " + outcome) },
		Agents:            c.agents,
		RunningConductors: readyTestRunning,
		ConductEpic:       func(conductor string) string { return strings.TrimPrefix(conductor, "conduct-") },
		Note:              c.note,
		BoardReady:        func() []string { return c.list("now", ";") },
		EpicHasStories:    func(epic string) bool { return slices.Contains(c.list("has", " "), epic) },
		EpicBuilt:         func(epic string) bool { return slices.Contains(c.list("built", " "), epic) },
		PlannableEpics:    func() []string { return c.list("plannable", " ") },
		ConductReady:      func(groups []string) { c.say("CONDUCT --say " + strings.Join(groups, " ")) },
		Say:               c.say,
	}
}

// reconcile writes the case's die lines to dieFile, which must be a file made for it, or "" with no temp
// folder to make one in.
func (c *readyTestCase) reconcile(dieFile string) int {
	c.say("RECONCILE")
	if info, err := os.Stat(dieFile); (dieFile == "") != (c.v["tmp"] != "tmp") || dieFile != "" && (err != nil || info.Size() != 0) {
		c.t.Errorf("reconcile got the die file %q: %v", dieFile, err)
	}
	if c.v["die"] != "" {
		if err := os.WriteFile(dieFile, []byte(strings.ReplaceAll(c.v["die"], ";", "\n")+"\n"), 0o600); err != nil {
			c.t.Error(err)
		}
	}
	code, err := strconv.Atoi(c.v["reconcile"])
	if err != nil {
		c.t.Error(err)
	}
	return code
}

// agents is herdr's list, as record.sh's herdr gives it.
func (c *readyTestCase) agents(bound time.Duration) ([]byte, error) {
	if bound != readyTestBound {
		c.t.Errorf("herdr's list was cut at %v, want %v", bound, readyTestBound)
	}
	var agents []string
	for _, a := range c.list("agents", " ") {
		agents = append(agents, fmt.Sprintf(`{"name":%q}`, a))
	}
	switch c.v["list"] {
	case "fail":
		return []byte(`{"result":{"agents":[]}}`), errors.New("herdr failed")
	case "bad":
		return []byte(`{"result":{}}`), nil
	case "object":
		return []byte(`{"result":{"agents":{}}}`), nil
	}
	return []byte(`{"result":{"agents":[` + strings.Join(agents, ",") + `]}}`), nil
}

func readyTestRunning(list []byte) []string {
	var names []string
	for _, m := range readyTestName.FindAllSubmatch(list, -1) {
		names = append(names, string(m[1]))
	}
	return names
}

func (c *readyTestCase) note(group, file, ready string) {
	text, err := os.ReadFile(file)
	if err != nil {
		c.t.Errorf("the note cannot be read: %v", err)
	}
	c.out.WriteString("NOTE " + group + "|" + ready + "|" + string(text))
}

func (c *readyTestCase) say(line string) { c.out.WriteString(line + "\n") }

// list is the case's field key, split at sep; none when it is empty.
func (c *readyTestCase) list(key, sep string) []string {
	if c.v[key] == "" {
		return nil
	}
	return strings.Split(c.v[key], sep)
}

// readyTestLines is the fields of each line of a readyTestData file, but for its # lines.
func readyTestLines(t *testing.T, name string) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(readyTestData, name))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for l := range strings.SplitSeq(strings.TrimSuffix(string(b), "\n"), "\n") {
		if !strings.HasPrefix(l, "#") {
			out = append(out, strings.Split(l, "\t"))
		}
	}
	return out
}
