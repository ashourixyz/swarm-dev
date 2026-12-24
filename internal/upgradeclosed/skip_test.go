package upgradeclosed

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// skipBound is the bound the cases were recorded under: UPGRADE_READ_MS=1000.
const skipBound = time.Second

// skipFile is testdata/skip.json: cases recorded from the bash its recorded_with names, and the
// scene each case starts from unless it gives its own.
type skipFile struct {
	Agents []string          `json:"agents"` // "<role> <name> <kind> <session>", - for none
	State  map[string]string `json:"state"`  // a tab record file under STATE_DIR to its text
	Herdr  string            `json:"herdr"`  // UPGRADE_HERDR
	List   []string          `json:"list"`   // the run's list's lines
	Cases  []skipCase        `json:"cases"`
}

// skipCase is one recorded case: op is skip (SkipClosed over Want), closed (Closed for args' two
// name and pane pairs), ident (Ident for args' pair) or reopen (Reopen over the list).
type skipCase struct {
	ID         string            `json:"id"`
	Op         string            `json:"op"`
	Args       []string          `json:"args"`
	Want       string            `json:"want_names"`
	List       *[]string         `json:"list"`
	ClaudeMode string            `json:"claude_mode"` // ok, cut or fail
	Claude     string            `json:"claude"`
	HerdrDir   bool              `json:"herdr_dir"` // herdr.json is a folder, so the check cannot run
	Sids       map[string]string `json:"sids"`      // upgrade_sid's answer for "<name> <pane>"
	Dir        map[string]string `json:"dir"`       // the run's folder before the op
	Got        struct {
		Stdout      string            `json:"stdout"`
		Dir         map[string]string `json:"dir"` // the run's folder after it, less list and the lists the check read
		ClaudeReads int               `json:"claude_reads"`
		Epics       []string          `json:"epics"` // "<name> <role>" for each upgrade_epic call
	} `json:"want"`
}

// skipScene is a case's Skip over its files, with what its funcs saw.
type skipScene struct {
	skip   *Skip
	rec    *upgrade.Record
	out    *strings.Builder
	reads  *int
	epics  *[]string
	list   []upgrade.ListLine
	before map[string]string
}

func skipLoad(t *testing.T) skipFile {
	t.Helper()
	data, err := os.ReadFile("testdata/skip.json")
	skipMust(t, err)
	var f skipFile
	skipMust(t, json.Unmarshal(data, &f))
	if len(f.Cases) == 0 {
		t.Fatal("testdata/skip.json holds no case")
	}
	return f
}

func skipMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// skipWrite writes text at path, making its folder.
func skipWrite(t *testing.T, path, text string) {
	t.Helper()
	skipMust(t, os.MkdirAll(filepath.Dir(path), 0o700))
	skipMust(t, os.WriteFile(path, []byte(text), 0o600))
}

// skipKey is bash's file name in the run's folder as the record's mark and name.
func skipKey(file string) (mark, name string) {
	mark, name, _ = strings.Cut(file, "-")
	return mark, name
}

// newSkipScene lays out c's files under a temp folder and its run's folder in a Record.
func newSkipScene(t *testing.T, f skipFile, c skipCase) *skipScene {
	t.Helper()
	d := t.TempDir()
	var agents strings.Builder
	for _, a := range f.Agents {
		w := strings.Fields(a)
		agents.WriteString("2026-12-09\t" + w[0] + "\t" + w[1] + "\t" + w[2] + "\tsonnet\thigh\t" + strings.TrimPrefix(w[3], "-") + "\n")
	}
	skipWrite(t, filepath.Join(d, "agents.tsv"), agents.String())
	for k, v := range f.State {
		skipWrite(t, filepath.Join(d, "state", k), v)
	}
	run := filepath.Join(d, "run")
	skipMust(t, os.MkdirAll(run, 0o700))
	if c.HerdrDir {
		skipMust(t, os.Mkdir(filepath.Join(run, skipHerdrFile), 0o700))
	}
	lines := f.List
	if c.List != nil {
		lines = *c.List
	}
	var list []upgrade.ListLine
	for _, l := range lines {
		w := strings.Split(l, "\t")
		list = append(list, upgrade.ListLine{Name: w[0], Pane: w[1], Role: w[2], Old: w[3] == "old"})
	}
	out := &strings.Builder{}
	rec := upgrade.NewRecord(upgrade.RecordDeps{Out: out})
	for k, v := range c.Dir {
		mark, name := skipKey(k)
		rec.Keep(mark, name, strings.TrimSuffix(v, "\n"))
	}
	reads, epics := 0, []string{}
	s := &skipScene{rec: rec, out: out, reads: &reads, epics: &epics, list: list, before: c.Dir}
	s.skip = &Skip{
		Input: Input{AgentsLog: filepath.Join(d, "agents.tsv"), ResumeDir: filepath.Join(d, "resume"),
			StateDir: filepath.Join(d, "state"), LeadPane: "w:lead", Backlog: backlogName},
		Store: store.Files{}, Record: rec, Out: out, Dir: run, Bound: skipBound,
		ReadClaude: func(bound time.Duration) ([]byte, error) {
			reads++
			if bound != skipBound {
				t.Errorf("ReadClaude was given %v, not the run's bound %v", bound, skipBound)
			}
			switch c.ClaudeMode {
			case "ok":
				return []byte(c.Claude), nil
			case "cut":
				return nil, upgradestate.ErrCut
			}
			return nil, errors.New("claude agents --json failed")
		},
		Sid:  func(name, pane string) string { return c.Sids[name+" "+pane] },
		Epic: func(name, role string) string { epics = append(epics, name+" "+role); return "e" },
	}
	return s
}

// run runs c's op, giving what it printed as bash's run did.
func (s *skipScene) run(t *testing.T, c skipCase, herdr string) {
	t.Helper()
	switch c.Op {
	case "skip":
		s.skip.SkipClosed(c.Want, []byte(herdr), s.list)
	case "closed":
		s.skip.Closed(c.Args[0], c.Args[1])
		s.skip.Closed(c.Args[2], c.Args[3])
	case "ident":
		s.out.WriteString(s.skip.Ident(c.Args[0], c.Args[1]) + "\n")
	case "reopen":
		names := ""
		for _, n := range s.skip.Reopen(s.list) {
			names += " " + n
		}
		s.out.WriteString("reopened=[" + names + "]\n")
	default:
		t.Fatalf("unknown op %q", c.Op)
	}
}

// dir is the run's record as bash's files, for every file the case started with or ended with.
func (s *skipScene) dir(want map[string]string) map[string]string {
	got := map[string]string{}
	if t := s.rec.SummaryText(); t != "" {
		got["summary"] = t
	}
	for _, m := range []map[string]string{s.before, want} {
		for k := range m {
			mark, name := skipKey(k)
			if v, ok := s.rec.Kept(mark, name); ok && k != "summary" {
				got[k] = v
			}
		}
	}
	return got
}

// If SkipClosed dropped the at-once line of a cut read, took a list that is no list for one, read
// Claude Code's list with no agent in the run's list, skipped agents when the check could not run, or
// marked an agent with any session but the one the check found; if Closed's marker were not Ident's,
// or a second skip changed it; if Ident lost agents.tsv's session when herdr has none; or if Reopen
// reopened an agent whose ident is the same, or missed one whose pane changed, a case here would go red.
func TestSkipRecorded(t *testing.T) {
	f := skipLoad(t)
	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			s := newSkipScene(t, f, c)
			s.run(t, c, f.Herdr)
			if got := s.out.String(); got != c.Got.Stdout {
				t.Errorf("stdout: want %q, got %q", c.Got.Stdout, got)
			}
			got := s.dir(c.Got.Dir)
			for k := range c.Got.Dir {
				if strings.TrimSuffix(got[k], "\n") != strings.TrimSuffix(c.Got.Dir[k], "\n") {
					t.Errorf("%s: want %q, got %q", k, c.Got.Dir[k], got[k])
				}
			}
			for k := range got {
				if _, ok := c.Got.Dir[k]; !ok {
					t.Errorf("%s: want no such file, got %q", k, got[k])
				}
			}
			if *s.reads != c.Got.ClaudeReads {
				t.Errorf("Claude list reads: want %d, got %d", c.Got.ClaudeReads, *s.reads)
			}
			if !slices.Equal(*s.epics, c.Got.Epics) {
				t.Errorf("epics kept: want %q, got %q", c.Got.Epics, *s.epics)
			}
		})
	}
}

// If SkipClosed left out the lists the check read, which bash kept in the run's folder, this would go red.
func TestSkipKeepsLists(t *testing.T) {
	f := skipLoad(t)
	c := f.Cases[0]
	s := newSkipScene(t, f, c)
	s.run(t, c, f.Herdr)
	for name, want := range map[string]string{skipHerdrFile: f.Herdr + "\n", skipClaudeFile: c.Claude,
		skipListFile: strings.Join(f.List, "\n") + "\n"} {
		got, err := os.ReadFile(filepath.Join(s.skip.Dir, name))
		skipMust(t, err)
		if string(got) != want {
			t.Errorf("%s: want %q, got %q", name, want, got)
		}
	}
}
