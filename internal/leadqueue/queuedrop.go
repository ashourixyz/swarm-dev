package leadqueue

// queuedrop.go is wait --lead's queue-dropped: line, for an open story PR that the merge queue
// dropped while no swarm.sh merge waits on it. A user once queued a PR by hand, the queue dropped it
// when a check failed in the merge group, and nothing said so: the lead then finished its epic on the
// word that it had merged. The heads pass reads each repo's open PRs and their last queue event
// (QueueDropRead) into a file, and each poll prints a line for each row no merge waits on
// (QueueDropLines). The binary's _queue-dropped entry (cmd/swarm/queue_dropped.go) runs both.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// QueueDropBound bounds each gh read of a page of a repo's open PRs.
const QueueDropBound = 30 * time.Second

// queueDropPages is the most pages of queueDropPage PRs one repo's read takes: a repo with more open
// PRs than that is an error, never a list cut short.
const queueDropPages = 10

// queueDropPage is how many PRs one page of the read gives, GitHub's most: queueDropQuery's first:.
const queueDropPage = 100

// queueDropStory is the branch prefix of a story's PR.
const queueDropStory = "story/"

// queueDropRemoved is the timeline type of a PR's removal from the merge queue.
const queueDropRemoved = "RemovedFromMergeQueueEvent"

// queueDropQuery reads one page of a repo's open PRs, each with its last merge-queue event: an add or
// a removal. It is one line, so a gh log keeps each call on one line.
const queueDropQuery = `query($o: String!, $r: String!, $after: String) { repository(owner: $o, name: $r) { pullRequests(states: OPEN, first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { number url headRefName isCrossRepository isInMergeQueue timelineItems(last: 1, itemTypes: [ADDED_TO_MERGE_QUEUE_EVENT, REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { __typename ... on RemovedFromMergeQueueEvent { createdAt reason } } } } } } }`

// QueueDropRow is one open story PR whose last merge-queue event is its removal, and which is not in
// the queue now.
type QueueDropRow struct {
	Repo   string `json:"repo"` // owner/repo, as the read was asked
	N      int    `json:"n"`
	Slug   string `json:"slug"`
	URL    string `json:"url"`
	At     string `json:"at"`     // when the queue removed it, as GitHub gives it
	Reason string `json:"reason"` // why, as GitHub gives it, such as failed_checks
}

// queueDropAnswer is the part of one page's answer the read takes.
type queueDropAnswer struct {
	Data struct {
		Repository *struct {
			PullRequests struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []struct {
					Number            int    `json:"number"`
					URL               string `json:"url"`
					HeadRefName       string `json:"headRefName"`
					IsCrossRepository bool   `json:"isCrossRepository"`
					IsInMergeQueue    bool   `json:"isInMergeQueue"`
					TimelineItems     struct {
						Nodes []struct {
							Typename  string `json:"__typename"`
							CreatedAt string `json:"createdAt"`
							Reason    string `json:"reason"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	} `json:"data"`
}

// QueueDropRead reads repo's open PRs through gh's GraphQL, a page at a time, and gives a row for each
// story/<slug> PR of the repo itself (a fork's is no story's), and each PR whose URL named gives a story
// (a story's prs:, which reconcile points at the PR its PR was combined into, on any branch), that is not
// in the merge queue and whose last queue event is its removal. A read that fails, runs past QueueDropBound, gives an answer it
// cannot read, or finds more than queueDropPages pages is an error.
func QueueDropRead(ctx context.Context, host iface.CodeHost, repo string, named map[string]string) ([]QueueDropRow, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, fmt.Errorf("%q is not an <owner>/<repo>", repo)
	}
	var rows []QueueDropRow
	after := ""
	for range queueDropPages {
		page, err := queueDropPageRead(ctx, host, owner, name, after)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", repo, err)
		}
		prs := page.Data.Repository.PullRequests
		for _, p := range prs.Nodes {
			last := p.TimelineItems.Nodes
			slug, ok := named[p.URL]
			if !ok && strings.HasPrefix(p.HeadRefName, queueDropStory) && !p.IsCrossRepository {
				slug, ok = strings.TrimPrefix(p.HeadRefName, queueDropStory), true
			}
			if !ok || p.IsInMergeQueue || len(last) == 0 || last[len(last)-1].Typename != queueDropRemoved {
				continue
			}
			e := last[len(last)-1]
			rows = append(rows, QueueDropRow{Repo: repo, N: p.Number, Slug: slug, URL: p.URL, At: e.CreatedAt, Reason: e.Reason})
		}
		if !prs.PageInfo.HasNextPage {
			return rows, nil
		}
		after = prs.PageInfo.EndCursor
	}
	return nil, fmt.Errorf("%s has more than %d open PRs, past what one read takes", repo, queueDropPages*queueDropPage)
}

// queueDropPageRead is one page of the read, after the cursor after ("" for the first).
func queueDropPageRead(ctx context.Context, host iface.CodeHost, owner, name, after string) (queueDropAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, QueueDropBound)
	defer cancel()
	args := []string{"api", "graphql", "-f", "o=" + owner, "-f", "r=" + name}
	if after != "" {
		args = append(args, "-f", "after="+after)
	}
	run := host.Run(ctx, append(args, "-f", "query="+queueDropQuery)...)
	var a queueDropAnswer
	switch {
	case run.NoStart != nil:
		return a, run.NoStart
	case run.CutShort:
		return a, fmt.Errorf("gh ran past %s", QueueDropBound)
	case run.Exit != 0 || run.Signal != 0:
		return a, fmt.Errorf("gh failed: %s", strings.TrimSpace(string(run.Stderr)))
	}
	if err := json.Unmarshal(run.Stdout, &a); err != nil {
		return a, fmt.Errorf("unreadable answer: %w", err)
	}
	if a.Data.Repository == nil {
		return a, fmt.Errorf("unreadable answer: no repository")
	}
	return a, nil
}

// QueueDropKeep is the rows to write after a pass over repos, in their order: read's rows for each repo
// the pass read, and old's rows for each repo it could not (one read has no entry for), so a failed read
// neither drops a line nor brings one back. A repo not in repos has no story left and loses its rows,
// unless keepUnnamed says the pass could not name every repo (gh could not resolve one): old's rows for
// each repo not in repos then follow, as they were.
func QueueDropKeep(old []QueueDropRow, repos []string, read map[string][]QueueDropRow, keepUnnamed bool) []QueueDropRow {
	var out []QueueDropRow
	named := func(r QueueDropRow) bool {
		for _, repo := range repos {
			if strings.EqualFold(r.Repo, repo) {
				return true
			}
		}
		return false
	}
	for _, repo := range repos {
		if rows, ok := read[repo]; ok {
			out = append(out, rows...)
			continue
		}
		for _, r := range old {
			if strings.EqualFold(r.Repo, repo) {
				out = append(out, r)
			}
		}
	}
	if keepUnnamed {
		for _, r := range old {
			if !named(r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// QueueDropLines gives the queue-dropped: line of each row that waiting says no swarm.sh merge waits
// on, in the rows' order:
//
//	queue-dropped: <slug> <PR URL> (the merge queue removed it at <at>: <reason>, and no swarm.sh merge waits on it), exit: <exit>
//
// A row whose wait could not be read gets no line, and its error is given, so a poll never says a PR
// was left when a merge may still hold it.
func QueueDropLines(rows []QueueDropRow, waiting func(QueueDropRow) (bool, error)) ([]string, []error) {
	var lines []string
	var errs []error
	for _, r := range rows {
		w, err := waiting(r)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.URL, err))
			continue
		}
		if w {
			continue
		}
		reason := r.Reason
		if reason == "" {
			reason = "GitHub gave no reason"
		}
		lines = append(lines, "queue-dropped: "+r.Slug+" "+r.URL+" (the merge queue removed it at "+r.At+": "+reason+
			", and no swarm.sh merge waits on it), exit: find why with gh pr view "+r.URL+
			", have its builder fix it, then queue it again")
	}
	return lines, errs
}
