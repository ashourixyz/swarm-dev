#!/usr/bin/env bash
# lead_hold_test.sh — the lead's hold. `swarm.sh hold --lead <slug> <why>` logs one hold line with
# outcome lead (<why>); unblock --startable then prints no startable: line for that story, and a later
# conductor hold line does not lift it. next lists it as a lead-hold: line with its why. hold --release
# logs released, and the next unblock --startable prints the story again; a second release is refused,
# as is a lead hold on a story not on the board or with no why. With escalate_ladder set, closing the
# builder of a held story with no PR counts no attempt, logs no idle-no-pr incident and starts no rung,
# and a step-up of it by hand is refused.
# herdr and gh are stubs on PATH; gh lists no PR for the close.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TZ=UTC
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/projects" "${ROOT}/tmp"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# herdr: panes are w:<n>; agents lists "<name> <pane>" lines, all idle, until its pane closes.
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${STUB_BIN}/herdr"
cat >> "${STUB_BIN}/herdr" <<'EOF'
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab list")     echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"s1"}]}}' ;;
  "tab close")    : > "$H/agents" ;;
  "pane close")   grep -v " $3\$" "$H/agents" > "$H/agents.x" || true; mv "$H/agents.x" "$H/agents" ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" ;;
esac
EOF
# gh: story/s1 has no PR, and the repo is o/proj.
printf '#!/bin/sh\ncase "$*" in\n  "pr list"*) echo "[]" ;;\n  "repo view"*) echo o/proj ;;\nesac\n' > "${STUB_BIN}/gh"
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"
export PATH="${STUB_BIN}:${PATH}" TMPDIR="${ROOT}/tmp"

P="${ROOT}/proj"; WT="${ROOT}/proj-wt/s1"; EV="${P}/.swarm/events.tsv"
"${GIT[@]}" init -q --bare "${ROOT}/origin.git"
"${GIT[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
mkdir -p "${P}/docs/stories" "${P}/docs/epics" "${P}/.claude/swarm" "${P}/.swarm/state"
touch "${P}/docs/stories/README.md"
for s in r q s1; do printf '%s\n' --- "status: ready" "kind: code" --- "" "# ${s}" "" "**Done when:**" "- it holds" > "${P}/docs/stories/${s}.md"; done
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init && "${GIT[@]}" -C "${P}" push -q origin main
echo "escalate_ladder = sonnet,opus,fable" > "${P}/.claude/swarm/config"
: > "${EV}"

# sw — swarm.sh in the project, outside herdr; run — inside it, as a lead's pane.
sw() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" "$@"); }
run() { (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w bash "${SWARM}" "$@" 2>&1); }
lines() { wc -l < "${EV}" | tr -d ' '; }
startable() { sw unblock --startable --backlog 2>/dev/null | grep '^startable: ' | paste -sd, -; }
holds() { awk -F'\t' '$2 == "hold" { sub(/ ~~ .*/, "", $5); print $3 " " $5 }' "${EV}" | paste -sd, -; }

rc=0; sw hold --lead gone 'waits for the epic' >/dev/null 2>&1 || rc=$?
check "a lead hold on a story not on the board fails and logs nothing" "3 0" "${rc} $(lines)"
rc=0; sw hold --lead r '  ' >/dev/null 2>&1 || rc=$?
check "a lead hold with no why fails and logs nothing" "3 0" "${rc} $(lines)"
rc=0; sw hold --release r >/dev/null 2>&1 || rc=$?
check "a release of a story under no lead hold fails and logs nothing" "4 0" "${rc} $(lines)"

check "before any hold, unblock --startable prints every ready story" "startable: q,startable: r,startable: s1" "$(startable)"
sw hold --lead r 'waits for the epic' >/dev/null
check "a lead hold logs one hold line, outcome lead (<why>)" "r lead (waits for the epic)" "$(holds)"
check "a story under a lead hold is not startable; the others still are" "startable: q,startable: s1" "$(startable)"
sw hold r 'clashes with q on docs/a.md' >/dev/null
check "a conductor's hold line after the lead's does not lift it" "startable: q,startable: s1" "$(startable)"
check "next lists the lead hold and its why" \
  "lead-hold: r (waits for the epic): no conductor starts it and no step-up runs; swarm.sh hold --release r lifts it" \
  "$(sw next 2>/dev/null | grep '^lead-hold: ' || true)"

sw hold --release r >/dev/null
check "hold --release logs released" "r lead (waits for the epic),r ok (clashes with q on docs/a.md),r released" "$(holds)"
check "after the release, unblock --startable prints it again" "startable: q,startable: r,startable: s1" "$(startable)"
check "after the release, next lists no lead hold" "" "$(sw next 2>/dev/null | grep '^lead-hold: ' || true)"

# s1 builds on sonnet in its worktree (one commit, pushed), its builder open in pane w:1, with no PR.
"${GIT[@]}" -C "${P}" worktree add -q -b story/s1 "${WT}" origin/main
echo work > "${WT}/work.txt"; "${GIT[@]}" -C "${WT}" add work.txt; "${GIT[@]}" -C "${WT}" commit -qm work
git -C "${WT}" push -q origin story/s1
printf '2026-10-01\tcode-sonnet\ts1\tclaude\tsonnet\thigh\tsess-1\n' > "${P}/.swarm/agents.tsv"
echo "w:1 s1" > "${P}/.swarm/state/s1"; echo "s1 w:1" > "${ROOT}/agents"
echo '[{"sessionId":"sess-1","status":"idle"}]' > "${CLAUDE_STUB_AGENTS}"
sw hold --lead s1 'paused for the design' >/dev/null

out="$(run step-up s1 stalled)" || true
check "a step-up by hand of a story under a lead hold is refused" "yes" \
  "$(grep -qF 'step-up: s1 is held by the lead (paused for the design)' <<< "${out}" && echo yes || echo no)"
out="$(run close s1)" || true
attempts="$(sed -n 's/^attempts: *//p' "${P}/.swarm/board-state/stories/s1" 2>/dev/null || true)"
check "closing the builder of a story under a lead hold, with escalate_ladder set, counts no attempt, logs no idle-no-pr and starts no rung" \
  "attempts=|idle-no-pr=0|escalate=0|paused=yes" \
  "attempts=${attempts}|idle-no-pr=$(grep -c 'idle-no-pr' "${EV}" || true)|escalate=$(grep -c $'\tescalate\t' "${EV}" || true)|paused=$(grep -q '^paused: s1 is held by the lead' <<< "${out}" && echo yes || echo no)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
