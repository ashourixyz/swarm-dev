# shellcheck shell=bash
# diff_fixtures_plugin.sh — tests/speed_run.sh's fixtures for plugin_repo (bin/lib/merge.sh): the
# plugin's own GitHub repo, read from its plugin.json, by the binary's _reader plugin-repo in a tree
# with bin/ported/_reader and by Python in an older one. The merge fixtures run swarm.sh merge under
# merge = agent on a story PR that changes internal/merge/x.go, a path held for the user only in the
# plugin's own repo. Each runs from a copy of the tree's bin/ beside a plugin.json the fixture writes:
# one naming the PR's repo, one naming none and one that cannot be read. The copy runs the tree's own
# binary (SWARMDEV_BIN). Each is on diff_fixtures_merge.sh's project (diff_merge_project: merge_fixture.sh's
# fresh, its gh, herdr and claude stubs, every stub answer fixed). The body fixture runs _reader
# plugin-repo on the tree's binary directly. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX and the rest

READER_PLUGIN_EPOCH=1767225600   # 2026-01-01T00:00:00Z, the fixed clock of the date stub below

# reader_plugin_bin — the tree's binary, as its swarm.sh finds it under speed_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path
# builds from the tree. A tree with no binary.sh (v0.31.2, the stage run's) has no binary: it
# prints nothing. Run in the fixture's build, which keeps the real programs.
reader_plugin_bin() {
  local drop=()
  [[ -f "$(tree_binary_sh "${TREE}")" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}
