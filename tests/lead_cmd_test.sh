#!/usr/bin/env bash
# lead_cmd_test.sh — `swarm.sh lead`, through bin/swarm.sh in a fixture project with made-up session
# ids: the first session takes the lead, a second takes it from the first, the first is then
# superseded, and a rerun by the lead changes nothing. A claim writes exactly one events.tsv line, its
# own, and a call that changes nothing writes none (bin/readonly/lead). A session with no id records
# no lead. A side session that runs only next and status leaves the lead file as it was, and a project
# SWARM_FORBID_PROJECT names gets no lead file. A superseded session's typed swarm.sh lead --take-back
# takes the lead back, logs took-back <id> and supersedes the session it took it from; it exits 1 for
# an agent, no session id or a bad row, writing nothing. commands/swarm.md's take-back rule is pinned.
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

# herdr and gh fail; ps lists the made-up pids, each with one start.
STUB_BIN="${ROOT}/bin"; mkdir -p "${STUB_BIN}" "${ROOT}/tmp"
for c in herdr gh; do printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/${c}"; chmod +x "${STUB_BIN}/${c}"; done
printf '#!/bin/sh\nprintf " 4242 Sat Dec 13 10:00:00 2026\\n 5151 Sat Dec 13 11:00:00 2026\\n"\n' > "${STUB_BIN}/ps"; chmod +x "${STUB_BIN}/ps"
export PATH="${STUB_BIN}:${PATH}" TMPDIR="${ROOT}/tmp"

project() { mkdir -p "$1/.swarm" "$1/docs/stories" "$1/docs/epics"; git -C "$1" init -q; touch "$1/docs/stories/README.md"; }
P="${ROOT}/p"; project "${P}"
LEADS="${P}/.swarm/lead/leads.tsv"; EV="${P}/.swarm/events.tsv"
# lead <dir> <id> <pid> [command...] — swarm.sh in <dir> as the session <id> with CLAUDE_PID <pid>.
lead() {
  local dir="$1" id="$2" pid="$3"; shift 3
  (cd "${dir}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_CODE_SESSION_ID="${id}" CLAUDE_PID="${pid}" \
    bash "${REPO}/bin/swarm.sh" "${@:-lead}" 2>&1)
}
lines() { if [[ -f "$1" ]]; then wc -l < "$1" | tr -d ' '; else echo 0; fi; }
time_of() { awk -F'\t' -v s="$1" '$2 == s { t = $5 } END { print t }' "${LEADS}"; }

check "the first session takes the lead" "$(lead "${P}" sess-a 4242)" "lead: this session took the lead"
check "its claim writes one events.tsv line, its own" "$(lines "${EV}") $(cut -f2,3,5 "${EV}" | no_version)" $'1 lead\tsess-a\ttook'
check "a second session takes the lead from the first, naming its pid" "$(lead "${P}" sess-b 5151)" \
  "lead: this session took the lead from session sess-a (pid 4242)"
check "the take-over writes one events.tsv line" "$(lines "${EV}") $(tail -n 1 "${EV}" | cut -f2,3,5 | no_version)" $'2 lead\tsess-b\ttook-over sess-a'
before="$(cat "${LEADS}")"
check "the first session's rerun is superseded at the second's time" "$(lead "${P}" sess-a 4242)" \
  "superseded: another lead took over at $(time_of sess-b), exit: end this session"
check "the lead's rerun is the lead already" "$(lead "${P}" sess-b 5151)" "lead: this session is the lead already"
check "neither rerun writes the lead file or events.tsv" "$(cat "${LEADS}") $(lines "${EV}")" "${before} 2"
out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT -u CLAUDE_CODE_SESSION_ID CLAUDE_PID=4242 bash "${REPO}/bin/swarm.sh" lead 2>&1)"
check "a session with no id records no lead" "${out} $(lines "${EV}")" \
  "lead: no session id (CLAUDE_CODE_SESSION_ID is not set), so no lead is recorded 2"

# sess-a, superseded by sess-b, types swarm.sh lead --take-back and leads again; sess-b's /loop ticks
# are then superseded at the take-back's time and take nothing back.
check "sess-a's take-back takes the lead back from sess-b" "$(lead "${P}" sess-a 4242 lead --take-back)" \
  "lead: this session took the lead back from session sess-b (pid 5151)"
check "the take-back logs took-back sess-b" "$(lines "${EV}") $(tail -n 1 "${EV}" | cut -f2,3,5 | no_version)" $'3 lead\tsess-a\ttook-back sess-b'
check "sess-a's next swarm.sh lead is the lead already" "$(lead "${P}" sess-a 4242)" "lead: this session is the lead already"
check "sess-b's swarm.sh lead is superseded at sess-a's take-back time" "$(lead "${P}" sess-b 5151)" \
  "superseded: another lead took over at $(time_of sess-a), exit: end this session"
lead "${P}" sess-b 5151 > /dev/null
check "sess-b's next /loop tick takes nothing back" "$(awk -F'\t' 'END { print $1, $2 }' "${LEADS}") $(lines "${EV}")" "take-back sess-a 3"
before="$(cat "${LEADS}")"
out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_AGENT=builder CLAUDE_CODE_SESSION_ID=sess-b CLAUDE_PID=5151 \
  bash "${REPO}/bin/swarm.sh" lead --take-back > /dev/null 2>&1; echo $?)"
check "an agent's take-back exits 1 and leaves the lead file as it was" "${out} $(cat "${LEADS}")" "1 ${before}"
out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT -u CLAUDE_CODE_SESSION_ID CLAUDE_PID=5151 \
  bash "${REPO}/bin/swarm.sh" lead --take-back 2>&1; echo "exit $?")"
check "a take-back with no session id exits 1 with one line and writes nothing" "${out} $(cat "${LEADS}") $(lines "${EV}")" \
  "swarm: lead: no session id (CLAUDE_CODE_SESSION_ID is not set), so the lead is not taken back
exit 1 ${before} 3"
B="${ROOT}/bad"; project "${B}"; mkdir -p "${B}/.swarm/lead"; printf 'claim\tsess-z\n' > "${B}/.swarm/lead/leads.tsv"
out="$( (lead "${B}" sess-a 4242 lead --take-back; echo "exit $?") | sed 's|'"${B}"'|<p>|')"
check "a take-back over a bad row exits 1 with one line and writes nothing" \
  "${out} $(cat "${B}/.swarm/lead/leads.tsv") $(lines "${B}/.swarm/events.tsv")" \
  "swarm: lead: <p>/.swarm/lead/leads.tsv: line 1: 2 fields, not 5, so the lead is not taken back
exit 1 claim	sess-z 0"
out="$(lead "${P}" sess-a 4242 lead --take 2>&1; echo "exit $?")"
check "another flag exits with usage" "$(tail -n 1 <<< "${out}") $(grep -c 'usage: swarm.sh lead \[--take-back\]' <<< "${out}")" "exit 2 1"

# commands/swarm.md's take-back rule: only the user types it; /swarm-dev:swarm and a /loop tick never run it.
rule="$(grep -F 'swarm.sh lead --take-back' "${REPO}/commands/swarm.md" || true)"
check "commands/swarm.md names swarm.sh lead --take-back" "$(grep -c . <<< "${rule}")" "1"
# shellcheck disable=SC2016  # the backticks are the doc's literal text
for words in '/swarm-dev:swarm and a `/loop` tick never run' 'only the user types it' '`! swarm.sh lead --take-back`'; do
  check "commands/swarm.md's take-back rule says: ${words}" "$(grep -cF -- "${words}" <<< "${rule}")" "1"
done

# A side session that never runs swarm.sh lead takes nothing.
lead "${P}" sess-c 6161 next > /dev/null || true
lead "${P}" sess-c 6161 status > /dev/null || true
check "a side session's next and status leave the lead file as it was" "$(cat "${LEADS}")" "${before}"

F="${ROOT}/forbidden"; project "${F}"
(cd "${F}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FORBID_PROJECT="${F}" CLAUDE_CODE_SESSION_ID=sess-a CLAUDE_PID=4242 \
  bash "${REPO}/bin/swarm.sh" lead) > /dev/null 2>&1 || true
check "the project SWARM_FORBID_PROJECT names gets no lead file and no events.tsv line" \
  "$(lines "${F}/.swarm/lead/leads.tsv") $(lines "${F}/.swarm/events.tsv")" "0 0"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
