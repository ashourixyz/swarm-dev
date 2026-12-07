---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [foundation-exit, port-lead-queue-prs]
needs: the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadagents/reported.go, internal/leadagents/sign.go, internal/leadagents/restack.go, internal/leadagents/unsent.go, internal/leadagents/lines_test.go, internal/leadagents/testdata/lines/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the reported:, sign-blocked:, restack: and unsent brief: lines

Needs nothing from a story. Files in internal/leadagents, rule for rule from bin/lib/lifecycle.sh: reported.go (reported_lines, :4246-4271: the epic: lines read once, the backlog's -, any fix-main story turning the skip off), sign.go (sign_blocked_lines and sign_seen, :4285-4328: the newest sign-blocked or sign-clear incident through eventsoutcome, the pane in the list, a dirty worktree on the incident's commit, a failed git read keeping LEAD_SEEN's name, sorted slugs), restack.go (restack_lines, :3843-3869: lead lines with no pushed line, the pushed line appended once LEAD_PRS_AT is past the line's epoch, a file whose story is done or gone removed) and unsent.go (unsent_lines, :5498-5529: each role's exit; the backlog's conductor matched by its literal stem conduct-backlog and closed by its agent name, :5517-5519, so it needs no frame value). agent_work_left with count, the repo dir, the worktree, git status and log under their bound, open_item, the no-agent exit and story_prs come in as funcs. These files build without doc.go. Unexported names start with their file's stem. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: an epic's and the backlog's report with stories left, one with none, a fix-main story; a blocked builder, one committed since, a clean worktree, a failed git read with and without a seen name, two builders; a lead restack line, one pushed, a pass older than the line, a done story's file; each unsent role, a builder whose story is not ready, the backlog conductor. (2) On a worktree copy without .git it goes red when sign-blocked: slugs are not sorted, when a pass older than the line appends pushed, and when the backlog conductor is closed by its stem; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
