// Package frame builds what bin/swarm.sh sets up before it runs a command: the project, the settings
// and the board, each found by bash's rule and refused with bash's line. cmd/swarm's main runs
// it for a run with no frame handed over, and Refuse on a frame bash hands over.
package frame

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/project"
	"github.com/redscaresu/swarm-dev/internal/retro"
)

// buildForbidVar names the checkout the tests run from, which no command may act on.
const buildForbidVar = "SWARM_FORBID_PROJECT"

// buildConfigFile is CONFIG_FILE, under the project.
const buildConfigFile = "/.claude/swarm/config"

// errBuildNoProject is find_project's line when cwd is in no project and no repo.
var errBuildNoProject = errors.New("not in a swarm project: no .claude/swarm/config above here and not in a git repo")

// BuildIn is what Build and Refuse read.
type BuildIn struct {
	// Cwd is the absolute folder the command runs in, which a relative path in Env is taken from.
	Cwd string
	// Env is the process's environment by name. SWARM_SLEEP_SCALE alone is not read from it: clock.Scale
	// reads the process's own.
	Env map[string]string
	// Home is the plugin root, which the frame passes on.
	Home  string
	Repo  iface.Repo
	Store iface.Store
}

// Frame is what bin/swarm.sh works out before it runs a command.
type Frame struct {
	Home         string // the plugin root
	Project      string // PROJECT_DIR
	ProjectIsGit bool   // PROJECT_IS_GIT: the project itself holds a .git
	Board        string // BOARD, its symlinks and .. resolved when it exists
	BoardRel     string // board_rel: the board from the project with a trailing /, empty at the root, the full path outside the project
	BoardInRepo  bool   // BOARD_IN_REPO: the board is in the project's own repo
	// Config is every setting as `swarm.sh config` shows it: board_dir is Board, and repos_dir is
	// REPOS_DIR, the folder above the project when no line sets it.
	Config config.Config
}

// Build gives the frame bin/swarm.sh sets up, making its checks in its order. The warnings are
// load_config's, each as bash prints it on stderr, and come with an error too. The error is die's
// message without the `swarm: ` die adds, and the Frame is then the zero Frame.
func Build(in BuildIn) (Frame, []string, error) {
	if _, err := clock.Scale(); err != nil {
		return Frame{}, nil, err
	}
	dir, err := buildProject(in)
	if err != nil {
		return Frame{}, nil, err
	}
	if err := buildForbid(in, dir); err != nil {
		return Frame{}, nil, err
	}
	cfg, warnings, err := buildConfig(in, dir)
	if err != nil {
		return Frame{}, warnings, err
	}
	if err := buildLadder(cfg); err != nil {
		return Frame{}, warnings, err
	}
	if err := buildAgentEnv(cfg); err != nil {
		return Frame{}, warnings, err
	}
	return buildFrame(in, dir, cfg), warnings, nil
}

// Refuse is Build's two checks that a frame handed over ready-made must pass too: SWARM_SLEEP_SCALE is
// a number clock.Scale takes, and dir, the frame's project, is not the checkout SWARM_FORBID_PROJECT
// names, nor a worktree of it. The error is as Build's.
func Refuse(in BuildIn, dir string) error {
	if _, err := clock.Scale(); err != nil {
		return err
	}
	return buildForbid(in, dir)
}

// buildProject is find_project: SWARM_PROJECT as cd and pwd -P resolve it, a worktree taken as given,
// and with none, project.Find from the cwd.
func buildProject(in BuildIn) (string, error) {
	if named := in.Env[agentenv.SwarmProject]; named != "" {
		dir, err := in.Store.RealPath(buildAbs(in.Cwd, named))
		if err != nil {
			return "", fmt.Errorf("%s %s is not a directory", agentenv.SwarmProject, named)
		}
		return dir, nil
	}
	dir, ok := project.Find(in.Store, in.Repo, in.Cwd)
	if !ok {
		return "", errBuildNoProject
	}
	return dir, nil
}

// buildForbid refuses dir when it, or its main checkout, is the folder buildForbidVar names. As in
// bash, a name that is no folder forbids nothing, and a dir git gives no main checkout for is compared
// as itself alone.
func buildForbid(in BuildIn, dir string) error {
	named := in.Env[buildForbidVar]
	if named == "" {
		return nil
	}
	forbidden, err := in.Store.RealPath(buildAbs(in.Cwd, named))
	if err != nil {
		return nil
	}
	is := func(p string) bool {
		resolved, err := in.Store.RealPath(p)
		return err == nil && resolved == forbidden
	}
	if !is(dir) {
		if main, err := retro.MainCheckout(in.Repo, dir); err != nil || !is(main) {
			return nil
		}
	}
	return fmt.Errorf("%s: %s is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in %s",
		buildForbidVar, dir, agentenv.SwarmProject)
}

// buildConfig is load_config on the project's config file: the defaults when it is no regular file. One
// that cannot be read is the read's error, where bash printed its own line for the failed redirect.
func buildConfig(in BuildIn, dir string) (config.Config, []string, error) {
	file := dir + buildConfigFile
	if !in.Store.IsFile(file) {
		return config.Defaults(), nil, nil
	}
	text, err := in.Store.ReadFile(file)
	if err != nil {
		return config.Config{}, nil, err
	}
	return config.Parse(file, text, in.Env["HOME"])
}

// buildLadder refuses an escalate_ladder that names a model no building role runs on, or one that does
// not rise from the model before it.
func buildLadder(cfg config.Config) error {
	s, _ := cfg.Get("escalate_ladder")
	if s.Value == "" {
		return nil
	}
	last := -1
	for _, m := range strings.Split(s.Value, ",") {
		rank, ok := ladder.Rank(m)
		if !ok {
			return fmt.Errorf("%s: escalate_ladder: '%s' is not one of the models building roles run on (%s)",
				s.Source, m, strings.Join(policy.Ladder(), " "))
		}
		if rank <= last {
			return fmt.Errorf("%s: escalate_ladder: '%s' comes after a model as high or higher; name each model once, from low to high, such as sonnet,opus,fable",
				s.Source, m)
		}
		last = rank
	}
	return nil
}

// buildAgentEnv refuses an agent_env that names a reserved variable, naming the first.
func buildAgentEnv(cfg config.Config) error {
	s, _ := cfg.Get("agent_env")
	if s.Value == "" {
		return nil
	}
	lists, err := agentenv.Load()
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(s.Value) {
		if lists.Reserved(name) {
			return fmt.Errorf("%s: agent_env: %s is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code",
				s.Source, name)
		}
	}
	return nil
}

// buildFrame works out the values bash derives from the project and its settings.
func buildFrame(in BuildIn, dir string, cfg config.Config) Frame {
	f := Frame{Home: in.Home, Project: dir, Config: cfg}
	_, err := in.Store.Stat(dir + "/.git")
	f.ProjectIsGit = err == nil

	boardDir, _ := cfg.Get("board_dir")
	f.Board = buildAbs(dir, boardDir.Value)
	if resolved, err := in.Store.RealPath(f.Board); err == nil {
		f.Board = resolved
	}
	f.BoardInRepo = f.ProjectIsGit && strings.HasPrefix(f.Board+"/", dir+"/")
	if f.Board != dir {
		f.BoardRel = strings.TrimPrefix(f.Board, dir+"/") + "/"
	}

	for i, s := range cfg.Settings {
		switch s.Name {
		case "board_dir":
			cfg.Settings[i].Value = f.Board
		case "repos_dir":
			cfg.Settings[i].Value = path.Dir(dir)
			if s.Value != "" {
				cfg.Settings[i].Value = buildAbs(dir, s.Value)
			}
		}
	}
	return f
}

// buildAbs is abs_path: p, taken from base unless it is absolute.
func buildAbs(base, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return base + "/" + p
}
