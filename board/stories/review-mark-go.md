---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [state-writer-go, graph-switch, costs-go, review-rounds-go, hld-switch, grants-port, readers-exit, port-tell]
needs: state-writer-go: Set. graph-switch: open_parents' Go. costs-go: the money walk and costs_money. review-rounds-go: Round and DeclineOnlyRound. hld-switch: no_agent_granted's Go. grants-port: item_file's Go.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/review/mark.go, internal/review/mark_test.go, internal/review/testdata/mark/, scripts/allow/stage-3/review-mark-go.md]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: mark_review's flow and review_state, in internal/review

Needs state-writer-go's Set, graph-switch's open_parents, costs-go's money walk and costs_money, review-rounds-go's Round and DeclineOnlyRound, hld-switch's no_agent_granted and grants-port's item_file. New internal/review/mark.go, rule for rule from bin/lib/board.sh:1600-1689 (mark_review, review_threads_hold, review_held_record, review_held_drop) and :1881-1891 (review_state): Mark checks the slug, --head's 40-character sha and each PR URL as bash's dies word them; takes Heads' named and accepted lists as a func; sets the state (State: review, or blocked with held_by for a story with open parents, prs: and kept:), dies held with `(costs money)` when a parent costs money, logs base-accepted per accepted head, prints accepted: or review carried:, logs decline-only and review-finished with round= and verdict=, sets the review line's fields, prints `review: <slug> <urls>`, and then, for a story, calls the note func under merge = human or money, and the hand-over func under merge = human with no merge grant. The note and the hand-over are funcs in its Deps, filled by review-switch, so this waits on no story of this epic. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): mark_review changed. With --head, after Heads, review_threads_hold refuses the review, the story unchanged, when a PR has a review bot's thread open or its threads cannot be read. A held --head review writes .swarm/review-held/<slug> (internal/review's Held, only for a review naming one PR), and a pass removes it. Neither write fails the review. review_state dies when the story's depends_on cannot be read. The threads read and the record's write and removal are funcs in Deps, filled by review-switch from internal/review (held.go and threads.go are on main).

**Done when:**
- (1) Go tests cover: each argument die; a story put in review; an epic, with no note and no round; a held story, its state blocked with held_by and its die line, with `(costs money)` when a parent costs money; an accepted head and a carried one with their events and lines; a decline-only round's events and fields; a failed DeclineOnlyRound read taken as a pass; the note under merge = human and under money only; the hand-over skipped under a merge grant. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- It keeps swarm.sh review's note for a costs: money story: with merge = agent, review of a story that costs money still notes its conductor (bin/lib/board.sh:1647-1649). A Go test in internal/review/mark_test.go holds it, and tests/merge_costs_setting_test.sh passes unchanged.
- Go tests cover: a --head review refused for an open thread, and for threads that cannot be read, each leaving the state as it was; a held --head review of one PR writing the record, and of two writing none; a pass removing it; a record that cannot be written or removed not failing the review; review_state's die. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
