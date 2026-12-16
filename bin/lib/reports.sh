# shellcheck shell=bash

# The outer loop: every review finding someone fixed is logged by kind, so a kind that keeps coming
# back across PRs (outcomes' recurring block) gets a check story.
# shellcheck disable=SC2034 # binary.sh (the frame) and other files read it
FINDINGS_LOG_NAME="findings.tsv"
# Who can raise a finding (log-finding --reviewer); ci is a PR review bot, check-run notes or
# code-scanning alerts (swarm.sh findings). fallback is the agent codex-review starts in codex's place
# on a usage or rate limit, an unreachable codex or a timeout (fallback_reviewer). skeptic and critic are the plan reviewers, and split-critic
# the check on a large epic's split into child epics, all logging on a board PR; escaped is a defect
# a later fix found in merged work, logged against the original PR. A row logged without --reviewer
# says unknown. The reports read this list as SWARM_FINDING_REVIEWERS, and log-finding's Go
# (internal/logfinding) reads it from the frame (bin/lib/binary.sh's binary_run).
# A new reviewer a conductor logs also needs its line in finding_rule's mapping and in the story arm
# of commands/swarm.md, which tell whoever logs a finding which value names which reviewer.
# shellcheck disable=SC2034 # binary.sh (the frame) and other files read it
FINDING_REVIEWERS="codex fallback code-review ci conductor lead skeptic critic split-critic escaped"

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
