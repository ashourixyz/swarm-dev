package frame

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// buildRecorded holds what bash printed for each of buildCases, as buildRecord writes it.
	buildRecorded = "testdata/build/frames.txt"
	// buildRecordEnv names a copy of the plugin with no .git and an empty bin/ported/wrapper-fixture.
	// With it set, and SWARMDEV_BIN a binary built from this tree, TestBuildMatchesBash writes
	// buildRecorded from that copy's `swarm.sh wrapper-fixture` first. It goes with the bash frame.
	buildRecordEnv = "FRAME_RECORD_PLUGIN"
	// buildScale is the sleep scale's name, which clock.Scale reads from the process.
	buildScale = "SWARM_SLEEP_SCALE"
	// buildRoot and buildHome stand for the fixture's root and the plugin's in a case and a recording.
	buildRoot = "{root}"
	buildHome = "{home}"
)

// buildRemoved is a key an older swarm-dev read, which a config may still set and gets a warning for.
func buildRemoved() string {
	data, err := os.ReadFile("../config/testdata/golden/removed-keys")
	if err != nil {
		panic(err)
	}
	return strings.Fields(string(data))[0]
}

// buildCase is one run: from cwd, with env, after config (when it is not empty) is written to
// {root}/repo's config file. git is the ProjectIsGit a built frame has, which wrapper-fixture does not
// print.
type buildCase struct {
	name, cwd, config string
	env               map[string]string
	git               bool
}

var buildCases = []buildCase{
	// The project.
	{name: "a project's root", cwd: "{root}/repo", git: true},
	{name: "a folder below the root", cwd: "{root}/repo/sub/deep", git: true},
	{name: "a worktree is its main checkout", cwd: "{root}/repo-wt/story", git: true},
	{name: "a project outside git", cwd: "{root}/plain/sub"},
	{name: "a folder of a repo with no config", cwd: "{root}/other/sub"},
	{name: "in no project and no repo", cwd: "{root}/none"},
	{name: "SWARM_PROJECT through a symlink", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "{root}/link"}, git: true},
	{name: "SWARM_PROJECT relative to the cwd", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "../repo/sub/.."}, git: true},
	{name: "SWARM_PROJECT a worktree is taken as given", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "{root}/repo-wt/story"}, git: true},
	{name: "SWARM_PROJECT a board PR's worktree is not refused", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "{root}/repo-wt/_board-x"}, git: true},
	{name: "SWARM_PROJECT missing", cwd: "{root}/repo", env: map[string]string{"SWARM_PROJECT": "{root}/gone"}},
	{name: "SWARM_PROJECT a file", cwd: "{root}/repo", env: map[string]string{"SWARM_PROJECT": "{root}/none/file"}},
	// The board and the repos folder.
	{name: "a board at the root", cwd: "{root}/repo", config: "board_dir = .\n", git: true},
	{name: "a board in a subdir", cwd: "{root}/repo", config: "board_dir = sub/../sub/deep\n", git: true},
	{name: "a board outside the repo", cwd: "{root}/repo", config: "board_dir = ../boards\n", git: true},
	{name: "a board beside the repo that starts with its name", cwd: "{root}/repo", config: "board_dir = {root}/repo-wt\n", git: true},
	{name: "a board through a symlink out of the repo", cwd: "{root}/repo", config: "board_dir = out\n", git: true},
	{name: "a board not made yet", cwd: "{root}/repo", config: "board_dir = new/../later\n", git: true},
	{name: "a board under HOME", cwd: "{root}/repo", config: "board_dir = ~/boards\n", git: true},
	{name: "repos_dir relative", cwd: "{root}/repo", config: "repos_dir = ../boards/..\n", git: true},
	{name: "repos_dir absolute", cwd: "{root}/repo", config: "repos_dir = {root}/boards\n", git: true},
	// The settings.
	{name: "settings, a removed key's warning", cwd: "{root}/repo", config: buildRemoved() + " = story\nmerge = agent\nescalate_ladder = sonnet,opus\nagent_env = MY_KEY OTHER_KEY\n", git: true},
	{name: "a bad config line, after a warning", cwd: "{root}/repo", config: buildRemoved() + " = story\nmerge = maybe\n"},
	{name: "escalate_ladder's unknown model", cwd: "{root}/repo", config: "escalate_ladder = sonnet,gpt\n"},
	{name: "escalate_ladder falling", cwd: "{root}/repo", config: "escalate_ladder = opus,sonnet\n"},
	{name: "escalate_ladder naming a model twice", cwd: "{root}/repo", config: "escalate_ladder = opus,opus\n"},
	{name: "agent_env's first reserved name", cwd: "{root}/repo", config: buildRemoved() + " = story\nagent_env = MY_KEY HERDR_ENV PATH\n"},
	{name: "escalate_ladder is checked before agent_env", cwd: "{root}/repo", config: "agent_env = PATH\nescalate_ladder = gpt\n"},
	// The forbidden checkout.
	{name: "the forbidden checkout from inside it", cwd: "{root}/repo/sub", env: map[string]string{"SWARM_FORBID_PROJECT": "{root}/repo"}},
	{name: "the forbidden checkout through symlinks", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "{root}/repo", "SWARM_FORBID_PROJECT": "../link"}},
	{name: "SWARM_PROJECT a worktree of the forbidden checkout", cwd: "{root}/none", env: map[string]string{"SWARM_PROJECT": "{root}/repo-wt/story", "SWARM_FORBID_PROJECT": "{root}/repo"}},
	{name: "another project than the forbidden one", cwd: "{root}/plain", env: map[string]string{"SWARM_FORBID_PROJECT": "{root}/repo"}},
	{name: "a forbidden folder that is missing", cwd: "{root}/repo", env: map[string]string{"SWARM_FORBID_PROJECT": "{root}/gone"}, git: true},
	{name: "the forbidden checkout is refused before its config", cwd: "{root}/repo", config: "nonsense\n", env: map[string]string{"SWARM_FORBID_PROJECT": "{root}/repo"}},
	// The sleep scale.
	{name: "a good sleep scale", cwd: "{root}/repo", env: map[string]string{buildScale: "0.01"}, git: true},
	{name: "a bad sleep scale is refused before the project", cwd: "{root}/none", env: map[string]string{buildScale: "1e-2", "SWARM_PROJECT": "{root}/gone"}},
}

// TestBuildMatchesBash gives each case's frame, or its warnings and die line, against what
// `swarm.sh wrapper-fixture` printed for it. If Build finds another project or board, derives a value
// by another rule, checks in another order or words a line differently, its case goes red.
func TestBuildMatchesBash(t *testing.T) {
	root := buildFixture(t)
	if plugin := os.Getenv(buildRecordEnv); plugin != "" {
		buildRecord(t, root, plugin)
	}
	recorded := buildReadRecorded(t)
	if len(recorded) != len(buildCases) {
		t.Errorf("%s holds %d cases, and buildCases %d: record it again", buildRecorded, len(recorded), len(buildCases))
	}
	for _, c := range buildCases {
		t.Run(c.name, func(t *testing.T) {
			f, warnings, err := Build(buildInput(t, root, c))
			want, ok := recorded[c.name]
			if !ok {
				t.Fatalf("%s has no such case: record it again", buildRecorded)
			}
			got := buildShown(root, buildHome, buildLines(f, warnings, err))
			t.Logf("Build:\n%s", got)
			if got != want {
				t.Errorf("Build:\n%s\nbash:\n%s", got, want)
			}
			if f.ProjectIsGit != c.git {
				t.Errorf("ProjectIsGit = %v, want %v", f.ProjectIsGit, c.git)
			}
		})
	}
}

// TestBuildUnreadableConfig: a config file that is there and cannot be read is an error, never the
// defaults, as bash's failed redirect ends the script.
func TestBuildUnreadableConfig(t *testing.T) {
	root := buildFixture(t)
	in := buildInput(t, root, buildCase{cwd: "{root}/repo"})
	in.Store = buildUnreadable{}
	if f, _, err := Build(in); !errors.Is(err, os.ErrPermission) || f.Project != "" {
		t.Errorf("Build with an unreadable config = %+v, %v; want no frame and %v", f, err, os.ErrPermission)
	}
}

// buildUnreadable is the store with every file unreadable.
type buildUnreadable struct{ store.Files }

func (buildUnreadable) ReadFile(string) ([]byte, error) { return nil, os.ErrPermission }

// TestRefuse: a frame handed over ready-made is held to the sleep scale and to the forbidden checkout,
// named directly and through a worktree, and to nothing else. If Refuse dropped either check, or the
// worktree half, its case goes red.
func TestRefuse(t *testing.T) {
	root := buildFixture(t)
	forbidden := func(dir string) string {
		return "SWARM_FORBID_PROJECT: " + dir + " is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in SWARM_PROJECT"
	}
	repo := map[string]string{"SWARM_FORBID_PROJECT": "{root}/repo"}
	for _, c := range []struct {
		name, project, want string
		env                 map[string]string
	}{
		{"the forbidden checkout", "{root}/repo", forbidden("{root}/repo"), repo},
		{"a worktree of it", "{root}/repo-wt/story", forbidden("{root}/repo-wt/story"), repo},
		{"another project", "{root}/plain", "", repo},
		{"nothing forbidden", "{root}/repo", "", nil},
		{"a bad scale", "{root}/plain", "SWARM_SLEEP_SCALE: '0' is not a number of at least 0.001", map[string]string{buildScale: "0"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := ""
			in := buildInput(t, root, buildCase{cwd: "{root}/none", env: c.env})
			if err := Refuse(in, strings.ReplaceAll(c.project, buildRoot, root)); err != nil {
				got = err.Error()
			}
			if want := strings.ReplaceAll(c.want, buildRoot, root); got != want {
				t.Errorf("Refuse = %q, want %q", got, want)
			}
		})
	}
}

// buildInput writes c's config, or an empty one, and gives Build's input for it. It sets the process's sleep scale,
// which clock.Scale reads.
func buildInput(t *testing.T, root string, c buildCase) BuildIn {
	t.Helper()
	buildWrite(t, root+"/repo"+buildConfigFile, strings.ReplaceAll(c.config, buildRoot, root))
	env := map[string]string{"HOME": root}
	for k, v := range c.env {
		env[k] = strings.ReplaceAll(v, buildRoot, root)
	}
	t.Setenv(buildScale, env[buildScale])
	return BuildIn{Cwd: strings.ReplaceAll(c.cwd, buildRoot, root), Env: env, Home: buildHome, Repo: git.Repo{}, Store: store.Files{}}
}

// buildLines prints Build's result as wrapper-fixture prints a frame, or as swarm.sh prints a die.
func buildLines(f Frame, warnings []string, err error) string {
	out := ""
	if err == nil {
		inRepo := "0"
		if f.BoardInRepo {
			inRepo = "1"
		}
		out = fmt.Sprintf("project = %s\nboard = %s\nhome = %s\nboard_rel = %s\nboard_in_repo = %s\n",
			f.Project, f.Board, f.Home, f.BoardRel, inRepo)
		var settings []string
		for _, s := range f.Config.Settings {
			settings = append(settings, fmt.Sprintf("%s = %s    (%s)\n", s.Name, s.Value, s.Source))
		}
		slices.Sort(settings) // wrapper-fixture prints them by key
		out += strings.Join(settings, "")
	}
	for _, w := range warnings {
		out += w + "\n"
	}
	if err != nil {
		return out + "swarm: " + err.Error() + "\nexit 1\n"
	}
	return out + "exit 0\n"
}

// buildDropped is what a recording leaves out of wrapper-fixture's lines: the report constants and log
// paths, which are not Build's, and each setting at its default, which internal/config's tests compare.
var buildDropped = regexp.MustCompile(`^(claude_projects|agents_log|events_log|sessions_dir|findings_log|finding_reviewers|builder_roles|agent_kinds|no_agent_starts|agent_name_max|gh_cache) = |^backlog_conductor |    \(default\)$`)

// buildShown is out as a recording holds it: without buildDropped's lines, but with board_dir and
// repos_dir, whose defaults are worked out, and with root and home named by their stand-ins.
func buildShown(root, home, out string) string {
	var kept strings.Builder
	for line := range strings.Lines(out) {
		if buildDropped.MatchString(strings.TrimSuffix(line, "\n")) && !strings.HasPrefix(line, "board_dir = ") && !strings.HasPrefix(line, "repos_dir = ") {
			continue
		}
		kept.WriteString(line)
	}
	return strings.NewReplacer(root, buildRoot, home, buildHome).Replace(kept.String())
}

// buildReadRecorded gives each case's text in buildRecorded, whose cases each start with `== <name>`.
func buildReadRecorded(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(buildRecorded)
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]string{}
	for _, part := range strings.Split("\n"+string(data), "\n== ")[1:] {
		name, text, _ := strings.Cut(part, "\n")
		recorded[name] = strings.TrimSuffix(text, "\n") + "\n"
	}
	return recorded
}

// buildRecord writes buildRecorded: each case's run of plugin's `swarm.sh wrapper-fixture`, its stdout,
// then its stderr and its exit code.
func buildRecord(t *testing.T, root, plugin string) {
	t.Helper()
	var all strings.Builder
	for _, c := range buildCases {
		in := buildInput(t, root, c)
		cmd := exec.Command("bash", plugin+"/bin/swarm.sh", "wrapper-fixture")
		cmd.Dir = in.Cwd
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "SWARM_") && !strings.HasPrefix(kv, "HERDR_") && !strings.HasPrefix(kv, "HOME=") {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		for _, k := range slices.Sorted(maps.Keys(in.Env)) {
			cmd.Env = append(cmd.Env, k+"="+in.Env[k])
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		var exit *exec.ExitError
		if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		out := fmt.Sprintf("%s%sexit %d\n", stdout.String(), stderr.String(), cmd.ProcessState.ExitCode())
		all.WriteString("== " + c.name + "\n" + buildShown(root, plugin, out))
	}
	buildWrite(t, buildRecorded, all.String())
}

// buildFixture makes the folders the cases name and gives their root, its symlinks resolved: repo, a
// project in git, with sub/deep and out, a symlink to boards; link, a symlink to repo; its worktrees
// repo-wt/story and repo-wt/_board-x; plain, a project outside git; other, a repo with no config;
// boards; and none, a folder in neither, holding a file. git looks no higher than root, and reads no
// config of the user's.
func buildFixture(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		if k, v, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, v) // so the test's end puts it back
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, d := range []string{"repo/sub/deep", "repo/docs", "plain/sub", "other/sub", "boards", "none"} {
		if err := os.MkdirAll(root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	buildWrite(t, root+"/none/file", "")
	buildWrite(t, root+"/repo"+buildConfigFile, "")
	buildWrite(t, root+"/plain"+buildConfigFile, "")
	for link, to := range map[string]string{"link": root + "/repo", "repo/out": root + "/boards"} {
		if err := os.Symlink(to, root+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []string{"repo", "other"} {
		buildGit(t, root+"/"+r, "init", "-q")
	}
	buildGit(t, root+"/repo", "add", ".claude")
	buildGit(t, root+"/repo", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "fixture")
	for _, w := range []string{"story", "_board-x"} {
		buildGit(t, root+"/repo", "worktree", "add", "-q", root+"/repo-wt/"+w)
	}
	return root
}

func buildWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func buildGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
