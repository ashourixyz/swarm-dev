#!/usr/bin/env bash
# epic_finish_test.sh — a conductor's note after a story's merge (swarm.sh merge) or handover (swarm.sh
# review, under merge = human) ends with `finish: epic <e> has no agent work left` only once no story of
# the epic is an agent's (agent_work_left): none ready, building or with its PR open and not yet in
# review, none blocked on an agent's work, none in review that its review agent merges next, and no
# fix-main story started. A story in review that is the user's, and one blocked on a kind: lead story,
# hold nothing up. The report is the lead's only finish sign, so a conductor told to finish early would
# leave a review agent's PR with nobody to act on its escalations. It drives swarm.sh merge, review and
# next from outside, with gh, herdr and claude stubs on PATH: herdr's also closes panes, so the last
# merge's reconcile can close review-s.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# settle — wait (10 s at most) for the deferred wake check a note leaves (the binary's _note-wake) to finish.
settle() { local i; for ((i = 0; i < 50; i++)); do compgen -G "${ROOT}/proj/.swarm/inbox/*.later" >/dev/null || return 0; sleep 0.2; done; }
trap 'settle; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" SWARM_NOTE_WAKE_SECS=1

# The project and its stubs, as tests/merge_test.sh's are, cut to what these merges and handovers read.
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
P="${ROOT}/proj"; FX="${ROOT}/fx"; S="${P}/docs/stories/s.md"
H1=1111111111111111111111111111111111111111
M=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa; URL=https://github.com/o/r/pull/7
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${ROOT}/bin"
# The user's settings allow swarm.sh merge, so a conductor may start under merge = agent.
mkdir -p "${CLAUDE_CONFIG_DIR}"; echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${CLAUDE_CONFIG_DIR}/settings.json"
git -C "${P}" init -q
# The board's repo has an origin, a local bare repo the gh stub names o/r (${FX}/origin).
git init -q --bare "${ROOT}/origin.git"; git -C "${P}" remote add origin "${ROOT}/origin.git"

# gh: pr view (state ${FX}/state.<n>, else ${FX}/state), pr merge (fails unless --match-head-commit is
# ${FX}/head; marks the PR merged with merge commit ${M}), repo view and pr list from ${FX}; each api
# path from serve's fixture.
printf '#!/usr/bin/env bash\nFX="%s"; LOG="%s"; M="%s"\n' "${FX}" "${ROOT}/gh.log" "${M}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${LOG}"
# serve <key> — the fixture <key>; with none, a 404 Not Found.
serve() {
  if [ -e "${FX}/$1" ]; then cat "${FX}/$1"
  else echo "gh: Not Found (HTTP 404)" >&2; exit 1; fi
}
case "$1 $2" in
  "pr view")
    st="$(cat "${FX}/state.${3##*/}" 2>/dev/null || cat "${FX}/state")"
    q=""; prev=""; for a in "$@"; do [ "${prev}" != -q ] || q="${a}"; prev="${a}"; done
    out="$(printf '{"state":"%s","headRefOid":"%s","baseRefName":"main","mergeCommit":%s,"changedFiles":%s,"body":null,"commits":[{}],"mergeable":"MERGEABLE","headRefName":"story/s","isCrossRepository":false,"isDraft":false}\n' \
      "${st}" "$(cat "${FX}/head")" "$(cat "${FX}/mergecommit")" "$(cat "${FX}/nfiles")")"
    if [ -n "${q}" ]; then printf '%s\n' "${out}" | jq -r "${q}"; else printf '%s\n' "${out}"; fi ;;
  "pr merge")
    case " $* " in *" --disable-auto "*) exit 0 ;; esac
    want=""; prev=""; for a in "$@"; do [ "${prev}" != --match-head-commit ] || want="${a}"; prev="${a}"; done
    [ "${want}" = "$(cat "${FX}/head")" ] || { echo "GraphQL: Head branch was modified. Review and try the merge again." >&2; exit 1; }
    echo MERGED > "${FX}/state"; printf '{"oid":"%s"}' "${M}" > "${FX}/mergecommit" ;;
  "repo view") case "$*" in *nameWithOwner*) cat "${FX}/origin" ;; *) cat "${FX}/repo" ;; esac ;;
  "pr list") echo '[]' ;;
  "pr diff") cat "${FX}/diff" ;;
  api*)
    [ "$2" != rate_limit ] || exit 0   # the budget is not spent
    # A PR's review threads (_pr-ready --merge's read): none open.
    case "$*" in *reviewThreads*) printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' "$(cat "${FX}/head")"; exit 0 ;; esac
    # The PR's commits, through merge's --jq filter: one plain commit at ${FX}/head, so no merge to scan.
    case "$*" in *"/pulls/"*"/commits"*)
      q=.; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
      printf '[{"sha":"%s","parents":[{"sha":"%040d"}]}]\n' "$(cat "${FX}/head")" 0 | jq -r "${q}"; exit ;;
    esac
    # reconcile's read of who closed a PR: no one named.
    case "$2" in repos/*/issues/*) echo '{"closed_by":null}'; exit 0 ;; esac
    for a in "$@"; do [ "${a}" = -i ] || path="${a}"; done   # the gh shim appends -i to a conditional read
    sha="${path#*/commits/}"; sha="${sha%%/*}"
    case "${path}" in
      *statusCheckRollup*) serve poll ;;   # none: the caller reads by REST
      *"mergeQueue(branch"*) serve mq ;;
      *"mutation("*) echo '{"data":{}}' ;;
      # The base's head (merge's red-base read, --jq .sha): commit.main, fresh's 7777777.
      */commits/main) serve commit.main ;;
      */check-runs*) serve "${sha}.checks" ;;
      */commits/*/status*) serve "${sha}.status" ;;
      */actions/runs*) sha="${path#*head_sha=}"; serve "${sha%%&*}.runs" ;;
      */actions/workflows\?*) echo '{"total_count":0,"workflows":[]}' ;;
      # --slurp (the epic guard's read) wraps the one page in a list of pages.
      */pulls/*/files*) case " $* " in *" --slurp "*) echo "[$(cat "${FX}/files")]" ;; *) serve files ;; esac ;;
      */rules/branches/*) serve rules ;;
      */branches/*) echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
      # compare/<head>...<base branch>: the base gained nothing. compare/<base branch>...<head>: the PR's
      # files. Two commits: the second holds the first.
      */compare/*) c="${path##*/compare/}"; to="${c#*...}"; c="${c%%...*}"
                   if [ "${#c}" = 40 ] && [ "${#to}" != 40 ]; then echo '{"ahead_by":0,"files":[]}'
                   elif [ "${#c}" != 40 ]; then echo "{\"files\":$(cat "${FX}/files")}"
                   else echo '{"status":"ahead","behind_by":0}'; fi ;;
      # The PR's merge ref: a 422, as before GitHub makes one, so the workflows are read at the head.
      */commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
      */contents/.github/workflows\?*) ref="${path##*ref=}"; if [ -e "${FX}/workflows.${ref}" ]; then serve "workflows.${ref}"; else serve workflows; fi ;;
      */contents/*) f="${path%%\?*}"; serve "wf.${f##*/}" ;;
      # A commit's files: one file outside the board.
      */commits/*) echo '{"files":[{"filename":"bin/x"}]}' ;;
      *) echo "stub: no fixture for ${path}" >&2; exit 1 ;;
    esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# run <name> <status> [conclusion] [sha] — one check run, or with [sha] one workflow run on it.
run() {
  local c=null; [[ -z "${3:-}" ]] || c="\"$3\""
  printf '{"name":"%s","status":"%s","conclusion":%s,"html_url":"https://github.com/o/r/runs/%s","path":".github/workflows/%s.yml","head_sha":"%s"}' \
    "$1" "$2" "${c}" "$1" "$1" "${4:-${M}}"
}
# page <file> <key> <item>... — one page of a list.
page() { local f="$1" k="$2" IFS=,; shift 2; printf '{"total_count":%s,"%s":[%s]}\n' "$#" "${k}" "$*" > "${f}"; }
# item <slug> <front-matter line>... — a fresh story: its file, and no state file.
item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; rm -f "${P}/.swarm/board-state/stories/$1"; }
# fresh [config line]... — merge = agent (a later line overrides it); story s in review with prs:
# ${URL}; head ${H1} with one green check run; squash allowed; on the merge commit a green check run and
# a green run of ci, the one workflow that runs on push to main. At ${H1} .github/workflows lists
# nothing, so merge waits on no pull_request workflow.
fresh() {
  rm -rf "${FX}" "${P}/.swarm/events.tsv" "${P}/.swarm/repo-names" "${ROOT}/gh.log" "${P}"/docs/stories/fix-main-*; mkdir -p "${FX}"; : > "${ROOT}/gh.log"
  printf '%s\n' "merge = agent" "$@" > "${P}/.claude/swarm/config"
  echo OPEN > "${FX}/state"; echo "${H1}" > "${FX}/head"; echo null > "${FX}/mergecommit"
  echo '[{"filename":"docs/stories/s.md","status":"modified"}]' > "${FX}/files"; echo 1 > "${FX}/nfiles"; : > "${FX}/diff"
  echo '{"nameWithOwner":"o/r"}' > "${FX}/origin"; echo '[]' > "${FX}/rules"
  echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"
  echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' > "${FX}/repo"
  page "${FX}/${H1}.checks" check_runs "$(run test completed success)"; page "${FX}/${H1}.status" statuses
  # The base's head before the merge, with no check run or status yet: it reads pending, so merge's
  # red-base read lets the merge go on.
  echo 7777777777777777777777777777777777777777 > "${FX}/commit.main"; page "${FX}/7777777777777777777777777777777777777777.checks" check_runs; page "${FX}/7777777777777777777777777777777777777777.status" statuses
  page "${FX}/${M}.checks" check_runs "$(run test completed success)"; page "${FX}/${M}.status" statuses
  echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]' > "${FX}/workflows"; echo '[]' > "${FX}/workflows.${H1}"
  printf 'name: ci\non:\n  pull_request:\n    types: [closed]\n  push:\n    branches: [main]   # main only\n' > "${FX}/wf.ci.yml"
  page "${FX}/${M}.runs" workflow_runs "$(run ci completed success "${M}")"
  item s "status: review" "prs: ${URL}"
}
# merge [VAR=value]... <args> — swarm.sh merge outside herdr unless VARs say otherwise; sets rc,
# output in ${ROOT}/out.
merge() {
  local envs=()
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  rc=0
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 \
    SWARM_MERGE_CI_SECONDS=5 SWARM_RELEASE_WAIT=0 ${envs[@]+"${envs[@]}"} bash "${SWARM}" merge "$@" > "${ROOT}/out" 2>&1) || rc=$?
}
fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

# herdr: its tabs, panes and agents in ${H} ("<tab> <label>", "<pane> <tab>", "<name> <pane> <status>"),
# enough for a note (agent list) and for reconcile's close of a merged story's review agent (pane close).
H="${ROOT}/h"; mkdir -p "${H}"
printf '#!/bin/sh\nH="%s"\n' "${H}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
drop() { awk -v k="$2" -v c="$3" '$c != k' "$H/$1" > "$H/$1.tmp" && mv "$H/$1.tmp" "$H/$1"; }
# list <file> <key>... — the file's lines as herdr's JSON list of that name, a key per field.
list() { f="$1"; shift; awk -v w="${f}" -v k="$*" 'BEGIN { n = split(k, key, " "); printf "{\"result\":{\"%s\":[", w }
  { printf "%s{", (NR > 1 ? "," : ""); for (i = 1; i <= n; i++) printf "%s\"%s\":\"%s\"", (i > 1 ? "," : ""), key[i], $i; printf "}" }
  END { print "]}}" }' "$H/${f}"; }
case "$1 $2" in
  "tab list") list tabs tab_id label ;;
  "pane list") list panes pane_id tab_id ;;
  "agent list") list agents name pane_id agent_status ;;
  "agent rename") awk -v p="$3" -v n="$4" '$2 == p { $1 = n } { print }' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents" ;;
  "pane close") t="$(awk -v p="$3" '$1 == p { print $2 }' "$H/panes")"; [ -n "$t" ] || exit 1
                drop panes "$3" 1; drop agents "$3" 2
                if ! awk -v t="$t" '$2 == t { f = 1 } END { exit !f }' "$H/panes"; then drop tabs "$t" 1; fi ;;
  "tab close") for p in $(awk -v t="$3" '$2 == t { print $1 }' "$H/panes"); do drop agents "$p" 2; done
               drop panes "$3" 2; drop tabs "$3" 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/herdr"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"

INBOX="${P}/.swarm/inbox/conduct-e.md"; U2=https://github.com/o/r/pull/8
FIN="finish: epic e has no agent work left"
mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/e.md"
# lay — the lead in w:lead (tab t0), and in epic e's tab t1 conduct-e (w:c), s's builder (w:b) and its
# idle review agent review-s (w:r), as the project's tab record and agents.tsv name them.
lay() {
  printf 't0 lead\nt1 e\n' > "${H}/tabs"
  printf 'lead w:lead idle\nconduct-e w:c idle\ns w:b idle\nreview-s w:r idle\n' > "${H}/agents"
  printf 'w:lead t0\nw:c t1\nw:b t1\nw:r t1\n' > "${H}/panes"
  rm -f "${P}"/.swarm/state/*; printf 'w:c conduct-e\nw:b s\nw:r review-s\n' > "${P}/.swarm/state/e"
  printf '2026-10-26\treview\treview-s\tclaude\tsonnet\thigh\t-\n' > "${P}/.swarm/agents.tsv"
}
# epic_pr [config line]... — fresh, with no inbox, no report and no other story: s of epic e in review
# with prs: ${URL}, the PR merge lands, and herdr laid out as lay leaves it.
epic_pr() {
  settle; rm -rf "${P}/.swarm/inbox" "${P}/.swarm/conduct-e.report.md" "${ROOT}/proj-wt"; fresh "$@"; rm -f "${P}"/docs/stories/*.md
  item s "status: review" "prs: ${URL}" "epic: e"; lay
}
noted() { grep -qF -- "$1" "${INBOX}" 2>/dev/null; }
# ev <command> <slug> <pane> <outcome> — one events.tsv line, as swarm.sh logs it.
ev() { printf '2026-10-28T00:00:00Z\t%s\t%s\t%s\t%s\n' "$@" >> "${P}/.swarm/events.tsv"; }
finished() { if grep -qxF -- "${FIN}" "${INBOX}" 2>/dev/null; then echo finish; else echo hold; fi; }
# review <args> — swarm.sh review outside herdr (its note still reads herdr's list); sets rc, output in ${ROOT}/out.
review() {
  rc=0
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" review "$@" > "${ROOT}/out" 2>&1) || rc=$?
}
# panes_in — herdr's panes now, as "<agent, else pane>@<tab label>", sorted, space-separated.
panes_in() {
  awk 'FILENAME ~ /tabs$/ { l[$1] = $2; next } FILENAME ~ /agents$/ { n[$2] = $1; next }
       { print (($1 in n) ? n[$1] : $1) "@" l[$2] }' "${H}/tabs" "${H}/agents" "${H}/panes" | sort | paste -sd' ' -
}

# --- The hold: s merges while s2 of e is ready with its PR open, not yet in review. The note goes,
# with no finish: line. s2's PR reads OPEN (reconcile reads a ready story's prs: line).
epic_pr; item s2 "status: ready" "prs: ${U2}" "epic: e"; echo OPEN > "${FX}/state.${U2##*/}"; merge "${URL}"
is "a merge while s2 of e has an open PR not in review: exits 0" 0 "${rc}"
check "a merge while s2 of e has an open PR not in review: the note goes" noted "The PR ${URL} of story s just merged"
is "a merge while s2 of e has an open PR not in review: no finish: line" hold "$(finished)"

# --- The last agent-owned story of e merges, from the lead's pane, with b still on the board, blocked
# on l, a kind: lead story: b is the user's to clear, so the note ends with the finish: line. Its
# reconcile closes review-s, and once the conductor has written its report next collects it.
epic_pr; item l "status: ready" "kind: lead" "epic: e"; item b "status: blocked" "depends_on: [l]" "epic: e"
merge HERDR_ENV=1 HERDR_PANE_ID=w:lead "${URL}"
is "the last merge of e, b blocked on kind: lead l: exits 0" 0 "${rc}"
# The inbox ends each note with a blank line: the note's last line is its last one with text.
is "the last merge of e, b blocked on kind: lead l: the note ends with the finish: line" "${FIN}" "$(sed '/^$/d' "${INBOX}" | tail -1)"
is "the last merge of e: herdr lists no review-<slug> pane of e, the conductor's left" "conduct-e@e lead@lead" "$(panes_in)"
echo report > "${P}/.swarm/conduct-e.report.md"
out="$(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:lead PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next 2>&1 | sed '/^lead l is ready and holds e, exit: /d' | sed -n 1,2p | paste -sd'|' -)" || true
# The report is a front line first, which no close collected, then the collect step. l's own front
# line, which names e, comes between them and is left out here.
is "the last merge of e, with the report written: next names its report, then collects conduct-e" \
  "idle: conductor conduct-e has reported ($(date -u -r "${P}/.swarm/conduct-e.report.md" +%Y-%m-%dT%H:%M:%SZ)), exit: read $(cd "${P}" && pwd -P)/.swarm/conduct-e.report.md and relay it, then swarm.sh close conduct-e|collect conduct-e" "${out}"

# --- fix-main-abc1234, which conduct-e started, merges: conduct-e hears that it merged, with no ready
# list (the stories it made ready are the backlog's), and the finish: line, e having no work left.
epic_pr; rm "${S}"; item fix-main-abc1234 "status: review" "kind: code" "prs: ${URL}"; ev story fix-main-abc1234 w:c ok
merge "${URL}"
is "a fix-main story conduct-e started merges: exits 0" 0 "${rc}"
check "a fix-main story conduct-e started merges: conduct-e hears it merged" noted "The PR ${URL} of story fix-main-abc1234, the fix-main story you started, just merged."
check "a fix-main story conduct-e started merges: conduct-e's note has no ready list" bash -c "! grep -q 'ready now' '${INBOX}'"
is "a fix-main story conduct-e started merges: the finish: line" finish "$(finished)"

# --- merge = human: the review agent hands s2 over with swarm.sh review. While s3 is still ready the
# handover note has no finish: line; once s3 is handed over too, every agent-owned story of e is in
# review, and its note ends with it.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item s3 "status: ready" "prs: https://github.com/o/r/pull/9" "epic: e"
review s2 "${U2}"
is "merge = human, s2 handed over while s3 is still ready: exits 0" 0 "${rc}"
check "merge = human, s2 handed over while s3 is still ready: the handover note goes" noted "Story s2 is in review: its PR ${U2} now waits to be merged."
is "merge = human, s2 handed over while s3 is still ready: no finish: line" hold "$(finished)"
settle; rm -rf "${P}/.swarm/inbox"; review s3 https://github.com/o/r/pull/9
is "merge = human, s3 handed over, every story of e in review: exits 0" 0 "${rc}"
is "merge = human, s3 handed over, every story of e in review: the finish: line" finish "$(finished)"
# The same handover, s2's, with other work of e left: s3 blocked on x, a story of e an agent builds,
# holds it; so does a fix-main story the conductor started (its worktree is there), until its PR merges,
# in review under merge = human too.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item x "status: ready" "kind: code" "epic: e"
item s3 "status: blocked" "depends_on: [x]" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s3 waits on x, an agent's story of e: no finish: line" hold "$(finished)"
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item fix-main-abc1234 "status: review" "kind: code" "prs: https://github.com/o/r/pull/11"
mkdir -p "${ROOT}/proj-wt/fix-main-abc1234"; ev story fix-main-abc1234 w:c ok; review s2 "${U2}"
is "merge = human, s2 handed over while a fix-main story conduct-e started is in review: no finish: line" hold "$(finished)"
# s3 blocked by hand (no depends_on) is the lead's to ready, as is one blocked on a kind: lead story:
# it holds nothing up.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item s3 "status: blocked" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s3 is blocked by hand: the finish: line" finish "$(finished)"
# s4 waits on s3, an agent's story that waits on l, a kind: lead story: neither can move until the lead
# acts, so neither holds anything up.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item l "status: ready" "kind: lead" "epic: e"
item s3 "status: blocked" "depends_on: [l]" "epic: e"; item s4 "status: blocked" "depends_on: [s3]" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s4 waits on s3, which waits on kind: lead l: the finish: line" finish "$(finished)"
# A fix-main story another conductor started (conduct-f, in w:f) is that conductor's, not e's; and the
# fix-main story's own handover note goes to the conductor that started it, not the backlog's.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item fix-main-abc1234 "status: ready" "kind: code" "prs: https://github.com/o/r/pull/11"
mkdir -p "${ROOT}/proj-wt/fix-main-abc1234"; echo 'w:f conduct-f' >> "${P}/.swarm/state/e"; ev story fix-main-abc1234 w:f ok; review s2 "${U2}"
is "merge = human, s2 handed over while a fix-main story conduct-f started is open: the finish: line" finish "$(finished)"
settle; rm -rf "${P}/.swarm/inbox"; lay; ev story fix-main-abc1234 w:c ok
review fix-main-abc1234 https://github.com/o/r/pull/11
check "merge = human, the fix-main story conduct-e started is handed over: the note goes to conduct-e" noted "Story fix-main-abc1234 is in review"
# A depends_on cycle no merge can break, and a story reconcile reopened after its PR closed unmerged,
# are the lead's.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"
item s3 "status: blocked" "depends_on: [s4]" "epic: e"; item s4 "status: blocked" "depends_on: [s3]" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s3 and s4 wait on each other: the finish: line" finish "$(finished)"
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item s3 "status: ready" "epic: e"; ev reconcile s3 - "ok (reopened)"
review s2 "${U2}"
is "merge = human, s2 handed over while s3 was reopened after its PR closed unmerged: the finish: line" finish "$(finished)"
# A story blocked only on a reopened story (s3 reopened, s4 depends_on s3) waits on the lead too; one
# blocked on a plain ready story (s3 not reopened) still holds the finish: line.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item s3 "status: ready" "epic: e"; ev reconcile s3 - "ok (reopened)"
item s4 "status: blocked" "depends_on: [s3]" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s4 waits on s3, which was reopened: the finish: line" finish "$(finished)"
# s3 sits in another epic here, so only s4 can hold e: the case fails if lead_held skipped any ready dependency.
printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/other.md"
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"; item s3 "status: ready" "epic: other"
item s4 "status: blocked" "depends_on: [s3]" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s4 waits on s3 (another epic's), a plain ready story: no finish: line" hold "$(finished)"
rm -f "${P}/docs/epics/other.md"
# A story a close kept with one PR waits for its review agent; one with several PRs is the lead's.
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"
item s3 "status: review" "kept: 2026-10-28 stalled" "prs: https://github.com/o/r/pull/9" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s3 is kept with one PR: no finish: line" hold "$(finished)"
epic_pr "merge = human"; item s2 "status: ready" "prs: ${U2}" "epic: e"
item s3 "status: review" "kept: 2026-10-28 stalled" "prs: https://github.com/o/r/pull/9 https://github.com/o/r/pull/10" "epic: e"; review s2 "${U2}"
is "merge = human, s2 handed over while s3 is kept with two PRs: the finish: line" finish "$(finished)"
# Under merge = agent, a story in review that no close kept is its review agent's to merge with one PR;
# with several PRs it is the lead's all the same, kept or not. s3's PRs stay open (state.<n>), so the
# merge's reconcile leaves s3 in review.
epic_pr; item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e"; echo OPEN > "${FX}/state.9"; merge "${URL}"
is "merge = agent, s merges while s3 is in review, not kept, with one PR: no finish: line" hold "$(finished)"
epic_pr; item s3 "status: review" "prs: https://github.com/o/r/pull/9 https://github.com/o/r/pull/10" "epic: e"
echo OPEN > "${FX}/state.9"; echo OPEN > "${FX}/state.10"; merge "${URL}"
is "merge = agent, s merges while s3 is in review, not kept, with two PRs: exits 0" 0 "${rc}"
is "merge = agent, s merges while s3 is in review, not kept, with two PRs: the note ends with the finish: line" "${FIN}" "$(sed '/^$/d' "${INBOX}" | tail -1)"
# merge = human under an HLD that grants merge: s3 in review is its review agent's to merge, until
# swarm.sh merge holds it (here for a protected path), when it waits on the user. s2 costs money, so
# once in review it is the user's under the grant too; epic_pr's s, in review at no cost, is gone.
epic_pr "merge = human"; rm "${S}"; mkdir -p "${P}/docs/hld"; printf -- '---\nstatus: agreed\ngrants: [merge]\n---\n' > "${P}/docs/hld/h.md"
printf -- '---\nstatus: active\nhld: h\n---\n' > "${P}/docs/epics/e.md"
item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"; item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e"
ev review s3 w:r "ok (https://github.com/o/r/pull/9)"; review s2 "${U2}"
is "a merge grant, s2 handed over while s3 is in review for its review agent to merge: no finish: line" hold "$(finished)"
settle; rm -rf "${P}/.swarm/inbox"; ev merge s3 w:r "held: s3 changes hooks/x, which only the user merges"; item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"
review s2 "${U2}"
is "a merge grant, s2 handed over once swarm.sh merge held s3 for the user: the finish: line" finish "$(finished)"
rm -rf "${P}/docs/hld"; printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/e.md"
# A story with no epic is the backlog's: its handover note names the backlog in the finish: line.
epic_pr "merge = human"; BL="$(cd "${P}" && env -u SWARM_PROJECT bash "${SWARM}" _conductor backlog)"
echo "${BL} w:k idle" >> "${H}/agents"; echo "w:k t1" >> "${H}/panes"; echo "w:k ${BL}" >> "${P}/.swarm/state/e"
item s2 "status: ready" "prs: ${U2}"; review s2 "${U2}"
check "merge = human, the backlog's last story handed over: the finish: line names the backlog" \
  grep -qxF "finish: the backlog has no agent work left" "${P}/.swarm/inbox/${BL}.md"

# --- merge = agent: s2, which costs money, is handed to the user with swarm.sh review. s3 in review is
# its review agent's to merge next, so still agent work; once s3 costs money too, only the user merges
# it, and it holds nothing up. s, epic_pr's, is gone: in review at no cost it would count too.
epic_pr; rm "${S}"; item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"; item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e"
review s2 "${U2}"
is "merge = agent, s2 handed over while s3 is in review for its review agent to merge: exits 0" 0 "${rc}"
is "merge = agent, s2 handed over while s3 is in review for its review agent to merge: no finish: line" hold "$(finished)"
epic_pr; rm "${S}"; item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"
item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e" "costs: money"; review s2 "${U2}"
is "merge = agent, s2 handed over while s3 in review costs money, so waits on the user: the finish: line" finish "$(finished)"
# s3's merge was left unconfirmed after its last review: it waits on the user. One that merged the base
# in (base-merged) is still merging: its review agent waits on the new head's CI.
epic_pr; rm "${S}"; item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"; item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e"
ev review s3 w:r "ok (https://github.com/o/r/pull/9)"; ev merge s3 w:r "unconfirmed (OPEN): it does not read as merged; check it by hand"; review s2 "${U2}"
is "merge = agent, s2 handed over after swarm.sh merge left s3 unconfirmed: the finish: line" finish "$(finished)"
epic_pr; rm "${S}"; item s2 "status: ready" "prs: ${U2}" "epic: e" "costs: money"; item s3 "status: review" "prs: https://github.com/o/r/pull/9" "epic: e"
ev review s3 w:r "ok (https://github.com/o/r/pull/9)"; ev merge s3 w:r "base-merged 2222222222222222222222222222222222222222 from 1111111111111111111111111111111111111111"; review s2 "${U2}"
is "merge = agent, s2 handed over while s3's merge waits on CI after base-merged: no finish: line" hold "$(finished)"

echo
if [[ ${fails} -eq 0 ]]; then echo "all epic-finish tests passed"; else echo "${fails} epic-finish test(s) failed"; exit 1; fi
