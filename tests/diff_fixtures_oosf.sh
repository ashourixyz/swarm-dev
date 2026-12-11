# shellcheck shell=bash
# diff_fixtures_oosf.sh — tests/diff_run.sh's fixtures for the two commands that list the open
# out-of-scope and deferred findings: next's idle block (fx_oosf_next) and retro's findings section
# (fx_oosf_retro), over the same findings.tsv rows. oosf_rows says which rule each row reaches.
# The rows are dated from the real day: bash's idle window reads the real clock, and SWARM_DASH_NOW does
# not move it. TZ=UTC makes every local day the day the rows name.
# Neither project has an origin, so neither command makes a gh or herdr call: FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The text a story on the board carries, and the text a story on another branch carries.
OOSF_BOARD_TEXT="a story on the board carries this"
OOSF_BRANCH_TEXT="a story on another branch carries this"

# oosf_ago <n> — the day n days before today, YYYY-MM-DD, in UTC.
oosf_ago() { TZ=UTC date -v-"$1"d +%F 2>/dev/null || TZ=UTC date -d "$1 days ago" +%F; }

# oosf_rows — findings.tsv rows (date, kind, pr, text, outcome, reviewer, then a decline's reason), one
# for each rule of the list, oldest first. Six stay open, so next's cut to IDLE_CANDIDATES (5) leaves out
# the oldest open one; retro lists all six. The two a story drops are the newest, so next would show them
# were they open.
oosf_rows() {
  local T=$'\t'
  # Open, and the one next's cut leaves out.
  echo "$(oosf_ago 12)${T}docs${T}o/r#1${T}the oldest open one${T}declined${T}codex${T}out-of-scope"
  # Open: fixed first, then declined, so its newest row is the decline.
  echo "$(oosf_ago 11)${T}docs${T}o/r#2${T}fixed then declined${T}fixed${T}codex"
  echo "$(oosf_ago 10)${T}docs${T}o/r#2${T}fixed then declined${T}declined${T}codex${T}out-of-scope"
  # Closed: a later fixed row.
  echo "$(oosf_ago 10)${T}style${T}o/r#3${T}a later fix closes this${T}declined${T}codex${T}out-of-scope"
  echo "$(oosf_ago 9)${T}style${T}o/r#3${T}a later fix closes this${T}fixed${T}codex"
  # Out of next's 30-day window, and before retro_scene's tag.
  echo "$(oosf_ago 40)${T}docs${T}o/r#4${T}older than the idle window${T}declined${T}codex${T}out-of-scope"
  # Open: a deferred one, then three more out-of-scope ones.
  echo "$(oosf_ago 8)${T}test-gap${T}o/r#5${T}no test for the empty file${T}declined${T}code-review${T}deferred"
  echo "$(oosf_ago 7)${T}docs${T}o/r#6${T}open three${T}declined${T}codex${T}out-of-scope"
  echo "$(oosf_ago 6)${T}docs${T}o/r#7${T}open two${T}declined${T}codex${T}out-of-scope"
  echo "$(oosf_ago 5)${T}docs${T}o/r#8${T}open one${T}declined${T}codex${T}out-of-scope"
  # Dropped by a story: one on the board, and one another branch added since the finding's day.
  echo "$(oosf_ago 3)${T}docs${T}o/r#9${T}${OOSF_BOARD_TEXT}${T}declined${T}codex${T}out-of-scope"
  echo "$(oosf_ago 3)${T}docs${T}o/r#10${T}${OOSF_BRANCH_TEXT}${T}declined${T}codex${T}deferred"
}

# oosf_board <project> — on main, a later story that carries OOSF_BOARD_TEXT (so no story is buildable),
# committed twenty days ago, before that finding's day, so only the board read drops it; on branch
# oosf-other, a story that carries OOSF_BRANCH_TEXT, committed two days ago, after that finding's day.
# main is checked out again at the end.
oosf_board() {
  local P="$1" S="$1/docs/stories"
  mkdir -p "${S}"
  [[ -f "${S}/README.md" ]] || printf '# the board\n' > "${S}/README.md"
  printf -- '---\nkind: code\nstatus: later\n---\n\n# Carry it\n\nFix it: %s.\n' "${OOSF_BOARD_TEXT}" > "${S}/carry-it.md"
  rl_git "$(oosf_ago 20)T12:00:00Z" -C "${P}" add docs
  rl_git "$(oosf_ago 20)T12:00:00Z" -C "${P}" commit -q -m "carry a finding"
  rl_git "$(oosf_ago 2)T12:00:00Z" -C "${P}" switch -q -c oosf-other
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# Other\n\nFix it: %s.\n' "${OOSF_BRANCH_TEXT}" > "${S}/other.md"
  rl_git "$(oosf_ago 2)T12:00:00Z" -C "${P}" add docs
  rl_git "$(oosf_ago 2)T12:00:00Z" -C "${P}" commit -q -m "carry a finding on a branch"
  rl_git "$(oosf_ago 2)T12:00:00Z" -C "${P}" switch -q main
}

# next over a board with no story to build (gate, for the later story): its idle block lists the five
# newest open findings, each "  <reason> finding: <line>".
fx_oosf_next() {
  diff_empty_project
  local P="${ROOT}/proj"
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  oosf_board "${P}"
  oosf_rows > "${P}/.swarm/findings.tsv"
  FX_ENV=(TZ=UTC)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# retro --since v0.1.0 over retro_scene with the same rows and stories: its findings section lists every
# open one since the tag, retro_scene's own among them. A sed keeps only that section; pipefail keeps
# retro's exit.
fx_oosf_retro() {
  retro_scene
  local P="${ROOT}/proj"
  oosf_board "${P}"
  rl_origin
  oosf_rows >> "${P}/.swarm/findings.tsv"
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${RL_NOW}")
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'set -o pipefail; bash "$1" retro --since v0.1.0 --memory "$2" | sed -n "/^## findings$/,/^$/p"' \
    _ "${TREE}/bin/swarm.sh" "${ROOT}/memory")
}
