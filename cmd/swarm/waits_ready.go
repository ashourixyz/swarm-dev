package main

// waits_ready.go is swarm.sh waits' check of each PR on its list: swarm.sh ready's own reads and answer
// (readyReads, review.ReadyAnswer), a few PRs at once, every read ended at the run's one deadline. status
// prints the same rows with no check (waitsReady), since it runs too often to spend the reads. wait --lead's
// notification (lead_notify.go) checks the PRs it is about to send through waitsReadyAnswers.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

const (
	// waitsReadyAtOnce is how many PRs are read at the same time.
	waitsReadyAtOnce = 5
	// waitsReadyRead names the checks the deadline cut, in the skipped line.
	waitsReadyRead = "swarm.sh ready's reads"
	waitsReadyYes  = ", ready: "
	waitsReadyNo   = "  not ready: "
	// waitsReadyUnread starts the reason a PR could not be asked about, as review.ReadyAnswer words one.
	waitsReadyUnread = "not checked: "
	waitsReadySep    = "; " // between two reasons, as review.ReadyAnswer joins them
	waitsReadyShort  = 7    // the length of a SHA in a row
	// The states of a PR that waits on nobody, as gh gives them.
	waitsReadyMerged = "MERGED"
	waitsReadyClosed = "CLOSED"
)

// errWaitsReadyCut is why a read the run's deadline ended gave nothing.
var errWaitsReadyCut = errors.New("the time for this list ran out")

// waitsReadyAnswer is what the check of one PR gave.
type waitsReadyAnswer struct {
	url  string // the PR asked about: a branch's, once found
	sha  string // the head it is ready on, "" for a PR that is not ready
	whys string // why it is not ready
	// unread says every reason in whys is a read that failed or was cut, so the PR may be ready.
	unread bool
	gone   bool   // it is merged or closed
	cut    bool   // the deadline passed before it had its whole answer
	said   string // what ready's reads said on stderr
}

// waitsReadyRows is rows with each PR checked, a row for each: one that is ready ends `ready: <sha7>`, any
// other starts `not ready:` and ends with swarm.sh ready's reasons, and one that is merged or closed is left
// out. A row of several PRs is split.
func waitsReadyRows(s *statusWire, rows []waitsRow) []waitsRow {
	rows = waitsReadySplit(rows)
	answers := waitsReadyAnswers(s, rows)
	var out []waitsRow
	for _, r := range rows {
		if !r.PR {
			out = append(out, r)
		} else if a := answers[waitsReadyKey(r)]; !a.gone {
			out = append(out, a.row(r))
		}
	}
	return out
}

// waitsReadyAnswers is the answer for the PR of each row of one, by waitsReadyKey: each PR is read once. Every
// read ends at the run's deadline, and what the reads say on stderr is said once.
func waitsReadyAnswers(s *statusWire, rows []waitsRow) map[string]*waitsReadyAnswer {
	left, _ := s.w.window.Left(clock.Real()) // none left ends ctx at once, so no read starts
	ctx, cancel := context.WithTimeout(s.c.readCtx(), left)
	defer cancel()
	k := waitsReadyCheck{c: s.c, host: waitsReadyHost{host: gh.Host{Group: true}, end: ctx}, end: ctx}
	k.origin = sync.OnceValue(func() string { return storyprsRepoOrigin(s.c, s.waitsRepo()) })

	answers, slots := map[string]*waitsReadyAnswer{}, make(chan struct{}, waitsReadyAtOnce)
	var order []*waitsReadyAnswer
	var wg sync.WaitGroup
	for _, r := range rows {
		if !r.PR || answers[waitsReadyKey(r)] != nil {
			continue
		}
		a := &waitsReadyAnswer{}
		answers[waitsReadyKey(r)], order = a, append(order, a)
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			*a = k.answer(r)
		})
	}
	wg.Wait()

	said := map[string]bool{"": true}
	for _, a := range order {
		if a.cut {
			s.w.cut(waitsReadyRead)
		}
		for l := range strings.SplitSeq(a.said, "\n") {
			if !said[l] {
				said[l] = true
				_, _ = fmt.Fprintln(s.c.stderr, l) // a stream that cannot take the line changes no row
			}
		}
	}
	return answers
}

// waitsReadyKey is what names r's PR: its URL, else its branch, "" for a row that has neither.
func waitsReadyKey(r waitsRow) string {
	if len(r.URLs) > 0 {
		return r.URLs[0]
	}
	return r.Branch
}

// waitsReadySplit is rows with each row of several PRs made a row for each, which names that PR alone and
// counts from that PR's own time, when it has one apart from the row's. The PR's URL
// replaces only the list of URLs after the item's name, since a refused merge's reason can quote one again.
func waitsReadySplit(rows []waitsRow) []waitsRow {
	var out []waitsRow
	for _, r := range rows {
		if !r.PR || len(r.URLs) < 2 {
			out = append(out, r)
			continue
		}
		before, after, _ := strings.Cut(r.Text, r.URLs[0])
		for _, u := range r.URLs[1:] {
			_, after, _ = strings.Cut(after, u)
		}
		for _, u := range r.URLs {
			one := r
			one.Text, one.URLs = before+u+after, []string{u}
			if at, ok := r.Sinces[u]; ok {
				one.Since = at
			}
			out = append(out, one)
		}
	}
	return out
}

// row is r with its answer. A branch's row links the PR found for it in place of a search for one.
func (a waitsReadyAnswer) row(r waitsRow) waitsRow {
	if len(r.URLs) == 0 && a.url != "" {
		r.Text, _, _ = strings.Cut(r.Text, ", ") // the search link of a board PR's row
		r.Link = a.url
	}
	if a.sha != "" {
		r.End = waitsReadyYes + a.sha
		return r
	}
	r.Text, r.End = waitsReadyNo+strings.TrimLeft(r.Text, " "), " ("+a.whys+")"
	return r
}

// waitsReadyCheck asks about the run's PRs. end ends with the run's deadline, or its signal, and origin is the
// project's own owner/repo, "" when it has none.
type waitsReadyCheck struct {
	c      *call
	host   iface.CodeHost
	end    context.Context
	origin func() string
}

// answer is swarm.sh ready's answer for r's PR. Its stderr is kept apart, as others are read beside it.
func (k waitsReadyCheck) answer(r waitsRow) (a waitsReadyAnswer) {
	defer func() { a.cut = a.sha == "" && !a.gone && k.end.Err() != nil }()
	if len(r.URLs) > 0 {
		a.url = r.URLs[0]
	} else if url, err := k.find(r.Branch); err != nil {
		a.whys, a.unread = waitsReadyUnread+statusWaitsLine(err), true
		return a
	} else {
		a.url = url
	}
	if !reviewThreadsURL(a.url) {
		a.whys, a.unread = waitsReadyUnread+a.url+" is no GitHub PR URL", true
		return a
	}
	var said bytes.Buffer
	c := *k.c
	c.stdout, c.stderr, c.ctx = &said, &said, k.end
	var head waitpr.HeadRead
	_, whys := review.ReadyWhys(k.reads(&c, a.url, &head), a.url)
	a.said = said.String()
	state := head.Fields.State
	switch {
	case head.OK && (state == waitsReadyMerged || state == waitsReadyClosed):
		a.gone = true
	case len(whys) == 0:
		a.sha = head.Fields.Oid[:waitsReadyShort]
	default:
		a.whys = strings.Join(whys, waitsReadySep)
		a.unread = !slices.ContainsFunc(whys, func(why string) bool { return !review.ReadyWhyUnread(why) })
	}
	return a
}

// reads is readyReads for the PR at url, its head read kept in head. A read of the checks or the threads that
// failed once the deadline had passed says that, where its own words name a bound it did not reach, or nothing.
func (k waitsReadyCheck) reads(c *call, url string, head *waitpr.HeadRead) review.ReadyAnswerReads {
	r := readyReads(c, k.host, url)
	readHead, checks, threads := r.Head, r.Checks, r.Threads
	r.Head = func() waitpr.HeadRead {
		*head = readHead()
		return *head
	}
	r.Checks = func(f waitpr.HeadFields) (string, bool) {
		why, unread := checks(f)
		if unread && k.end.Err() != nil {
			why = errWaitsReadyCut.Error()
		}
		return why, unread
	}
	r.Threads = func() (review.Threads, error) {
		got, err := threads()
		if err != nil && k.end.Err() != nil {
			err = errWaitsReadyCut
		}
		return got, err
	}
	return r
}

// find is the URL of the PR whose head is branch in the project's own repo, by one gh read that names the
// repo: with none named, gh would take the folder's it runs in, or GH_REPO's.
func (k waitsReadyCheck) find(branch string) (string, error) {
	if branch == "" {
		return "", errors.New("its board file names no PR")
	}
	repo := k.origin()
	if repo == "" {
		return "", errors.New("the PR of " + branch + ": origin names no GitHub repo")
	}
	ctx, cancel := context.WithTimeout(k.end, review.ReadyBound)
	defer cancel()
	got := k.host.Run(ctx, "pr", "view", branch, "--repo", repo, "--json", "url,headRefName")
	var pr struct{ URL, HeadRefName string }
	switch {
	case got.CutShort:
		return "", errors.New("the PR of " + branch + ": gh pr view ran out of time")
	case got.NoStart != nil:
		return "", fmt.Errorf("the PR of %s: gh could not start: %w", branch, got.NoStart)
	case got.Exit != 0:
		return "", fmt.Errorf("the PR of %s: gh pr view exited %d: %s", branch, got.Exit, got.Stderr)
	case json.Unmarshal(got.Stdout, &pr) != nil || pr.HeadRefName != branch:
		return "", errors.New("the PR of " + branch + ": gh gave no PR with that head branch")
	}
	return pr.URL, nil
}

// waitsReadyHost is host with each run ended at end too: ready's threads and repo reads take no context of
// the call's.
type waitsReadyHost struct {
	host iface.CodeHost
	end  context.Context
}

// Run is host's Run, cut short once end ends.
func (h waitsReadyHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(h.end, cancel)()
	return h.host.Run(ctx, args...)
}
