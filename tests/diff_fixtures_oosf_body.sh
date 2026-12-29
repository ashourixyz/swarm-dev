# shellcheck shell=bash
# diff_fixtures_oosf_body.sh — tests/diff_run.sh's fixture for the out-of-scope findings: what bash's
# out_of_scope_findings (bin/lib/reports.sh) prints, which next's idle lines offer and retro lists. A
# tree with the binary's _out-of-scope-findings entry (its marker under bin/ported/) runs the binary
# directly, with the frame bin/swarm.sh would hand it set by the fixture, so the run starts nothing but
# the binary and its git. An older tree runs its own bash function: a bash -c that evals the function's
# lines, from its IDLE_FINDING_DAYS line to its end, out of that tree's bin/lib/reports.sh, with the
# frame's values set. Both read the findings from a named day, so neither reads the clock. It makes no
# gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# OOSF_DAY: the day the fixture's findings are read from.
OOSF_DAY=2026-11-10

# oosf_git <date> <args>... — git in the fixture's project at <date>, with a fixed author and no
# signing or hooks.
oosf_git() {
  local date="$1"; shift
  GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t \
    GIT_AUTHOR_DATE="${date}" GIT_COMMITTER_DATE="${date}" \
    git -C "${P}" -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"
}

# oosf_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's.
# shellcheck disable=SC2016 # the inner bash expands $1
oosf_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# oosf_row <field>... — one findings.tsv row of its fields.
oosf_row() {
  local IFS=$'\t'
  printf '%s\n' "$*" >> "${P}/.swarm/findings.tsv"
}

# A board in its project's git repo, with branch early adding a story before the day and branch late
# adding one after it, neither on disk. Of the findings from the day on: a decline a later fixed row
# picked up, one the late branch's story carries and one a story on the board carries are dropped; a
# row before the day and one declined for another reason are left out; the early branch's text, the
# follow-up and an empty text (which bash's read shifts, so its line is its pr part, a tab and
# nothing) are kept, newest first, and exit 0. Its FX_EXPECT is the follow-up's line.
fx_oosf_body() {
  P="${ROOT}/proj"
  local bin
  mkdir -p "${P}/board/stories" "${P}/.swarm"
  printf '# Stories\n' > "${P}/board/stories/README.md"
  oosf_git 2026-11-01T12:00:00Z init -q -b main
  oosf_git 2026-11-01T12:00:00Z add -A
  oosf_git 2026-11-01T12:00:00Z commit -qm start
  oosf_git 2026-11-02T12:00:00Z checkout -qb early
  printf '# The added before text\n' > "${P}/board/stories/early.md"
  oosf_git 2026-11-02T12:00:00Z add -A
  oosf_git 2026-11-02T12:00:00Z commit -qm early
  oosf_git 2026-11-20T12:00:00Z checkout -qb late main
  printf '# The added since text\n' > "${P}/board/stories/late.md"
  oosf_git 2026-11-20T12:00:00Z add -A
  oosf_git 2026-11-20T12:00:00Z commit -qm late
  oosf_git 2026-11-20T12:00:00Z checkout -q main
  printf -- '---\nstatus: later\n---\n\n# Follow up the board text\n' > "${P}/board/stories/s.md"
  oosf_row 2026-11-09 k o/r#1 "before the day" declined codex deferred
  oosf_row 2026-11-11 k o/r#2 "picked up" declined codex deferred
  oosf_row 2026-11-12 k o/r#2 "picked up" fixed codex
  oosf_row 2026-11-12 k o/r#3 "added since" declined codex deferred 2
  oosf_row 2026-11-12 k o/r#4 "added before" declined codex out-of-scope "" "not this PR's"
  oosf_row 2026-11-13 k o/r#5 "board text" declined codex deferred
  oosf_row 2026-11-13 k o/r#6 "another reason" declined codex wrong
  oosf_row 2026-11-14 k2 https://github.com/o/r/pull/7 "the follow-up" declined fallback out-of-scope
  oosf_row 2026-11-15 k o/r#8 "" declined codex deferred
  FX_EXPECT="$(printf 'out-of-scope\t2026-11-14 k2 https://github.com/o/r/pull/7: the follow-up')"
  FX_CALLS=()
  if tree_runs "${TREE}" _out-of-scope-findings; then
    bin="$(oosf_bin)"
    FX_ENV=("SWARMDEV_PROJECT=${P}" "SWARMDEV_BOARD=${P}/board")
    FX_CMD=("${bin}" _out-of-scope-findings "${P}/.swarm/findings.tsv" "${OOSF_DAY}")
  else
    # shellcheck disable=SC2016 # the bash -c expands its own arguments
    FX_CMD=(bash -c 'die() { echo "swarm: $*" >&2; exit 1; }
      BOARD="$2" PROJECT_DIR="$3" FINDINGS_LOG_NAME=findings.tsv
      eval "$(sed -n "/^IDLE_FINDING_DAYS=/,/^}/p" "$1/bin/lib/reports.sh")"
      out_of_scope_findings "$4"' _ "${TREE}" "${P}/board" "${P}" "${OOSF_DAY}")
  fi
}
