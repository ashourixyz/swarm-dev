#!/usr/bin/env bash
# upgrade_reads_test.sh — swarm.sh upgrade's first reads cannot hold its `will move:` line or its rounds
# for long. It prints `will move:` from herdr's list before the closed check reads Claude Code's list;
# a `claude agents --json` that hangs, or a `herdr agent list` that hangs, is cut off at
# SWARM_UPGRADE_READ_MS with a line naming it, and the run goes on; the closed check starts no more
# processes with more agents. Each agent is logged on a moved: line as it moves. An agent whose state
# read never answers is left after 5 rounds on a `not moved:` line, and holds no other agent after.
# Looking up each agent's story starts no more processes with more stories on the board.
# The herdr stub logs each call in one write, so the closed check's window always finds its end.
# claude and herdr are stubs on PATH (upgrade_fixture.sh).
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

# READ_MS: each read's deadline here. A hung stub (upgrade_fixture.sh) logs a "woke" line if its
# 40-second sleep ever ends, so a read cut off at its deadline leaves none, whatever the machine's load.
READ_MS=2000
ENVV+=(SWARM_UPGRADE_READ_MS="${READ_MS}")
line_no() { grep -n -m1 -F -- "$1" "${H}/out" | cut -d: -f1; }

# --- Claude Code's list hangs at the closed check: will move: is out before it, the read is cut off
# at its deadline with a line naming it, and the run moves every agent. If will move: came after the
# closed check, its line would follow the cut's; if the read had no deadline, the stub would wake.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo 1 > "${H}/claudehang"
upgrade e; rm -f "${H}/claudehang"
cut="claude agents --json did not answer within 2s, so the closed check skips no agent for a gone session"
check "a hung claude agents is cut off, said at once and in the summary, and the run moves all three" \
  "0|1|1|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cxF "${cut}" "${H}/out")|$(grep -cxF "Claude Code's list of its sessions did not answer within 2s before the first round, so the closed check skipped no agent for a gone session" "${H}/out")|$(tail -1 "${H}/out")"
check "will move: names the three before the cut's line" "will move: conduct-e b1 b2|yes" \
  "$(grep '^will move:' "${H}/out")|$(if [[ -n "$(line_no "${cut}")" && "$(line_no 'will move:')" -lt "$(line_no "${cut}")" ]]; then echo yes; else echo no; fi)"
check "the hung claude agents was killed at its deadline, never waking" "1|0" "$(grep -cx 'claude 1' "${LOG}")|$(grep -c 'woke' "${LOG}")"

# --- Claude Code's list hangs on a round's read of an agent's state, after the closed check: it is cut
# off with a line naming it, that state reads unknown, and a later read moves the agent. If that read
# had no deadline the stub would wake; if it said nothing, no line would name it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo 2 > "${H}/claudehang"
upgrade e; rm -f "${H}/claudehang"
check "a round's hung claude agents is cut off and named, and the run still moves all three" \
  "0|1|0|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cxF "claude agents --json did not answer within 2s, so this read of an agent's state is unknown" "${H}/out")|$(grep -c 'woke' "${LOG}")|$(tail -1 "${H}/out")"

# --- herdr's list hangs at the first read: it is cut off with a line naming it, will move: says the
# agents are not known, and the next round's read moves them. If the read had no deadline, the stub
# would wake.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
touch "${H}/listhang"
upgrade e; rm -f "${H}/listhang"
check "a hung herdr agent list is cut off and named, and a later read moves the agents" \
  "1|will move: not known, as herdr's agent list could not be read before the first round|upgrade done: 3 moved, 0 left (exit 0)" \
  "$(grep -cxF "herdr agent list did not answer within 2s, so this read of it failed" "${H}/out")|$(grep '^will move:' "${H}/out")|$(tail -1 "${H}/out")"
check "the hung herdr agent list was killed at its deadline, never waking" "0" "$(grep -c 'woke' "${LOG}")"

# --- Three agents herdr lists as done at an empty prompt: each is logged on a moved: line as it moves,
# before the summary, and the run exits 0. If upgrade_moved logged nothing, no moved: line would be there.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo 'done' > "${H}/status"
upgrade e; rm -f "${H}/status"
check "three done agents each get a moved: line, before the summary, and the run exits 0" \
  "0|moved: b1: 0.21.0 to ${NEW}|moved: b2: 0.21.0 to ${NEW}|moved: conduct-e: 0.21.0 to ${NEW}|yes|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep '^moved: ' "${H}/out" | sort | paste -sd'|' -)|$(if [[ "$(line_no 'moved: conduct-e')" -lt "$(line_no "conduct-e: 0.21.0 -> ${NEW}")" ]]; then echo yes; else echo no; fi)|$(tail -1 "${H}/out")"

# --- b2's state read never answers (Claude Code lists its session with no state): five reads and rounds on, it
# is logged `not moved: b2 (<why>)` and left, and conduct-e and b1 still move, long before the wait's
# end. If the bound were gone, b2 would hold conduct-e to the end of the wait and be left there as busy.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle ""
start=${SECONDS}; WAIT_MS=90000 upgrade e; took=$((SECONDS - start))
why="its state read gave no answer [0-9]* times in a row, over [0-9]*s"
check "an agent whose state never answers is left within the bound, and the rest move" \
  "1|1|yes|1|0|moved: b1: 0.21.0 to ${NEW}|moved: conduct-e: 0.21.0 to ${NEW}|upgrade done: 2 moved, 1 left (exit 1)" \
  "${rc}|$(grep -c "^not moved: b2 (${why})$" "${H}/out")|$(if ((took < 80)); then echo yes; else echo "no, it took ${took}s, past the wait"; fi)|$(grep -c "^b2: left on 0.21.0: ${why}$" "${H}/out")|$(grep -c 'still busy at the end of the wait' "${H}/out")|$(grep '^moved: ' "${H}/out" | sort | paste -sd'|' -)|$(tail -1 "${H}/out")"

# --- A review agent whose state never answers: left as above, it holds its builder no longer, and b1
# moves. If upgrade_review_busy still read the left review agent's unknown as busy, b1 would be held to
# the end of the wait, named for its review agent.
for n in conduct-e b1 b2 review-b1; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.keep"
printf '2026-10-22\treview\treview-b1\tclaude\tsonnet\thigh\tsr\n' >> "${P}/.swarm/agents.tsv"   # a Claude review agent again
claude_list idle idle idle
sed 's/}]$/},{"sessionId":"sr","status":""}]/' "${H}/claude.json" > "${H}/claude.json.new" && mv "${H}/claude.json.new" "${H}/claude.json"   # sr there, with no state
WAIT_MS=40000 upgrade e
cp "${H}/agents.tsv.keep" "${P}/.swarm/agents.tsv"; rm -f "${P}/.swarm/versions/review-b1"
check "a review agent left for no answer holds its builder no longer" \
  "1|1|0|moved: b1: 0.21.0 to ${NEW}|moved: b2: 0.21.0 to ${NEW}|moved: conduct-e: 0.21.0 to ${NEW}|upgrade done: 3 moved, 1 left (exit 1)" \
  "${rc}|$(grep -c "^not moved: review-b1 (${why})$" "${H}/out")|$(grep -c 'its review agent review-b1 stayed busy' "${H}/out")|$(grep '^moved: ' "${H}/out" | sort | paste -sd'|' -)|$(tail -1 "${H}/out")"

# --- conduct-e's state read never answers: five rounds on it is left, unpaused and told to carry on,
# and its builders are left with it for that reason, long before the wait's end. If the bound left
# conductors out, conduct-e would hold b1 and b2 to the end of the wait.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list "" idle idle
start=${SECONDS}; WAIT_MS=90000 upgrade e; took=$((SECONDS - start))
check "a conductor whose state never answers is left within the bound, unpaused, its builders with it" \
  "1|1|yes|no|2|1|upgrade done: 0 moved, 3 left (exit 1)" \
  "${rc}|$(grep -c "^not moved: conduct-e (${why})$" "${H}/out")|$(if ((took < 80)); then echo yes; else echo "no, it took ${took}s, past the wait"; fi)|$([[ -e "${P}/.swarm/inbox/conduct-e.upgrade" ]] && echo yes || echo no)|$(grep -c "^b[12]: left on 0.21.0: its conductor's state read gave no answer$" "${H}/out")|$(cat "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null | grep -c 'could not read your state' || true)|$(tail -1 "${H}/out")"

# --- b2 reads busy, and herdr's read of its pane, for an API error stop, hangs: each read is cut off at
# its deadline, so the round goes on and the run ends at its wait. If the pane read had no deadline, the
# stub would wake, and the round would wait on it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle busy; touch "${H}/readhang"
WAIT_MS=6000 upgrade e; rm -f "${H}/readhang"
check "a hung pane read of a busy agent is cut off, and the run ends at its wait" \
  "1|yes|0|1|upgrade stopped (time limit): 2 moved, 1 left (exit 1); not moved: b2" \
  "${rc}|$(if [[ -n "$(calls 'agent read')" ]]; then echo yes; else echo no; fi)|$(grep -c 'woke' "${LOG}")|$(grep -cx 'b2: left on 0.21.0: still busy at the end of the wait' "${H}/out")|$(tail -1 "${H}/out")"

# --- The closed check reads each list once for every agent: with 9 more agents it starts no more
# processes than with 1, where bash read each agent's session and record with several. Every program
# it could start is a shim on PATH that logs "proc <name>" in herdr's log, the binary too; the check's
# window runs from Claude Code's read (the claude stub's "claude 1") to herdr's next agent list. Every
# agent is on this version already, so the run moves none and only the closed check grows with them.
[[ -n "${SWARMDEV_BIN:-}" ]] || { echo "FAIL upgrade_reads_test.sh needs SWARMDEV_BIN, which make test sets"; exit 1; }
# COUNT_READ_MS: the reads' deadline in the two counts below. Nothing there hangs, so a read cut off at READ_MS
# on a loaded runner (the claude stub killed before it logs "claude 1", an empty window) only changes the path.
COUNT_READ_MS=60000
mkdir -p "${H}/shim"
for p in python3 awk tr sed grep cat cut sort head tail wc perl cksum basename dirname mktemp; do
  printf '#!/bin/sh\necho "proc %s" >> "%s"\nexec "%s" "$@"\n' "${p}" "${LOG}" "$(command -v "${p}")" > "${H}/shim/${p}"
done
# shellcheck disable=SC2016 # $1 and $@ are the shim's own
printf '#!/bin/sh\necho "proc swarm $1" >> "%s"\nexec "%s" "$@"\n' "${LOG}" "${SWARMDEV_BIN}" > "${H}/shim/swarm"
chmod +x "${H}/shim/"*
cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.base"; cp "${H}/agents" "${H}/agents.base"
many() { # <n> — the fixture's agents and n more, each alive and on this version; then the window's count in ${H}/count.
  local i j='[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"}'   # vacuous-test: ok, the list opens here and many() closes it
  cp "${H}/agents.tsv.base" "${P}/.swarm/agents.tsv"; cp "${H}/agents.base" "${H}/agents"; : > "${P}/.swarm/state/many"
  for ((i = 1; i <= $1; i++)); do
    printf '2026-10-20\tcode\ta%s\tclaude\tsonnet\thigh\tsa%s\n' "${i}" "${i}" >> "${P}/.swarm/agents.tsv"
    echo "a${i} w:a${i} sa${i}" >> "${H}/agents"; echo "w:a${i} a${i}" >> "${P}/.swarm/state/many"
    j+=",{\"sessionId\":\"sa${i}\",\"status\":\"idle\"}"
  done
  echo "${j}]" > "${H}/claude.json"
  for n in conduct-e b1 b2 x1 $(seq -f 'a%g' 1 "$1"); do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
  ENVV_SAVE=("${ENVV[@]}"); ENVV+=(SWARMDEV_BIN="${H}/shim/swarm" PATH="${H}/shim:${H}/bin:${PATH}" SWARM_UPGRADE_READ_MS="${COUNT_READ_MS}")
  upgrade; ENVV=("${ENVV_SAVE[@]}")
  awk '/^claude 1$/ { w = 1; next } w && /^agent list/ { exit } w && /^proc / { n++ } END { print n + 0 }' "${LOG}" > "${H}/count"
}
many 1; few="$(cat "${H}/count")"; few_rc="${rc}"
many 9; lots="$(cat "${H}/count")"; lots_rc="${rc}"
echo "     the closed check started ${few} processes with 1 more agent, ${lots} with 9 more"
check "both runs end with nothing to move" "0|0|upgrade done: 0 moved, 0 left (exit 0)" "${few_rc}|${lots_rc}|$(tail -1 "${H}/out")"
check "the closed check's processes do not grow with the agents" "yes" \
  "$(if ((few > 0 && lots - few < 8)); then echo yes; else echo "no: ${few} with 1 more agent, ${lots} with 9 more"; fi)"

# --- The window above ends at herdr's next "agent list" line, so that line must reach the log whole. The
# herdr stub once wrote it in three writes (each word, then the newline), and a shim's "proc" line that
# landed between them split it: no line began "agent list", the window ran to the end of the log and
# counted the per-agent work after it, 34 processes with 9 more agents where 8 is the norm. upgrade
# itself writes beside the stub (own_panes, in upgrade_list's pipeline with a herdr read), and a slow
# runner spreads the three writes out. Here a writer appends "proc" lines while the stub logs 300 calls.
: > "${LOG}"; : > "${H}/writing"
bash -c 'while [ -e "$1" ]; do echo "proc x" >> "$2"; done' upgrade-reads-flake-load "${H}/writing" "${LOG}" & writer=$!
for ((i = 0; i < 300; i++)); do "${H}/bin/herdr" agent list > /dev/null; done
rm -f "${H}/writing"; wait "${writer}" || true
# At least 300 whole lines, not exactly: an earlier case's wake check may read herdr's list in the meantime.
check "the herdr stub logs each call whole, whatever else writes to the log beside it" "0|yes" \
  "$(grep -cvE '^(agent list |proc x)$' "${LOG}" || true)|$(if (($(grep -cx 'agent list ' "${LOG}" || true) >= 300)); then echo yes; else echo no; fi)"

# --- Looking up each closed agent's story reads the board once a round: with 30 more stories, the run
# starts no more processes than with none. bash ran agent_name on every story's slug for each closed
# agent, several processes a story, and on a board of 656 stories with 117 closed agents the run asked
# no agent for anything in 31 minutes. Three closed builders: tab records whose panes herdr lists in none.
closed_run() { # <n> — the fixture's agents, each on this version, three closed builders and <n> more stories; the run's count in ${H}/count.
  local i
  cp "${H}/agents.tsv.base" "${P}/.swarm/agents.tsv"; cp "${H}/agents.base" "${H}/agents"; : > "${P}/.swarm/state/many"
  echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"}]' > "${H}/claude.json"
  for i in 1 2 3; do
    printf '2026-10-20\tcode\tgone%s\tclaude\tsonnet\thigh\tsg%s\n' "${i}" "${i}" >> "${P}/.swarm/agents.tsv"
    echo "w:g${i} gone${i}" >> "${P}/.swarm/state/many"
  done
  for ((i = 1; i <= $1; i++)); do printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# z%s\n' "${i}" > "${P}/docs/stories/z${i}.md"; done
  for n in conduct-e b1 b2 x1; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
  ENVV_SAVE=("${ENVV[@]}"); ENVV+=(SWARMDEV_BIN="${H}/shim/swarm" PATH="${H}/shim:${H}/bin:${PATH}" SWARM_UPGRADE_READ_MS="${COUNT_READ_MS}")
  upgrade; ENVV=("${ENVV_SAVE[@]}")
  rm -f "${P}"/docs/stories/z*.md
  grep -c '^proc ' "${LOG}" > "${H}/count" || echo 0 > "${H}/count"
}
closed_run 0; few="$(cat "${H}/count")"; few_out="$(grep '^skipped (closed):' "${H}/out")"
closed_run 30; lots="$(cat "${H}/count")"
echo "     the run started ${few} processes with no more stories, ${lots} with 30 more"
check "both runs skip the three closed builders and move nothing" \
  "skipped (closed): gone1 gone2 gone3|skipped (closed): gone1 gone2 gone3|0|upgrade done: 0 moved, 0 left (exit 0)" \
  "${few_out}|$(grep '^skipped (closed):' "${H}/out")|${rc}|$(tail -1 "${H}/out")"
check "the run's processes do not grow with the board's stories" "yes" \
  "$(if ((few > 0 && lots - few < 10)); then echo yes; else echo "no: ${few} with no more stories, ${lots} with 30 more"; fi)"

[[ ${fails} -eq 0 ]] || { cat "${H}/out"; exit 1; }
echo "all upgrade reads tests passed"
