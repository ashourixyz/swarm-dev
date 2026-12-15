package noagent

// lines.go is no_agent_lines from bin/lib/lifecycle.sh, rule for rule, with the two functions only it
// reads through: stories_fm's one pass over the board (linesStoriesFM) and no_review_line
// (linesNoReview). Every other read comes in through Deps, so this file builds without the exit and
// busy readers: cmd/swarm/no_agent.go wires them.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// ErrUnchecked is Lines' error when it could not check (the bash's return 2): no herdr list, a list
// whose JSON has no agent list, or a process list that failed. Nothing is printed then.
var ErrUnchecked = errors.New("no-agent lines: could not check")

// The values the lines compare against.
const (
	linesReady      = "ready"
	linesReview     = "review"
	linesMergeAgent = "agent"   // the merge setting under which review agents merge
	linesNone       = "-"       // an epic or repo of none, and an upgrade's scope of every agent
	linesBacklog    = "backlog" // an upgrade's scope for the backlog's agents
	linesReviewName = "review-" // a review agent's name is this and its story's slug
	linesReadme     = "README.md"
	linesItem       = ".md"
	linesFence      = "---"
)

// The paths the lines read under the board and the project.
const (
	linesStories = "/stories"
	linesBriefs  = "/.swarm/briefs/"
	linesReviews = "/.swarm/reviews/"
	linesStepUp  = ".step-up"
	linesHead    = ".head"
	// linesLeadPRs is LEAD_PRS, the open story PRs wait --lead's last heads pass read, and linesPRHeads
	// its stuck: lines' record of when a poll first saw each PR's head: the green case reads both.
	linesLeadPRs = "/.swarm/lead/prs"
	linesPRHeads = "/.swarm/lead/pr-heads"
)

// The green case's words and the heads pass's values it reads.
const (
	linesNoReviewHead = "no-review: "
	linesGreenMid     = " green with no review on "
	linesGreenExit    = ", or tell its conductor to start it"
	linesFindHead     = "head: "                 // a findings file's line naming the head its review read
	linesFindings     = "## Findings"            // a findings file's section a finished review writes
	linesRound        = ".round.md"              // the file beside the findings file a round with findings to fix writes
	linesStartedNote  = " (started "             // a review case line's note for a review agent this poll started again
	linesUnclearNote  = " was cut off mid-start" // a review case line's note for a try that may have sent its brief
	linesMoved        = "head moved:"            // a findings file's line for a head that moved mid-review
	linesMergeable    = "MERGEABLE"
	linesChecksOK     = "green"
	linesShortSha     = 7
	linesMinute       = 60
	linesRowFields    = 7 // story_pr_rows' fields: slug, PR URL, head, mergeable, checks, opened, kept
	linesHeadFields   = 3 // pr-heads' fields the green case reads: slug, head, first seen
	// linesPRsFresh is how old, in seconds, LEAD_PRS may be for the green case to read it: three heads
	// passes at their default 300 s apart.
	linesPRsFresh = 3 * 300
	// linesEventTime is an events.tsv row's time.
	linesEventTime = "2006-01-02T15:04:05Z"
)

// The text of the lines and of stories_fm's warning.
const (
	linesUnread   = "swarm: cannot read "
	linesNoOrigin = "<its repo's origin>"
	linesFallback = ", or the fallback reviewer"
)

// The keys no_agent_lines asks stories_fm for, and linesKeys, all of them in its order.
const (
	linesStatus = "status"
	linesKind   = "kind"
	linesHeld   = "held_for"
	linesKept   = "kept"
	linesEpic   = "epic"
	linesRepo   = "repo"
	linesPRs    = "prs"
)

var linesKeys = []string{linesStatus, linesKind, linesHeld, linesKept, linesEpic, linesRepo, linesPRs}

// Deps is what Lines reads beyond the board's files, each named for the bash it stands for.
type Deps struct {
	Store      iface.Store
	Board      string   // BOARD
	StateDir   string   // BOARD_STATE_DIR, the board's state files
	ProjectDir string   // PROJECT_DIR
	UpgradePID string   // UPGRADE_PID: Upgrade is asked only while it is a file
	Merge      string   // the merge setting (CFG_merge)
	AgentKinds []string // AGENT_KINDS: the kinds an agent builds; an empty kind is code
	// StartsPerReview is STARTS_PER_REVIEW, which a no-review: line's note names.
	StartsPerReview int
	// AgentsOK and Agents are the poll's herdr list (LEAD_AGENTS_OK and LEAD_AGENTS): whether herdr
	// answered, and its JSON.
	AgentsOK bool
	Agents   []byte
	// OwnPanes is own_panes: the panes this project opened.
	OwnPanes func() []string
	// Upgrade is upgrade_holder: its line, `<scope> pid <pid>, log <log>`, and false when none runs.
	Upgrade func() (string, bool)
	// Granted is granted_merge: those of slugs whose agreed HLD grants merge.
	Granted func(slugs []string) []string
	// Events, ReviewEvents and RestartTry are no_agent_events, no_review_events and
	// review_restart_try (events.go) over events.tsv. An error reads as no lines, as the bash's
	// awk 2>/dev/null || true reads it.
	Events       func(stories []Story) ([]Agent, error)
	ReviewEvents func(reviewers []Reviewer) ([]Review, error)
	RestartTry   func(slug string) (Try, error)
	// Theirs is no_agent_theirs: a story in review that is the user's to merge.
	Theirs func(slug, status string, prs []string) bool
	// RepoDir is repo_dir: the checkout of a story's repo:, false when it cannot be found.
	RepoDir func(repo string) (string, bool)
	// BuildExists is build_exists: the story's worktree, story/<slug> or origin/story/<slug> is in src.
	BuildExists func(src, slug string) bool
	// Processes is `ps -A -ww -o pid=,command=`, the list the busy and step-up readers match.
	Processes func() ([]byte, error)
	// StepUpClosed and StepUpRunning are step_up_closed and step_up_running over the story's
	// .step-up marker, the second matching the process list.
	StepUpClosed  func(slug string) bool
	StepUpRunning func(slug string, ps []byte) bool
	// Busy is no_agent_busy: a process answers for the story (a tell pending for slug or name, or a
	// wait-pr or merge on one of urls).
	Busy func(slug, name string, urls []string, ps []byte) bool
	// Exit is no_agent_exit: what the lead does for the story's no-agent: line.
	Exit func(slug string) string
	// Record is `record_event no-agent <slug>`, whose failure the bash ignores.
	Record func(slug string)
	// ReviewPass is review_pass: the story's findings file passes on head.
	ReviewPass func(slug, head string) bool
	// BriefURL is review_brief_url: the PR URL on the first line of the story's review brief, or "".
	BriefURL func(slug string) string
	// ReviewPR is no_review_pr: the PR a review of slug is for when no failed start named one, or "".
	ReviewPR func(slug string, wrote bool, prs []string) string
	// Restart is review_restart: start review-<slug> again on url at try n; false when it started
	// nothing.
	Restart func(slug, url string, n int) bool
	// Origin is `git -C "$(repo_dir <repo>)" remote get-url origin`, false when it fails.
	Origin func(repo string) (string, bool)
	// Now is the poll's time in Unix seconds, and QueueMinutes the queue_minutes setting: how long a
	// green PR's head waits with no review before the green case names it. 0 turns that case off.
	Now          int64
	QueueMinutes int
	// EventsLog is events.tsv, where the green case reads the findings tells.
	EventsLog string
}

// Result is what Lines prints: its lines on stdout, and stories_fm's warnings on stderr, which come
// back with ErrUnchecked too.
type Result struct {
	Lines  []string
	Stderr []string
}

// linesStory is one story's stories_fm values: its slug and each key's value, "" for none.
type linesStory struct {
	slug string
	v    map[string]string
}

// linesData is what the later passes read of a story that passed the first: its status, repo and PRs.
type linesData struct {
	status, repo string
	prs          []string
}

// linesBuilt is a story with a build record: its explaining event ("" for none) and agent names.
type linesBuilt struct {
	slug, ev, name, rname string
	prs                   []string
}

// Lines is no_agent_lines [record]: `no-agent: <slug>, exit: <exit>` for each started story no agent
// works on that is not the user's to move, `step-up failed: <slug>, exit: swarm.sh step-up --resume
// <slug>` for a ready story whose step-up left its marker and runs no more, and no_review_line's
// `no-review:` line for a story with a build record whose review agent never started or went.
//
// A story counts when it is ready, or in review and not kept: (under merge = human, only when its HLD
// grants merge); of a kind an agent builds and not held_for:; and, unless its ready story's .step-up
// marker makes it a step-up line, not in the scope of an upgrade running here. It then needs a build
// record (an ok builder start no close ended, or a worktree or branch for a slug with a start line),
// must not be the user's to merge (Theirs), no pane this project opened may list its builder or
// review agent, and no process may answer for it (Busy). It is printed only when an event explains
// the absence; with record set, a story with none gets its no-agent event so the next poll prints it.
// Under merge = human a review story whose build ended (an ok close after its newest start, the
// handover's close) gets the no-review: line alone. A story that got a no-agent: line gets no
// no-review: line in the same poll. Then linesGreen's green case gives a no-review: line for a story
// whose green PR has waited queue_minutes with no review on its head, whether or not a review agent
// ever started for it, a story in review under merge = human included, unless it has a no-agent: line
// this poll or an upgrade covers it. Its line, which names the head, takes the place of the story's
// review case line, unless that one says this poll started its review agent again or a try was cut
// off mid-start: then that line alone stands. It fails with ErrUnchecked as the bash returns 2.
func Lines(d Deps, record bool) (Result, error) {
	var res Result
	if !d.AgentsOK {
		return res, ErrUnchecked
	}
	up := ""
	if d.Store.IsFile(d.UpgradePID) {
		if line, ok := d.Upgrade(); ok {
			up, _, _ = strings.Cut(line, " ")
		}
	}
	rows, warns := linesStoriesFM(d.Store, d.Board, d.StateDir, linesKeys)
	res.Stderr = warns
	granted := linesGranted(d, rows)
	var stories []Story
	var marked []string
	data, revonly := map[string]linesData{}, map[string]bool{}
	// The green case's stories: those that pass the filters below, and those in review under merge =
	// human with no grant, the user's once a review passed, whose newer head may have none.
	cand := map[string]bool{}
	for _, r := range rows {
		st, kept := r.v[linesStatus], r.v[linesKept]
		if (st != linesReady && st != linesReview) || (st == linesReview && kept != "") {
			continue
		}
		if !linesAgentKind(d.AgentKinds, r.v[linesKind]) || r.v[linesHeld] != "" {
			continue
		}
		if st == linesReview && d.Merge != linesMergeAgent {
			if !granted[r.slug] {
				cand[r.slug] = !linesUpgrading(up, r.v[linesEpic])
				continue
			}
			revonly[r.slug] = true
		}
		// A step-up runs only on a ready story, so only a ready one's marker is a failed step-up. It is
		// reported while an upgrade runs too: the upgrade restarts agents, and this story has none.
		if st == linesReady && linesExists(d.Store, d.ProjectDir+linesBriefs+r.slug+linesStepUp) {
			marked = append(marked, r.slug)
			continue
		}
		e := r.v[linesEpic]
		if e == "" {
			e = linesNone
		}
		if linesUpgrading(up, e) {
			continue
		}
		cand[r.slug] = true
		stories = append(stories, Story{Slug: r.slug, Name: report.AgentName(r.slug),
			ReviewName: report.AgentName(linesReviewName + r.slug), Epic: e})
		data[r.slug] = linesData{status: st, repo: r.v[linesRepo], prs: frontmatter.PRWords(r.v[linesPRs])}
	}
	due := linesGreenDue(d, rows, cand)
	if len(stories) == 0 && len(marked) == 0 && len(due) == 0 {
		return res, nil
	}
	built, handed := linesBuilds(d, stories, data, revonly)
	if len(built) == 0 && len(marked) == 0 && len(due) == 0 {
		return res, nil
	}
	var reviews []Review
	if len(built) > 0 {
		revs := make([]Reviewer, 0, len(built))
		for _, b := range built {
			revs = append(revs, Reviewer{Slug: b.slug, ReviewName: b.rname})
		}
		reviews, _ = d.ReviewEvents(revs)
	}
	live, err := linesLive(d.Agents, d.OwnPanes())
	if err != nil {
		return res, ErrUnchecked
	}
	// With no process list a pending tell, wait-pr or merge, or a running step-up, cannot be ruled
	// out, so nothing is printed, as for herdr's list.
	ps, err := d.Processes()
	if err != nil {
		return res, ErrUnchecked
	}
	for _, slug := range marked {
		// A pane listed under the builder's name may be the old builder, never closed, unless the marker
		// says the close was done: then it is the new rung's, kept or left behind.
		if live[report.AgentName(slug)] && !d.StepUpClosed(slug) {
			continue
		}
		if !d.StepUpRunning(slug, ps) {
			res.Lines = append(res.Lines, "step-up failed: "+slug+", exit: swarm.sh step-up --resume "+slug)
		}
	}
	said := map[string]bool{}
	for _, b := range built {
		if handed[b.slug] || live[b.name] || live[b.rname] || d.Busy(b.slug, b.name, b.prs, ps) {
			continue
		}
		if b.ev == "" {
			if record {
				d.Record(b.slug)
			}
			continue
		}
		res.Lines = append(res.Lines, "no-agent: "+b.slug+", exit: "+d.Exit(b.slug))
		said[b.slug] = true
	}
	// The review case, whether the builder is listed or not. One line per story: its no-agent: exit
	// comes first, and the next poll brings no-review: once the builder is back.
	type reviewLine struct{ slug, line string }
	var revLines []reviewLine
	for _, r := range reviews {
		if said[r.Slug] {
			continue
		}
		if l, ok := linesNoReview(d, r, data[r.Slug], live, ps, record); ok {
			revLines = append(revLines, reviewLine{r.Slug, l})
		}
	}
	green, greenOf := linesGreen(d, due, live, ps, said)
	kept := map[string]bool{}
	// A story the green case names drops its review case line, which names no head, unless that line
	// says this poll started its review agent again, or that a try was cut off mid-start, whose exit
	// has the lead check for a pane first: the green line goes too then, as the review agent may be up.
	for _, r := range revLines {
		if !greenOf[r.slug] || strings.Contains(r.line, linesStartedNote) || strings.Contains(r.line, linesUnclearNote) {
			res.Lines = append(res.Lines, r.line)
			kept[r.slug] = true
		}
	}
	for _, l := range green {
		if slug, _, _ := GreenLine(l); !kept[slug] {
			res.Lines = append(res.Lines, l)
		}
	}
	return res, nil
}

// linesGreenPR is one open PR the green case may name: its story, URL and head.
type linesGreenPR struct{ slug, url, head string }

// linesGreenDue is the green case's PRs by the files alone, in LEAD_PRS' order, one per story: each
// open PR of a story in cand that wait --lead's last heads pass (LEAD_PRS, through story_pr_rows'
// join) read as MERGEABLE and green, draft or not, and not kept, once both that head's first sighting
// by a poll (pr-heads) and the PR's opening are QueueMinutes or more ago, and no findings tell reached
// the builder since that sighting: a review round on that head left the builder a push to make, which
// the stuck: line watches. A head no poll has seen yet has no age, and waits for the next poll. It reads no gh, and asks nothing of Deps' funcs: a missing or
// empty LEAD_PRS, or one written more than linesPRsFresh ago, gives none.
func linesGreenDue(d Deps, rows []linesStory, cand map[string]bool) []linesGreenPR {
	if d.QueueMinutes <= 0 || len(cand) == 0 {
		return nil
	}
	// A list older than linesPRsFresh is from a wait --lead that stopped polling: its heads and checks
	// may be long gone, so it names nothing.
	if info, err := d.Store.Stat(d.ProjectDir + linesLeadPRs); err != nil || d.Now-info.ModTime().Unix() > linesPRsFresh {
		return nil
	}
	prs, err := d.Store.ReadFile(d.ProjectDir + linesLeadPRs)
	if err != nil || len(prs) == 0 {
		return nil
	}
	stories := make([]prqueue.PRStory, 0, len(rows))
	for _, r := range rows {
		stories = append(stories, prqueue.PRStory{Slug: r.slug, Status: r.v[linesStatus], Kind: r.v[linesKind],
			Kept: r.v[linesKept], Repo: r.v[linesRepo]})
	}
	seen := linesHeadsSeen(d.Store, d.ProjectDir+linesPRHeads)
	told := linesTold(d.Store, d.EventsLog)
	due, taken := int64(d.QueueMinutes)*linesMinute, map[string]bool{}
	var out []linesGreenPR
	for _, row := range prqueue.StoryPRRows(stories, string(prs), strings.Join(d.AgentKinds, " ")) {
		f := strings.Fields(row)
		if len(f) < linesRowFields || !cand[f[0]] || taken[f[0]] {
			continue
		}
		slug, url, head, mg, ck, opened, kept := f[0], f[1], f[2], f[3], f[4], f[5], f[6] // outcome-scan: ok story_pr_rows' fields, not events.tsv's
		if mg != linesMergeable || ck != linesChecksOK || kept != "0" {
			continue
		}
		first, ok := seen[slug+" "+head]
		at, err := strconv.ParseInt(opened, 10, 64)
		if !ok || err != nil || d.Now-max(first, at) < due || told[slug] >= first {
			continue
		}
		taken[slug] = true
		out = append(out, linesGreenPR{slug: slug, url: url, head: head})
	}
	return out
}

// linesGreen is the green case's lines, `no-review: <slug> <PR URL> green with no review on <sha7>,
// exit: swarm.sh review-agent <slug> <PR URL>, or tell its conductor to start it`, for each of due, and
// the stories they name. It needs no review start on record: a conductor that never started one is
// the case it is for. There is none for a story with a no-agent: line this poll (said), while
// review-<slug> is listed, once a review is on that head (linesReviewedOn), or while a process answers
// for the story on that PR (Busy). The line names the head, so a new head that waits too wakes the
// lead again.
func linesGreen(d Deps, due []linesGreenPR, live map[string]bool, ps []byte, said map[string]bool) ([]string, map[string]bool) {
	var out []string
	of := map[string]bool{}
	for _, p := range due {
		rname := report.AgentName(linesReviewName + p.slug)
		if said[p.slug] || live[rname] || linesReviewedOn(d, p.slug, p.head) || d.Busy(p.slug, rname, []string{p.url}, ps) {
			continue
		}
		of[p.slug] = true
		out = append(out, linesNoReviewHead+p.slug+" "+p.url+linesGreenMid+p.head[:min(linesShortSha, len(p.head))]+
			", exit: swarm.sh review-agent "+p.slug+" "+p.url+linesGreenExit)
	}
	return out, of
}

// linesTold is each story's newest findings tell in events.tsv, in Unix seconds: a tell:findings or
// tell to its slug that is ok or that herdr sent, as the stuck: line reads them. A log it cannot read,
// and a row whose time does not parse, give none.
func linesTold(st iface.Store, log string) map[string]int64 {
	out := map[string]int64{}
	rows, err := eventsRows(st, log)
	if err != nil {
		return out
	}
	for _, row := range rows {
		cmd, o := row[eventsCmd], eventsoutcome.Outcome(row)
		if (cmd != eventsTell && cmd != eventsTellFindings) || (o != eventsOK && !strings.Contains(o, eventsHerdrSent)) {
			continue
		}
		at, err := time.Parse(linesEventTime, row[eventsTime])
		if err == nil && at.Unix() > out[row[eventsSlug]] {
			out[row[eventsSlug]] = at.Unix()
		}
	}
	return out
}

// linesHeadsSeen is pr-heads as `<slug> <head>` to the Unix second a poll first saw that head; a file
// it cannot read, and a line with no whole number there, give none.
func linesHeadsSeen(st iface.Store, file string) map[string]int64 {
	out := map[string]int64{}
	b, err := st.ReadFile(file)
	if err != nil {
		return out
	}
	for _, l := range linesRecords(b) {
		f := strings.Fields(l)
		if len(f) < linesHeadFields {
			continue
		}
		if at, err := strconv.ParseInt(f[2], 10, 64); err == nil {
			out[f[0]+" "+f[1]] = at
		}
	}
	return out
}

// linesReviewedOn is true once a review is on head: the story's findings file, or the round file a
// round with findings to fix writes beside it, is a finished review of head, pass or not (its
// `head: <head>` line, a line that starts `## Findings` and no `head moved:` line, as review_pass reads
// it); or ReviewPass passes head (a head merge made from a reviewed head counts). A review that
// stopped before its findings names the head but reviewed nothing.
func linesReviewedOn(d Deps, slug, head string) bool {
	starts := func(prefix string) func(string) bool {
		return func(x string) bool { return strings.HasPrefix(x, prefix) }
	}
	for _, f := range []string{linesItem, linesRound} {
		b, err := d.Store.ReadFile(d.ProjectDir + linesReviews + slug + f)
		if err != nil {
			continue
		}
		l := linesRecords(b)
		if slices.Contains(l, linesFindHead+head) && slices.ContainsFunc(l, starts(linesFindings)) &&
			!slices.ContainsFunc(l, starts(linesMoved)) {
			return true
		}
	}
	return d.ReviewPass(slug, head)
}

// linesGranted is the review stories whose HLD grants merge, under merge = human: those that pass the
// cheaper checks (not kept:, not held_for:, a kind an agent builds), asked of Granted at once.
func linesGranted(d Deps, rows []linesStory) map[string]bool {
	granted := map[string]bool{}
	if d.Merge == linesMergeAgent {
		return granted
	}
	var ask []string
	for _, r := range rows {
		if r.v[linesStatus] == linesReview && r.v[linesKept] == "" && r.v[linesHeld] == "" &&
			linesAgentKind(d.AgentKinds, r.v[linesKind]) {
			ask = append(ask, r.slug)
		}
	}
	if len(ask) > 0 {
		for _, s := range d.Granted(ask) {
			granted[s] = true
		}
	}
	return granted
}

// linesBuilds is the stories with a build record, in Events' order, and those whose build the
// handover ended. A story never started has none, and nothing more is read for it; one the user is
// to merge is left out; one whose builder is not running needs its worktree or branch.
func linesBuilds(d Deps, stories []Story, data map[string]linesData, revonly map[string]bool) ([]linesBuilt, map[string]bool) {
	handed := map[string]bool{}
	if len(stories) == 0 {
		return nil, handed
	}
	agents, _ := d.Events(stories)
	var built []linesBuilt
	for _, a := range agents {
		if a.Slug == "" || !a.Started {
			continue
		}
		x := data[a.Slug]
		if d.Theirs(a.Slug, x.status, x.prs) {
			continue
		}
		if !a.Running {
			src, ok := d.RepoDir(x.repo)
			if !ok || !d.BuildExists(src, a.Slug) {
				continue
			}
		}
		built = append(built, linesBuilt{slug: a.Slug, ev: a.Event, name: a.Name, rname: a.ReviewName, prs: x.prs})
		// Its build ended: an ok close of the builder after its newest start, as the handover leaves it.
		if !a.Running && revonly[a.Slug] {
			handed[a.Slug] = true
		}
	}
	return built, handed
}

// linesUpgrading is true when an upgrade of scope up (none for "") covers a story of epic e ("" or -
// for none): every agent, the story's epic, or the backlog for a story with no epic.
func linesUpgrading(up, e string) bool {
	if e == "" {
		e = linesNone
	}
	return up != "" && (up == linesNone || up == e || (up == linesBacklog && e == linesNone))
}

// linesAgentKind is agent_kind: an empty kind is code, which an agent builds; any other must be one
// of kinds.
func linesAgentKind(kinds []string, kind string) bool {
	return kind == "" || slices.Contains(kinds, kind)
}

// linesNoReview is no_review_line [record]: `no-review: <slug> <pr>, exit: swarm.sh review-agent
// <slug> <pr>, or the fallback reviewer` for a story whose review agent never started or went, or
// false for none. There is none while review-<slug> is listed, while a round is under way by the
// events, for an ok start with no .head file or one whose findings pass on it, or while a process
// answers for the story on its PRs, the PR this line names or its review brief's. A URL a failed
// start names counts only when the story's PRs are none or hold it; with none, ReviewPR finds one. A
// start cut short takes its brief's PR; with record and a PR it is started again at its next try, and
// the line says so. A try cut off mid-start says so and names the lead's check. With no PR known, the
// exit finds it first.
func linesNoReview(d Deps, r Review, x linesData, live map[string]bool, ps []byte, record bool) (string, bool) {
	slug := r.Slug
	// The bash reads `<repo or -> <prs>` back as two words and the rest, so a repo of - is none.
	words := strings.Fields(linesOr(x.repo, linesNone) + " " + strings.Join(x.prs, " "))
	repo, prs := words[0], words[1:]
	if repo == linesNone {
		repo = ""
	}
	rname := report.AgentName(linesReviewName + slug)
	if live[rname] || r.Under {
		return "", false
	}
	if r.OK {
		b, err := d.Store.ReadFile(d.ProjectDir + linesReviews + slug + linesHead)
		if err != nil || len(b) == 0 || d.ReviewPass(slug, strings.TrimRight(string(b), "\n")) {
			return "", false
		}
	}
	url := r.URL
	if url != "" && len(prs) > 0 && !slices.Contains(prs, url) {
		url = ""
	}
	if url == "" {
		url = d.ReviewPR(slug, r.Wrote, prs)
	}
	// A wait-pr or merge on the PR of any earlier start of this review answers for the story too.
	urls := strings.Fields(strings.Join(append(slices.Clone(prs), url, d.BriefURL(slug)), " "))
	if d.Busy(slug, rname, urls, ps) {
		return "", false
	}
	try, err := d.RestartTry(slug)
	if err != nil {
		try = Try{}
	}
	// A start cut short wrote its brief before its first try, so the brief names its PR, whatever prs:
	// holds.
	if try.Kind != "" {
		if b := d.BriefURL(slug); b != "" {
			url = b
		}
	}
	note, check := "", ""
	switch {
	case try.Kind == TryRestart && url != "" && record:
		if d.Restart(slug, url, try.N) {
			note = fmt.Sprintf(" (started %d of %d)", try.N, d.StartsPerReview)
		}
	case try.Kind == TryUnclear:
		note = fmt.Sprintf(" (try %d of %d was cut off mid-start and may have sent the brief)", try.N, d.StartsPerReview)
		check = "check that no pane holds review-" + slug + " (swarm.sh status, then swarm.sh tidy for an empty one), then "
	}
	if url == "" {
		origin, ok := d.Origin(repo)
		if !ok {
			origin = linesNoOrigin
		}
		return "no-review: " + slug + note + ", exit: " + check + "gh pr list -R " + origin + " --head story/" + slug +
			", then swarm.sh review-agent " + slug + " <PR URL>" + linesFallback, true
	}
	return "no-review: " + slug + " " + url + note + ", exit: " + check + "swarm.sh review-agent " + slug + " " + url + linesFallback, true
}

// linesExists is bash's [[ -e <p> ]]: p is there, its symlinks followed.
func linesExists(st iface.Store, p string) bool {
	_, err := st.Stat(p)
	return err == nil
}

// linesOr is v, or alt when v is empty: bash's ${v:-alt}.
func linesOr(v, alt string) string {
	if v == "" {
		return alt
	}
	return v
}

// linesLive is the names of the agents herdr's list shows in one of own's panes, as the bash's json
// reads them: d['result']['agents'], each a dict, its name a.get('name'), read as empty when it is falsy. A list that is not
// that shape is an error, as Python's KeyError or TypeError is, and so is a name in one of own's panes
// that is set, not false and no string, which join refuses. The bash matches the names a line each,
// so a name holding a newline counts as its lines.
func linesLive(list []byte, own []string) (map[string]bool, error) {
	var top, result map[string]json.RawMessage
	var agents []map[string]json.RawMessage
	if err := json.Unmarshal(list, &top); err != nil {
		return nil, err
	}
	if err := linesField(top, "result", &result); err != nil || result == nil {
		return nil, linesShape("result", err)
	}
	if err := linesField(result, "agents", &agents); err != nil || agents == nil {
		return nil, linesShape("agents", err)
	}
	live := map[string]bool{}
	for _, a := range agents {
		if a == nil {
			return nil, linesShape("an agent", nil)
		}
		var pane, name any
		if err := linesField(a, "pane_id", &pane); err != nil && !errors.Is(err, errLinesMissing) {
			return nil, err
		}
		if p, ok := pane.(string); !ok || !slices.Contains(own, p) {
			continue
		}
		if err := linesField(a, "name", &name); err != nil && !errors.Is(err, errLinesMissing) {
			return nil, err
		}
		n, ok := name.(string)
		if !ok && !linesFalsy(name) {
			return nil, linesShape("a name", nil)
		}
		for _, l := range strings.Split(n, "\n") {
			live[l] = true
		}
	}
	return live, nil
}

// errLinesMissing is linesField's error for a key the object does not have.
var errLinesMissing = errors.New("no such key")

// linesField decodes m[key] into v, errLinesMissing when the key is missing.
func linesField[T any](m map[string]json.RawMessage, key string, v *T) error {
	raw, ok := m[key]
	if !ok {
		return errLinesMissing
	}
	return json.Unmarshal(raw, v)
}

// linesShape is the error for a herdr list whose part is missing, null or not what it should be.
func linesShape(part string, err error) error {
	return fmt.Errorf("herdr agent list: %s is not what the list should hold: %w", part, errors.Join(err, ErrUnchecked))
}

// linesFalsy is Python's falsiness for a decoded JSON value: null, false, 0, and an empty list or dict.
func linesFalsy(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// linesStoriesFM is stories_fm <keys>: one row per story on the board, in the glob's order, its slug
// and each key's value. A value is the state file's (StateDir/stories/<slug>) first `<key>:` line
// unless its `<key>@base:` line is not the front matter's value now, else the front matter's first
// `<key>:` line (between the first two --- lines), each with its leading spaces and one trailing \r
// cut. README.md, a path that is not there and an empty file are left out with nothing said. A story
// file or state file that is there but cannot be read is named in the warnings (stories_fm's stderr,
// and its failure) and its story left out; a folder reads as one gone, as awk's getline reads it.
func linesStoriesFM(st iface.Store, board, stateDir string, keys []string) ([]linesStory, []string) {
	files, _ := st.Glob(board+linesStories, "*"+linesItem)
	var rows []linesStory
	var warns []string
	for _, f := range files {
		name := f[strings.LastIndex(f, "/")+1:]
		if name == linesReadme {
			continue
		}
		slug := strings.TrimSuffix(name, linesItem)
		info, err := st.Stat(f)
		if err != nil {
			continue
		}
		var b []byte
		if !info.IsDir() {
			if b, err = st.ReadFile(f); err != nil {
				if !linesGone(err) {
					warns = append(warns, linesUnread+f)
				}
				continue
			}
		}
		var state []byte
		s := stateDir + linesStories + "/" + slug
		if st.IsFile(s) {
			if state, err = st.ReadFile(s); err != nil && !linesGone(err) {
				warns = append(warns, linesUnread+s)
				continue
			}
		}
		if len(b) == 0 {
			continue
		}
		rows = append(rows, linesStory{slug: slug, v: linesValues(b, state, keys)})
	}
	return rows, warns
}

// linesGone is true for a read error that says the file is not there.
func linesGone(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// linesValues is one story's values: the state file's where its base agrees, else the front matter's.
func linesValues(story, state []byte, keys []string) map[string]string {
	own, fence := map[string]string{}, 0
	for _, l := range linesRecords(story) {
		if l == linesFence {
			fence++
			continue
		}
		if fence == 1 {
			linesTake(own, l, keys, ":")
		}
	}
	st, base := map[string]string{}, map[string]string{}
	for _, l := range linesRecords(state) {
		linesTake(st, l, keys, ":")
		linesTake(base, l, keys, "@base:")
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		v, inSt := st[k]
		b, inBase := base[k]
		if inSt && (!inBase || b == own[k]) {
			out[k] = v
		} else {
			out[k] = own[k]
		}
	}
	return out
}

// linesTake sets m[k] from line l for each key k not yet in m whose `<k><sep>` starts l.
func linesTake(m map[string]string, l string, keys []string, sep string) {
	for _, k := range keys {
		if _, done := m[k]; done {
			continue
		}
		if v, ok := strings.CutPrefix(l, k+sep); ok {
			m[k] = strings.TrimSuffix(strings.TrimLeft(v, " "), "\r")
		}
	}
}

// linesRecords is b's lines as awk reads them: split at each newline, a last line with none kept.
func linesRecords(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// GreenLine is the story and short head a green case's no-review: line names, and false for any other
// line, so a reader can tell that line from the review case's.
func GreenLine(l string) (slug, head string, ok bool) {
	rest, ok := strings.CutPrefix(l, linesNoReviewHead)
	if !ok {
		return "", "", false
	}
	pre, post, ok := strings.Cut(rest, linesGreenMid)
	if !ok {
		return "", "", false
	}
	slug, _, _ = strings.Cut(pre, " ")
	head, _, _ = strings.Cut(post, ",")
	return slug, head, true
}
