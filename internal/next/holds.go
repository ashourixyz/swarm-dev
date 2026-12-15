package next

// holds.go is the lead's holds and the agent work an epic has left: bin/lib/board.sh's
// blocking_leads, by_hand_blocked, reopened_ready, agent_work_left, fix_main_owner, note_group,
// lead_held, review_agent_owns, merge_refused and epic_held. Nothing runs it yet: next's step, the
// conductor's notes and its finish: line move onto it when they are switched to the binary.
//
// Front matter is read through the Graph's frontmatter.Reader, the board's folders, events.tsv and the
// tab records (.swarm/state) through its store, and the dependency reads through the Graph itself.
// The reads bash takes from across bin/lib (one_off_started, is_escalated, last_event, story_prs,
// costs_tag, conduct_epic and no_agent_granted) come in as HoldsDeps' funcs, so this file waits on no
// port of them.
//
// A front-matter read that fails is what bash prints an error for and reads as no value: the rules go
// on with "" for it, and return every such error, joined, beside their answer. A read bash makes with
// 2>/dev/null (an epic's status, events.tsv, the tab records) drops its error, as bash drops the
// message. A story's depends_on that cannot be read (graph.StoryDeps fails) is never read as none: the
// rule that needed it answers as bash does when its binary start fails.

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
)

// The front matter the hold rules read, and the values they compare against.
const (
	holdKeyAfter   = "after"
	holdKeyKept    = "kept"
	holdBlocked    = "blocked"
	holdDraft      = "draft"
	holdMergeAgent = "agent"                    // CFG_merge's value that lets each review agent merge its PR
	holdFixMain    = "fix-main-"                // the slug prefix of a story fix_main wrote
	holdReopened   = "reconcile\tok (reopened)" // last_event's answer for a story reconcile reopened
	holdBacklog    = "backlog"                  // conduct_epic's answer for the backlog's conductor
	holdConductor  = "conduct-"                 // the start of a conductor's agent name
)

// The project's files the hold rules read, under its folder: EVENTS_LOG and STATE_DIR.
const (
	holdEventsLog = "/.swarm/events.tsv"
	holdStateDir  = "/.swarm/state"
	holdStateAll  = "*" // "${STATE_DIR}"/*: every tab record, no dot names
)

// The events.tsv columns and words the rules read: row[1] is the command, row[2] its target, row[3]
// the pane that logged it; the outcome is eventsoutcome.Outcome's.
const (
	holdColCommand = 1
	holdColTarget  = 2
	holdColPane    = 3
	holdEvStory    = "story"
	holdEvReview   = "review"
	holdEvMerge    = "merge"
	holdEvOK       = "ok"
	holdNoPane     = "-"
)

// BlockingLeads' line, around the lead story's slug and the slugs it blocks.
const (
	holdBlocksHead = "also: lead "
	holdBlocksMid  = " blocks"
)

// holdPlainSlug is lead_held's `[[ $p =~ ^[a-z0-9-]+$ ]]`: a story or epic slug, not a hand step.
var holdPlainSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// merge_refused's two awk patterns over the last merge outcome: a hold or a merge left unconfirmed,
// and a PR handed to the user or the lead. The . in "user.s" matches any byte, as awk's does.
var (
	holdRefusedStart = regexp.MustCompile(`^(held:|unconfirmed)`)
	holdRefusedText  = regexp.MustCompile(`the user merges it|waits on the user.s merge|check it by hand|with no ticket`)
)

// HoldsDeps is what the hold rules read. Graph reads the board's front matter, its folders, its
// dependency lists and, through Graph.Reader.Store, events.tsv and the tab records under
// Graph.Reader.ProjectDir. AgentKinds is the frame's AGENT_KINDS, the kinds an agent builds,
// space-separated. Merge is the board's merge setting, CFG_merge.
//
// The funcs are the reads bash calls across bin/lib:
//   - OneOffStarted is one_off_started <slug>: a one-off's build has begun (ReadyDeps.OneOffStarted);
//   - IsEscalated is is_escalated <file>: a ready lead story with escalated_from:;
//   - LastEvent is last_event <slug>: its last events.tsv line's command, a tab and its outcome;
//   - StoryPRs is story_prs <file>: the URLs its prs: lists;
//   - CostsTag is costs_tag <file>: " (costs money)" when a PR it lists waits for the user's merge;
//   - ConductEpic is conduct_epic <agent name>: the epic a conductor is for, backlog for the backlog's;
//   - NoAgentGranted is no_agent_granted <slug>: the agreed HLD over the story grants merge.
type HoldsDeps struct {
	Graph      graph.Graph
	AgentKinds string
	Merge      string

	OneOffStarted  func(slug string) (bool, error)
	IsEscalated    func(file string) (bool, error)
	LastEvent      func(slug string) (string, error)
	StoryPRs       func(file string) ([]string, error)
	CostsTag       func(file string) (string, error)
	ConductEpic    func(name string) (string, error)
	NoAgentGranted func(slug string) (bool, error)
}

// BlockingLeads is `blocking_leads`: an "also: lead <slug> blocks <slugs>" line for each story, in
// board order, of a kind no agent builds (agentKind fails, so kind: lead or a typo) that is ready, or
// blocked by hand (no depends_on), and that a blocked story an agent builds names in its depends_on
// (graph.StoryDeps): the lead's own work that holds an agent's story up. The blocked stories follow
// in board order. An escalated lead story (IsEscalated) and one with after: are left out, and neither
// story may sit in an epic the user holds (EpicHeld). When a blocked story's depends_on cannot be
// read, it gives no line at all, as bash's one start of the binary for them failing does.
func (d HoldsDeps) BlockingLeads() ([]string, error) {
	r := d.holdRun()
	files := r.board(readyStories)
	sts := make([]string, len(files))
	var bfiles, bdeps []string
	for i, f := range files {
		if sts[i] = r.fm(f, readyKeyStatus); sts[i] == holdBlocked {
			bfiles = append(bfiles, f)
		}
	}
	for _, b := range bfiles {
		deps, err := graph.StoryDeps(r.d.Graph.Reader, b)
		if err != nil {
			r.note(err)
			return nil, r.joined()
		}
		bdeps = append(bdeps, deps)
	}
	var lines []string
	n := 0
	for i, f := range files {
		fdeps := ""
		if sts[i] == holdBlocked {
			fdeps, n = bdeps[n], n+1
		}
		if r.getFM(f, holdKeyAfter) != "" || !r.leadCandidate(f, sts[i], fdeps) {
			continue
		}
		slug := readySlug(f)
		blocks := ""
		for k, b := range bfiles {
			if !strings.Contains(" "+bdeps[k]+" ", " "+slug+" ") || !r.agentKind(r.fm(b, readyKeyKind)) ||
				r.epicHeld(b) {
				continue
			}
			blocks += " " + readySlug(b)
		}
		if blocks != "" {
			lines = append(lines, holdBlocksHead+slug+holdBlocksMid+blocks)
		}
	}
	return lines, r.joined()
}

// ByHandBlocked is `by_hand_blocked <story file>`: true for a blocked story with no depends_on
// (graph.StoryDeps holds nothing but spaces): no merge readies it, so only the lead does. A story whose
// deps cannot be read is not one: it is not known to have none.
func (d HoldsDeps) ByHandBlocked(file string) (bool, error) {
	r := d.holdRun()
	if r.fm(file, readyKeyStatus) != holdBlocked {
		return false, r.joined()
	}
	deps, ok := r.storyDeps(file)
	return ok && holdNoDeps(deps), r.joined()
}

// ReopenedReady is `reopened_ready <story file>`: true for a ready story whose last event (LastEvent)
// is reconcile's reopen, after its PR closed unmerged: the lead's to restart, not an agent's.
func (d HoldsDeps) ReopenedReady(file string) (bool, error) {
	r := d.holdRun()
	return r.reopened(file), r.joined()
}

// LeadHeld is `lead_held <story file>`: true for a blocked story no agent can move until the lead
// acts. That is one blocked by hand (ByHandBlocked), or one whose every open depends_on
// (Graph.OpenDeps) is the lead's: a word that is not a plain slug (a hand step), a story of a kind no
// agent builds, a ready story reconcile reopened (ReopenedReady), a story on a depends_on cycle back to
// one already walked (no merge can break it), or an agent's story that is itself LeadHeld, so a chain
// of agent stories under a lead story waits too. A blocked story under the lead's hold (swarm.sh hold
// --lead, until hold --release) is held, and so is one whose open depends_on is a ready story under it.
// An open dependency that is an epic is the lead's when every open story of it is, by the same test,
// so a story under an epic with only lead work left waits too; an epic with no open story, or a slug
// with neither a story nor an epic file, is an agent's work. A story whose deps cannot be read is not held: it stays an agent's work, so no
// epic ends on a read that failed.
func (d HoldsDeps) LeadHeld(file string) (bool, error) {
	r := d.holdRun()
	return r.leadHeld(file, ""), r.joined()
}

// AgentWorkLeft is `agent_work_left <epic>`: true while a story of <epic> (- for the stories with no
// epic, the backlog's) of a kind an agent builds is still an agent's. That is one ready, unless
// reconcile reopened it (ReopenedReady) or the lead holds it (swarm.sh hold --lead, until hold
// --release: no conductor starts it); one blocked and not LeadHeld; or one in review that a review
// agent has still to act on (ReviewAgentOwns). A fix-main story with no epic counts only for the group
// whose conductor started it (FixMainOwner), once its build has started (OneOffStarted), in any status
// until its PR merges; one not started yet is nobody's. It stops at the first such story.
func (d HoldsDeps) AgentWorkLeft(epic string) (bool, error) {
	r := d.holdRun()
	return r.workLeft(epic, false) > 0, r.joined()
}

// AgentWorkCount is `agent_work_left <epic> count`: how many stories AgentWorkLeft counts for <epic>.
func (d HoldsDeps) AgentWorkCount(epic string) (int, error) {
	r := d.holdRun()
	return r.workLeft(epic, true), r.joined()
}

// ReviewStories is a "<slug> <epic>" line, - for no epic, as BoardReady gives them, for each story in
// review that a review agent has still to act on (AgentWorkLeft's review rule, ReviewAgentOwns), in
// board order. Only an active epic's stories and the backlog's count, of a kind an agent builds, and
// no fix-main story with no epic: its owner's conductor counts it through AgentWorkLeft, and next names
// it first. A conductor must run for each group named, as only a conductor starts a review agent.
func (d HoldsDeps) ReviewStories() ([]string, error) {
	r := d.holdRun()
	group := map[string]string{}
	var review []string
	for _, f := range r.board(readyStories) {
		if r.fm(f, readyKeyStatus) != readyReview || !r.agentKind(r.fm(f, readyKeyKind)) {
			continue
		}
		e := r.fm(f, readyKeyEpic)
		switch {
		case e == "" && strings.HasPrefix(readySlug(f), holdFixMain):
			continue
		case e == "":
			e = readyNoEpic
		case r.quietFM(r.ready.item(readyEpics, e), readyKeyStatus) != readyActive:
			continue
		}
		group[f] = e
		review = append(review, f)
	}
	var owned, out []string
	if len(review) > 0 {
		owned = r.reviewOwns(review)
	}
	for _, f := range review {
		if slices.Contains(owned, f) {
			out = append(out, readySlug(f)+" "+group[f])
		}
	}
	return out, r.joined()
}

// FixMainOwner is `fix_main_owner <slug>`: the group (an epic, or - for the backlog) whose conductor
// started fix-main story <slug>. That is the pane of its last story line in events.tsv whose outcome
// starts ok, named in a tab record (a "<pane> <name>" line of a file under .swarm/state, the last such
// line of the files in name order) as a conductor, conduct-<name>, whose epic ConductEpic gives. It is
// "" when the lead or an unknown pane started it, or events.tsv names no pane.
func (d HoldsDeps) FixMainOwner(slug string) (string, error) {
	r := d.holdRun()
	return r.fixMainOwner(slug), r.joined()
}

// NoteGroup is `note_group <slug> <epic>`: the group a note about story <slug> goes to: <epic>, - for
// none, or for a fix-main story its owner's (FixMainOwner) when one is known, since that conductor
// started it.
func (d HoldsDeps) NoteGroup(slug, epic string) (string, error) {
	r := d.holdRun()
	o := ""
	if strings.HasPrefix(slug, holdFixMain) {
		o = r.fixMainOwner(slug)
	}
	switch {
	case o != "":
		return o, r.joined()
	case epic != "":
		return epic, r.joined()
	}
	return readyNoEpic, r.joined()
}

// ReviewAgentOwns is `review_agent_owns <story file>...`: each of these stories in review that a review
// agent has still to act on: the kept ones first, then the rest, each in the order given. A story with
// several PRs (StoryPRs) is the lead's, kept or not: no review agent acts on it. Otherwise it is one a
// close kept unreviewed (kept:) with one PR, which waits for its review agent, or one its review agent
// merges next, under merge = agent or an HLD merge grant (NoAgentGranted), unless it costs money
// (CostsTag) or swarm.sh merge has handed it to the user or the lead since its last review
// (MergeRefused).
func (d HoldsDeps) ReviewAgentOwns(files []string) ([]string, error) {
	r := d.holdRun()
	return r.reviewOwns(files), r.joined()
}

// MergeRefused is `merge_refused <slug>`: true when the last merge line for <slug> in events.tsv after
// its last review line whose outcome starts ok hands the PR to the user or the lead: a hold (held:,
// costs money or a protected path), a merge left unconfirmed, the epic guard with no ticket, a check by
// hand or a PR that waits on the user's merge. Every other outcome is still the review agent's, and a
// new review clears it. Outcomes are read without their key=value tail (eventsoutcome.Outcome).
func (d HoldsDeps) MergeRefused(slug string) (bool, error) {
	r := d.holdRun()
	return r.mergeRefused(slug), r.joined()
}

// EpicHeld is `epic_held <story file>`: true when the story's epic is later or draft: the user has not
// started it. A story with no epic, or whose epic file is gone, is not held.
func (d HoldsDeps) EpicHeld(file string) (bool, error) {
	r := d.holdRun()
	return r.epicHeld(file), r.joined()
}

// holdRun is one rule's call: the reads' errors, and events.tsv's bytes, rows and lead holds, read at
// most once.
type holdRun struct {
	d          HoldsDeps
	ready      *readyRun // the front-matter and board reads ready.go already has
	errs       []error
	data       []byte
	events     [][]string
	leads      map[string]bool
	eventsRead bool
}

func (d HoldsDeps) holdRun() *holdRun {
	return &holdRun{d: d, ready: ReadyDeps{Graph: d.Graph, AgentKinds: d.AgentKinds}.readyRun()}
}

func (r *holdRun) note(err error) {
	if err != nil {
		r.errs = append(r.errs, err)
	}
}

func (r *holdRun) joined() error { return errors.Join(append(r.errs, r.ready.joined())...) }

func (r *holdRun) fm(file, key string) string      { return r.ready.fm(file, key) }
func (r *holdRun) board(dir string) []string       { return r.ready.board(dir) }
func (r *holdRun) agentKind(kind string) bool      { return r.ready.agentKind(kind) }
func (r *holdRun) storyFile(slug string) string    { return r.ready.item(readyStories, slug) }
func (r *holdRun) quietFM(file, key string) string { return r.ready.quietFM(file, key) }
func (r *holdRun) eventsPath() string              { return r.d.Graph.Reader.ProjectDir + holdEventsLog }
func (r *holdRun) stateDir() string                { return r.d.Graph.Reader.ProjectDir + holdStateDir }
func holdNoDeps(deps string) bool                  { return strings.ReplaceAll(deps, " ", "") == "" }
func holdHas(list, word string) bool               { return strings.Contains(" "+list+" ", " "+word+" ") }

// getFM is `$(get_fm <file> <key>)`: frontmatter's GetFM with its trailing newlines dropped.
func (r *holdRun) getFM(file, key string) string {
	out, _, err := r.d.Graph.Reader.GetFM(file, key)
	r.note(err)
	return strings.TrimRight(string(out), "\n")
}

// storyDeps is `deps="$(item_deps <file>)"`: graph.StoryDeps, and ok false when it fails.
func (r *holdRun) storyDeps(file string) (string, bool) {
	deps, err := graph.StoryDeps(r.d.Graph.Reader, file)
	r.note(err)
	return deps, err == nil
}

// holdWords is `for p in ${list}`: list split on spaces, tabs and newlines, as bash's IFS splits it.
func holdWords(list string) []string {
	return strings.FieldsFunc(list, func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' })
}

// leadCandidate is blocking_leads' case over the story file f, its status st and its deps: a ready
// story no agent builds, not escalated nor in a held epic, or a blocked one with no depends_on of a
// kind no agent builds and not in a held epic.
func (r *holdRun) leadCandidate(f, st, deps string) bool {
	switch st {
	case readyReady:
		if r.agentKind(r.fm(f, readyKeyKind)) {
			return false
		}
		esc, err := r.d.IsEscalated(f)
		r.note(err)
		return !esc && !r.epicHeld(f)
	case holdBlocked:
		return holdNoDeps(deps) && !r.agentKind(r.fm(f, readyKeyKind)) && !r.epicHeld(f)
	}
	return false
}

func (r *holdRun) reopened(file string) bool {
	if r.fm(file, readyKeyStatus) != readyReady {
		return false
	}
	last, err := r.d.LastEvent(readySlug(file))
	r.note(err)
	return last == holdReopened
}

// leadHeld is lead_held <file> <seen>: seen is the slugs walked so far, space-separated, file's own
// added before its deps are read.
func (r *holdRun) leadHeld(file, seen string) bool {
	seen += " " + readySlug(file)
	if r.fm(file, readyKeyStatus) != holdBlocked {
		return false
	}
	if r.leadHolds(file) {
		return true
	}
	deps, ok := r.storyDeps(file)
	if !ok {
		return false
	}
	if holdNoDeps(deps) {
		return true
	}
	open, err := r.d.Graph.OpenDeps(deps)
	r.note(err)
	if open == "" {
		return false
	}
	for _, p := range holdWords(open) {
		if !holdPlainSlug.MatchString(p) || holdHas(seen, p) {
			continue
		}
		f := r.storyFile(p)
		switch {
		case r.d.Graph.Reader.Store.IsFile(f):
			if !r.depLeads(f, seen) {
				return false
			}
		case !r.epicLeads(p, seen):
			return false
		}
	}
	return true
}

// depLeads is leadHeld's test of one open story f on the walk: the lead's when no agent builds it,
// reconcile reopened it, the lead holds it, or it is itself leadHeld.
func (r *holdRun) depLeads(f, seen string) bool {
	if !r.agentKind(r.fm(f, readyKeyKind)) || r.reopened(f) || r.heldReady(f) {
		return true
	}
	return r.leadHeld(f, seen)
}

// epicLeads is leadHeld's test of an open depends_on with no story file: the lead's only when it is an
// epic with an open story on the board and every open story of it not already walked passes depLeads.
// An epic with no open story (one not yet planned, or split into child epics), a slug with no epic
// file, or stories that cannot be listed stay an agent's work.
func (r *holdRun) epicLeads(epic, seen string) bool {
	if !r.d.Graph.Reader.Store.IsFile(r.ready.item(readyEpics, epic)) {
		return false
	}
	stories, err := r.d.Graph.EpicStories(epic)
	r.note(err)
	if err != nil {
		return false
	}
	seen += " " + epic
	found := false
	for _, f := range stories {
		open, err := r.d.Graph.OpenItem(f)
		r.note(err)
		if !open {
			continue
		}
		found = true
		if !holdHas(seen, readySlug(f)) && !r.depLeads(f, seen) {
			return false
		}
	}
	return found
}

// workLeft is agent_work_left's count for epic; without count it stops at the first story it counts.
func (r *holdRun) workLeft(epic string, count bool) int {
	n := 0
	var review []string
	for _, f := range r.board(readyStories) {
		slug, e := readySlug(f), r.fm(f, readyKeyEpic)
		if !r.agentKind(r.fm(f, readyKeyKind)) {
			continue
		}
		if strings.HasPrefix(slug, holdFixMain) && e == "" {
			started, err := r.d.OneOffStarted(slug)
			r.note(err)
			if !started || r.fixMainOwner(slug) != epic {
				continue
			}
		} else {
			if e == "" {
				e = readyNoEpic
			}
			if e != epic {
				continue
			}
			switch r.fm(f, readyKeyStatus) {
			case readyReady:
				if r.reopened(f) || r.leadHolds(f) {
					continue
				}
			case holdBlocked:
				if r.leadHeld(f, "") {
					continue
				}
			case readyReview:
				review = append(review, f) // read after the loop, in one reviewOwns
				continue
			default:
				continue
			}
		}
		if n++; !count {
			return n
		}
	}
	if len(review) > 0 {
		for range r.reviewOwns(review) {
			if n++; !count {
				return n
			}
		}
	}
	return n
}

func (r *holdRun) fixMainOwner(slug string) string {
	pane := ""
	for _, row := range r.eventRows() {
		if holdCol(row, holdColCommand) == holdEvStory && holdCol(row, holdColTarget) == slug &&
			strings.HasPrefix(eventsoutcome.Outcome(row), holdEvOK) {
			pane = holdCol(row, holdColPane)
		}
	}
	if pane == "" || pane == holdNoPane {
		return ""
	}
	name := r.paneName(pane)
	if !strings.HasPrefix(name, holdConductor) {
		return ""
	}
	e, err := r.d.ConductEpic(name)
	if err != nil {
		r.note(err)
		return ""
	}
	if e == holdBacklog {
		return readyNoEpic
	}
	return e
}

// paneName is fix_main_owner's awk over "${STATE_DIR}"/*: the second word of the last two-word line,
// across the files in name order, whose first word is pane. Words are split on spaces and tabs, as
// awk's default FS splits them. A file that cannot be read gives no line, as awk's 2>/dev/null drops
// its message, and so does a folder there.
func (r *holdRun) paneName(pane string) string {
	st := r.d.Graph.Reader.Store
	files, _ := st.Glob(r.stateDir(), holdStateAll)
	name := ""
	for _, f := range files {
		if !st.IsFile(f) {
			continue
		}
		data, err := st.ReadFile(f)
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(data), "\n") {
			w := strings.FieldsFunc(l, func(c rune) bool { return c == ' ' || c == '\t' })
			if len(w) == 2 && w[0] == pane {
				name = w[1]
			}
		}
	}
	return name
}

func (r *holdRun) reviewOwns(files []string) []string {
	var out, owns []string
	for _, f := range files {
		prs, err := r.d.StoryPRs(f)
		r.note(err)
		if len(prs) > 1 {
			continue
		}
		if r.getFM(f, holdKeyKept) != "" {
			if len(prs) == 1 {
				out = append(out, f)
			}
			continue
		}
		owns = append(owns, f)
	}
	for _, f := range owns {
		slug := readySlug(f)
		if r.d.Merge != holdMergeAgent {
			granted, err := r.d.NoAgentGranted(slug)
			r.note(err)
			if !granted {
				continue
			}
		}
		tag, err := r.d.CostsTag(f)
		r.note(err)
		if tag == "" && !r.mergeRefused(slug) {
			out = append(out, f)
		}
	}
	return out
}

func (r *holdRun) mergeRefused(slug string) bool {
	m := ""
	for _, row := range r.eventRows() {
		if holdCol(row, holdColTarget) != slug {
			continue
		}
		switch out := eventsoutcome.Outcome(row); holdCol(row, holdColCommand) {
		case holdEvReview:
			if strings.HasPrefix(out, holdEvOK) {
				m = ""
			}
		case holdEvMerge:
			m = out
		}
	}
	return holdRefusedStart.MatchString(m) || holdRefusedText.MatchString(m)
}

func (r *holdRun) epicHeld(file string) bool {
	e := r.fm(file, readyKeyEpic)
	if e == "" {
		return false
	}
	switch r.quietFM(r.ready.item(readyEpics, e), readyKeyStatus) {
	case readyLater, holdDraft:
		return true
	}
	return false
}

// eventRows is events.tsv's rows (FrontEventRows), read once; a file that cannot be read has none, as
// awk's 2>/dev/null reads it.
func (r *holdRun) eventRows() [][]string {
	r.readEvents()
	return r.events
}

// leadHolds is true when the story file's slug is under the lead's hold (hold.Leads over events.tsv):
// its last lead or released hold line is a lead one. An events.tsv that cannot be read holds nothing,
// so the story stays an agent's work and no epic ends on a read that failed.
func (r *holdRun) leadHolds(file string) bool {
	r.readEvents()
	if r.leads == nil {
		r.leads = map[string]bool{}
		for _, h := range hold.Leads(r.data) {
			r.leads[h.Slug] = true
		}
	}
	return r.leads[readySlug(file)]
}

// heldReady is true for a ready story under the lead's hold (leadHolds): no conductor starts it, so a
// story blocked on it waits on the lead.
func (r *holdRun) heldReady(file string) bool {
	return r.fm(file, readyKeyStatus) == readyReady && r.leadHolds(file)
}

// readEvents reads events.tsv once, into data and its rows.
func (r *holdRun) readEvents() {
	if !r.eventsRead {
		r.eventsRead = true
		r.data, _ = r.d.Graph.Reader.Store.ReadFile(r.eventsPath())
		r.events = FrontEventRows(r.data)
	}
}

// holdCol is awk's $<i+1>: the row's column i, or "" past its end.
func holdCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}
