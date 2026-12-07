---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [close-fixtures, start-fixtures, nopy-expect, close-arms, readers-exit, port-story, port-close]
needs: close-fixtures: the gh and herdr answers in tests/diff_fixtures_close.sh; start-fixtures: the stub functions; nopy-expect: FX_EXPECT; close-arms: the three arms the body fixtures run; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_block.sh]
estimate_lines: 220
easy: false
---

# Differential fixtures for the lead's blocks and the three hold commands

Needs close-fixtures' gh and herdr answers in tests/diff_fixtures_close.sh, start-fixtures' stubs, nopy-expect's FX_EXPECT, and close-arms' `_escalate-story`, `_impossible-story` and `_held-story` arms. Tests only, on the bash. close-fixtures covers the paused hold. New tests/diff_fixtures_lead_block.sh, each fixture comparing stdout, stderr, the exit code, events.tsv lines, the story's state file and its .swarm/escalated/<slug> block, with FX_CALLS where its case makes a call: fx_lead_block_escalated (a counted close of an escalate build: kind: lead, escalated_from:, the escalated line; again after a reset line: drop only); fx_lead_block_no_kind (the same for a story with no kind: line: NO_KIND_LINE); fx_lead_block_impossible (close <slug> impossible with its PRs listed and not, and after a reset); fx_lead_block_cleared (close <slug> cleared-on-error); fx_close_stepped_up (close <slug> on an idle builder with no PR and the ladder on: the escalate line and no close line). Body fixtures fx_escalate_story_body, fx_impossible_story_body and fx_held_story_body, each running its `_` command through the binary when its marker is there and nothing without, FX_EXPECT set where the command prints.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) Every fixture, and each of its runs (before and after a reset, PRs listed and not), has its own break on a worktree copy without .git that makes it differ. The PR lists each with its hunk: among them a second reset offered (escalated), NO_KIND_LINE written as empty (no_kind), the none line written with PRs listed (impossible), held_for: not set (cleared), a close line after the step-up (close_stepped_up). (3) Each fixture whose case makes a call names it in FX_CALLS. (4) Each body fixture runs nothing on a tree without its marker, shown in the PR.
