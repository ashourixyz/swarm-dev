#!/usr/bin/env bash
# swarm_lead_gate_test.sh — commands/swarm.md runs swarm.sh lead before any other step, and its
# superseded: arm ends the session's loop. The order cases fail when the paragraph comes after a line
# that names a step it must come before; the arm cases fail when the arm drops one of its parts.
# shellcheck disable=SC2016  # the backticks in the patterns are literal text in the doc
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DOC="${REPO}/commands/swarm.md"
LEAD='^Before any other step, run `swarm\.sh lead`\.'
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# first <regex> — the number of the doc's first line that matches the regex, or 0 when none does.
first() {
  local n
  n="$(grep -nE "$1" "${DOC}" | head -n 1 | cut -d: -f1)" || true
  echo "${n:-0}"
}

lead_line="$(first "${LEAD}")"
check "commands/swarm.md has the swarm.sh lead paragraph" yes "$( (( lead_line > 0 )) && echo yes || echo no)"

# before <name> <regex> — the lead paragraph starts before the first line that names the step.
before() {
  local n
  n="$(first "$2")"
  if (( n == 0 )); then check "the doc names $1" yes no; return; fi
  check "swarm.sh lead comes before $1 (line ${n})" yes "$( (( lead_line > 0 && lead_line < n )) && echo yes || echo no)"
}
before "the herdr check" 'HERDR_ENV=1'
before "the docs read" 'docs/method\.md'
before "swarm.sh doctor" '`swarm\.sh doctor`'
before "the brief" '`\.claude/swarm/brief\.md`'
before "swarm.sh version" '`swarm\.sh version`'
before "swarm.sh upgrade" '`swarm\.sh upgrade`'
before "swarm.sh reconcile" '`swarm\.sh reconcile`'

# The paragraph: from its first line to the next blank one, its lines joined.
para="$(awk -v re="${LEAD}" '$0 ~ re {p = 1} p && /^$/ {exit} p' "${DOC}" | tr '\n' ' ' | tr -s ' ')"

# arm <name> <regex> — the paragraph matches the regex.
arm() {
  check "the superseded: arm $1" yes "$(grep -E "$2" > /dev/null <<< "${para}" && echo yes || echo no)"
}
arm "acts on a superseded: line" 'If it prints a `superseded:` line.*end this session.s loop'
arm "stops a dynamic /loop with ScheduleWakeup's stop" 'dynamic `/loop`, call ScheduleWakeup with `stop: true`'
arm "deletes a cron /loop's job with CronDelete" 'cron `/loop`, run CronDelete on the job CronList shows'
arm "starts no agent and no wait --lead" 'Start no agent and no `swarm\.sh wait --lead`'
arm "runs nothing else" 'run nothing else'
arm "tells the user ending the session is theirs" 'Tell the user in one line that another session leads this board and that ending this one is theirs'
arm "ends the turn" 'then end the turn'
arm "goes on at any other line" 'On any other line, go on'

if (( fails > 0 )); then echo "${fails} failed"; exit 1; fi
echo "all passed"
