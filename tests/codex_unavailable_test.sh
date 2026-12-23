#!/usr/bin/env bash
# codex_unavailable_test.sh — codex-review when codex could not reach its provider. A codex whose output
# ends in three reconnect lines, or in a "stream disconnected before completion" line, is stopped well
# before its timeout (or exits on them, as codex does on a broken stream), logs a codex-unreachable
# incident, and with fallback_reviewer set a fallback reviews in its place ("reviewed by fallback
# <model>: codex unreachable"); with it empty, codex-review prints "codex skipped: unreachable" and fails.
# The reconnect line codex prints with no connection at all ("Reconnecting... waiting for network")
# counts as the "Reconnecting... N/5" one does. codex_unavailable_timeout_test.sh holds the rest.
# codex, herdr and claude are stubs on PATH (codex_unavailable_fixture.sh), as in codex_rate_limit_test.sh.
# shellcheck disable=SC2034,SC2153,SC2154 # codex_unavailable_fixture.sh runs SWARM, and sets out, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" SWARM_STALL_POLL_MS=200 \
  SWARM_CONDUCTOR_POLL=1 CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
# shellcheck source=codex_unavailable_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/codex_unavailable_fixture.sh"

# --- Three reconnect lines, then a hang: stopped long before its time, a codex-unreachable incident, and
# the fallback reviews; with no fallback, codex skipped: unreachable.
codex "$(say "ERROR: Reconnecting... 1/5")" "$(say "ERROR: Reconnecting... 1/5")" "$(say "ERROR: Reconnecting... 1/5")" "sleep 120"
review "${HIGH}" "fallback_reviewer = sonnet"
check "three reconnect lines then a hang: stopped within 30 s, a codex-unreachable incident, and the fallback reviews" \
  "yes|0|codex-s1|codex-unreachable|yes|yes|yes" \
  "$(within 30 "$(used)")|${rc}|$(events incident)|$(logged '^agent start fallback-s1 .*--model sonnet ')|$(
    has "reviewed by fallback sonnet: codex unreachable" "${out}")|$(has "- [P1] STUB FINDING — x.sh:3" "${out}")"
check "an unreachable codex the fallback reviewed for: its codex-review line says codex=fallback for s1" "fallback s1" "$(ended)"
check "the fallback's brief says codex could not reach its provider" "yes" \
  "$(has "codex could not reach its model provider, so you review in its place" "$(cat "${p}/.swarm/briefs/fallback/s1.md")")"
n="$(count incident)"
review "${HIGH}"
check "with fallback_reviewer empty, three reconnect lines stop codex within 30 s and print codex skipped: unreachable" \
  "yes|1|yes|$((n + 1))|codex-s1|codex-unreachable|no" \
  "$(within 30 "${ran}")|${rc}|$(has "codex skipped: unreachable" "${out}")|$(count incident)|$(events incident | tail -1)|$(logged '^agent start')"
check "an unreachable codex with no fallback: its codex-review line says codex=skipped" "skipped s1" "$(ended)"
# The line codex 0.164.0 printed, at 15, 22, 35 and 57 s, when run against a local port that refused it on
# 2026-11-14: no N/5 in it. Three of them are an unreachable codex too.
WAITING="ERROR: Reconnecting... waiting for network"
codex "$(say "${WAITING}")" "$(say "${WAITING}")" "$(say "${WAITING}")" "sleep 120"
n="$(count incident)"
review "${HIGH}"
check "three waiting-for-network reconnect lines then a hang: stopped within 30 s, a codex-unreachable incident, codex skipped: unreachable" \
  "yes|1|yes|$((n + 1))|codex-s1|codex-unreachable" \
  "$(within 30 "${ran}")|${rc}|$(has "codex skipped: unreachable" "${out}")|$(count incident)|$(events incident | tail -1)"

# --- One "stream disconnected before completion" line, then a hang: the same.
codex "$(say "ERROR: stream disconnected before completion: error sending request for url (https://x.openai.azure.com/openai/responses)")" "sleep 120"
n="$(count incident)"
review "${HIGH}" "fallback_reviewer = sonnet"
check "a stream-disconnected line then a hang: stopped within 30 s, a codex-unreachable incident, and the fallback reviews" \
  "yes|0|$((n + 1))|codex-s1|codex-unreachable|yes" \
  "$(within 30 "$(used)")|${rc}|$(count incident)|$(events incident | tail -1)|$(has "reviewed by fallback sonnet: codex unreachable" "${out}")"
n="$(count incident)"
review "${HIGH}"
check "with fallback_reviewer empty, a stream-disconnected line prints codex skipped: unreachable" \
  "yes|1|yes|$((n + 1))|codex-s1|codex-unreachable" \
  "$(within 30 "${ran}")|${rc}|$(has "codex skipped: unreachable" "${out}")|$(count incident)|$(events incident | tail -1)"

# --- The same lines from a codex that exits on them at once, as the real codex does on a broken stream:
# it is gone long before codexreview's unreachable grace, so the live poll never sees it, and Limit reads
# its output after it exits.
codex "$(say "ERROR: stream disconnected before completion: error sending request for url (https://x.openai.azure.com/openai/responses)")" "exit 1"
n="$(count incident)"
review "${HIGH}" "fallback_reviewer = sonnet"
check "a stream-disconnected line then exit 1: a codex-unreachable incident, and the fallback reviews" \
  "0|$((n + 1))|codex-s1|codex-unreachable|yes" \
  "${rc}|$(count incident)|$(events incident | tail -1)|$(has "reviewed by fallback sonnet: codex unreachable" "${out}")"
n="$(count incident)"
review "${HIGH}"
check "with fallback_reviewer empty, a stream-disconnected line then exit 1 prints codex skipped: unreachable" \
  "1|yes|$((n + 1))|codex-s1|codex-unreachable" \
  "${rc}|$(has "codex skipped: unreachable" "${out}")|$(count incident)|$(events incident | tail -1)"
codex "$(say "ERROR: Reconnecting... 1/5")" "$(say "ERROR: Reconnecting... 2/5")" "$(say "ERROR: Reconnecting... 3/5")" "exit 1"
n="$(count incident)"
review "${HIGH}"
check "with fallback_reviewer empty, three reconnect lines then exit 1 print codex skipped: unreachable" \
  "1|yes|$((n + 1))|codex-s1|codex-unreachable" \
  "${rc}|$(has "codex skipped: unreachable" "${out}")|$(count incident)|$(events incident | tail -1)"


if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
