package main

import (
	"errors"
	"io"
	"io/fs"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The epic guard's three forms, which bash's epic_unticketed, stage_gate and draft_lead_why
// (bin/lib/board.sh) run, one binary_run line each.
const (
	readerEpicguardUnticketed = "epic-unticketed"
	readerEpicguardStage      = "stage-gate"
	readerEpicguardDraft      = "draft-lead-why"
)

// The readers the first two forms read a PR through, by the word that names each, and how many
// arguments follow the word: board-pr open's (board_read: its worktree, base branch and changes) and
// merge's (merge_read: the PR's repo, number, base branch, pinned head and only, the two waits and
// the file that keeps its file list).
const (
	readerEpicguardBoard     = "board"
	readerEpicguardBoardArgs = 3
	readerEpicguardMerge     = "merge"
	readerEpicguardMergeArgs = 8
)

// readerEpicguardLeadEpics is the setting that lets the lead set an epic active alone, and
// readerEpicguardOn the one value that does.
const (
	readerEpicguardLeadEpics = "lead_epics"
	readerEpicguardOn        = "on"
)

// readerEpicguardUsage is the forms' arguments, for a usage line.
const readerEpicguardUsage = "board <worktree> <base> <changes>, or merge <repo> <number> <base> <head> <only> <wait> <read wait> <kept list>, then <paths> [changed]"

func init() {
	registerReader(readerEpicguardUnticketed, readerForm{run: readerEpicguardUnticketedForm})
	registerReader(readerEpicguardStage, readerForm{run: readerEpicguardStageForm})
	registerReader(readerEpicguardDraft, readerForm{run: readerEpicguardDraftForm})
}

// readerEpicguardUnticketedForm is `_reader epic-unticketed <reader> <paths> [changed]`, bash's
// epic_unticketed: epicguard's Ticket.Unticketed over the reader the arguments name
// (readerEpicguardReader), with hld's grants (readerEpicguardGrants), the frame's board path in the
// repo and its lead_epics. It prints a line for each epic among <paths> (one a line) that goes active
// with no ticket, and exits 0. [changed] is every path the PR changes, <paths> when empty. A read error
// prints the line saying why on stdout, not stderr, and exits 1, as epic_unticketed did, so a caller's
// `f="$(epic_unticketed ...)" || die "${f}"` still refuses with it. Arguments it cannot read exit
// exitUsage with one line on stderr, which a caller refuses on too.
func readerEpicguardUnticketedForm(c *call) int {
	r, rest, ok := readerEpicguardReader(c, readerEpicguardUnticketed)
	if !ok {
		return exitUsage
	}
	paths := strings.Split(rest[0], "\n")
	var changed []string
	if len(rest) > 1 && rest[1] != "" {
		changed = strings.Split(rest[1], "\n")
	}
	t := epicguard.Ticket{Reader: r, Grants: readerEpicguardGrants, BoardRel: c.frame.boardRel, LeadEpics: readerEpicguardLead(c)}
	lines, err := t.Unticketed(paths, changed)
	if err != nil {
		return readerEpicguardPrint(c, readerEpicguardUnticketed, 1, err.Error())
	}
	return readerEpicguardPrint(c, readerEpicguardUnticketed, 0, lines...)
}

// readerEpicguardStageForm is `_reader stage-gate <reader> <paths> [changed]`, bash's stage_gate:
// epicguard's StageGate.Check over the reader the arguments name, git in the frame's project, the
// frame's board path in the repo, and HLDTicket over the same reader. It prints the line that refuses
// the first epic set active above the stage the base allows, or nothing, and exits 0, whatever
// lead_epics says. A read error prints why on stdout and exits 1, as stage_gate did. Arguments it
// cannot read exit exitUsage with one line on stderr.
func readerEpicguardStageForm(c *call) int {
	r, rest, ok := readerEpicguardReader(c, readerEpicguardStage)
	if !ok {
		return exitUsage
	}
	changed := ""
	if len(rest) > 1 {
		changed = rest[1]
	}
	g := epicguard.StageGate{
		Reader: r, Repo: git.Repo{}, ProjectDir: c.frame.project, BoardRel: c.frame.boardRel,
		HLDTicket: func(path string) (bool, error) { return epicguard.HLDTicket(r, readerEpicguardGrants, path) },
	}
	line, err := g.Check(rest[0], changed)
	if err != nil {
		return readerEpicguardPrint(c, readerEpicguardStage, 1, err.Error())
	}
	if line == "" {
		return 0
	}
	return readerEpicguardPrint(c, readerEpicguardStage, 0, line)
}

// readerEpicguardDraftForm is `_reader draft-lead-why <epic file>`, bash's draft_lead_why: epicguard's
// Draft.LeadWhy over the board as it is, through the call's store, the frame's board and lead_epics.
// It prints why the lead may set the draft active alone, or nothing when it needs the user's
// agreement, and exits 0 either way. Any number of arguments but one exits exitUsage with one line on
// stderr, which next and status read as needing the user.
func readerEpicguardDraftForm(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader "+readerEpicguardDraft+" takes one epic file, and was given "+strconv.Itoa(len(c.args)))
	}
	d := epicguard.Draft{Store: c.store, Board: c.frame.board, Grants: readerEpicguardGrants, LeadEpics: readerEpicguardLead(c)}
	why := d.LeadWhy(c.args[0])
	if why == "" {
		return 0
	}
	return readerEpicguardPrint(c, readerEpicguardDraft, 0, why)
}

// readerEpicguardReader reads the reader a form's arguments start with: board and its three, as
// board-pr open holds them in its locals wt, base and changes, or merge and its eight, as merge_pr
// holds them (repo, n, base, head and only), then its two waits in seconds (BASE_MOVED_WAIT's and
// MERGE_READ_WAIT's, or the values tests set in their place) and the file that keeps the PR's file
// list between runs (merge_pr's flist; "" keeps none). It gives the reader and the arguments after it,
// <paths> and an optional [changed]. On any other shape it dies with exitUsage and gives ok false.
func readerEpicguardReader(c *call, form string) (r epicguard.Reader, rest []string, ok bool) {
	bad := func(why string) (epicguard.Reader, []string, bool) {
		c.die(exitUsage, "_reader "+form+" takes "+readerEpicguardUsage+"; "+why)
		return nil, nil, false
	}
	if len(c.args) == 0 {
		return bad("it was given none")
	}
	n := 0
	switch c.args[0] {
	case readerEpicguardBoard:
		n = readerEpicguardBoardArgs
	case readerEpicguardMerge:
		n = readerEpicguardMergeArgs
	default:
		return bad("it has no reader '" + c.args[0] + "'")
	}
	a := c.args[1:]
	if len(a) != n+1 && len(a) != n+2 {
		return bad("its " + c.args[0] + " reader was given " + strconv.Itoa(len(a)) + " arguments")
	}
	if c.args[0] == readerEpicguardBoard {
		return epicReaderBoard(c, a[0], a[1], a[2]), a[n:], true
	}
	wait, err := strconv.Atoi(a[5])
	if err != nil || wait < 0 {
		return bad("its wait '" + a[5] + "' is not a whole number of seconds")
	}
	// Written so a NaN, which ParseFloat takes, fails too.
	nap, err := strconv.ParseFloat(a[6], 64)
	if err != nil || !(nap >= 0 && nap <= math.MaxInt64/float64(time.Second)) {
		return bad("its read wait '" + a[6] + "' is not a number of seconds")
	}
	pr := epicguard.MergeReader{
		GHRepo: a[0], PR: a[1], BaseBranch: a[2], HeadSHA: a[3], Board: a[4] != "", // outcome-scan: ok merge_pr's only, an argument; no file is read
		Wait: wait, ReadWait: time.Duration(nap * float64(time.Second)),
	}
	if a[7] != "" {
		pr.Kept = readerEpicguardKept{store: c.store, path: a[7]}
	}
	return epicReaderMerge(c, pr), a[n:], true
}

// readerEpicguardKept keeps merge's file list in the file at path, through the store: the file
// merge_pr makes empty before the guard runs and removes after.
type readerEpicguardKept struct {
	store iface.Store
	path  string
}

// Load is the file's bytes, nothing when it is not there, as merge_files read `[[ -s ]]`.
func (k readerEpicguardKept) Load() ([]byte, error) {
	b, err := k.store.ReadFile(k.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// Keep writes answer over the file.
func (k readerEpicguardKept) Keep(answer []byte) error { return k.store.WriteFile(k.path, answer) }

// readerEpicguardGrants is hld_grants as the epic guard's HLD ticket reads it: hld's GrantsData over
// the HLD's bytes at one end of the PR. name, the HLD's path, is HLDTicket's to print.
func readerEpicguardGrants(_ string, data []byte) ([]string, int, error) {
	return hld.GrantsData(data)
}

// readerEpicguardLead says whether the frame's lead_epics is on.
func readerEpicguardLead(c *call) bool {
	return c.frame.setting(readerEpicguardLeadEpics) == readerEpicguardOn
}

// readerEpicguardPrint prints each line and a LF on stdout and gives code. A stdout that fails to
// take them exits 1 with one line on stderr: a caller reads that as a failure, never as a pass.
func readerEpicguardPrint(c *call, form string, code int, lines ...string) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return code
}
