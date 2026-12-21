# shellcheck shell=bash
# diff_fixtures_review_brief.sh — tests/diff_run.sh's fixtures for `swarm.sh _review-brief` (review_brief,
# bin/lib/build.sh), one per input that changes a line of the brief and that diff_fixtures_rules.sh's
# fx_rules_review_* fixtures leave at its default: a stacked build (review_stack_note), codex = off with
# codex_minutes set (internal/review's BotGate), a risk: high story under codex on (codex_loop_gate's skip
# stop), a fix-main story whose owning conductor is on record (story_conductor), a story with a repo: line
# (the findings call) and a project path with a space and an apostrophe (the %q-quoted swarm.sh prefix).
# Each reuses that file's rules_project and rules_review, so each brief is round 1's of story s's PR,
# CALLERS_PR, at its head on base main, on stdout. A base and a head that port review_brief must give
# the same brief, byte for byte.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# rb_story_line <line> — add <line> to story s's front matter, after the commit, so the head the brief
# names is rules_review's.
rb_story_line() {
  sed -i.bak "s/^status: review$/&\\
$1/" "${P}/docs/stories/s.md" && rm "${P}/docs/stories/s.md.bak"
}

# A build stacked on story p: its stacked event `ok (on p)`, then its ok story line, so review_stack_note
# names p and its branch.
fx_review_brief_stacked() {
  rules_review 1
  mkdir -p "${P}/.swarm"
  printf '2026-12-01T00:00:00Z\tstacked\ts\tw:9\tok (on p)\n2026-12-01T00:05:00Z\tstory\ts\tw:9\tok\n' \
    > "${P}/.swarm/events.tsv"
}

# codex = off with codex_minutes set: the bot gate's wait is that many minutes.
fx_review_brief_codex_minutes() { rules_review 1 "codex = off" "codex_minutes = 7"; }

# A risk: high story under codex on: codex_loop_gate's `codex skipped:` line passes only beside a clean run
# or a fallback's review, and stops the agent otherwise.
fx_review_brief_risk_high() { rules_review 1; rb_story_line "risk: high"; }

# A fix-main story whose build conduct-e started (its ok story line's pane, w:3, named conduct-e in a tab
# record): its stop note goes to conduct-e, not the backlog's conductor, whose name a hash of the path
# ends in.
fx_review_brief_fix_main() {
  rules_review 1
  sed -i.bak '/^epic: e$/d' "${P}/docs/stories/s.md" && rm "${P}/docs/stories/s.md.bak"
  mv "${P}/docs/stories/s.md" "${P}/docs/stories/fix-main-abc1234.md"
  mkdir -p "${P}/.swarm/state"
  printf '2026-12-01T00:00:00Z\tstory\tfix-main-abc1234\tw:3\tok\n' > "${P}/.swarm/events.tsv"
  printf 'w:3 conduct-e\n' > "${P}/.swarm/state/w"
  FX_CMD[3]=fix-main-abc1234
}

# A story in another repo: the green step's findings call names that repo, not the project's.
fx_review_brief_repo() { rules_review 1; rb_story_line "repo: other"; }

# A project path with a space and an apostrophe: each swarm.sh call in the brief is %q-quoted.
fx_review_brief_space() {
  rules_project review code
  local q="${ROOT}/my proj's"
  mv "${P}" "${q}"
  P="${q}" FX_CWD="${q}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _review-brief s "${CALLERS_PR}" main "${P}/.swarm/reviews/s.md"
    "$(git -C "${P}" rev-parse HEAD)" 1)
}
