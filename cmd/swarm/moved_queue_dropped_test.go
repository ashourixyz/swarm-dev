package main

// wait --lead's queue-dropped: line, for an open story PR the merge queue dropped while no swarm.sh merge
// waits on it, which tests/ held as a bash test. Which PRs get a row and what the line says is
// internal/leadqueue's; this holds that a poll reads the queue, asks the claims and keeps the rows.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// movedQueueDroppedGh is gh, before the package's own stub: it answers the merge queue's read with the file
// queue.json, failing while queue.fail exists, and logs it to queue.log.
const movedQueueDroppedGh = `#!/bin/sh
R="$LEADWAIT_ROOT"
case "$*" in *isInMergeQueue*) echo "$*" >> "$R/queue.log"; [ ! -e "$R/queue.fail" ] || exit 1; exec cat "$R/queue.json" ;; esac
exec "$MOVED_QUEUE_DROPPED_BIN/gh" "$@"
`

// movedQueueDroppedGone and movedQueueDroppedAdded are a PR's last queue event: its removal, and an add.
const (
	movedQueueDroppedGone  = `{"__typename":"RemovedFromMergeQueueEvent","createdAt":"2026-12-09T15:31:35Z","reason":"failed_checks"}`
	movedQueueDroppedAdded = `{"__typename":"AddedToMergeQueueEvent"}`
)

func movedQueueDroppedURL(n int) string { return "https://github.com/o/r/pull/" + strconv.Itoa(n) }

// movedQueueDroppedPR is PR n of the queue's read, on branch, with that last queue event.
func movedQueueDroppedPR(n int, branch, event string) string {
	return `{"number":` + strconv.Itoa(n) + `,"url":"` + movedQueueDroppedURL(n) + `","headRefName":"` + branch +
		`","isCrossRepository":false,"isInMergeQueue":false,"timelineItems":{"nodes":[` + event + `]}}`
}

// movedQueueDroppedLine is the line of story slug's PR n.
func movedQueueDroppedLine(slug string, n int) string {
	u := movedQueueDroppedURL(n)
	return "queue-dropped: " + slug + " " + u + " (the merge queue removed it at 2026-12-09T15:31:35Z: failed_checks, and no swarm.sh merge waits on it), " +
		"exit: find why with gh pr view " + u + ", have its builder fix it, then queue it again"
}

// a's PR and b's were dropped, a live merge claims b's, c's is queued, and d's prs: names PR 4, the one its own
// was combined into. If the stories' prs: did not reach the read, d would get no line; if the claims were not
// asked, b would get one while its merge waits; if a read that failed wrote the rows, the lines would go and
// wake the lead again once it came back. Each goes red.
func TestMovedQueueDropped(t *testing.T) {
	m := movedLeadQueueNew(t)
	bin, err := movedLeadQueueBin()
	tellMust(t, err)
	stub := filepath.Join(m.root, "queue-bin")
	tellMust(t, os.MkdirAll(stub, 0o755))
	writeExecutable(t, filepath.Join(stub, "gh"), movedQueueDroppedGh)
	m.env = append(m.env, "PATH="+stub+":"+bin+":/usr/bin:/bin", "MOVED_QUEUE_DROPPED_BIN="+bin)
	for _, slug := range []string{"a", "b", "c"} {
		m.item(slug, "kind: code", "status: ready")
	}
	m.item("d", "kind: code", "status: review", "prs: ["+movedQueueDroppedURL(4)+"]")
	m.set("queue.json", `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[`+
		strings.Join([]string{movedQueueDroppedPR(1, "story/a", movedQueueDroppedGone), movedQueueDroppedPR(2, "story/b", movedQueueDroppedGone),
			movedQueueDroppedPR(3, "story/c", movedQueueDroppedAdded), movedQueueDroppedPR(4, "fix/combined", movedQueueDroppedGone)}, ",")+`]}}}}`)
	const claim = ".swarm/merge-waiters/o/r/2"
	m.put(claim, strconv.Itoa(os.Getpid())+" "+strconv.FormatInt(clock.Real().Unix(), 10)+" swarm.sh merge "+movedQueueDroppedURL(2)+"\n")

	// dropped is the queue-dropped: lines of text.
	dropped := func(text string) string {
		var lines []string
		for line := range strings.SplitSeq(text, "\n") {
			if strings.HasPrefix(line, "queue-dropped: ") {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n")
	}
	a, b, d := movedQueueDroppedLine("a", 1), movedQueueDroppedLine("b", 2), movedQueueDroppedLine("d", 4)
	m.poll()
	m.is("a dropped PR gets its line, as does one a story's prs: names; one a live merge claims, or still queued, gets none", dropped(m.out), a+"\n"+d)
	m.is("the heads pass reads the queue once", m.logged("queue", "api graphql -f o=o -f r=r -f query="), 1)

	m.unset("proj/" + claim)
	m.poll()
	m.is("once its merge's claim goes, the claimed PR gets its line, alone", dropped(m.out), b)

	all := strings.Join([]string{a, b, d}, "\n")
	for _, c := range []struct{ why, lever string }{{"a queue read that fails", "queue.fail"}, {"a repo gh cannot name", "repo.fail"}} {
		m.set(c.lever, "")
		m.poll()
		m.is(c.why+" wakes no one with a line it had", dropped(m.out), "")
		m.is(c.why+" keeps every line in the queue", dropped(m.read(".swarm/lead/seen")), all)
		m.unset(c.lever)
		m.poll()
		m.is("once it is read again after "+c.why+", the same lines wake no one", dropped(m.out), "")
	}
}
