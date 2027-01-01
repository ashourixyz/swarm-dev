// Package stalls decides what swarm.sh stalls lists: the work that waits on nobody. Its input is the
// board, events.tsv, the findings files, the open story PRs, herdr's conductors and the review agents
// (reviewidle.go), as cmd/swarm reads them; it reads nothing itself. Each stall is one line, in the forms next's idle: lines and wait
// --lead's unmerged: line take, with its age before the exit:
//
//	idle: <slug> is ready with no build, for <age>, exit: <exit>
//	idle: <slug> is blocked but every story it depends on has merged, for <age>, exit: swarm.sh unblock
//	idle: <slug> is blocked by its epic's dependency <epic>, for <age>, exit: swarm.sh finish <epic>
//	idle: epic <epic> has no stories left, for <age>, exit: swarm.sh finish <epic>
//	unmerged: <slug> <PR URL>, for <age>, exit: <exit>
//	idle: conductor <name> is idle with <slug>[, <slug>...] startable, for <age>, exit: swarm.sh tell <name> note <file>
//	idle: <slug>'s step-up failed to start, for <age>, exit: swarm.sh step-up --resume <slug>
//	review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>
//	unread-note: <conductor> (note <age> old, not read), exit: swarm.sh close <conductor>, then swarm.sh conduct <epic>|--backlog
//
// With --ready it lists the PRs that wait only on a merge in their place (ready.go).
package stalls

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// AgentKinds are the story kinds an agent builds, as bin/lib/build.sh's AGENT_KINDS lists them. A
// story with no kind: is one too, as touches_rows.py's --idle counts it.
var AgentKinds = []string{"", "code", "docs", "chore"}

// readies are the events that put a story back to ready, or may have, as touches_rows.py's READIES.
var readies = []string{"unblock", "reset", "reset:held", "reconcile", "close"}

// The board's words this package reads.
const (
	statusReady   = "ready"
	statusBlocked = "blocked"
	statusReview  = "review"
	statusDone    = "done"
	statusActive  = "active"
	statusSplit   = "split" // an epic /plan-epic split into child epics
	kindLead      = "lead"
	backlog       = "backlog"
	conductPrefix = "conduct-"
	legacyBacklog = "conduct-backlog" // the backlog conductor's name in older logs
	mergeAgent    = "agent"
)

// plainSlug is a depends_on entry a merge can clear: a hand step such as "operator:x" is cleared by
// hand, as open_deps has it.
var plainSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// idleStates are herdr's agent_status values for an agent whose turn has ended, as status reads them.
var idleStates = []string{"idle", "done"}

// Story is one story file as the adapters read it.
type Story struct {
	FM       map[string]string   // its front matter under its state file (touchesrows.Front)
	Entries  []touchesrows.Entry // its touches (touchesrows.Entries)
	Changed  float64             // the newest mtime, epoch seconds, of its file and its state file
	Worktree bool                // its worktree, <checkout>-wt/<slug>, exists
	Branch   bool                // story/<slug> is a branch of its checkout, or that read failed
	PR       *PR                 // its open PR on story/<slug>, or nil when none or not read
	Review   *Review             // its findings file, or nil when it has none
	Costs    string              // its file's costs: (CostsValue), read only for --ready
	StepUp   *StepUp             // its .swarm/briefs/<slug>.step-up marker, or nil when it has none
	Stopped  bool                // its review agent's stop note, .swarm/reviews/<slug>.stop.md, is there
	Briefed  bool                // its review brief, .swarm/briefs/review-<slug>.md, is there
	Findings bool                // its findings file, .swarm/reviews/<slug>.md, is there; read ready or in review
	// FindingsAt and BriefAt are the mtimes, epoch seconds, of its findings file and its review brief,
	// read where Findings and Briefed are; 0 when the file is not there. The brief is written as its
	// review agent starts, so a findings file older than it is an earlier round's.
	FindingsAt, BriefAt float64
	// ReviewAgent is its review agent, read only for a story ReviewCandidates names, or nil.
	ReviewAgent *ReviewAgent
}

// StepUp is a story's .step-up marker, which a step-up writes before it closes the builder and removes
// once the next one starts, as the adapters read it with events.tsv and herdr.
type StepUp struct {
	Failed  bool    // events.tsv's last step-up line of the story is step-up:failed (drive.StepUpLogs)
	Since   float64 // when that run of failures began, epoch seconds
	Running bool    // the swarm.sh on the marker's pid line still runs: the step-up is under way
	Listed  bool    // herdr lists a pane this project opened under the story's builder's name, or could not be read
}

// PR is a story's open pull request.
type PR struct {
	URL, Head   string
	Green       bool // its head's checks are green (green), read only for --ready
	Conflicting bool // gh says it conflicts with its base, read only for --ready
	Draft       bool // it is a draft, read only for --ready
}

// Review is a story's findings file, .swarm/reviews/<slug>.md.
type Review struct {
	Text  string
	MTime float64 // epoch seconds
}

// Agent is one conductor herdr lists in a pane this project opened, not retired.
type Agent struct {
	Name, Status string
}

// Board is everything Lines judges.
type Board struct {
	Now            float64                            // epoch seconds
	QueueMinutes   int                                // queue_minutes
	StallMinutes   int                                // stall_minutes; its default when not positive
	ReviewWait     int64                              // seconds before a review-idle: line; stall_minutes when not positive
	Merge          string                             // the merge setting
	MergeCosts     string                             // the merge_costs setting
	MergeProtected string                             // the merge_protected setting
	Stories        map[string]Story                   // by slug
	Epics          map[string]string                  // each epic's status, by slug
	EpicFM         map[string]map[string]string       // each epic's front matter, by slug
	HLDs           map[string]map[string]string       // each HLD's front matter, by name less .md, read only for --ready
	BaseMerged     map[string]map[string]string       // Carried's merged, read only for --ready
	BaseAccepted   map[string]map[string]string       // Carried's accepted, read only for --ready
	Events         map[touchesrows.EventKey][]float64 // events.tsv's ok lines (touchesrows.OkEvents)
	Reports        map[string]bool                    // epic slug, or "backlog", whose conductor's report file is there
	Backlog        string                             // the backlog conductor's name (conductor_name backlog)
	Conductors     []Agent                            // nil when herdr was not read
	Held           map[string]bool                    // the slugs under the lead's hold (swarm.sh hold --lead)
	// Inboxes is when the oldest note in each conductor's inbox, .swarm/inbox/<name>.md, was written
	// (touchesrows.UnreadSince), epoch seconds, by the conductor's name. A read in progress,
	// <name>.reading.md, is no entry.
	Inboxes map[string]float64
}

// Lines is every stall on b, one line each: the blocked stories, the epics with no stories left, the
// passed reviews nobody handed on, the failed step-ups, the idle review agents with no review file,
// the conductors with an unread note (by name), then the ready stories with no build, each group by
// slug, and an idle conductor's line in place of the ready lines of the stories it could start.
func Lines(b Board) []string {
	slugs := b.slugs()
	var out []string
	for _, s := range slugs {
		out = append(out, blockedLines(b, s)...)
	}
	for _, e := range b.epicSlugs() {
		if l, ok := emptyEpicLine(b, e); ok {
			out = append(out, l)
		}
	}
	for _, s := range slugs {
		if l, ok := unmergedLine(b, s); ok {
			out = append(out, l)
		}
	}
	for _, s := range slugs {
		if l, ok := stepUpLine(b, s); ok {
			out = append(out, l)
		}
	}
	out = append(out, ReviewIdleLines(b)...)
	out = append(out, unreadLines(b)...)
	return append(out, readyLines(b, slugs)...)
}

// unreadLines are the lines for each running conductor, of an epic on the board or the backlog,
// whose inbox holds a note past touchesrows.UnreadNoteMinutes, sorted by name. The age runs from its
// oldest note, and the exit is its restart (touchesrows.UnreadRestart).
func unreadLines(b Board) []string {
	var out []string
	for _, e := range append(b.epicSlugs(), "") {
		c := b.Conductor(e)
		if since, ok := b.unread(c); ok {
			out = append(out, fmt.Sprintf("unread-note: %s (note %s old, not read), exit: %s", c, Age(b.Now-since),
				touchesrows.UnreadRestart(c, e)))
		}
	}
	sort.Strings(out)
	return out
}

// unread is when the oldest note in the inbox of the conductor named name was written, and whether
// it is past touchesrows.UnreadNoteMinutes: false for no conductor ("") or no inbox.
func (b Board) unread(name string) (float64, bool) {
	since, ok := b.Inboxes[name]
	return since, name != "" && ok && touchesrows.UnreadOver(since, b.Now)
}

// stepUpLine is the line for a ready story an agent builds, not held (held_by:, or the lead's hold,
// under which step-up refuses it), whose step-up closed its builder and failed to start the next: its marker is there, events.tsv's last step-up line of it is
// step-up:failed, the swarm.sh that wrote the marker no longer runs, and herdr lists no builder of it.
// The age runs from the first failure of the run. The exit starts the rung from the marker.
func stepUpLine(b Board, slug string) (string, bool) {
	st := b.Stories[slug]
	u := st.StepUp
	if u == nil || !u.Failed || u.Running || u.Listed || st.FM["status"] != statusReady || !agentBuilt(st.FM) || st.FM["held_by"] != "" || b.Held[slug] {
		return "", false
	}
	return fmt.Sprintf("idle: %s's step-up failed to start, for %s, exit: swarm.sh step-up --resume %s", slug, Age(b.Now-u.Since), slug), true
}

// blockedLines are the lines for a blocked story whose depends_on lists something and every entry of
// it is a plain slug with no open story or epic on the board (open_deps gives none). While its epic's
// depends_on (EpicDeps) has nothing open either, swarm.sh unblock readies it: one unblock line.
// Otherwise unblock leaves it blocked, so it gets no unblock line, and a line for each open entry
// that is an epic with no stories left (emptyEpic), whose finish lets it go. Either age runs from the
// newest ok merge line of its own dependencies, else from its own file's last change.
func blockedLines(b Board, slug string) []string {
	st := b.Stories[slug]
	deps := sortedDeps(st.FM)
	if st.FM["status"] != statusBlocked || len(deps) == 0 {
		return nil
	}
	since := 0.0
	for _, d := range deps {
		if !plainSlug.MatchString(d) || b.Open(d) {
			return nil
		}
		since = max(since, newest(b.Events[touchesrows.EventKey{Command: "merge", Target: d}]))
	}
	if since == 0 {
		since = st.Changed
	}
	age := Age(b.Now - since)
	var held []string
	for _, d := range b.EpicDeps(b.Stories[slug].FM["epic"]) {
		if plainSlug.MatchString(d) && !b.Open(d) {
			continue
		}
		held = append(held, d)
	}
	if len(held) == 0 {
		return []string{fmt.Sprintf("idle: %s is blocked but every story it depends on has merged, for %s, exit: swarm.sh unblock", slug, age)}
	}
	var out []string
	for _, d := range held {
		if b.emptyEpic(d) {
			out = append(out, fmt.Sprintf("idle: %s is blocked by its epic's dependency %s, for %s, exit: swarm.sh finish %s", slug, d, age, d))
		}
	}
	return out
}

// EpicDeps are the depends_on slugs of the epic e, less its parent:, as epic_deps gives them: none for
// no epic ("") or one whose file is gone.
func (b Board) EpicDeps(e string) []string {
	if _, ok := b.Epics[e]; e == "" || !ok {
		return nil
	}
	parent := slugList(b.EpicFM[e]["parent"])
	var out []string
	for _, d := range slugList(b.EpicFM[e]["depends_on"]) {
		if !slices.Contains(parent, d) {
			out = append(out, d)
		}
	}
	return out
}

// Open reports whether slug is a story on the board that is not done, or an open epic (epicOpen).
func (b Board) Open(slug string) bool {
	if st, ok := b.Stories[slug]; ok && st.FM["status"] != statusDone {
		return true
	}
	return b.EpicOpen(slug)
}

// EpicOpen is Open for an epic alone, whatever story shares its slug.
func (b Board) EpicOpen(slug string) bool { return b.epicOpen(slug, nil) }

// epicOpen reports whether slug is an open epic, as open_item reads one: its file is there and not
// done; a split epic only while a child epic (parent: slug) is open, with seen the split epics
// already walked so a parent: cycle ends; and not an active epic whose only open stories are after:
// lead stories (afterOnly).
func (b Board) epicOpen(slug string, seen []string) bool {
	status, ok := b.Epics[slug]
	switch {
	case !ok || status == statusDone:
		return false
	case status == statusSplit:
		seen = append(slices.Clone(seen), slug)
		for _, c := range b.epicSlugs() {
			if !slices.Contains(seen, c) && strings.Join(slugList(b.EpicFM[c]["parent"]), " ") == slug && b.epicOpen(c, seen) {
				return true
			}
		}
		return false
	}
	return !b.afterOnly(slug)
}

// afterOnly reports whether an active epic counts as done to open_item, as epic_after_only has it:
// no story that counts in it (counts) is open, an after: lead story of it is on the board, and its
// stories were planned (Planned).
func (b Board) afterOnly(epic string) bool {
	if b.Epics[epic] != statusActive {
		return false
	}
	after := false
	for _, st := range b.Stories {
		if st.FM["epic"] != epic {
			continue
		}
		if waitsOnEpic(st.FM) {
			after = true
		} else if st.FM["status"] != statusDone {
			return false
		}
	}
	return after && b.Planned(epic)
}

// Planned reports whether stories were planned for epic: one counts in it on the board (counts), or
// a conductor ran for it (an ok conduct line, or its report file). epic_planned reads the board's
// history in place of the conductor, which stalls does not read.
func (b Board) Planned(epic string) bool {
	for _, st := range b.Stories {
		if st.FM["epic"] == epic && !waitsOnEpic(st.FM) {
			return true
		}
	}
	return len(b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}]) > 0 || b.Reports[epic]
}

// waitsOnEpic reports whether a story waits on its own epic, as waits_on_epic reads its front matter:
// kind lead, and after: names its epic. Such a story does not count in the epic.
func waitsOnEpic(fm map[string]string) bool {
	return fm["epic"] != "" && fm["kind"] == kindLead && slices.Contains(slugList(fm["after"]), fm["epic"])
}

// emptyEpic reports whether epic is active with no story on the board whose epic: names it (an
// after: lead story too, which finish would leave waiting), no child epic (parent: epic) and an ok
// conduct line for it, so its stories were planned and have all left: swarm.sh finish takes it
// off the board. The conductor is the proof that it was planned, since an active epic nobody planned
// yet has no stories either.
func (b Board) emptyEpic(epic string) bool {
	if b.Epics[epic] != statusActive {
		return false
	}
	for _, st := range b.Stories {
		if st.FM["epic"] == epic {
			return false
		}
	}
	for _, c := range b.epicSlugs() {
		if slices.Contains(slugList(b.EpicFM[c]["parent"]), epic) {
			return false
		}
	}
	return len(b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}]) > 0
}

// emptyEpicLine is the line for an epic with no stories left (emptyEpic). Its age runs from its
// conductor's newest ok conduct or report line, the nearest events.tsv has to when its last story
// left, since its lines do not name a story's epic.
func emptyEpicLine(b Board, epic string) (string, bool) {
	if !b.emptyEpic(epic) {
		return "", false
	}
	since := max(newest(b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}]),
		newest(b.Events[touchesrows.EventKey{Command: "report", Target: epic}]))
	return fmt.Sprintf("idle: epic %s has no stories left, for %s, exit: swarm.sh finish %s", epic, Age(b.Now-since), epic), true
}

// epicSlugs is every epic on the board, sorted.
func (b Board) epicSlugs() []string {
	out := make([]string, 0, len(b.Epics))
	for e := range b.Epics {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// unmergedLine is the line for a ready story an agent builds, not kept, whose open PR's head has a
// passed review (its findings file names the head, has a ## Findings section and no head moved:
// line) queue_minutes or more ago: nobody merged it or handed it on (swarm.sh review sets it in
// review). The exit hands it on with swarm.sh review, then under merge = agent merges it, after a
// triage when the findings list any.
func unmergedLine(b Board, slug string) (string, bool) {
	st := b.Stories[slug]
	if st.FM["status"] != statusReady || !agentBuilt(st.FM) || st.FM["kept"] != "" || st.PR == nil || st.Review == nil ||
		!review.Pass(st.Review.Text, st.PR.Head, review.Bases{}) || b.Now-st.Review.MTime < b.queue() {
		return "", false
	}
	exit := "swarm.sh review " + slug + " --head " + st.PR.Head + " " + st.PR.URL
	if b.Merge == mergeAgent {
		// swarm.sh merge takes only a story in review, so the hand-on comes first.
		exit += ", then swarm.sh merge --head " + st.PR.Head + " " + st.PR.URL
	}
	if FindingsOpen(st.Review.Text) {
		exit = "triage .swarm/reviews/" + slug + ".md, then " + exit + " once every finding is declined"
	}
	return fmt.Sprintf("unmerged: %s %s, for %s, exit: %s", slug, st.PR.URL, Age(b.Now-st.Review.MTime), exit), true
}

// noFindings is a ## Findings line that lists nothing, as findings_open reads it.
var noFindings = regexp.MustCompile(`^(none|no findings)([^a-z]|$)`)

// FindingsOpen reports whether the ## Findings section lists a finding, as findings_open does: a
// line in it with text that, lower-cased and less a leading bullet, does not start none or no
// findings.
func FindingsOpen(text string) bool {
	in := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "## ") {
			in = strings.HasPrefix(l, "## Findings")
			continue
		}
		t := strings.TrimLeft(strings.ToLower(l), "-* ")
		if in && strings.TrimSpace(l) != "" && !noFindings.MatchString(t) {
			return true
		}
	}
	return false
}

// readyLines are the lines for the ready stories with no build past queue_minutes (touches_rows.py
// --idle's second check), but where the story's conductor runs and herdr shows it idle: those stories
// go on one line for the conductor. A conductor with an unread note (unread) gets no such line: each
// of its stories keeps its own, whose exit is the conductor's restart in place of another note.
func readyLines(b Board, slugs []string) []string {
	var lines []string
	byConductor := map[string][]string{}
	oldest := map[string]float64{}
	var order []string
	for _, s := range slugs {
		if !b.startable(s) {
			continue
		}
		epic := b.Stories[s].FM["epic"]
		c := b.Conductor(epic)
		_, unread := b.unread(c)
		if c != "" && !unread && b.idle(c, epic) {
			if _, seen := byConductor[c]; !seen {
				order = append(order, c)
			}
			byConductor[c] = append(byConductor[c], s)
			oldest[c] = max(oldest[c], b.Now-b.since(s))
			continue
		}
		exit := "swarm.sh story --strict " + s
		switch {
		case unread:
			exit = touchesrows.UnreadRestart(c, epic)
		case c != "":
			exit = "swarm.sh tell " + c + " note <file>"
		}
		lines = append(lines, fmt.Sprintf("idle: %s is ready with no build, for %s, exit: %s", s, Age(b.Now-b.since(s)), exit))
	}
	for _, c := range order {
		lines = append(lines, fmt.Sprintf("idle: conductor %s is idle with %s startable, for %s, exit: swarm.sh tell %s note <file>",
			c, strings.Join(byConductor[c], ", "), Age(oldest[c]), c))
	}
	return lines
}

// startable reports whether a ready story next would build has had no build start for queue_minutes:
// an agent's kind, no held_by:, no lead's hold (Held), no epic or an active one, no build started (no
// worktree, no ok story line since it went ready), no story/<slug> branch and no open PR read for it, ready past queue_minutes, and clashing with no
// running build (Clash).
func (b Board) startable(slug string) bool {
	st := b.Stories[slug]
	epic := st.FM["epic"]
	if st.FM["status"] != statusReady || !agentBuilt(st.FM) || st.FM["held_by"] != "" || b.Held[slug] || b.Started(slug) || st.Branch || st.PR != nil ||
		epic != "" && b.Epics[epic] != statusActive || b.Now-b.since(slug) < b.queue() {
		return false
	}
	return b.Clash(slug) == ""
}

// Clash is the first story, by slug, whose running build (a story in review, or one whose build started)
// clashes by part with slug, or "" for none. Neither of the two may depend on the other.
func (b Board) Clash(slug string) string {
	st := b.Stories[slug]
	mine := touchesrows.Deps(st.FM)
	for _, other := range b.slugs() {
		o := b.Stories[other]
		if other == slug || mine[other] || touchesrows.Deps(o.FM)[slug] ||
			o.FM["status"] != statusReview && !b.Started(other) {
			continue
		}
		if clashes(st.Entries, o.Entries) {
			return other
		}
	}
	return ""
}

// clashes reports whether any entry of a overlaps any entry of b.
func clashes(a, b []touchesrows.Entry) bool {
	for _, x := range a {
		for _, y := range b {
			if touchesrows.Overlap(x, y) {
				return true
			}
		}
	}
	return false
}

// since is when slug last went ready: the newest of its files' change and its readies events.
func (b Board) since(slug string) float64 {
	t := b.Stories[slug].Changed
	for _, c := range readies {
		t = max(t, newest(b.Events[touchesrows.EventKey{Command: c, Target: slug}]))
	}
	return t
}

// Started reports whether slug's build began: its worktree exists, or an ok story line came since it
// went ready.
func (b Board) Started(slug string) bool {
	if b.Stories[slug].Worktree {
		return true
	}
	since := b.since(slug)
	return slices.ContainsFunc(b.Events[touchesrows.EventKey{Command: "story", Target: slug}],
		func(t float64) bool { return t >= since })
}

// Conductor is the name of the conductor running for epic ("" for the backlog), else "": an ok
// conduct line with no close of its agent or report line since, and no report file, as
// touches_rows.py's conductor reads them.
func (b Board) Conductor(epic string) string {
	key, target, name := epic, epic, report.AgentName(conductPrefix+epic)
	names := []string{name}
	if epic == "" {
		key, target, name = backlog, "--backlog", b.backlogName()
		names = []string{name, legacyBacklog}
	}
	if b.Reports[key] {
		return ""
	}
	starts := b.Events[touchesrows.EventKey{Command: "conduct", Target: target}]
	if len(starts) == 0 {
		return ""
	}
	start := newest(starts)
	ends := slices.Clone(b.Events[touchesrows.EventKey{Command: "report", Target: key}])
	for k, ts := range b.Events {
		cmd, _, _ := strings.Cut(k.Command, ":")
		if cmd == "close" && slices.Contains(names, report.AgentName(k.Target)) {
			ends = append(ends, ts...)
		}
	}
	if slices.ContainsFunc(ends, func(t float64) bool { return t >= start }) {
		return ""
	}
	return name
}

// backlogName is the backlog conductor's name, or the older logs' when the frame gave none.
func (b Board) backlogName() string {
	if b.Backlog != "" {
		return b.Backlog
	}
	return legacyBacklog
}

// idle reports whether herdr lists the conductor of epic ("" for the backlog), named name, in one
// of idleStates.
func (b Board) idle(name, epic string) bool {
	return slices.ContainsFunc(b.Conductors, func(a Agent) bool {
		return slices.Contains(idleStates, a.Status) && b.Conducts(a.Name, name, epic)
	})
}

// Conducts reports whether agent, a name herdr lists, is the conductor of epic ("" for the backlog),
// named name (Conductor). herdr holds a name cut at report.AgentNameMax characters, so an epic's
// conductor is matched to its epic with review.NameSlug over every epic on the board, and the backlog's
// by its name.
func (b Board) Conducts(agent, name, epic string) bool {
	if epic == "" {
		return agent == name
	}
	got, ok := review.NameSlug(agent, conductPrefix, b.epicSlugs())
	return ok && got == epic
}

// queue is queue_minutes in seconds; 30 minutes when it is unset or not positive, as touches_rows.py
// reads an empty one.
func (b Board) queue() float64 {
	if b.QueueMinutes <= 0 {
		return defaultQueueMinutes * secondsPerMinute
	}
	return float64(b.QueueMinutes) * secondsPerMinute
}

// defaultQueueMinutes is queue_minutes' default (bin/settings/*-queue_minutes).
const defaultQueueMinutes = 30

// agentBuilt reports whether an agent builds a story of this front matter's kind.
func agentBuilt(fm map[string]string) bool { return slices.Contains(AgentKinds, fm["kind"]) }

// sortedDeps is a story's depends_on slugs, sorted, less the empty ones touchesrows.Deps keeps.
func sortedDeps(fm map[string]string) []string {
	deps := touchesrows.Deps(fm)
	out := make([]string, 0, len(deps))
	for d := range deps {
		if d != "" {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

// newest is the latest of ts, or 0 for none.
func newest(ts []float64) float64 {
	t := 0.0
	for _, x := range ts {
		t = max(t, x)
	}
	return t
}

// Time units for Age.
const (
	secondsPerMinute = 60
	minutesPerHour   = 60
)

// Age is a span of seconds as a stall line gives it: whole minutes under an hour (45m), else hours
// and minutes (2h05m). A negative span, from a clock behind a file's mtime, is 0m.
func Age(seconds float64) string {
	m := int(max(seconds, 0) / secondsPerMinute)
	if m < minutesPerHour {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh%02dm", m/minutesPerHour, m%minutesPerHour)
}
