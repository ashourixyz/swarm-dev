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

# dataset — write .swarm/dataset.jsonl, one JSON line per finished story (a PR of story/<slug> merged),
# for scoring the planner (flow's predictions). inputs: the story as the board PR merged it (text, kind,
# risk, touches, depends_on, estimate_lines, easy) and planner_model, the model of the agents.tsv lead
# whose session log names .swarm/<epic>/lead.json. results, from gh, outcomes, events.tsv, findings.tsv
# and git: its newest merged PR and merged_at, diff_lines and diff_files of what that PR merged into the
# default branch (a squash, merge commit or rebase, from gh's merge commit; the story and epic files it
# deletes left out; null when git cannot find it), attempts (builds), findings_rounds (tells of findings),
# substantive_findings (fixed), rework (outcomes' rework column on any of its PRs, as model_fit reads
# it; null when outcomes could not judge one, or one merged in the last REWORK_DAYS),
# cost_usd (subagents included), minutes from the first build's start to the merge, models (each
# build's, in order) and escalations (each ok escalate line: its trigger, and step-up's from and to).
# was_easy (was_easy_rule 1): one build, at most one findings round, no rework and a diff under 100
# lines; null when an unknown diff or rework is all that could decide it. Model names, counts and the story text only: no environment and no
# transcript text. A story whose repo cannot be found is skipped (counted on stderr) and keeps its line
# from the last run; when outcomes or gh fails, it dies and leaves the file as it was.
dataset_report() {
  [[ $# -eq 0 ]] || die "usage: swarm.sh dataset"
  [[ -f "${AGENTS_LOG}" ]] || die "no agents recorded yet in ${AGENTS_LOG}"
  local out="${PROJECT_DIR}/.swarm/dataset.jsonl" rows prs="" slug merged text src got line skipped=0 gh_up=""
  local down="dataset: gh is not answering (see gh auth status); ${out} is left as it was"
  # Into a variable first: a failure inside a pipeline's $(...) would be lost, and the file emptied.
  rows="$(binary_run outcomes)" || die "dataset: outcomes failed; ${out} is left as it was"
  rows="$(sed '/^$/,$d' <<< "${rows}")"   # the rows, without the recurring kinds after them
  # Per slug, outcomes' story_merged: true or false when gh answered, empty when it did not or the
  # story's repo could not be found (told apart here, as repo_dir runs before gh). A story gh cannot
  # read (its GitHub repo deleted, archived or moved) is skipped like one with no repo, unless gh
  # itself is down (gh auth status fails, asked once): then the run stops.
  while IFS=$'\t' read -r slug merged; do
    [[ "${slug}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    text="$(story_text "${slug}")"
    # No story to read (neither on the board nor in its history): counted, never dropped in silence.
    if [[ -z "${text}" ]]; then skipped=$((skipped + 1)); continue; fi
    if ! src="$(repo_dir "$(sed -n 's/^repo: *//p' <<< "${text}" | head -1)")"; then skipped=$((skipped + 1)); continue; fi
    if [[ -z "${merged}" ]]; then
      [[ -n "${gh_up}" ]] || { gh auth status >/dev/null 2>&1 && gh_up=yes || gh_up=no; }
      [[ "${gh_up}" == yes ]] || die "${down}"
      skipped=$((skipped + 1)); continue
    fi
    [[ "${merged}" == true ]] || continue
    # shellcheck disable=SC2016 # jq's
    if ! got="$( (cd "${src}" && gh pr list --head "story/${slug}" --state merged --json url,mergedAt,mergeCommit,commits \
      --jq '.[] | [.url, .mergedAt, .mergeCommit.oid // "", ([.commits[].messageHeadline | gsub("[\t\n\r]"; " ")] | join("\u0001"))] | @tsv') 2>/dev/null)"; then
      [[ -n "${gh_up}" ]] || { gh auth status >/dev/null 2>&1 && gh_up=yes || gh_up=no; }
      [[ "${gh_up}" == yes ]] || die "${down}"
      skipped=$((skipped + 1)); continue
    fi
    while IFS= read -r line; do
      [[ -z "${line}" ]] || prs+="${slug}"$'\t'"${src}"$'\t'"${line}"$'\n'
    done <<< "${got}"
  done <<< "$(awk -F'\t' 'NR == 1 { for (i = 1; i <= NF; i++) if ($i == "story_merged") c = i; next } { m[$2] = $c } END { for (s in m) print s "\t" m[s] }' <<< "${rows}" | sort)"
  [[ ${skipped} -eq 0 ]] || echo "dataset: skipped ${skipped} stories whose story, repo or PRs could not be read; their lines from the last run stay" >&2
  mkdir -p "${PROJECT_DIR}/.swarm"
  SWARM_FINDING_REVIEWERS="${FINDING_REVIEWERS}" SWARM_ROWS="${rows}" SWARM_PRS="${prs}" binary_run _dataset \
    "${BOARD}" "${AGENTS_LOG}" "${EVENTS_LOG}" "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" "${CLAUDE_PROJECTS}" "${SESSIONS_DIR}" "${out}"
}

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

# findings <repo> <pr> — what a green check can hide: the notes (annotations) on every check run of
# the PR's head, whatever its conclusion, and the PR's open code-scanning alerts.
findings() {
  local src full sha
  src="$(repo_dir "${1:?repo}")" || die "findings: ${src}"
  [[ "${2:?pr}" =~ ^[0-9]+$ ]] || die "findings: not a PR number: $2"
  full="$(gh repo view "$(git -C "${src}" remote get-url origin)" --json nameWithOwner | json "d['nameWithOwner']")" \
    || die "no GitHub origin for ${src}"
  sha="$(gh api "repos/${full}/pulls/$2" | json "d['head']['sha']")" || die "cannot read ${full}#$2"
  echo "${full}#$2 at ${sha:0:7}"
  local id name
  while IFS=$'\t' read -r id name; do
    [[ -n "${id}" ]] || continue
    gh api "repos/${full}/check-runs/${id}/annotations?per_page=100" | python3 -c '
import json, sys
for a in json.load(sys.stdin):
    msg = (a.get("message") or "").splitlines() or [""]
    print("  check %s: %s %s:%s %s" % (sys.argv[1], a.get("annotation_level"), a.get("path"), a.get("start_line"), msg[0]))' "${name}"
  done < <(gh api "repos/${full}/commits/${sha}/check-runs?per_page=100" | python3 -c '
import json, sys
for c in json.load(sys.stdin)["check_runs"]:
    if c["output"].get("annotations_count"):
        print("%s\t%s (%s)" % (c["id"], c["name"], c.get("conclusion")))')
  local alerts
  if alerts="$(gh api "repos/${full}/code-scanning/alerts?ref=refs/pull/$2/merge&state=open&per_page=100" 2>/dev/null)"; then
    python3 -c '
import json, sys
for a in json.load(sys.stdin):
    r, inst = a["rule"], a["most_recent_instance"]
    loc, msg = inst["location"], (inst["message"]["text"].splitlines() or [""])[0]
    sev = r.get("security_severity_level") or r.get("severity")
    print("  alert #%s %s %s %s:%s %s" % (a["number"], sev, r.get("id"), loc.get("path"), loc.get("start_line"), msg))' <<< "${alerts}"
  else
    echo "  code scanning: not available on ${full}"
  fi
  fail_lines "${full}" "$2" "${sha}"
}

# fail_lines <owner/repo> <pr> <head sha> — a rules-unchecked line for each test the PR creates (Go func TestX,
# Python def test_x, a check line in tests/*_test.sh, a JS it or test call, named on a line the diff
# adds) when no line of the PR body holds both FAIL and its name: the builder's proof that the test
# can fail. A test whose name is on a test line the diff removes is not new: the PR changed its lines
# or moved it. A new tests/*_test.sh file is one test, named by its path; a FAIL line that names the
# file or one of its checks covers it. A stacked PR's diff holds its parents' commits too, so a test a
# parent's diff adds, in the same file under the same name, is the parent's and not checked here: the
# binary's _stack-parents entry (cmd/swarm/stack_parents.go, rules in internal/stackparents) reads the
# parents from the body's Merge after line. Each parent's diff is read from its base to the merge base
# of its head and this PR's head: the newest parent commit this PR holds, since the parent may have
# moved on. A parent story left out of the branch, for a conflict, has a merge base already on the
# base, so its diff is empty and it skips nothing. A parent gh cannot read gets a line saying its
# tests count as this PR's. The Python is findings-port's to move to Go (board/stories/findings-port.md).
fail_lines() {
  local pr diff urls url pv prepo mb pdiff parents st=0
  pr="$(gh pr view "$2" --repo "$1" --json body,url)" || die "findings: cannot read the body of $1#$2"
  # GitHub refuses a diff over 20,000 lines or 300 files (HTTP 406); the notes above still stand.
  diff="$(gh pr diff "$2" --repo "$1")" \
    || { echo "  FAIL lines: not checked, gh pr diff failed on $1#$2 (a diff over 20,000 lines or 300 files is refused)"; return 0; }
  urls="$(binary_run _stack-parents <<< "${pr}")" || die "findings: cannot read the stacked parents of $1#$2"
  # A file, not a variable: Linux refuses an environment string over 128 KB, and a diff can pass that.
  parents="$(mktemp "${TMPDIR:-/tmp}/findings-parents.XXXXXX")" || die "findings: cannot make a temp file"
  while IFS= read -r url; do
    [[ -n "${url}" ]] || continue
    prepo="${url#https://github.com/}"; prepo="repos/${prepo%/pull/*}"
    # pv is the parent's base branch and its head, on one line.
    if ! pv="$(gh pr view "${url}" --json baseRefName,headRefOid --jq '.baseRefName + " " + .headRefOid')"; then
      echo "  FAIL lines: stacked parent ${url} not read (gh pr view failed), so its new tests count as this PR's"
    elif ! mb="$(gh api --jq .merge_base_commit.sha "${prepo}/compare/${pv#* }...$3")" \
      || ! pdiff="$(gh api -H "Accept: application/vnd.github.diff" "${prepo}/compare/${pv%% *}...${mb}")"; then
      echo "  FAIL lines: stacked parent ${url} not read (gh api compare failed), so its new tests count as this PR's"
    else
      printf '%s\n' "${pdiff}" >> "${parents}"
    fi
  done <<< "${urls}"
  PR="${pr}" PARENTS="${parents}" python3 -c '
import json, os, re, sys
pr = json.loads(os.environ["PR"])
body = [l for l in (pr.get("body") or "").splitlines() if "FAIL" in l]
tests = [  # (path pattern, pattern whose group n is the test name)
    (r"_test\.go$", r"func (?P<n>Test(?!Main\b)\w*)"),  # TestMain runs the tests; it is not one
    (r"(^|/)(test_[^/]*|[^/]*_test)\.py$", r"\s*(async\s+)?def (?P<n>test\w*)"),
    (r"(^|/)tests/[^/]*_test\.sh$", r"\s*check\s+\x22(?P<n>(\\.|[^\x22\\])*)\x22"),
    (r"\.(test|spec)\.[cm]?[jt]sx?$", r".*?\b(it|test)\(\s*(?P<q>[\x22\x27`])(?P<n>(\\.|(?!(?P=q))[^\\])*)(?P=q)"),
]
SH = 2  # a new file of this kind is one test, named by its path
def kind(path):
    return next((k for k, (p, _) in enumerate(tests) if path and re.search(p, path)), None)
def side_path(p):
    p = p.rstrip("\t")
    return None if p == "/dev/null" else p[2:] if p[:2] in ("a/", "b/") else p
def split(diff):
    """{old, new, lines} for each file of the diff: its paths (None for /dev/null) and its hunks."""
    out = []
    for line in diff:
        if line.startswith("diff --git "):
            out.append({"old": None, "new": None, "lines": [], "head": True})
        elif not out:
            continue
        elif out[-1]["head"] and line.startswith(("--- ", "+++ ")):
            out[-1]["old" if line[0] == "-" else "new"] = side_path(line[4:])
        else:
            out[-1]["head"] = out[-1]["head"] and not line.startswith("@@")
            if not out[-1]["head"]:
                out[-1]["lines"].append(line)
    return out
def named(path, lines, side):
    """(kind, name) for each test named on a line on one side of a file of the diff, + or -."""
    k, end, out = kind(path), None, []
    if k is None:
        return out
    for line in lines:
        if line.startswith("@@"):
            end = None  # ponytail: a hunk that opens inside a heredoc reads its fixture as tests
        elif line[:1] in (side, " "):
            # A heredoc in a shell file is a fixture, not tests: skip to its end word, on context
            # lines as on the lines of this side.
            if end:
                end = None if line[1:].strip() == end else end
                continue
            if path.endswith(".sh"):
                h = re.search(r"(?<!<)<<(?!<)-?\s*[\x22\x27]?([A-Za-z_]\w*)", line[1:])  # not 1<<3
                end = h and h[1]
            m = line[0] == side and re.match(tests[k][1], line[1:])
            if m:
                out.append((k, m["n"]))
    return out
def name_pat(n):
    # The whole name as the test prints it: each unescaped expansion (a dollar sign, \x24, then a
    # word, braces or parentheses) stands for what it expands to, maybe nothing, and the rest is
    # unescaped.
    parts = re.split(r"(?<!\\)\x24(?:\{[^}]*\}|\([^)]*\)|\w+)", n)
    parts = [re.escape(re.sub(r"\\(\W)", r"\1", x)) for x in parts]
    return r"(?<!\w)" + ".*".join(parts) + r"(?!\w)"
files = split(sys.stdin.read().splitlines())
# A test line the diff removes, as a test (not a fixture or a doc), names a test the base has.
base = set()
for f in files:
    base.update(named(f["old"], f["lines"], "-"))
# The tests a stacked parent adds, by file and name, and the tests/*_test.sh files it creates.
parent, parent_new = set(), set()
with open(os.environ["PARENTS"], encoding="utf-8", errors="surrogateescape") as fh:
    for f in split(fh.read().splitlines()):
        parent.update((f["new"], k, n) for k, n in named(f["new"], f["lines"], "+"))
        if f["old"] is None and kind(f["new"]) == SH:
            parent_new.add(f["new"])
need = []  # (what the line names, the patterns of which a FAIL line may match one)
for f in files:
    added = [(k, n) for k, n in named(f["new"], f["lines"], "+") if (f["new"], k, n) not in parent]
    # A file a parent creates is not new in this PR: each check the parent lacks is a test of its own.
    if f["old"] is None and kind(f["new"]) == SH and f["new"] not in parent_new:
        # Its path, maybe after ./, or its bare file name, but not the tail or head of another path:
        # a full stop may end the sentence, never start an extension.
        file_pat = r"(?<![\w./-])(\./)?(%s|%s)(?![\w/-]|\.\w)" % (re.escape(f["new"]), re.escape(os.path.basename(f["new"])))
        need.append((f["new"], [file_pat] + [name_pat(n) for _, n in added]))
        continue
    for k, n in added:
        if (k, n) not in base and n not in [w for w, _ in need]:
            need.append((n, [name_pat(n)]))
for n, pats in need:
    if not any(re.search(pat, l) for pat in pats for l in body):
        print("  rules-unchecked: %s has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked %s …)" % (n, pr["url"]))' <<< "${diff}" || st=$?
  rm -f "${parents}"
  return "${st}"
}
