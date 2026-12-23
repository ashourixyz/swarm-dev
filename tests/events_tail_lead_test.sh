#!/usr/bin/env bash
# events_tail_lead_test.sh — lifecycle.sh's events.tsv readers read the outcome without its key=value tail
# (EVENT_OUTCOME_AWK's outcome, events_outcome.outcome, or a cut at EVENT_SEP), so a tail on every row changes
# nothing they decide. Each reader runs over a stand-in project (events_project) and over its copy with
# ` ~~ k=v` on every row, and same_output compares the two:
#   - over the v0.29.1 fixture plus six synthetic merge and review rows and a failed escalate, for every target of a line these
#     readers read (story, escalate, agent, reset*, review, merge; any other target reads as none): build_started
#     and top_rung_since by what swarm.sh's _build-started and _top-rung-since print, and stepped_up_since, with
#     bin/lib sourced (its binary_run of the _stepped-up-since entry), by exit status. Untailed, each text reader prints a
#     time for some target, and the predicate succeeds for one target and fails for another. Whether a story's PR
#     waits on the user's merge is read from outside, as swarm.sh wait --lead decides it: each target is a story
#     in review with a stop note, and a `stopped:` line is missing exactly when the user merges it.
#   - over rows no live log holds, read from outside: swarm.sh status shows the no-agent: line (a reconcile
#     `ok (reopened)`) and the no-review: line (a reopen, a findings tell, the exact mktemp failure, and the
#     cut-short starts `(try N of M) started`, `started (try N of M)`), and `swarm.sh wait --lead 0` the
#     sign-blocked: line (sign-blocked: and sign-clear: incidents) and the stuck: line (a findings tell).
#     Four awk readers cut the tail through EVENT_OUTCOME_AWK, and the stuck: lines in the binary's Go.
#   - a tell ok row: resend_pass counts it as a delivery.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "${HERE}/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
# shellcheck source=tests/events_tail_helpers.sh
. "${HERE}/events_tail_helpers.sh"
TAIL=" ~~ k=v"
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# with_lib — source bin/lib over the project in the cwd, as swarm.sh does, for stepped_up_since and resend_pass,
# which no swarm.sh form runs alone. Run it in a subshell: the readers below are each one, through
# same_output's $(...). It gives binary_run its frame.
with_lib() {
  PROJECT_DIR="$(pwd -P)"; SWARM_HOME="${REPO}"; BOARD="${PROJECT_DIR}/docs"; AGENT_NAME_MAX=32
  CFG_goal=off; CFG_step_up_findings=3; CFG_top_rung_rounds=2; CFG_stall_minutes=30
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/board.sh
  source "${REPO}/bin/lib/board.sh"
  # shellcheck source=bin/lib/build.sh
  source "${REPO}/bin/lib/build.sh"
  # shellcheck source=bin/lib/merge.sh
  source "${REPO}/bin/lib/merge.sh"
  # shellcheck source=bin/lib/lifecycle.sh
  source "${REPO}/bin/lib/lifecycle.sh"
  # resend_pass runs the binary's _resend-rows and stepped_up_since its _stepped-up-since, so binary_run gets
  # swarm.sh's die and settings.
  # shellcheck source=bin/lib/binary.sh
  source "${REPO}/bin/lib/binary.sh"
  die() { echo "$*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
}

# pair <name> <events file> — the projects ${ROOT}/plain/<name> and ${ROOT}/tailed/<name>, the second with the
# tail on every row; sets PLAIN and TAILED.
pair() {
  PLAIN="${ROOT}/plain/$1"; TAILED="${ROOT}/tailed/$1"
  events_project "${PLAIN}" "$2" && events_project "${TAILED}" "$2" "${TAIL}"
}

# --- the fixture, every target.
# The fixture holds no merge line for a slug that waits on the user: zzsa's held merge does, and zzsb's review
# after its held merge clears it. zzsc's unconfirmed merge goes to the lead, not the user, though a tail of its
# own, past the separator, names the user's merge: only the cut at the separator keeps that out of the outcome.
# zzsd's one escalate line failed, so stepped_up_since fails for it at any time.
FX="${ROOT}/fixture.tsv"
cp "${EVENTS_FIXTURE}" "${FX}"
printf '%s\n' $'2026-10-29T02:00:00Z\treview\tzzsa\twa:pa\tok (https://github.com/o/r/pull/30)' \
  $'2026-10-29T02:05:00Z\tmerge\tzzsa\twa:pa\theld: https://github.com/o/r/pull/30 costs money, so the user merges it' \
  $'2026-10-29T02:10:00Z\tmerge\tzzsb\twa:pa\theld: https://github.com/o/r/pull/31 costs money, so the user merges it' \
  $'2026-10-29T02:15:00Z\treview\tzzsb\twa:pa\tok (https://github.com/o/r/pull/31)' \
  $'2026-10-29T02:20:00Z\treview\tzzsc\twa:pa\tok (https://github.com/o/r/pull/32)' \
  $'2026-10-29T02:25:00Z\tmerge\tzzsc\twa:pa\tunconfirmed: the merge was not confirmed ~~ note=the user merges it' \
  $'2026-10-29T02:30:00Z\tescalate\tzzsd\twa:pa\tfailed: step-up refused' >> "${FX}"

# fixture_targets — every target of a line the readers read in the project's events.tsv, one a line.
fixture_targets() {
  awk -F'\t' '$2 ~ /^(story|escalate|agent|reset.*|review|merge)$/ { print $3 }' .swarm/events.tsv | LC_ALL=C sort -u
}

# fixture_reads — `<reader>\t<target>\t<result>` for each reader and every target of a line it reads in the
# project's events.tsv: a text reader's output, a predicate's exit status. build_started and top_rung_since are
# read from outside, through `swarm.sh _build-started` and `swarm.sh _top-rung-since` (both read-only, so
# neither logs a line); stepped_up_since, which only main's close epilogue runs, through with_lib's binary_run. Each target
# costs some ten forks and two swarm.sh runs, so a target no such line names, for which every reader gives
# nothing or fails whatever the tail, is skipped.
fixture_reads() (
  with_lib
  local t rc
  while IFS= read -r t; do
    printf 'build_started\t%s\t%s\n' "${t}" "$(env -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" _build-started "${t}")"
    printf 'top_rung_since\t%s\t%s\n' "${t}" "$(env -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" _top-rung-since "${t}")"
    rc=0; stepped_up_since "${t}" 2000-01-01T00:00:00Z || rc=$?
    printf 'stepped_up_since\t%s\t%s\n' "${t}" "${rc}"
  done < <(fixture_targets)
)

# story_targets — the targets that name a story, which a file name can hold: a slug, not a URL.
story_targets() { fixture_targets | grep -E '^[a-z0-9][a-z0-9_-]*$' || true; }

# merge_reads — `user_waits\t<target>\t<status>` for every target, read from outside. Under merge = agent
# with no cost, each target is a story in review with a stop note past the grace period (SWARM_STOP_GRACE=0),
# and herdr lists no agent, so no conductor has a note. One `swarm.sh wait --lead 0` prints a `stopped:` line
# for each story whose PR does not wait on the user's merge, and none for one that does, so the status is 0
# (the user merges it) with no such line and 1 with one. Only the events decide it. A story whose last merge
# line is ok counts as merged, and wait --lead drops its lines, so a later story line for each target makes
# it a started build again. Run it in a project's directory: it writes a story, a stop note and that line
# for each target, and the herdr stub.
merge_reads() (
  local t out
  mkdir -p .swarm/reviews .swarm/state stubbin
  echo "merge = agent" >> .claude/swarm/config
  printf '#!/bin/sh\necho '"'"'{"result":{"agents":[]}}'"'"'\n' > stubbin/herdr
  chmod +x stubbin/herdr
  while IFS= read -r t; do
    printf -- '---\nkind: code\nstatus: review\n---\n\n# %s\n' "${t}" > "docs/stories/${t}.md"
    echo "review-${t} stopped" > ".swarm/reviews/${t}.stop.md"
    printf '2030-01-01T00:00:00Z\tstory\t%s\twa:pa\tok\n' "${t}" >> .swarm/events.tsv
  done < <(story_targets)
  out="$(env -u SWARM_PROJECT PATH="${PWD}/stubbin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_STOP_GRACE=0 \
    bash "${REPO}/bin/swarm.sh" wait --lead 0 2>/dev/null)" || true
  while IFS= read -r t; do
    if grep -qF "stopped: ${t} (" <<< "${out}"; then printf 'user_waits\t%s\t1\n' "${t}"
    else printf 'user_waits\t%s\t0\n' "${t}"; fi
  done < <(story_targets)
)

# Each project's reads run once, the two side by side, into reads.tsv, which same_output compares and the
# checks after it read.
pair fixture "${FX}"
(cd "${PLAIN}" && fixture_reads > reads.tsv && merge_reads >> reads.tsv) & plain_pid=$!
(cd "${TAILED}" && fixture_reads > reads.tsv && merge_reads >> reads.tsv) & tailed_pid=$!
wait "${plain_pid}"; wait "${tailed_pid}"
check "build_started, top_rung_since, stepped_up_since and the user's merge wait give the same result for every target with a tail" \
  same_output "${PLAIN}" "${TAILED}" cat reads.tsv
out="$(cat "${PLAIN}/reads.tsv")"
# results <reader> — the distinct results <reader> gave untailed, one a line.
results() { awk -F'\t' -v r="$1" '$1 == r { print $3 }' <<< "${out}" | LC_ALL=C sort -u | paste -sd' ' -; }
for r in build_started top_rung_since; do
  check "${r} prints a time for at least one fixture target" grep -qE "^${r}"$'\t[^\t]+\t''20[0-9-]+T' <<< "${out}"
done
for r in stepped_up_since user_waits; do
  check "${r} succeeds for one fixture target and fails for another" test "$(results "${r}")" = "0 1"
done
check "a stopped: line is missing for zzsa, whose merge is held for the user, and comes for zzsb, reviewed since" \
  test "$(grep -E $'^user_waits\tzzs[ab]\t' <<< "${out}" | cut -f3 | paste -sd' ' -)" = "0 1"
check "a stopped: line comes for zzsc, whose unconfirmed merge names the user's merge only past the separator" \
  test "$(grep -E $'^user_waits\tzzsc\t' <<< "${out}" | cut -f3)" = 1
check "a stopped: line comes for zzau, zzcl and zzep, whose merge was ok and whose build started again" \
  test "$(grep -E $'^user_waits\tzz(au|cl|ep)\t' <<< "${out}" | cut -f3 | paste -sd' ' -)" = "1 1 1"
# step_status <slug> <time> — stepped_up_since's exit status.
step_status() ( with_lib; local rc=0; stepped_up_since "$1" "$2" || rc=$?; echo "${rc}" )
check "stepped_up_since succeeds for zzak, stepped up, before its escalate line and fails after it" \
  test "$(cd "${PLAIN}" && step_status zzak 2000-01-01T00:00:00Z) $(cd "${PLAIN}" && step_status zzak 2099-01-01T00:00:00Z)" = "0 1"
check "stepped_up_since fails for zzsd, whose escalate line failed" \
  test "$(cd "${PLAIN}" && step_status zzsd 2000-01-01T00:00:00Z)" = 1

# --- inline rows: forms no live log holds, read from outside. Two stand-in projects hold them, each plain and
# tailed: a status read (no record, so nothing starts) for the no-agent: and no-review: lines, whose restart
# form a poll with record would start, and a `swarm.sh wait --lead 0` for the sign-blocked: and stuck: lines.
# herdr is a stub that lists the agents in the project's herdr-list.json, gh one that lists the open PRs in
# its prs.json, and ps and git are the real ones. Two code paths cut the event tail: the four awk readers
# (no-agent, no-review, restart-try and sign-blocked) cut it through EVENT_OUTCOME_AWK, and the stuck: lines
# in the binary's Go (internal/leadagents' stuck.go, through internal/eventsoutcome).
mkdir -p "${ROOT}/stubs"
# shellcheck disable=SC2016 # the stubs' own shells expand these
printf '#!/bin/sh\ncase "$1 $2" in\n  "agent list") cat "${HERDR_LIST}" ;;\n  *) echo '"'"'{"result":{}}'"'"' ;;\nesac\n' > "${ROOT}/stubs/herdr"
# shellcheck disable=SC2016 # the stubs' own shells expand these
printf '#!/bin/sh\ncase "$1 $2" in\n  "repo view") echo elt-owner/elt-repo ;;\n  "pr list") cat "${PRS_JSON}" ;;\n  *) exit 1 ;;\nesac\n' > "${ROOT}/stubs/gh"
chmod +x "${ROOT}/stubs/herdr" "${ROOT}/stubs/gh"

IN="${ROOT}/inline.tsv"
# A repo no other test names: a wait-pr or merge on a PR URL anywhere on the machine would make a story look busy.
PR=https://github.com/elt-owner/elt-repo/pull
{
  # no-agent: zzna's builder closed, then its PR closed unmerged (reopened), so it is left out; zznb's closed.
  printf '2026-10-01T00:00:%02dZ\t%s\t%s\twa:pa\t%s\n' \
    1 story zzna ok 2 close zzna ok 3 reconcile zzna 'ok (reopened)' 4 story zznb ok 5 close zznb ok
  # no-review: zzra's failed start, before a reopen, is no review; zzrb's failed start names its PR and a
  # findings tell came after; zzrc's start failed on mktemp, after its brief; zzrd's names its PR and nothing
  # came after.
  printf '2026-10-02T00:00:%02dZ\t%s\t%s\twa:pa\t%s\n' \
    1 story zzra ok 2 review-agent zzra "review-agent: ${PR}/5 is not green" 3 reconcile zzra 'ok (reopened)' \
    4 story zzrb ok 5 review-agent zzrb "review-agent: ${PR}/7 is not green" 6 tell zzrb ok \
    7 story zzrc ok 8 review-agent zzrc 'review-agent: mktemp failed; nothing was started' \
    9 story zzrd ok 10 review-agent zzrd "review-agent: ${PR}/9 is not green"
  # restart-try: zzta's try 1 began with no outcome; zztb's restart ran try 1; zztc's try ran nothing, then
  # an interrupt; zztd's try 2 began, then a failed start ended it.
  printf '2026-10-03T00:00:%02dZ\t%s\t%s\twa:pa\t%s\n' \
    1 story zzta ok 2 review-agent zzta "review-agent: ${PR}/20 is not green" 3 review-agent:try zzta '(try 1 of 3) started' \
    4 story zztb ok 5 review-agent zztb "review-agent: ${PR}/22 is not green" 6 review-agent:restart zztb 'started (try 1 of 3)' \
    7 story zztc ok 8 review-agent zztc 'review-agent: review-zztc did not start; it ran nothing: no pane (try 1 of 3)' \
    9 review-agent zztc interrupted \
    10 story zztd ok 11 review-agent zztd "review-agent: ${PR}/26 is not green" 12 review-agent:try zztd '(try 2 of 3) started' \
    13 review-agent zztd "review-agent: ${PR}/26 is not green"
} > "${IN}"
# The wait --lead project's rows: zzsg's builder is blocked; zzsh's was, then cleared (sign-blocked:); zzst
# was told findings (stuck:).
LEADEV="${ROOT}/lead.tsv"
{
  printf '2026-10-04T00:00:%02dZ\tincident\t%s\t-\t%s\n' \
    1 zzsg 'sign-blocked: zzsg (unsigned work since 2026-10-04T00:00:00Z)' \
    2 zzsh 'sign-blocked: zzsh (unsigned work since 2026-10-04T00:00:00Z)' 3 zzsh 'sign-clear: zzsh'
  printf '2026-02-02T00:00:00Z\ttell\tzzst\twa:pa\tok\n'
} > "${LEADEV}"

# story <dir> <slug> <status> — a code story on <dir>'s board.
story() { printf -- '---\nkind: code\nstatus: %s\n---\n\n# %s\n' "$3" "$2" > "$1/docs/stories/$2.md"; }
# brief <dir> <slug> <PR URL> — review-agent's brief for <slug>, its first line as ReviewBrief writes it.
brief() {
  mkdir -p "$1/.swarm/briefs"
  printf 'Review %s, the PR of story %s, at its head abc, in this worktree.\n' "$3" "$2" > "$1/.swarm/briefs/review-$2.md"
}
# listed <dir> <name>... — herdr lists each, idle, in a pane <dir>'s project opened.
listed() {
  local d="$1" n list="" i=0; shift
  mkdir -p "${d}/.swarm/state"
  : > "${d}/.swarm/state/tab"
  for n in "$@"; do
    i=$((i + 1))
    list+="${list:+,}{\"name\":\"${n}\",\"agent_status\":\"idle\",\"pane_id\":\"w:p${i}\"}"
    echo "w:p${i} ${n}" >> "${d}/.swarm/state/tab"
  done
  printf '{"result":{"agents":[%s]}}\n' "${list}" > "${d}/herdr-list.json"
}
# in_herdr <swarm.sh arg>... — swarm.sh in the cwd project, inside herdr, over the stubs; its stderr dropped.
in_herdr() {
  env -u SWARM_PROJECT PATH="${ROOT}/stubs:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead HERDR_LIST="${PWD}/herdr-list.json" \
    PRS_JSON="${PWD}/prs.json" SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 SWARM_STOP_GRACE=0 \
    bash "${REPO}/bin/swarm.sh" "$@" 2>/dev/null
}

# setup_inline <dir> — the status project: zzna and zznb ready, zznb with a builder on record and a
# worktree, so its exit is a restart (zzna has a worktree too, or it would be left out as never built);
# every other story in review, its builder listed, so the no-agent: line does not come before the no-review:
# one. The briefs name each cut-short start's PR.
setup_inline() {
  local d="$1" s
  echo "merge = agent" >> "${d}/.claude/swarm/config"
  story "${d}" zzna ready; story "${d}" zznb ready
  mkdir -p "${d}-wt/zzna" "${d}-wt/zznb"
  printf '2026-10-01\tcode\tzznb\tclaude\tsonnet\thigh\ts-zznb\n' > "${d}/.swarm/agents.tsv"
  for s in zzra zzrb zzrc zzrd zzta zztb zztc zztd; do story "${d}" "${s}" review; done
  brief "${d}" zzrc "${PR}/8"; brief "${d}" zzta "${PR}/21"; brief "${d}" zztb "${PR}/23"
  brief "${d}" zztc "${PR}/25"; brief "${d}" zztd "${PR}/27"
  listed "${d}" zzra zzrb zzrc zzrd zzta zztb zztc zztd
}
# inline_reads — the No agent block of `swarm.sh status` in the cwd project, one line to a slug.
inline_reads() { in_herdr status | sed -n '/^No agent$/,/^$/p' | sed -n 's/^  //p'; }

# setup_lead <dir> — the wait --lead project: a worktree for zzsg and zzsh with a commit at the incidents'
# time and a change since (unsigned work), their builders and zzst's live, and zzst ready with one open PR
# whose head wait --lead first saw long ago.
STUCK_HEAD=1111111111111111111111111111111111111111
setup_lead() {
  local d="$1" s w
  git -C "${d}" remote add origin https://github.com/elt-owner/elt-repo.git
  for s in zzsg zzsh zzst; do story "${d}" "${s}" ready; done
  for s in zzsg zzsh; do
    w="${d}-wt/${s}"
    git init -q "${w}"
    echo a > "${w}/a"
    git -C "${w}" add a
    GIT_COMMITTER_DATE=2026-10-04T00:00:00Z git -C "${w}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -qm a
    echo b > "${w}/a"
  done
  listed "${d}" zzsg zzsh zzst
  printf '[{"url":"%s/9","headRefName":"story/zzst","headRefOid":"%s","mergeable":"MERGEABLE","createdAt":"2026-01-01T00:00:00Z","statusCheckRollup":[]}]\n' \
    "${PR}" "${STUCK_HEAD}" > "${d}/prs.json"
  mkdir -p "${d}/.swarm/lead"
  echo "zzst ${STUCK_HEAD} 1700000000 -" > "${d}/.swarm/lead/pr-heads"
}
# lead_reads — the sign-blocked: and stuck: lines of one `swarm.sh wait --lead 0` in the cwd project.
lead_reads() { in_herdr wait --lead 0 | grep -E '^(sign-blocked|stuck): ' || true; }

pair inline "${IN}"
setup_inline "${PLAIN}"; setup_inline "${TAILED}"
INLINE_PLAIN="${PLAIN}"; INLINE_TAILED="${TAILED}"
pair lead "${LEADEV}"
setup_lead "${PLAIN}"; setup_lead "${TAILED}"
LEAD_PLAIN="${PLAIN}"; LEAD_TAILED="${TAILED}"
# The four reads, each project's pair side by side; each writes its lines to a file the checks below read.
(cd "${INLINE_PLAIN}" && inline_reads > reads.out) & p1=$!
(cd "${INLINE_TAILED}" && inline_reads > reads.out) & p2=$!
(cd "${LEAD_PLAIN}" && lead_reads > reads.out) & p3=$!
(cd "${LEAD_TAILED}" && lead_reads > reads.out) & p4=$!
wait "${p1}"; wait "${p2}"; wait "${p3}"; wait "${p4}"
# line_of <project> <slug> — the line of <project>'s reads for <slug>, whichever form it takes.
line_of() { grep -E "^(no-review: )?${2}[ ,]" "${1}/reads.out" || true; }
# no_rv <slug> <PR URL> — the no-review: line for a story whose PR is <PR URL>.
no_rv() { printf 'no-review: %s %s, exit: swarm.sh review-agent %s %s, or the fallback reviewer' "$1" "$2" "$1" "$2"; }

check "no-agent: lines read the same with a tail on every row as without" \
  same_output "${INLINE_PLAIN}" "${INLINE_TAILED}" grep -E '^zzn' reads.out
check "no-review: lines read the same with a tail on every row as without" \
  same_output "${INLINE_PLAIN}" "${INLINE_TAILED}" grep -E '^no-review: zzr' reads.out
check "restart-try's no-review: lines read the same with a tail on every row as without" \
  same_output "${INLINE_PLAIN}" "${INLINE_TAILED}" grep -E '^no-review: zzt' reads.out
check "no-agent: leaves out zzna, whose PR closed unmerged, and names zznb alone" \
  test "$(grep -c '^zz[a-z]*, exit: ' "${INLINE_PLAIN}/reads.out")|$(line_of "${INLINE_PLAIN}" zznb)" \
    = "1|zznb, exit: swarm.sh restart zznb, or swarm.sh hold zznb <reason>"
check "no-review: names zzrc and zzrd of the zzr stories, not zzra (reopened) or zzrb (a findings round is under way)" \
  test "$(grep -oE '^no-review: zzr[a-z]' "${INLINE_PLAIN}/reads.out" | paste -sd, -)" = "no-review: zzrc,no-review: zzrd"
check "no-review: takes zzrc's PR from its brief, written before its mktemp failure" \
  test "$(line_of "${INLINE_PLAIN}" zzrc)" = "$(no_rv zzrc "${PR}/8")"
check "no-review: takes zzrd's PR from its failed start" \
  test "$(line_of "${INLINE_PLAIN}" zzrd)" = "$(no_rv zzrd "${PR}/9")"
check "restart-try: zzta's try 1, begun with no outcome, may have sent the brief" \
  test "$(line_of "${INLINE_PLAIN}" zzta)" = "no-review: zzta ${PR}/21 (try 1 of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds review-zzta (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent zzta ${PR}/21, or the fallback reviewer"
check "restart-try: zztb, restarted at try 1, and zztc, whose try ran nothing before an interrupt, take their briefs' PRs" \
  test "$(line_of "${INLINE_PLAIN}" zztb)|$(line_of "${INLINE_PLAIN}" zztc)" = "$(no_rv zztb "${PR}/23")|$(no_rv zztc "${PR}/25")"
check "restart-try: zztd, whose try 2 ended in a failed start, keeps the PR that start named, not its brief's" \
  test "$(line_of "${INLINE_PLAIN}" zztd)" = "$(no_rv zztd "${PR}/26")"
check "sign-blocked: lines read the same with a tail on every row as without" \
  same_output "${LEAD_PLAIN}" "${LEAD_TAILED}" grep -E '^sign-blocked: ' reads.out
check "stuck: lines read the same with a tail on every row as without" \
  same_output "${LEAD_PLAIN}" "${LEAD_TAILED}" grep -E '^stuck: ' reads.out
check "sign-blocked: names zzsg alone untailed, zzsh's being cleared" \
  grep -qxF 'sign-blocked: zzsg (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each' "${LEAD_PLAIN}/reads.out"
check "stuck: names zzst's findings untailed, so a tailed tell ok row counts as told" \
  grep -qxF "stuck: zzst ${PR}/9 (findings pending 60 min), exit: swarm.sh tell zzst resume <file>" "${LEAD_PLAIN}/reads.out"

# --- a tell ok row: a delivery for resend_pass.
TELL="${ROOT}/tell.tsv"
printf '2026-02-02T00:00:00Z\ttell\tzzst\twa:pa\tok\n' > "${TELL}"
mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\necho "an idle box"\n' > "${ROOT}/bin/herdr"
chmod +x "${ROOT}/bin/herdr"

# tell_resend — resend_pass for zzst, idle in w:p1 with a clear box; prints what it recorded in LEAD_RESENT.
tell_resend() (
  # resend_pass picks its rows through binary_run _resend-rows, with with_lib's frame.
  with_lib
  PATH="${ROOT}/bin:${PATH}"
  LEAD_AGENTS_OK=1; LEAD_AGENTS='{"result":{"agents":[{"name":"zzst","pane_id":"w:p1","agent_status":"idle"}]}}'
  own_panes() { echo w:p1; }; conductor_name() { echo conduct-backlog; }; resend_busy() { return 1; }
  resend_pass
  cat "${LEAD_RESENT}"
)

pair tell "${TELL}"
check "resend_pass counts a tailed tell ok row as delivered, as the untailed one" \
  same_output "${PLAIN}" "${TAILED}" tell_resend
check "resend_pass untailed records the tell's delivery" \
  test "$(cd "${PLAIN}" && tell_resend)" = $'zzst\t2026-02-02T00:00:00Z\ttell\t1'

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
