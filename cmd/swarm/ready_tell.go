package main

// The _ready-tell entry: what a board PR's merge tells the conductors, through internal/conductornote's
// ReadyTell, which merge --board runs once the PR has landed and CI on the base is green. reconcile, the
// notes and the reads of the board run in this process.

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductornote"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// readyTellArgs is how many arguments _ready-tell takes after its --pid: <url> <oid> <files> <before> <prev>.
const readyTellArgs = 5

func init() {
	register("_ready-tell", entry{needsFrame: true, run: func(c *call) int { return readyTellCmd(c, os.Exit) }})
}

// readyTellCmd is `_ready-tell [--pid <pid>] <url> <oid> <files> <before> <prev>`: the board PR <url> landed
// at its own merge commit <oid>, onto the board <prev>. <files> is the paths it changes and <before>
// board_ready --review's lines before the merge, one a line, either empty. <pid> is the command reconcile's
// close waiters wait on, merge's swarm.sh, as reconcile --pid takes it. It exits 0 once each note was sent
// or a line says why not; 1, saying so, when a note could not be written; exitUsage for other arguments.
// A TERM, HUP or INT that stopped reconcile ends it at once through exit, with reconcile's 128 plus the
// signal's number, as the signal ended bash's ready_tell.
func readyTellCmd(c *call, exit func(int)) int {
	signalsKeepBackground()
	// The backlog conductor's name, which this entry's frame has none of (internal/framefields'
	// fieldsBacklogEntries): worked out here, for reconcile's closes and conduct_ready's backlog checks, as each got it in its own run.
	if !c.frame.backlogSet {
		c.frame.backlog, c.frame.backlogSet = drive.BacklogConductor(c.frame.project), true
	}
	args, pid := c.args, []string(nil)
	if len(args) > 1 && args[0] == reconcilePidFlag {
		args, pid = args[2:], args[:2]
	}
	m, ok := readyTellMerged(args)
	if !ok {
		return c.die(exitUsage, "_ready-tell takes [--pid <pid>] <url> <oid> <files> <before> <prev>, only <files> and <before> empty, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(exitUsage, "_ready-tell: "+err.Error())
	}
	defer w.close(false)
	d, err := newReadyTell(c, w, func() (int, string) {
		code, die := readyTellReconcile(c, pid)
		if code > signalsExitBase {
			exit(code)
		}
		return code, die
	})
	if err != nil {
		return c.die(exitUsage, "_ready-tell: "+err.Error())
	}
	if err := conductornote.ReadyTell(d, m); err != nil {
		return c.die(1, "_ready-tell: "+err.Error())
	}
	return 0
}

// readyTellMerged is the five arguments after --pid as ReadyTell takes them, <files> and <before> split into
// lines; false for another count, or an empty <url>, <oid> or <prev>.
func readyTellMerged(args []string) (conductornote.BoardMerged, bool) {
	if len(args) != readyTellArgs {
		return conductornote.BoardMerged{}, false
	}
	url, oid, files, before, prev := args[0], args[1], args[2], args[3], args[4] // outcome-scan: ok the fifth argument, <prev>, not events.tsv's column
	m := conductornote.BoardMerged{URL: url, OID: oid, Files: nextLines(files), Before: nextLines(before), Prev: prev}
	return m, url != "" && oid != "" && prev != ""
}

// readyTellReconcile is reconcile [--pid <pid>] in this process, keeping its own die line and fields: its
// die line must not become the merge's outcome. It gives reconcile's exit code and that line, "" with none.
func readyTellReconcile(c *call, pid []string) (code int, die string) {
	r := *c
	r.args, r.stdin, r.kept = pid, nil, &frameKept{}
	code = reconcileCmd(&r)
	return code, r.kept.die
}

// newReadyTell is ReadyTell's Deps for the run c, with reconcile its Reconcile: w's reads of the board as
// it is once reconcile has pulled it, herdr from PATH, and the notes in this process.
func newReadyTell(c *call, w *nextWire, reconcile func() (int, string)) (conductornote.ReadyTellDeps, error) {
	note, err := newConductorNote(c)
	if err != nil {
		return conductornote.ReadyTellDeps{}, err
	}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	// A read's error shows at once, before the line that went on without it.
	warn := func(err error) { w.warn(err); w.flush() }
	return conductornote.ReadyTellDeps{
		FM:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Store: note.Store, Repo: git.Repo{}, BoardRel: c.frame.boardRel, Tmp: note.Tmp,
		AgentKind: func(kind string) bool {
			return kind == "" || slices.Contains(strings.Fields(c.frame.agentKinds), kind)
		},
		HasUpstream: func() bool { return reconcileUpstream(c) },
		Reconcile:   reconcile,
		Record:      func(command, target, outcome string) { _ = log.Append(clock.Real(), command, target, outcome) }, // as record_event: a lost line fails nothing
		Agents:      note.Agents, Bound: note.Bound,
		RunningConductors: func(list []byte) []string {
			return next.RunningConductors(strings.TrimRight(string(list), "\n"), w.ownPanes)
		},
		ConductEpic: func(name string) string { return closeIdleConductEpic(c, name) },
		Note: func(group, file, ready string) {
			conductornote.Note(note, conductornote.Request{Group: group, File: file, Ready: ready,
				Finish: os.Getenv(conductorNoteFinishEnv) != "", What: os.Getenv(conductorNoteWhatEnv)})
		},
		BoardReady: func() []string {
			lines, err := w.ready().BoardReady(next.ReadyPlain)
			warn(err)
			return lines
		},
		EpicHasStories: func(epic string) bool {
			yes, err := w.board.EpicHasStories(epic, "")
			warn(err)
			return yes
		},
		EpicBuilt: func(epic string) bool {
			yes, err := w.board.EpicBuilt(epic)
			warn(err)
			return yes
		},
		PlannableEpics: func() []string {
			lines, err := w.ready().PlannableEpics()
			warn(err)
			return lines
		},
		ConductReady: func(groups []string) { readyTellConduct(c, groups) },
		Say:          func(line string) { _, _ = fmt.Fprintln(c.stdout, line) },
	}, nil
}

// readyTellConduct is conduct_ready --say <groups>, on a wire of its own as bash's ran in a process of its
// own: its lines on stdout. A start that failed has printed its warning, and the merge goes on.
func readyTellConduct(c *call, groups []string) {
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, nextWarnHead+"_ready-tell: conduct-ready: "+err.Error())
		return
	}
	defer w.close(false)
	nextFormConductReadyRun(w, []string{nextFormSay, strings.Join(groups, "\n")})
	w.flush()
}
