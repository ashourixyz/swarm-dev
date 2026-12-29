# shellcheck shell=bash
# diff_fixtures_moved.sh — tests/diff_run.sh's fixtures for swarm.sh cost, features and review-yield,
# the reports folded into flow, which each print one line naming the flow section that holds its
# numbers, and for lessons, folded into outcomes' recurring block, which prints that line too. The
# binary's moved entries print it on a tree with bin/ported/cost (bin/ported/lessons for lessons), and
# bin/swarm.sh's moved() on an older one. Each runs on diff_fixtures_cmds.sh's empty project and makes no gh or herdr
# call, so FX_CALLS names none. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# MOVED_NAMES: the three commands, in the order each run makes them.
MOVED_NAMES=(cost review-yield features)

# MOVED_CMD: fx_moved's run, the tree's swarm.sh as $1: each name with no argument and then with
# flow's --since, printing its output and its exit status, so a name that stops ignoring an argument
# shows. Then lessons with no argument, with --all and with x, which it refuses. Builtins only between
# the runs.
# shellcheck disable=SC2016 # the inner bash expands its own variables
MOVED_CMD='s="$1"; shift
for n in "$@"; do
  for args in "" "--since 2026-01-01"; do
    echo "== ${n} ${args}"
    bash "${s}" "${n}" ${args} 2>&1 && echo "exit=0" || echo "exit=$?"
  done
done
for args in "" "--all" "x"; do
  echo "== lessons ${args}"
  bash "${s}" lessons ${args} 2>&1 && echo "exit=0" || echo "exit=$?"
done'

# Each name through swarm.sh, with and without an argument.
fx_moved() {
  diff_empty_project
  FX_CMD=(bash -c "${MOVED_CMD}" _ "${TREE}/bin/swarm.sh" "${MOVED_NAMES[@]}")
}

# moved_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# Run in the fixture's build, which keeps the real programs.
# shellcheck disable=SC2016 # the inner bash expands $1
moved_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# MOVED_BODY_CMD: fx_moved_body's run: $1 is how a name runs (bash for swarm.sh, or bin), then a
# program and a name for each run, so the argv shows each name after what runs it. Each name's output
# and exit status, in turn, then every output on one line, which only a run
# where each command printed its own can hold. A run through the binary sets SWARM_GH_VIA as
# swarm.sh would for that name. Builtins only between the runs.
# shellcheck disable=SC2016 # the inner bash expands its own variables
MOVED_BODY_CMD='how="$1"; shift
all=""
while [ $# -gt 0 ]; do run="$1" n="$2"; shift 2
  if [ "${how}" = bin ]; then out="$(SWARM_GH_VIA="swarm.sh ${n}" "${run}" "${n}")"; else out="$(bash "${run}" "${n}")"; fi
  rc=$?; printf "%s\n" "${out}"; echo "exit=${rc}"
  all="${all:+${all} | }${out}"
done
printf "all: %s\n" "${all}"'

# The body: the three in turn. A tree with bin/ported/cost runs the tree's binary directly, with the
# frame bin/swarm.sh's binary_run hands it and the PATH and gh shim settings swarm.sh exports, never
# through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so
# tests/nopy_list.txt can bar awk, sed and perl for it. An older tree runs `swarm.sh <name>`, the bash.
# Both trees run the same names, so stdout, stderr, exit, files and calls are all compared.
fx_moved_body() {
  local p n run runs=()
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_CALLS=()
  # As nopy_test.sh reads the kept stdout.
  FX_EXPECT="all: swarm.sh cost is now flow's cost section: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD]"
  FX_EXPECT+=" | swarm.sh review-yield is now flow's reviewers section: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>]"
  FX_EXPECT+=" | swarm.sh features is now flow's features section: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD]"
  run="${TREE}/bin/swarm.sh"; ! tree_runs "${TREE}" cost || run="$(moved_bin)"
  for n in "${MOVED_NAMES[@]}"; do runs+=("${run}" "${n}"); done
  if tree_runs "${TREE}" cost; then
    FX_ENV=("PATH=${TREE}/bin/gh-shim:${PATH}" "SWARM_GH_LOG=${p}/.swarm/gh-calls.tsv"
      "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
      "SWARMDEV_BOARD_IN_REPO=1" "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=")
    FX_CMD=(bash -c "${MOVED_BODY_CMD}" _ bin "${runs[@]}")
  else
    FX_CMD=(bash -c "${MOVED_BODY_CMD}" _ bash "${runs[@]}")
  fi
}

# The body of lessons, as fx_moved_body's is of the three: a tree with bin/ported/lessons runs the
# tree's binary directly as `lessons`, with the same frame and settings, and an older tree runs
# `swarm.sh lessons`, the bash. Both trees run the same command, so nothing is dropped from the compare.
fx_lessons_body() {
  local p
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_CALLS=()
  # As nopy_test.sh reads the kept stdout.
  FX_EXPECT="swarm.sh lessons is now outcomes' recurring block: swarm.sh outcomes [--since YYYY-MM-DD]"
  if tree_runs "${TREE}" lessons; then
    FX_ENV=("PATH=${TREE}/bin/gh-shim:${PATH}" "SWARM_GH_LOG=${p}/.swarm/gh-calls.tsv"
      "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
      "SWARMDEV_BOARD_IN_REPO=1" "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=")
    FX_CMD=(bash -c "${MOVED_BODY_CMD}" _ bin "$(moved_bin)" lessons)
  else
    FX_CMD=(bash -c "${MOVED_BODY_CMD}" _ bash "${TREE}/bin/swarm.sh" lessons)
  fi
}
