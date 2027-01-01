package main

// conduct.go is the conduct entry (marker bin/ported/conduct), in place of bin/swarm.sh's conduct arm
// and the start_conductor and conduct_brief that bin/lib/build.sh held: require_herdr's die, then
// internal/conduct's Start over the frame, each step bash ran through its own binary_run run here in
// process. main still logs its events.tsv line. next's conductor start runs `swarm.sh conduct` as a
// command (cmd/swarm/next.go's nextConductCmd), so it lands here too.

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conduct"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/workspaces"
)

// The entry's name, its refusals, and the environment it reads.
const (
	conductEntry      = "conduct"
	conductNoHerdr    = "not running inside a herdr pane (HERDR_ENV != 1)"
	conductNoEpic     = "conduct: no epic (swarm.sh conduct <epic>|--backlog)"
	conductConfigVar  = "CLAUDE_CONFIG_DIR"
	conductHomeVar    = "HOME"
	conductClaudeDir  = "/.claude"
	conductPlaceField = 2                // the placeholder tab's field in epic_workspace's line
	conductLockPrefix = "/.swarm/locks/" // a conductor's start lock is this and its agent name, under the project
)

// conductWorkspaceWait bounds each herdr call of epic_workspace's: bash's WORKSPACE_WAIT.
const conductWorkspaceWait = 30 * time.Second

// errConductSaid is a start that died with its own line, as start_agent's binary_run did: the entry
// exits 1 with nothing more said, as start_agent's `|| exit 1` did.
var errConductSaid = errors.New("conduct: the start said why it stopped")

func init() {
	register(conductEntry, entry{needsFrame: true, run: func(c *call) int { return conductRun(c, os.Environ(), frameStopExit) }})
}

// conductRun is `conduct <epic>|--backlog`: require_herdr's die, a missing or empty argument's (bash's
// ${1:?epic}), then conduct.Start over the frame (conductDeps), with TERM, HUP and INT caught
// (conductCatch). A refusal is a die, whose first line main logs; a start that said its own words exits 1.
// Arguments after the first are left unread, as the bash arm left them.
func conductRun(c *call, environ []string, exit func(int)) int {
	if agentEnvMap(environ)[agentHerdrEnv] != "1" {
		return c.die(1, conductNoHerdr)
	}
	if len(c.args) == 0 || c.args[0] == "" {
		return c.die(1, conductNoEpic)
	}
	tab := &conductTab{shut: func(id string) { _ = herdr.Runner{}.TabClose(id) }} // its failure ignored, as the trap's || true did
	lock := &conductLock{st: c.store, project: c.frame.project}
	defer conductCatch(tab, func(code int) { lock.free(); exit(code) })()
	d, err := conductDeps(c, environ, tab)
	if err != nil {
		return c.die(exitUsage, conductEntry+": "+err.Error())
	}
	d.Lock = lock.take
	switch err := conduct.Start(d, c.args[0]); {
	case err == nil:
		return 0
	case errors.Is(err, errConductSaid):
		return 1
	default:
		return c.die(1, err.Error())
	}
}

// conductLock is the conductor's start lock, .swarm/locks/<its agent name>, held by this process from
// Start's first check to its return, so of two starts at once one runs. A signal's exit frees it too
// (conductRun's catch), and a killed start's is taken over once its pid is gone (dirlock.TakePid).
type conductLock struct {
	st      iface.Store
	project string
	mu      sync.Mutex
	dir     string // the lock held, "" for none
}

// take takes the lock for the conductor named name, trying once, and gives its release.
func (l *conductLock) take(name string) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	dir := l.project + conductLockPrefix + name
	if err := dirlock.TakePid(l.st, dir, os.Getpid()); err != nil {
		return nil, err
	}
	l.dir = dir
	return l.free, nil
}

// free lets the lock go, unless none is held.
func (l *conductLock) free() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dir == "" {
		return
	}
	_ = dirlock.ReleasePid(l.st, l.dir) // one left behind names a pid that is soon gone
	l.dir = ""
}

// conductTab is the placeholder tab epic_workspace made, once it has: Start's own close, on its way
// out, and conductCatch's on a signal both go through close, so whichever comes first closes it, once.
// Its lock is held, too, from the take of a board-state lock to its release (lockWith), so a signal's
// close and exit wait for a state write in flight.
type conductTab struct {
	mu     sync.Mutex
	id     string
	closed bool
	shut   func(id string)
}

// set records id, the placeholder of the workspace line Start was given.
func (t *conductTab) set(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.id = id
}

// close closes the placeholder, unless there is none or it is closed already.
func (t *conductTab) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id == "" || t.closed {
		return
	}
	t.closed = true
	t.shut(t.id)
}

// lockWith is base, set_fm's board-state lock, held under t's lock from its take to its release: a
// signal then ends the run only once the write between them is done and the lock let go, as _state-set
// ran its take, write and release with TERM, HUP and INT ignored.
func (t *conductTab) lockWith(base frontmatter.Lock) frontmatter.Lock {
	return func(path string, wait time.Duration) (func() error, error) {
		t.mu.Lock()
		release, err := base(path, wait)
		if err != nil {
			t.mu.Unlock()
			return nil, err
		}
		return func() error {
			defer t.mu.Unlock()
			return release()
		}, nil
	}
}

// conductCatch catches TERM, HUP and INT (signalsKeptStopContext: one the run started with ignored
// stays ignored, for the programs it starts too). bash ran start_conductor's EXIT trap on a signal, which
// closed the placeholder tab; a Go defer runs on none. So on the first, the tab is closed, once
// made (conductTab), and exit gets 128+N, as bash died of it: at once, but past a board-state write in
// flight (lockWith). exit ends the processes under the run last of all (frameStopExit), so the run makes no
// other call in place of one that died. The release it returns, which the entry defers, ends the catch.
func conductCatch(tab *conductTab, exit func(int)) func() {
	frameStopOwnTree()
	ctx, release := signalsKeptStopContext(context.Background())
	go func() {
		<-ctx.Done()
		cause := context.Cause(ctx)
		for _, s := range stops {
			if cause.Error() == s.name {
				tab.close()
				exit(signalsExitBase + int(s.sig))
			}
		}
	}()
	return release
}

// conductDeps is Start's deps over the frame: set_fm's writer, whose lock names this command as the
// bash's CALL_LINE did, free_agent_name's reads, and each step bash ran through its own binary_run.
// environ is swarm.sh's environment. A frame it cannot read is the error.
func conductDeps(c *call, environ []string, tab *conductTab) (conduct.StartDeps, error) {
	names, err := freeNameDeps(c)
	if err != nil {
		return conduct.StartDeps{}, err
	}
	lists, err := agentenv.Load()
	if err != nil {
		return conduct.StartDeps{}, err
	}
	mover, ok := c.store.(iface.Mover)
	if !ok {
		return conduct.StartDeps{}, errors.New("the store cannot move a file only where nothing is (iface.Mover)")
	}
	holder := strings.Join(append([]string{conductEntry}, c.args...), " ")
	wait, waitErr := stateLockWait()
	fm := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock: tab.lockWith(c.stateLockAs(waitErr, holder)), Wait: wait, CheckKeys: true}
	env := agentEnvMap(environ)
	h := herdr.Runner{}
	names.List = func() []byte {
		out, err := h.Agents(freeNameWait)
		if err != nil {
			return nil // a list cut short could leave out a conductor that runs
		}
		return out
	}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return conduct.StartDeps{FM: fm, Names: names, Kinds: strings.Fields(c.frame.agentKinds), Sep: swarmsSep, Out: c.stdout, Err: c.stderr,
		Now: clock.Real, Mover: mover,
		Stop:     func() (string, bool) { return conductStop(c, env) },
		Claude:   func() error { return startcheck.RequireClaude(h, "", env[startcheckPaneVar]) },
		StoryEnv: func(story string) (string, error) { return storyEnvNames(c, lists, story, environ) },
		Brief:    func(epic string) (string, error) { return conductBrief(c, epic) },
		Event: func(command, target, outcome string) {
			_ = log.Append(clock.Real(), command, target, outcome) // as record_event: a log that cannot be written fails nothing
		},
		Workspace: func(label string) (string, string, error) {
			line, herdrErr, err := workspaces.EpicWorkspace(h, c.frame.project, swarmsSep, label, conductWorkspaceWait)
			if f := strings.FieldsFunc(strings.TrimRight(line, "\n"), func(r rune) bool { return r == '\t' }); err == nil && len(f) > conductPlaceField {
				tab.set(f[conductPlaceField])
			}
			return line, herdrErr, err
		},
		TabClose: func(string) { tab.close() },
		Start:    func(r start.Request) error { return conductStart(c, r, holder, environ) },
	}, nil
}

// conductStop is merge_rule_stop: allowrule's line, and true, when no conductor may start, over the
// user's Claude Code config dir (CLAUDE_CONFIG_DIR, else ~/.claude).
func conductStop(c *call, env map[string]string) (string, bool) {
	cfg := env[conductConfigVar]
	if cfg == "" {
		cfg = env[conductHomeVar] + conductClaudeDir
	}
	r := allowrule.Reader{Store: c.store, Repo: git.Repo{}, ConfigDir: cfg, Project: c.frame.project}
	return r.Stop(frameSetting(c.frame, mergeSetting))
}

// conductBrief is conduct_brief <epic>|backlog, `_rule conduct-brief` in process: the brief, with the
// round cap, CLAUDE_PROJECTS and the project brief from the frame, and the inbox of the conductor's
// name. What the rules said on stderr (a missing rules.md) goes there.
func conductBrief(c *call, epic string) (string, error) {
	in, err := ruleFrameFields(c.frame)
	if err != nil {
		return "", errors.New("_rule: " + err.Error())
	}
	in.Store, in.Home, in.Project, in.Board, in.Setting = c.store, c.frame.home, c.frame.project, c.frame.board, c.frame.setting
	text, warn := brief.ConductBrief(in, epic, notes.Deps{Project: c.frame.project}.Inbox(conductor.Name(c.frame.project, epic)))
	_, _ = io.WriteString(c.stderr, warn)
	return text, nil
}

// conductStart is start_agent at the command's level, as start_conductor ran it: its die line is the
// command's. SWARM_CALL_LINE is set while it runs, as start_agent set it for _start-agent, so the
// agents.tsv lock's holder file names this command; the agent's environment, environ, never has it.
func conductStart(c *call, r start.Request, holder string, environ []string) error {
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	if agentStart(c, r, environ) != 0 {
		return errConductSaid
	}
	return nil
}
