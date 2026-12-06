---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [state-writer-go, graph-switch, costs-go, review-rounds-go, hld-switch, grants-port, readers-exit, port-tell]
needs: state-writer-go: Set. graph-switch: open_parents' Go. costs-go: the money walk and costs_money. review-rounds-go: Round and DeclineOnlyRound. hld-switch: no_agent_granted's Go. grants-port: item_file's Go.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/review/mark.go, internal/review/mark_test.go, internal/review/testdata/mark/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: mark_review's flow and review_state, in internal/review

Needs state-writer-go's Set, graph-switch's open_parents, costs-go's money walk and costs_money, review-rounds-go's Round and DeclineOnlyRound, hld-switch's no_agent_granted and grants-port's item_file. New internal/review/mark.go, rule for rule from bin/lib/board.sh:3329-3390 and :3568-3581: Mark checks the slug, --head's 40-character sha and each PR URL as bash's dies word them; takes Heads' named and accepted lists as a func; sets the state (State: review, or blocked with held_by for a story with open parents, prs: and kept:), dies held with `(costs money)` when a parent costs money, logs base-accepted per accepted head, prints accepted: or review carried:, logs decline-only and review-finished with round= and verdict=, sets the review line's fields, prints `review: <slug> <urls>`, and then, for a story, calls the note func under merge = human or money, and the hand-over func under merge = human with no merge grant. The note and the hand-over are funcs in its Deps, filled by review-switch, so this waits on no story of this epic. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests cover: each argument die; a story put in review; an epic, with no note and no round; a held story, its state blocked with held_by and its die line, with `(costs money)` when a parent costs money; an accepted head and a carried one with their events and lines; a decline-only round's events and fields; a failed DeclineOnlyRound read taken as a pass; the note under merge = human and under money only; the hand-over skipped under a merge grant. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
