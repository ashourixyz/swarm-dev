# shellcheck shell=bash
# diff_fixtures_review_brief.sh — tests/diff_run.sh's fixtures for `swarm.sh _review-brief` (internal/brief's
# ReviewBrief), one per input that changes a line of the brief and that diff_fixtures_rules.sh's
# fx_rules_review_* fixtures leave at its default: a stacked build (review_stack_note), codex = off with
# codex_minutes set (internal/review's BotGate), a risk: high story under codex on (codex_loop_gate's skip
# stop), a fix-main story whose owning conductor is on record (story_conductor), a story with a repo: line
# (the findings call) and a project path with a space and an apostrophe (the %q-quoted swarm.sh prefix).
# Each reuses that file's rules_project and rules_review, so each brief is round 1's of story s's PR,
# CALLERS_PR, at its head on base main, on stdout. A base and a head that port the bash brief must give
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

# REVIEW_BRIEF_BACKLOG: the backlog conductor's name both sides of fx_review_brief_body hand over, as
# conductor_name backlog would give it.
REVIEW_BRIEF_BACKLOG=conduct-backlog-fixed
# REVIEW_BRIEF_STACK_LINE: the stack note fx_review_brief_body's brief holds, nopy_test.sh's FX_EXPECT.
REVIEW_BRIEF_STACK_LINE="This story is stacked on p: their branches (origin/story/p) are in its diff against origin/main, but their code is not this story's. Leave it out of everything you write: it is neither a finding nor out of scope."

# The body: the review brief of fix-main-abc1234, a fix-main story stacked on p whose build no conductor on
# record started, under codex = off with escalate_ladder set, so its stack note, bot gate, ladder lines and
# conductor (the backlog's, which Conductor names for a fix-main story with no owner on record) are each the
# branch off the default. fx_review_brief_fix_main covers an owner on record: its agent fields are read
# through the bash bridge (_next-reads), which starts awk. A tree with bin/ported/_review-brief runs its binary
# straight, with the frame set here, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl for it. An older tree runs its own bash
# review_brief, sourced from bin/lib with bin/swarm.sh's agent_name and story_items, the same frame as bash globals and
# conductor_name giving the backlog's name above. Once the entry is on main every base has the marker,
# so that side runs only on the PR that ported it.
fx_review_brief_body() {
  local p head bin f="fix-main-abc1234"
  rules_review 1
  sed -i.bak '/^epic: e$/d' "${P}/docs/stories/s.md" && rm "${P}/docs/stories/s.md.bak"
  mv "${P}/docs/stories/s.md" "${P}/docs/stories/${f}.md"
  mkdir -p "${P}/.swarm"
  printf '2026-12-01T00:00:00Z\tstacked\t%s\tw:3\tok (on p)\n2026-12-01T00:05:00Z\tstory\t%s\tw:3\tok\n' "${f}" "${f}" \
    > "${P}/.swarm/events.tsv"
  p="$(cd "${P}" && pwd -P)"
  head="$(git -C "${P}" rev-parse HEAD)"
  bin="$(reader_plugin_bin)"
  FX_EXPECT="${REVIEW_BRIEF_STACK_LINE}"
  FX_CALLS=()
  if [[ ! -f "${TREE}/bin/ported/_review-brief" ]]; then
    # The tree's own agent_name and story_items: a one-line function is its line alone, any other runs to its }.
    awk '/^AGENT_NAME_MAX=/ { print } /^(agent_name|story_items)\(\) \{/ { on = 1; if (/\}$/) { print; on = 0; next } } on { print } on && /^}/ { on = 0 }' \
      "${TREE}/bin/swarm.sh" > "${ROOT}/name.sh"
    # shellcheck disable=SC2016 # the inner bash expands its own names
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; BOARD="$2/docs"; STATE_DIR="$2/.swarm/state"; rb_backlog="$4"
      DIE_FILE=""; DIE_LEVEL=-1; BOARD_IN_REPO=1; PROJECT_BRIEF="$2/.claude/swarm/brief.md"
      CONFIG_KEYS="codex codex_minutes escalate_ladder"; CFG_codex=off; CFG_codex_minutes=10; CFG_escalate_ladder=sonnet,opus
      SRC_codex=config; SRC_codex_minutes=default; SRC_escalate_ladder=config
      die() { echo "swarm: $*" >&2; exit 1; }; event_fields() { :; }; board_rel() { echo docs/; }
      for f in agents reports build board merge lifecycle binary; do . "$1/bin/lib/${f}.sh"; done
      . "$5"; BINARY_EXE_PATH="$3"
      conductor_name() { if [[ "$1" == backlog ]]; then echo "${rb_backlog}"; else agent_name "conduct-$1"; fi; }
      review_brief "$6" "$7" main "$8" "$9" 1' _ "${TREE}" "${p}" "${bin}" "${REVIEW_BRIEF_BACKLOG}" "${ROOT}/name.sh" \
      "${f}" "${CALLERS_PR}" "${p}/.swarm/reviews/${f}.md" "${head}")
    return 0
  fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BACKLOG_CONDUCTOR=${REVIEW_BRIEF_BACKLOG}"
    "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv" "SWARMDEV_FINDINGS_LOG=${p}/.swarm/findings.tsv" SWARMDEV_CAP_ROUND=2
    SWARMDEV_MERGE_CI_SECONDS=1800 SWARMDEV_MERGE_BASE_ROUNDS=3 "SWARMDEV_PROJECT_BRIEF=${p}/.claude/swarm/brief.md"
    SWARMDEV_CFG_codex=off SWARMDEV_CFG_codex_minutes=10 "SWARMDEV_CFG_escalate_ladder=sonnet,opus")
  FX_CMD=("${bin}" _review-brief "${f}" "${CALLERS_PR}" main "${p}/.swarm/reviews/${f}.md" "${head}" 1)
}
