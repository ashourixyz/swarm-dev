#!/usr/bin/env bash
# close_arms_test.sh — the dispatch arms the Go close bridges for bash rules other epics own: each is one
# call of its function, printing and exiting as it does, and none is logged: events.tsv gets only the
# function's own lines. _impossible-story (listed 1 and 0), _held-story (paused, cleared-on-error),
# _escalate-story (an escalate build, and another role), _review-state (to review, and to blocked with
# its parents printed), _review-pass, _conductor-report, _report-collected (an ok close, none, and a
# refused close with and without tried), _fm-gone (a story on the board, one a commit deleted) and
# _record-incident's [slug] for a name of AGENT_NAME_MAX characters or more.
# herdr and gh are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" TZ=UTC
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"
# shellcheck disable=SC2016 # the stub's own $1
printf '#!/bin/sh\n[ "$1" = --version ] && echo "herdr 0.9.5"\nexit 0\n' > "${STUB_BIN}/herdr"
# shellcheck disable=SC2016 # the stub's own $1 and $2
printf '#!/bin/sh\n[ "$1 $2" = "repo view" ] && echo o/proj\nexit 0\n' > "${STUB_BIN}/gh"
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

P="${ROOT}/proj"; ST="${P}/docs/stories"
PRS='[{"url":"https://github.com/o/proj/pull/5","state":"OPEN"}]'
# fresh — a project whose ready story s1 depends on p1, ready too, with events.tsv holding one line.
fresh() {
  rm -rf "${P}"; mkdir -p "${ST}" "${P}/docs/epics" "${P}/.claude/swarm" "${P}/.swarm"
  "${GIT[@]}" init -q "${P}"
  printf '%s\n' --- "status: ready" "kind: code" "depends_on: [p1]" --- "" "# s1" > "${ST}/s1.md"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# p1" > "${ST}/p1.md"
  : > "${P}/.claude/swarm/config"
  "${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init
  printf '2026-10-18T09:00:00Z\tstory\ts1\tw:1\tok\n' > "${P}/.swarm/events.tsv"
}
# arm <args...> — swarm.sh <args> in the project: what it printed (stdout and stderr), a |, then its exit code.
arm() {
  local out rc=0
  out="$(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUB_BIN}:${PATH}" \
    bash "${SWARM}" "$@" 2>&1)" || rc=$?
  printf '%s|%s' "${out}" "${rc}"
}
lines() { wc -l < "${P}/.swarm/events.tsv" | tr -d ' '; }
# last — the newest events.tsv line's command, slug and outcome.
last() { tail -1 "${P}/.swarm/events.tsv" | awk -F'\t' '{ print $2 "|" $3 "|" $5 }' | no_version; }
state() { sed -n "s/^$1: *//p" "${P}/.swarm/board-state/stories/s1"; }
block() { cat "${P}/.swarm/escalated/s1"; }

# _impossible-story: the lead's block, with no line logged.
fresh
check "_impossible-story with listed 1 and no PR holds s1 for the lead, its block saying none was found" \
  "impossible: s1 is kind: lead now, for the lead to re-scope or drop|0|lead|code|1|1" \
  "$(arm _impossible-story s1 1 "[]")|$(state kind)|$(state escalated_from)|$(grep -c '^No PR was found on story/s1.$' <<< "$(block)")|$(lines)"
fresh
got="$(arm _impossible-story s1 0 "")"
check "_impossible-story with listed 0 says gh did not list the PRs" "0|1|1" \
  "${got##*|}|$(grep -c '^swarm.sh did not list the PRs on story/s1' <<< "$(block)")|$(lines)"

# _held-story: the lead's block with held_for:, and held_story's own held line.
for cause in paused cleared-on-error; do
  fresh
  check "_held-story ${cause} holds s1, its block naming the PR, and logs only its held line" \
    "held: s1 is kind: lead now (${cause}), for the lead to lift the hold with reset, or drop|0|lead|${cause}|1|2|held|s1|ok (${cause})" \
    "$(arm _held-story s1 "${cause}" "${PRS}")|$(state kind)|$(state held_for)|$(grep -c '^- https://github.com/o/proj/pull/5$' <<< "$(block)")|$(lines)|$(last)"
done

# _escalate-story: an escalate build's close escalates it; another role's changes nothing.
fresh
printf '2026-10-18\tescalate\ts1\tclaude\tfable\thigh\tsess-1\n' > "${P}/.swarm/agents.tsv"
check "_escalate-story of an escalate build escalates it and logs only its escalated line" \
  "escalated: s1 is kind: lead now, for the lead to reset or drop|0|lead|2|escalated|s1|ok (attempts 2, 1 PRs)" \
  "$(arm _escalate-story s1 2 "${PRS}")|$(state kind)|$(lines)|$(last)"
fresh
printf '2026-10-18\tcode\ts1\tclaude\topus\thigh\tsess-1\n' > "${P}/.swarm/agents.tsv"
check "_escalate-story of a code build prints nothing and changes nothing" "|0||1" \
  "$(arm _escalate-story s1 2 "${PRS}")|$(state kind)|$(lines)"

# _review-state: p1 open holds s1 blocked, the parents printed; with p1 done, s1 goes to review.
fresh
check "_review-state with an open parent: blocked, held_by p1, p1 printed" \
  "p1|0|blocked|p1|https://github.com/o/proj/pull/5|k1|1" \
  "$(arm _review-state "${ST}/s1.md" k1 https://github.com/o/proj/pull/5)|$(state status)|$(state held_by)|$(state prs)|$(state kept)|$(lines)"
fresh
printf '%s\n' --- "status: done" "kind: code" --- "" "# p1" > "${ST}/p1.md"
check "_review-state with no open parent: review, nothing printed" "|0|review||1" \
  "$(arm _review-state "${ST}/s1.md" "" https://github.com/o/proj/pull/5)|$(state status)|$(state held_by)|$(lines)"

# _review-pass: a findings file that is a pass on its head, and a head with none.
fresh
mkdir -p "${P}/.swarm/reviews"; printf '%s\n' "head: h1" "" "## Findings" "" "none" > "${P}/.swarm/reviews/s1.md"
check "_review-pass of a passed head exits 0" "|0" "$(arm _review-pass s1 h1)"
check "_review-pass of a head with no review exits 1" "|1" "$(arm _review-pass s1 h2)"

# _conductor-report: where a conductor's report goes.
check "_conductor-report prints the epic's report path" "${P}/.swarm/conduct-e1.report.md|0" "$(arm _conductor-report conduct-e1)"

# _report-collected: an ok close of the conductor after its report collects it; a refused one only with tried.
rep="${P}/.swarm/conduct-e1.report.md"; echo report > "${rep}"; touch -t 202610181000 "${rep}"
check "_report-collected with no close after the report exits 1" "|1" "$(arm _report-collected conduct-e1 "${rep}")"
printf '2026-10-18T11:00:00Z\tclose\tconduct-e1\t-\trefused (busy)\n' >> "${P}/.swarm/events.tsv"
check "_report-collected with a refused close and no tried exits 1" "|1" "$(arm _report-collected conduct-e1 "${rep}")"
check "_report-collected with a refused close and tried exits 0" "|0" "$(arm _report-collected conduct-e1 "${rep}" tried)"
printf '2026-10-18T11:05:00Z\tclose\tconduct-e1\t-\tok\n' >> "${P}/.swarm/events.tsv"
check "_report-collected with an ok close after the report exits 0" "|0" "$(arm _report-collected conduct-e1 "${rep}")"

# _fm-gone: a field of a story on the board, and of one a commit deleted, read from git's copy.
fresh
printf '%s\n' --- "status: review" "repo: other" --- "" "# g1" > "${ST}/g1.md"
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm g1
check "_fm-gone of a story on the board prints its field" "code|0" "$(arm _fm-gone "${ST}/s1.md" kind)"
"${GIT[@]}" -C "${P}" rm -q "${ST}/g1.md" && "${GIT[@]}" -C "${P}" commit -qm "drop g1"
check "_fm-gone of a story a commit deleted prints git's copy's field" "other|0" "$(arm _fm-gone "${ST}/g1.md" repo)"

# _record-incident: a name of 33 characters gives no slug of its own, so [slug] carries slug=.
long=review-a-slug-of-twenty-six-chars
check "the name is 33 characters" 33 "${#long}"
check "_record-incident with a slug prints nothing and exits 0" "|0" "$(arm _record-incident "${long}" "wait-timeout: quiet" a-slug-of-twenty-six-chars)"
check "_record-incident with a slug writes one incident line carrying slug=" \
  "2|incident|${long}|wait-timeout: quiet ~~ slug=a-slug-of-twenty-six-chars" "$(lines)|$(last)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
