# shellcheck shell=bash
# diff_fixtures_lead_prs.sh — tests/speed_run.sh's fixtures for the lines wait --lead prints about PRs, merges,
# bases and plans (bin/lib/lifecycle.sh's lead_queue and its heads pass): merge: (plain, held for a protected
# path, for files it could not read and for dropped base lines, costs money), kept:, conflict:, unmerged:,
# main-red:, stopped:, planned:, plan-missing: and plan-stalled:, and the heads pass behind them (lead_heads,
# open_story_prs, lead_bases). Each fixture is a project whose origin is o/r, with gh, herdr and ps stubs; it
# runs `swarm.sh wait --lead` once (a few cases twice, or one run of several polls) through lp_poll_script's
# poll.sh, which prints each run's lines, its exit status and stderr, then .swarm/lead/seen. So the gh calls a
# pass makes, in their order, the lines it prints and the files it leaves under .swarm/ are compared between
# two trees. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2119,SC2120 # a helper's optional argument that no fixture passes now
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LP_H, LP_H2: two PR heads. LP_MAIN: the base main's head. LP_URL, LP_URL2: two PRs of o/r.
LP_H=1111111111111111111111111111111111111111
LP_H2=2222222222222222222222222222222222222222
LP_MAIN=3333333333333333333333333333333333333333
LP_URL=https://github.com/o/r/pull/7
LP_URL2=https://github.com/o/r/pull/8
# LP_OPENED: when every open PR was opened, long before any queue_minutes.
LP_OPENED=2026-11-01T00:00:00Z
# LP_EPOCH: a fixed epoch second for the records a fixture seeds, long past.
LP_EPOCH=1790000000

# lp_project [config line]... — a project whose origin is o/r, with those config lines (merge = human
# when none), an empty seen file (so the run's first read prints every line, not only the alerts), an
# empty events.tsv, conductor conduct-e live in pane w:c, main's head LP_MAIN with its one check green,
# and the command: one `wait --lead 0` run. A fixture then adds stories (lp_item,
# lp_review) and PRs (lp_pr). The tree's binary is built here, where a git checkout builds it, so the
# poll's own reads do not spend their deadline on the build.
lp_project() {
  P="${ROOT}/proj"; FXD="${ROOT}/fx"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/state" "${P}/.swarm/lead" \
    "${P}/.swarm/reviews" "${ROOT}/claude-config/projects" "${ROOT}/bin" "${FXD}"
  git -C "${P}" init -q
  git -C "${P}" remote add origin https://github.com/o/r.git
  if [[ $# -gt 0 ]]; then printf '%s\n' "$@" > "${P}/.claude/swarm/config"; else echo "merge = human" > "${P}/.claude/swarm/config"; fi
  : > "${P}/.swarm/lead/seen"; : > "${P}/.swarm/events.tsv"
  printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"
  echo main > "${FXD}/default"; echo "${LP_MAIN}" > "${FXD}/base.main"
  lp_checks success
  echo '[]' > "${FXD}/prs.json"
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/claude"
  lp_ps_stub
  chmod +x "${ROOT}/bin/claude"
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  lp_gh_stub; lp_herdr_stub; lp_poll_script
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-stub"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" HERDR_ENV=1 HERDR_PANE_ID=w:lead "PATH=${ROOT}/bin:${PATH}")
  FX_CMD=(bash "${ROOT}/poll.sh" "${TREE}/bin/swarm.sh" 0)
  FX_CALLS=("herdr agent list" "gh repo view")
}

# lp_poll_script — write ${ROOT}/poll.sh <swarm.sh> <ms>...: one `<swarm.sh> wait --lead <ms>` run per <ms>,
# in the cwd, each run's stdout and then `exit <status>`, its stderr as it is, then `seen:` and the seen file
# the last run left. Before it ends it rewrites in place what differs between two runs: each epoch second
# the runs wrote (ten digits, no earlier than poll.sh's start) in the columns of .swarm/lead/held, bases, fixes
# and pr-heads that hold one becomes <epoch>, and so does the first idle poll of idle-builders,
# and events-at's inode <inode>. It exits as the last run did.
lp_poll_script() {
  cat > "${ROOT}/poll.sh" <<'POLL'
#!/usr/bin/env bash
sw="$1"; shift; rc=0; n=0; since="$(date +%s)"
for ms in "$@"; do
  n=$((n + 1))
  [[ ${n} -eq 1 || ! -f ../between.sh ]] || bash ../between.sh
  rc=0; bash "${sw}" wait --lead "${ms}" || rc=$?
  echo "exit ${rc}"
done
L=.swarm/lead
# mask <file> <column>... — each named column (from 1) of <file> that is an epoch second from these runs becomes
# <epoch>. One the fixture seeded, earlier, stays as it is, so a line that must stand as first read is compared.
mask() { local f="$1"; shift; [[ ! -f "${f}" ]] || C="$*" S="${since}" perl -i -lane 'for my $c (split / /, $ENV{C}) { $F[$c - 1] = "<epoch>" if defined $F[$c - 1] && $F[$c - 1] =~ /^\d{10}$/ && $F[$c - 1] >= $ENV{S} } print "@F"' "${f}"; }
mask "${L}/held" 3; mask "${L}/bases" 5; mask "${L}/fixes" 4 7; mask "${L}/pr-heads" 3 4
mask "${L}/idle-builders" 3
[[ ! -f "${L}/events-at" ]] || perl -pi -e 's/^(\d+) \d+$/$1 <inode>/' "${L}/events-at"
echo "seen:"; cat "${L}/seen" 2>/dev/null || true
exit "${rc}"
POLL
}

# lp_gh_stub — the gh stub, answering from ${FXD}:
#   repo view          o/r, or a failure while repo.fail exists
#   pr list            prs.json; a failure on call <n> (from 1, over every run) while list.fail has a line <n>;
#                      from call list.later on, prs.later in place of prs.json. The first call appends
#                      `merge <slug> - ok` to events.tsv when list.event holds <slug>.
#   pr view <n>        head.<n>, else head; state.<n>, else OPEN; base main; one file changed; run through
#                      the call's --jq filter; a failure while view.fail exists
#   check-runs <sha>   <sha>.checks, else checks; a failure while <sha>.fail exists (ci_gate's read fails)
#   reviewThreads      a PR's review threads: none open, at its head as prs.json gives it, else as pr view does
#   default_branch     default, or a failure with none
#   commits/<base>     base.<base>, the base's head
#   the rest of ci_gate's reads: no merge ref yet, no workflow file, none disabled, no run, no rules and no
#   classic protection, a commit and a compare that change bin/x
lp_gh_stub() {
  printf '#!/bin/sh\nFX=%s; EV=%s\n' "${FXD}" "${P}/.swarm/events.tsv" > "${ROOT}/gh-stub"
  cat >> "${ROOT}/gh-stub" <<'STUB'
for a in "$@"; do path="${a}"; done
case "$1 $2" in
  "repo view") [ ! -e "${FX}/repo.fail" ] || exit 1; echo o/r ;;
  "pr list") n=$(( $(cat "${FX}/list.n" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${FX}/list.n"
             if [ -s "${FX}/list.event" ]; then
               printf '2026-12-01T00:00:00Z\tmerge\t%s\t-\tok\n' "$(cat "${FX}/list.event")" >> "${EV}"; : > "${FX}/list.event"
             fi
             ! grep -qx "${n}" "${FX}/list.fail" 2>/dev/null || { echo "gh: HTTP 502" >&2; exit 1; }
             [ ! -e "${FX}/prs.later" ] || [ "${n}" -lt "$(cat "${FX}/list.later")" ] || mv "${FX}/prs.later" "${FX}/prs.json"
             cat "${FX}/prs.json" ;;
  "pr view") [ ! -e "${FX}/view.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             h="$(cat "${FX}/head.$3" 2>/dev/null || cat "${FX}/head")"; st="$(cat "${FX}/state.$3" 2>/dev/null || echo OPEN)"
             q=""; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
             printf '{"headRefOid":"%s","state":"%s","baseRefName":"main","changedFiles":1}\n' "${h}" "${st}" | jq -r "${q:-.}" ;;
  api*) case "$*" in
          *reviewThreads*) n=""; for a in "$@"; do case "${a}" in number=*) n="${a#number=}" ;; esac; done
                           h="$(jq -r --arg u "/pull/${n}" '[.[] | select(.url | endswith($u)) | .headRefOid][0] // empty' "${FX}/prs.json" 2>/dev/null)"
                           [ -n "${h}" ] || h="$(cat "${FX}/head.${n}" 2>/dev/null || cat "${FX}/head")"
                           printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' "${h}" ;;
          *check-runs*) sha="${path#*/commits/}"; sha="${sha%%/*}"
                        [ ! -e "${FX}/${sha}.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
                        cat "${FX}/${sha}.checks" 2>/dev/null || cat "${FX}/checks" ;;
          */status*) echo '{"total_count":0,"statuses":[]}' ;;
          *"--jq .default_branch"*) cat "${FX}/default" 2>/dev/null || { echo "gh: HTTP 502" >&2; exit 1; } ;;
          *"--jq .sha "*/commits/*) b="${path#*/commits/}"; cat "${FX}/base.${b}" ;;
          */commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
          *"contents/.github/workflows?ref="*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
          *"actions/workflows?"*) echo '{"total_count":0,"workflows":[]}' ;;
          */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
          */compare/main...*) echo '{"files":[{"filename":"bin/x","status":"modified"}]}' ;;
          */compare/*) echo '{"behind_by":0}' ;;
          */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
          */rules/branches/*) echo "stub: no rules" >&2; exit 1 ;;
          */protection) echo 'Branch not protected (HTTP 404)' >&2; exit 1 ;;
          *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
        esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/gh-stub"
  echo "${LP_H}" > "${FXD}/head"
}

# lp_herdr_stub — the herdr stub: the agents ${FXD}/agents lists (conduct-e working in w:c when it is
# missing), and an empty result for anything else.
lp_herdr_stub() {
  printf '#!/bin/sh\nFX=%s\n' "${FXD}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# lp_ps_stub — ps on PATH: a read of every process (-A) prints ${FXD}/ps alone (nothing when it is missing),
# never the machine's own, where another test's swarm.sh merge may run; it fails while ${FXD}/ps.fail
# exists. Any other read is the real ps's.
lp_ps_stub() {
  printf '#!/bin/sh\nFX=%s; PS=%s\n' "${FXD}" "$(command -v ps)" > "${ROOT}/bin/ps"
  cat >> "${ROOT}/bin/ps" <<'STUB'
case " $* " in
  *" -A "*) [ ! -e "${FX}/ps.fail" ] || exit 1; cat "${FX}/ps" 2>/dev/null; exit 0 ;;
  *) exec "${PS}" "$@" ;;
esac
STUB
  chmod +x "${ROOT}/bin/ps"
}

# lp_checks <conclusion> [sha] — the one check run of every head (or of <sha>), completed with <conclusion>.
lp_checks() {
  printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"%s","html_url":"u"}]}\n' "$1" \
    > "${FXD}/${2:+$2.}checks"
}

# lp_item <slug> <front-matter line>... — a story file.
lp_item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; }
# lp_review <slug> <PR URL>... [front-matter line]... — a code story in review with those PRs.
lp_review() {
  local s="$1" prs=""; shift
  while [[ $# -gt 0 && "$1" == https://* ]]; do prs+="${prs:+ }$1"; shift; done
  lp_item "${s}" "kind: code" "status: review" "prs: ${prs}" "$@"
}
# lp_pr <slug> <PR URL> <head> <mergeable> — one more open story PR in prs.json, opened at LP_OPENED, its
# one check run green.
lp_pr() {
  printf '{"url":"%s","headRefName":"story/%s","headRefOid":"%s","mergeable":"%s","createdAt":"%s","isCrossRepository":false,"statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]}\n' \
    "$2" "$1" "$3" "$4" "${LP_OPENED}" >> "${FXD}/prs.rows"
  { printf '['; paste -sd, - < "${FXD}/prs.rows"; printf ']\n'; } > "${FXD}/prs.json"
}
# lp_conflicted <slug> <head>... — pr-heads records for each <slug> <head> pair, the head and its conflict
# first seen at LP_EPOCH: a conflict an earlier run's heads pass read, so the first pass that reads the PR
# CONFLICTING prints its conflict: line.
lp_conflicted() { while [[ $# -ge 2 ]]; do echo "$1 $2 ${LP_EPOCH} ${LP_EPOCH}"; shift 2; done > "${P}/.swarm/lead/pr-heads"; }


# --- conflict: and unmerged: lines, from the heads pass's read of the open story PRs (open_story_prs, _pr-lines).

# The speed case: one open PR in review that conflicts, a conflict an earlier run read, so one poll prints its
# merge: line and its conflict: line.
fx_lead_prs_poll() {
  lp_project
  lp_review lp-p "${LP_URL}"
  lp_pr lp-p "${LP_URL}" "${LP_H}" CONFLICTING; lp_conflicted lp-p "${LP_H}"
  FX_CALLS+=("gh pr view 7" "gh pr list -R o/r")
}


# --- stopped: lines (_stop-lines), and the plan lines (_plan-lines).

# lp_agents <name> <status> <pane>... — herdr lists conduct-e and these agents.
lp_agents() {
  local a='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'
  while [[ $# -ge 3 ]]; do a+=",{\"name\":\"$1\",\"agent_status\":\"$2\",\"pane_id\":\"$3\"}"; shift 3; done
  printf '{"result":{"agents":[%s]}}\n' "${a}" > "${FXD}/agents"
}
