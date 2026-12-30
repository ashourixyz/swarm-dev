# shellcheck shell=bash
# diff_fixtures_large_board.sh — tests/speed_run.sh's fixtures for status --all and next on a board of
# 150 stories across 10 epics, most of them blocked. diff_fixtures_graph.sh's board has 26 stories, so a
# reader that starts one process per story adds 27 starts there, under the speed run's start-count floor
# of 50; here it adds 151, past both that floor and its 15% margin, and tests/speed_list.txt times both
# fixtures, so such a reader fails as MORE-STARTS. The wall-time margin alone does not fail it: status
# --all costs far more per story than one start. The board is no larger, as each story costs the speed
# job's runs time.
# The project has no origin and runs outside herdr, so no fixture makes a gh or herdr call: FX_CALLS
# names none. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

LARGE_BOARD_EPICS=10
LARGE_BOARD_STORIES_PER_EPIC=15

# large_board_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
large_board_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

# large_board <proj> — the board, and FX_ENV with an hour for the report's reads: a git repo with no
# commit, an empty config (merge = human), and epics lb-00 to lb-09, each active and each past the
# first waiting on the one before it. Epic <e>'s stories are lb-<e>-01 to lb-<e>-15: 01 is done, 02 is
# ready, and the other 13 are blocked, each for the reason its number picks:
#   ends in 3 or 8  on the story before it, still open
#   ends in 4       on 01, done, so only its epic's wait holds it
#   ends in 5       on story 02 of the epic before, open (lb-00's on its own 02)
#   ends in 6       on a hand step (operator:x)
#   ends in 7       on nothing: a step by hand
#   others          on the story before it and on 01
large_board() {
  local s="$1/docs/stories" ep="$1/docs/epics" e n slug prev epic before before_epic
  mkdir -p "$1/.claude/swarm" "$1/.swarm" "${s}" "${ep}"
  git -C "$1" init -q
  : > "$1/.claude/swarm/config"
  printf '# the board\n' > "${s}/README.md"
  for ((e = 0; e < LARGE_BOARD_EPICS; e++)); do
    printf -v epic 'lb-%02d' "${e}"
    printf -v before_epic 'lb-%02d' $((e > 0 ? e - 1 : 0))
    if [[ ${e} -eq 0 ]]; then large_board_item "${ep}" "${epic}" "status: active"
    else large_board_item "${ep}" "${epic}" "status: active" "depends_on: [${before_epic}]"; fi
    large_board_item "${s}" "${epic}-01" "status: done" "kind: code" "epic: ${epic}"
    large_board_item "${s}" "${epic}-02" "status: ready" "kind: code" "epic: ${epic}"
    for ((n = 3; n <= LARGE_BOARD_STORIES_PER_EPIC; n++)); do
      printf -v slug '%s-%02d' "${epic}" "${n}"
      printf -v prev '%s-%02d' "${epic}" $((n - 1))
      printf -v before '%s-02' "${before_epic}"
      case $((n % 10)) in
        3|8) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" "depends_on: [${prev}]" ;;
        4) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" "depends_on: [${epic}-01]" ;;
        5) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" "depends_on: [${before}]" ;;
        6) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" "depends_on: [operator:x]" ;;
        7) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" ;;
        *) large_board_item "${s}" "${slug}" "status: blocked" "kind: code" "epic: ${epic}" "depends_on: [${prev}, ${epic}-01]" ;;
      esac
    done
  done
  # An hour for the report's reads, so none is cut on a slow host and a run never differs by one.
  FX_ENV=(SWARM_REPORT_SECONDS=3600)
}

# The large board, status --all: a waiting row for each of its 130 blocked stories.
fx_status_large_board() {
  large_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" status --all)
}

# The large board, next: the step it names, read through the same graph.
fx_next_large_board() {
  large_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}
