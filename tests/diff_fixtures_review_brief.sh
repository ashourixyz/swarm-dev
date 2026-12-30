# shellcheck shell=bash
# diff_fixtures_review_brief.sh — tests/speed_run.sh's fixtures for `swarm.sh _review-brief` (internal/brief's
# ReviewBrief), one per input that changes a line of the brief and that diff_fixtures_rules.sh's
# fx_rules_review_* fixtures leave at its default: a stacked build (review_stack_note), codex = off with
# codex_minutes set (internal/review's BotGate), a risk: high story under codex on (codex_loop_gate's skip
# stop), a fix-main story whose owning conductor is on record (story_conductor), a story with a repo: line
# (the findings call) and a project path with a space and an apostrophe (the %q-quoted swarm.sh prefix).
# Each reuses that file's rules_project and rules_review, so each brief is round 1's of story s's PR,
# CALLERS_PR, at its head on base main, on stdout. A base and a head that port the bash brief must give
# the same brief, byte for byte.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# Add <line> to story s's front matter, after the commit, so the head the brief
# names is rules_review's.

# A build stacked on story p: its stacked event `ok (on p)`, then its ok story line, so review_stack_note
# names p and its branch.
fx_review_brief_stacked() {
  rules_review 1
  mkdir -p "${P}/.swarm"
  printf '2026-12-01T00:00:00Z\tstacked\ts\tw:9\tok (on p)\n2026-12-01T00:05:00Z\tstory\ts\tw:9\tok\n' \
    > "${P}/.swarm/events.tsv"
}

# REVIEW_BRIEF_BACKLOG: the backlog conductor's name both sides hand over, as
# conductor_name backlog would give it.
REVIEW_BRIEF_BACKLOG=conduct-backlog-fixed
# REVIEW_BRIEF_STACK_LINE: the stack note the brief holds, nopy_test.sh's FX_EXPECT.
REVIEW_BRIEF_STACK_LINE="This story is stacked on p: their branches (origin/story/p) are in its diff against origin/main, but their code is not this story's. Leave it out of everything you write: it is neither a finding nor out of scope."
