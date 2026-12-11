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
# only stops the out-of-scope findings (the binary's _out-of-scope-findings) offering that text again.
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
