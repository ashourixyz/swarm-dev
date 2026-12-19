package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/initproject"
)

// initFailed is init's and _init-check's exit on every failure, as bash's die gave it.
const initFailed = 1

// init's one argument, and the line any other dies with.
const (
	initAutoModeDone = "--auto-mode-done"
	initUsage        = "usage: swarm.sh init [--auto-mode-done]"
)

// initWaitEnv sets how long each of init's local git reads and its make -n check may run
// (initLocalBound); initWait is the bound without it. initAskEnv sets how many seconds init waits on origin for its
// default branch (initAskBound), initAskSeconds without it.
const (
	initWaitEnv    = "SWARM_INIT_WAIT"
	initWait       = 60 * time.Second
	initAskEnv     = "SWARM_ORIGIN_ASK_SECONDS"
	initAskSeconds = "15"
)

// initAskMax is the longest wait on origin, in seconds: the Python's poll took its timeout as a C int
// of milliseconds, and one past it raised OverflowError.
const initAskMax = math.MaxInt32 / 1000.0

// initSSHEnv is the user's own ssh command for git, which init leaves as it is; initCheckTarget is the
// make target CI and the hook run.
const (
	initSSHEnv      = "GIT_SSH_COMMAND"
	initCheckTarget = "check"
)

func init() {
	register("init", entry{needsFrame: true, run: initCmd})
	// bin/swarm.sh's init_check runs it before main logs, so a refused init writes nothing.
	register("_init-check", entry{needsFrame: true, run: initCheck})
}

// initCheck is the _init-check entry: it refuses init anywhere but the project's git root, which must
// be the cwd, with initFailed and the reason. Otherwise it prints nothing and exits 0.
func initCheck(c *call) int {
	if err := initRepo(c, ".").Check(c.frame.project); err != nil {
		return c.die(initFailed, err.Error())
	}
	return 0
}

// initCmd is swarm.sh init, run once _init-check has passed: initproject.Project over the frame's
// project, board and plugin; with --auto-mode-done, the user's word that auto mode's setup ran.
func initCmd(c *call) int {
	switch strings.Join(c.args, " ") {
	case "":
		if err := initProject(c).Run(); err != nil {
			return c.die(initFailed, err.Error())
		}
		return 0
	case initAutoModeDone:
		line, err := initproject.AutoModeDone(c.store, c.frame.project)
		if err != nil {
			return c.die(initFailed, err.Error())
		}
		_, _ = fmt.Fprintln(c.stdout, line)
		return 0
	}
	return c.die(initFailed, initUsage)
}

// initProject is init's steps over the frame and the environment. The user's Claude Code config dir is
// CLAUDE_CONFIG_DIR, or HOME/.claude when that is unset or empty.
func initProject(c *call) initproject.Project {
	config := os.Getenv(envClaudeConfig)
	if config == "" {
		config = os.Getenv(envUserHome) + "/.claude"
	}
	repo := initRepo(c, c.frame.project)
	return initproject.Project{
		Out: c.stdout,
		Board: initproject.Board{Store: c.store, Templates: c.frame.home + "/templates/docs",
			Project: c.frame.project, Dir: c.frame.board, Quote: agentenv.Quote},
		Repo:   repo,
		Claude: allowrule.Reader{Store: c.store, Repo: repo.Git, ConfigDir: config, Project: c.frame.project},
	}
}

// initRepo is init's git and CI steps in dir. Each git runs in a session of its own, with no terminal
// for origin's ssh to prompt on, and its bound kills the whole session.
func initRepo(c *call, dir string) initproject.Repo {
	var repo iface.Repo = git.Repo{Session: true}
	wait := initLocalBound()
	return initproject.Repo{
		Git: repo, Store: c.store, Write: c.store.WriteFilePerm,
		MakeCheck: func() bool { return c.store.HasMakeTarget(dir, initCheckTarget, wait) },
		Dir:       dir, Home: c.frame.home, SSHCommand: os.Getenv(initSSHEnv),
		LocalBound: wait, AskBound: initAskBound(os.Getenv(initAskEnv)),
	}
}

// initWaitForm is the one form of initWaitEnv's value init takes: a whole number of seconds above 0.
var initWaitForm = regexp.MustCompile(`^[1-9][0-9]*$`)

// initLocalBound is initWaitEnv's bound, or initWait when the value is not initWaitForm's: boundEnv alone
// would take a typo as 1 s, and init would then refuse a repo whose git is slow to start.
func initLocalBound() time.Duration {
	if !initWaitForm.MatchString(os.Getenv(initWaitEnv)) {
		return initWait
	}
	return boundEnv(initWaitEnv, initWait)
}

// initAskBound is how long origin is asked for its default branch: secs as Python's float() reads it,
// or initAskSeconds when it is empty. It is 0, with which init asks nothing and can tell no default
// branch, for a value float() refuses, one not above 0, a NaN and one past initAskMax, as each
// ended the Python with exit 1.
func initAskBound(secs string) time.Duration {
	if secs == "" {
		secs = initAskSeconds
	}
	n, err := bgtasks.ParseFloat(secs)
	if err != nil || !(n > 0 && n <= initAskMax) {
		return 0
	}
	return time.Duration(n * float64(time.Second))
}
