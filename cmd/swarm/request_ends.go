package main

// request_ends.go is how a request of the user's gets done: reconcile, in the lead's session, ends each open
// one whose story, epic or PR has ended (internal/requests' Ends).

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const (
	requestEndsMerged = "MERGED" // a PR's state, as gh gives it
	requestEndsDone   = "done"   // an item's status
)

// requestEndsFolders are the board's folders, by what a request points to.
var requestEndsFolders = map[requests.Kind]string{requests.Story: "stories", requests.Epic: "epics"}

// requestEnds ends each open request in record whose work has ended, with the time now, and prints its id. In
// a session that does not lead it does nothing. Nothing that goes wrong here fails reconcile: it is one
// warning on stderr, and the requests left open wait for the next run.
func (r *reconcileRun) requestEnds(record sqlite.Record) {
	notLead := requestNotLead(r.closes)
	r.here() // a signal may have cut the read of ps
	if notLead != "" {
		return
	}
	all, err := record.Requests()
	if err != nil {
		r.requestEndsWarn("the user's requests cannot be read: " + err.Error())
		return
	}
	open := slices.DeleteFunc(all, func(q requests.Request) bool { return q.End != "" || q.Standing || q.Points == "" })
	if len(open) == 0 {
		return
	}
	log, err := r.store.ReadFile(r.frame.project + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.requestEndsWarn("no request is ended, as what finished cannot be read: " + err.Error())
		return
	}
	ends := requests.Ends{Events: log, OffBoard: r.requestEndsOffBoard, Merged: r.requestEndsPRs()}
	for _, q := range open {
		if !ends.Has(q) {
			continue
		}
		r.here()
		if err := record.RequestEnd(q, requests.Done, clock.Real()); err != nil {
			// The next one would wait as long for the same store.
			r.requestEndsWarn(fmt.Sprintf("the %s of request %d has ended, and that is not recorded: %s", q.Points, q.ID, err))
			return
		}
		_, _ = fmt.Fprintf(r.stdout, "request %d: done (%s %s)\n", q.ID, q.Points, q.PointsTo)
	}
}

// requestEndsOffBoard reports whether the story or epic slug has no file on the board, or is done there. One
// that cannot be read is still on it.
func (r *reconcileRun) requestEndsOffBoard(kind requests.Kind, slug string) bool {
	file := r.frame.board + "/" + requestEndsFolders[kind] + "/" + slug + ".md"
	if _, err := r.store.Stat(file); err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	status, _, err := frontmatter.Reader{Store: r.store, Board: r.frame.board, ProjectDir: r.frame.project}.FM(file, "status")
	return err == nil && strings.TrimRight(string(status), "\n") == requestEndsDone
}

// requestEndsPRs gives the func that reports whether a PR has merged, from what Batch read, else from one gh
// read for each PR. It warns of a PR it could not read, which counts as not merged, and reads no more once
// GitHub's rate limit refused one.
func (r *reconcileRun) requestEndsPRs() func(url string) bool {
	merged, limited := map[string]bool{}, false
	return func(url string) bool {
		if _, read := merged[url]; read || limited {
			return merged[url]
		}
		state, err := r.batchPR(url)
		if err != nil {
			limit := (*reconcile.RateLimitError)(nil)
			limited = errors.As(err, &limit)
			r.requestEndsWarn("a request that points to " + url + " stays open: " + err.Error())
		}
		merged[url] = state == requestEndsMerged
		return merged[url]
	}
}

// requestEndsWarn writes why to stderr, on one line.
func (r *reconcileRun) requestEndsWarn(why string) {
	_, _ = fmt.Fprintln(r.stderr, "warning: "+reconcileName+": "+strings.ReplaceAll(why, "\n", "; "))
}
