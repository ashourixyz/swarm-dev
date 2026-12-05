---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-lists-go, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-lists-go (the board list readers, grown to add RawStatus and EpicHeading); board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/epicguard/stagegate.go, internal/epicguard/stagegate_test.go]
estimate_lines: 200
easy: false
---

# The stage gate rules run as Go (internal/epicguard/stagegate.go), with no caller yet

From epic-guard-go's review, which split it: this is part (2). Split into two stories, both depending only on board-lists-go. Grow board-lists-go to add RawStatus (board.sh:2036) and EpicHeading (:2109). (1) epic-ticket-go: internal/epicguard/ticket.go. It defines a Reader interface (Base, Head, From, Ref; absent versus failure) and ports epic_ticket_agreed (through the clock, local date), epic_agreed_reused, epic_ticket_parent, hld_ticket, epic_unticketed, board_reader and draft_lead_why. It takes a bytes-in Grants func(name string, data []byte) ([]string, line int, err error), with no temp file. Pin the same signature in hld-go's scope. (2) stage-gate-go: internal/epicguard/stagegate.go, unexported names prefixed 'stage'. It ports stage_of, fm_text, version_gt, newest_tag (named as the one copy that port-release-gates and next-origin-tags reuse, with the user merging this PR), board_epics, stage_rows, allowed_stage, epic_was_active and stage_gate. It takes the HLD ticket as a function. Each story is about 250 lines. Each records its testdata from the bash and carries the missing cases listed above, with mutation proofs for rename laundering, the parent's head check, the agreed: window, the major-stage rule and stage_gate ignoring lead_epics. Add a story that ports the readers in Go (merge_read, merge_files, merge_from, merge_gone and board_read, on pr-contents-go's Contents), and have epic-guard-switch depend on it and on frame-board-fields (board_rel). Chains: board-lists-go then epic-ticket-go or stage-gate-go then epic-guard-switch is 3 deep; pr-contents-go then the readers story then epic-guard-switch is 3 deep. The lead decided on 2026-12-05 that epicguard stays internal/epicguard, an ordinary rules package: it decides whether an epic can start, not whether anything merges, so it is not one of the protected packages (internal/guard, merge, release, agentenv).

**Done when:**
- Every rule part (2) of the scope names is ported and matches the bash on the cases the review lists, in internal/epicguard/stagegate_test.go; unexported names start with stage.
- Each case fails when its rule is removed (proved on a worktree copy, as AGENTS.md says).
