# shellcheck shell=bash
# diff_fixtures_retro.sh — tests/speed_run.sh's fixtures for swarm.sh retro. Each runs on
# diff_fixtures_cmds.sh's empty project, with a tagged commit, and makes no gh or herdr call, so
# FX_CALLS names none. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# The tag's commit date, so its day is the same in each run and on each tree.
RETRO_GIT_DATE="2026-11-19T12:00:00Z"

# retro's section runner over every .py section, with an open out-of-scope finding, an incident line
# and one memory note, so each section prints a line: the same output on a tree whose runner also runs
# Go sections, as no marker ships under bin/sections/retro/. Its second line names the tree's commit, which
# differs between two trees, so a sed masks it as <writer>; pipefail keeps retro's exit. The commit
# reads no user config, so no signer is asked.
fx_retro_sections() {
  diff_empty_project
  local P="${ROOT}/proj" M="${ROOT}/memory"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${RETRO_GIT_DATE}" GIT_COMMITTER_DATE="${RETRO_GIT_DATE}" \
    git -C "${P}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m one
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "${P}" tag v0.1.0
  printf '%s\n' $'2026-11-20\tdocs\to/r#1\tthe README names a gone flag\tdeclined\tcodex\tout-of-scope' > "${P}/.swarm/findings.tsv"
  printf '%s\n' $'2026-11-21T09:00:00Z\tincident\tconduct-e\t-\tstalled: no output for 30m' > "${P}/.swarm/events.tsv"
  mkdir -p "${M}"
  printf -- '---\nname: wait-on-ci\ndescription: wait on CI with wait-pr\nproject: swarm-dev\n---\n' > "${M}/wait-on-ci.md"
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'set -o pipefail; bash "$1" retro --since v0.1.0 --memory "$2" | sed "2s/^\(written by swarm.sh at \).*/\1<writer>/"' \
    _ "${TREE}/bin/swarm.sh" "${M}")
}
