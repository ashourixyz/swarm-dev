package drive

// plan.go is one tick's plan: the swarm.sh commands the drive runs and the need lines it prints,
// from what the caller read off the board, events.tsv, swarm.sh stalls and herdr.

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// Kind is one of the swarm.sh commands a tick may run. The list is closed: no kind releases or edits
// code, and the one merge is a held review pass's, on the head that pass recorded (KindMerge).
type Kind string

const (
	KindCollect Kind = "close"  // swarm.sh close <conductor>, once its report is kept
	KindWake    Kind = "tell"   // swarm.sh tell <conductor> note <file>
	KindFinish  Kind = "finish" // swarm.sh finish <epic>, for an epic next names in a finish line (Finish)
	KindReview  Kind = "review" // swarm.sh review <slug> --head <sha> <url>
	KindTidy    Kind = "tidy"   // swarm.sh tidy --yes

	// KindStepUp is swarm.sh step-up --resume <slug>, for a step-up that failed to start its builder.
	KindStepUp Kind = "step-up"

	// KindMerge is swarm.sh merge --head <sha> <url>, right after the review of a held pass the swarm
	// merges (HeldPass.Merges), on the same head. swarm.sh merge still checks every rule it checks.
	KindMerge Kind = "merge"

	// KindConduct is swarm.sh conduct <epic>, for an epic next names in a conduct line (Conduct).
	KindConduct Kind = "conduct"
)

// Action is one swarm.sh command for the tick to run. Target is the conductor, epic or story slug
// it acts on; File is the report to keep (collect) or the note to send (wake); Stories is the set of
// stories a wake is for, as Inputs' Woken holds it; Head and URL are a review's.
type Action struct {
	Kind         Kind
	Target, File string
	Stories      string
	Head, URL    string
}

// Args are the action's swarm.sh arguments, and nil for a kind it does not know, so no other command
// can come out of an action. A merge with no head or no URL is nil too, so no merge runs unpinned.
// A collect is the close alone: the caller keeps the report in File before it runs it.
func (a Action) Args() []string {
	switch a.Kind {
	case KindCollect, KindFinish, KindConduct:
		return []string{string(a.Kind), a.Target}
	case KindWake:
		return []string{string(a.Kind), a.Target, "note", a.File}
	case KindReview:
		return []string{string(a.Kind), a.Target, "--head", a.Head, a.URL}
	case KindTidy:
		return []string{string(a.Kind), "--yes"}
	case KindStepUp:
		return []string{string(a.Kind), "--resume", a.Target}
	case KindMerge:
		if a.Head == "" || a.URL == "" {
			return nil
		}
		return []string{string(a.Kind), "--head", a.Head, a.URL}
	default:
		return nil
	}
}

// Report is a conductor's report that nobody has collected, the file the caller keeps it in, and the
// epic (or Backlog) its conductor ran for.
type Report struct {
	Conductor, Kept, Epic string
}

// HeldPass is a review pass that swarm.sh review held until a parent story finished: the head it
// passed (Recorded), the PR's head now (Current, "" when it was not read), and whether the hold has
// cleared. Plan acts on a cleared one only: on the recorded head when the PR is still there, and with
// a need line when the head moved, as the review agent must look at the new head. Mergeable is
// GitHub's mergeable for the PR (MERGEABLE, CONFLICTING or UNKNOWN), and Merges whether the swarm
// merges the story's PR (merge = agent, or an agreed HLD over it grants merge), both read only for a
// cleared pass whose head is the recorded one.
type HeldPass struct {
	Slug, URL         string
	Recorded, Current string
	Cleared           bool
	Mergeable         string
	Merges            bool
}

// GitHub's mergeable values that Plan reads: the PR merges into its base cleanly, or GitHub is
// still working that out, as it is for a while after the base moves.
const (
	Mergeable        = "MERGEABLE"
	MergeableUnknown = "UNKNOWN"
)

// Conduct is an epic next names in a conduct line: it is active, a story of it is ready, and no
// conductor holds it. Stale is true when its conductor's last report, the file Report, is newer than
// every change to the board that could ready a story of it, as conduct_stop reads it: a new conductor
// would stop as the last did. Reported is true when that report is there and nobody has collected it,
// as for an epic whose story turned ready after its conductor reported.
type Conduct struct {
	Epic, Report string
	Stale        bool
	Reported     bool
}

// Finish is an epic next names in a finish line: active, planned, with no story left on the board and
// no conductor at work, or (Split) split, with no child epic left there. Granted is true when the drive
// may finish it unasked: lead_epics = on, or the agreed HLD over it grants epics. Why says why the
// grants could not be read, or "".
type Finish struct {
	Epic, Why      string
	Granted, Split bool
}

// LeadItem is a story or epic on the board whose kind: is lead, its status:, and its decisions when
// every **You:** step of it has one (frontmatter.Reader.Decided), "" otherwise.
type LeadItem struct {
	Slug, Status, Decided string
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
	Lead        []LeadItem // the board's kind: lead stories and epics
	Note        string     // the note file a wake sends

	// Woken is the stories each conductor's last ok wake was for, sorted and comma-joined, by conductor.
	Woken map[string]string

	// Resumes is the drive's resumes of each failed step-up since it first failed, by slug (StepUpLog's Tries).
	Resumes map[string]int

	Conducts     []Conduct            // the epics next's conduct lines name, in their order
	ConductTried map[string]time.Time // when the drive last ran each epic's conduct, by epic
	ConductStop  string               // why no conductor may start: a running one stopped; "" when none did

	Finishes []Finish // the epics next's finish lines name, in their order
}

const statusReady = "ready"

// The two stalls lines a tick acts on, from internal/stalls. The idle conductor's line names it twice,
// and so does the failed step-up's line its story, so both must agree.
var (
	idleLine   = regexp.MustCompile(`^idle: conductor (\S+) is idle with (.+) startable, for \S+, exit: swarm\.sh tell (\S+) note <file>$`)
	stepUpLine = regexp.MustCompile(`^idle: ([a-z0-9-]+)'s step-up failed to start, for \S+, exit: swarm\.sh step-up --resume ([a-z0-9-]+)$`)
)

// Plan gives one tick's actions, in the order to run them, and its needs, one line each. A kind:
// lead story or epic is never acted on: a ready one is an owner's decision, or the lead's to run once
// every **You:** step of it has a decision, its need line naming them. An idle conductor is woken only when
// its idle line names other stories than its last ok wake was for (Woken); while they are the same, a
// need line says it is still idle. An epic next names in a finish line is finished only when it
// is Granted; otherwise a need line hands it to the lead, who checks its Done when. While load is over max_load the wake and the step-up resume,
// the actions that start new work, are held and a need says so. A failed step-up is resumed one story
// a tick and MaxResumes times a story (resumes). One conductor starts a tick (conducts), and none
// while load is over max_load. This tick's collects count as a collect at Now, so tidy follows them.
func Plan(in Inputs) ([]Action, []string) {
	lead := map[string]bool{}
	var needs []string
	for _, l := range in.Lead {
		lead[l.Slug] = true
		switch {
		case l.Status != statusReady:
		case l.Decided != "":
			needs = append(needs, "lead: "+l.Slug+" is a ready kind: lead story, the lead's to run, "+l.Decided)
		default:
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
	ends, endNeeds := finishes(in.Finishes, lead)
	acts, needs = append(acts, ends...), append(needs, endNeeds...)
	for _, h := range in.Held {
		switch {
		case !h.Cleared || h.Current == "":
			// The hold stands, or the head was not read: nothing until it clears.
		case h.Recorded != h.Current:
			needs = append(needs, "review: "+h.Slug+"'s held pass was on "+h.Recorded+", but its head is now "+h.Current+" ("+h.URL+")")
		case !lead[h.Slug]:
			acts = append(acts, heldActs(h)...)
		}
	}
	for _, i := range idleConductors(in.Stalls) {
		c := i.name
		switch {
		case in.Woken[c] == i.stories:
			needs = append(needs, "idle: conductor "+c+" is still idle after the last tick's wake")
		case in.OverLoad:
			needs = append(needs, "load: over max_load, so conductor "+c+" is not woken")
		default:
			acts = append(acts, Action{Kind: KindWake, Target: c, File: in.Note, Stories: i.stories})
		}
	}
	ups, upNeeds := resumes(in.Stalls, in.Resumes, lead, in.OverLoad)
	acts, needs = append(acts, ups...), append(needs, upNeeds...)
	starts, startNeeds := conducts(in, lead)
	acts, needs = append(acts, starts...), append(needs, startNeeds...)
	if TidyDue(in.Last, in.Now, in.TidyMinutes) {
		acts = append(acts, Action{Kind: KindTidy})
	}
	return acts, needs
}

// heldActs are the actions for a cleared held pass whose head is the recorded one: its review, then
// its merge on that head when the swarm merges it and GitHub reads the PR as clean against the base.
// While GitHub is still working that out, a pass the swarm merges waits for the next tick, its record
// kept, since the review removes the record and no later tick would merge it. A pass the user merges,
// or one that conflicts, is reviewed alone: the review hands it on, and wait --lead's unmerged: or
// conflict: line names it to the lead.
func heldActs(h HeldPass) []Action {
	if h.Merges && h.Mergeable == MergeableUnknown {
		return nil
	}
	acts := []Action{{Kind: KindReview, Target: h.Slug, Head: h.Recorded, URL: h.URL}}
	if h.Merges && h.Mergeable == Mergeable {
		acts = append(acts, Action{Kind: KindMerge, Target: h.Slug, Head: h.Recorded, URL: h.URL})
	}
	return acts
}

// Runs reports whether a runs, given the actions that failed earlier in the tick: a merge runs only
// when its story's review did not fail, as swarm.sh merge takes only a story in review. Every other
// action runs.
func Runs(a Action, failed []Action) bool {
	return a.Kind != KindMerge || !slices.ContainsFunc(failed, func(f Action) bool {
		return f.Kind == KindReview && f.Target == a.Target
	})
}

// finishes are the finish actions for the epics of fs that are Granted, each once, in their order,
// leaving out a kind: lead epic, and a need line for each of the rest: the lead checks its Done when
// and runs the finish.
func finishes(fs []Finish, lead map[string]bool) ([]Action, []string) {
	var acts []Action
	var needs, done []string
	for _, f := range fs {
		if lead[f.Epic] || slices.Contains(done, f.Epic) {
			continue
		}
		done = append(done, f.Epic)
		left := " has no story left on the board, and "
		if f.Split {
			left = " has no child epic left on the board, and "
		}
		switch {
		case f.Granted:
			acts = append(acts, Action{Kind: KindFinish, Target: f.Epic})
		case f.Why != "":
			needs = append(needs, "finish: epic "+f.Epic+left+f.Why+
				", so it is not finished: check its Done when, then run swarm.sh finish "+f.Epic)
		default:
			needs = append(needs, "finish: epic "+f.Epic+left+"no HLD over it grants epics"+
				" with lead_epics off: check its Done when, then run swarm.sh finish "+f.Epic)
		}
	}
	return acts, needs
}

// planIdle is a conductor a stalls line shows idle, and the stories it could start, sorted and
// comma-joined, so two lines that name one set in another order give the same text.
type planIdle struct{ name, stories string }

// idleConductors are the conductors the stalls lines show idle with stories they could start, each
// once, in the order of their lines.
func idleConductors(stalls []string) []planIdle {
	var out []planIdle
	for _, line := range stalls {
		m := idleLine.FindStringSubmatch(line)
		if m == nil || m[1] != m[3] || slices.ContainsFunc(out, func(i planIdle) bool { return i.name == m[1] }) {
			continue
		}
		stories := strings.Split(m[2], ", ")
		slices.Sort(stories)
		out = append(out, planIdle{name: m[1], stories: strings.Join(stories, ",")})
	}
	return out
}

// conducts is the one conductor start of a tick (in's Conducts, ConductTried and ConductStop), for an
// epic of Conducts that is no kind: lead epic and is not Stale: the one the drive tried longest ago,
// one never tried first, and of equals the first. So an epic whose start keeps failing takes its turn
// and does not hold up the rest. A Stale epic gets a need line in place of a start, and so does a
// Reported one whose report this tick does not collect (in's Reports): swarm.sh conduct deletes an
// earlier run's report, so the lead would never read it. While load is over
// max_load every epic gets one and none starts. While ConductStop says why no conductor may start,
// one need line says so and none starts.
func conducts(in Inputs, lead map[string]bool) ([]Action, []string) {
	var can, needs []string
	for _, c := range in.Conducts {
		switch {
		case lead[c.Epic]:
		case c.Stale:
			needs = append(needs, "conduct: no conductor started for epic "+c.Epic+": no story or epic changed after "+
				c.Report+", so a new one would stop as the last did; read it")
		case c.Reported && !slices.ContainsFunc(in.Reports, func(r Report) bool { return r.Epic == c.Epic }):
			needs = append(needs, "conduct: no conductor started for epic "+c.Epic+": its conductor's report "+c.Report+
				" is not collected yet, and a new conductor would delete it; a later tick collects it, then starts one")
		case in.OverLoad:
			needs = append(needs, "load: over max_load, so no conductor is started for epic "+c.Epic)
		default:
			can = append(can, c.Epic)
		}
	}
	if len(can) == 0 {
		return nil, needs
	}
	if in.ConductStop != "" {
		return nil, append(needs, "conduct: no conductor started: "+in.ConductStop)
	}
	pick := can[0]
	for _, e := range can[1:] {
		if in.ConductTried[e].Before(in.ConductTried[pick]) {
			pick = e
		}
	}
	return []Action{{Kind: KindConduct, Target: pick}}, needs
}
