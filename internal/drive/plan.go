package drive

// plan.go is one tick's plan: the swarm.sh commands the drive runs and the need lines it prints,
// from what the caller read off the board, events.tsv, swarm.sh stalls and herdr.

import (
	"regexp"
	"slices"
	"time"
)

// Kind is one of the swarm.sh commands a tick may run. The list is closed: no kind merges,
// releases or edits code, so the drive never does any of those.
type Kind string

const (
	KindCollect Kind = "close"  // swarm.sh close <conductor>, once its report is kept
	KindWake    Kind = "tell"   // swarm.sh tell <conductor> note <file>
	KindFinish  Kind = "finish" // swarm.sh finish <epic>
	KindReview  Kind = "review" // swarm.sh review <slug> --head <sha> <url>
	KindTidy    Kind = "tidy"   // swarm.sh tidy --yes

	// KindStepUp is swarm.sh step-up --resume <slug>, for a step-up that failed to start its builder.
	KindStepUp Kind = "step-up"
)

// Kinds is every kind an action may have.
func Kinds() []Kind {
	return []Kind{KindCollect, KindWake, KindFinish, KindReview, KindTidy, KindStepUp}
}

// Action is one swarm.sh command for the tick to run. Target is the conductor, epic or story slug
// it acts on; File is the report to keep (collect) or the note to send (wake); Head and URL are a
// review's.
type Action struct {
	Kind         Kind
	Target, File string
	Head, URL    string
}

// Args are the action's swarm.sh arguments, and nil for a kind not in Kinds, so no other command
// can come out of an action. A collect is the close alone: the caller keeps the report in File
// before it runs it.
func (a Action) Args() []string {
	switch a.Kind {
	case KindCollect, KindFinish:
		return []string{string(a.Kind), a.Target}
	case KindWake:
		return []string{string(a.Kind), a.Target, "note", a.File}
	case KindReview:
		return []string{string(a.Kind), a.Target, "--head", a.Head, a.URL}
	case KindTidy:
		return []string{string(a.Kind), "--yes"}
	case KindStepUp:
		return []string{string(a.Kind), "--resume", a.Target}
	default:
		return nil
	}
}

// Report is a conductor's report that nobody has collected, and the file the caller keeps it in.
type Report struct {
	Conductor, Kept string
}

// HeldPass is a review pass that swarm.sh review held until a parent story finished: the head it
// passed (Recorded), the PR's head now (Current, "" when it was not read), and whether the hold has
// cleared. Plan acts on a cleared one only: on the recorded head when the PR is still there, and with
// a need line when the head moved, as the review agent must look at the new head.
type HeldPass struct {
	Slug, URL         string
	Recorded, Current string
	Cleared           bool
}

// LeadItem is a story or epic on the board whose kind: is lead, and its status:.
type LeadItem struct {
	Slug, Status string
}

// Inputs is what a tick's plan reads.
type Inputs struct {
	Now         time.Time
	Reports     []Report   // the uncollected reports
	Stalls      []string   // swarm.sh stalls' lines, as it prints them
	Held        []HeldPass // the held review passes
	Last        Times      // when tidy, a collect and a release last ran
	TidyMinutes int        // the tidy_minutes setting
	OverLoad    bool       // the load average per core is over max_load
	Woken       []string   // the conductors the last tick woke
	Lead        []LeadItem // the board's kind: lead stories and epics
	Note        string     // the note file a wake sends

	// Resumes is the drive's resumes of each failed step-up since it first failed, by slug (StepUpLog's Tries).
	Resumes map[string]int
}

const statusReady = "ready"

// The three stalls lines a tick acts on, from internal/stalls. Both finish forms name an active epic
// with no stories left; the idle conductor's line names it twice, and so does the failed step-up's
// line its story, so both must agree.
var (
	finishLine = regexp.MustCompile(`^idle: .+, exit: swarm\.sh finish ([a-z0-9-]+)$`)
	idleLine   = regexp.MustCompile(`^idle: conductor (\S+) is idle with .+ startable, for \S+, exit: swarm\.sh tell (\S+) note <file>$`)
	stepUpLine = regexp.MustCompile(`^idle: ([a-z0-9-]+)'s step-up failed to start, for \S+, exit: swarm\.sh step-up --resume ([a-z0-9-]+)$`)
)

// Plan gives one tick's actions, in the order to run them, and its needs, one line each. A kind:
// lead story or epic is never acted on. While load is over max_load the wake and the step-up resume,
// the actions that start new work, are held and a need says so. A failed step-up is resumed one story
// a tick and MaxResumes times a story (resumes). This tick's collects count as a collect at Now, so
// tidy follows them.
func Plan(in Inputs) ([]Action, []string) {
	lead := map[string]bool{}
	var needs []string
	for _, l := range in.Lead {
		lead[l.Slug] = true
		if l.Status == statusReady {
			needs = append(needs, "lead: "+l.Slug+" is a ready kind: lead story, an owner's decision")
		}
	}
	var acts []Action
	for _, r := range in.Reports {
		acts = append(acts, Action{Kind: KindCollect, Target: r.Conductor, File: r.Kept})
		needs = append(needs, "report: "+r.Conductor+" reported, kept in "+r.Kept)
	}
	if len(in.Reports) > 0 {
		in.Last.Collect = in.Now
	}
	acts = append(acts, finishes(in.Stalls, lead)...)
	for _, h := range in.Held {
		switch {
		case !h.Cleared || h.Current == "":
			// The hold stands, or the head was not read: nothing until it clears.
		case h.Recorded != h.Current:
			needs = append(needs, "review: "+h.Slug+"'s held pass was on "+h.Recorded+", but its head is now "+h.Current+" ("+h.URL+")")
		case !lead[h.Slug]:
			acts = append(acts, Action{Kind: KindReview, Target: h.Slug, Head: h.Recorded, URL: h.URL})
		}
	}
	for _, c := range idleConductors(in.Stalls) {
		switch {
		case slices.Contains(in.Woken, c):
			needs = append(needs, "idle: conductor "+c+" is still idle after the last tick's wake")
		case in.OverLoad:
			needs = append(needs, "load: over max_load, so conductor "+c+" is not woken")
		default:
			acts = append(acts, Action{Kind: KindWake, Target: c, File: in.Note})
		}
	}
	ups, upNeeds := resumes(in.Stalls, in.Resumes, lead, in.OverLoad)
	acts, needs = append(acts, ups...), append(needs, upNeeds...)
	if TidyDue(in.Last, in.Now, in.TidyMinutes) {
		acts = append(acts, Action{Kind: KindTidy})
	}
	return acts, needs
}

// finishes are the finish actions for the stalls lines whose exit is swarm.sh finish <epic>, each
// epic once, in the order of its first line, leaving out a kind: lead epic.
func finishes(stalls []string, lead map[string]bool) []Action {
	var acts []Action
	var done []string
	for _, line := range stalls {
		m := finishLine.FindStringSubmatch(line)
		if m == nil || lead[m[1]] || slices.Contains(done, m[1]) {
			continue
		}
		done = append(done, m[1])
		acts = append(acts, Action{Kind: KindFinish, Target: m[1]})
	}
	return acts
}

// idleConductors are the conductors the stalls lines show idle with stories they could start, each
// once, in the order of their lines.
func idleConductors(stalls []string) []string {
	var out []string
	for _, line := range stalls {
		m := idleLine.FindStringSubmatch(line)
		if m == nil || m[1] != m[2] || slices.Contains(out, m[1]) {
			continue
		}
		out = append(out, m[1])
	}
	return out
}
