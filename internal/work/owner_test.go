package work

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

const (
	ownerTestNow  = 1_000_000.0
	ownerTestHead = "abc"
	ownerTestURL  = "https://github.com/o/r/pull/7"
	ownerTestPass = "head: abc\n\n## Findings\n\nnone\n"
	ownerTestFix  = "head: abc\n\n## Findings\n\n- a.go:3 is wrong\n"
	ownerTestErr  = "herdr agent list timed out"
)

// ownerTestFM is front matter from key=value words.
func ownerTestFM(kv ...string) map[string]string {
	fm := map[string]string{}
	for _, w := range kv {
		k, v, _ := strings.Cut(w, "=")
		fm[k] = v
	}
	return fm
}

// ownerTestWorld is a board and facts a test changes: story s of the active epic e, whose conductor
// runs, under merge = agent, beside the open story p.
type ownerTestWorld struct {
	b stalls.Board
	f OwnerFacts
}

func ownerTestNew(fm ...string) *ownerTestWorld {
	w := &ownerTestWorld{
		b: stalls.Board{Now: ownerTestNow, Merge: "agent", Stories: map[string]stalls.Story{}, Epics: map[string]string{},
			EpicFM: map[string]map[string]string{}, Events: map[touchesrows.EventKey][]float64{}, Reports: map[string]bool{},
			Held: map[string]bool{}},
		f: OwnerFacts{Users: map[OwnerItem]string{}, PRs: map[string]OwnerPR{}, Holds: map[string]string{}},
	}
	w.epic("e", "status=active")
	w.conductor("e")
	w.b.Stories["p"] = stalls.Story{FM: ownerTestFM("status=ready", "kind=code", "epic=e")}
	w.b.Stories["s"] = stalls.Story{FM: ownerTestFM(append([]string{"status=ready", "kind=code", "epic=e"}, fm...)...)}
	return w
}

func (w *ownerTestWorld) epic(slug string, fm ...string) {
	w.b.EpicFM[slug] = ownerTestFM(fm...)
	w.b.Epics[slug] = w.b.EpicFM[slug]["status"]
}

// conductor starts epic's conductor: its ok conduct line and its pane.
func (w *ownerTestWorld) conductor(epic string) {
	w.b.Events[touchesrows.EventKey{Command: "conduct", Target: epic}] = []float64{ownerTestNow - 60}
	w.agent("conduct-"+epic, "working")
}

// agent lists an agent, or changes its status; "gone" takes it off the list.
func (w *ownerTestWorld) agent(name, status string) {
	w.f.Agents = slices.DeleteFunc(slices.Clone(w.f.Agents), func(a OwnerAgent) bool { return a.Name == name })
	if status != "gone" {
		w.f.Agents = append(w.f.Agents, OwnerAgent{Name: name, Status: status, Review: strings.HasPrefix(name, "review-")})
	}
}

func (w *ownerTestWorld) set(slug string, change func(*stalls.Story)) {
	s := w.b.Stories[slug]
	s.FM = maps.Clone(s.FM)
	change(&s)
	w.b.Stories[slug] = s
}

func (w *ownerTestWorld) fm(key, value string) {
	w.set("s", func(s *stalls.Story) { s.FM[key] = value })
}

// build starts s's builder.
func (w *ownerTestWorld) build() {
	w.set("s", func(s *stalls.Story) { s.Worktree = true })
	w.agent("s", "working")
}

func (w *ownerTestWorld) pr(change func(*OwnerPR)) {
	p := OwnerPR{URL: ownerTestURL, Head: ownerTestHead}
	change(&p)
	w.f.PRs["s"] = p
}

// round starts s's review agent on a round; file ends the round with that findings file.
func (w *ownerTestWorld) round() {
	w.set("s", func(s *stalls.Story) { s.Briefed, s.BriefAt, s.Findings, s.Review = true, 10, false, nil })
	w.agent("review-s", "working")
}

func (w *ownerTestWorld) file(text string) {
	w.set("s", func(s *stalls.Story) {
		s.Findings, s.FindingsAt, s.Review = true, 20, &stalls.Review{Text: text, MTime: 20}
	})
	w.agent("review-s", "idle")
}

func (w *ownerTestWorld) want(t *testing.T, step string, it OwnerItem, role OwnerRole, kind OwnerWaitKind, name string) {
	t.Helper()
	want := Owner{Role: role, Wait: OwnerWait{kind, name}}
	if got := OwnerOf(w.b, it, w.f); got != want {
		t.Errorf("%s: got %+v, want %+v", step, got, want)
	}
}

func (w *ownerTestWorld) story(t *testing.T, step string, role OwnerRole, kind OwnerWaitKind, name string) {
	t.Helper()
	w.want(t, step, OwnerItem{Slug: "s"}, role, kind, name)
}

// TestOwnerWalk takes one story from blocked to merged. At each step the facts of the step before stay
// where they can, so more than one row matches: it goes red when a row of ownerRows is removed, or two
// that can match at once swap.
func TestOwnerWalk(t *testing.T) {
	w := ownerTestNew("status=blocked", "depends_on=[p]")
	w.story(t, "blocked", OwnerConductor, OwnerWaitDependency, "p")

	w.b.Held["s"], w.f.Holds["s"] = true, "wait for the demo"
	w.story(t, "held by the lead while blocked", OwnerLead, OwnerWaitHold, "wait for the demo")
	w.f.Users[OwnerItem{Slug: "s"}] = "later story"
	w.story(t, "the user's while held", OwnerUser, OwnerWaitUser, "later story")
	delete(w.b.Held, "s")
	delete(w.f.Holds, "s")
	delete(w.f.Users, OwnerItem{Slug: "s"})

	w.fm("status", "ready")
	w.fm("depends_on", "")
	w.story(t, "ready", OwnerConductor, OwnerWaitBuilder, "s")

	w.build()
	w.story(t, "building", OwnerBuilder, OwnerWaitBuilder, "s")
	w.agent("s", "idle")
	w.story(t, "the builder idle with no PR", OwnerBuilder, OwnerWaitBuilder, "s")
	w.agent("s", "blocked")
	w.story(t, "the builder on a prompt", OwnerUser, OwnerWaitPrompt, "s")

	w.agent("s", "working")
	w.pr(func(p *OwnerPR) { p.Pending = true })
	w.story(t, "PR open, the builder still working", OwnerBuilder, OwnerWaitBuilder, "s")
	w.agent("s", "idle")
	w.story(t, "the gap, CI pending", OwnerConductor, OwnerWaitCI, ownerTestURL)
	w.pr(func(p *OwnerPR) { p.Red = true })
	w.story(t, "the gap, a red check", OwnerBuilder, OwnerWaitCheck, ownerTestURL)
	w.pr(func(*OwnerPR) {})
	w.story(t, "the gap, green", OwnerConductor, OwnerWaitReview, "review-s")

	w.round()
	w.story(t, "under review", OwnerReviewAgent, OwnerWaitReview, "review-s")
	w.agent("s", "working")
	w.story(t, "under review, the builder working", OwnerBuilder, OwnerWaitBuilder, "s")
	w.agent("s", "idle")
	w.agent("review-s", "blocked")
	w.story(t, "the review agent on a prompt", OwnerUser, OwnerWaitPrompt, "review-s")

	w.file(ownerTestFix)
	w.story(t, "findings sent", OwnerBuilder, OwnerWaitBuilder, "s")
	w.round()
	w.story(t, "the next round", OwnerReviewAgent, OwnerWaitReview, "review-s")

	w.file(ownerTestPass)
	w.agent("s", "working")
	w.story(t, "passed", OwnerReviewAgent, OwnerWaitMerge, ownerTestURL)
	w.pr(func(p *OwnerPR) { p.Red = true })
	w.story(t, "a check red after the pass", OwnerBuilder, OwnerWaitCheck, ownerTestURL)
	w.b.Held["s"], w.f.Holds["s"] = true, "not before Monday"
	w.story(t, "held with a red check", OwnerLead, OwnerWaitHold, "not before Monday")
	delete(w.b.Held, "s")
	delete(w.f.Holds, "s")

	w.pr(func(*OwnerPR) {})
	w.fm("status", "review")
	w.f.Users[OwnerItem{Slug: "s"}] = "merge"
	w.story(t, "waiting on the user", OwnerUser, OwnerWaitUser, "merge")
	w.pr(func(p *OwnerPR) { p.Queued = true })
	w.story(t, "the user queued it", OwnerReviewAgent, OwnerWaitQueue, ownerTestURL)
	w.pr(func(p *OwnerPR) { p.Merged = true })
	w.story(t, "the user merged it by hand", OwnerLead, OwnerWaitReconcile, ownerTestURL)
	// GitHub never says both. The case holds the order of the first two rows.
	w.pr(func(p *OwnerPR) { p.Merged, p.Queued = true, true })
	w.story(t, "queued and merged", OwnerReviewAgent, OwnerWaitQueue, ownerTestURL)
}

// TestOwnerRows holds what the walk does not pass through: the lead's rows, a clash, a hold, a stacked
// story and the waits of a PR nobody can merge yet.
func TestOwnerRows(t *testing.T) {
	touch := []touchesrows.Entry{{File: "a.go"}}
	built := func(w *ownerTestWorld) { w.build(); w.agent("s", "idle"); w.pr(func(*OwnerPR) {}) }
	for _, c := range []struct {
		name   string
		fm     []string
		change func(*ownerTestWorld)
		role   OwnerRole
		kind   OwnerWaitKind
		wait   string
	}{
		{"escalated", []string{"kind=lead", "escalated_from=code", "held_for=top-rung"}, built, OwnerLead, OwnerWaitEscalated, "top-rung"},
		{"a lead story with every You: step decided", []string{"kind=lead"}, nil, OwnerLead, OwnerWaitSteps, "s"},
		{"a lead story, its dependency merged", []string{"kind=lead", "status=blocked", "depends_on=[gone]"}, nil, OwnerLead, OwnerWaitSteps, "s"},
		{"a lead story with an open dependency", []string{"kind=lead", "status=blocked", "depends_on=[p]"}, nil, OwnerConductor, OwnerWaitDependency, "p"},
		{"blocked by hand", []string{"status=blocked"}, nil, OwnerLead, OwnerWaitByHand, "s"},
		{"blocked on a hand step", []string{"status=blocked", "depends_on=[gone, operator:key]"}, nil, OwnerLead, OwnerWaitByHand, "operator:key"},
		{"readied past a hand step", []string{"depends_on=[operator:key]"}, nil, OwnerConductor, OwnerWaitBuilder, "s"},
		{"its epic's dependency open", []string{"status=blocked", "depends_on=[gone]"}, func(w *ownerTestWorld) {
			w.epic("e", "status=active", "depends_on=[dep]")
			w.epic("dep", "status=active")
		}, OwnerConductor, OwnerWaitDependency, "dep"},
		{"a clash before a hold", nil, func(w *ownerTestWorld) {
			w.set("s", func(s *stalls.Story) { s.Entries = touch })
			w.set("p", func(s *stalls.Story) { s.Entries, s.Worktree = touch, true })
			w.f.Holds["s"] = "ok (next wave)"
		}, OwnerConductor, OwnerWaitClash, "p"},
		{"a conductor's hold, as written", nil, func(w *ownerTestWorld) { w.f.Holds["s"] = "ok (next wave)" }, OwnerConductor, OwnerWaitHold, "ok (next wave)"},
		{"stacked, its parent open", []string{"stacked_on=p"}, (*ownerTestWorld).build, OwnerBuilder, OwnerWaitBuilder, "s"},
		{"stacked and passed, its parent open", []string{"stacked_on=p"}, func(w *ownerTestWorld) { built(w); w.file(ownerTestPass) },
			OwnerConductor, OwnerWaitDependency, "p"},
		{"held until a review after its parents merged", []string{"held_by=gone"}, func(w *ownerTestWorld) { built(w); w.file(ownerTestPass) },
			OwnerConductor, OwnerWaitReview, "review-s"},
		{"passed, the user's to merge, not handed on", nil, func(w *ownerTestWorld) { built(w); w.file(ownerTestPass); w.b.Merge = "human" },
			OwnerConductor, OwnerWaitReview, "review-s"},
		{"passed before a push", nil, func(w *ownerTestWorld) {
			built(w)
			w.file(ownerTestPass)
			w.pr(func(p *OwnerPR) { p.Head = "def" })
		}, OwnerConductor, OwnerWaitReview, "review-s"},
		{"passed, then the base merged in", nil, func(w *ownerTestWorld) {
			built(w)
			w.file(ownerTestPass)
			w.pr(func(p *OwnerPR) { p.Head = "def" })
			w.b.BaseMerged = map[string]map[string]string{"s": {"def": ownerTestHead}}
		}, OwnerReviewAgent, OwnerWaitMerge, ownerTestURL},
		{"passed, CI pending again", nil, func(w *ownerTestWorld) {
			built(w)
			w.file(ownerTestPass)
			w.pr(func(p *OwnerPR) { p.Pending = true })
		}, OwnerConductor, OwnerWaitCI, ownerTestURL},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := ownerTestNew(c.fm...)
			if c.change != nil {
				c.change(w)
			}
			w.story(t, c.name, c.role, c.kind, c.wait)
		})
	}
}

// TestOwnerGone runs each row whose owner can die with that agent gone. The wait stays, and the owner is
// the conductor, then the lead once the conductor is gone too, in its pane or by its report.
func TestOwnerGone(t *testing.T) {
	built := func(w *ownerTestWorld) { w.build(); w.pr(func(*OwnerPR) {}) }
	for _, c := range []struct {
		name, agent string
		change      func(*ownerTestWorld)
		kind        OwnerWaitKind
		wait        string
	}{
		{"in the merge queue", "review-s", func(w *ownerTestWorld) { built(w); w.pr(func(p *OwnerPR) { p.Queued = true }) }, OwnerWaitQueue, ownerTestURL},
		{"waiting on a dependency", "", func(w *ownerTestWorld) { w.fm("status", "blocked"); w.fm("depends_on", "p") }, OwnerWaitDependency, "p"},
		{"a red check", "s", func(w *ownerTestWorld) { built(w); w.pr(func(p *OwnerPR) { p.Red = true }) }, OwnerWaitCheck, ownerTestURL},
		{"passed", "review-s", func(w *ownerTestWorld) { built(w); w.file(ownerTestPass) }, OwnerWaitMerge, ownerTestURL},
		{"building", "s", (*ownerTestWorld).build, OwnerWaitBuilder, "s"},
		{"findings sent", "s", func(w *ownerTestWorld) { built(w); w.file(ownerTestFix) }, OwnerWaitBuilder, "s"},
		{"under review", "review-s", func(w *ownerTestWorld) { built(w); w.agent("s", "idle"); w.round() }, OwnerWaitReview, "review-s"},
		{"the gap", "s", func(w *ownerTestWorld) { built(w); w.pr(func(p *OwnerPR) { p.Pending = true }) }, OwnerWaitCI, ownerTestURL},
		{"no build", "", func(*ownerTestWorld) {}, OwnerWaitBuilder, "s"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := ownerTestNew()
			c.change(w)
			w.agent(c.agent, "gone")
			w.story(t, "its agent gone", OwnerConductor, c.kind, c.wait)
			w.b.Reports["e"] = true
			w.story(t, "the conductor reported", OwnerLead, c.kind, c.wait)
			delete(w.b.Reports, "e")
			w.agent("conduct-e", "gone")
			w.story(t, "the conductor's pane gone", OwnerLead, c.kind, c.wait)
		})
	}
}

// TestOwnerNames: an agent is matched to its item by its whole name and, where a builder and a review
// agent can share one, by its role.
func TestOwnerNames(t *testing.T) {
	w := ownerTestNew()
	w.build()
	w.agent("s", "gone")
	w.agent("s-done", "working")
	w.story(t, "another agent's name starts with the slug", OwnerConductor, OwnerWaitBuilder, "s")

	w = ownerTestNew()
	w.b.Stories["review-s"] = stalls.Story{FM: ownerTestFM("status=ready", "epic=e"), Worktree: true}
	w.f.Agents = append(w.f.Agents, OwnerAgent{Name: "review-s", Status: "working"}) // review-s's builder
	w.build()
	w.agent("s", "idle")
	w.pr(func(*OwnerPR) {})
	w.set("s", func(s *stalls.Story) { s.Briefed = true })
	w.story(t, "story review-s's builder is not s's review agent", OwnerConductor, OwnerWaitReview, "review-s")
	w.want(t, "story review-s", OwnerItem{Slug: "review-s"}, OwnerBuilder, OwnerWaitBuilder, "review-s")
	w.agent("review-s", "working") // s's review agent
	w.story(t, "s's review agent", OwnerReviewAgent, OwnerWaitReview, "review-s")
	w.want(t, "story review-s, its builder gone", OwnerItem{Slug: "review-s"}, OwnerConductor, OwnerWaitBuilder, "review-s")

	// The same two stories with slugs herdr cuts: both agents' names are the first 32 characters.
	long := "a-story-whose-slug-herdr-has-to-cut"
	cut := stalls.ReviewName(long)
	w = ownerTestNew()
	w.b.Stories[long] = stalls.Story{FM: ownerTestFM("status=ready", "epic=e"), Worktree: true, Briefed: true}
	w.f.PRs[long] = OwnerPR{URL: ownerTestURL, Head: ownerTestHead}
	w.f.Agents = append(w.f.Agents, OwnerAgent{Name: cut, Status: "working"})
	w.want(t, "an agent agents.tsv gives no role", OwnerItem{Slug: long}, OwnerReviewAgent, OwnerWaitReview, cut)
	w.b.Stories["review-"+long] = stalls.Story{FM: ownerTestFM("status=ready", "epic=e"), Worktree: true}
	w.want(t, "a builder of the same cut name", OwnerItem{Slug: long}, OwnerConductor, OwnerWaitReview, cut)
}

// TestOwnerEpics has a case for each row of the epic's table, in its order.
func TestOwnerEpics(t *testing.T) {
	e := OwnerItem{Epic: true, Slug: "e"}
	w := ownerTestNew()
	w.want(t, "its stories open", e, OwnerConductor, OwnerWaitStories, "p, s")
	w.agent("conduct-e", "gone")
	w.want(t, "its conductor gone", e, OwnerLead, OwnerWaitStories, "p, s")
	w.agent("conduct-e", "blocked")
	w.want(t, "its conductor on a prompt", e, OwnerUser, OwnerWaitPrompt, "conduct-e")
	w.agent("conduct-e", "working")

	// A story and an epic of one slug.
	w.b.Stories["e"] = stalls.Story{FM: ownerTestFM("status=later")}
	w.f.Users[OwnerItem{Slug: "e"}] = "later story"
	w.want(t, "a story of the epic's slug is the user's", OwnerItem{Slug: "e"}, OwnerUser, OwnerWaitUser, "later story")
	w.want(t, "the epic is not", e, OwnerConductor, OwnerWaitStories, "p, s")
	delete(w.b.Stories, "e")

	w.epic("e", "status=draft", "depends_on=[dep]")
	w.epic("dep", "status=active")
	w.want(t, "a dependency open", e, OwnerLead, OwnerWaitDependency, "dep")
	w.f.Users[e] = "draft epic"
	w.want(t, "a draft of the user's", e, OwnerUser, OwnerWaitUser, "draft epic")
	delete(w.f.Users, e)
	w.epic("e", "status=draft")
	w.want(t, "a draft the lead sets active", e, OwnerLead, OwnerWaitActive, "e")

	w.epic("e", "status=split", "depends_on=[dep]")
	w.epic("kid-b", "status=active", "parent=e")
	w.epic("kid-a", "status=later", "parent=e")
	w.epic("kid-c", "status=done", "parent=e")
	w.want(t, "split", e, OwnerLead, OwnerWaitChildren, "kid-a, kid-b")
	delete(w.b.EpicFM, "kid-a")
	delete(w.b.Epics, "kid-a")
	w.epic("kid-b", "status=done", "parent=e")
	w.b.Stories["kid-b"] = stalls.Story{FM: ownerTestFM("status=ready")} // no child, though it shares the slug
	w.want(t, "split, no child left", e, OwnerLead, OwnerWaitFinish, "e")

	w.epic("e", "status=active")
	w.b.Stories = map[string]stalls.Story{"after": {FM: ownerTestFM("status=blocked", "kind=lead", "epic=e", "after=e")}}
	w.want(t, "no stories left", e, OwnerLead, OwnerWaitFinish, "e")
	w.b.Events = nil
	w.b.Stories = nil
	w.want(t, "no stories planned", e, OwnerLead, OwnerWaitPlan, "e")
}

// TestOwnerUnread: with herdr's list unread, an owner that turns on it is not known, with the reason and
// the wait where the rows before the agents' give one. What the board or GitHub settles alone stands.
func TestOwnerUnread(t *testing.T) {
	unread := func(change func(*ownerTestWorld)) *ownerTestWorld {
		w := ownerTestNew()
		change(w)
		w.f.Agents, w.f.AgentsErr = nil, ownerTestErr
		return w
	}
	for _, c := range []struct {
		name   string
		change func(*ownerTestWorld)
		want   Owner
	}{
		{"no build, a conductor in the log", func(*ownerTestWorld) {}, Owner{OwnerNotKnown, OwnerWait{OwnerWaitBuilder, "s"}, ownerTestErr}},
		{"no build, no conductor", func(w *ownerTestWorld) { w.b.Reports["e"] = true }, Owner{Role: OwnerLead, Wait: OwnerWait{OwnerWaitBuilder, "s"}}},
		{"building", (*ownerTestWorld).build, Owner{Role: OwnerNotKnown, Why: ownerTestErr}},
		{"a red check", func(w *ownerTestWorld) { w.build(); w.pr(func(p *OwnerPR) { p.Red = true }) },
			Owner{OwnerNotKnown, OwnerWait{OwnerWaitCheck, ownerTestURL}, ownerTestErr}},
		{"held, no build", func(w *ownerTestWorld) { w.b.Held["s"], w.f.Holds["s"] = true, "why" }, Owner{Role: OwnerLead, Wait: OwnerWait{OwnerWaitHold, "why"}}},
		{"held, its builder may be on a prompt", func(w *ownerTestWorld) { w.build(); w.b.Held["s"], w.f.Holds["s"] = true, "why" },
			Owner{OwnerNotKnown, OwnerWait{OwnerWaitHold, "why"}, ownerTestErr}},
		{"merged", func(w *ownerTestWorld) { w.build(); w.pr(func(p *OwnerPR) { p.Merged = true }) },
			Owner{Role: OwnerLead, Wait: OwnerWait{OwnerWaitReconcile, ownerTestURL}}},
		{"the user's", func(w *ownerTestWorld) { w.build(); w.f.Users[OwnerItem{Slug: "s"}] = "merge" },
			Owner{Role: OwnerUser, Wait: OwnerWait{OwnerWaitUser, "merge"}}},
	} {
		if got := OwnerOf(unread(c.change).b, OwnerItem{Slug: "s"}, unread(c.change).f); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	w := unread(func(*ownerTestWorld) {})
	if got := OwnerOf(w.b, OwnerItem{Epic: true, Slug: "e"}, w.f); got.Role != OwnerNotKnown || got.Why != ownerTestErr {
		t.Errorf("an epic whose conductor runs in the log: got %+v, want not known", got)
	}
}

// ownerTestAxis is one thing that varies: its values, by name.
type ownerTestAxis map[string]func(*ownerTestWorld)

// TestOwnerEveryState runs every combination of a story's status, kind, builder, review, PR, conductor,
// dependency and hold, with herdr's list read and not. Each has one owner that is there to act and a
// wait; not known comes only with the list unread, and with its reason.
func TestOwnerEveryState(t *testing.T) {
	none := func(*ownerTestWorld) {}
	fm := func(key string, values ...string) ownerTestAxis {
		a := ownerTestAxis{}
		for _, v := range values {
			a[key+"="+v] = func(w *ownerTestWorld) { w.fm(key, v) }
		}
		return a
	}
	builder, review := ownerTestAxis{"no build": none}, ownerTestAxis{"no review": none}
	for _, st := range []string{"working", "idle", "done", "blocked", "unknown", "gone"} {
		builder["builder "+st] = func(w *ownerTestWorld) { w.build(); w.agent("s", st) }
		review["round, agent "+st] = func(w *ownerTestWorld) { w.round(); w.agent("review-s", st) }
	}
	for name, text := range map[string]string{"passed": ownerTestPass, "findings": ownerTestFix, "another head": "head: old\n\n## Findings\n\nnone\n"} {
		review[name] = func(w *ownerTestWorld) { w.round(); w.file(text) }
		review[name+", agent gone"] = func(w *ownerTestWorld) { w.round(); w.file(text); w.agent("review-s", "gone") }
	}
	review["stopped"] = func(w *ownerTestWorld) { w.round(); w.set("s", func(s *stalls.Story) { s.Stopped = true }) }
	pr := func(change func(*OwnerPR)) func(*ownerTestWorld) { return func(w *ownerTestWorld) { w.pr(change) } }
	axes := []ownerTestAxis{
		fm("status", "ready", "blocked", "review", "later", "draft", ""),
		fm("kind", "", "code", "docs", "chore", "lead", "operator"),
		builder, review,
		{"no PR": none, "PR green": pr(func(*OwnerPR) {}), "PR pending": pr(func(p *OwnerPR) { p.Pending = true }),
			"PR red": pr(func(p *OwnerPR) { p.Red = true }), "PR queued": pr(func(p *OwnerPR) { p.Queued = true }),
			"PR merged": pr(func(p *OwnerPR) { p.Merged = true })},
		{"conductor": none, "conductor gone": func(w *ownerTestWorld) { w.agent("conduct-e", "gone") },
			"no conductor": func(w *ownerTestWorld) { w.b.Reports["e"] = true; w.agent("conduct-e", "gone") }},
		fm("depends_on", "", "p"),
		{"no hold": none, "held": func(w *ownerTestWorld) { w.b.Held["s"], w.f.Holds["s"] = true, "why" }},
		{"list read": none, "list unread": func(w *ownerTestWorld) { w.f.Agents, w.f.AgentsErr = nil, ownerTestErr }},
	}
	var walk func(i int, names []string, changes []func(*ownerTestWorld))
	walk = func(i int, names []string, changes []func(*ownerTestWorld)) {
		if i < len(axes) {
			for name, change := range axes[i] {
				walk(i+1, append(names, name), append(changes, change))
			}
			return
		}
		w := ownerTestNew()
		for _, change := range changes {
			change(w)
		}
		if bad := ownerTestWrong(w); bad != "" {
			t.Errorf("%s: %s", strings.Join(names, ", "), bad)
		}
	}
	walk(0, nil, nil)
}

// ownerTestWrong is what is wrong with s's owner in w, or "".
func ownerTestWrong(w *ownerTestWorld) string {
	o := OwnerOf(w.b, OwnerItem{Slug: "s"}, w.f)
	live := func(name string) bool {
		return slices.ContainsFunc(w.f.Agents, func(a OwnerAgent) bool { return a.Name == name })
	}
	needs := map[OwnerRole]string{OwnerConductor: "conduct-e", OwnerBuilder: "s", OwnerReviewAgent: "review-s"}
	switch {
	case o.Role == OwnerNotKnown:
		if w.f.AgentsErr == "" || o.Why != w.f.AgentsErr {
			return fmt.Sprintf("not known with the list read, or without its reason: %+v", o)
		}
		return ""
	case o.Role != OwnerUser && o.Role != OwnerLead && needs[o.Role] == "":
		return fmt.Sprintf("no owner: %+v", o)
	case needs[o.Role] != "" && !live(needs[o.Role]):
		return fmt.Sprintf("its owner is not running: %+v", o)
	case o.Wait.Kind == "" || o.Wait.Name == "":
		return fmt.Sprintf("no wait: %+v", o)
	}
	return ""
}
