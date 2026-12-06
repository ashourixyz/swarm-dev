#!/usr/bin/env bash
# codex_unavailable_timeout_test.sh — codex_unavailable_test.sh's other cases. A codex that times out keeps
# its reap line, and with fallback_reviewer set the fallback gets a whole codex_minutes of its own
# (SWARM_CODEX_SECONDS stands in for it here); with it empty, "codex skipped: timed out" stays. One
# reconnect line, or three followed by a review, stops nothing, and neither does a rate limit whose
# reconnect lines come seconds apart, as on Azure Foundry. The builder's brief names the new lines; the
# review brief, which runs no codex, takes the builder's skip or fallback line from the PR body.
# codex, herdr and claude are stubs on PATH (codex_unavailable_fixture.sh), as in codex_rate_limit_test.sh.
# shellcheck disable=SC2153,SC2154 # codex_unavailable_fixture.sh sets out, rc and the rest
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
# --- A silent hang past codex's time: the reap line as before, then the fallback with a whole budget of
# its own, as codex-review prints it (codex's own time is spent, so what is left would be 0). 60 s, as
# the fallback's start can take over 30 s on a busy machine.
codex "sleep 120"
n="$(count reap)"; i="$(count incident)"
review 60 "fallback_reviewer = sonnet"
check "a timeout with fallback_reviewer set: the reap line, then the fallback with a whole 60 s budget, under codex timeout" \
  "0|$((n + 1))|codex-s1|timed out after 10 min|yes|yes|yes|${i}" \
  "${rc}|$(count reap)|$(events reap | tail -1)|$(has "codex timeout: fallback sonnet reviews in its place, within 60 s" "${out}")|$(
    has "reviewed by fallback sonnet: codex timeout" "${out}")|$(has "- [P1] STUB FINDING — x.sh:3" "${out}")|$(count incident)"
check "a timeout the fallback reviewed for: codex=fallback" "fallback s1" "$(ended)"
n="$(count reap)"
review 3
check "a timeout with fallback_reviewer empty keeps codex skipped: timed out, its exit and its reap line, with no agent" \
  "1|yes|$((n + 1))|no" "${rc}|$(has "codex skipped: timed out after 10 min" "${out}")|$(count reap)|$(logged '^agent start')"
check "a timeout with no fallback: codex=skipped" "skipped s1" "$(ended)"

# --- One reconnect line that outlasts the wait, then a review: not stopped, no incident.
codex "$(say "ERROR: Reconnecting... 1/5")" "sleep 17" "$(say "review: the change holds")" "exit 0"
i="$(count incident)"
review "${HIGH}" "fallback_reviewer = sonnet"
check "one reconnect line held for 17 s, then a review: codex finishes, with no incident and no fallback" \
  "0|yes|yes|${i}|no" \
  "${rc}|$(has "review: the change holds" "${out}")|$(lacks "codex skipped" "${out}")|$(count incident)|$(logged '^agent start')"
check "a codex that reviews after one reconnect line: codex=reviewed" "reviewed s1" "$(ended)"
# Three reconnect lines followed by review output: the reconnects are no longer the last thing codex said.
codex "$(say "ERROR: Reconnecting... 1/5")" "$(say "ERROR: Reconnecting... 2/5")" "$(say "ERROR: Reconnecting... 3/5")" \
  "$(say "review: reading x.sh")" "sleep 17" "$(say "review: the change holds")" "exit 0"
review "${HIGH}" "fallback_reviewer = sonnet"
check "three reconnect lines then review output, held for 17 s: codex finishes, with no incident" \
  "0|yes|${i}|no" "${rc}|$(has "review: the change holds" "${out}")|$(count incident)|$(logged '^agent start')"

# --- A Foundry rate limit as it comes: reconnect lines seconds apart, then the rate-limit line. It is a
# rate limit (with its retry), not an unreachable codex.
codex "$(say "ERROR: Reconnecting... 1/5")" "$(say "ERROR: Reconnecting... 2/5")" "$(say "ERROR: Reconnecting... 3/5")" "sleep 4" \
  "$(say "ERROR: Reconnecting... 4/5")" "$(say "ERROR: Reconnecting... 5/5")" \
  "$(say "ERROR: rate limit exceeded: Your requests to m for m in r have exceeded token rate limit.")" "exit 1"
n="$(count incident)"
review "${HIGH}"
check "reconnect lines 4 s before a rate-limit line: a codex-limit: rate limit incident and its retry, no codex-unreachable" \
  "1|$((n + 1))|codex-s1|codex-limit: rate limit|1" \
  "${rc}|$(count incident)|$(events incident | tail -1)|$(count codex-retry)"

# --- The briefs: codex_rule (in a builder's brief) names the line an unreachable codex ends on, and the two
# new lines a fallback's review comes under. The review brief runs no codex: its PR body check takes the
# builder's skip or fallback line, so the run-time lines are not in it. If either brief drifts, this goes red.
brief="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${BIN}:${PATH}" bash "${SWARM}" _brief s1 2>&1 | tr -s '[:space:]' ' ')"
check "the builder brief's codex rule names codex skipped: unreachable, and the unreachable and timeout fallback lines" "yes|yes" \
  "$(names '"codex skipped: unreachable" when codex could not reach its provider' "${brief}")|$(
    names '(or "codex rate limit", "codex unreachable" or "codex timeout")' "${brief}")"
rbrief="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${BIN}:${PATH}" bash "${SWARM}" _review-brief s1 https://github.com/o/r/pull/1 main \
  "${p}/.swarm/reviews/s1.md" 0123456789abcdef0123456789abcdef01234567 2>&1 | tr -s '[:space:]' ' ')"
# shellcheck disable=SC2016 # the backquotes are the brief's own
check "the review brief's PR body check takes the builder's codex skipped: or reviewed by fallback line, and names no codex run of its own" "yes|0" \
  "$(names 'a `codex skipped: <why>` line or a `reviewed by fallback <model>: <why>` line' "${rbrief}")|$(
    grep -cF '(or `codex rate limit`, `codex unreachable` or `codex timeout`)' <<< "${rbrief}" || true)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
