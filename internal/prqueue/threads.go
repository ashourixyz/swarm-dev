package prqueue

// threads.go is the heads pass's read of the PRs' open review-bot threads (internal/review's
// ThreadsReader): those of each review item whose heads read green (Heads, into .swarm/lead/threads),
// and those of each open story PR an unmerged: line may name (PRThreads, into
// .swarm/lead/pr-threads, once the pass has listed the open PRs). The queue's lines read those files:
// a merge: line whose PR has an open thread is held (ReviewLines), and so is an unmerged: line's merge
// (PRLines). A green merge: line about to print reads its PRs' threads again too (threadsLive).

import (
	"errors"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// ReviewThreads is the verdict Heads writes for an item whose heads are green but whose PRs have an
// unresolved review thread a bot opened: the lead is woken with the item's merge: line held.
const ReviewThreads = "threads"

// The states a line of the threads file gives a PR.
const (
	threadsOpen   = "open"   // an open review-bot thread at the head read
	threadsNone   = "none"   // no open review-bot thread at the head read
	threadsUnread = "unread" // the read failed, so the head is not known: "-"
	threadsNoHead = "-"
)

// threadsFieldSep splits a line of the threads file: `<PR URL> <head> <state> <why>`, <why> the hold's
// why for an open one (review.ThreadsWhy) and gh's for an unread one.
const threadsFieldSep = " "

// The exits the lines name while a thread is open, or its threads were not read on the head.
const (
	threadsExitMerge  = "tell its builder to fix or answer each thread swarm.sh _review-threads <PR URL> lists, then resolve it with _review-threads --resolve"
	threadsExitOpen   = "have its builder fix or answer each open review-bot thread swarm.sh _review-threads lists, then resolve it with _review-threads --resolve ("
	threadsExitUnread = "read its review-bot threads with swarm.sh _review-threads "
	threadsExitAfter  = " and have each open one fixed or answered, then resolved"
	threadsNoneOpen   = "no review-bot thread is open"
	// threadsHeldWhy is a held merge: line's why when the threads file has no why for its PRs.
	threadsHeldWhy = "an open review-bot thread"
	// threadsUnreadWhy starts a held merge: line's why for a PR whose threads read failed.
	threadsUnreadWhy = "review-bot threads not read for "
)

// threadsErrNoRead is the read's error when there is no read of threads to make.
var threadsErrNoRead = errors.New("there is no read of review threads")

// ThreadsRead is one PR's read: its head as the read saw it, its open review-bot threads, and the
// read's error.
type ThreadsRead func(url string) (review.Threads, error)

// threadsPass is one heads pass's reads, one per PR, in the order it made them.
type threadsPass struct {
	read  ThreadsRead
	got   map[string]threadsLine
	order []string
}

// threadsLine is one line of the threads file.
type threadsLine struct{ url, head, state, why string }

// text is the line as the file holds it.
func (l threadsLine) text() string {
	s := l.url + threadsFieldSep + l.head + threadsFieldSep + l.state
	if l.why != "" {
		s += threadsFieldSep + l.why
	}
	return s
}

// of reads each of urls the pass has not read yet, and gives their state together: ReviewThreads
// when one has an open thread, ReviewUnread when none has and one read failed, and "" when every one
// read clear.
func (p *threadsPass) of(urls []string) string {
	state := ""
	for _, u := range urls {
		l, ok := p.got[u]
		if !ok {
			l = threadsLine{url: u, head: threadsNoHead, state: threadsNone}
			got, err := p.read(u)
			switch {
			case err != nil:
				l.state, l.why = threadsUnread, strings.Join(strings.Fields(err.Error()), " ")
			case len(got.Open) > 0:
				l.head, l.state, l.why = got.Head, threadsOpen, review.ThreadsWhy(got.Open)
			default:
				l.head = got.Head
			}
			p.got[u] = l
			p.order = append(p.order, u)
		}
		switch {
		case l.state == threadsOpen:
			state = ReviewThreads
		case l.state == threadsUnread && state == "":
			state = ReviewUnread
		}
	}
	return state
}

// text is the threads file's text for the pass's reads.
func (p *threadsPass) text() string {
	var b strings.Builder
	for _, u := range p.order {
		b.WriteString(p.got[u].text() + "\n")
	}
	return b.String()
}

// threadsFile is the threads file's lines, by PR URL. A file that is not there, or cannot be read,
// holds none.
func threadsFile(st iface.Store, path string) map[string]threadsLine {
	out := map[string]threadsLine{}
	data, err := st.ReadFile(path)
	if err != nil {
		return out
	}
	for _, l := range reviewLines(data) {
		f := strings.SplitN(l, threadsFieldSep, 4)
		if len(f) < 3 {
			continue
		}
		t := threadsLine{url: f[0], head: f[1], state: f[2]}
		if len(f) == 4 {
			t.why = f[3]
		}
		out[t.url] = t
	}
	return out
}

// threadsHeld is a merge: line held for its PRs' review-bot threads, by lines (a pass's reads or the
// threads file's): `merge: <slug> <PR URL>... (held: <why>; exit: <exit>)`, <why> each open PR's why
// and each unread one's failed read, joined by "; ", and <exit> the steps for each.
func threadsHeld(lines map[string]threadsLine, slug, prs string) string {
	var whys, exits []string
	for _, u := range reviewWords(prs) {
		switch l := lines[u]; {
		case l.state == threadsOpen && l.why != "":
			whys = append(whys, l.why)
			if !slices.Contains(exits, threadsExitMerge) {
				exits = append(exits, threadsExitMerge)
			}
		case l.state == threadsUnread:
			whys = append(whys, threadsUnreadWhy+u+": "+l.why)
			exits = append(exits, threadsExitUnread+u+threadsExitAfter)
		}
	}
	why, exit := strings.Join(whys, reviewWhySep), strings.Join(exits, reviewWhySep)
	if why == "" {
		why = threadsHeldWhy
	}
	if exit == "" {
		exit = threadsExitMerge
	}
	return reviewMerge + slug + prs + " (held: " + why + reviewWhySep + "exit: " + exit + ")"
}

// threadsLive is a green merge: line, shown, read again just before it first prints, by p: the
// verdict it rests on is the last heads pass's, up to SWARM_LEAD_HEADS_EVERY seconds old, and a bot
// that reviews a PR once _pr-ready marks it ready posts after every read before that (#2140). It is
// held for an open thread, and for a read that failed, which is no answer (threadsHeld); shown as it
// is when every PR reads clear.
func threadsLive(p *threadsPass, slug, prs, shown string) string {
	if p.of(reviewWords(prs)) == "" {
		return shown
	}
	return threadsHeld(p.got, slug, prs)
}

// threadsNewPass is a pass of reads through read; with no read, each read fails, so nothing reads
// as clear.
func threadsNewPass(read ThreadsRead) *threadsPass {
	if read == nil {
		read = func(string) (review.Threads, error) { return review.Threads{}, threadsErrNoRead }
	}
	return &threadsPass{read: read, got: map[string]threadsLine{}}
}

// ThreadCandidates is the URLs of the rows StoryPRRows gives for prs, the heads pass's LEAD_PRS, that
// an unmerged: line may name: a MERGEABLE, green PR of a story not kept that has a findings file
// under project. PRThreads reads their threads, so PRLines can hold their merge with no gh call.
func ThreadCandidates(st iface.Store, project string, stories []PRStory, prs, kinds string) []string {
	var out []string
	for _, row := range StoryPRRows(stories, prs, kinds) {
		f := prsPad(prsFields(row), 7)
		slug, url, mg, ck, kept := f[0], f[1], f[3], f[4], f[6] // outcome-scan: ok StoryPRRows' checks field, not events.tsv's
		if url == prsLost || mg != prsMergeable || ck != prsGreen || kept != "0" || !st.IsFile(project+"/"+prsReviews+slug+".md") {
			continue
		}
		out = append(out, url)
	}
	return out
}

// PRThreadsDeps is what PRThreads works through: the store, the read, the PRs to read (ThreadCandidates
// over the LEAD_PRS the pass has just written) and the file to write, .swarm/lead/pr-threads. The store
// makes the temp file the write goes through (CreateTemp), one for each call.
type PRThreadsDeps struct {
	Store      iface.StampStore
	Read       ThreadsRead
	Candidates []string
	File       string
}

// PRThreads reads each candidate's review threads once and writes the file, one line a PR as Heads
// writes the threads file, through a temp file of this call's own beside it renamed over it
// (reviewReplace), so two calls at once each land whole. A read that fails gives the PR an unread
// line, which PRLines reads as no read at its head; the write's error is returned, with the file as
// the last pass left it.
func PRThreads(d PRThreadsDeps) error {
	p := &threadsPass{read: d.Read, got: map[string]threadsLine{}}
	p.of(d.Candidates)
	return reviewReplace(d.Store, d.File, p.text())
}

// threadsStep is what an unmerged: line's exit asks before its merge, for PR url at head, by the
// threads file at path: "" when a read at that head found no open review-bot thread, the threads to
// fix or answer when it found some, and a read of them when the file has none at that head (a head
// the last pass did not read, or a read that failed), and that file is the one PRThreads writes.
func threadsStep(st iface.Store, path, url, head string) string {
	l, ok := threadsFile(st, path)[url]
	switch {
	case ok && l.head == head && l.state == threadsNone:
		return ""
	case ok && l.head == head && l.state == threadsOpen:
		return threadsExitOpen + l.why + ")"
	}
	return threadsExitUnread + url + threadsExitAfter
}
