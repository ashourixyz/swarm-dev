---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [panes-runner-methods, lead-session-go, foundation-exit, port-next]
needs: panes-runner-methods: AgentRunner.Processes and internal/adapter/herdr/procs.go. lead-session-go: iface.go:AgentRunner as it leaves it (shared touches part).; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/prs.go, internal/prqueue/prs_test.go, internal/prqueue/testdata/prs/, internal/iface/iface.go:AgentRunner ProcessesWide, internal/adapter/herdr/procs.go:ProcessesWide]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the open story PRs joined with the board, and their conflict: and unmerged: lines

Needs panes-runner-methods (AgentRunner.Processes and internal/adapter/herdr/procs.go) and lead-session-go (iface.go:AgentRunner as it leaves it, a shared touches part). prs.go, rule for rule from bin/lib/lifecycle.sh:3441-3524: FindingsOpen, StoryPRRows (LEAD_PRS joined with each story's status, kind against the AGENT_KINDS list passed in, kept and repo:, and `<slug> -` for a repo the pass could not read) and PRLines (LEAD_SEEN's text kept for an unread repo and an UNKNOWN mergeable, conflict: unless the stuck PRs passed in name it, unmerged: with the review pass, the findings file's age by the store's mtime and the opened time against queue_minutes, one review-items read and one process read only once a line is due, a failed process read keeping the line, and both exits). review_pass and the review items are funcs. The process read is `ps -A -ww -o command=`: Processes has no -ww, so AgentRunner gains ProcessesWide(columns, bound) beside it, with Processes' 10 s. Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests with fakes: each row kind, a kept story's PR, a PR with a merge: line, a merge running in ps, a failed ps read, a findings file listing findings, a lead story's PR left out, a repo the pass could not read. (2) An adapter test: ProcessesWide passes -ww and fails past its bound. (3) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
