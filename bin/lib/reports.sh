# shellcheck shell=bash

# The outer loop: every review finding someone fixed is logged by kind, so a kind that keeps coming
# back across PRs (outcomes' recurring block) gets a check story.
FINDINGS_LOG_NAME="findings.tsv"
# Who can raise a finding (log-finding --reviewer); ci is a PR review bot, check-run notes or
# code-scanning alerts (swarm.sh findings). fallback is the agent codex-review starts in codex's place
# on a usage or rate limit, an unreachable codex or a timeout (fallback_reviewer). skeptic and critic are the plan reviewers, and split-critic
# the check on a large epic's split into child epics, all logging on a board PR; escaped is a defect
# a later fix found in merged work, logged against the original PR. A row logged without --reviewer
# says unknown. The reports read this list as SWARM_FINDING_REVIEWERS.
# A new reviewer a conductor logs also needs its line in finding_rule's mapping and in the story arm
# of commands/swarm.md, which tell whoever logs a finding which value names which reviewer.
FINDING_REVIEWERS="codex fallback code-review ci conductor lead skeptic critic split-critic escaped"
# Why a finding was declined (log-finding --declined <reason>); deferred is one the round cap held back
# from round 2, or one of demote_kinds' kinds held back before it.
FINDING_REASONS="out-of-scope nit wrong deferred"

# finding_flags <args...> — log-finding's flags, which come before the kind in either order: sets
# FINDING_OUTCOME (fixed, declined with --declined, or filed with --filed), FINDING_REASON to --declined's reason (empty
# when the next word is a flag or missing), FINDING_REVIEWER to --reviewer's value (unset without
# one), FINDING_ROUND to --round's value (unset without one), FINDING_BECAUSE to --because's value
# (unset without one) and FINDING_SKIP to how many words the flags took. It checks nothing and never dies, so main
# reads the events target with it before the command runs.
finding_flags() {
  local n
  FINDING_OUTCOME=fixed; FINDING_REASON=""; unset FINDING_REVIEWER FINDING_ROUND FINDING_BECAUSE; FINDING_SKIP=0
  while [[ "${1:-}" == --declined || "${1:-}" == --reviewer || "${1:-}" == --filed || "${1:-}" == --round || "${1:-}" == --because ]]; do
    n=1
    # shellcheck disable=SC2034 # read in another file
    if [[ "$1" == --filed ]]; then FINDING_OUTCOME=filed
    elif [[ "$1" == --round ]]; then FINDING_ROUND="${2-}"; [[ $# -lt 2 ]] || n=2
    elif [[ "$1" == --because ]]; then FINDING_BECAUSE="${2-}"; [[ $# -lt 2 ]] || n=2
    elif [[ "$1" == --declined ]]; then
      FINDING_OUTCOME=declined
      [[ $# -lt 2 || "$2" == --* ]] || { FINDING_REASON="$2"; n=2; }
    else FINDING_REVIEWER="${2:-}"; [[ $# -lt 2 ]] || n=2; fi
    shift "${n}"; FINDING_SKIP=$((FINDING_SKIP + n))
  done
}

# record_finding <kind> <pr-url> <text> <fixed|declined|filed> [reviewer] — log one finding, what became of
# it and who raised it: one of FINDING_REVIEWERS, or unknown when it is left out. A declined one's
# reason (one of FINDING_REASONS) comes from finding_flags' FINDING_REASON. A row is date, kind, PR,
# text, outcome, reviewer, and a declined row adds the reason; with --round (finding_flags'
# FINDING_ROUND: the review round, 0 for a plan or board PR) an eighth field holds it, after an empty
# reason on a row that has none. A declined row's --because (FINDING_BECAUSE: the builder's own reason,
# which codex_story_prompt shows codex as the builder's claim) is a ninth field, after an empty round
# when it has none, flattened and cut to 200 characters as the text is; --because without --declined
# is refused. Rows from before the outcome column have four fields and were all
# fixed, rows from before the reviewer column have five, and rows from before the round column (or
# logged without --round) are round unknown. An escaped defect's outcome is escaped, so outcomes and
# flow's reviewers, which count what review raised, leave it out; outcomes' recurring block counts fixed and escaped rows, never declined ones. A
# filed row (a declined out-of-scope or deferred finding the lead filed as a story) is counted by none of them: it
# only stops out_of_scope_findings offering that text again.
record_finding() {
  local kind="$1" pr="$2" text="$3" outcome="$4" reviewer="${5-unknown}" reason="" round="" because=""
  [[ -n "${kind}" && -n "${pr}" && -n "${text//[[:space:]]/}" ]] \
    || die "usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>"
  # A defect review missed is no finding review raised: its own outcome keeps it out of their counts.
  if [[ "${reviewer}" == escaped ]]; then
    [[ "${outcome}" == fixed ]] || die "an escaped defect is fixed, never declined or filed: drop --${outcome}"
    outcome=escaped
  fi
  if [[ "${outcome}" == declined ]]; then
    [[ "${FINDING_REASON:-}" =~ ^[a-z-]+$ && " ${FINDING_REASONS} " == *" ${FINDING_REASON} "* ]] \
      || die "--declined needs a reason, one of: ${FINDING_REASONS}"
    reason=$'\t'"${FINDING_REASON}"
  fi
  if [[ -n "${FINDING_ROUND+set}" ]]; then
    [[ "${FINDING_ROUND}" =~ ^[0-9]{1,3}$ ]] || die "--round needs the review round, a number (0 for a plan or board PR)"
    round=$'\t'"${FINDING_ROUND}"; [[ -n "${reason}" ]] || reason=$'\t'
  fi
  if [[ -n "${FINDING_BECAUSE+set}" ]]; then
    [[ "${outcome}" == declined ]] || die "--because is the builder's reason for a decline: it needs --declined <reason>"
    [[ -n "${FINDING_BECAUSE//[[:space:]]/}" ]] || die "--because needs the builder's reason, one line"
    because="${FINDING_BECAUSE:0:200}"; because=$'\t'"${because//[$'\t\n\r']/ }"
    [[ -n "${round}" ]] || round=$'\t'
  fi
  [[ $# -lt 5 || ( "${reviewer}" =~ ^[a-z-]+$ && " ${FINDING_REVIEWERS} " == *" ${reviewer} "* ) ]] \
    || die "reviewer '${reviewer}' must be one of: ${FINDING_REVIEWERS}"
  [[ "${kind}" =~ ${FINDING_KIND_RE} && ${#kind} -le ${FINDING_KIND_MAX} ]] \
    || die "kind '${kind}' must be short kebab-case (${FINDING_KIND_MAX} characters at most), like vacuous-test"   # loose-match: ok FINDING_KIND_RE is a fixed regex
  text="${text:0:200}"
  [[ "${pr}" =~ ^https://github\.com/[^/]+/[^/]+/pull/[0-9]+(/[^[:space:]]*)?$ || "${pr}" =~ ^[^/#[:space:]]+/[^/#[:space:]]+#[0-9]+$ ]] \
    || die "pr '${pr}' must be a PR URL or owner/repo#N, so the same PR always counts once"
  mkdir -p "${PROJECT_DIR}/.swarm"
  printf '%s\t%s\t%s\t%s\t%s\t%s%s\n' "$(date +%F)" "${kind}" "${pr//[$'\t\n\r']/ }" "${text//[$'\t\n\r']/ }" "${outcome}" "${reviewer}" "${reason}${round}${because}" \
    >> "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}"
  echo "recorded ${kind} (${outcome})"
}

# out_of_scope_findings [YYYY-MM-DD] — the findings declined as out-of-scope or deferred on or after
# that day (with none, in the last IDLE_FINDING_DAYS days), newest first, as
# "<reason> TAB <date> <kind> <pr>: <text>": the swarm's own follow-ups, which idle_lines offers and
# retro_report lists from its window's day.
# A text is listed once, and only while its newest row is that decline: the lead's log-finding
# --filed once it files one as a story (commands/swarm.md), or a later fixed row, drops it. That
# record works wherever the board is and whatever the story says. In case the lead did not log it,
# a story that carries the text also drops it: one on the board, or, when the board is in a git
# repo, one any branch (an open board PR's too) added or removed since the finding's day.
IDLE_FINDING_DAYS=30
out_of_scope_findings() {
  local since="${1:-}" text day line git=""
  [[ -z "${since}" || "${since}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "out_of_scope_findings: not a YYYY-MM-DD day: ${since}"
  [[ -n "${since}" ]] || since="$(date -v-"${IDLE_FINDING_DAYS}"d +%F 2>/dev/null || date -d "${IDLE_FINDING_DAYS} days ago" +%F)"
  git -C "${BOARD}" rev-parse -q --git-dir >/dev/null 2>&1 && git=1
  while IFS=$'\t' read -r text day reason line; do
    grep -qsF -- "${text}" "${BOARD}"/stories/*.md && continue
    [[ -z "${git}" || -z "$(git -C "${BOARD}" log --all -1 --since="${day} 00:00" -S"${text}" --format=%h -- stories 2>/dev/null)" ]] || continue
    printf '%s\t%s\n' "${reason}" "${line}"
  done < <(awk -F'\t' -v s="${since}" '{ t[NR] = $4; last[$4] = NR }
    $5 == "declined" && ($7 == "out-of-scope" || $7 == "deferred") && $1 >= s { r[NR] = $1 " " $2 " " $3 ": " $4; d[NR] = $1; w[NR] = $7 }   # outcome-scan: ok the outcome column of findings.tsv, not of events.tsv
    END { for (i = NR; i > 0; i--) if ((i in r) && last[t[i]] == i) print t[i] "\t" d[i] "\t" w[i] "\t" r[i] }' "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" 2>/dev/null || true)
}

# bin/lib/report.py: what the reports share (each python imports it), so they agree.
#   pr_key(pr) is one PR however it was written: https://github.com/o/r/pull/12[/...], o/r#12, or as given.
#   session_log(projects, session[, archive]) is a session's .jsonl under Claude Code's projects dir,
#   or "". With archive (a project's .swarm/sessions), a session whose log Claude Code deleted falls
#   back to archive_session's gzip copy there; only reports pass it, never a liveness check.
#   log_lines(path) is either one's lines as text; a damaged copy reads as the lines before the damage.
#   finding_rows(path[, outcomes]) is findings.tsv's well-formed rows as (date, kind, pr, text, outcome,
#   reviewer) whose outcome is one of outcomes (fixed and declined: what review raised, so an escaped
#   row is not one); a row from before the outcome column is "fixed", and one from before the reviewer
#   column "unknown".
#   A reviewer is one of SWARM_FINDING_REVIEWERS (bash's FINDING_REVIEWERS, which every report that
#   reads findings passes) or unknown. Fields past the sixth (a declined row's reason, the round) are
#   ignored, so a column appended later drops no row; width=8 keeps those two, "" where a row has none. fixed_rows(path) is the first four fields of the fixed and
#   escaped ones: both are a mistake someone fixed.
#   turns(path, seen) is each of one session's turns, once, as (record, model, tokens, est. USD).
#   session_usage(path, seen) is one session's (input, cache write, cache read, output) tokens, est.
#   USD and models, from Claude Code's own log, skipping (and adding to seen) message ids already counted.

# The finished GitHub records outcomes and flow read (bin/lib/gh_cache.py); SWARM_GH_CACHE set empty
# turns it off, and outcomes' cache of finished stories' PRs (.swarm/outcomes-prs.tsv) with it.
# GH_FRESH set reads neither, and writes what gh answers over them. Nothing in bash sets it now: board.sh
# takes it as SWARM_GH_FRESH's default, and flow --no-cache sets SWARM_GH_FRESH in Go (internal/flow).
# shellcheck disable=SC2034 # board.sh and binary.sh (the frame) read it
GH_CACHE="${SWARM_GH_CACHE-${PROJECT_DIR}/.swarm/gh-cache}"
# shellcheck disable=SC2034 # board.sh reads it
GH_FRESH=""

# retro [--since <tag>] [--memory <dir>] — the release retro's report, read-only, with no gh call.
# --since defaults to the newest v<x.y.z> tag on origin's default branch, the local origin/HEAD, as
# stage_due reads it (newest_tag; no fetch, so it runs offline); with origin/HEAD unset, or a tag this
# repo does not have, it dies naming --since or the tag. The window starts on the day of the tag's
# commit. The first two lines name the tag and that day, then the swarm.sh that wrote it: its short
# commit when SWARM_HOME is a git checkout's top, else plugin.json's version (the plugin cache).
# --memory defaults to Claude Code's memory folder for this project (CLAUDE_PROJECTS, then the main
# checkout's path with each character outside A-Za-z0-9 turned into -, then /memory).
# Then the binary's _retro-sections entry runs every list, each a Go section with its marker
# bin/sections/retro/<name>, in name order under `## <name>`, with the context below. findings_open is
# a temp file holding `out_of_scope_findings <day>`, removed after the run, and SWARM_FINDING_REVIEWERS
# is set for the findings readers. A new section is a new Go section and its marker; this does not
# change. Exits 1 when a section fails, or when there is no binary, after binary_run's line: the
# entry runs in a subshell, so binary_run's die still leaves the temp file to be removed.
retro_report() {
  local usage="usage: swarm.sh retro [--since <tag>] [--memory <dir>]" tag="" memory="" main base day home top writer v open rc=0
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --since) [[ "${2:-}" =~ ^[A-Za-z0-9][A-Za-z0-9._/-]*$ ]] || die "${usage}"; tag="$2"; shift 2 ;;
      --memory) [[ -n "${2:-}" ]] || die "${usage}"; memory="$2"; shift 2 ;;
      *) die "${usage}" ;;
    esac
  done
  # The main checkout's folder even when SWARM_PROJECT names a worktree of it (find_project keeps that path).
  if [[ -z "${memory}" ]]; then
    main="$(main_checkout "${PROJECT_DIR}" 2>/dev/null)" || main="${PROJECT_DIR}"
    memory="${CLAUDE_PROJECTS}/${main//[^A-Za-z0-9]/-}/memory"
  fi
  if [[ -z "${tag}" ]]; then
    base="$(git -C "${PROJECT_DIR}" symbolic-ref -q --short refs/remotes/origin/HEAD 2>/dev/null)" \
      || die "retro: origin/HEAD is not set in ${PROJECT_DIR}, so there is no default branch to find a tag on; name one with --since <tag>"
    v="$(newest_tag "${base}")"
    [[ -n "${v}" ]] || die "retro: ${base} has no v<x.y.z> tag; name one with --since <tag>"
    tag="v${v}"
  fi
  git -C "${PROJECT_DIR}" rev-parse -q --verify "refs/tags/${tag}^{commit}" >/dev/null || die "retro: no tag ${tag} in ${PROJECT_DIR}"
  day="$(git -C "${PROJECT_DIR}" log -1 --format=%cs "refs/tags/${tag}")"
  home="$(cd "${SWARM_HOME}" && pwd -P)"
  top="$(git -C "${home}" rev-parse --show-toplevel 2>/dev/null)" || top=""
  if [[ -n "${top}" && "$(cd "${top}" && pwd -P)" == "${home}" ]]; then
    writer="commit $(git -C "${home}" rev-parse --short HEAD)"
  else
    v="$(plugin_version < "${home}/.claude-plugin/plugin.json" 2>/dev/null)" || v="unknown (no readable .claude-plugin/plugin.json)"
    writer="version ${v}, not a git checkout"
  fi
  echo "retro since ${tag}: from ${day}, the day of its commit"
  echo "written by swarm.sh at ${writer}"
  echo
  open="$(mktemp "${TMPDIR:-/tmp}/retro-findings.XXXXXX")" || die "retro: cannot make a temp file"
  out_of_scope_findings "${day}" > "${open}"
  (SWARM_FINDING_REVIEWERS="${FINDING_REVIEWERS}" binary_run _retro-sections "${tag}" "${day}" "${PROJECT_DIR}" "${BOARD}" \
    "${EVENTS_LOG}" "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" "${memory}" "${open}") || rc=$?
  rm -f "${open}"
  return "${rc}"
}
