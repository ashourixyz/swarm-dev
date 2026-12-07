---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prompt-lines-binary, session-mtime-binary, foundation-exit, port-lead-queue-prs]
needs: prompt-lines-binary: tests/diff_fixtures_prompt_lines.sh's fixture project and pane stubs; session-mtime-binary: tests/diff_fixtures_stuck_rows.sh's session fixtures; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_prompt_stops.sh]
estimate_lines: 230
easy: false
---

# Differential fixtures for the prompt: stops prompt-lines-binary's file does not cover, the Bedrock login exits among them

Needs prompt-lines-binary: tests/diff_fixtures_prompt_lines.sh's fixture project and pane stubs, reused, and its cases, which this file does not repeat; session-mtime-binary: tests/diff_fixtures_stuck_rows.sh's session fixtures, reused. New tests/diff_fixtures_prompt_stops.sh, one fx_ per case, each one `swarm.sh wait --lead 0` poll printing its lines, exit status and stderr. Cases: a sleep stop resumed this poll (the resume's tell stubbed) and one already resumed; manual mode for a ready builder (marked), then dropped by a clear read; a login without Bedrock; a Bedrock login (CLAUDE_CODE_USE_BEDROCK=1) for a ready story's builder, for a builder whose story is not ready, and for an agent that is no builder, each with its exact exit (bin/lib/lifecycle.sh:4626-4630); a prompt waiting two periods of question_minutes; an agent left unread keeping LEAD_SEEN's prompt: line; an upgrade running. No exit changes: the fixtures pin them before the Go.

**Done when:**
- (1) tests/diff_run.sh --base HEAD is clean over the new file, head against head, run twice. (2) On a worktree copy without .git with prompt_lines' is_builder branch skipped, the run names the not-ready-builder fixture as different; the PR quotes it. (3) Each fixture's output holds the line it is named for; the PR lists them. (4) scripts/select-tests.sh --run passes.
