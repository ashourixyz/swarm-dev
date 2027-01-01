// Package work says where each story and epic on the board stands. It reads nothing itself: cmd/swarm
// reads the board, git, GitHub and herdr, and hands them over.
package work

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// OwnerRole is who has to move a story or an epic next.
type OwnerRole string

// The owners. An item has one at a time.
const (
	OwnerUser        OwnerRole = "user"
	OwnerLead        OwnerRole = "lead"
	OwnerConductor   OwnerRole = "conductor"
	OwnerBuilder     OwnerRole = "builder"
	OwnerReviewAgent OwnerRole = "review agent"
	OwnerNotKnown    OwnerRole = "not known" // the owner turns on herdr's list, which was not read (Owner.Why)
)

// OwnerWaitKind is the sort of thing an item waits on.
type OwnerWaitKind string

// The kinds of wait, each with what OwnerWait.Name holds.
const (
	OwnerWaitUser       OwnerWaitKind = "the user"     // the kind of wait `waits` gives it
	OwnerWaitPrompt     OwnerWaitKind = "a prompt"     // the agent whose prompt it is
	OwnerWaitQueue      OwnerWaitKind = "merge queue"  // the PR
	OwnerWaitReconcile  OwnerWaitKind = "reconcile"    // the PR, merged while its story is on the board
	OwnerWaitHold       OwnerWaitKind = "hold"         // the hold line's why, as written
	OwnerWaitEscalated  OwnerWaitKind = "escalation"   // the story's held_for:, else its escalated_from:
	OwnerWaitSteps      OwnerWaitKind = "its steps"    // the story, which no agent builds
	OwnerWaitByHand     OwnerWaitKind = "a hand step"  // the depends_on entry no merge clears, else the story
	OwnerWaitDependency OwnerWaitKind = "dependency"   // the story or epic
	OwnerWaitCheck      OwnerWaitKind = "failed check" // the PR
	OwnerWaitCI         OwnerWaitKind = "CI"           // the PR
	OwnerWaitMerge      OwnerWaitKind = "merge"        // the PR
	OwnerWaitBuilder    OwnerWaitKind = "builder"      // the builder's name
	OwnerWaitReview     OwnerWaitKind = "review agent" // the review agent's name
	OwnerWaitClash      OwnerWaitKind = "clash"        // the story whose build it clashes with
	OwnerWaitChildren   OwnerWaitKind = "child epics"  // a split epic's open children, joined by ", "
	OwnerWaitActive     OwnerWaitKind = "going active" // the draft epic
	OwnerWaitPlan       OwnerWaitKind = "its stories"  // the epic, which has none planned
	OwnerWaitFinish     OwnerWaitKind = "finish"       // the epic, which has none left
	OwnerWaitStories    OwnerWaitKind = "stories"      // the epic's open stories, joined by ", "
)

// OwnerWait is what an item waits on.
type OwnerWait struct {
	Kind OwnerWaitKind
	Name string
}

// Owner is who owns an item and what it waits on.
type Owner struct {
	Role OwnerRole
	// Wait is zero only when Role is OwnerNotKnown and the wait turns on herdr's list too.
	Wait OwnerWait
	Why  string // why Role is OwnerNotKnown, else ""
}

// OwnerItem is a story or an epic. The two may share a slug.
type OwnerItem struct {
	Epic bool
	Slug string
}

// OwnerAgent is an agent herdr lists in one of this project's panes, not retired.
type OwnerAgent struct {
	Name, Status string
	// Review is stalls.IsReviewAgent's answer. Story review-x's builder and story x's review agent are
	// both named review-x, and only agents.tsv tells them apart.
	Review bool
}

// OwnerPR is a story's PR, zero when it has none open and none merged.
type OwnerPR struct {
	URL, Head    string
	Merged       bool // it has merged
	Queued       bool // it is in the merge queue
	Red, Pending bool // a check on its head failed; one has not finished
}

// OwnerFacts is what the owner turns on that stalls.Board lacks.
type OwnerFacts struct {
	// Users is each item `waits` gives as the user's, with its kind there (next.WaitKind). `waits` also
	// lists a blocked story, a staged epic and a draft the lead sets active, which are not the user's:
	// leave them out.
	Users     map[OwnerItem]string
	Agents    []OwnerAgent
	AgentsErr string             // why herdr's list could not be read, "" when it was
	PRs       map[string]OwnerPR // by story
	Holds     map[string]string  // the why of each story's newest hold line; the lead's while the lead holds it
}

const (
	ownerStatusDraft   = "draft"
	ownerStatusSplit   = "split"
	ownerStatusReady   = "ready"
	ownerStatusBlocked = "blocked"
	ownerStatusDone    = "done"

	ownerAgentWorking = "working" // herdr's status for an agent in a turn
	ownerAgentBlocked = "blocked" // and for one stopped on a prompt

	ownerReviewPrefix = "review-"   // starts a review agent's name; stalls.ReviewName adds the slug
	ownerSwarmMerges  = "the swarm" // starts stalls.Board.Merger's answer for a PR the swarm merges
	ownerNamesSep     = ", "
)

// ownerRun is one item's question: the board, the facts and what several rows read.
type ownerRun struct {
	b    stalls.Board
	f    OwnerFacts
	slug string
	st   stalls.Story
	pr   OwnerPR
	// parent is the first slug of its own depends_on and stacked_on that is open, and dep is that, else
	// the first of its epic's depends_on that is.
	parent, dep string
	// hand is what no merge clears for a blocked story with no open parent: the hand step in its
	// depends_on, or the story itself when it depends on nothing.
	hand string
}

// ownerRows is the owner table for a story. The first row that matches wins, and each gives nil when it
// does not. settle then hands on what a conductor or review agent that is gone would own.
var ownerRows = []func(ownerRun) *Owner{
	ownerRun.queued,
	ownerRun.merged,
	ownerRun.users,
	ownerRun.leads,
	ownerRun.depends,
	ownerRun.red,
	ownerRun.passed,
	ownerRun.building,
	ownerRun.reviewing,
	ownerRun.gap,
	ownerRun.unbuilt,
}

// OwnerOf is who owns it, a story or an epic on b that is not done, and what it waits on. b needs what
// stalls --ready reads (each story's Costs, the HLDs, BaseMerged and BaseAccepted), and Review and
// Briefed for a story in review as for a ready one.
func OwnerOf(b stalls.Board, it OwnerItem, f OwnerFacts) Owner {
	r := ownerRun{b: b, f: f, slug: it.Slug}
	if it.Epic {
		return r.settle(r.epic(), it.Slug, b.Conductor(it.Slug) != "")
	}
	r.st, r.pr = b.Stories[it.Slug], f.PRs[it.Slug]
	r.parent, r.hand = r.waitsFor()
	r.dep = cmp.Or(r.parent, r.openOf(b.EpicDeps(r.st.FM["epic"])))
	for _, row := range ownerRows {
		if o := row(r); o != nil {
			return r.settle(*o, r.st.FM["epic"], r.agents())
		}
	}
	return Owner{} // unbuilt always matches
}

// settle hands an item whose review agent is gone to the conductor of epic, and one whose conductor does
// not run to the lead. With herdr's list unread, it is not known whether any of them runs, nor whether
// an agent of the item (agents: it may have one) is stopped on a prompt, which would make it the user's.
func (r ownerRun) settle(o Owner, epic string, agents bool) Owner {
	if o.Role == OwnerUser {
		return o
	}
	conductor := r.b.Conductor(epic)
	if r.f.AgentsErr != "" && (agents || o.Role == OwnerConductor && conductor != "") {
		return Owner{Role: OwnerNotKnown, Wait: o.Wait, Why: r.f.AgentsErr}
	}
	if o.Role == OwnerReviewAgent && r.reviewAgent() == nil {
		o.Role = OwnerConductor
	}
	if o.Role == OwnerConductor && r.conductor(epic) == nil {
		o.Role = OwnerLead
	}
	return o
}

// waitsFor is the run's parent and hand.
func (r ownerRun) waitsFor() (parent, hand string) {
	links := slices.Sorted(maps.Keys(touchesrows.Links(r.st.FM)))
	links = slices.DeleteFunc(links, func(d string) bool { return d == "" })
	if d := r.openOf(links); d != "" {
		return d, ""
	}
	if r.st.FM["status"] != ownerStatusBlocked {
		return "", ""
	}
	if len(links) == 0 {
		return "", r.slug
	}
	if i := slices.IndexFunc(links, func(d string) bool { return !hold.ValidSlug(d) }); i >= 0 {
		return "", links[i]
	}
	return "", ""
}

// openOf is the first of slugs that is open on the board, or "".
func (r ownerRun) openOf(slugs []string) string {
	if i := slices.IndexFunc(slugs, r.b.Open); i >= 0 {
		return slugs[i]
	}
	return ""
}

// agents reports whether the story may have a builder or a review agent. One whose PR has merged waits
// on reconcile, whatever they do.
func (r ownerRun) agents() bool {
	return !r.pr.Merged && (r.b.Started(r.slug) || r.st.Briefed || r.pr.URL != "")
}

// queued: GitHub merges the PR, whoever queued it and whatever `waits` still lists.
func (r ownerRun) queued() *Owner {
	if !r.pr.Queued {
		return nil
	}
	return &Owner{Role: OwnerReviewAgent, Wait: OwnerWait{OwnerWaitQueue, r.pr.URL}}
}

// merged: the PR merged and no reconcile took its story off the board. It comes before users, since
// `waits` reads no PR's state and lists a PR the user merged by hand until then.
func (r ownerRun) merged() *Owner {
	if !r.pr.Merged {
		return nil
	}
	return &Owner{Role: OwnerLead, Wait: OwnerWait{OwnerWaitReconcile, r.pr.URL}}
}

// users: `waits` gives it as the user's, or an agent of it is stopped on a prompt.
func (r ownerRun) users() *Owner {
	return r.user(OwnerItem{Slug: r.slug}, r.builder(), r.reviewAgent())
}

// user is the owner of it when `waits` gives it as the user's or one of agents, each nil when it is not
// live, is stopped on a prompt; else nil.
func (r ownerRun) user(it OwnerItem, agents ...*OwnerAgent) *Owner {
	if kind, ok := r.f.Users[it]; ok {
		return &Owner{Role: OwnerUser, Wait: OwnerWait{OwnerWaitUser, kind}}
	}
	for _, a := range agents {
		if a != nil && a.Status == ownerAgentBlocked {
			return &Owner{Role: OwnerUser, Wait: OwnerWait{OwnerWaitPrompt, a.Name}}
		}
	}
	return nil
}

// leads: the lead holds it; or it is of a kind no agent builds and `waits` did not give it as the
// user's, so it was escalated or its every You: step is decided; or it is blocked by hand.
func (r ownerRun) leads() *Owner {
	fm := r.st.FM
	lead := func(kind OwnerWaitKind, name string) *Owner {
		return &Owner{Role: OwnerLead, Wait: OwnerWait{kind, name}}
	}
	waits := r.dep != "" && !r.b.Started(r.slug) // for a dependency, as a story an agent builds does
	switch {
	case r.b.Held[r.slug]:
		return lead(OwnerWaitHold, r.f.Holds[r.slug])
	case slices.Contains(stalls.AgentKinds, fm["kind"]):
	case fm["status"] == ownerStatusReady && fm["escalated_from"] != "":
		return lead(OwnerWaitEscalated, cmp.Or(fm["held_for"], fm["escalated_from"]))
	case fm["status"] == ownerStatusReady, r.hand == "" && r.pr.URL == "" && !waits:
		return lead(OwnerWaitSteps, r.slug)
	}
	if r.hand != "" {
		return lead(OwnerWaitByHand, r.hand)
	}
	return nil
}

// depends: something it waits for is open and its build has not started. A stacked build runs while its
// parent is open, and the rows below own it.
func (r ownerRun) depends() *Owner {
	if r.dep == "" || r.b.Started(r.slug) || r.pr.URL != "" {
		return nil
	}
	return &Owner{Role: OwnerConductor, Wait: OwnerWait{OwnerWaitDependency, r.dep}}
}

// red: a check on the PR's head failed, before its review passed or after.
func (r ownerRun) red() *Owner {
	if !r.pr.Red {
		return nil
	}
	o := Owner{Role: OwnerConductor, Wait: OwnerWait{OwnerWaitCheck, r.pr.URL}}
	if r.builder() != nil {
		o.Role = OwnerBuilder
	}
	return &o
}

// passed: the review passed on the head, its checks are green and the swarm merges it now. As in stalls
// --ready, one with an open parent, or held (held_by:) until a review after its parents merged, waits.
func (r ownerRun) passed() *Owner {
	if !r.onHead() || r.findings() || r.pr.Pending || r.parent != "" || r.st.FM["held_by"] != "" || !r.swarmMerges() {
		return nil
	}
	return &Owner{Role: OwnerReviewAgent, Wait: OwnerWait{OwnerWaitMerge, r.pr.URL}}
}

// building: the builder is in a turn, or is live with no PR yet or with findings on this head. With
// herdr's list unread, neither this nor what a row below would wait on is known.
func (r ownerRun) building() *Owner {
	if r.f.AgentsErr != "" && r.agents() {
		return &Owner{Role: OwnerNotKnown}
	}
	a := r.builder()
	if a == nil || a.Status != ownerAgentWorking && r.pr.URL != "" && !r.findings() {
		return nil
	}
	return &Owner{Role: OwnerBuilder, Wait: OwnerWait{OwnerWaitBuilder, a.Name}}
}

// reviewing: a review round is under way.
func (r ownerRun) reviewing() *Owner {
	if !slices.Contains(stalls.ReviewCandidates(r.b), r.slug) {
		return nil
	}
	return &Owner{Role: OwnerReviewAgent, Wait: OwnerWait{OwnerWaitReview, stalls.ReviewName(r.slug)}}
}

// gap: the PR is open and no review round is under way. A PR that passed while a story it is stacked on
// is open waits for that one, and one with findings and no builder to fix them for a builder (unbuilt).
func (r ownerRun) gap() *Owner {
	o := Owner{Role: OwnerConductor}
	switch {
	case r.pr.URL == "" || r.findings():
		return nil
	case r.pr.Pending:
		o.Wait = OwnerWait{OwnerWaitCI, r.pr.URL}
	case r.onHead() && r.parent != "":
		o.Wait = OwnerWait{OwnerWaitDependency, r.parent}
	default:
		o.Wait = OwnerWait{OwnerWaitReview, stalls.ReviewName(r.slug)}
	}
	return &o
}

// unbuilt: it has no build, or a build whose agent has gone. As in stalls, a clash holds only a build
// that has not started.
func (r ownerRun) unbuilt() *Owner {
	o := Owner{Role: OwnerConductor, Wait: OwnerWait{OwnerWaitBuilder, report.AgentName(r.slug)}}
	if why := r.f.Holds[r.slug]; why != "" {
		o.Wait = OwnerWait{OwnerWaitHold, why}
	}
	if !r.b.Started(r.slug) {
		if other := r.b.Clash(r.slug); other != "" {
			o.Wait = OwnerWait{OwnerWaitClash, other}
		}
	}
	return &o
}

// epic is the owner table for an epic.
func (r ownerRun) epic() Owner {
	if o := r.user(OwnerItem{Epic: true, Slug: r.slug}, r.conductor(r.slug)); o != nil {
		return *o
	}
	lead := func(kind OwnerWaitKind, name string) Owner {
		return Owner{Role: OwnerLead, Wait: OwnerWait{kind, name}}
	}
	if r.b.Epics[r.slug] == ownerStatusSplit {
		if c := r.children(); len(c) > 0 {
			return lead(OwnerWaitChildren, strings.Join(c, ownerNamesSep))
		}
		return lead(OwnerWaitFinish, r.slug)
	}
	if d := r.openOf(r.b.EpicDeps(r.slug)); d != "" {
		return lead(OwnerWaitDependency, d)
	}
	stories := r.stories()
	switch {
	case r.b.Epics[r.slug] == ownerStatusDraft:
		return lead(OwnerWaitActive, r.slug)
	case len(stories) > 0:
		return Owner{Role: OwnerConductor, Wait: OwnerWait{OwnerWaitStories, strings.Join(stories, ownerNamesSep)}}
	case r.b.Planned(r.slug):
		return lead(OwnerWaitFinish, r.slug)
	}
	return lead(OwnerWaitPlan, r.slug)
}

// children is each open epic whose parent: is this one, sorted.
func (r ownerRun) children() []string {
	var out []string
	for e, fm := range r.b.EpicFM {
		if slices.Contains(strings.Fields(graph.SlugList(fm["parent"])), r.slug) && r.b.EpicOpen(e) {
			out = append(out, e)
		}
	}
	slices.Sort(out)
	return out
}

// stories is each story of this epic that is not done, sorted, less the lead stories that wait for the
// epic to end (after:).
func (r ownerRun) stories() []string {
	var out []string
	for s, st := range r.b.Stories {
		if st.FM["epic"] == r.slug && st.FM["status"] != ownerStatusDone && !graph.WaitsOnEpic(st.FM["kind"], st.FM["after"], r.slug) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// onHead reports whether the findings file is a finished review of the PR's head, or of the head it was
// made from by merging the base in.
func (r ownerRun) onHead() bool {
	return r.pr.URL != "" && r.st.Review != nil &&
		review.Pass(r.st.Review.Text, r.pr.Head, review.CarriedBases(r.b.BaseMerged[r.slug], r.b.BaseAccepted[r.slug]))
}

// findings reports whether that review left the builder something to fix.
func (r ownerRun) findings() bool { return r.onHead() && stalls.FindingsOpen(r.st.Review.Text) }

// swarmMerges is stalls.Board.Merger's answer for this PR.
func (r ownerRun) swarmMerges() bool {
	b, st := r.b, r.st
	st.PR = &stalls.PR{URL: r.pr.URL, Head: r.pr.Head}
	b.Stories = maps.Clone(b.Stories)
	b.Stories[r.slug] = st
	return strings.HasPrefix(b.Merger(r.slug), ownerSwarmMerges)
}

// builder is the story's builder in herdr's list, or nil.
func (r ownerRun) builder() *OwnerAgent {
	return r.agent(report.AgentName(r.slug), "", func(a OwnerAgent) bool { return !a.Review })
}

// reviewAgent is the story's review agent in herdr's list, or nil. An agent agents.tsv gives no role
// counts unless it can be a story's builder: one whose slug herdr cuts to that name.
func (r ownerRun) reviewAgent() *OwnerAgent {
	return r.agent(stalls.ReviewName(r.slug), ownerReviewPrefix, func(a OwnerAgent) bool {
		if a.Review {
			return true
		}
		for s := range r.b.Stories {
			if report.AgentName(s) == a.Name {
				return false
			}
		}
		return true
	})
}

// agent is the agent in herdr's list named name that is right, or nil. A name two stories share once
// herdr cuts it is neither's.
func (r ownerRun) agent(name, prefix string, right func(OwnerAgent) bool) *OwnerAgent {
	for i, a := range r.f.Agents {
		if a.Name != name || !right(a) {
			continue
		}
		if s, ok := review.NameSlug(name, prefix, slices.Collect(maps.Keys(r.b.Stories))); ok && s == r.slug {
			return &r.f.Agents[i]
		}
	}
	return nil
}

// conductor is the running conductor of epic ("" for the backlog) in herdr's list, or nil.
func (r ownerRun) conductor(epic string) *OwnerAgent {
	name := r.b.Conductor(epic)
	if name == "" {
		return nil
	}
	if i := slices.IndexFunc(r.f.Agents, func(a OwnerAgent) bool { return r.b.Conducts(a.Name, name, epic) }); i >= 0 {
		return &r.f.Agents[i]
	}
	return nil
}
