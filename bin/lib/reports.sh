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

# A finished story's PR rows, read once: its file off the board, every PR merged or closed and every
# check on them completed, they never change. Each line <slug> TAB <its newest build's day>/<builds that day> TAB <prs>
# (outcomes' join), so a rebuild reads gh again; per story gh was flow's top GraphQL caller,
# at one gh pr list per story ever built on every run (dataset still lists each merged story's own).
OUTCOMES_PRS_CACHE="${PROJECT_DIR}/.swarm/outcomes-prs.tsv"
# The other finished GitHub records outcomes and flow read (bin/lib/gh_cache.py); SWARM_GH_CACHE set
# empty turns both caches off. GH_FRESH (flow --no-cache) reads neither, and writes what gh answers over them.
GH_CACHE="${SWARM_GH_CACHE-${PROJECT_DIR}/.swarm/gh-cache}"
GH_FRESH=""

# outcomes [--since YYYY-MM-DD] — one TSV row per builder agent in agents.tsv, joining what the logs
# already hold: the story it built (slug, kind, risk), its model and effort, its cost, the tells it
# took by kind (findings, nudge, resume; a refused tell never reached it, so is not counted), the closes, the findings fixed on its PR, how the PR ended, and which attempt at the slug it was.
# Then when it started (its session log's first timestamp, UTC), its tokens by type, its last close's
# cause, the times of its escalation steps (escalate, dialog with its answer, escalated, reset,
# drop), then its story's epic:, when its PR merged, whether any PR of the story merged (empty when
# unknown), the findings declined, both counts by reviewer, when its PR was created, the minutes from
# its start to that and from that to the merge, the commits on the PR that merge the base into it,
# its subagents' cost, in all and per model (its own cost and tokens leave them out), its
# start-to-merge minutes split into building, CI, review wait, fixing and merge wait (outcomes_join.py's
# time_in_state, from its PR's review and tell:findings events and its head's checks), and last rework
# (report.py's rework_of over every merged PR of the builds' repos, from one gh list: 1 when a later fix
# reworked its merged PR, on the latest build on it, once 7 days have passed; empty when gh failed), then on a story's first build the minutes it waited ready under the
# conductor run it started in (held), its whole wait from ready to start (ready_wait), and last the minutes from the later of its
# PR's green and opening to its next review round's start (green_to_review). A finding goes to the latest build on
# its PR that started on or before its day, so builds sharing a PR never count it twice. Each events.tsv line goes to one build: an escalation step to the escalate build whose cycle
# was open when it was logged (by event order), any other to the build that started last at or before
# it. A build with no session log starts at 00:00 local time on its agents.tsv day.
# A build's PR is the last of the slug's PRs its session log names, so each attempt keeps its own;
# with no log, the slug's PR when it has exactly one.
# agents.tsv cuts names at 32 characters, so the slug is the session's worktree (its cwd's last part),
# read from close's copy of the session log once Claude Code deleted it.
# shellcheck disable=SC2120 # another file's callers pass it
outcomes_report() {
  local since="" rows meta="" slug text kind from src prs story_epic got asked finished built
  [[ -z "${1:-}" || ( "$1" == --since && "${2:-}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ) ]] \
    || die "usage: swarm.sh outcomes [--since YYYY-MM-DD]"
  [[ -z "${1:-}" ]] || since="$2"
  [[ -f "${AGENTS_LOG}" ]] || die "no agents recorded yet in ${AGENTS_LOG}"
  # date, slug, role, model, effort, cost_usd, tokens, tells_findings, tells_nudge, tells_resume, closes, attempts,
  # pulls (the github pull URLs its session log names, or - when there is no log to read), then the
  # columns the report prints after attempts as they are: started to drop_at, then subagent_cost_usd and
  # subagent_cost_by_model, which it prints last.
  rows="$(SWARM_ESCALATE_MODEL="$(policy escalate | cut -d' ' -f2)" binary_run _outcomes-rows "${AGENTS_LOG}" "${EVENTS_LOG}" "${since:-0000-00-00}" \
    "${CLAUDE_PROJECTS}" "${BUILDER_ROLES}" "${SESSIONS_DIR}")" || die "outcomes: reading the logs failed"
  # Per slug: kind (an escalated story's kind: lead is its escalated_from:), risk, every PR of
  # story/<slug> (newest first, as `url state mergedAt createdAt main_merges checks commits closedAt` joined by commas, where
  # main_merges counts the commits whose headline merges the base into the PR: `Merge origin/main into
  # x`, `Merge branch 'main' into x`, `Merge remote-tracking branch 'origin/main' into x`, and checks is
  # every entry of its head's status rollup as startedAt/completedAt/conclusion joined by semicolons (a
  # commit status has its state for a conclusion, the time it was set for startedAt, which gh exports
  # as that, and no completedAt; a time gh does not give is empty, so no entry is dropped), commits the
  # committedDate of its commits but those base merges, joined by semicolons), its epic: and
  # whether gh answered (1, or empty), from the story (on the board, or its last version in git once a
  # merge deleted it) and gh. A gh that fails leaves no PR; it never fails the run. A story that is gone (its PRs may still show) or has no repo is unknown too.
  while IFS= read -r slug; do
    [[ "${slug}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    text="$(story_text "${slug}")"; prs=""; asked=""
    # A story on the board: kind: and escalated_from: through fm, its state file first.
    if [[ -f "${BOARD}/stories/${slug}.md" ]]; then
      kind="$(fm "${BOARD}/stories/${slug}.md" kind)"; from="$(fm "${BOARD}/stories/${slug}.md" escalated_from)"
    else
      kind="$(sed -n 's/^kind: *//p' <<< "${text}" | head -1)"; from="$(sed -n 's/^escalated_from: *//p' <<< "${text}" | head -1)"
    fi
    [[ -z "${text}" ]] || kind="${kind:-code}"
    [[ "${kind}" != lead || -z "${from}" ]] || kind="${from% (default)}"
    story_epic="$(sed -n 's/^epic: *//p' <<< "${text}" | head -1)"
    finished=""; [[ -f "${BOARD}/stories/${slug}.md" || -z "${text}" ]] || finished=1
    # The cache's key: its newest build's agents.tsv day and the builds that day, `<day>/<count>`, so a
    # rebuild changes it, with or without a session log; --since never drops the newest day's builds.
    built="$(awk -F'\t' -v s="${slug}" '$2 == s { if ($1 > m) { m = $1; c = 0 } if ($1 == m) c++ } END { if (m != "") print m "/" c }' <<< "${rows}")"
    # shellcheck disable=SC2016 # $b is jq's
    if [[ -n "${finished}" && -n "${GH_CACHE}" && -z "${GH_FRESH}" ]] && prs="$(awk -F'\t' -v s="${slug}" -v k="${built}" '$1 == s && $2 == k { print $3; f = 1; exit } END { exit !f }' "${OUTCOMES_PRS_CACHE}" 2>/dev/null)"; then
      asked=1
    elif src="$(repo_dir "$(sed -n 's/^repo: *//p' <<< "${text}" | head -1)")" \
      && got="$( (cd "${src}" && gh pr list --head "story/${slug}" --state all \
        --json url,state,mergedAt,createdAt,baseRefName,commits,statusCheckRollup,closedAt --jq 'def base_merge($b): .messageHeadline | startswith("Merge ") and ((ltrimstr("Merge ")
          | ltrimstr("remote-tracking ") | ltrimstr("branch ") | split(" ")[0] | ltrimstr("\u0027") | rtrimstr("\u0027")
          | ltrimstr("origin/")) == $b);
        .[] | .baseRefName as $b | [.url, .state, .mergedAt // "", .createdAt, ([.commits[] | select(base_merge($b))] | length),
          ([.statusCheckRollup[]? | (.startedAt // "") + "/" + (.completedAt // "") + "/" + (.conclusion // .state // "")] | join(";")),
          ([.commits[] | select(base_merge($b) | not) | .committedDate] | join(";")), .closedAt // "",
          ([.statusCheckRollup[]? | select((.status != null and .status != "COMPLETED") or .state == "PENDING" or .state == "EXPECTED")] | length)] | @tsv') 2>/dev/null)"; then
      prs="$(cut -f1-8 <<< "${got}" | tr '\t' ' ' | paste -sd, -)"; asked="${text:+1}"
      # One short line, in place of the slug's last one (renamed over the file, so a parallel run never
      # reads half of it, and at worst drops a line that is read from gh again), once no PR is open and
      # no check runs (the 9th field): a human merge past a pending check, or a step-up closing mid-CI,
      # would keep the gap.
      if [[ -n "${finished}" && -n "${prs}" && -n "${GH_CACHE}" ]] && awk -F'\t' '$2 == "OPEN" || $9 > 0 { o = 1 } END { exit o }' <<< "${got}"; then
        # Best effort: a read-only report never fails on a write it does only to save a gh call.
        { mkdir -p "${OUTCOMES_PRS_CACHE%/*}" && [[ ! -d "${OUTCOMES_PRS_CACHE}" ]] \
          && { awk -F'\t' -v s="${slug}" '$1 != s' "${OUTCOMES_PRS_CACHE}" 2>/dev/null || true
               printf '%s\t%s\t%s\n' "${slug}" "${built}" "${prs}"; } > "${OUTCOMES_PRS_CACHE}.$$" \
          && mv -f "${OUTCOMES_PRS_CACHE}.$$" "${OUTCOMES_PRS_CACHE}" || { rm -f "${OUTCOMES_PRS_CACHE}.$$"; false; }; } 2>/dev/null \
          || echo "swarm: outcomes: cannot write ${OUTCOMES_PRS_CACHE}; ${slug}'s PRs are read from gh again next run" >&2
      fi
    fi
    meta+="${slug}"$'\t'"${kind}"$'\t'"$(sed -n 's/^risk: *//p' <<< "${text}" | head -1)"$'\t'"${prs}"
    meta+=$'\t'"${story_epic}"$'\t'"${asked}"$'\n'
  done <<< "$(cut -f2 <<< "${rows}" | sort -u)"
  # SWARM_REWORK_SINCE: flow's --since, which bounds rework's gh search (outcomes' own --since otherwise).
  SWARM_REWORK_SINCE="${SWARM_REWORK_SINCE:-${since}}" \
    SWARM_FINDING_REVIEWERS="${FINDING_REVIEWERS}" SWARM_META="${meta}" SWARM_ROWS="${rows}" SWARM_BACKLOG_CONDUCTOR="$(conductor_name backlog)" \
    SWARM_GH_CACHE="${GH_CACHE}" SWARM_GH_FRESH="${GH_FRESH}" python3 "${SWARM_HOME}/bin/lib/outcomes_join.py" "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" "${BOARD}" "${EVENTS_LOG}"
}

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
  # shellcheck disable=SC2119 # takes no argument here
  rows="$(outcomes_report)" || die "dataset: outcomes failed; ${out} is left as it was"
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

# flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] — the project's numbers, one section
# per bin/lib/flow_<name>.py in name order, each under `## <name>` (flow_report.py runs them):
#   ci_health: one TSV row over the github.com PRs of the outcomes rows dated in the window (with
#     --epic, its own; without --since, the 30 days up to --until or today, said in a line above it):
#     the median minutes per head SHA from its first run created to its last updated, red runs
#     (failure, timed_out or startup_failure) per PR and flakes (a red run, then a green one of the
#     same workflow and event on that head, a rerun's earlier attempts read from gh api), from gh's
#     runs of each PR's branch whose head is one of its commits (all over REST, not GraphQL). A PR
#     a gh call fails on or takes over 10 s for (a reset connection or a 5xx tried 3 times; after an
#     hourly rate limit, no more calls) is left out, and a line says how many, then one each names
#     it, the call and gh's error. Then, per repo, a PR's CI time (its newest
#     head's longest run, from its last attempt's start, and that run's slowest job, from that
#     attempt's jobs listing less those a rerun carried over, its control characters dropped): its PRs, the median minutes, of the
#     jobs that were a PR's slowest the one with the highest median minutes and that median, the same
#     for the window of as many days before it (a PR built in both counts in the later), and the
#     change in minutes. A PR gh cannot read is left out, and a line says how many (and how many of
#     the window's own), then a line each names it and the error that dropped it. Last (after the CI
#     time table, so its reads never starve it), TSV test_file flaky_runs last_seen example_run, when any: the
#     test.sh FAIL or TIMEOUT tests/<file> lines of each flaky run's red attempts (a red attempt a green one on
#     the same head, workflow and event follows, as flakes counts them), from gh run view --log-failed
#     (a byte that is not UTF-8 read as U+FFFD), a file once per run, worst first, over the runs created in the window in the repos of the window's PRs
#     and the project's origin (one gh api call each, more when GitHub cuts a listing at its 1000; with the cache, only from 3 days before the newest cached run on, and the days a cut listing left out; with --epic, its PRs' runs), at most 100 gh
#     invocations (not REST requests) and none past the hourly rate limit, with flaky tests: lines for what was cut, left out or unparsed,
#     or that none was flaky.
#   conductor_wakes: a Go section (internal/sections/conductor_wakes_report.go): the wakes of the agents.tsv
#     conduct sessions dated in the window, their reasons, cache-read tokens, turn length, actions and
#     event-to-action time, per reason and by session age; and the pace from events.tsv and outcomes'
#     merge_wait_min; with --epic, that epic's conductor's wakes, listed.
#   cost: tokens and estimated cost per role, then per ladder rung for each step-up (its outcome) and each rung's share of builds, for every agent this project's swarm started in the
#     window, and as "lead" the calling session when run inside herdr plus every session in the
#     project's own Claude Code directory that agents.tsv does not name (by its first timestamp's
#     local day). Usage comes from Claude Code's own session logs (or close's copy, once Claude Code
#     deleted one), deduplicated by session and message id; codex agents are listed but not priced.
#   epic_totals: one TSV row per epic, then `all`, over the outcomes rows dated in the window; with
#     --epic, that epic's row alone. builds, cost_usd and start_to_pr_min summed over its builds, and
#     per PR (counted once): pr_to_merge_min summed, merged_prs (merged, with main_merges gh read), main_merged
#     (main_merges above 0) and main_merged_share, then a line with leaner-faster-swarm's 55% baseline.
#     cost_usd ends `(N not in the logs)` for builds with no cost, as cost's agents do.
#   features: the project's own docs/features.tsv (or SWARM_FEATURES; with neither, one line saying
#     there is no feature list) joined with this project's logs: per feature, its uses from --since
#     (default the 30 days up to --until, or up to today) to --until, its metric and its baseline, and `delete?` for a feature with no
#     metric, or with logged uses and none in the last 30 days. A feature still settling in is never
#     stale: one that landed within the last 30 days, or whose landed is an epic still on the board.
#     Both are read in the features file's own repo (the parent of its directory), where its PRs and
#     epics are: a #PR landed on the day of the oldest commit whose subject ends `(#N)`, and an epic is
#     on the board while <board_dir>/epics/<name>.md is there (board_dir from that repo's
#     .claude/swarm/config), and landed the day git log shows it deleted. An epic with neither, or a
#     landed that cannot be read (a warning on stderr), is judged by its uses. A use is an ok
#     events.tsv line (by its local day) of an `event:<command>` (or <command>:<anything>), an
#     agents.tsv line of a `role:<role>` or `agent:<name>`, or a findings.tsv row of a
#     `reviewer:<who>`. An `unlogged: <why>` feature (a read-only command leaves no events line)
#     shows `-` and is judged on its metric alone.
#     An `effect:<name>` feature shows what it did in place of a use count: effect:stall the stalled
#     incidents and nudges sent (also per 100 builds) and the nudged builds that moved within stall_minutes,
#     effect:goal the builds closed under a goal and how many met it. It is `off` while its setting is
#     off (goal = off), and `delete?` only when it is on, settled and did nothing in the last 30 days.
#   gh_calls: TSV hour api role runs many share, bin/gh-shim's .swarm/gh-calls.tsv lines per local hour
#     in the window and budget (graphql or rest), an all row then one per caller's agents.tsv role
#     (an unknown agent as itself, - outside any agent), most first, with the runs that paginate or
#     watch and the share of 5000; then, after a blank line, the same per subcommand (via swarm.sh
#     <command> when swarm.sh ran it). Runs, not requests, so the share is a floor. A line instead
#     when there is no log or none in the window. --epic does not narrow it.
#   holds: TSV story epic reason held_min, one row per hold of a ready story (its first hold line in
#     events.tsv to its next ok story line; dropped or removed (its story file deleted) when it
#     ended with no build; else open), then the built holds' minutes per reason class (clash or other), or a line
#     when there is no hold in the window.
#   incidents: TSV day kind incidents, the incident lines in events.tsv per local day in the window
#     and kind (the outcome before its first colon), whatever the kind; --epic does not narrow it. Then,
#     each after a blank line: TSV epic kind stops (api-error, model-error and auto-denied per epic; --epic keeps
#     that epic's rows), TSV kind cause incidents (cause=, - when absent), TSV time agent bg test sign
#     event (each stalled incident and stalled step-up's escalate line, - for an input it does not carry)
#     and the false stalls line (those rows with an input at 1, and lead-hand and user-caught lines with
#     cause=false-stall).
#   lead_queue: TSV day items median_min max_min open, per local day an item entered the lead's queue
#     (an ok held, escalated, close:impossible, kept or review line in events.tsv; with merge = agent, a
#     review only of a story whose costs: is not none, or that cannot be read; a kept line ends any item
#     waiting for its slug, and counts nothing for a child held by an open parent, held now, unblocked
#     since or blocked at the end) the minutes until its
#     slug's next ok finish, reset, drop or reconcile (finished or reopened). A kept item also ends on a
#     review, held, escalated or close:impossible line, or on a close --drop once a new build, a leaving
#     line other than a finish or reconcile, or the story no longer kept shows it dropped the build.
#     A finish or reconcile ends it at its own time. Waits stop at
#     the local midnight after --until (or now), where an item still waiting is listed under open as
#     kind:slug. One with no leaving line counts only while its story or epic is on the board in review
#     (a kept one only with kept: set), held or escalated. Last, after a blank line: items median_min
#     p90_min max_min over the per-day table's items in the window (never a no-agent item), p90 by
#     nearest rank, - in each column with none.
#     --epic does not narrow it.
#   merge_ins: TSV cause merge_ins prs reference_docs, why the PRs epic_totals counts under main_merged
#     merged their base in (without --since, the 30 days up to --until or today): each merge-in (a PR
#     commit gh's REST API lists whose headline merges the base in, by outcomes' main_merges rule)
#     re-merged from its parents with git merge-tree in its story's repo, fetching refs/pull/<n>/head
#     once when it is not there, as conflict (a conflict, or a tree that is not git's clean merge),
#     behind (clean, and the base had commits the branch lacked) or neither; unread for a PR gh cannot
#     read, a merge-in gh does not list, a commit git cannot find, a merge-in whose git log, merge-tree,
#     diff or merge-base fails, or a one-parent "merge", each named on a `merge ins: left out` line.
#     reference_docs, on the conflict row, counts the conflict merge-ins whose files include
#     docs/reference.md or a docs/reference-*.md, once each (0: no conflict touched them); the other
#     rows print -. Then, after a blank line, TSV file conflicts: the top three files, or
#     `none conflicted`.
#   merges: TSV day finished, the stories finished per local day (a finish ok line, or reconcile's ok
#     (finished, each slug once on its newest such day). Then, after a
#     blank line, TSV day dropped_lines protected money unmarked: merge's held: lines per local day by
#     their hold= field, unmarked for one with no field (written before merge passed it). --epic does
#     not narrow it.
#   panes: TSV story from minutes pane, per review pane (an ok review line after an ok review-finished
#     line of its slug from the same pane, not pane -, one row per slug and pane), from events.tsv alone: from its
#     story's merge (when one came before the pane closed) or its newest handover, to its first
#     pane-closed line with slug=<slug> role=review pane=<its pane> (or an ok `close
#     review-<slug>` line from before 0.30.1); open with the minutes so far when none followed, unlogged when that open
#     pane's handover line is from before 0.30.1. Then, after a blank line, over_30, the rows past 30
#     minutes. --epic does not narrow it.
#   review_loops: per build of a story (listed when a review-agent, tell:findings or escalate line of
#     it is in the window), from events.tsv, findings.tsv and agents.tsv with no gh call: TSV story pr round
#     model minutes fixed declined step_up, a row per review round of each build (a review-agent opens it; a findings
#     tell or findings step-up, or the review or merge after the last tell, closes it, unless a
#     decline-only line came after that tell, and a decline-only line closes a round still open and
#     adds the rounds up to the one it names, counted from the story line; rounds count per PR, and each finding goes to the build
#     whose rounds hold its round); TSV story pr rounds end (held-for-lead after an escalated line, or
#     after a review-finished verdict=held since the last review-agent start while unmerged; once merged,
#     decline-only when its last round ended on a decline-only line or such a review-finished line says
#     decline-only, else pass or merged-after-fixes; else open);
#     then one totals row: its PRs, each
#     once, their median and p90 rounds, minutes in round 3 on, the share of fixes by round and on escalate_ladder's top rung,
#     fixes per round before and after a step-up, failed step-ups, the findings on those PRs declined
#     deferred, `<n> of <deferred>` of them whose text an escaped row on the same PR repeats exactly (-
#     with none deferred), and `<pct>% (<n> of <prs>)` of the PRs with four or more rounds (- with none).
#   reviewers: what review yields, for tuning the reviewers. Block 1 (TSV reviewer kind raised fixed
#     declined decline_rate rework deferred): findings.tsv rows dated in the window, per reviewer (its `all` row, then
#     its kinds by declined, most first), per kind across reviewers (`all <kind>`), and last `all
#     all`; rework is the PRs a line raised findings on in the window that outcomes' rework marks; deferred is
#     the declined findings whose reason is deferred (a row with no reason counts 0). Block 2, after a blank line (TSV prs rounds rounds_per_pr max_rounds): the tells_findings
#     of every outcomes row with a PR dated in the window, summed per PR. A tell names no reviewer, so
#     rounds are not split by one. Once a row in the window has a round (log-finding --round), two
#     more blocks: TSV round reviewer fixed declined nit out-of-scope wrong deferred share_fixed, per round
#     (0 a plan or board PR, unknown a row with none) each reviewer then all; and TSV story pr
#     stopped_round why, per story PR with a round from 1 on, its last logged round and why it stopped
#     there: on a merged PR pass (that round fixed nothing) or merged-after-fixes, else unmerged. --epic keeps only
#     the PRs of that epic (outcomes epic column) in every block, and a last block lists every PR
#     block 1 or 2 counted.
#   run_times: .swarm/run-times.tsv, one row per status and next run (timed), its rows whose
#     start's local day is in the window: TSV command runs median_s p90_s over_60s, per command, with
#     the median and p90 (nearest rank) seconds and the share over 60 s; after a blank line, a by-load
#     block, TSV command load runs median_s, per command and 1-minute load band (<10, 10-20, 20+, -).
#     A line with no log, another with no row in the window. --epic does not narrow it.
#   start_failures: TSV day failed restarted_10m not_restarted, per local day in the window, the review-agent
#     lines in events.tsv whose outcome no_review_events reads as a failed start (`did not start`, `start
#     was unclear`, `took its brief`) and how many an ok review-agent line of the same slug followed within 10 minutes;
#     then TSV slug failed_at for each one not restarted, or a line when there is none in the window.
#     Then, after a blank line, TSV day retried saved: per local day in the window, start_agent's
#     start-retry lines (a start retried once in a fresh pane) and how many of them are ok (the fresh
#     pane saved the start), or a line when there is none. --epic does not narrow it.
#   tell_refusals: TSV pane state tells refused, over the tell and tell:<kind> lines in events.tsv whose
#     local day is in the window. A refusal's outcome is neither ok nor queued: or replaced:, nor, on a
#     tell or tell:findings line, holds `herdr sent it the brief` (delivered, as findings_told counts
#     it). Pane is agent when agent_name of the target has an agents.tsv line, else other; state is the
#     line's state= field, or - with none (a sent, queued or replaced tell, a refusal before the state
#     was read, an older line). tells counts lines, so a queued tell, with its queued: line and its
#     delivery's, counts twice. Per pane an all row, then a row per state. Then TSV target could_not_reach, the `could not reach`
#     refusals per target, most first. A line in place of a block with nothing to count. --epic does
#     not narrow it.
#   test_runs: scripts/test.sh's .swarm/test-runs.tsv, its runs whose start's local day is in the
#     window, less the interrupted (status 128 or more) and torn. Over the full runs (filter all): TSV
#     at_once runs median_s p90_s median_load, per runs going at once (the larger of start's and end's,
#     1, 2, 3-4, 5+); then the 5 slowest, TSV start seconds branch at_once status. Then TSV
#     builder_runs median_s p90_s over the builders' runs (branch story/*) of every filter, shards
#     left out. None of these with no log, a line in place of the full runs' blocks with none in the
#     window. Last, with or without the log, TSV timeouts: the reap lines test.sh writes to events.tsv
#     (outcome `TIMEOUT after <n>s`, not codex-review's) whose local day is in the window, 0 with none.
#     --epic does not narrow it.
#   throughput: one TSV row per epic, then `all` for the project, over the outcomes rows dated in the
#     window and the ok events.tsv lines whose local day is in it; with --epic, that epic's row alone.
#     builds; builders_mean and builders_max, how many builds ran at once, time-weighted over the span
#     from the first build's start to the last one's end: a build runs from its outcomes started
#     (without one, 00:00 local on its agents.tsv day, or when its slug's previous build ended if
#     later) to its first close after that which no earlier build of its slug took, before its slug's
#     next build with a known start, else its session log's last entry, and never past --until's local
#     midnight; stories (its builds' slugs), the longest depends_on chain among them (read with
#     story_text, so merged stories count) and stories_per_chain; review_wait_min, the mean minutes
#     from each PR's createdAt (gh) to the first review-agent event for its slug (before the slug's
#     next PR, if a retry opened one); for a PR with none, proxy_review_wait_min, the same to its first
#     tell:findings or review, which marks a review's end, so the two are never averaged together; and
#     stacked, the stacked events for its slugs (all of them on the `all` row). A PR gh cannot read
#     counts in neither wait.
#   time_in_state: one TSV row per epic, then `all`, over the outcomes rows dated in the window with
#     phase minutes (a merged PR), each PR once by its first build; with --epic, that epic's row alone:
#     its PRs, the hours in all six states (the five phases, and held: each of those PRs' stories'
#     held_min once), and each state largest first as <state>:<hours>h/<share of those hours>%; then
#     ready_wait's median and p90 minutes over the first builds dated in the window, merged or not;
#     then green_to_review's median and p90 minutes over the row's merged PRs that have one; then
#     review_wait's median and p90 minutes over the same merged PRs, from their review_wait_min phase.
# A new section is a new flow_<name>.py, or a Go section with its marker bin/sections/flow/<name>;
# neither this nor flow_report.py changes. It writes nothing but
# its gh calls' lines in .swarm/gh-calls.tsv (bin/gh-shim's log), its cache of finished GitHub records
# (GH_CACHE, bin/lib/gh_cache.py; --no-cache reads them all from gh again and rewrites them), the PR heads merge_ins
# fetches and the trees and blobs its git merge-tree writes into each repo.
# SWARM_FLOW_SECTIONS (section names, space-separated) runs those alone, as the tests do.
FLOW_USAGE="usage: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]"
flow_report() {
  local since="" until="" epic="" rows=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --since) [[ "${2:-}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "${FLOW_USAGE}"; since="$2"; shift 2 ;;
      --until) [[ "${2:-}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "${FLOW_USAGE}"; until="$2"; shift 2 ;;
      --epic) [[ "${2:-}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || die "${FLOW_USAGE}"; epic="$2"; shift 2 ;;
      --no-cache) GH_FRESH=1; shift ;;
      *) die "${FLOW_USAGE}" ;;
    esac
  done
  # Real dates, with a day after them: 2026-02-30 or 9999-12-31 would end in a traceback.
  python3 -c 'import datetime as d, sys; [d.date.fromisoformat(x) + d.timedelta(days=1) for x in sys.argv[1:]]' \
    "${since:-2000-01-01}" "${until:-2000-01-01}" 2>/dev/null || die "${FLOW_USAGE}"
  # Every row, unfiltered, so its rows line up one to one with agents.tsv's builder lines, and an epic
  # PR built before since still keeps its later findings.
  # shellcheck disable=SC2119 # takes no argument here
  [[ ! -f "${AGENTS_LOG}" ]] || rows="$(SWARM_REWORK_SINCE="${since}" outcomes_report)"
  local lead=""
  [[ "${HERDR_ENV:-}" == 1 ]] && lead="$(session_for_pane "${HERDR_PANE_ID:-}")"
  # shellcheck disable=SC2086 # one section name per word
  flow_sections "${since:-0000-00-00}" "${until:-9999-12-30}" "${epic}" "${rows}" "${lead}" ${SWARM_FLOW_SECTIONS:-}
}

# flow_sections <since> <until> <epic> <outcomes rows> <lead session> [section...] — run flow_report.py
# over the window, with each windowed slug's depends_on, and its estimate_lines and touches (read with
# story_text, so merged stories count); <lead session> (empty for none) is the calling session, counted as lead.
# SWARM_REPO_DIRS gives each windowed slug's repo, as repo_dir resolves its repo: (or `!<why>` when it
# cannot), for merge_ins. SWARM_SECTION_BIN is section_bin's answer for flow, the binary a Go section
# runs in. SWARM_GOAL and SWARM_STALL_MINUTES are the goal and stall_minutes settings, for features.
# SWARM_GH_STATE names an empty file under TMPDIR, made for the run and removed after it, where
# report.py's gh and the Go GH write gh's line once a section spends the hourly limit, so the sections
# after it make no call, whichever process each runs in. It returns flow_report.py's exit.
flow_sections() {
  local since="$1" until="$2" epic="$3" rows="$4" lead="$5" deps="" stories="" repos="" dir slug text own="${CLAUDE_PROJECTS}/${PROJECT_DIR//[^A-Za-z0-9]/-}" state rc=0
  shift 5
  while IFS= read -r slug; do
    [[ "${slug}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    text="$(story_text "${slug}")"
    deps+="${slug}"$'\t'"$(sed -n 's/^depends_on: *\[\(.*\)\]$/\1/p' <<< "${text}" | head -1 | tr ',' ' ' | tr -d "\"'")"$'\n'
    stories+="${slug}"$'\t'"$(sed -n 's/^estimate_lines: *//p' <<< "${text}" | head -1)"
    stories+=$'\t'"$(sed -n 's/^touches: *\[\(.*\)\]$/\1/p' <<< "${text}" | head -1 | tr '\t' ' ')"$'\n'
    dir="$(repo_dir "$(sed -n 's/^repo: *//p' <<< "${text}" | head -1)")" || dir="!${dir}"
    repos+="${slug}"$'\t'"${dir//[$'\t\n']/ }"$'\n'
  done <<< "$(awk -F'\t' -v s="${since}" -v u="${until}" 'NR > 1 && $1 >= s && $1 <= u { print $2 }' <<< "${rows}" | sort -u)"
  state="$(mktemp "${TMPDIR:-/tmp}/swarm-gh-state.XXXXXX")" || die "flow: cannot make the gh state file under ${TMPDIR:-/tmp}"
  # shellcheck disable=SC2154 # assigned in another file
  SWARM_GOAL="${CFG_goal}" SWARM_STALL_MINUTES="${CFG_stall_minutes}" \
  SWARM_GH_STATE="${state}" SWARM_BOARD="${BOARD}" SWARM_BACKLOG_CONDUCTOR="$(conductor_name backlog)" SWARM_REPOS_DIR="${REPOS_DIR}" SWARM_AGENT_KINDS="${AGENT_KINDS}" SWARM_NO_AGENT_STARTS="${NO_AGENT_STARTS}" SWARM_AGENT_NAME_MAX="${AGENT_NAME_MAX}" SWARM_FINDING_REVIEWERS="${FINDING_REVIEWERS}" SWARM_LADDER="${CFG_escalate_ladder}" SWARM_ROWS="${rows}" SWARM_DEPS="${deps}" SWARM_STORIES="${stories}" SWARM_REPO_DIRS="${repos}" SWARM_GH_CACHE="${GH_CACHE}" SWARM_GH_FRESH="${GH_FRESH}" SWARM_SECTION_BIN="$(section_bin flow)" python3 "${SWARM_HOME}/bin/lib/flow_report.py" \
    "${since}" "${until}" "${epic}" "${AGENTS_LOG}" "${EVENTS_LOG}" "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" \
    "${SWARM_FEATURES:-${PROJECT_DIR}/docs/features.tsv}" "${BUILDER_ROLES}" "${CLAUDE_PROJECTS}" "${SESSIONS_DIR}" "${lead}" "${own}" "$@" || rc=$?
  rm -f "${state}"
  return "${rc}"
}

# section_bin <runner> — the binary <runner>'s Go sections run in: nothing when
# SWARM_HOME/bin/sections/<runner>/ holds no marker, found with a glob, so it starts no process and
# needs no binary; otherwise binary_path's answer (./<name> for a bare name, as binary_run runs it), or
# ! and the first line of why there is none, which each Go section then prints as its error. It always
# returns 0, so a missing binary fails only the Go sections, never the run.
section_bin() {
  local m bin
  for m in "${SWARM_HOME}/bin/sections/$1/"*; do
    [[ -e "${m}" ]] || return 0
    if bin="$(binary_path "${SWARM_HOME}" 2>&1)"; then
      [[ "${bin}" == */* ]] || bin="./${bin}"
      printf '%s\n' "${bin}"
    else
      printf '!%s\n' "${bin%%$'\n'*}"
    fi
    return 0
  done
}

# retro [--since <tag>] [--memory <dir>] — the release retro's report, read-only, with no gh call.
# --since defaults to the newest v<x.y.z> tag on origin's default branch, the local origin/HEAD, as
# stage_due reads it (newest_tag; no fetch, so it runs offline); with origin/HEAD unset, or a tag this
# repo does not have, it dies naming --since or the tag. The window starts on the day of the tag's
# commit. The first two lines name the tag and that day, then the swarm.sh that wrote it: its short
# commit when SWARM_HOME is a git checkout's top, else plugin.json's version (the plugin cache).
# --memory defaults to Claude Code's memory folder for this project (CLAUDE_PROJECTS, then the main
# checkout's path with each character outside A-Za-z0-9 turned into -, then /memory).
# Then retro_report.py runs each bin/lib/retro_<name>.py and each Go section under `## <name>`, with
# the context below. findings_open is a temp file holding `out_of_scope_findings <day>`, removed after
# the run, SWARM_FINDING_REVIEWERS is set for report.py's finding readers, and SWARM_SECTION_BIN is
# section_bin's answer for retro, the binary a Go section runs in: with no marker under
# bin/sections/retro/ it is empty, so retro needs no binary and starts nothing new. A new section is a
# new retro_<name>.py, or a Go section with its marker bin/sections/retro/<name>; neither this nor
# retro_report.py changes. Exits 1 when a section fails.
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
  SWARM_LIB="${SWARM_HOME}/bin/lib" SWARM_FINDING_REVIEWERS="${FINDING_REVIEWERS}" SWARM_SECTION_BIN="$(section_bin retro)" python3 -I "${SWARM_HOME}/bin/lib/retro_report.py" "${tag}" "${day}" "${PROJECT_DIR}" "${BOARD}" \
    "${EVENTS_LOG}" "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" "${memory}" "${open}" || rc=$?
  rm -f "${open}"
  return "${rc}"
}

# moved <command> <where> <run> — a report folded into another (flow's sections, outcomes' recurring
# block): say where its numbers went, and the command, with the flags it reads, that prints them.
moved() {
  echo "swarm.sh $1 is now $2: swarm.sh $3"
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
