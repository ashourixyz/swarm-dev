---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [prompt-took-binary, sleep-scale-tests-outside, lib-tests-frame, readers-exit]
needs: prompt-took-binary: internal/sessions SessionTook. sleep-scale-tests-outside: tests/sleep_scale_test.sh driven from outside. lib-tests-frame: binary_run's frame in the harnesses that reach deliver_prompt.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/prompts.go, internal/adapter/herdr/prompts.go, internal/adapter/herdr/prompts_test.go, internal/prompt/settle.go, internal/prompt/settle_test.go, cmd/swarm/prompt_reads.go, bin/ported/_prompt-once, bin/ported/_prompt-settle, bin/lib/agents.sh:prompt_once, bin/lib/agents.sh:last_json, bin/lib/agents.sh:agent_info, bin/lib/agents.sh:prompt_settle, docs/port/sites.tsv:last_json row, scripts/test-map.tsv:internal/prompt row]
estimate_lines: 290
easy: false
---

# prompt_once and prompt_settle run in Go

No deps in this epic. Uses prompt-took-binary's internal/sessions SessionTook, sleep-scale-tests-outside's outside checks of deliver_prompt's waits, and lib-tests-frame's harness frame. New file internal/iface/prompts.go: interface Prompts (Prompt with the --wait/--until/--timeout form and the once form, AgentGet), on herdr.Runner in internal/adapter/herdr/prompts.go, each bound a little past herdr's own --timeout, with an adapter test that fails when a bound is not past the --timeout it passes. Rules package internal/prompt: Once (prompt_once with last_json, bin/lib/agents.sh:1160-1190: working, blocked, herdr's refusal codes, sent, unread), Info (agent_info, :1192), Settle (prompt_settle, :1211-1231: taken, again <status>, unsure <why>), sleeping through internal/clock's Nap so SWARM_SLEEP_SCALE holds, and FableReads (start_agent's fable rule, :786-788: SLOW_PROMPT_TIMEOUT_MS / 2 less PROMPT_TIMEOUT_MS, over 5000, unless the prompt timeout was set), with the timeouts and whether the setting is set as arguments, so the Go names no SWARM_ variable. Entries `_prompt-once <target> <prompt-file> <timeout-ms>` and `_prompt-settle <target> <status> <completion> <reads> [<name> <mark> <line> [logonly]]`, with markers; bash prompt_once and prompt_settle become binary_run lines, deliver_prompt is unchanged. `_prompt-settle` and bash prompt_settle stay after deliver-prompt-go, since rung_late (bin/lib/lifecycle.sh:1146) calls prompt_settle until port-step-up moves it. Deletes last_json's inline Python and agent_info's json call (P13).

From the plan PR's codex pass: bash deliver_prompt still reads its baseline through agent_info (bin/lib/agents.sh:1094-1138) until deliver-prompt-go lands. Add an `_agent-info` entry and a bash shim that calls Go's Info, so that caller keeps working.

**Done when:**
- Bash deliver_prompt still gets its baseline through the `_agent-info` shim, in a stand-in test.
- (1) Go tests: Once over herdr replies recorded from the bash (a warning line before the JSON, server_binary_stale, agent_blocked, a timeout with no status, no JSON and exit 1); Settle over a read sequence for each verdict; FableReads for fable with and without the setting. (2) tests/sleep_scale_test.sh, tests/agent_liveness_test.sh and tests/step_up_slow_start_test.sh (rung_late's taken, idle and unsure cases) pass, and tests/diff_run.sh --base <base> HEAD is clean. (3) On a worktree copy without .git, a Go test goes red with two missed reads no longer breaking the loop, one with unread counted as sent, and the adapter test with a bound equal to the --timeout; the PR quotes the FAIL lines.
