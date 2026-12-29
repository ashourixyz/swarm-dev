# shellcheck shell=bash
# diff_fixtures_lead_prs.sh — tests/diff_run.sh's fixtures for the lines wait --lead prints about PRs, merges,
# bases and plans (bin/lib/lifecycle.sh's lead_queue and its heads pass): merge: (plain, held for a protected
# path, for files it could not read and for dropped base lines, costs money), kept:, conflict:, unmerged:,
# main-red:, stopped:, planned:, plan-missing: and plan-stalled:, and the heads pass behind them (lead_heads,
# open_story_prs, lead_bases). Each fixture is a project whose origin is o/r, with gh, herdr and ps stubs; it
# runs `swarm.sh wait --lead` once (a few cases twice, or one run of several polls) through lp_poll_script's
# poll.sh, which prints each run's lines, its exit status and stderr, then .swarm/lead/seen. So the gh calls a
# pass makes, in their order, the lines it prints and the files it leaves under .swarm/ are compared between
# two trees. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# and the command: one `wait --lead 0` run (lp_runs sets others). A fixture then adds stories (lp_item,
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

# lp_runs <ms>... — run wait --lead once per <ms>, its timeout, with ${ROOT}/between.sh (when there is one)
# run between two runs, as the fixture's change to gh's answers.
lp_runs() { FX_CMD=(bash "${ROOT}/poll.sh" "${TREE}/bin/swarm.sh" "$@"); }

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

# lp_check_runs <sha> — ci_gate's read of <sha>'s check runs, as an FX_CALLS entry: calls:fg logs its ? as \?,
# and diff_run.sh hands the entry to awk -v, which reads \\ as one backslash.
lp_check_runs() { printf 'gh api --paginate repos/o/r/commits/%s/check-runs\\\\?per_page=100' "$1"; }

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
# lp_reviewed <slug> <head> [finding] — a review file for <slug> passed on <head>, an hour old, with [finding]
# listed under its findings (none when there is none).
lp_reviewed() {
  printf 'head: %s\n\n## Findings\n\n%s\n' "$2" "${3:-none}" > "${P}/.swarm/reviews/$1.md"
  perl -e 'my $t = time - 3600; utime $t, $t, @ARGV' "${P}/.swarm/reviews/$1.md"
}
# lp_conflicted <slug> <head>... — pr-heads records for each <slug> <head> pair, the head and its conflict
# first seen at LP_EPOCH: a conflict an earlier run's heads pass read, so the first pass that reads the PR
# CONFLICTING prints its conflict: line.
lp_conflicted() { while [[ $# -ge 2 ]]; do echo "$1 $2 ${LP_EPOCH} ${LP_EPOCH}"; shift 2; done > "${P}/.swarm/lead/pr-heads"; }
# lp_seen <line>... — what the run before saw: the seen file holds these lines.
lp_seen() { printf '%s\n' "$@" > "${P}/.swarm/lead/seen"; }

# lp_protected <slug> <entry>... — the story's board-state protected: line, its entries `<PR URL> <what>`, each
# held at LP_H at LP_EPOCH, as swarm.sh merge records a hold.
lp_protected() {
  local s="$1" e out=""; shift
  for e in "$@"; do out+="${out:+ | }${e%% *} ${LP_H} ${LP_EPOCH} ${e#* }"; done
  mkdir -p "${P}/.swarm/board-state/stories"; echo "protected: ${out}" > "${P}/.swarm/board-state/stories/${s}"
}
# lp_epic <slug> <status> [front-matter line]... — an epic file.
lp_epic() { { echo ---; echo "status: $2"; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $1"; } > "${P}/docs/epics/$1.md"; }
# lp_between <line>... — the change between a fixture's runs: ${ROOT}/between.sh, run in the project.
lp_between() { printf '%s\n' "$@" > "${ROOT}/between.sh"; }
# lp_old <minutes> <file>... — set each file's mtime that many minutes back.
lp_old() { local m="$1"; shift; perl -e 'my $t = time - 60 * shift; utime $t, $t, @ARGV' "${m}" "$@"; }
# lp_red <sha> <base> — a main-red of o/r <base> at <sha> in events.tsv, on its check test.
lp_red() { printf '2026-12-01T00:00:00Z\tmain-red\t%s\t-\to/r %s test\n' "$1" "$2" >> "${P}/.swarm/events.tsv"; }

# --- merge: lines, from the heads pass's read of each review item's heads (lead_heads, heads_green).

# A story in review whose PR head reads green: its merge: line.
fx_lead_prs_merge() {
  lp_project
  lp_review lp-m "${LP_URL}"
  FX_CALLS+=("gh pr view 7")
}
# Two PRs held for two protected paths: one merge: line naming both paths, with the user's exit.
fx_lead_prs_held_paths() {
  lp_project
  lp_review lp-hp "${LP_URL}" "${LP_URL2}"
  lp_protected lp-hp "${LP_URL} hooks/a.sh" "${LP_URL2} hooks/b.sh"
  FX_CALLS+=("gh pr view 7" "gh pr view 8")
}
# A PR held as its files could not be read: the line names why.
fx_lead_prs_held_unreadable() {
  lp_project
  lp_review lp-hu "${LP_URL}"
  lp_protected lp-hu "${LP_URL} unreadable: gh failed"
  FX_CALLS+=("gh pr view 7")
}
# Two PRs held for dropped base lines, one checked and one not: both whys, and both exits joined.
fx_lead_prs_held_dropped() {
  lp_project
  lp_review lp-hd "${LP_URL}" "${LP_URL2}"
  lp_protected lp-hd "${LP_URL} dropped base lines: 2, first bin/x: echo" "${LP_URL2} dropped base lines unchecked: no merge base"
  FX_CALLS+=("gh pr view 7" "gh pr view 8")
}
# A costs: money story and its epic, both in review on the same PR: the PR is reported once, on the story's
# merge: line, and the epic's row goes.
fx_lead_prs_money() {
  lp_project
  lp_epic e review "prs: ${LP_URL}"
  lp_review lp-cm "${LP_URL}" "costs: money" "epic: e"
  FX_CALLS+=("gh pr view 7")
}
# A kept story (a close kept its PR, not reviewed): its kept: line, and no heads read for it.
fx_lead_prs_kept() {
  lp_project
  lp_review lp-k "${LP_URL}" "kept: 2026-12-01"
}
# A head the cache holds green, on a line the lead has not seen: its CI is read again before the merge: line
# wakes the lead, so ci_gate runs on a head the cache already passed.
fx_lead_prs_cached() {
  lp_project
  lp_review lp-gc "${LP_URL}"
  echo "${LP_URL} ${LP_H}" > "${P}/.swarm/lead/green"
  FX_CALLS+=("gh pr view 7" "$(lp_check_runs "${LP_H}")")
}
# A second run whose gh pr view of the head fails: the head is unread, and the merge: line the first run
# printed stands in seen, with nothing printed again.
fx_lead_prs_view_fails() {
  lp_project
  lp_review lp-vf "${LP_URL}"
  lp_between "touch ${FXD}/view.fail"
  lp_runs 0 0
  FX_CALLS+=("gh pr view 7")
}
# A second run on a new head whose ci_gate read fails (exit 3): unread, and the merge: line stands.
fx_lead_prs_gate_fails() {
  lp_project
  lp_review lp-gf "${LP_URL}"
  lp_between "echo ${LP_H2} > ${FXD}/head" "touch ${FXD}/${LP_H2}.fail"
  lp_runs 0 0
  FX_CALLS+=("gh pr view 7" "$(lp_check_runs "${LP_H2}")")
}
# Two stories in review, one with a merge line in events.tsv that says it merged: its merge: line is dropped,
# and the other's printed.
fx_lead_prs_merged() {
  lp_project
  lp_review lp-md "${LP_URL}"; lp_review lp-mk "${LP_URL2}"
  printf '2026-12-01T00:00:00Z\tmerge\tlp-md\t-\tok\n' >> "${P}/.swarm/events.tsv"
  FX_CALLS+=("gh pr view 7" "gh pr view 8")
}

# --- conflict: and unmerged: lines, from the heads pass's read of the open story PRs (open_story_prs, _pr-lines).

# A building story's PR that conflicts with its base, a conflict an earlier run read: its conflict: line.
fx_lead_prs_conflict() {
  lp_project
  lp_item lp-c "kind: code" "status: ready"
  lp_pr lp-c "${LP_URL}" "${LP_H}" CONFLICTING; lp_conflicted lp-c "${LP_H}"
  FX_CALLS+=("gh pr list -R o/r")
}
# Two reviewed, green, mergeable PRs under merge = agent, left unmerged past queue_minutes: one review passed
# with none, whose exit is the merge, and one with a finding listed, whose exit triages it first.
fx_lead_prs_unmerged() {
  lp_project "merge = agent"
  lp_review lp-u1 "${LP_URL}"; lp_reviewed lp-u1 "${LP_H}"
  lp_review lp-u2 "${LP_URL2}"; lp_reviewed lp-u2 "${LP_H2}" "- the loop leaks a file"
  lp_pr lp-u1 "${LP_URL}" "${LP_H}" MERGEABLE; lp_pr lp-u2 "${LP_URL2}" "${LP_H2}" MERGEABLE
  FX_CALLS+=("gh pr list -R o/r")
}
# A second run that reads the conflicting PR's mergeable UNKNOWN: the conflict: line the first run printed
# (a conflict an earlier run read) stands.
fx_lead_prs_unknown() {
  lp_project
  lp_item lp-un "kind: code" "status: ready"
  lp_pr lp-un "${LP_URL}" "${LP_H}" CONFLICTING; lp_conflicted lp-un "${LP_H}"
  lp_between "perl -pi -e 's/CONFLICTING/UNKNOWN/' ${FXD}/prs.json"
  lp_runs 0 0
  FX_CALLS+=("gh pr list -R o/r")
}
# A second run whose ps read fails: a running merge of the PR cannot be ruled out, so the unmerged: line
# stands and none is added.
fx_lead_prs_ps_fails() {
  lp_project "merge = agent"
  lp_review lp-pf "${LP_URL}"; lp_reviewed lp-pf "${LP_H}"
  lp_pr lp-pf "${LP_URL}" "${LP_H}" MERGEABLE
  lp_between "touch ${FXD}/ps.fail"
  lp_runs 0 0
  FX_CALLS+=("gh pr list -R o/r")
}
# A second run, a poll a second, whose open-PR read fails on three heads passes in a row: the conflict: line
# the first run printed stands, the third failure warns on stderr, and the fourth pass, which reads, wakes
# the lead with a second PR's conflict: line. An earlier run read both conflicts, and the first run reads the
# second PR's mergeable UNKNOWN, which keeps its pr-heads record.
fx_lead_prs_list_fails() {
  lp_project
  lp_item lp-l "kind: code" "status: ready"; lp_item lp-l2 "kind: code" "status: ready"
  lp_pr lp-l "${LP_URL}" "${LP_H}" CONFLICTING; lp_pr lp-l2 "${LP_URL2}" "${LP_H2}" CONFLICTING
  lp_conflicted lp-l "${LP_H}" lp-l2 "${LP_H2}"
  cp "${FXD}/prs.json" "${FXD}/prs.later"; perl -pi -e 's/^(.*)CONFLICTING/$1UNKNOWN/' "${FXD}/prs.json"
  printf '2\n3\n4\n' > "${FXD}/list.fail"; echo 5 > "${FXD}/list.later"
  lp_runs 0 60000
  FX_ENV+=(SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1)
  FX_CALLS+=("gh pr list -R o/r")
}
# A merge line in events.tsv, which the first heads pass's open-PR read logs, forces a heads pass on the next
# poll, long before SWARM_LEAD_HEADS_EVERY: that pass reads a conflicting PR, a conflict an earlier run read,
# and wakes the lead. The first pass reads its mergeable UNKNOWN, which prints nothing and keeps its pr-heads
# record.
fx_lead_prs_merge_event() {
  lp_project
  lp_item lp-me "kind: code" "status: ready"
  lp_pr lp-me "${LP_URL}" "${LP_H}" CONFLICTING; lp_conflicted lp-me "${LP_H}"
  cp "${FXD}/prs.json" "${FXD}/prs.later"; perl -pi -e 's/CONFLICTING/UNKNOWN/' "${FXD}/prs.json"; echo 2 > "${FXD}/list.later"
  echo lp-gone > "${FXD}/list.event"
  lp_runs 60000
  FX_ENV+=(SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=3600)
  FX_CALLS+=("gh pr list -R o/r")
}
# The speed case: one open PR in review that conflicts, a conflict an earlier run read, so one poll prints its
# merge: line and its conflict: line.
fx_lead_prs_poll() {
  lp_project
  lp_review lp-p "${LP_URL}"
  lp_pr lp-p "${LP_URL}" "${LP_H}" CONFLICTING; lp_conflicted lp-p "${LP_H}"
  FX_CALLS+=("gh pr view 7" "gh pr list -R o/r")
}

# --- main-red: lines, from events.tsv and the heads pass's read of each base (lead_bases, _main-red-lines).

# The project's base cannot be told (its default branch read fails), so the two red lines the last pass wrote
# for o/r stand: one whose fix-main run is due while a swarm.sh merge of an o/r PR runs (no run starts), and
# one whose every run failed.
fx_lead_prs_base_untold() {
  local a=aaaaaaa000000000000000000000000000000000 b=bbbbbbb000000000000000000000000000000000
  lp_project
  rm -f "${FXD}/default"
  printf 'o/r rel-a %s red %s test\no/r rel-b %s red %s test\n' "${a}" "${LP_EPOCH}" "${b}" "${LP_EPOCH}" > "${P}/.swarm/lead/bases"
  printf 'o/r rel-a %s %s 1 - 0 wait\no/r rel-b %s %s 2 - 0 failed\n' "${a}" "${LP_EPOCH}" "${b}" "${LP_EPOCH}" > "${P}/.swarm/lead/fixes"
  echo "1 bash swarm.sh merge ${LP_URL2}" > "${FXD}/ps"
  FX_CALLS+=("gh api --jq .default_branch repos/o/r")
}
# Red bases logged in events.tsv, one per exit of main-red:'s: no fix-main story (fix it by hand), a held story,
# a started story, two buildable stories (the one next names first, and the one it names after it) and one
# that is not buildable.
fx_lead_prs_main_red() {
  local c=ccccccc000000000000000000000000000000000 d=ddddddd000000000000000000000000000000000
  local e=eeeeeee000000000000000000000000000000000 f=fffffff000000000000000000000000000000000
  local g=abcdef0000000000000000000000000000000000 h=fedcba0000000000000000000000000000000000
  lp_project
  lp_red "${c}" rel-c; lp_red "${d}" rel-d; lp_red "${e}" rel-e; lp_red "${f}" rel-f; lp_red "${g}" rel-g; lp_red "${h}" rel-h
  lp_item fix-main-ddddddd "kind: lead" "status: ready" "escalated_from: code" "held_for: a red that needs the user"
  lp_item fix-main-eeeeeee "kind: code" "status: ready"; mkdir -p "${ROOT}/proj-wt/fix-main-eeeeeee"
  lp_item fix-main-fffffff "kind: code" "status: ready"
  lp_item fix-main-abcdef0 "kind: code" "status: ready"
  lp_item fix-main-fedcba0 "kind: code" "status: later"
  FX_CALLS+=("gh api --jq .sha repos/o/r/commits/rel-c")
}

# main's logged red, a commit back, its fix not started: main's head is green, so the heads pass clears it (a
# main-green line, the fix-main story retired) and no main-red: line is printed.
fx_lead_prs_clears_red() {
  lp_project
  lp_red "${LP_H}" main
  lp_item fix-main-1111111 "kind: code" "status: ready"
  FX_CALLS+=("gh api --jq .sha repos/o/r/commits/main")
}
# A state file the protected holds cannot read: the poll fails, saying why, prints its wait-failed: line alone,
# and leaves the seen file empty, its new held: line in neither.
fx_lead_prs_holds_unread() {
  lp_project
  lp_item lp-hu "kind: code" "status: ready" "held_for: a question"
  mkdir -p "${P}/.swarm/board-state/stories"
  echo "status: ready" > "${P}/.swarm/board-state/stories/lp-hu"
  # The mode is the poll's alone: diff_run.sh reads every file before and after the run.
  # shellcheck disable=SC2016 # the inner bash expands its own words
  FX_CMD=(bash -c 'f="$1"; shift; chmod 000 "${f}"; rc=0; "$@" || rc=$?; chmod 644 "${f}"; exit "${rc}"' _ \
    "${P}/.swarm/board-state/stories/lp-hu" "${FX_CMD[@]}")
}

# --- stopped: lines (_stop-lines), and the plan lines (_plan-lines).

# Three review agents' stop notes: one past the grace with no conductor told and one whose tell reached
# conduct-e, which still runs (a stopped: line each), and one inside the grace (no line).
fx_lead_prs_stopped() {
  lp_project
  lp_epic e active
  lp_item lp-s1 "kind: code" "status: ready" "epic: e"
  lp_item lp-s2 "kind: code" "status: ready" "epic: e"
  lp_item lp-s3 "kind: code" "status: ready" "epic: e"
  echo "the PR's head moved under the review" > "${P}/.swarm/reviews/lp-s1.stop.md"
  echo "the brief named another PR" > "${P}/.swarm/reviews/lp-s2.stop.md"
  echo conduct-e > "${P}/.swarm/reviews/lp-s2.stop.told"
  echo "the builder pushed twice" > "${P}/.swarm/reviews/lp-s3.stop.md"
  lp_old 60 "${P}/.swarm/reviews/lp-s1.stop.md" "${P}/.swarm/reviews/lp-s2.stop.md"
  lp_old 30 "${P}/.swarm/reviews/lp-s2.stop.told"
}
# lp_plan — active epic e, three hours old, its scope-e record listing survey-e in w:p1 and critic-e in w:p2,
# each with a start mark two hours old.
lp_plan() {
  lp_epic e active; lp_old 180 "${P}/docs/epics/e.md"
  mkdir -p "${P}/.swarm/e/started"
  printf 'w:p1 survey-e\nw:p2 critic-e\n' > "${P}/.swarm/state/scope-e"
  touch "${P}/.swarm/e/started/survey-e" "${P}/.swarm/e/started/critic-e"
  lp_old 120 "${P}/.swarm/e/started/survey-e" "${P}/.swarm/e/started/critic-e"
  echo '{"summary":"s","facts":[]}' > "${P}/.swarm/e/survey.json"
}
# lp_agents <name> <status> <pane>... — herdr lists conduct-e and these agents.
lp_agents() {
  local a='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'
  while [[ $# -ge 3 ]]; do a+=",{\"name\":\"$1\",\"agent_status\":\"$2\",\"pane_id\":\"$3\"}"; shift 3; done
  printf '{"result":{"agents":[%s]}}\n' "${a}" > "${FXD}/agents"
}
# Every agent of the plan wrote its output: its planned: line.
fx_lead_prs_planned() {
  lp_project
  lp_plan
  echo '{"findings":[]}' > "${P}/.swarm/e/critic.json"
}
# The critic ended (herdr lists it in no pane) without its output: its plan-missing: line.
fx_lead_prs_plan_missing() {
  lp_project
  lp_plan
  lp_agents survey-e working w:p1
}
# The critic still works, but its mark and .partial have not changed for two hours: its plan-stalled: line.
fx_lead_prs_plan_stalled() {
  lp_project
  lp_plan
  echo '{"findings":[' > "${P}/.swarm/e/critic.json.partial"; lp_old 120 "${P}/.swarm/e/critic.json.partial"   # vacuous-test: ok, a .partial is output cut off mid-write
  lp_agents survey-e working w:p1 critic-e working w:p2
}
