#!/usr/bin/env bash
# upgrade_backlog_test.sh — upgrade_test.sh's last cases. A builder idle at a round's read but busy by
# its restart waits one round. upgrade backlog moves the backlog conductor and the stories with no epic.
# A builder whose Claude review agent is busy waits for it; one still busy at the end is named, and so
# is its builder, for it; one skipped as closed holds nothing, whatever Claude Code's list reads at the
# hold. An idle review agent waits while a swarm.sh merge of its story's PR runs, and one whose merge
# runs past the wait is named for it. docs/reference*.md and commands/swarm.md describe it. claude and herdr are stubs on PATH
# (upgrade_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh runs SWARM, and sets rc, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"
# --- A builder idle at the round's read but busy by its restart waits one round, not the whole run:
# z2, after it in the list, is restarted first.
for z in z1 z2; do
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# %s\n' "${z}" > "${P}/docs/stories/${z}.md"
  echo "${z} w:${z} s${z}" >> "${H}/agents"; echo "w:${z} ${z}" >> "${P}/.swarm/state/zz"; echo 0.21.0 > "${P}/.swarm/versions/${z}"
  printf '2026-10-22\tcode\t%s\tclaude\tsonnet\thigh\ts%s\n' "${z}" "${z}" >> "${P}/.swarm/agents.tsv"
  CMD=(claude); argv "${z}" sonnet --session-id "s${z}" > "${H}/argv-w:${z}"
done
echo '[{"sessionId":"sz1","status":"idle"},{"sessionId":"sz2","status":"idle"}]' > "${H}/claude.json"
echo "${Z1_BUSY_AT:-2} s/\"sz1\",\"status\":\"idle\"/\"sz1\",\"status\":\"busy\"/" > "${H}/flip"
echo "${Z1_IDLE_AT:-13} s/\"sz1\",\"status\":\"busy\"/\"sz1\",\"status\":\"idle\"/" > "${H}/flip2"
upgrade backlog
check "z1 waits for the next round, and z2 is restarted before it" "0|start z2|start z1" "${rc}|$(order | tr '|' '\n' | grep '^start' | paste -sd'|' -)"

# --- A conductor already ready, woken by a watch, starts b5 and ends its turn again before a round
# reads it: the agents are read again that round, so b5 is restarted before the conductor, which hears of it.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; echo 0.21.0 > "${P}/.swarm/versions/b1"; echo "${NEW}" > "${P}/.swarm/versions/b2"
printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# b5\n' > "${P}/docs/stories/b5.md"
CMD=(claude); argv b5 sonnet --session-id s5 > "${H}/argv-w:b5"
cat > "${H}/onlist" <<EOF
#!/bin/sh
echo "b5 w:b5 s5" >> "${H}/agents"; echo "w:b5 b5" >> "${P}/.swarm/state/e"; echo 0.21.0 > "${P}/.swarm/versions/b5"
printf '2026-10-22\tcode\tb5\tclaude\tsonnet\thigh\ts5\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/]\$/,{"sessionId":"s5","status":"idle"}]/' "${H}/claude.json"
EOF
chmod +x "${H}/onlist"
claude_list idle busy idle; echo "${B1_IDLE_AT:-5} s/\"s1\",\"status\":\"busy\"/\"s1\",\"status\":\"idle\"/" > "${H}/flip"; echo "${ARM_AT:-4}" > "${H}/arm"
upgrade e
rm -f "${H}/onlist" "${H}/arm" "${H}/armed"
check "b5 is restarted before its conductor, which is told of it" "0|start b5|start conduct-e|1" \
  "${rc}|$(order | tr '|' '\n' | grep -E '^start (b5|conduct-e)$' | paste -sd'|' -)|$(calls 'agent prompt w:c' | grep -c "Builders restarted on swarm-dev ${NEW}: b1 b5.")"

# --- upgrade backlog moves the backlog conductor and the stories with no epic, and no epic's agents.
CB="$(cd "${P}" && SWARM_PROJECT="${P}" bash "${SWARM}" _conductor backlog)"
printf -- '---\nkind: code\nstatus: ready\n---\n\n# y1\n' > "${P}/docs/stories/y1.md"
printf 'w:k conductor\n' > "${P}/.swarm/state/${CB}"; printf 'w:y1 y1\n' > "${P}/.swarm/state/backlog"   # the backlog conductor's tab takes its name
printf '%s w:k sk\ny1 w:y1 sy\n' "${CB}" >> "${H}/agents"
printf '2026-10-22\tconduct\t%s\tclaude\topus\thigh\tsk\n2026-10-22\tcode\ty1\tclaude\tsonnet\thigh\tsy\n' "${CB}" >> "${P}/.swarm/agents.tsv"
for n in "${CB}" y1 conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
CMD=(claude); argv "${CB}" opus --session-id sk > "${H}/argv-w:k"; argv y1 sonnet --session-id sy > "${H}/argv-w:y1"
echo '[{"sessionId":"sk","status":"idle"},{"sessionId":"sy","status":"idle"},{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"
upgrade backlog
check "it restarts y1 then the backlog conductor, after its handover, and leaves epic e alone" "0|prompt w:k|keys w:y1|start y1|prompt w:y1|keys w:k|start ${CB}|prompt w:k|yes" \
  "${rc}|$(order)|$(ls "${P}"/.swarm/handover-backlog-*.md >/dev/null 2>&1 && echo yes || echo no)"
# The backlog conductor's pane is closed: its record, `conductor` in the tab named after it, maps to its name.
# z1 and z2 have no epic either, so they are in this scope with their sessions gone, and are named beside it.
for n in "${CB}" y1; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
cp "${H}/agents" "${H}/agents.keep"; sed -i.bak "/^${CB} /d" "${H}/agents"
upgrade backlog
cp "${H}/agents.keep" "${H}/agents"
check "a backlog conductor whose pane is closed is named from its record, and y1 moves" "0|1|upgrade done: 1 moved, 0 left (exit 0)" \
  "${rc}|$(awk -v n="${CB}" '/^skipped \(closed\):/ { for (i = 3; i <= NF; i++) c += ($i == n) } END { print c + 0 }' "${H}/out")|$(tail -1 "${H}/out")"

# --- review-b1 is a Claude agent now (it owns b1's PR): idle b1 waits while review-b1 is busy, and
# both are restarted once it reads idle, from Claude Code's 8th read on (its 1st is the closed check's).
printf '2026-10-22\treview\treview-b1\tclaude\tsonnet\thigh\tsr\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/^review-b1 w:r -$/review-b1 w:r sr/' "${H}/agents"
CMD=(claude); argv review-b1 sonnet --session-id sr > "${H}/argv-w:r"
review_b1() {   # <status> — review-b1 and b1 on the old version, the rest of epic e on this one
  for n in b1 review-b1; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
  for n in conduct-e b2 b5; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
  printf '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"s5","status":"idle"},{"sessionId":"sr","status":"%s"}]\n' "$1" > "${H}/claude.json"
  rm -f "${H}/flip" "${H}/flip2"
}
review_b1 busy; echo '7 s/"sr","status":"busy"/"sr","status":"idle"/' > "${H}/flip"
upgrade e
check "b1 is restarted only once its busy review agent reads idle, and both are moved" "0|yes|yes|yes" \
  "${rc}|$(awk '/^claude 8$/ { seen = 1 } /^agent start b1 / { print (seen ? "yes" : "no, before claude 8"); exit }' "${LOG}")|$(has "b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")|$(has "review-b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"
review_b1 busy
WAIT_MS=300 upgrade e
check "a review agent busy past the wait is left and named, and holds its idle builder, named for it" "1|1|1|" \
  "${rc}|$(grep -cx 'review-b1: left on 0.21.0: still busy at the end of the wait' "${H}/out")|$(grep -cx 'b1: left on 0.21.0: its review agent review-b1 stayed busy' "${H}/out")|$(calls 'agent start')"
# A builder whose Claude session is gone is skipped as closed at once, though its review agent is busy.
review_b1 busy; sed -i.bak 's/{"sessionId":"s1","status":"idle"},//' "${H}/claude.json"
WAIT_MS=300 upgrade e
check "a gone builder is skipped as closed, not held by its busy review agent" "1|1|0|" \
  "${rc}|$(grep -cE '^skipped \(closed\):( [a-z0-9-]+)* b1( |$)' "${H}/out")|$(grep -c '^b1: ' "${H}/out")|$(calls 'agent start')"
# A review agent skipped as closed (its session gone at the check) holds its builder no more, and its
# state is not read at the hold: a bad read there (the 6th, right after b1's own 5th) cannot hold b1. b4's
# session is gone here too, so the skipped line names it as well.
review_b1 idle; sed -i.bak 's/,{"sessionId":"sr","status":"idle"}//' "${H}/claude.json"
echo '5 s/^\[/X[/' > "${H}/flip"; echo '6 s/^X\[/[/' > "${H}/flip2"
WAIT_MS=300 upgrade e
check "a review agent skipped as closed holds its builder no more, whatever Claude Code's list reads at the hold" "0|1|1|0|upgrade done: 1 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cE '^skipped \(closed\):( [a-z0-9-]+)* review-b1( |$)' "${H}/out")|$(calls 'agent start b1' | grep -c .)|$(grep -c '^b1: left on' "${H}/out")|$(tail -1 "${H}/out")"
# A review agent busy through the one round that reads idle at the end, from Claude Code's 8th read
# on (the closed check reads its list once, then the round 6 times: 3 for the conductor, then b1,
# b1's hold and review-b1),
# still names idle b1, which it held.
review_b1 busy; echo '7 s/"sr","status":"busy"/"sr","status":"idle"/' > "${H}/flip"
WAIT_MS=1 upgrade e
check "a builder its review agent held in the last round is named for it, though that agent reads idle at the end" "1|1|" \
  "${rc}|$(grep -cx 'b1: left on 0.21.0: its review agent review-b1 stayed busy' "${H}/out")|$(calls 'agent start')"
# A review agent left on its old version (it could not be told the new path) that then goes busy
# still holds b1, busy at first and idle from then on.
review_b1 idle; sed -i.bak 's/"s1","status":"idle"/"s1","status":"busy"/' "${H}/claude.json"; touch "${H}/promptfail"
cat > "${H}/onstart-review-b1" <<EOF
#!/bin/sh
sed -i.bak -e 's/"sr","status":"idle"/"sr","status":"busy"/' -e 's/"s1","status":"busy"/"s1","status":"idle"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-review-b1"
WAIT_MS=3000 upgrade e
rm -f "${H}/promptfail" "${H}/onstart-review-b1"
check "a left review agent gone busy still holds its idle builder" "1|1||1" \
  "${rc}|$(grep -c '^review-b1: left on 0.21.0: ' "${H}/out")|$(calls 'agent start b1')|$(grep -cx 'b1: left on 0.21.0: its review agent review-b1 stayed busy' "${H}/out")"

# --- An idle review agent whose swarm.sh merge of its story's PR still runs is not restarted while it
# runs: the restart would end that merge, as the 0.45.0 upgrade ended two mid-queue. The next round
# after the merge exits restarts it. b1's story names its PR, and each stand-in merge claims it for
# its pid, as merge_claim does (the repo in lower case). b1 is on this version, so review-b1 is the
# one agent to move.
cp "${P}/docs/stories/b1.md" "${H}/b1.md.keep"
printf -- '---\nkind: code\nstatus: ready\nepic: e\nprs: [https://github.com/O/R/pull/7]\n---\n\n# b1\n' > "${P}/docs/stories/b1.md"
mkdir -p "${P}/.swarm/merge-waiters/o/r"
claim() { echo "$1 $(date +%s) merge https://github.com/O/R/pull/7" > "${P}/.swarm/merge-waiters/o/r/7"; }
# round_held <pane> — whether herdr's log shows a later round that held <pane>'s agent, read from
# outside the run. Here the first round reads herdr's agent list at most three times before a restart
# sends <pane> its first key: its read, its reread once the conductor is ready, and the restart's read
# of the pane's session. So a fourth read with no key sent to <pane> before it is a later round's: the
# rounds before it held the agent.
round_held() {
  [[ "$(awk -v k="pane send-keys $1 " 'index($0, k) == 1 { exit } /^agent list / { n++ } END { print n + 0 }' "${LOG}" 2>/dev/null)" -ge 4 ]]
}
# The stand-in merge runs until a later round has held review-b1 in w:r for it (round_held), or 20 s.
# Each run starts with herdr's log emptied, so the last run's calls cannot read as a hold.
merge_runs() {
  local i
  for ((i = 0; i < 1000; i++)); do
    if round_held w:r; then : > "${H}/merge-held"; return 0; fi
    sleep 0.02
  done
}
merge_ends() { kill "$1" 2>/dev/null || true; wait "$1" 2>/dev/null || true; rm -f "${P}/.swarm/merge-waiters/o/r/7"; }
review_b1 idle; echo "${NEW}" > "${P}/.swarm/versions/b1"; rm -f "${H}/merge-held" "${H}/merge-at-start"
: > "${LOG}"; merge_runs & MERGE_PID=$!
claim "${MERGE_PID}"
cat > "${H}/onstart-review-b1" <<EOF
#!/bin/sh
if kill -0 ${MERGE_PID} 2>/dev/null; then echo running; else echo ended; fi > "${H}/merge-at-start"
EOF
chmod +x "${H}/onstart-review-b1"
upgrade e
merge_ends "${MERGE_PID}"
# If upgrade_round ignored the merge, review-b1 would be restarted in the first round while it ran.
check "an idle review agent waits while a swarm.sh merge of its PR runs, and is restarted once it exits" "0|yes|ended|1" \
  "${rc}|$([[ -e "${H}/merge-held" ]] && echo yes || echo no)|$(cat "${H}/merge-at-start" 2>/dev/null)|$(grep -c -- "^review-b1: 0.21.0 -> ${NEW}" "${H}/out")"
# A merge that runs past the wait leaves the agent unrestarted, named for that merge.
review_b1 idle; echo "${NEW}" > "${P}/.swarm/versions/b1"
sleep 30 & MERGE_PID=$!
claim "${MERGE_PID}"
WAIT_MS=300 upgrade e
merge_ends "${MERGE_PID}"
check "one whose merge runs past the wait is left, named for the merge, and never sent a key" "1|1|" \
  "${rc}|$(grep -cx 'review-b1: left on 0.21.0: its swarm.sh merge of https://github.com/O/R/pull/7 still ran at the end of the wait' "${H}/out")|$(calls 'pane send-keys w:r')"
# A claim whose merge has died holds nothing: no round holds review-b1 for it, so the first round
# restarts it, as with no claim. merge_runs here only watches for a hold.
review_b1 idle; echo "${NEW}" > "${P}/.swarm/versions/b1"; rm -f "${H}/merge-held"
sleep 0 & MERGE_PID=$!; wait "${MERGE_PID}" || true
claim "${MERGE_PID}"
: > "${LOG}"; merge_runs & WATCH_PID=$!
upgrade e
merge_ends "${WATCH_PID}"
rm -f "${H}/onstart-review-b1"; cp "${H}/b1.md.keep" "${P}/docs/stories/b1.md"
check "a claim whose merge died holds nothing: no round holds review-b1, and it is moved" "0|no|1" \
  "${rc}|$([[ -e "${H}/merge-held" ]] && echo yes || echo no)|$(grep -c -- "^review-b1: 0.21.0 -> ${NEW}" "${H}/out")"

# --- The docs describe it.
for f in 'docs/reference*.md' commands/swarm.md; do
  # shellcheck disable=SC2086 # ${f} is unquoted so the reference glob expands to the set
  check "${f} describes swarm.sh upgrade" "yes" "$(grep -q 'swarm.sh upgrade' "${REPO}"/${f} && echo yes || echo no)"
done

[[ ${fails} -eq 0 ]] || { cat "${H}/out"; exit 1; }
echo "all upgrade tests passed"
