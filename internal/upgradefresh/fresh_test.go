package upgradefresh

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// freshData is testdata/fresh.json: what bash's upgrade_story, upgrade_one up to its restart check, and
// upgrade_fresh printed and left for each case, with every other function stubbed as these fakes are.
type freshData struct {
	BuilderRoles []string `json:"builder_roles"`
	Story        []freshStoryCase
	Check        []freshCheckCase
	End          []freshEndCase
}

// freshStoryCase is one upgrade_story run: agents.tsv, the round's table and the name it was given.
type freshStoryCase struct {
	Case, Agents, Name, Out string
	Rows                    [][]string
	Code                    int
}

// freshCheckCase is one upgrade_one run to its check: Die is the error Check gave (the check entry's die
// line less "swarm: "), Before what the check said on stderr before it, and Passed whether upgrade_one
// went past the check.
type freshCheckCase struct {
	Case, Name, Slug, Old, Before, Die, Err string
	Passed                                  bool
	Code                                    int
}

// freshEndCase is one upgrade_fresh run: Close and ChildRC herdr's and the child's exits, ChildOut
// what the child printed, Hint the hint- file upgrade_one left, and what the run printed and left.
type freshEndCase struct {
	Case, Name, Pane, Slug, Path, Version, Old string
	Close                                      int
	ChildRC                                    int    `json:"child_rc"`
	ChildOut                                   string `json:"child_out"`
	Hint                                       string
	VdirBlocked                                bool `json:"vdir_blocked"`
	Out, Err, Child                            string
	Code                                       int
	Marks, Closes                              []string
	VersionFile                                *string `json:"version_file"`
}

func freshRead(t *testing.T) freshData {
	t.Helper()
	b, err := os.ReadFile("testdata/fresh.json")
	if err != nil {
		t.Fatal(err)
	}
	var d freshData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// freshCheckLine is upgrade_one's die for a refused check, which upg-one-go makes from Check's why.
func freshCheckLine(name, slug, why, old string) string {
	return "swarm: " + name + ": no session to resume, and swarm.sh restart " + slug + " refuses a fresh start (" + why +
		"), so it is not stopped; left on " + old + "\n"
}

// TestStoryIsBashs: the newest 7-field role must be a builder's, and exactly one row of the table must
// have the name as its builder. Each case's rows are upgraderound.Rows' own.
func TestStoryIsBashs(t *testing.T) {
	d := freshRead(t)
	for _, c := range d.Story {
		t.Run(c.Case, func(t *testing.T) {
			var stories []upgraderound.Story
			var rows []upgraderound.Row
			for _, r := range c.Rows {
				stories = append(stories, upgraderound.Story{Slug: r[0], Epic: r[3]})
				rows = append(rows, upgraderound.Row{Slug: r[0], Builder: r[1], Review: r[2], Epic: r[3]})
			}
			if got := upgraderound.Rows(stories); len(rows) > 0 && !slices.Equal(got, rows) {
				t.Fatalf("the case's rows are not the table Rows makes: %q", got)
			}
			f := Fresh{BuilderRoles: d.BuilderRoles, Agents: func() string { return c.Agents },
				Rows: func() []upgraderound.Row { return rows }}
			slug, ok := f.Story(c.Name)
			out, code := "", 1
			if ok {
				out, code = slug+"\n", 0
			}
			if out != c.Out || code != c.Code {
				t.Errorf("printed %q and exited %d, bash %q and %d", out, code, c.Out, c.Code)
			}
		})
	}
}

// TestCheckIsBashs: a refusal's why is the last line of its die line, less "swarm: ", whatever the
// check said on stderr before it; a check that passes refuses nothing.
func TestCheckIsBashs(t *testing.T) {
	for _, c := range freshRead(t).Check {
		t.Run(c.Case, func(t *testing.T) {
			var asked []string
			f := Fresh{RestartCheck: func(slug string) error {
				asked = append(asked, slug)
				if c.Die == "" {
					return nil
				}
				return errors.New(c.Die)
			}}
			err := f.Check(c.Slug)
			if !slices.Equal(asked, []string{c.Slug}) {
				t.Errorf("checked %q, want %q once", asked, c.Slug)
			}
			if (err == nil) != c.Passed {
				t.Fatalf("Check gave %v, and bash passed the check: %v", err, c.Passed)
			}
			if err != nil {
				freshSame(t, "die line", freshCheckLine(c.Name, c.Slug, err.Error(), c.Old), c.Err)
			}
		})
	}
}

// TestCheckRunsRestartsCheck runs internal/restart's Check in process, refusing as a step-up holds the
// story's lock, and wants the why bash cut from the check entry's die line for that refusal.
func TestCheckRunsRestartsCheck(t *testing.T) {
	var rec *freshCheckCase
	d := freshRead(t)
	for i := range d.Check {
		if d.Check[i].Case == "a refusal on one line" {
			rec = &d.Check[i]
		}
	}
	if rec == nil {
		t.Fatal("fresh.json has no lock refusal case")
	}
	board := t.TempDir()
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(board, "stories", rec.Slug+".md"), []byte("---\nstatus: ready\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := restart.Deps{FM: frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: "/p"},
		Lock: func() bool { return false }}
	f := Fresh{RestartCheck: func(slug string) error { return restart.Check(context.Background(), deps, slug) }}
	err := f.Check(rec.Slug)
	if err == nil {
		t.Fatal("Check passed a story whose lock a step-up holds")
	}
	freshSame(t, "die line", freshCheckLine(rec.Name, rec.Slug, err.Error(), rec.Old), rec.Err)
}

// The run's record End marks is internal/upgrade's.
var _ FreshRecord = (*upgrade.Record)(nil)

// freshRecord is the run's folder as bash left it: a file per mark, named <mark>-<name>.
type freshRecord struct {
	marks    map[string]bool
	out      *bytes.Buffer
	versions string
}

func (r *freshRecord) Mark(mark, name string)   { r.marks[mark+"-"+name] = true }
func (r *freshRecord) Unmark(mark, name string) { delete(r.marks, mark+"-"+name) }

// Moved prints as the recorder's upgrade_moved stub did, saying whether the version file was there yet.
func (r *freshRecord) Moved(name, line string) {
	there := ""
	if _, err := os.Stat(filepath.Join(r.versions, name)); err == nil {
		there = " version file there"
	}
	r.out.WriteString("[moved " + name + ": " + line + "]" + there + "\n")
}

// TestEndIsBashs: the pane closes first, or nothing starts; freshrun- is set before the child and
// cleared only once it succeeds; a failed child gives its last line; success clears the hint, sets
// fresh-, writes the moved line and then the version file.
func TestEndIsBashs(t *testing.T) {
	for _, c := range freshRead(t).End {
		t.Run(c.Case, func(t *testing.T) {
			root := t.TempDir()
			versions := filepath.Join(root, "versions")
			if c.VdirBlocked {
				if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
				versions = filepath.Join(root, "file", "versions")
			}
			var out, stderr, child bytes.Buffer
			rec := &freshRecord{marks: map[string]bool{}, out: &out, versions: versions}
			if c.Hint != "" {
				rec.Mark(upgrade.RecordKeepHint, c.Name)
			}
			var closes []string
			f := Fresh{Record: rec, Err: &stderr, Store: store.Files{}, VersionsDir: versions,
				Version: func(string) string { return c.Old },
				PaneClose: func(pane string, bound time.Duration) (string, string, error) {
					closes = append(closes, pane)
					if bound != freshCloseBound {
						t.Errorf("pane close bound %v, want %v", bound, freshCloseBound)
					}
					if c.Close != 0 {
						return "", "", errors.New("exit 1")
					}
					return "", "", nil
				},
				Restart: func(path, slug string) (string, error) {
					run := "0"
					if rec.marks[upgrade.RecordMarkFreshRun+"-"+c.Name] {
						run = "1"
					}
					child.WriteString("args=restart " + slug + "\npath=" + path + "\nproject=<project>\nfreshrun=" + run + "\n")
					if c.ChildRC != 0 {
						return c.ChildOut, errors.New("exit status")
					}
					return c.ChildOut, nil
				}}
			err := f.End(FreshStart{Name: c.Name, Pane: c.Pane, Slug: c.Slug, Path: c.Path, Version: c.Version})
			code := 0
			if err != nil {
				stderr.WriteString("swarm: " + err.Error() + "\n") // as die prints it
				code = 1
			}
			var marks []string
			for m := range rec.marks {
				marks = append(marks, m)
			}
			slices.Sort(marks)
			freshSame(t, "stdout", out.String(), c.Out)
			freshSame(t, "stderr", stderr.String(), freshNoMkdir(c.Err))
			freshSame(t, "child", child.String(), c.Child)
			freshSame(t, "panes closed", strings.Join(closes, " "), strings.Join(c.Closes, " "))
			freshSame(t, "marks", strings.Join(marks, " "), strings.Join(c.Marks, " "))
			if code != c.Code {
				t.Errorf("exit %d, bash %d", code, c.Code)
			}
			got, rerr := os.ReadFile(filepath.Join(versions, c.Name))
			switch {
			case c.VersionFile == nil && rerr == nil:
				t.Errorf("version file holds %q, and bash wrote none", got)
			case c.VersionFile != nil:
				freshSame(t, "version file", string(got), *c.VersionFile)
			}
		})
	}
}

// freshNoMkdir is bash's stderr less mkdir's own line, which the Go, as agentrecord's writeVersion,
// leaves out: a version folder it cannot make is no failure, and the system's words are not bash's.
func freshNoMkdir(err string) string {
	lines := strings.SplitAfter(err, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "mkdir: ") }), "")
}

// freshSame fails t when got is not bash's want, naming what.
func freshSame(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n%q\nbash's:\n%q", what, got, want)
	}
}
