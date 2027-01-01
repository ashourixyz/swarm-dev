package next

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// The front matter the lead lines read beyond Front's, and the epic statuses they compare against.
const (
	leadKeyAfter     = "after"
	leadKeyEscalated = "escalated_from"
	leadSplit        = "split"
	leadDone         = "done"
	leadKind         = "lead"
	leadLater        = "later"
	leadDraft        = "draft"
)

// The lead line's text around its slug, the epics it holds and the agent stories that wait on it.
const (
	leadLineHead = "lead "
	leadLineMid  = " is ready and holds "
	leadLineBare = " is ready"
	leadLineExit = ", exit: do its steps, then swarm.sh finish "
	leadLineOne  = " (1 agent story waits on it)"
	leadLineMany = " agent stories wait on it)"
)

// leadLine is one of frontLeads' lines, and what it is sorted by: how many stories an agent builds
// wait on its story, and how many epics it names.
type leadLine struct {
	text           string
	stories, epics int
}

// frontLeads gives a `lead <slug> is ready and holds <epics> (<n> agent stories wait on it), exit: do
// its steps, then swarm.sh finish <slug>` line for each ready story of a kind no agent builds
// (stalls.AgentKinds: kind: lead among them) that holds an epic open (leadHolds). The line most agent
// stories wait on comes first, then the one that names the most epics, then the store's order; a line
// no agent story waits on has no brackets. It leaves out one whose depends_on,
// or its epic's less its parent:, still has an entry open (unblock would not have readied it), an
// after: story (one whose after: names its own epic) while that epic is open, an escalated one
// (escalated_from:, next's escalated step names it) and one in an epic the user holds (later or
// draft). A held one (held_for:) has its held line. A ready lead story that holds
// no epic, or only epics the user holds, gets no line: the gate lists it, and blocking_leads names no
// story in such an epic either. With one epic the user does not hold, the line names them all.
// A story whose every **You:** step has a decision (Opener.Decided) is the lead's to run, with no
// user stop: the gate leaves it out, so it gets a line whatever it holds, its decisions before its
// exit (`lead <slug> is ready[ and holds <epics>][ (<n> agent stories wait on it)], decided: ..., exit: ...`).
func frontLeads(o *unblockscan.Opener) ([]string, error) {
	var leads []leadLine
	for _, s := range o.Stories() {
		ok, err := leadReady(o, s)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		l, err := leadLineOf(o, s)
		if err != nil {
			return nil, err
		}
		if l.text != "" {
			leads = append(leads, l)
		}
	}
	slices.SortStableFunc(leads, func(a, b leadLine) int {
		return cmp.Or(cmp.Compare(b.stories, a.stories), cmp.Compare(b.epics, a.epics))
	})
	var lines []string
	for _, l := range leads {
		lines = append(lines, l.text)
	}
	return lines, nil
}

// leadLineOf is the line of the story file s, which leadReady holds for; its text is "" when s gets none.
func leadLineOf(o *unblockscan.Opener, s string) (leadLine, error) {
	holds, stories, err := leadHolds(o, s)
	if err != nil {
		return leadLine{}, err
	}
	live, err := leadAnyLive(o, holds)
	if err != nil {
		return leadLine{}, err
	}
	decided, err := o.Decided(s)
	if err != nil || (!live && decided == "") {
		return leadLine{}, err
	}
	slug := frontSlug(s)
	l := leadLine{text: leadLineHead + slug + leadLineBare, stories: stories}
	if live {
		l.text = leadLineHead + slug + leadLineMid + strings.Join(holds, " ")
		l.epics = len(holds)
	}
	switch {
	case stories == 1:
		l.text += leadLineOne
	case stories > 1:
		l.text += " (" + strconv.Itoa(stories) + leadLineMany
	}
	if decided != "" {
		l.text += ", " + decided
	}
	l.text += leadLineExit + slug
	return l, nil
}

// leadAnyLive is true when one of the epic slugs is not later or draft: one the user does not hold.
func leadAnyLive(o *unblockscan.Opener, epics []string) (bool, error) {
	for _, e := range epics {
		status, err := o.FM(leadEpicFile(o, e), frontKeyStatus)
		if err != nil {
			return false, err
		}
		if status != leadLater && status != leadDraft {
			return true, nil
		}
	}
	return false, nil
}

// leadReady is true for the story file s when it is ready, of a kind no agent builds, and none of
// frontLeads' exceptions.
func leadReady(o *unblockscan.Opener, s string) (bool, error) {
	status, err := o.FM(s, frontKeyStatus)
	if err != nil || status != frontReady {
		return false, err
	}
	kind, err := o.FM(s, frontKeyKind)
	if err != nil || slices.Contains(stalls.AgentKinds, kind) {
		return false, err
	}
	for _, k := range []string{leadKeyEscalated, frontKeyHeldFor} {
		if v, err := o.GetFM(s, k); err != nil || v != "" {
			return false, err
		}
	}
	if open, err := leadOpenDeps(o, s, ""); err != nil || open {
		return false, err // what it depends on is still open, as unblock reads it
	}
	e, err := o.FM(s, frontKeyEpic)
	if err != nil || e == "" {
		return err == nil, err
	}
	f := leadEpicFile(o, e)
	if f == "" {
		return true, nil // its epic file is gone: no epic holds it, as epic_held reads a gone file
	}
	es, err := o.FM(f, frontKeyStatus)
	if err != nil || es == leadLater || es == leadDraft {
		return false, err
	}
	if open, err := leadOpenDeps(o, f, frontKeyParent); err != nil || open {
		return false, err // its epic still waits (epic_deps)
	}
	after, err := leadAfterStory(o, s, e)
	if err != nil || !after {
		return err == nil, err
	}
	// An after: story waits while its own epic is open; once that epic counts as done (OpenItem: it
	// is done, or only after: stories are left), it is the lead's to do, and may hold other epics.
	open, err := o.OpenItem(f)
	return err == nil && !open, err
}

// leadOpenDeps is true when the item file f's depends_on, less the slugs its key (parent:, for an
// epic, as epic_deps reads it; none when "") names, has an entry still open (OpenDeps).
func leadOpenDeps(o *unblockscan.Opener, f, key string) (bool, error) {
	deps, err := o.FMList(f, frontKeyDepends)
	if err != nil {
		return false, err
	}
	skip := ""
	if key != "" {
		if skip, err = o.FMList(f, key); err != nil {
			return false, err
		}
	}
	var own []string
	for _, d := range strings.Fields(deps) {
		if !strings.Contains(" "+skip+" ", " "+d+" ") {
			own = append(own, d)
		}
	}
	open, err := o.OpenDeps(strings.Join(own, " "))
	return err == nil && open != "", err
}

// leadHolds is the epics on the board, in the store's order, that wait on the story file s while it
// is open, and how many of the stories that wait on it an agent builds (stalls.AgentKinds). It walks
// the stories and epics that wait on s until no more do:
//   - a story waits when it is not done and its depends_on (FMList), or its epic's less its parent:
//     (epic_deps, which unblock waits on too), names s, a story that waits or an epic that waits, or
//     when it is an after: story whose own epic waits;
//   - an epic waits when it is the epic of a story that waits and counts in it (no after: story, as
//     epic_stories counts; s's own epic among them), when its
//     depends_on, less its parent: (as epic_deps reads it), names a story or an epic that waits, or
//     when it is split and one of its child epics (parent:) waits, as a split epic stays open while a
//     child is (has_child_epics).
//
// So an epic held through a parent, down a chain of depends_on, or through a blocked story of its
// own, counts. An epic that is not open (OpenItem) is never held.
func leadHolds(o *unblockscan.Opener, s string) (epics []string, stories int, err error) {
	w := leadWalk{o: o, stories: map[string]bool{frontSlug(s): true}, epics: map[string]bool{}}
	for grew := true; grew; {
		if grew, err = w.round(); err != nil {
			return nil, 0, err
		}
	}
	for _, e := range o.Epics() {
		if w.epics[frontSlug(e)] {
			epics = append(epics, frontSlug(e))
		}
	}
	for _, f := range o.Stories() {
		if !w.stories[frontSlug(f)] {
			continue
		}
		kind, err := o.FM(f, frontKeyKind)
		if err != nil {
			return nil, 0, err
		}
		if slices.Contains(stalls.AgentKinds, kind) {
			stories++ // never s itself: leadReady passes no kind an agent builds
		}
	}
	return epics, stories, nil
}

// leadWalk is leadHolds' walk: the slugs of the stories and epics found to wait so far.
type leadWalk struct {
	o       *unblockscan.Opener
	stories map[string]bool
	epics   map[string]bool
}

// round adds every story and epic that waits on one found so far, and says whether it added any.
func (w *leadWalk) round() (bool, error) {
	grew := false
	for _, f := range w.o.Stories() {
		slug := frontSlug(f)
		if !w.stories[slug] {
			waits, err := w.storyWaits(f)
			if err != nil {
				return false, err
			}
			if !waits {
				continue
			}
			w.stories[slug], grew = true, true
		}
		e, err := w.o.FM(f, frontKeyEpic)
		if err != nil {
			return false, err
		}
		if e == "" || w.epics[e] {
			continue
		}
		// An after: story does not count in its epic (epic_stories), so it holds that epic up for no one.
		if after, err := leadAfterStory(w.o, f, e); err != nil || after {
			if err != nil {
				return false, err
			}
			continue
		}
		if ef := leadEpicFile(w.o, e); ef != "" {
			added, err := w.hold(ef)
			if err != nil {
				return false, err
			}
			grew = grew || added
		}
	}
	for _, e := range w.o.Epics() {
		if w.epics[frontSlug(e)] {
			continue
		}
		waits, err := w.epicWaits(e)
		if err != nil {
			return false, err
		}
		if waits {
			added, err := w.hold(e)
			if err != nil {
				return false, err
			}
			grew = grew || added
		}
	}
	return grew, nil
}

// hold marks the epic file e held when it is open, and says whether it did.
func (w *leadWalk) hold(e string) (bool, error) {
	open, err := w.o.OpenItem(e)
	if err != nil || !open {
		return false, err
	}
	w.epics[frontSlug(e)] = true
	return true, nil
}

// storyWaits is true when the story file f is not done and its depends_on, or its epic's (as
// epic_deps reads it, which unblock waits on too), names a story or an epic that waits.
func (w *leadWalk) storyWaits(f string) (bool, error) {
	status, err := w.o.FM(f, frontKeyStatus)
	if err != nil || status == leadDone {
		return false, err
	}
	deps, err := w.o.FMList(f, frontKeyDepends)
	if err != nil {
		return false, err
	}
	for _, d := range strings.Fields(deps) {
		if w.stories[d] || w.epics[d] {
			return true, nil
		}
	}
	e, err := w.o.FM(f, frontKeyEpic)
	if err != nil || e == "" {
		return false, err
	}
	if w.epics[e] {
		// An after: story waits for its own epic to be built, so it waits when that epic does.
		if after, err := leadAfterStory(w.o, f, e); err != nil || after {
			return after, err
		}
	}
	ef := leadEpicFile(w.o, e)
	if ef == "" {
		return false, nil
	}
	return w.epicDepsWait(ef)
}

// epicWaits is true when the epic file e's depends_on, less its parent:, names a story or an epic that
// waits, or when e is split and a child epic of its waits.
func (w *leadWalk) epicWaits(e string) (bool, error) {
	if waits, err := w.epicDepsWait(e); err != nil || waits {
		return waits, err
	}
	status, err := w.o.FM(e, frontKeyStatus)
	if err != nil || status != leadSplit {
		return false, err
	}
	es := frontSlug(e)
	for _, c := range w.o.Epics() {
		if !w.epics[frontSlug(c)] {
			continue
		}
		p, err := w.o.FMList(c, frontKeyParent)
		if err != nil {
			return false, err
		}
		if p == es {
			return true, nil
		}
	}
	return false, nil
}

// epicDepsWait is true when the epic file e's depends_on, less its parent: (epic_deps), names a story
// or an epic that waits.
func (w *leadWalk) epicDepsWait(e string) (bool, error) {
	parent, err := w.o.FMList(e, frontKeyParent)
	if err != nil {
		return false, err
	}
	deps, err := w.o.FMList(e, frontKeyDepends)
	if err != nil {
		return false, err
	}
	for _, d := range strings.Fields(deps) {
		if !strings.Contains(" "+parent+" ", " "+d+" ") && (w.stories[d] || w.epics[d]) {
			return true, nil
		}
	}
	return false, nil
}

// leadAfterStory is after_story for the story file f in epic e: a story of a kind no agent builds
// whose after: (FMList) names e. It waits for e, and does not count in it.
func leadAfterStory(o *unblockscan.Opener, f, e string) (bool, error) {
	kind, err := o.GetFM(f, frontKeyKind)
	if err != nil || kind != leadKind {
		return false, err
	}
	after, err := o.FMList(f, leadKeyAfter)
	return err == nil && slices.Contains(strings.Fields(after), e), err
}

// leadEpicFile is the file Epics lists for the epic slug e, or "" when the board has none.
func leadEpicFile(o *unblockscan.Opener, e string) string {
	for _, f := range o.Epics() {
		if frontSlug(f) == e {
			return f
		}
	}
	return ""
}
