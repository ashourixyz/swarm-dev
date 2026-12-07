---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [next-story-reads-go, next-epic-reads-go, foundation-exit, port-next]
needs: next-story-reads-go: boardstate.CostsTag. next-epic-reads-go: boardstate.ConductorReport.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/stops.go, internal/prqueue/stops_test.go, internal/prqueue/testdata/stops/]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: which review PRs wait on the user's merge, and the stopped: lines

Needs next-story-reads-go (boardstate.CostsTag) and next-epic-reads-go (boardstate.ConductorReport). stops.go, rule for rule from bin/lib/lifecycle.sh:3519-3575: UserMerges (kept, merge and the HLD grant, costs money, the events rule through internal/eventsoutcome: a review ok resets, the last merge outcome held: or naming the user's merge) and StopLines (each .swarm/reviews/*.stop.md of a story not done, not one waiting on the user's merge, the grace old by the store's mtime and the clock; the told marker hides it only for a conductor in the herdr list passed in, with no report and a brief no newer than the marker; no list keeps LEAD_SEEN's stopped: lines; the note's first line with CR removed). The grace is a parameter. no_agent_granted, conduct_epic and story_conductor are funcs; the herdr list is bytes bash passes. Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests: each skip, a note under the grace, a told conductor alive, one restarted since the marker, one with its report, a failed tell (no marker), no herdr list. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
