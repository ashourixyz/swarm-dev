# shellcheck shell=bash
# diff_fixtures_lead_queue.sh — lq_held, the story that wait --lead's queue prints a held: line for, built on
# tests/diff_fixtures_lead_prs.sh's project (lp_project). speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LQ_PASTE: what herdr's read of an agent's pane shows while its brief sits unsent: the paste inside the input
# box's two borders (a paste above them is one Claude Code took).
LQ_PASTE=$'⏺ Ready.\n────────\n❯ [Pasted text #1 +40 lines]\n────────\n  ⏵⏵ auto mode on'
# LQ_PROMPT_MS: a raised SWARM_PROMPT_TIMEOUT_MS (10 minutes), which takes PLAN_START_GRACE from its default
# 10 minutes to 45.
LQ_PROMPT_MS=600000
# LQ_CODEX_AT: when each unpushed: builder's clean codex round was logged, long past queue_minutes.
LQ_CODEX_AT=2026-12-01T00:00:00Z

# lq_held <slug> <why> — a story escalated to the lead and held for <why>: its held: line.
lq_held() { lp_item "$1" "kind: lead" "status: ready" "escalated_from: code" "held_for: $2"; }
