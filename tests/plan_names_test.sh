#!/usr/bin/env bash
# plan_names_test.sh — two plans run at once. /plan-epic and /plan-hld name each plan agent
# <name>-<epic> (or <name>-<hld>) and put its brief in .swarm/briefs/<epic>/<name>.md, so a second
# plan's agents start beside the first's. The starts below run the `swarm.sh agent` line the command
# files themselves give, so going back to bare names there makes the second plan's starts clash here.
# wait --lead's planned: and plan-missing: lines (the binary's leadPlansPlans) read those names and, for a plan started
# before the rename, the bare ones. commands/swarm.md lets the lead run plan_parallel plans at once.
# gh is a stub with no PRs; herdr a stub that opens a fresh pane per tab create or split, lists the
# agents started (each working in its pane), refuses a start under a name already held
# (agent_name_taken), and keeps each prompt sent to an agent's pane in ${ROOT}/prompt-<agent>.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CODEX_HOME="${ROOT}/codex-home"
P="${ROOT}/proj"; S="${P}/.swarm"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/docs/hld" "${ROOT}/bin"
git -C "${P}" init -q
: > "${P}/.claude/swarm/config"

printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  "pr list"*) echo '[]' ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
# new_pane — the next pane id, w:p<n>, kept in ${R}/panes for pane list.
new_pane() { n=$(($(cat "${R}/pane-n" 2>/dev/null || echo 0) + 1)); echo "${n}" > "${R}/pane-n"; echo "w:p${n}" >> "${R}/panes"; echo "w:p${n}"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "agent list")
    printf '{"result":{"agents":['
    awk 'NR > 1 { printf "," } { printf "{\"name\":\"%s\",\"agent_status\":\"working\",\"pane_id\":\"%s\"}", $1, $2 }' "${R}/held" 2>/dev/null
    printf ']}}\n' ;;
  "tab create") printf '{"result":{"root_pane":{"pane_id":"%s"}}}\n' "$(new_pane)" ;;
  "pane split") printf '{"result":{"pane":{"pane_id":"%s"}}}\n' "$(new_pane)" ;;
  "pane list") printf '{"result":{"panes":[%s]}}\n' "$(awk 'NR > 1 { printf "," } { printf "{\"pane_id\":\"%s\"}", $1 }' "${R}/panes" 2>/dev/null)" ;;
  "agent start")
    name="$3"; pane=""; shift 3
    while [ $# -gt 0 ]; do [ "$1" != --pane ] || pane="$2"; shift; done
    if grep -q "^${name} " "${R}/held" 2>/dev/null; then echo '{"error":{"code":"agent_name_taken"}}'; exit 1; fi
    echo "${name} ${pane}" >> "${R}/held" ;;
  "agent prompt") printf '%s\n' "$4" > "${R}/prompt-$(awk -v p="$3" '$2 == p { print $1 }' "${R}/held")"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
# old <file>... — set each file's mtime an hour back, so an output written now is newer than it.
old() { perl -e 'my $t = time - 3600; utime $t, $t, @ARGV' "$@"; }
sw() { (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w bash "${SWARM}" "$@"); }
poll() { sw wait --lead 0 2>&1 || true; }
epic() { printf -- '---\nstatus: active\n---\n\n# %s\n' "$1" > "${P}/docs/epics/$1.md"; old "${P}/docs/epics/$1.md"; }

# agent_line <command file> <tab prefix> — the `swarm.sh agent <prefix>-$1 ...` line the command file gives
# its lead, less swarm.sh: `agent scope-$1 <name>-$1 "$PWD" <role> .swarm/briefs/$1/<name>.md`.
agent_line() { awk -v t="$2-\$1" '$1 == "swarm.sh" && $2 == "agent" && $3 == t { $1 = ""; print; exit }' "$1"; }
EPIC_LINE="$(agent_line "${REPO}/commands/plan-epic.md" scope)"
HLD_LINE="$(agent_line "${REPO}/commands/plan-hld.md" plan)"
check "commands/plan-epic.md gives a swarm.sh agent scope-\$1 line" test -n "${EPIC_LINE}"
check "commands/plan-hld.md gives a swarm.sh agent plan-\$1 line" test -n "${HLD_LINE}"
# expand <line> <slug> <name> — the line for agent <name> of plan <slug>, run as codex (no claude to stub).
expand() {
  local l="${1//\$1/$2}"
  l="${l//<name>/$3}"; l="${l//<role>/codex}"; l="${l//\"\$PWD\"/${P}}"; l="${l//\"<project>\"/${P}}"
  echo "${l}"
}
# brief_of <line> — the brief path, the line's last word.
brief_of() { echo "${1##* }"; }
# start <line> — run it from the project, as the lead does; its output in ${ROOT}/start.out.
start() { local a; read -r -a a <<< "$1"; sw "${a[@]}" > "${ROOT}/start.out" 2>&1; }

# Two epics' plans, a and b: each lead writes both its briefs before any agent starts, as two plans
# running at once do, then all four agents start and stay working.
epic a; epic b
for e in a b; do
  for n in survey lead; do
    f="$(brief_of "$(expand "${EPIC_LINE}" "${e}" "${n}")")"
    mkdir -p "${P}/${f%/*}"; echo "brief for ${n} of epic ${e}" > "${P}/${f}"
  done
done
started=0
for e in a b; do
  for n in survey lead; do
    if start "$(expand "${EPIC_LINE}" "${e}" "${n}")"; then started=$((started + 1)); else sed 's/^/    /' "${ROOT}/start.out"; fi
  done
done
check "the survey and lead of epics a and b all start, with a's still working: no name clash" test "${started}" = 4
check "each plan's brief lands under .swarm/briefs/<epic>/" test "$(brief_of "$(expand "${EPIC_LINE}" b lead)")" = .swarm/briefs/b/lead.md
check "epic a's lead got a's brief, not b's, though both were written first" grep -qF 'brief for lead of epic a' "${ROOT}/prompt-lead-a"
check "and epic b's lead got b's" grep -qF 'brief for lead of epic b' "${ROOT}/prompt-lead-b"

for e in a b; do
  echo '{"summary":"s","facts":[]}' > "${S}/${e}/survey.json"; echo '{"stories":[]}' > "${S}/${e}/lead.json"
done
# Epic c's plan was started before the rename: its record and marks hold bare names. Epic d's, also,
# has a lead that ended without its output (its pane gone from herdr's list).
epic c; epic d; mkdir -p "${S}/c/started" "${S}/d/started"
printf 'w:p50 survey\nw:p51 critic\n' > "${S}/state/scope-c"; touch "${S}/c/started/survey" "${S}/c/started/critic"
echo '{"summary":"s","facts":[]}' > "${S}/c/survey.json"; echo '{"findings":[]}' > "${S}/c/critic.json"
printf 'w:p60 lead\n' > "${S}/state/scope-d"; touch "${S}/d/started/lead"
perl -e 'my $t = time - 1800; utime $t, $t, @ARGV' "${S}/d/started/lead"
out="$(poll)"
check "epic a's planned: line names only a's agents" grep -qxF 'planned: a (survey, lead done), exit: /swarm-dev:plan-epic a' <<< "${out}"
check "epic b's planned: line names only b's agents" grep -qxF 'planned: b (survey, lead done), exit: /swarm-dev:plan-epic b' <<< "${out}"
check "a plan started under the old bare names still gets its planned: line" grep -qxF 'planned: c (survey, critic done), exit: /swarm-dev:plan-epic c' <<< "${out}"
check "and an old-named agent that ended without its output still gets plan-missing:" \
  grep -qxF 'plan-missing: d lead ended without its output, exit: /swarm-dev:plan-epic d (it starts that agent again)' <<< "${out}"

# Two HLDs' plans each start their hld-lead from commands/plan-hld.md's line: no clash either.
started=0
for h in 2026-12-05-alpha 2026-12-05-beta; do
  l="$(expand "${HLD_LINE}" "${h}" hld-lead)"; f="$(brief_of "${l}")"
  mkdir -p "${P}/${f%/*}"; echo "brief for hld-lead of ${h}" > "${P}/${f}"
  if start "${l}"; then started=$((started + 1)); else sed 's/^/    /' "${ROOT}/start.out"; fi
done
check "two HLD plans' hld-leads both start" test "${started}" = 2
check "and each HLD plan's brief lands under .swarm/briefs/<hld>/" test "$(brief_of "$(expand "${HLD_LINE}" h hld-lead)")" = .swarm/briefs/h/hld-lead.md

# The commands say a name cut to the same 32 characters as a running one is refused, saying why.
epic port-board-readers-alpha; epic port-board-readers-beta; echo brief > "${ROOT}/brief.md"
start "agent scope-port-board-readers-alpha survey-constraints-port-board-readers-alpha ${P} codex ${ROOT}/brief.md" || true
rc=0; start "agent scope-port-board-readers-beta survey-constraints-port-board-readers-beta ${P} codex ${ROOT}/brief.md" || rc=$?
check "a second plan's agent whose name shares its first 32 characters with a running one is refused" test "${rc}" -ne 0
check "and the refusal says the two names run as one" grep -qF 'would run as survey-constraints-port-board-re, its first 32 characters' "${ROOT}/start.out"

# The lead may run up to plan_parallel plans at once.
check "commands/swarm.md reads the plans at once from plan_parallel, not a fixed number" \
  grep -qF "fewer plans run than \`swarm.sh config plan_parallel\` prints" "${REPO}/commands/swarm.md"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
