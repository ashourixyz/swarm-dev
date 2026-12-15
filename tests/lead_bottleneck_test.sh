#!/usr/bin/env bash
# lead_bottleneck_test.sh — the lead-bottleneck: line (internal/leadqueue/bottleneck.go,
# cmd/swarm/lead_bottleneck.go, bin/lib/board.sh's lead_bottleneck):
# 1. with the lead busy past the limit since the last start, an idle conductor and nothing startable,
#    swarm.sh next and swarm.sh status each print the line once;
# 2. with a builder started in the window, neither prints it;
# 3. with no lead-stop line (lead_stop = off), the pane that runs next is the lead's, and next prints it;
# 4. with a release due while the conductor works (the wait's also: release line), neither prints it.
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

# A project with an empty board and the conductor conduct-e1 running in w:c, idle, with no report:
# next's step is its wait, which starts nothing. The last start was s1's build, 60 minutes ago. The
# lead's last turn ended in w:lead 30 minutes ago, and its session (sid-lead, as herdr names it for
# w:lead) has written an entry every 2 minutes since, the last one 2 minutes ago.
P="${ROOT}/proj"; B="${P}/docs"
mkdir -p "${P}/.claude/swarm" "${B}/stories" "${B}/epics" "${P}/.swarm/state" "${ROOT}/bin" "${CLAUDE_CONFIG_DIR}/projects/p"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/o/r.git
printf 'board_dir = docs\n' > "${P}/.claude/swarm/config"
printf '%s\tstory\ts1\tw:c\tok ~~ version=0.42.0\n%s\tlead-stop\t-\tw:lead\tallowed ~~ role=lead version=0.42.0\n' \
  "$(ago 60)" "$(ago 30)" > "${P}/.swarm/events.tsv"
for m in 28 26 24 22 20 18 16 14 12 10 8 6 4 2; do
  printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","name":"Bash"}]}}\n' "$(ago "${m}")"
done > "${CLAUDE_CONFIG_DIR}/projects/p/sid-lead.jsonl"
printf 'w:c conduct-e1\n' > "${P}/.swarm/state/conduct-e1"

# herdr: the lead working in w:lead, the conductor idle in w:c. gh and claude: nothing.
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"","pane_id":"w:lead","agent_status":"working","agent_session":{"value":"sid-lead"}},{"name":"conduct-e1","pane_id":"w:c","agent_status":"idle"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:lead"},{"pane_id":"w:c"}]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/gh"
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/claude"

LINE="lead-bottleneck: the lead has worked 30 min since the last start or hand-off; 1 agent idle; nothing startable, exit: hand the work off by Where each job goes in /swarm-dev:swarm: a one-off story with fix: true or its issue, or a survey agent through swarm.sh agent"

# run <command> — swarm.sh <command> from the project in the lead's pane; its lead-bottleneck: lines,
# leading spaces dropped.
run() {
  local out
  out="$( (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead \
    bash "${SWARM}" "$1" 2>/dev/null) || true)"
  grep 'lead-bottleneck: ' <<< "${out}" | sed 's/^ *//' || true
}

# --- 1: busy past the limit, with nothing started since.
check "1 next prints the line once" "${LINE}" "$(run next)"
check "1 status prints the line once" "${LINE}" "$(run status)"

# --- 2: a builder started 10 minutes ago.
printf '%s\tstory\ts2\tw:c\tok ~~ version=0.42.0\n' "$(ago 10)" >> "${P}/.swarm/events.tsv"
check "2 with a builder started in the window, next prints nothing" "" "$(run next)"
check "2 with a builder started in the window, status prints nothing" "" "$(run status)"

# --- 3: no lead-stop line, as with lead_stop = off: the session's entries alone, 28 minutes of them.
printf '%s\tstory\ts1\tw:c\tok ~~ version=0.42.0\n' "$(ago 60)" > "${P}/.swarm/events.tsv"
check "3 with no lead-stop line, next reads the lead from its own pane" "${LINE/worked 30 min/worked 28 min}" "$(run next)"

# --- 4: case 1's files, with a release due: origin/main has a change since the tag v1.2.0-beta, which
# names no patch or minor, so next asks gh nothing and says a bare release on the wait's also: line.
printf '%s\tstory\ts1\tw:c\tok ~~ version=0.42.0\n%s\tlead-stop\t-\tw:lead\tallowed ~~ role=lead version=0.42.0\n' \
  "$(ago 60)" "$(ago 30)" > "${P}/.swarm/events.tsv"
(
  cd "${P}" || exit 1
  git init -q --bare "${ROOT}/origin.git" && git remote set-url origin "${ROOT}/origin.git"
  g=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false -c tag.gpgsign=false)
  printf '.swarm/\n.claude/\n' > .git/info/exclude
  mkdir -p .claude-plugin bin && echo '{"name":"x","version":"1.2.0-beta"}' > .claude-plugin/plugin.json
  echo "# Stories" > docs/stories/README.md
  "${g[@]}" add -A && "${g[@]}" commit -q -m init && "${g[@]}" tag v1.2.0-beta
  echo x > bin/x && "${g[@]}" add -A && "${g[@]}" commit -q -m change
  git push -q --tags origin HEAD:main && git fetch -q origin && git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
)
nx="$( (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead bash "${SWARM}" next 2>/dev/null) || true)"
if grep -q '^also: release' <<< "${nx}"; then echo "ok   4 next's wait step carries an also: release line"
else echo "FAIL 4 next's wait step carries no also: release line: ${nx}"; fails=$((fails + 1)); fi
check "4 with a release due on the wait's also: line, next prints nothing" "" "$(run next)"
check "4 with a release due on the wait's also: line, status prints nothing" "" "$(run status)"

if (( fails > 0 )); then echo "${fails} check(s) failed"; exit 1; fi
echo "all lead-bottleneck checks passed"
