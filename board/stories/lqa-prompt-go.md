---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prompt-lines-binary, session-mtime-binary, foundation-exit, port-lead-queue-prs]
needs: prompt-lines-binary: the stuck-kinds classifier and prompt_lines' kinds program as it leaves it; session-mtime-binary: internal/stuckrows and prompt_lines' row program as it leaves it; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadprompt/doc.go, internal/leadprompt/prompt.go, internal/leadprompt/prompt_test.go, internal/leadprompt/testdata/, scripts/test-map.tsv:internal/leadprompt row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the prompt: lines and the record they keep

Needs prompt-lines-binary: the stuck-kinds classifier's kinds and prompt_lines' kinds program as it leaves it, which the testdata records; session-mtime-binary: internal/stuckrows' candidate rows and prompt_lines' row program as it leaves it. New rules package internal/leadprompt, rule for rule from prompt_lines (bin/lib/lifecycle.sh:4479-4682) as those two stories leave it: the candidates in order, each one's read decision (carry, busy, .sent, a read in the reads dir, .fail, a clear pane within STUCK_RECHECK, the deadline with the first read always going), LEAD_STUCK rewritten with its sixth field for a prompt, the manual mark written and dropped, a stop hidden by a running wait, a new stop dropping LEAD_SEEN's prompt: line, the waiting N min periods of question_minutes, each kind's exit, and LEAD_SEEN's lines kept for an agent unread and for a list, ps, parse or reads dir that failed (prompt_seen). A Bedrock login keeps its three exits apart: a ready story's builder, a builder whose story is not ready, and an agent that is no builder. The candidate rows, the pane read, the classifier, resend_busy, one func answering manual_slug's slug and is_builder's answer together (lqa-arms' manual-slug kind), the no-agent exit, the sleep exit (lqa-starts' kind) and the session id are funcs; question_minutes, Bedrock on, the backlog conductor's name and the time are values. Unexported names start with prompt. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: a permission prompt; one waiting two periods; a prompt over the manual footer for a ready builder (manual, marked) and for another agent; a login with and without Bedrock, for a ready story's builder, a builder whose story is not ready and an agent that is no builder; an API error with a wait running; a sleep stop new and resumed; a pane sent Enter this poll; a failed read; a clear pane inside STUCK_RECHECK; the deadline past with and without a first read; a mark dropped by a clear read. (2) On a worktree copy without .git it goes red when a status change alone counts as a new stop, when the waiting minutes round up, when an unread agent loses its seen line, and when a not-ready builder gets the non-builder Bedrock exit; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
