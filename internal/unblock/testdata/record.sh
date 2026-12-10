# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bash's unblock and unblock --startable (bin/lib/board.sh), the
# bash the Go in unblock.go replaces. Run it from anywhere, with no argument:
# `bash internal/unblock/testdata/record.sh`.
#
# Each run builds a fresh fixture with project.sh, then runs bin/swarm.sh from outside, as a user runs
# it, from the fixture project's folder, which it finds the project by, with the fixture's gh stub
# first on PATH and none of the swarm's, the binary's or herdr's settings set. The runs:
#   unblock    swarm.sh unblock
#   gh-fail    swarm.sh unblock, with every gh call failing
#   epic       swarm.sh unblock --startable ep
#   backlog    swarm.sh unblock --startable --backlog
#   gone       swarm.sh unblock --startable gone, an epic with no file
# For each it writes rows <run> TAB <kind> TAB <fields>, each field Go-quoted without its quotes
# (\\ \" \t \n \r), as strconv.Unquote reads them:
#   exit    swarm.sh's exit code
#   out     one line it printed, in order
#   state   a story's slug and its board-state file after the run, whole
#   event   the target and the outcome (its ` ~~ ` tail cut) of each unblock line it added to events.tsv
# unblock_test.go reads the rows, so it needs no bash to compare, only to build the fixture.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
checkout="$(cd "${here}/../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run <name> <swarm.sh arg>... — one run, on a fresh fixture, and its rows.
run() {
  local name="$1" root="${tmp}/$1" rc=0 out l f v drop
  shift
  mkdir -p "${root}"
  bash "${here}/project.sh" "${root}"
  [[ "${name}" != gh-fail ]] || : > "${root}/bin/fail"
  drop=()
  for v in $(compgen -e); do case "${v}" in SWARM_*|SWARMDEV_*|HERDR_*) drop+=(-u "${v}") ;; esac; done
  out="$(cd "${root}/proj" && env ${drop[@]+"${drop[@]}"} \
    PATH="${root}/bin:${PATH}" bash "${checkout}/bin/swarm.sh" "$@")" || rc=$?
  printf '%s\texit\t%s\n' "${name}" "${rc}"
  while IFS= read -r l; do printf '%s\tout\t%s\n' "${name}" "$(q "${l}")"; done <<< "${out}"
  for f in "${root}/proj/.swarm/board-state/stories/"*; do
    [[ -f "${f}" ]] || continue
    printf '%s\tstate\t%s\t%s\n' "${name}" "${f##*/}" "$(q "$(cat "${f}")")"
  done
  awk -F'\t' -v n="${name}" '$2 == "unblock" { o = $5; i = index(o, " ~~ "); if (i) o = substr(o, 1, i - 1); print n "\tevent\t" $3 "\t" o }' \
    "${root}/proj/.swarm/events.tsv"
}

{
  run unblock unblock
  run gh-fail unblock
  run epic unblock --startable ep
  run backlog unblock --startable --backlog
  run gone unblock --startable gone
} > "${here}/expected.tsv"
