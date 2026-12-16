---
kind: code
status: blocked
epic: port-agent-starts
risk: high
port: true
depends_on: [prompt-reads-go, prompt-took-binary, session-sites-binary, start-fixtures, readers-exit]
needs: prompt-reads-go: internal/prompt Once, Info, Settle and the `_prompt-once` entry. prompt-took-binary: SessionMark. session-sites-binary: SessionState. start-fixtures: tests/diff_fixtures_start.sh.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prompt/deliver.go, internal/prompt/deliver_test.go, cmd/swarm/deliver_prompt.go, cmd/swarm/prompt_reads.go:_prompt-once entry, bin/ported/_deliver-prompt, bin/ported/_prompt-once, bin/lib/agents.sh:deliver_prompt, bin/lib/agents.sh:sent_note, bin/lib/agents.sh:count_word, bin/lib/agents.sh:prompt_once, tests/diff_fixtures_deliver.sh, tests/nopy_list.txt:deliver_body line, tests/speed_list.txt:deliver_body line]
estimate_lines: 280
easy: false
---

# deliver_prompt runs in Go as the binary's _deliver-prompt entry

Uses prompt-reads-go's internal/prompt Once, Info and Settle and its `_prompt-once` entry, which this deletes; prompt-took-binary's SessionMark and session-sites-binary's SessionState. internal/prompt gains Deliver (deliver_prompt, bin/lib/agents.sh:1094-1138, with sent_note and count_word): the once form, the baseline read, the session read for a claude agent on record, two tries, every die and warning text as today, HERDR_BLOCKED_UNSENT unchanged (tell_deliver matches it) and the sent_note words start_unclear matches (bin/lib/build.sh:1071). Entry `_deliver-prompt <name> <prompt-file> [pane] [once]` reads TELL_PANE, DELIVER_LINE and the caller's SETTLE_READS as arguments the wrapper passes; bash deliver_prompt becomes a binary_run line, so its callers outside the start (resume_agent, note_wake_now, tell_deliver, send_goal, restart_resume, upgrade) run the one copy. Delete `_prompt-once` and bash prompt_once (deliver_prompt was its only caller). Keep `_prompt-settle` and bash prompt_settle: rung_late (bin/lib/lifecycle.sh:1146) still calls it, until port-step-up moves rung_late. risk high: every brief, tell and resume goes through it.

**Done when:**
- (1) tests/agent_liveness_test.sh, tests/tell_blocked_test.sh, tests/sleep_scale_test.sh and tests/step_up_slow_start_test.sh (rung_late's taken, idle and unsure cases, through the kept prompt_settle) pass. (2) tests/diff_run.sh is clean on start-fixtures' fixtures and on a body fixture tests/diff_fixtures_deliver.sh (agent_blocked before a send, one sent then unread, idle with no turn, a claude session that took it); tests/nopy_test.sh passes with `deliver_body python3 awk sed perl`, and tests/speed_list.txt names deliver_body. (3) On a worktree copy without .git, the fixture differs with a herdr-sent brief to a codex agent sent again, and with HERDR_BLOCKED_UNSENT's words changed; the PR quotes both.
