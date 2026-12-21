package noagent

// events.go is bin/lib/lifecycle.sh's three folds over events.tsv, rule for rule: no_agent_events
// (Events), no_review_events (ReviewEvents) and review_restart_try (RestartTry). Each reads the log
// once through the store and takes each row's outcome without its key=value tail
// (eventsoutcome.Outcome), as the bash's EVENT_OUTCOME_AWK does. Only rows of five fields count.
//
// The bash runs `[[ -f <log> ]]` first: a log that is no file is read as one with no rows. A log that
// is a file the read then fails on is an error here; the bash's awk fails there and prints nothing.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The columns of an events.tsv row the folds read, and how many columns a row they read has.
const (
	eventsFields = 5
	eventsTime   = 0
	eventsCmd    = 1
	eventsSlug   = 2
)

// The commands and outcomes the folds compare against.
const (
	eventsUpgrade       = "upgrade"
	eventsStepUpFailed  = "step-up:failed"
	eventsClose         = "close"
	eventsReconcile     = "reconcile"
	eventsReopened      = "ok (reopened)"
	eventsNoAgent       = "no-agent"
	eventsTell          = "tell"
	eventsTellFindings  = "tell:findings"
	eventsHold          = "hold"
	eventsStory         = "story"
	eventsEscalate      = "escalate"
	eventsReview        = "review-agent"
	eventsReviewNext    = "review-agent:next"
	eventsReviewTry     = "review-agent:try"
	eventsReviewRestart = "review-agent:restart"
	eventsInterrupted   = "interrupted"
	eventsOK            = "ok"
	eventsAll           = "-"       // an upgrade's target for every agent, and the epic of a story with none
	eventsBacklog       = "backlog" // an upgrade's target for the backlog's agents
	eventsReviewPrefix  = "review-" // a review agent's full name is this and its story's slug
)

// The words of a review-agent line's outcome that ReviewEvents reads.
const (
	eventsStillReviewing = " is still reviewing "
	eventsRefusalPrefix  = "review-agent: "
	eventsIsPass         = " is a pass of "
	eventsNotPRURL       = " is not a PR URL"
	eventsUncommitted    = "worktree has uncommitted changes"
	eventsHerdrSent      = "herdr sent it the brief"
	eventsMktempFailed   = "review-agent: mktemp failed; nothing was started"
)

var (
	// eventsPR is a PR URL in an outcome, as no_review_events' awk match reads it: leftmost, longest.
	eventsPR = regexp.MustCompilePOSIX(`https://[^ ']*/pull/[0-9]+`)
	// eventsAtHead is review-agent's refusal while the builder's worktree is not at the PR's head.
	eventsAtHead = regexp.MustCompile(`worktree is at .*, not the PR.s head`)
	// eventsFindingsStepUp is an ok escalate whose brief carried a findings round.
	eventsFindingsStepUp = regexp.MustCompile(`^ok \(findings-[0-9]+:`)
	// eventsTryBegun is a review-agent:try line's outcome: try N began.
	eventsTryBegun = regexp.MustCompile(`^\(try [0-9]+ of [0-9]+\) started$`)
	// eventsRestarted is a review-agent:restart line's outcome: wait --lead's restart at try N.
	eventsRestarted = regexp.MustCompile(`^started \(try [0-9]+ of [0-9]+\)$`)
	// eventsTryEnd is a review-agent line's outcome for a start that ran nothing at try N.
	eventsTryEnd = regexp.MustCompile(` \(try [0-9]+ of [0-9]+\)$`)
)

// eventsRows is the log's rows of five fields, in order: none when the log is no file.
func eventsRows(st iface.Store, log string) ([][]string, error) {
	if !st.IsFile(log) {
		return nil, nil
	}
	b, err := st.ReadFile(log)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, "\t"); len(f) == eventsFields {
			rows = append(rows, f)
		}
	}
	return rows, nil
}

// eventsCommand is a row's command up to its first colon, as `sub(/:.*/, "", c)` cuts it.
func eventsCommand(row []string) string {
	c, _, _ := strings.Cut(row[eventsCmd], ":")
	return c
}

// Story is one story Events reads for: its slug, its builder's name, its review agent's name (each
// as no_agent_name cut it) and its epic, "" or "-" for none.
type Story struct {
	Slug, Name, ReviewName, Epic string
}

// Agent is one line of Events. Started is false when the slug has no start line of its builder
// (never started). Running is true when a builder's ok start is newer than its last ok close. Event is
// the time of the newest event that explains why no agent is there, "" when none does.
type Agent struct {
	Slug             string
	Started, Running bool
	Event            string
	Name, ReviewName string
}

// Line is the agent as no_agent_events prints it: "<slug> <build> <event> <name> <review-name>",
// build 1, 0 or - (never started) and event - for none.
func (a Agent) Line() string {
	build := eventsAll
	if a.Started {
		build = "0"
		if a.Running {
			build = "1"
		}
	}
	event := a.Event
	if event == "" {
		event = eventsAll
	}
	return strings.Join([]string{a.Slug, build, event, a.Name, a.ReviewName}, " ")
}

// eventsAgentScan is Events' state over the log, each map keyed by slug.
type eventsAgentScan struct {
	starts  map[string]bool   // the commands whose ok line starts an agent
	own     map[string]string // a name a row may carry (slug, builder, review agent cut or full) to its slug
	rev     map[string]bool   // the review agent's names, cut and full
	epic    map[string]string // each slug's epic, - for none
	ev      map[string]string // the time of the newest explaining event, "" for none
	tried   map[string]bool   // a builder start line, ok or not, is on record
	running map[string]bool   // the builder's newest ok start is after its newest ok close
	reo     map[string]bool   // a reopen came after the newest ok start
}

// Events is no_agent_events over stories, from one read of log, one Agent for each story in order.
// starts is the commands whose ok line starts an agent and whose failed line is a start that failed
// (bash's NO_AGENT_STARTS). An ok upgrade line (its target the epic, backlog for a story with none, or -
// for every agent) restarted its agents: it clears the explaining event for the stories in its scope,
// but never a reopen, since it restarts only running agents and a reopened story's builder was not
// one. An ok close of the builder or review agent, a failed start, a failed step-up and a no-agent line
// explain the absence; an ok start, an ok tell and a hold line after it clear that. A story whose
// newest reconcile reopen (its PR closed unmerged) has no ok start after it is left out: unblock
// --startable names it for the lead from that reopen being its last event.
func Events(st iface.Store, log string, starts []string, stories []Story) ([]Agent, error) {
	rows, err := eventsRows(st, log)
	if err != nil {
		return nil, err
	}
	s := eventsAgentScan{starts: map[string]bool{}, own: map[string]string{}, rev: map[string]bool{},
		epic: map[string]string{}, ev: map[string]string{}, tried: map[string]bool{},
		running: map[string]bool{}, reo: map[string]bool{}}
	for _, c := range starts {
		s.starts[c] = true
	}
	for _, x := range stories {
		full := eventsReviewPrefix + x.Slug
		// A close names the review agent in full (review-<slug>), herdr and agent lines by its cut name.
		for _, n := range []string{x.Slug, x.Name, x.ReviewName, full} {
			s.own[n] = x.Slug
		}
		s.rev[x.ReviewName], s.rev[full] = true, true
		s.epic[x.Slug] = x.Epic
		if x.Epic == "" {
			s.epic[x.Slug] = eventsAll
		}
	}
	for _, row := range rows {
		s.row(row)
	}
	var out []Agent
	for _, x := range stories {
		if s.reo[x.Slug] {
			continue
		}
		out = append(out, Agent{Slug: x.Slug, Started: s.tried[x.Slug], Running: s.running[x.Slug],
			Event: s.ev[x.Slug], Name: x.Name, ReviewName: x.ReviewName})
	}
	return out, nil
}

// row folds one row into the scan.
func (s *eventsAgentScan) row(row []string) {
	o := eventsoutcome.Outcome(row)
	ok := strings.HasPrefix(o, eventsOK)
	cmd, name, at := row[eventsCmd], row[eventsSlug], row[eventsTime]
	if cmd == eventsUpgrade && ok {
		for x, e := range s.epic {
			if name == eventsAll || name == e || (name == eventsBacklog && e == eventsAll) {
				s.ev[x] = ""
			}
		}
		return
	}
	slug, mine := s.own[name]
	if !mine {
		return
	}
	c := eventsCommand(row)
	switch {
	case cmd == eventsStepUpFailed:
		s.ev[slug] = at
	case s.starts[c]:
		if !s.rev[name] {
			s.tried[slug] = true
		}
		if !ok {
			s.ev[slug] = at
			return
		}
		s.ev[slug], s.reo[slug] = "", false
		if c != eventsReview && !s.rev[name] {
			s.running[slug] = true
		}
	case c == eventsClose:
		if ok {
			s.ev[slug] = at
			if !s.rev[name] {
				s.running[slug] = false
			}
		}
	case cmd == eventsReconcile && o == eventsReopened:
		s.reo[slug] = true
	case cmd == eventsNoAgent:
		s.ev[slug] = at
	case (c == eventsTell && ok) || cmd == eventsHold:
		s.ev[slug] = ""
	}
}

// Reviewer is one story ReviewEvents reads for: its slug and its review agent's cut name.
type Reviewer struct {
	Slug, ReviewName string
}

// Review is one line of ReviewEvents. OK is true when the newest review-agent start is ok. URL is the
// PR URL a failed start's message names, "" when none does. Under is true when a round is under way by
// the events. Wrote is true when that start wrote .swarm/briefs/review-<slug>.md.
type Review struct {
	Slug         string
	OK           bool
	URL          string
	Under, Wrote bool
}

// Line is the review as no_review_events prints it: "<slug> <ok> <url> <under> <wrote>", each flag 1
// or 0 and url - for none.
func (r Review) Line() string {
	url := r.URL
	if url == "" {
		url = eventsAll
	}
	return strings.Join([]string{r.Slug, eventsFlag(r.OK), url, eventsFlag(r.Under), eventsFlag(r.Wrote)}, " ")
}

// eventsFlag is awk's 1 or 0 for a flag.
func eventsFlag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// eventsReviewState is one slug's state in ReviewEvents' scan.
type eventsReviewState struct {
	on     bool   // a review start is on record since the newest ok story start or reopen
	ok     bool   // that start is ok
	shut   bool   // an ok close of the review agent came after it
	url    string // the PR URL a failed start named, "" for none
	after  bool   // a findings round came after it
	told   bool   // a findings round is on record since the newest ok story start or reopen
	atwork bool   // it was refused because the builder is still at work
	wrote  bool   // it wrote the review brief
}

// ReviewEvents is no_review_events over reviewers, from one read of log: one Review, in order, for each
// slug with a review start on record since its newest ok story start or reopen.
//
// An ok review-agent:next line (the next round, in its own session) counts as an ok start; a failed
// one changes nothing. A failed start's URL is taken only where review-agent's start took it as one, never
// from its "is not a PR URL" refusal. A round is under way when a findings round came after the start
// (a findings tell that is ok or that herdr sent, or a findings step-up), or when the start was refused
// because the builder is still at work with a findings round on record. A start wrote the brief when it
// is ok or failed after the brief (reviewagent's StartFailed's messages, or its mktemp). A refusal that leaves
// an earlier ok start of this build in place (review-<slug> still reviewing, or its name still held)
// changes nothing, and so does a refusal of a head whose findings file passes it. A slug whose ok start
// an ok close of its review agent followed is left out: the close is the conductor's own act.
func ReviewEvents(st iface.Store, log string, reviewers []Reviewer) ([]Review, error) {
	rows, err := eventsRows(st, log)
	if err != nil {
		return nil, err
	}
	rn, rv := map[string]string{}, map[string]string{}
	state := map[string]*eventsReviewState{}
	for _, x := range reviewers {
		state[x.Slug] = &eventsReviewState{}
		rn[x.Slug] = x.ReviewName
		rv[x.ReviewName], rv[eventsReviewPrefix+x.Slug] = x.Slug, x.Slug
	}
	for _, row := range rows {
		o := eventsoutcome.Outcome(row)
		ok := strings.HasPrefix(o, eventsOK)
		cmd, name := row[eventsCmd], row[eventsSlug]
		if s, mine := state[name]; mine {
			if eventsReviewRow(s, name, rn[name], cmd, o) {
				continue
			}
		}
		if slug, isRev := rv[name]; isRev && eventsIsClose(cmd) && ok {
			state[slug].shut = true
		}
	}
	var out []Review
	for _, x := range reviewers {
		s := state[x.Slug]
		if !s.on || (s.ok && s.shut) {
			continue
		}
		out = append(out, Review{Slug: x.Slug, OK: s.ok, URL: s.url, Under: s.after || (s.atwork && s.told), Wrote: s.wrote})
	}
	return out, nil
}

// eventsIsClose is true for a close command, with or without a colon after it (`^close(:|$)`).
func eventsIsClose(cmd string) bool {
	return cmd == eventsClose || strings.HasPrefix(cmd, eventsClose+":")
}

// eventsReviewRow folds one row of the reviewer's own slug into its state. It is false when the row
// matched none of the slug's rules, so the close rule reads it next.
func eventsReviewRow(s *eventsReviewState, slug, rname, cmd, o string) bool {
	ok := strings.HasPrefix(o, eventsOK)
	switch {
	case (cmd == eventsStory && ok) || (cmd == eventsReconcile && o == eventsReopened):
		s.on, s.told = false, false
	case cmd == eventsReview || (cmd == eventsReviewNext && ok):
		eventsReviewStart(s, slug, rname, o, ok)
	case ((cmd == eventsTell || cmd == eventsTellFindings) && (o == eventsOK || strings.Contains(o, eventsHerdrSent))) ||
		(cmd == eventsEscalate && eventsFindingsStepUp.MatchString(o)):
		// A findings round, counted as review_rounds counts it. A --recheck refused with a full round
		// due is left out: the builder has nothing to fix.
		s.told, s.after = true, true
	default:
		return false
	}
	return true
}

// eventsReviewStart folds a review-agent start, ok or failed, into the slug's state.
func eventsReviewStart(s *eventsReviewState, slug, rname, o string, ok bool) {
	full := eventsReviewPrefix + slug
	if !ok && s.on && s.ok && !s.shut && (strings.Contains(o, eventsStillReviewing) ||
		strings.HasPrefix(o, rname+": ") || strings.HasPrefix(o, full+": ")) {
		return
	}
	// A refusal of a head that passed its review starts nothing and leaves that review in place.
	if !ok && strings.HasPrefix(o, eventsRefusalPrefix) && strings.Contains(o, eventsIsPass) {
		return
	}
	s.on, s.ok, s.shut, s.url, s.after = true, ok, false, "", false
	failed := eventsRefusalPrefix + full
	s.wrote = ok || o == eventsMktempFailed || strings.HasPrefix(o, failed+" did not start") ||
		strings.HasPrefix(o, failed+"'s start was unclear") || strings.HasPrefix(o, failed+" took its brief")
	s.atwork = !ok && (eventsAtHead.MatchString(o) || strings.Contains(o, eventsUncommitted))
	// Only a URL review-agent's start took as one: every message but its "is not a PR URL" refusal names a URL
	// that passed its check.
	if !ok && !strings.Contains(o, eventsNotPRURL) {
		s.url = eventsPR.FindString(o)
	}
}

// The kinds of a Try.
const (
	TryRestart = "restart" // the newest start ran nothing, and tries are left: restart at Try
	TryUnclear = "unclear" // try Try began and has no outcome, so it may have sent the brief
)

// Try is RestartTry's answer: Kind is TryRestart, TryUnclear, or "" for neither.
type Try struct {
	Kind string
	N    int
}

// Line is the try as review_restart_try prints it: "<kind> <N>", or "" for neither.
func (t Try) Line() string {
	if t.Kind == "" {
		return ""
	}
	return fmt.Sprintf("%s %d", t.Kind, t.N)
}

// RestartTry is review_restart_try: whether a review-agent start of slug was cut short, from one read
// of log since the newest ok story start, reopen or ok review-agent start. It is a restart at the next
// try when the newest outcome is a start that ran nothing (a review-agent line ending (try N of M)) or
// wait --lead's restart (a review-agent:restart line), a trailing interrupted changing nothing, and
// fewer than perReview tries are spent (bash's STARTS_PER_REVIEW). It is unclear at N when try N began
// (its review-agent:try line) and has no outcome. The tries spent are the highest try number on
// record, since each try takes the next: a restart's own command logs its try again, so a count of
// lines would count that try twice, and a restart line always raises the number, so the restarts stop.
func RestartTry(st iface.Store, log, slug string, perReview int) (Try, error) {
	rows, err := eventsRows(st, log)
	if err != nil {
		return Try{}, err
	}
	var hi, open int
	var goOn bool
	for _, row := range rows {
		if row[eventsSlug] != slug {
			continue
		}
		o := eventsoutcome.Outcome(row)
		ok := strings.HasPrefix(o, eventsOK)
		cmd := row[eventsCmd]
		switch {
		case (cmd == eventsStory && ok) || (cmd == eventsReconcile && o == eventsReopened) || (cmd == eventsReview && ok):
			hi, goOn, open = 0, false, 0
		case cmd == eventsReviewTry && eventsTryBegun.MatchString(o):
			n := eventsTryNum(o)
			hi = max(hi, n)
			open = n
		case cmd == eventsReviewRestart && eventsRestarted.MatchString(o):
			hi = max(hi, eventsTryNum(o))
			goOn, open = true, 0
		case cmd != eventsReview || o == eventsInterrupted:
		case eventsTryEnd.MatchString(o):
			hi = max(hi, eventsTryNum(o))
			goOn, open = true, 0
		default:
			goOn, open = false, 0
		}
	}
	switch {
	case open != 0:
		return Try{Kind: TryUnclear, N: open}, nil
	case goOn && hi < perReview:
		return Try{Kind: TryRestart, N: hi + 1}, nil
	}
	return Try{}, nil
}

// eventsTryNum is the N of the last "(try N of" in an outcome, as review_restart_try's num reads it.
// Each caller's pattern holds one, so N is digits.
func eventsTryNum(o string) int {
	const mark = "(try "
	t := o[strings.LastIndex(o, mark)+len(mark):]
	t, _, _ = strings.Cut(t, " of ")
	n, _ := strconv.Atoi(t)
	return n
}
