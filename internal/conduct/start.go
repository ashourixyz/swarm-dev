package conduct

// This file is start_conductor (bin/lib/build.sh:745-812 at a0060f02): a conductor's checks, in bash's
// order, its start in its epic's workspace, and what it leaves. Nothing runs it yet: the conduct entry
// (conduct-go) will, filling StartDeps.

import (
	"errors"
	"io"
	"io/fs"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/nextpane"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/start"
)

// The words and paths a start reads and writes.
const (
	startBacklogArg = "--backlog"
	startCommand    = "conduct"
	startPrefix     = "conduct-"
	startEpics      = "/epics/"
	startMD         = ".md"
	startBriefs     = "/.swarm/briefs/"
	startSwarm      = "/.swarm/"
	startReport     = ".report.md"
	startStateDir   = "/.swarm/board-state" // BOARD_STATE_DIR under PROJECT_DIR
	startParent     = "parent"
	startStatus     = "status"
	startLater      = "later"
	startActive     = "active"
	startEvent      = "report"
	startStamp      = "2006-01-02T15:04:05Z" // date -u +%Y-%m-%dT%H:%M:%SZ
	startDie        = "swarm: "
)

// startInbox are the inbox files an earlier run's notes leave, after the inbox's base: its notes, a read
// in progress, and the woke, later and upgrade marks. A stale .lock beside them is internal/tells' Lock's.
var startInbox = []string{".md", ".reading.md", ".woke", ".later", ".upgrade"}

// startSlugRe is an epic slug, and a parent: label, as start_conductor takes them.
var startSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// StartDeps is what Start reads and runs through. FM is set_fm's writer, with its lock and CheckKeys,
// over the board (BOARD) and the project (PROJECT_DIR); its Reader reads the epic and EpicEnv's stories.
// Names is free_agent_name's herdr reads, its Max AGENT_NAME_MAX. Kinds is AGENT_KINDS and Sep
// WORKSPACE_SEP. Out and Err are bash's stdout and stderr. Each func is a step another package holds,
// named for the bash it stands in for; an error one gives is its die line without "swarm: ".
type StartDeps struct {
	FM       frontmatter.Writer
	Names    agentnames.Deps
	Kinds    []string
	Sep      string
	Out, Err io.Writer

	// Stop is merge_rule_stop: allowrule's Reader.Stop under the merge setting.
	Stop func() (string, bool)
	// Claude is require_claude (startcheck.RequireClaude).
	Claude func() error
	// StoryEnv is story_env <story>, EpicEnv's check of each story.
	StoryEnv func(story string) (string, error)
	// Brief is conduct_brief <epic>: the brief's text.
	Brief func(epic string) (string, error)
	// Event is record_event <command> <target> <outcome>, which never fails.
	Event func(command, target, outcome string)
	// Workspace is epic_workspace <label> (workspaces.EpicWorkspace): its line, what herdr said on
	// stderr, and its refusal.
	Workspace func(label string) (line, herdrErr string, err error)
	// TabClose is herdr tab close <tab>, its failure ignored.
	TabClose func(tab string)
	// Start is start_agent (start.Start): the start's own lines go to stdout and stderr through it.
	Start func(start.Request) error
}

// startRun is one Start as it goes.
type startRun struct {
	d                   StartDeps
	epic, file, label   string
	name, names, prompt string
	backlog             bool
}

// Start is start_conductor <epic>|--backlog: a conductor for one epic, or for the ready stories with no
// epic, started in its workspace. Its error is the die line without "swarm: ". In bash's order: the
// argument, the backlog's name, the epic file and its parent: (the workspace's label); the merge-rule
// stop, Claude Code, the epic's env: names and the name's freeing with its clash check (startChecks),
// before any file is touched, so a refusal changes nothing; then the brief and the old report
// (startFiles), the workspace, whose placeholder tab is closed on every return, the start, the inbox's
// old notes, the workspace line, and a later epic set active.
func Start(d StartDeps, arg string) error {
	r := &startRun{d: d}
	for _, step := range []func() error{func() error { return r.args(arg) }, r.checks, r.files} {
		if err := step(); err != nil {
			return err
		}
	}
	line, herdrErr, err := d.Workspace(r.label)
	_, _ = io.WriteString(d.Err, herdrErr)
	if err != nil {
		return err
	}
	ws, wslabel, placeholder := startFields(line)
	if placeholder != "" {
		defer d.TabClose(placeholder) // bash's EXIT trap: a conductor that fails to start left the tab empty
	}
	if err := r.start(ws); err != nil {
		return err
	}
	_, _ = io.WriteString(d.Out, "workspace "+wslabel+" ("+ws+")\n")
	r.active()
	return nil
}

// args reads the argument: --backlog, whose epic file must not be there, or an epic's slug, which must
// not take the backlog conductor's name, with its file, and the label its parent: gives, else its slug.
func (r *startRun) args(arg string) error {
	st, board := r.d.FM.Store, r.d.FM.Board
	if arg == startBacklogArg {
		r.epic, r.label, r.backlog = conductor.Backlog, conductor.Backlog, true
		r.file = board + startEpics + conductor.Backlog + startMD
		if _, err := st.Stat(r.file); err == nil {
			return errors.New("conduct --backlog: " + r.file + " is an epic named backlog; rename it first")
		}
		return nil
	}
	r.epic, r.file = arg, board+startEpics+arg+startMD
	if !startSlugRe.MatchString(arg) {
		return errors.New("bad epic '" + arg + "'")
	}
	project := r.d.FM.ProjectDir
	if arg == conductor.Backlog || conductor.Name(project, arg) == conductor.Name(project, conductor.Backlog) {
		return errors.New("conduct: " + arg + " would take the backlog conductor's name; run conduct --backlog, or rename " + r.file)
	}
	if !st.IsFile(r.file) {
		return errors.New("no epic " + r.file)
	}
	return r.parent()
}

// parent is the label: fm_list's parent:, whose read error goes on stderr as fm_list's did and reads as
// none, else the slug. It must be a slug, and not the lead's own agents' label.
func (r *startRun) parent() error {
	label, err := graph.FMList(r.d.FM.Reader, r.file, startParent)
	if err != nil {
		for _, l := range strings.Split(err.Error(), "\n") {
			_, _ = io.WriteString(r.d.Err, startDie+l+"\n")
		}
	}
	if r.label = label; r.label == "" {
		r.label = r.epic
	}
	if !startSlugRe.MatchString(r.label) {
		return errors.New(r.epic + ": bad parent '" + r.label + "'")
	}
	if r.label == nextpane.Label {
		return errors.New("conduct: " + r.epic + " would take the lead's agents' workspace, <project>" + r.d.Sep + nextpane.Label +
			"; rename the epic, or its parent:")
	}
	return nil
}

// checks is merge_rule_stop, require_claude, epic_env (the backlog's: the stories with no epic) and
// free_agent_name <name> conduct <full>, which refuses a clash before it would retire another epic's
// idle conductor whose name cuts to this one, on the same read of herdr.
func (r *startRun) checks() error {
	if why, stop := r.d.Stop(); stop {
		return errors.New(why)
	}
	if err := r.d.Claude(); err != nil {
		return err
	}
	env := r.epic
	if r.backlog {
		env = ""
	}
	names, err := EpicEnv(r.d.FM.Reader, r.d.Kinds, env, r.d.StoryEnv)
	if err != nil {
		return err
	}
	project := r.d.FM.ProjectDir
	r.names, r.name = names, conductor.Name(project, r.epic)
	full := startPrefix + r.epic
	if r.backlog {
		full = r.name // never cut, but a longer name can cut to it
	}
	s := agentnames.Start{Command: startCommand, Name: full, Max: r.d.Names.Max}
	c := agentnames.Conductors{Board: r.d.FM.Board, Backlog: conductor.Name(project, conductor.Backlog)}
	return agentnames.FreeNameUnclashed(r.d.Names, r.name, s, c)
}

// files writes the brief to .swarm/briefs/conduct-<epic>.md, then logs an old report's `report` line
// with its UTC mtime, when that run ended (outcomes' held_min ends there), and removes it: it is not
// this run's.
func (r *startRun) files() error {
	st, project := r.d.FM.Store, r.d.FM.ProjectDir
	r.prompt = project + startBriefs + startPrefix + r.epic + startMD
	if err := st.MkdirAll(strings.TrimSuffix(project+startBriefs, "/")); err != nil {
		return err
	}
	text, err := r.d.Brief(r.epic)
	if err != nil {
		return err
	}
	if err := st.WriteFile(r.prompt, []byte(text)); err != nil {
		return err
	}
	report := project + startSwarm + startPrefix + r.epic + startReport
	if info, err := st.Stat(report); err == nil && info.Mode().IsRegular() {
		r.d.Event(startEvent, r.epic, "ok ("+info.ModTime().UTC().Format(startStamp)+")")
	}
	return startRemove(st, report)
}

// start runs start_agent in workspace ws: tab <epic>, or the backlog's name for the backlog (an older
// swarm.sh put every project's backlog tab in one workspace named backlog), role conduct, its tab
// record's name conductor. Once it has started, the inbox's old notes go: a refused second conduct
// leaves a live conductor's, and this one reads its inbox only after its first wait.
func (r *startRun) start(ws string) error {
	tab := r.epic
	if r.backlog {
		tab = r.name
	}
	// The role is a literal, as the roles tests (tests/roles_test.sh, cmd/swarm/roles_check_test.go) read a start's.
	req := start.Request{Command: startCommand, Tab: tab, Name: r.name, Cwd: r.d.FM.ProjectDir, Role: "conduct",
		PromptFile: r.prompt, PaneName: agentnames.ConductorRecord, Names: r.names, PaneWorkspace: ws, ClaudeChecked: true}
	if err := r.d.Start(req); err != nil {
		return err
	}
	inbox := notes.Deps{Project: r.d.FM.ProjectDir}.Inbox(r.name)
	for _, ext := range startInbox {
		if err := startRemove(r.d.FM.Store, inbox+ext); err != nil {
			return err
		}
	}
	return nil
}

// active sets a later epic active in the board state, as set_fm does, never in its file: status and next
// list a later epic as one waiting on the user. The conductor already runs, so a state that cannot be
// written is said on stderr and never fails the start: a failed conduct would invite a second conductor.
// Any other status, or a status that cannot be read, is left as it is.
func (r *startRun) active() {
	if !r.d.FM.Store.IsFile(r.file) {
		return
	}
	if v, _, _ := r.d.FM.GetFM(r.file, startStatus); strings.TrimRight(string(v), "\n") != startLater {
		return
	}
	if err := r.d.FM.Set(r.file, []frontmatter.Pair{{Key: startStatus, Value: startActive}}); err != nil {
		_, _ = io.WriteString(r.d.Err, "epic "+r.epic+": could not write its state in "+r.d.FM.ProjectDir+startStateDir+
			"/epics, so it is still later; set status: active by hand, with agreed: <today> in the same edit ("+err.Error()+")\n")
		return
	}
	_, _ = io.WriteString(r.d.Out, "epic "+r.epic+": status later -> active (in .swarm/board-state)\n")
}

// startFields is `IFS=$'\t' read -r ws wslabel placeholder` over epic_workspace's line.
func startFields(line string) (ws, label, placeholder string) {
	f := strings.FieldsFunc(strings.TrimRight(line, "\n"), func(c rune) bool { return c == '\t' })
	f = append(f, "", "", "")
	return f[0], f[1], f[2]
}

// startRemove is rm -f: a file that is not there is no error.
func startRemove(st iface.Store, path string) error {
	if err := st.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
