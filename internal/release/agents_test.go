package release_test

// This file is in package release_test, outside the package, as it runs AgentProjects with
// project.Find, and internal/project imports internal/retro, which imports internal/release.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/project"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// agentsJSON holds AgentProjects' cases. Each want and warning was recorded from bin/lib/merge.sh's
// agent_projects, with bin/swarm.sh's find_project and main_checkout, under bash 3.2 and python3 3.9,
// over the fixture agentsBuild makes, with herdr stubbed to print the case's list or fail. A case with
// a contradiction holds the Go's want, and says what the Python gave. A case that names a restore data
// file (a session d-...) has no recording, as the Python never read one.
const agentsJSON = "testdata/agents.json"

// agentsFixtureEnv, when set, names a folder TestAgentProjects builds the fixture in and keeps, with
// each case's list in lists/<n>.json there (none for a case whose herdr fails), for the recording run:
// it then checks nothing.
const agentsFixtureEnv = "AGENTS_FIXTURE"

// agentsRoot stands for the fixture's root, its symlinks resolved, in the testdata.
const agentsRoot = "{root}"

// agentsListBound is HERDR_LIST_WAIT, the bound herdr's list must be read within.
const agentsListBound = 30 * time.Second

// agentsData is testdata/agents.json.
type agentsData struct {
	Projects []string         `json:"projects"` // folders under the root given a .claude/swarm/config
	Dirs     []string         `json:"dirs"`     // folders under the root made with none
	Wrappers []agentsWrapper  `json:"wrappers"` // the restore wrappers in the resume folder
	Restores []agentsRestore  `json:"restores"` // and the restore data files there
	Cases    []agentsTestCase `json:"cases"`
}

// agentsWrapper is one restore wrapper, <session>.py. Latin1 writes each character of Text as one
// byte, so a character past U+007F makes a file that is not UTF-8.
type agentsWrapper struct {
	Session string `json:"session"`
	Text    string `json:"text"`
	Latin1  bool   `json:"latin1"`
}

// agentsRestore is one restore data file, <session>.restore: agentenv.EncodeRestore's text for Project,
// or Text as it is, or with Folder a folder of that name, which exists and cannot be read as a file.
type agentsRestore struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Text    string `json:"text"`
	Folder  bool   `json:"folder"`
}

// agentsTestCase is one run. herdr prints {"result": {"agents": <Agents>}}, or List in its place, or
// fails with Fail. Warning is the stderr AgentProjects writes, "" for none.
type agentsTestCase struct {
	Name          string          `json:"name"`
	Agents        json.RawMessage `json:"agents"`
	List          *string         `json:"list"`
	Fail          bool            `json:"fail"`
	Want          []string        `json:"want"`
	Warning       string          `json:"warning"`
	Contradiction string          `json:"contradiction"`
}

// agentsHerdr is herdr with only its agent list: it prints list, or fails. bounds records each bound
// it was given.
type agentsHerdr struct {
	iface.AgentRunner
	list   []byte
	fail   bool
	bounds *[]time.Duration
}

func (h agentsHerdr) Agents(bound time.Duration) ([]byte, error) {
	*h.bounds = append(*h.bounds, bound)
	if h.fail {
		return nil, errors.New("herdr: exit 1")
	}
	return h.list, nil
}

// TestAgentProjects runs AgentProjects over each recorded case, with project.Find over the real
// store and git, and checks the projects it gives and the warning it writes.
func TestAgentProjects(t *testing.T) {
	var data agentsData
	b, err := os.ReadFile(agentsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatalf("%s: %v", agentsJSON, err)
	}
	keep := os.Getenv(agentsFixtureEnv)
	root := keep
	if root == "" {
		root = t.TempDir()
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		t.Fatal(err)
	}
	agentsBuild(t, root, data)
	if keep != "" {
		agentsKeepLists(t, root, data.Cases)
		return
	}
	find := func(cwd string) (string, bool) { return project.Find(store.Files{}, git.Repo{}, cwd) }
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var bounds []time.Duration
			var stderr bytes.Buffer
			herdr := agentsHerdr{list: agentsList(root, c), fail: c.Fail, bounds: &bounds}
			d := release.Deps{Store: store.Files{}, ProjectDir: root + "/self"}
			got := release.AgentProjects(d, release.AgentsIn{Herdr: herdr, ResumeDir: root + "/resume", Find: find, Stderr: &stderr})
			want := make([]string, len(c.Want))
			for i, w := range c.Want {
				want[i] = agentsFill(root, w)
			}
			if !slices.Equal(got, want) {
				t.Errorf("projects: got %q, want %q", got, want)
			}
			if w := agentsFill(root, c.Warning); stderr.String() != w {
				t.Errorf("stderr: got %q, want %q", stderr.String(), w)
			}
			if !slices.Equal(bounds, []time.Duration{agentsListBound}) {
				t.Errorf("herdr's agent list read with bounds %v, want one of %v", bounds, agentsListBound)
			}
		})
	}
}

// agentsFill is s with the root in place of agentsRoot.
func agentsFill(root, s string) string {
	return strings.ReplaceAll(s, agentsRoot, root)
}

// agentsList is what herdr prints for c.
func agentsList(root string, c agentsTestCase) []byte {
	if c.List != nil {
		return []byte(agentsFill(root, *c.List))
	}
	return []byte(agentsFill(root, `{"result": {"agents": `+string(c.Agents)+`}}`))
}

// agentsKeepLists writes each case's list to lists/<n>.json under root, for the recording run.
func agentsKeepLists(t *testing.T, root string, cases []agentsTestCase) {
	t.Helper()
	agentsMkdir(t, root+"/lists")
	for i, c := range cases {
		if !c.Fail {
			agentsWrite(t, root+"/lists/"+strconv.Itoa(i)+".json", agentsList(root, c))
		}
	}
}

// agentsBuild makes the fixture under root: the testdata's projects, folders, wrappers and data files; p1, a git
// repo and a swarm project, with p1/sub/deep; p1-wt, a worktree of p1 with a config of its own;
// gitonly, a git repo with no config, with gitonly/sub; and link, a symlink to p2/sub. git looks no
// higher than root, and reads no config of the user's.
func agentsBuild(t *testing.T, root string, data agentsData) {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, p := range data.Projects {
		agentsConfig(t, root+"/"+p)
	}
	for _, d := range data.Dirs {
		agentsMkdir(t, root+"/"+d)
	}
	agentsMkdir(t, root+"/resume")
	for _, w := range data.Wrappers {
		text := []byte(agentsFill(root, w.Text))
		if w.Latin1 {
			text = text[:0]
			for _, r := range agentsFill(root, w.Text) {
				text = append(text, byte(r))
			}
		}
		agentsWrite(t, root+"/resume/"+w.Session+".py", text)
	}
	for _, r := range data.Restores {
		agentsWriteRestore(t, root, r)
	}
	for _, repo := range []string{"p1", "gitonly"} {
		agentsMkdir(t, root+"/"+repo+"/sub")
		agentsGit(t, root+"/"+repo, "init", "-q")
		agentsGit(t, root+"/"+repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "fixture")
	}
	agentsConfig(t, root+"/p1")
	agentsMkdir(t, root+"/p1/sub/deep")
	agentsGit(t, root+"/p1", "worktree", "add", "-q", root+"/p1-wt")
	agentsConfig(t, root+"/p1-wt")
	agentsMkdir(t, root+"/p1-wt/sub")
	if err := os.Symlink(root+"/p2/sub", root+"/link"); err != nil {
		t.Fatal(err)
	}
}

// agentsWriteRestore makes r's data file in root's resume folder.
func agentsWriteRestore(t *testing.T, root string, r agentsRestore) {
	t.Helper()
	path := root + "/resume/" + r.Session + ".restore"
	if r.Folder {
		agentsMkdir(t, path)
		return
	}
	text := []byte(agentsFill(root, r.Text))
	if r.Project != "" {
		var err error
		text, err = agentenv.EncodeRestore(agentenv.RestoreData{Keep: []string{"HOME"}, Prefixes: []string{"LC_"},
			Pane: []string{"HERDR_PANE_ID"}, Project: agentsFill(root, r.Project)})
		if err != nil {
			t.Fatal(err)
		}
	}
	agentsWrite(t, path, text)
}

// agentsConfig makes dir a swarm project: dir/.claude/swarm/config.
func agentsConfig(t *testing.T, dir string) {
	t.Helper()
	agentsMkdir(t, dir+"/.claude/swarm")
	agentsWrite(t, dir+"/.claude/swarm/config", []byte("merge = human\n"))
}

func agentsMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func agentsWrite(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// agentsGit runs git -C dir with args, failing t when it fails.
func agentsGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
