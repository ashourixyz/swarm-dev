package main

// work_requests.go is the part of swarm.sh work above the board's rows: what the user asked for, from the
// project's store, and who led when, from the lead file. internal/requests holds the words (list.go).

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/requests"
	"github.com/redscaresu/swarm-dev/internal/work"
)

const (
	workRequestsHeading = "What you asked for, the longest quiet first"
	workRequestsNone    = "no request is recorded"
	workRequestsUnread  = "the requests cannot be read: "
	workRequestsLed     = "Who led over the last %d days, and so had the requests"
	workRequestsNoLed   = "not known: "
)

// workRequests is that part, with the blank line after it. It is "" in an agent's run, which reads neither
// file. rows are the board's, whose movements it takes. A store or a lead file that cannot be read is a line
// that says why, and never the error of the run.
func workRequests(c *call, rows []work.ListRow, now time.Time) string {
	if os.Getenv(agentenv.SwarmAgent) != "" || os.Getenv(agentenv.SwarmGhCaller) != "" {
		return ""
	}
	all, err := recordStore(c).Requests()
	switch {
	case err != nil:
		return workRequestsPart(workRequestsHeading, []string{workRequestsUnread + strings.Join(strings.Fields(err.Error()), " ")}) + "\n"
	case len(all) == 0:
		return workRequestsPart(workRequestsHeading, []string{workRequestsNone}) + "\n"
	}
	moved := map[requests.ListItem]requests.ListMoved{}
	for _, r := range rows {
		it := requests.ListItem{Kind: requests.Story, Slug: r.Item.Slug}
		if r.Item.Epic {
			it.Kind = requests.Epic
		}
		moved[it] = requests.ListMoved{At: r.Moved.At, Said: r.Moved.String()}
	}
	age := func(at time.Time) string {
		if a := next.WaitAgeWords(at, now); a != next.WaitAgeUnknown {
			return a + " ago"
		}
		return next.WaitAgeUnknown
	}
	return workRequestsPart(workRequestsHeading, requests.List(all, moved, age)) +
		workRequestsPart(fmt.Sprintf(workRequestsLed, requests.ListLedDays), workRequestsLeads(c, now)) + "\n"
}

// workRequestsLeads is who led when, or why it is not known.
func workRequestsLeads(c *call, now time.Time) []string {
	rows, err := leadfile.File{Store: c.store, Path: leadfile.Path(c.frame.project)}.Read()
	if err != nil {
		return []string{workRequestsNoLed + err.Error()}
	}
	return requests.ListLed(rows, now)
}

// workRequestsPart is heading, then each of lines indented under it.
func workRequestsPart(heading string, lines []string) string {
	return heading + "\n  " + strings.Join(lines, "\n  ") + "\n"
}
