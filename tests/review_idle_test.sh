#!/usr/bin/env bash
# review_idle_test.sh — a review agent whose turn ended with no review file and no stop note
# (internal/stalls' ReviewIdleLines, cmd/swarm/review_idle.go, the lead queue's review-idle: lines, cmd/swarm/lead_queue.go):
# 1. swarm.sh stalls prints its review-idle: line once it has been idle past stall_minutes;
# 2. wait --lead prints its line, naming the stop grace (SWARM_STOP_GRACE, 120 s) in place of
#    stall_minutes, and only once over two polls; neither prints it while the session's turn is still
#    under way, whatever herdr reads;
# 2c. a review file older than the agent's brief is an earlier round's, and keeps neither from printing it;
# 3. with its review file written in this round, neither prints it.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# ago <minutes> — that many minutes before now, as events.tsv and a session log write a time.
ago() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - $ARGV[0] * 60))' "$1"; }

# A project whose board holds s1, ready, whose build started (its worktree is there) and whose review
# agent, review-s1, got its brief 90 minutes ago and did its last own work 40 minutes ago, past
# stall_minutes (30). Its start was cut short after the brief went: events.tsv has its try, no ok line.
P="${ROOT}/proj"; B="${P}/docs"
mkdir -p "${P}/.claude/swarm" "${B}/stories" "${B}/epics" "${P}/.swarm/state" "${P}/.swarm/briefs" "${P}/.swarm/reviews" \
  "${P}-wt/s1" "${ROOT}/bin" "${CLAUDE_CONFIG_DIR}/projects/p"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/o/r.git
printf 'board_dir = docs\nstall_minutes = 30\n' > "${P}/.claude/swarm/config"
printf -- '---\nstatus: ready\nkind: code\ntouches: [x.sh]\n---\n\n# s1\n' > "${B}/stories/s1.md"
touch -t 202001010000 "${B}/stories/s1.md"
URL=https://github.com/o/r/pull/7
printf '%s\tstory\ts1\tw:p1\tok\n%s\treview-agent:try\ts1\tw:p2\tok\n' "$(ago 120)" "$(ago 90)" > "${P}/.swarm/events.tsv"
printf '2026-12-09\tcode\ts1\tclaude\topus\thigh\tsid-b\n2026-12-09\treview\treview-s1\tclaude\topus\thigh\tsid-r\n' > "${P}/.swarm/agents.tsv"
# Its last entry ends its turn: a question to nobody.
printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus","stop_reason":"end_turn","content":[{"type":"text","text":"tell me to go on"}]}}\n' \
  "$(ago 40)" > "${CLAUDE_CONFIG_DIR}/projects/p/sid-r.jsonl"
printf 'Review %s, the PR of story s1, at its head abc, in this worktree.\n' "${URL}" > "${P}/.swarm/briefs/review-s1.md"
printf 'w:p1 s1\nw:p2 review-s1\n' > "${P}/.swarm/state/tab"

# herdr: the builder working in w:p1 and review-s1 idle in w:p2. gh: no open PR, and nothing else.
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"s1","pane_id":"w:p1","agent_status":"working"},{"name":"review-s1","pane_id":"w:p2","agent_status":"idle"}]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/gh"
# ps: the real one, except that a process list (-A) holds only this run's processes, so another test's
# swarm.sh on the machine makes nothing here busy.
# shellcheck disable=SC2016 # the stub's own shell expands $*
printf '#!/bin/sh\ncase " $* " in *" -A "*) %s "$@" | grep -F "%s"; exit 0 ;; esac\nexec %s "$@"\n' \
  "$(command -v ps)" "${ROOT}" "$(command -v ps)" > "${ROOT}/bin/ps"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/ps"

LINE="review-idle: s1 (review-s1 idle 30 min, no review file), exit: swarm.sh close review-s1, then swarm.sh review-agent s1 ${URL}"
LEAD_LINE="${LINE/idle 30 min/idle 2 min}"

# stalls — swarm.sh stalls from the project, outside herdr.
stalls() { (cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" stalls 2>/dev/null) || true; }
# poll — one `swarm.sh wait --lead 0`, which reads the queue once, under the default stop grace; its
# review-idle: lines.
poll() {
  local out
  out="$( (cd "${P}" && env -u SWARM_PROJECT -u SWARM_STOP_GRACE PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead \
    bash "${SWARM}" wait --lead 0 2>/dev/null) || true)"
  grep '^review-idle: ' <<< "${out}" || true
}
fresh_lead() { rm -rf "${P}/.swarm/lead"; mkdir -p "${P}/.swarm/lead"; : > "${P}/.swarm/lead/seen"; }

# --- 1 and 2: idle past stall_minutes with no review file.
check "1 stalls prints the review-idle line, and nothing else" "${LINE}" "$(stalls)"
fresh_lead
check "2 wait --lead prints the review-idle line, after the stop grace" "${LEAD_LINE}" "$(poll)"
check "2 it wakes the lead once" "" "$(poll)"

# --- 2b: herdr reads idle, but its session's last entry is a tool call still waiting on its result.
cp "${CLAUDE_CONFIG_DIR}/projects/p/sid-r.jsonl" "${ROOT}/sid-r.jsonl"
printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}\n' \
  "$(ago 35)" >> "${CLAUDE_CONFIG_DIR}/projects/p/sid-r.jsonl"
check "2b a turn still under way, herdr's idle stale: stalls prints nothing" "" "$(stalls)"
cp "${ROOT}/sid-r.jsonl" "${CLAUDE_CONFIG_DIR}/projects/p/sid-r.jsonl"

# --- 2c: a review file an earlier round left, older than the brief review-s1 started on, hides nothing.
printf 'head: old\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/s1.md"
touch -t 202001010000 "${P}/.swarm/reviews/s1.md"
check "2c with a review file older than its brief, stalls prints the review-idle line" "${LINE}" "$(stalls)"
fresh_lead
check "2c with a review file older than its brief, wait --lead prints the review-idle line" "${LEAD_LINE}" "$(poll)"

# --- 3: its review file written in this round.
printf 'head: abc\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/s1.md"
check "3 with its review file written, stalls prints nothing" "" "$(stalls)"
fresh_lead
check "3 with its review file written, wait --lead prints no review-idle line" "" "$(poll)"

if (( fails > 0 )); then echo "${fails} check(s) failed"; exit 1; fi
echo "all review-idle checks passed"
