# shellcheck shell=bash
# diff_fixtures_review_checklist.sh — tests/diff_run.sh's body fixtures for the fallback reviewer's
# checklist (review_checklist, bin/lib/build.sh) and the conductor a review agent tells when it stops
# (story_conductor). A base that ran them in bash, with awk, and a head that runs the binary's
# `_rule review-checklist` and `_story-conductor` must print the same lines. Each head runs the binary
# directly, with the frame set here, so tests/nopy_list.txt can bar awk, sed and perl for it: a run
# through swarm.sh starts awk at its start.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings
# shellcheck disable=SC2016 # each inner bash expands its own arguments

# REVIEW_CHECKLIST_BACKLOG: the backlog conductor's name both trees are given, as the name bash works out
# hashes the fixture root, which differs between the trees.
REVIEW_CHECKLIST_BACKLOG=conduct-backlog-fixed

# review_checklist_long <n> <char> — <char> written <n> times.
review_checklist_long() { local s="" i; for ((i = 0; i < $1; i++)); do s+="$2"; done; printf '%s' "${s}"; }

# review_checklist_project — diff_fixtures_cmds.sh's empty project with epic e, its story s and story
# fix-main-abc1234 with no epic, whose build pane w:p3 a builder's tab record names (so no conductor
# owns it), and story b with no epic. RC_P is the project's real path.
review_checklist_project() {
  diff_empty_project
  RC_P="$(cd "${ROOT}/proj" && pwd -P)"
  local b="${RC_P}/docs"
  mkdir -p "${b}/stories" "${b}/epics" "${RC_P}/.swarm/state"
  printf '%s\n' --- 'status: active' --- '' '# e' '' "(user, 2026-12-01) $(review_checklist_long 900 b)" \
    '' '**Done when:**' '- it holds (user, 2026-12-03)' > "${b}/epics/e.md"
  printf '%s\n' --- 'status: review' 'epic: e' --- '' '# s' '' 'Keep it (user, 2026-12-04).' '```' 'fenced (user, 2026-12-05)' \
    '```' 'span `(user, 2026-12-06)` only' "(user, 2026-12-07) $(review_checklist_long 1480 a)$(review_checklist_long 10 €)" \
    "(user, 2026-12-09) $(review_checklist_long 600 x)" '' \
    '**Done when:**' '- it holds (user, 2026-12-08)' > "${b}/stories/s.md"
  printf '%s\n' --- 'status: review' --- '' '# b' > "${b}/stories/b.md"
  printf '%s\n' --- 'status: review' --- '' '# f' > "${b}/stories/fix-main-abc1234.md"
  echo "w:p3 builder-x" > "${RC_P}/.swarm/state/builder-tab"
  printf '2026-10-28T10:00:00Z\tstory\tfix-main-abc1234\tw:p3\tok\n' > "${RC_P}/.swarm/events.tsv"
}

# The checklist for story s of epic e: decisions in a fence and a code span (none counted), one in s's
# Done when (not counted) and one in e's (counted), one over 1,500 bytes cut inside a 3-byte character,
# and the rest past 2,000 bytes across the two files, left out with the line that names both.
fx_review_checklist_body() {
  review_checklist_project
  FX_EXPECT="2 more decisions are left out of this brief (past 2000 bytes): read docs/stories/s.md, docs/epics/e.md."
  if [[ ! -f "${TREE}/internal/brief/scope.go" ]]; then
    FX_CMD=(bash -c 'PROJECT_DIR="$2"; BOARD="$2/docs"; STATE_DIR="$2/.swarm/state"
      . "$1/bin/lib/board.sh" && . "$1/bin/lib/build.sh" && review_checklist "$3"' _ "${TREE}" "${RC_P}" "${RC_P}/docs/stories/s.md")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${RC_P}" "SWARMDEV_BOARD=${RC_P}/docs")
  FX_CMD=("$(reader_plugin_bin)" _rule review-checklist "${RC_P}/docs/stories/s.md")
}

# The conductors of story s (epic e's), b (the backlog's) and fix-main-abc1234 (the backlog's, as no
# conductor started its build), one line each.
fx_story_conductor_body() {
  review_checklist_project
  FX_EXPECT="fix-main-abc1234 ${REVIEW_CHECKLIST_BACKLOG}"
  if [[ ! -f "${TREE}/bin/ported/_story-conductor" ]]; then
    # bash's story_conductor, with the libraries sourced as tests/review_handoff_gaps_test.sh's harness
    # does, and conductor_name giving the fixed backlog name.
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; BOARD="$2/docs"; STATE_DIR="$2/.swarm/state"; bin="$3"; rc_backlog="$4"
      DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; PROJECT_BRIEF="${PROJECT_DIR}/.claude/swarm/brief.md"; AGENT_NAME_MAX=32
      die() { echo "swarm: $*" >&2; exit 1; }; event_fields() { :; }; agent_name() { printf "%s" "$1"; }; board_rel() { echo docs/; }
      for f in agents reports build board merge lifecycle binary; do . "${SWARM_HOME}/bin/lib/${f}.sh"; done
      BINARY_EXE_PATH="${bin}"
      conductor_name() { if [[ "$1" == backlog ]]; then echo "${rc_backlog}"; else echo "conduct-$1"; fi; }
      for s in s b fix-main-abc1234; do echo "${s} $(story_conductor "${s}")"; done' _ \
      "${TREE}" "${RC_P}" "$(reader_plugin_bin)" "${REVIEW_CHECKLIST_BACKLOG}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${RC_P}" "SWARMDEV_BOARD=${RC_P}/docs"
    "SWARMDEV_BACKLOG_CONDUCTOR=${REVIEW_CHECKLIST_BACKLOG}")
  FX_CMD=(bash -c 'for s in s b fix-main-abc1234; do echo "${s} $("$1" _story-conductor "${s}")"; done' _ "$(reader_plugin_bin)")
}
