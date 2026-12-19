---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [overlap-go, free-name-go, agent-field-go, note-sender-header, lead-session-go, readers-exit, port-tell]
needs: overlap-go: builder_state's Go. free-name-go: Retire and ReadState. agent-field-go: Field, OwnPanes, AgentStatus. note-sender-header: internal/paneagent's review pane. lead-session-go: the bounded agent list.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reconcile/build.go, internal/reconcile/build_test.go]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: a merged build's checks and closes, and review's hand-over close, in internal/reconcile

Needs overlap-go's builder_state Go, free-name-go's Retire and ReadState, agent-field-go's Field, OwnPanes and AgentStatus, note-sender-header's internal/paneagent (the review pane, review_pane's and pane_review_name's rule) and the bounded agent list lead-session-go added (the Runner's Agents(bound), internal/iface/iface.go:33). New internal/reconcile/build.go, rule for rule: BranchMerged (bin/lib/board.sh:2074: the batch's branch answer, else two gh pr list reads, the worktree HEAD an ancestor of the PR's head, refs/pull/<n>/head fetched when missing); KeptBuild (:2098, exit 2 as an error kind); HasUpstream and BehindUpstream (:2421-2430, the fetch failure on stderr); MergedBuild (:1905) and MergedReview (:1931) with their lines, CLOSE_PANE_KEPT as a result; HandedReview (:1704) with its lines. Closing a builder, clearing a build, shutting and archiving a pane, and starting close_when_idle are funcs in its Deps, filled by the switch stories with close-switch's Go and reconcile-arms' `_close-idle-start`. BranchMerged's gh pr list reads take RECONCILE_READ_WAIT as reconcile-reads-go does. Each such call gets its own context from context.WithTimeout(RECONCILE_READ_WAIT, 60 s, reconcile-read-bounds' value) made in the function that calls the code host, since CodeHost.Run sets no deadline of its own (internal/adapter/gh/gh.go:40). Every herdr call is bounded as bound_herdr bounds it (SWARM_NOTE_HERDR_WAIT, else HERDR_LIST_WAIT). Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): the bash here is unchanged, apart from moving. BranchMerged's gh pr list reads report a rate limit as reconcile-reads-go's reads do, so reconcile stops rather than reads it as unread.

**Done when:**
- (1) Go tests cover: BranchMerged with the batch's answer, with gh's, with an open PR, a HEAD past the PR's head, a missing head fetched, and a fetch that fails; KeptBuild's uncommitted, unheld-commits and unread answers; BehindUpstream's failed fetch line; MergedBuild with a builder open, none and unknown, and a pane kept; MergedReview's role, pane-record, idle and own-pane cases; HandedReview from another pane, from its own, under a herdr that cannot list, and a retire that fails, each with bash's line. Each gh context carries a deadline no later than RECONCILE_READ_WAIT. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- A Go test covers BranchMerged's gh pr list failing on the rate limit, which gives the rate-limit error. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
