---
kind: code
status: blocked
epic: after-ports-lead-items
depends_on: [stage3-exit]
needs: "stage3-exit: the last stage-3 port patch cut, so this refusal merges into the minor (docs/reference-merging.md:1721)"
touches: ["cmd/swarm/next_lead.go:nextLeadSuperseded", "cmd/swarm/next_lead.go:nextLeadWarn", "cmd/swarm/next.go:nextCmd superseded call", "cmd/swarm/next_lead_test.go:TestNextLeadBadFile", "cmd/swarm/board_pr.go:boardPR", "cmd/swarm/board_pr.go:superseded check", "cmd/swarm/finish.go:finishWire.boardPR", "cmd/swarm/board_pr_test.go:superseded cases", "cmd/swarm/finish_test.go:superseded case", "cmd/swarm/drop_test.go:superseded case", "docs/reference-lead.md:board-pr entry"]
estimate_lines: 120
easy: true
---

# A superseded lead's board-pr, finish and drop refuse with the superseded: line

Needs stage3-exit: stage 3's last port patch is cut, so this refusal merges into v0.49.0 (docs/reference-merging.md:1721).
board-pr already runs its Go entry everywhere: bin/ported/board-pr is on main, and optimise --file reaches it through swarm.sh (cmd/swarm/optimise.go:645,681).

Reuse cmd/swarm/next_lead.go's nextLeadSuperseded (:30-46) and nextLeadPs (:65-69); do not copy it. Four copies of the rule exist already (next_lead.go, lead_stop.go:205-225, next_took_over.go:66-116, lead_cmd.go:239,320).
Its warning, nextLeadWarn (:23), names next. Give nextLeadSuperseded the command's name for that line; next passes `next` (cmd/swarm/next.go:649), so its text stays `warning: next does not check ...`.
superseded-merge adds the same parameter and builds beside this story. Both name `cmd/swarm/next_lead.go:nextLeadSuperseded` in touches, so the conductor's clash rule builds one after the other. If superseded-merge merged first, the parameter is there: use it.
superseded-merge also changes the ps rule in nextLeadSameProcess, which this story calls through and keeps as it finds it.

board-pr has two front doors, and both call boardPRDeps directly:
- boardPR (cmd/swarm/board_pr.go:54-80), after its step check (:56-58);
- finishWire.boardPR (cmd/swarm/finish.go:136-138), which finish's Start and Open run (:92-97), and which drop reaches through finishBoard (finish.go:3-5).

A check in boardPR alone would leave a superseded lead's finish and drop opening board PRs.
So the check goes in one function in board_pr.go that both call before boardPRDeps, and that returns the superseded: line or "".
- boardPR dies with boardPRFailed and that line, which main records as the board-pr:<step> event.
- finishWire.boardPR gives the line back as its error, so finish and drop end on it, as on board-pr's other refusals, and start no worktree.

An unreadable lead file warns once, naming board-pr, and runs as before (next's rule, next_lead.go:35-40).
Agents are never superseded: their session ids are not in the lead file, and CLAUDE_CODE_SESSION_ID is not in AGENT_ENV (internal/agentenv/lists.txt).

Overlap: board/stories/decisions-block.md (`later`) touches "board-pr open's check", a check in the same front door. The two share no touches part, so neither waits on the other; whichever builds second keeps the other's check.

Add the refusal to docs/reference-lead.md's board-pr entry (:1334) as its own line: a superseded lead's board-pr, finish and drop refuse with the superseded: line.
No fixture's output changes, so no allow entry.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./cmd/swarm/, with the lead file marking CLAUDE_CODE_SESSION_ID superseded and CLAUDE_PID not the lead row's:
  - board-pr start, open and done each exit boardPRFailed with `swarm: superseded: another lead took over at <time>, exit: end this session` on stderr, make no worktree and run no git or gh call.
  - `finish <slug>` and `drop <slug>` on a board in the repo each exit non-zero with the superseded: line on stderr, and run no `git worktree add` and no `gh pr create`.
- (2) The current lead (same pid and start), an id the file does not mark, no id and no lead file run board-pr, finish and drop as before.
  An unreadable lead file gives one warning naming board-pr and runs as before.
- (3) TestNextLeadBadFile and next's other superseded tests pass, the warning still naming next.
- (4) On a worktree copy without .git, each goes red, and the PR quotes the FAIL lines: the check removed; the check moved after boardPRDeps; the check called from boardPR but not finishWire.boardPR; the same-process lead refused.
- (5) docs/reference-lead.md's board-pr entry has the refusal on its own line. gofmt -l . prints nothing. go vet ./..., errcheck, the layer checks, go test ./... and scripts/select-tests.sh --run pass.
