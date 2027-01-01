package conduct

// This file is start_conductor (bin/lib/build.sh:745-812 at a0060f02): a conductor's checks, in bash's
// order, its start in its epic's workspace, and what it leaves. The conduct entry (cmd/swarm/conduct.go)
// runs it, filling StartDeps.

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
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
	startOld        = ".old-" // after an old inbox file's name, with startOldStamp, while its notes go to the lead
	startOldStamp   = "20060102T150405.000000000Z"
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
// in progress, and the woke, later and upgrade marks. why, set on the two that hold notes, is why the
// conductor they were for did not get them, as the lead reads it. A stale .lock beside them is
// internal/tells' Lock's.
var startInbox = []struct{ ext, why string }{
	{".md", "it was not read when a new conductor started, which was not given it"},
	{".reading.md", "the old conductor had begun to read it and may have acted on some of it, and the new one was not given it"},
	{".woke", ""}, {".later", ""}, {".upgrade", ""},
}

// startSlugRe is an epic slug, and a parent: label, as start_conductor takes them.
var startSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// StartDeps is what Start reads and runs through. FM is set_fm's writer, with its lock and CheckKeys,
// over the board (BOARD) and the project (PROJECT_DIR); its Reader reads the epic and EpicEnv's stories.
// Names is free_agent_name's herdr reads, its Max AGENT_NAME_MAX and its List empty when herdr's call failed. Kinds is AGENT_KINDS and Sep
// WORKSPACE_SEP. Out and Err are bash's stdout and stderr. Each func is a step another package holds,
// named for the bash it stands in for; an error one gives is its die line without "swarm: ".
type StartDeps struct {
	FM       frontmatter.Writer
	Names    agentnames.Deps
	Kinds    []string
	Sep      string
	Out, Err io.Writer

	// Mover puts an old inbox file back only where no new one is.
	Mover iface.Mover
	// Now is the clock, for the names of the files the old inbox's notes go to the lead in.
	Now func() time.Time
	// Lock takes the start lock of the conductor named name, once, and gives its release; an error wrapping
	// dirlock.ErrHeld says another start of it is under way.
	Lock func(name string) (release func(), err error)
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
	unread              bool // herdr's agent list could not be read (running)
}

// Start is start_conductor <epic>|--backlog: a conductor for one epic, or for the ready stories with no
// epic, started in its workspace. Its error is the die line without "swarm: ". In bash's order: the
// argument, the backlog's name, the epic file and its parent: (the workspace's label); the merge-rule
// stop, Claude Code, the epic's env: names and the name's freeing with its clash check (checks),
// before any file is touched, so a refusal changes nothing; then the brief and the old report
// (files), the workspace, whose placeholder tab is closed on every return, the start, the inbox's
// old notes, the workspace line, and a later epic set active. From the argument to the return it holds
// the conductor's start lock, which bash had not: a second start meanwhile, or once this one's conductor
// runs (running), is refused and never retires it. The inbox's old notes go to the lead (oldInbox).
func Start(d StartDeps, arg string) error {
	r := &startRun{d: d}
	if err := r.args(arg); err != nil {
		return err
	}
	r.name = conductor.Name(d.FM.ProjectDir, r.epic)
	release, err := d.Lock(r.name)
	if errors.Is(err, dirlock.ErrHeld) {
		return errors.New(startCommand + ": another swarm.sh conduct is starting " + r.name + ", so this one started none (" + err.Error() + ")")
	}
	if err != nil {
		return err
	}
	defer release()
	for _, step := range []func() error{r.checks, r.files} {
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
	if r.unread { // start_agent frees the name again on a read of its own, and would retire a live conductor
		return errors.New(startCommand + ": herdr could not list its agents, so whether " + r.name + " runs is not known; none was started")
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
// idle conductor whose name cuts to this one, on the same read of herdr. Between the two it refuses this
// epic's own conductor while it runs (running), so only one that has reported is ever retired.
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
	r.names = names
	full := startPrefix + r.epic
	if r.backlog {
		full = r.name // never cut, but a longer name can cut to it
	}
	s := agentnames.Start{Command: startCommand, Name: full, Max: r.d.Names.Max}
	c := agentnames.Conductors{Board: r.d.FM.Board, Backlog: conductor.Name(project, conductor.Backlog)}
	list := r.d.Names.List()
	if err := r.running(list, s, c); err != nil {
		return err
	}
	return agentnames.FreeNameUnclashed(startListed(r.d.Names, list), r.name, s, c)
}

// running refuses the start while this project's conductor of the name is in list, herdr's agent list,
// with no report: it runs, whatever its state says, as one is idle between its wakes and its brief's
// first turn. A clash (NameClash) is left for FreeNameUnclashed to name. An empty list, which Names' List
// gives when herdr's call failed, is marked unread, and Start then starts no agent.
func (r *startRun) running(list []byte, s agentnames.Start, c agentnames.Conductors) error {
	st, state := r.d.FM.Store, r.d.Names.State
	r.unread = len(list) == 0
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(st, state), agentnames.Query{Name: r.name, Field: agentnames.FieldPane})
	if pane == "" || st.IsFile(r.report()) || agentnames.NameClash(s, agentnames.Holder(st, state, list, r.name, c)) != "" {
		return nil
	}
	return errors.New(startCommand + ": " + r.name + " runs already in pane " + pane +
		" and has not reported, so no second one was started; to replace it, run swarm.sh close " + r.name + " first")
}

// startListed is d whose first read of herdr's agent list is list, already read, so the check in running
// adds no herdr call.
func startListed(d agentnames.Deps, list []byte) agentnames.Deps {
	read, more := false, d.List
	d.List = func() []byte {
		if read {
			return more()
		}
		read = true
		return list
	}
	return d
}

// report is where the epic's conductor writes its report, its last act.
func (r *startRun) report() string {
	return r.d.FM.ProjectDir + startSwarm + startPrefix + r.epic + startReport
}

// files writes the brief to .swarm/briefs/conduct-<epic>.md, then logs an old report's `report` line
// with its UTC mtime, when that run ended (outcomes' held_min ends there), and removes it: it is not
// this run's. With herdr's list unread, no agent will start, so the old report is left.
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
	if r.unread {
		return nil // Start starts no agent, so the old report, which the lead may not have read, stays
	}
	report := r.report()
	if info, err := st.Stat(report); err == nil && info.Mode().IsRegular() {
		r.d.Event(startEvent, r.epic, "ok ("+info.ModTime().UTC().Format(startStamp)+")")
	}
	return startRemove(st, report)
}

// start runs start_agent in workspace ws: tab <epic>, or the backlog's name for the backlog (an older
// swarm.sh put every project's backlog tab in one workspace named backlog), role conduct, its tab
// record's name conductor. Once it has started, the old inbox goes (oldInbox): a refused second conduct
// leaves a live conductor's, and this one reads its inbox only after its first wait.
func (r *startRun) start(ws string) error {
	tab := r.epic
	if r.backlog {
		tab = r.name
	}
	// The role is a literal, as the roles tests (cmd/swarm/roles_check_test.go) read a start's.
	req := start.Request{Command: startCommand, Tab: tab, Name: r.name, Cwd: r.d.FM.ProjectDir, Role: "conduct",
		PromptFile: r.prompt, PaneName: agentnames.ConductorRecord, Names: r.names, PaneWorkspace: ws, ClaudeChecked: true}
	if err := r.d.Start(req); err != nil {
		return err
	}
	return r.oldInbox()
}

// oldInbox removes the inbox files an earlier run left, once the lead has the notes in them (oldNotes).
func (r *startRun) oldInbox() error {
	inbox := notes.Deps{Project: r.d.FM.ProjectDir}.Inbox(r.name)
	for _, f := range startInbox {
		if f.why != "" {
			if err := r.oldNotes(inbox, inbox+f.ext, f.why); err != nil {
				return err
			}
			continue
		}
		if err := startRemove(r.d.FM.Store, inbox+f.ext); err != nil {
			return err
		}
	}
	return nil
}

// oldNotes gives the lead the notes in the inbox file path, for why, and removes them. It renames path to a
// name of its own (startOld) first, so a note told from then on starts a new inbox, which the new conductor
// reads. Then it hands over each file so renamed, oldest first: a start cut short leaves one. Notes that
// could not be handed over are kept (keepNotes), and stderr says where: the conductor already runs, so that
// never fails the start, as in active.
func (r *startRun) oldNotes(inbox, path, why string) error {
	st := r.d.FM.Store
	err := st.Rename(path, path+startOld+r.d.Now().UTC().Format(startOldStamp))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.warnNotes(path, path, r.name+" reads them", err)
	}
	dir, file := filepath.Split(path)
	olds, err := st.Glob(dir, file+startOld+"*")
	if err != nil {
		return err
	}
	for _, old := range olds {
		if err := r.handOver(old, path, why); err != nil {
			r.keepNotes(inbox, path, old, err)
			continue
		}
		if err := startRemove(st, old); err != nil {
			return err
		}
	}
	return nil
}

// keepNotes puts the notes in old, which oldNotes renamed, back at path, or, when a new file is there, at the
// end of the inbox, never over a note that came meanwhile. When neither can be done they stay in old, and the
// next start hands them over. cause is why the lead did not get them.
func (r *startRun) keepNotes(inbox, path, old string, cause error) {
	st, reads := r.d.FM.Store, r.name+" reads them"
	if r.d.Mover.MoveNew(old, path) == nil {
		r.warnNotes(path, path, reads, cause)
		return
	}
	text, err := st.ReadFile(old)
	if err == nil {
		err = st.AppendLine(inbox+startMD, strings.TrimSuffix(string(text), "\n"))
	}
	if err == nil {
		err = startRemove(st, old)
	}
	if err != nil {
		r.warnNotes(path, old, "the next swarm.sh conduct hands them over", errors.Join(cause, err))
		return
	}
	r.warnNotes(path, inbox+startMD, reads, cause)
}

// warnNotes says on stderr that the notes in path did not reach the lead, why, that they are in at, and who
// takes them next.
func (r *startRun) warnNotes(path, at, next string, cause error) {
	_, _ = io.WriteString(r.d.Err, "warning: the notes in "+path+" could not be handed to the lead ("+
		strings.ReplaceAll(cause.Error(), "\n", "; ")+"), so they are in "+at+" and "+next+"\n")
}

// handOver gives the lead the notes in file, which were in the inbox file path, for why, as one file
// (notes.ToLead), and says so on stdout. A file that is not there, or holds only blanks, has none.
func (r *startRun) handOver(file, path, why string) error {
	text, err := r.d.FM.Store.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) || err == nil && strings.TrimSpace(string(text)) == "" {
		return nil
	}
	if err != nil {
		return err
	}
	to, err := notes.ToLead(notes.Deps{Store: r.d.FM.Store, Now: r.d.Now, Project: r.d.FM.ProjectDir, Sender: notes.Senders(text)}, r.name, why, text)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(r.d.Out, "handed the lead the old notes in "+path+": "+to+"\n")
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
