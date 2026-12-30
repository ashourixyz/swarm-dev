# shellcheck shell=bash
# diff_fixtures_retro_cmd.sh — tests/speed_run.sh's fixtures for swarm.sh retro's own rules, in
# internal/retro (retro_report in bin/lib/reports.sh on an older tree), which the list fixtures skip as
# they pass --since and --memory: the default tag, the stops, the writer line and the default memory
# folder, then the whole command with nothing masked. Each builds on
# diff_fixtures_retro_lists.sh's rl_project or retro_scene, and none makes a gh or herdr call, so
# FX_CALLS names none. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# The commit only a side branch holds, after the merge, for its own tag.
RC_SIDE_DATE="2026-11-23T12:00:00Z"
# The local-day fixture's tag commit: 2026-11-18 in its committer's +13:00, and 2026-11-17 in UTC.
RC_LOCAL_DATE="2026-11-18T01:00:00+13:00"
# The locale the memory folder's name is made in: bash turns each character outside A-Za-z0-9 into one
# -, and under C a two-byte letter is two characters. C.UTF-8 is on macOS and on Linux both.
RC_LOCALE=C.UTF-8
# The plugin copy's version, written by the fixture, so a release that bumps the tree's own version
# leaves the writer line as it was.
RC_COPY_VERSION=9.8.7

# The default tag: no --since. main holds v0.1.0 and v0.10.0 at the first commit (2026-11-19), and
# v0.9.0 and v1.0.0-rc1 at the merge (2026-11-22); v0.11.0 is on a side branch only. So the newest
# v<x.y.z> tag on origin/HEAD's branch, compared by number, is v0.10.0: compared as text it would be
# v0.9.0, the pre-release is no v<x.y.z>, and v0.11.0 is not on the branch.
fx_retro_default_tag() {
  retro_scene
  local P="${ROOT}/proj"
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.10.0 v0.1.0
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.9.0 main
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v1.0.0-rc1 main
  rl_git "${RC_SIDE_DATE}" -C "${P}" switch -q -c side
  rl_git "${RC_SIDE_DATE}" -C "${P}" commit -q --allow-empty -m side
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.11.0
  rl_git "${RL_TAG_DATE}" -C "${P}" switch -q main
  rl_run
  FX_EXPECT="## recurring"
}
