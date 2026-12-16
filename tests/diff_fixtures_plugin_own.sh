# shellcheck shell=bash
# diff_fixtures_plugin_own.sh — tests/diff_run.sh's body fixture for plugin_own (bin/lib/merge.sh): the
# binary's _reader plugin-own, run on the tree's binary directly (reader_plugin_bin, in
# diff_fixtures_plugin.sh) over a plugin.json the fixture writes. merge --release reads plugin_own's
# answer in diff_fixtures_release_gates.sh's patch fixtures. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: _reader plugin-own for the repo plugin.json names with its owner in upper case (own), a
# foreign repo (foreign), and the own repo under a plugin.json with no repository (foreign). Each runs
# as the tree's binary with the frame set here, never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar awk, sed, perl and tr for
# it. It prints nothing, and exits 1 when an answer is not the one named. A tree with no
# cmd/swarm/reader_plugin_own.go runs nothing, so both trees match and the run shows only whether the
# form starts a program it must not.
fx_reader_plugin_own_body() {
  local p
  diff_empty_project
  if [[ ! -f "${TREE}/cmd/swarm/reader_plugin_own.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${ROOT}/own/.claude-plugin" "${ROOT}/none/.claude-plugin"
  echo '{"name": "swarm-dev", "version": "1.0.0", "repository": "https://github.com/acme/widgets"}' > "${ROOT}/own/.claude-plugin/plugin.json"
  echo '{"name": "swarm-dev", "version": "1.0.0"}' > "${ROOT}/none/.claude-plugin/plugin.json"
  FX_ENV=("SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'own() { [ "$(SWARMDEV_HOME="$2" "$1" _reader plugin-own "" - 0 "$3" -- 2> /dev/null)" = "$4" ]; }
    own "$1" "$2/own" ACME/widgets own && own "$1" "$2/own" o/r foreign && own "$1" "$2/none" acme/widgets foreign' \
    _ "$(reader_plugin_bin)" "${ROOT}")
}
