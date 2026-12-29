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

# The finished GitHub records outcomes and flow read (internal/ghcache); SWARM_GH_CACHE set empty
# turns it off, and outcomes' cache of finished stories' PRs (.swarm/outcomes-prs.tsv) with it.
# GH_FRESH set reads neither, and writes what gh answers over them. Nothing in bash sets it now: board.sh
# takes it as SWARM_GH_FRESH's default, and flow --no-cache sets SWARM_GH_FRESH in Go (internal/flow).
# shellcheck disable=SC2034 # board.sh and binary.sh (the frame) read it
GH_CACHE="${SWARM_GH_CACHE-${PROJECT_DIR}/.swarm/gh-cache}"
# shellcheck disable=SC2034 # board.sh reads it
GH_FRESH=""
