#!/usr/bin/env bash
# intervene_test.sh — `swarm.sh intervene <kind> <cause> "<one line>"`: an unknown kind or cause or an
# empty line fails and logs nothing, a valid one adds one events.tsv incident line with its cause= field,
# and the old form `intervene <kind> "<one line>"`, with no cause, fails too. Then flow's incidents section counts
# the 7 days' interventions over a fixture events.tsv, and commands/swarm.md tells the lead to log
# both kinds.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# herdr, gh, stty and tput that fail, and the claude stub, so flow reads only the fixture.
STUB_BIN="${ROOT}/bin"; mkdir -p "${STUB_BIN}" "${ROOT}/tmp"
cp "${REPO}/tests/claude_stub.sh" "${STUB_BIN}/claude"
for c in herdr gh stty tput; do printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/${c}"; chmod +x "${STUB_BIN}/${c}"; done
echo '[]' > "${ROOT}/claude.json"
export PATH="${STUB_BIN}:${PATH}" CLAUDE_STUB_AGENTS="${ROOT}/claude.json" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp" TZ=UTC
unset COLUMNS LINES

P="${ROOT}/p"; mkdir -p "${P}/.swarm" "${P}/docs/stories"; git -C "${P}" init -q; touch "${P}/docs/stories/README.md"
EV="${P}/.swarm/events.tsv"
sw() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" "$@"); }
lines() { if [[ -f "${EV}" ]]; then wc -l < "${EV}" | tr -d ' '; else echo 0; fi; }
# outcome() and fields() of events.tsv's last line, read by bin/lib/events_outcome.py.
last_line() { python3 -c 'import csv, sys; sys.path.insert(0, sys.argv[1]); import events_outcome as e; row = list(csv.reader(open(sys.argv[2]), delimiter="\t"))[-1]; print(e.outcome(row)); print(" ".join("%s=%s" % kv for kv in sorted(e.fields(row).items())))' "${REPO}/bin/lib" "${EV}" | no_version; }

# The kinds and the causes, read from the lists intervene's refusals give, so this test counts what
# intervene accepts.
rc=0; out="$(sw intervene lead-typo flaky-test "typed into a pane" 2>&1)" || rc=$?
check "intervene with an unknown kind fails" "${rc}" 1
check "intervene with an unknown kind logs nothing" "$(lines)" 0
KINDS="$(sed -n "s/^swarm: intervene: the kind must be one of \(.*\), not 'lead-typo'\$/\1/p" <<< "${out}")"
check "swarm.sh names the two kinds" "${KINDS}" "lead-hand user-caught"
rc=0; out="$(sw intervene lead-hand flaky-tests "a test failed twice" 2>&1)" || rc=$?
check "intervene with an unknown cause fails and logs nothing" "${rc} $(lines)" "1 0"
CAUSES="$(sed -n "s/^swarm: intervene: the cause must be one of \(.*\), not 'flaky-tests': .*\$/\1/p" <<< "${out}")"
check "swarm.sh names the causes" "$(wc -w <<< "${CAUSES}" | tr -d ' ')" 23
check "its error lists hold and budget" "$(grep -cE -- ' hold budget other, not' <<< "${out}")" 1
rc=0; sw intervene user-caught other "  " >/dev/null 2>&1 || rc=$?
check "intervene with an empty line fails and logs nothing" "${rc} $(lines)" "1 0"
rc=0; sw intervene user-caught flaky-test >/dev/null 2>&1 || rc=$?
check "intervene with a cause and no line fails and logs nothing" "${rc} $(lines)" "1 0"
sw intervene lead-hand flaky-test "typed into a stalled conductor's pane" >/dev/null
check "a valid intervene adds one events.tsv line" "$(lines)" 1
check "the line is an incident, target -" "$(cut -f2,3 "${EV}")" $'incident\t-'
check "its outcome() is <kind>: <line> and its fields() cause=<cause>" "$(last_line)" \
  "lead-hand: typed into a stalled conductor's pane"$'\n'"cause=flaky-test"
# The old form, now that hooks/user-caught-reminder.sh names the new one: its line is no cause, so it
# fails, logs nothing, and its error lists the causes and the form.
rc=0; out="$(sw intervene user-caught "held stories found by asking" 2>&1 >/dev/null)" || rc=$?
check "the old two-argument form fails and logs nothing" "${rc} $(lines)" "1 1"
check "its error lists every cause and names the form with one" \
  "$(grep -cF -- "${CAUSES}" <<< "${out}") $(grep -cF 'swarm.sh intervene user-caught <cause> "<one line>"' <<< "${out}")" "1 1"
sw intervene user-caught other "held stories found by asking" >/dev/null
check "the same line with a cause logs" "$(lines) $(last_line)" "2 user-caught: held stories found by asking"$'\n'"cause=other"
# An unwritable log: intervene fails, says so, and does not say logged:.
chmod a-w "${EV}" "${P}/.swarm"
rc=0; out="$(sw intervene user-caught other "found by asking" 2>&1)" || rc=$?
chmod u+w "${P}/.swarm" "${EV}"
check "intervene fails when it cannot write events.tsv, and logs nothing" "${rc} $(lines)" "1 2"
check "it says nothing was logged" "$(grep -c 'nothing was logged' <<< "${out}") $(grep -c '^logged:' <<< "${out}")" "1 0"

# review-stopped: a review the lead started again by hand. In a project of its own, so the counts below stay.
# Without review-stopped in swarm.sh's causes, intervene refuses the cause and logs nothing.
lines2() { if [[ -f "${P2}/.swarm/events.tsv" ]]; then wc -l < "${P2}/.swarm/events.tsv" | tr -d ' '; else echo 0; fi; }
P2="${ROOT}/p2"; mkdir -p "${P2}/.swarm" "${P2}/docs/stories"; git -C "${P2}" init -q; touch "${P2}/docs/stories/README.md"
(cd "${P2}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" intervene lead-hand review-stopped "restarted a review that stopped on a moved head" >/dev/null 2>&1) || true
check "intervene lead-hand review-stopped logs one incident with cause=review-stopped" \
  "$(lines2) $(cut -f2,3 "${P2}/.swarm/events.tsv" 2>/dev/null) $(grep -c 'cause=review-stopped' "${P2}/.swarm/events.tsv" 2>/dev/null || true)" $'1 incident\t- 1'
# hold (a story held back by hand) and budget (work paused for the GitHub API or usage budget): without
# them in swarm.sh's causes, intervene refuses each and logs nothing, so the retro could not count them.
for c in hold budget; do
  (cd "${P2}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" intervene lead-hand "${c}" "a ${c} line" >/dev/null 2>&1) || true
done
check "intervene lead-hand hold and budget each log one incident with their cause" \
  "$(lines2) $(tail -n 2 "${P2}/.swarm/events.tsv" 2>/dev/null | grep -oE 'cause=[a-z-]+' | tr '\n' ' ')" "3 cause=hold cause=budget "

# The fixture: on top of those two, interventions 1, 3 and 6 days ago (two kinds), one 8 days ago that
# the 7 days leave out, and other incidents that are not interventions. One pinned now dates them
# and flow's --since, so a run across midnight counts the same days.
NOW="$(date +%s)"
ago() { python3 -c 'import datetime, sys; print((datetime.datetime.fromtimestamp(int(sys.argv[1]), datetime.timezone.utc) - datetime.timedelta(days=int(sys.argv[2]))).strftime("%Y-%m-%dT%H:%M:%SZ"))' "${NOW}" "$1"; }
ev() { printf '%s\tincident\t-\tw:1\t%s\n' "$(ago "$1")" "$2" >> "${EV}"; }
ev 1 "user-caught: held stories found by asking"
ev 3 "user-caught: slow CI found by asking"
ev 6 "lead-hand: merged by hand"
ev 8 "lead-hand: too old"
ev 2 "wait-timeout: busy"
ev 2 "login: Login expired"
since="$(python3 -c 'import datetime, sys; print(datetime.date.fromtimestamp(int(sys.argv[1])) - datetime.timedelta(days=6))' "${NOW}")"
flow="$(sw flow --since "${since}" | sed -n '/^## incidents$/,/^$/p' | awk -F'\t' -v kinds=" ${KINDS} " 'index(kinds, " " $2 " ") { n += $3 } END { print n + 0 }' || true)"
check "flow counts 5 interventions in the last 7 days" "${flow}" 5

# commands/swarm.md tells the lead to log each kind with intervene, in the form with a cause.
for kind in ${KINDS}; do
  check "commands/swarm.md names ${kind} with a cause" "$(grep -c "swarm.sh intervene ${kind} <cause> \"" "${REPO}/commands/swarm.md")" 1
done
# and lists every cause it can pick from.
missing=""; for c in ${CAUSES}; do grep -qF -- "\`${c}\`" "${REPO}/commands/swarm.md" || missing+=" ${c}"; done
check "commands/swarm.md lists every cause" "${missing}" ""

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
