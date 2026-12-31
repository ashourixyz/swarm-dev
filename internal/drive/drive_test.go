package drive

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

const (
	finishEmpty   = "idle: epic old-epic has no stories left, for 2h10m, exit: swarm.sh finish old-epic"
	finishBlocked = "idle: next-story is blocked by its epic's dependency old-epic, for 40m, exit: swarm.sh finish old-epic"
	idleConductor = "idle: conductor conduct-web is idle with a, b startable, for 1h05m, exit: swarm.sh tell conduct-web note <file>"
	readyLine     = "idle: c is ready with no build, for 30m, exit: swarm.sh story --strict c"
	note          = "/tmp/drive/wake.md"
	prURL         = "https://github.com/o/r/pull/7"
)

// commands renders each action as the swarm.sh command it runs.
func commands(acts []Action) []string {
	var out []string
	for _, a := range acts {
		out = append(out, "swarm.sh "+strings.Join(a.Args(), " "))
	}
	return out
}

func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got  %q\n want %q", what, got, want)
	}
}

// If Due ticked early, or never ticked first, the drive would spin or never start.
func TestDue(t *testing.T) {
	for _, c := range []struct {
		name      string
		last, now time.Time
		want      bool
	}{
		{"just before", t0, t0.Add(TickMinutes*time.Minute - time.Second), false},
		{"at TickMinutes", t0, t0.Add(TickMinutes * time.Minute), true},
		{"after", t0, t0.Add(time.Hour), true},
		{"first tick", time.Time{}, t0, true},
	} {
		if got := Due(c.last, c.now); got != c.want {
			t.Errorf("%s: Due = %v, want %v", c.name, got, c.want)
		}
	}
	if TickMinutes != 10 {
		t.Errorf("TickMinutes = %d, want 10", TickMinutes)
	}
}

// If Take ignored a live holder, two drives would run one board; if it never took over, a dead
// drive's pid file would stop every later one.
func TestTake(t *testing.T) {
	for _, c := range []struct {
		content string
		alive   bool
		want    Lock
	}{
		{"", false, LockTake},
		{"4242", true, LockHeld},
		{"4242", false, LockTakeOver},
	} {
		if got := Take(c.content, c.alive); got != c.want {
			t.Errorf("Take(%q, %v) = %q, want %q", c.content, c.alive, got, c.want)
		}
	}
}

// If TidyDue dropped the timer, or ignored a collect or release since the last tidy, closed
// conductors' panes and worktrees would pile up.
func TestTidyDue(t *testing.T) {
	const minutes = 30
	for _, c := range []struct {
		name string
		last Times
		now  time.Time
		want bool
	}{
		{"timer not yet", Times{Tidy: t0}, t0.Add(29 * time.Minute), false},
		{"timer passed", Times{Tidy: t0}, t0.Add(minutes * time.Minute), true},
		{"collect after tidy", Times{Tidy: t0, Collect: t0.Add(time.Minute)}, t0.Add(2 * time.Minute), true},
		{"release after tidy", Times{Tidy: t0, Release: t0.Add(time.Minute)}, t0.Add(2 * time.Minute), true},
		{"collect and release before tidy", Times{Tidy: t0, Collect: t0.Add(-time.Minute), Release: t0.Add(-time.Minute)}, t0.Add(time.Minute), false},
	} {
		if got := TidyDue(c.last, c.now, minutes); got != c.want {
			t.Errorf("%s: TidyDue = %v, want %v", c.name, got, c.want)
		}
	}
}

// busy is a tick with one of each action and each need.
func busy() Inputs {
	return Inputs{
		Now:     t0,
		Reports: []Report{{Conductor: "conduct-api", Kept: ".swarm/drive/conduct-api.md"}},
		Stalls: []string{finishEmpty, finishBlocked, idleConductor, readyLine,
			"idle: conductor conduct-ops is idle with d startable, for 20m, exit: swarm.sh tell conduct-ops note <file>"},
		Held: []HeldPass{
			{Slug: "child", URL: prURL, Recorded: "abc123", Current: "abc123", Cleared: true},
			{Slug: "waiting", URL: prURL, Recorded: "abc123", Current: "abc123", Cleared: false},
			{Slug: "moved", URL: prURL, Recorded: "abc123", Current: "def456", Cleared: true},
		},
		Last:        Times{Tidy: t0.Add(-time.Minute)},
		TidyMinutes: 30,
		Woken:       map[string]string{"conduct-ops": "d"},
		Lead:        []LeadItem{{Slug: "owner-call", Status: "ready"}, {Slug: "later-call", Status: "blocked"}},
		Note:        note,
		Conducts:    []Conduct{{Epic: "web-next"}},
		Finishes: []Finish{{Epic: "old-epic", Granted: true}, {Epic: "old-epic", Granted: true}, {Epic: "asked-epic"},
			{Epic: "unread-epic", Why: "swarm.sh grants unread-epic failed (exit 2)"}},
	}
}

// If any action or need went missing, or took another form, the drive would skip a lead's step or
// run a command swarm.sh does not take. If it finished an epic with no grant, or one whose grants it
// could not read, it would take the lead's check of the Done when; if it finished one twice, or from
// a stalls line in place of next's finish line, a finish would run that next does not name.
func TestPlanActionsAndNeeds(t *testing.T) {
	acts, needs := Plan(busy())
	sameLines(t, "actions", commands(acts), []string{
		"swarm.sh close conduct-api",
		"swarm.sh finish old-epic",
		"swarm.sh review child --head abc123 " + prURL,
		"swarm.sh tell conduct-web note " + note,
		"swarm.sh conduct web-next",
		"swarm.sh tidy --yes",
	})
	if acts[0].File != ".swarm/drive/conduct-api.md" {
		t.Errorf("collect keeps its report in %q, want .swarm/drive/conduct-api.md", acts[0].File)
	}
	sameLines(t, "needs", needs, []string{
		"lead: owner-call is a ready kind: lead story, an owner's decision",
		"report: conduct-api reported, kept in .swarm/drive/conduct-api.md",
		"finish: epic asked-epic has no story left on the board, and no HLD over it grants epics with lead_epics off: " +
			"check its Done when, then run swarm.sh finish asked-epic",
		"finish: epic unread-epic has no story left on the board, and swarm.sh grants unread-epic failed (exit 2), " +
			"so it is not finished: check its Done when, then run swarm.sh finish unread-epic",
		"review: moved's held pass was on abc123, but its head is now def456 (" + prURL + ")",
		"idle: conductor conduct-ops is still idle after the last tick's wake",
	})
}

// If tidy waited for the next tick after a collect, closed conductors' panes would stay a whole
// tick; if it ran with nothing new and no timer, every tick would tidy.
func TestPlanTidyFollowsCollect(t *testing.T) {
	in := Inputs{Now: t0, Last: Times{Tidy: t0.Add(-time.Minute)}, TidyMinutes: 30}
	if acts, _ := Plan(in); len(acts) != 0 {
		t.Errorf("a quiet tick plans %q, want nothing", commands(acts))
	}
	in.Reports = []Report{{Conductor: "conduct-api", Kept: "k.md"}}
	acts, _ := Plan(in)
	sameLines(t, "collect tick", commands(acts), []string{"swarm.sh close conduct-api", "swarm.sh tidy --yes"})
}

// If Plan woke a conductor again for the stories its last ok wake was for, an idle conductor would
// re-read its session for nothing; if it did not wake one whose stories changed, or that had no wake,
// new work would wait. If the order of the stories counted, a line that lists them another way would
// wake it again. If the wake did not carry its stories, no later tick could compare them. Each row
// goes red.
func TestPlanWakesOnChangedStories(t *testing.T) {
	still := []string{"idle: conductor conduct-web is still idle after the last tick's wake"}
	for _, c := range []struct {
		name  string
		woken map[string]string
		wakes bool
	}{
		{"never woken", nil, true},
		{"another conductor woken for them", map[string]string{"conduct-ops": "a,b"}, true},
		{"woken for the same", map[string]string{"conduct-web": "a,b"}, false},
		{"woken for fewer", map[string]string{"conduct-web": "a"}, true},
		{"woken for more", map[string]string{"conduct-web": "a,b,c"}, true},
		{"woken with no stories logged", map[string]string{"conduct-web": ""}, true},
	} {
		for _, line := range []string{idleConductor, strings.Replace(idleConductor, "a, b", "b, a", 1)} {
			acts, needs := Plan(Inputs{Now: t0, Last: Times{Tidy: t0}, TidyMinutes: 30, Stalls: []string{line}, Woken: c.woken, Note: note})
			var want []Action
			wantNeeds := still
			if c.wakes {
				want, wantNeeds = []Action{{Kind: KindWake, Target: "conduct-web", File: note, Stories: "a,b"}}, nil
			}
			if !slices.Equal(acts, want) {
				t.Errorf("%s, line %q: actions %+v, want %+v", c.name, line, acts, want)
			}
			sameLines(t, c.name+": needs", needs, wantNeeds)
		}
	}
}

// If the load hold dropped more than the wake and the conductor start, an overloaded machine would
// stop collecting and finishing too; if it dropped either silently, the lead would not know why a
// conductor sat idle or never started.
func TestLoadHoldsTheWakeAndTheStartOnly(t *testing.T) {
	calm, calmNeeds := Plan(busy())
	in := busy()
	in.OverLoad = true
	loaded, needs := Plan(in)
	var want []Action
	for _, a := range calm {
		if a.Kind != KindWake && a.Kind != KindConduct {
			want = append(want, a)
		}
	}
	sameLines(t, "actions under load", commands(loaded), commands(want))
	// The hold need takes the wake's place, before conduct-ops's still-idle line.
	wantNeeds := slices.Insert(slices.Clone(calmNeeds), len(calmNeeds)-1, "load: over max_load, so conductor conduct-web is not woken")
	wantNeeds = append(wantNeeds, "load: over max_load, so no conductor is started for epic web-next")
	sameLines(t, "needs under load", needs, wantNeeds)
}

// If a tick started every epic's conductor at once, a board with many epics would load the machine in
// one go; if an epic whose start keeps failing came first every tick, or two failing ones took turns,
// the epics after them would never start; if a kind: lead epic or a stale one started, the drive would
// take an owner's step or start a conductor that stops as the last did; if one started while a running
// conductor stopped on an expired login or an API error, it would stop the same way; if any of these
// went without its need line, the lead would not know why an epic has no conductor. Each row goes red.
func TestPlanConductsOnePerTick(t *testing.T) {
	abc := []Conduct{{Epic: "a"}, {Epic: "b"}, {Epic: "c"}}
	stale := []Conduct{{Epic: "a", Report: ".swarm/conduct-a.report.md", Stale: true}, {Epic: "b"}}
	staleNeed := "conduct: no conductor started for epic a: no story or epic changed after .swarm/conduct-a.report.md, " +
		"so a new one would stop as the last did; read it"
	stop := "conduct-x stopped on an expired login, which would stop a new one too"
	for _, c := range []struct {
		name     string
		cs       []Conduct
		tried    map[string]time.Time
		lead     []LeadItem
		overLoad bool
		stop     string
		acts     []string
		needs    []string
	}{
		{"three epics start one, the first", abc, nil, nil, false, "", []string{"swarm.sh conduct a"}, nil},
		{"one tried last tick waits its turn", abc, map[string]time.Time{"a": t0}, nil, false, "", []string{"swarm.sh conduct b"}, nil},
		{"two that keep failing let the third start", abc, map[string]time.Time{"a": t0, "b": t0.Add(time.Minute)}, nil, false, "",
			[]string{"swarm.sh conduct c"}, nil},
		{"with every one tried, the one tried longest ago", abc, map[string]time.Time{"a": t0.Add(time.Minute), "b": t0, "c": t0.Add(time.Hour)},
			nil, false, "", []string{"swarm.sh conduct b"}, nil},
		{"a kind: lead epic never starts", abc, nil, []LeadItem{{Slug: "a", Status: "active"}}, false, "", []string{"swarm.sh conduct b"}, nil},
		{"a stale one gets a need line, the next starts", stale, nil, nil, false, "", []string{"swarm.sh conduct b"}, []string{staleNeed}},
		{"over max_load none starts, and each says so", abc, nil, nil, true, "", nil, []string{
			"load: over max_load, so no conductor is started for epic a",
			"load: over max_load, so no conductor is started for epic b",
			"load: over max_load, so no conductor is started for epic c",
		}},
		{"a stopped conductor stops every start, in one line", abc, nil, nil, false, stop, nil, []string{"conduct: no conductor started: " + stop}},
	} {
		in := Inputs{Now: t0, Last: Times{Tidy: t0}, TidyMinutes: 30, Conducts: c.cs, ConductTried: c.tried, Lead: c.lead,
			OverLoad: c.overLoad, ConductStop: c.stop}
		acts, needs := Plan(in)
		sameLines(t, c.name+": actions", commands(acts), c.acts)
		sameLines(t, c.name+": needs", needs, c.needs)
	}
}

// TestPlanConductAfterReport is the start for an epic whose story turned ready after its conductor
// reported (Conduct.Reported). If someone drops the guard, a tick that cannot collect the report starts
// a conductor anyway, and swarm.sh conduct deletes the report before the lead reads it. If someone
// guards it always, the epic waits a tick more after its collect, or for ever when the report is kept.
func TestPlanConductAfterReport(t *testing.T) {
	reported := []Conduct{{Epic: "a", Report: ".swarm/conduct-a.report.md", Reported: true}, {Epic: "b"}}
	notCollected := "conduct: no conductor started for epic a: its conductor's report .swarm/conduct-a.report.md is not collected yet, " +
		"and a new conductor would delete it; a later tick collects it, then starts one"
	for _, c := range []struct {
		name    string
		reports []Report
		acts    []string
		needs   []string
	}{
		{"collected this tick: the close comes first, then the start", []Report{{Conductor: "conduct-a", Kept: "k.md", Epic: "a"}},
			[]string{"swarm.sh close conduct-a", "swarm.sh conduct a"},
			[]string{"report: conduct-a reported, kept in k.md"}},
		{"not collected this tick: a need line, and the next epic starts", nil,
			[]string{"swarm.sh conduct b"}, []string{notCollected}},
		{"another epic's report collected: still a need line", []Report{{Conductor: "conduct-aa", Kept: "k.md", Epic: "aa"}},
			[]string{"swarm.sh close conduct-aa", "swarm.sh conduct b"},
			[]string{"report: conduct-aa reported, kept in k.md", notCollected}},
	} {
		in := Inputs{Now: t0, Last: Times{Tidy: t0}, TidyMinutes: 30, Conducts: reported, Reports: c.reports}
		acts, needs := Plan(in)
		sameLines(t, c.name+": actions", commands(acts), c.acts)
		sameLines(t, c.name+": needs", needs, c.needs)
	}
}

// If Plan acted on a kind: lead story or epic, the drive would take an owner's decision for them.
func TestLeadLeftAlone(t *testing.T) {
	in := Inputs{
		Now:         t0,
		Stalls:      []string{finishEmpty},
		Finishes:    []Finish{{Epic: "old-epic", Granted: true}, {Epic: "lead-story"}},
		Held:        []HeldPass{{Slug: "lead-story", URL: prURL, Recorded: "abc", Current: "abc", Cleared: true}},
		Last:        Times{Tidy: t0},
		TidyMinutes: 30,
		Lead:        []LeadItem{{Slug: "lead-story", Status: "blocked"}, {Slug: "old-epic", Status: "active"}},
	}
	acts, needs := Plan(in)
	if len(acts) != 0 || len(needs) != 0 {
		t.Errorf("Plan acts %q and needs %q on kind: lead items, want neither", commands(acts), needs)
	}
}

// If NewNeeds printed a standing need every tick, the lead's list would fill with repeats; if it
// remembered a need for good, a need that changed or came back would never show.
func TestNewNeeds(t *testing.T) {
	a, b, b2 := "report: x reported, kept in x.md", "idle: conductor y is still idle after the last tick's wake", "idle: conductor z is still idle after the last tick's wake"
	fresh, seen := NewNeeds([]string{a, b, a}, nil)
	sameLines(t, "first tick", fresh, []string{a, b})
	fresh, seen = NewNeeds([]string{a, b}, seen)
	sameLines(t, "same needs", fresh, nil)
	fresh, seen = NewNeeds([]string{a, b2}, seen)
	sameLines(t, "a need that changed", fresh, []string{b2})
	_, seen = NewNeeds([]string{b2}, seen)
	fresh, _ = NewNeeds([]string{a, b2}, seen)
	sameLines(t, "a need that came back", fresh, []string{a})
}

// If a kind were added that releases or edits code, an action could carry a kind outside the eight,
// or a merge could run with no pinned head, the drive could take a step only a person may take.
func TestKindsAreTheEight(t *testing.T) {
	kinds := []Kind{KindCollect, KindWake, KindFinish, KindReview, KindTidy, KindStepUp, KindMerge, KindConduct}
	var names []string
	for _, k := range kinds {
		names = append(names, string(k))
		if (Action{Kind: k, Head: "abc", URL: prURL}).Args() == nil {
			t.Errorf("kind %q has no command", k)
		}
	}
	sameLines(t, "kinds", names, []string{"close", "tell", "finish", "review", "tidy", "step-up", "merge", "conduct"})
	for _, k := range []Kind{"release", "edit", ""} {
		if args := (Action{Kind: k, Target: "x"}).Args(); args != nil {
			t.Errorf("kind %q gives command %q, want none", k, args)
		}
	}
	for _, a := range []Action{{Kind: KindMerge, Target: "x", URL: prURL}, {Kind: KindMerge, Target: "x", Head: "abc"}} {
		if args := a.Args(); args != nil {
			t.Errorf("a merge with head %q and URL %q gives command %q, want none", a.Head, a.URL, args)
		}
	}
	acts, _ := Plan(busy())
	for _, a := range acts {
		if !slices.Contains(kinds, a.Kind) {
			t.Errorf("Plan gave kind %q, not one of %q", a.Kind, kinds)
		}
	}
}

// If a held pass the swarm merges were reviewed and left, it would sit unmerged once its parent landed;
// if it merged a PR that conflicts or that GitHub has not read yet, or one the user merges, the merge
// would fail or take the user's merge; if a pass not yet read as clean were reviewed at once, its
// record would go and no later tick would merge it.
func TestPlanHeldPassMerge(t *testing.T) {
	review := "swarm.sh review child --head abc123 " + prURL
	merge := "swarm.sh merge --head abc123 " + prURL
	for _, c := range []struct {
		name      string
		merges    bool
		mergeable string
		want      []string
	}{
		{"the swarm merges a clean PR", true, Mergeable, []string{review, merge}},
		{"the swarm merges, but it conflicts", true, "CONFLICTING", []string{review}},
		{"the swarm merges, but GitHub has not read it", true, MergeableUnknown, nil},
		{"the user merges a clean PR", false, Mergeable, []string{review}},
		{"the user merges, GitHub has not read it", false, MergeableUnknown, []string{review}},
	} {
		in := Inputs{Now: t0, Last: Times{Tidy: t0}, TidyMinutes: 30, Held: []HeldPass{
			{Slug: "child", URL: prURL, Recorded: "abc123", Current: "abc123", Cleared: true, Mergeable: c.mergeable, Merges: c.merges},
		}}
		acts, needs := Plan(in)
		sameLines(t, c.name, commands(acts), c.want)
		if len(needs) != 0 {
			t.Errorf("%s: needs %q, want none", c.name, needs)
		}
	}
}

// If a merge ran after its story's review failed, swarm.sh merge would meet a story not in review;
// if another story's failure or a failed non-review stopped it, one bad step would hold every merge.
func TestRunsAfterReview(t *testing.T) {
	m := Action{Kind: KindMerge, Target: "child", Head: "abc", URL: prURL}
	for _, c := range []struct {
		name   string
		a      Action
		failed []Action
		want   bool
	}{
		{"a merge with nothing failed", m, nil, true},
		{"a merge after its review failed", m, []Action{{Kind: KindReview, Target: "child"}}, false},
		{"a merge after another story's review failed", m, []Action{{Kind: KindReview, Target: "other"}}, true},
		{"a merge after a finish of its name failed", m, []Action{{Kind: KindFinish, Target: "child"}}, true},
		{"a tidy after a review failed", Action{Kind: KindTidy}, []Action{{Kind: KindReview, Target: "child"}}, true},
	} {
		if got := Runs(c.a, c.failed); got != c.want {
			t.Errorf("%s: Runs = %v, want %v", c.name, got, c.want)
		}
	}
}
