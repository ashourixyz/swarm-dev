# shellcheck shell=bash
# diff_fixtures_plugin.sh — tests/diff_run.sh's fixtures for plugin_repo (bin/lib/merge.sh): the
# plugin's own GitHub repo, read from its plugin.json, by the binary's _reader plugin-repo in a tree
# with bin/ported/_reader and by Python in an older one. The merge fixtures run swarm.sh merge under
# merge = agent on a story PR that changes internal/merge/x.go, a path held for the user only in the
# plugin's own repo. Each runs from a copy of the tree's bin/ beside a plugin.json the fixture writes:
# one naming the PR's repo, one naming none and one that cannot be read. The copy runs the tree's own
# binary (SWARMDEV_BIN). Each is on diff_fixtures_merge.sh's project (diff_merge_project: merge_fixture.sh's
# fresh, its gh, herdr and claude stubs, every stub answer fixed). The body fixture runs _reader
# plugin-repo on the tree's binary directly. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX and the rest

READER_PLUGIN_EPOCH=1767225600   # 2026-01-01T00:00:00Z, the fixed clock of the date stub below

# reader_plugin_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path
# builds from the tree. A tree with no bin/lib/binary.sh (v0.31.2, the stage run's) has no binary: it
# prints nothing. Run in the fixture's build, which keeps the real programs.
reader_plugin_bin() {
  local drop=()
  [[ -f "${TREE}/bin/lib/binary.sh" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}"
}

# reader_plugin_merge <PR URL> <plugin.json text, or - for a folder in its place> — diff_merge_project's
# project with story s in review on <PR URL>, which changes s's file and internal/merge/x.go, the
# board's origin <PR URL>'s repo, and a date stub first on PATH. The command is swarm.sh merge <PR URL>,
# run from a copy of the tree's bin/ at ${ROOT}/plugin, beside .claude-plugin/plugin.json as given.
reader_plugin_merge() {
  local own home="${ROOT}/plugin"
  diff_merge_project
  own="${1#https://github.com/}"; own="${own%/pull/*}"
  item s "status: review" "prs: $1"; echo "{\"nameWithOwner\":\"${own}\"}" > "${FX}/origin"
  printf '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"internal/merge/x.go","status":"modified"}]\n' > "${FX}/files"
  echo 2 > "${FX}/nfiles"
  # date: +%s is READER_PLUGIN_EPOCH, so the hold's record (protected: <url> <head> <epoch> <path>,
  # which diff_run.sh does not mask) is the same on every run; any other form is the real date's. A tree
  # whose merge is Go reads the same pin from SWARM_DASH_NOW.
  printf '#!/bin/sh\n[ "$*" != +%%s ] || { echo %s; exit 0; }\nexec %s "$@"\n' "${READER_PLUGIN_EPOCH}" "$(command -v date)" > "${ROOT}/bin/date"
  chmod +x "${ROOT}/bin/date"
  mkdir -p "${home}/.claude-plugin"; cp -R "${TREE}/bin" "${home}/"
  # bin/lib/agents.sh reads the agents' environment lists from beside bin/; an older tree keeps them in agents.sh.
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || { mkdir -p "${home}/internal/agentenv"; cp "${TREE}/internal/agentenv/lists.txt" "${home}/internal/agentenv/"; }
  if [[ "$2" == - ]]; then mkdir "${home}/.claude-plugin/plugin.json"
  else printf '%s\n' "$2" > "${home}/.claude-plugin/plugin.json"; fi
  FX_ENV+=("SWARMDEV_BIN=$(reader_plugin_bin)" "SWARM_DASH_NOW=${READER_PLUGIN_EPOCH}")
  FX_CMD=(bash "${home}/bin/swarm.sh" merge "$1")
}

# plugin.json names the PR's repo as an object's git+https URL, in mixed case with .git: plugin_repo
# reads acme/widgets, so internal/merge/x.go is the plugin's own path and the PR is held for the user.
fx_reader_plugin_merge() {
  reader_plugin_merge https://github.com/acme/widgets/pull/7 \
    '{"name": "swarm-dev", "version": "1.0.0", "repository": {"type": "git", "url": "git+https://github.com/Acme/Widgets.git"}}'
}
# plugin.json names no repository: plugin_repo cannot answer, so the PR in o/r is held too, its line
# saying plugin_repo could not answer.
fx_reader_plugin_merge_none() {
  reader_plugin_merge https://github.com/o/r/pull/7 '{"name": "swarm-dev", "version": "1.0.0"}'
}
# A folder in plugin.json's place, which opens and cannot be read: plugin_repo cannot answer, as with
# none. A missing file is not used, as the Python's redirect said so on stderr and the binary does not.
fx_reader_plugin_merge_unreadable() { reader_plugin_merge https://github.com/o/r/pull/7 -; }

# The body: _reader plugin-repo on the tree's own plugin.json, run as the tree's binary with the frame
# set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check),
# so tests/nopy_list.txt can bar awk, sed and perl for it. Its stdout, stderr and exit status are
# dropped, and it exits 1 when the entry fails or prints nothing. A tree with no bin/ported/_reader
# runs nothing, so both trees match and the run shows only whether the entry starts a program it must
# not.
fx_reader_plugin_body() {
  local p
  diff_empty_project
  if [[ ! -f "${TREE}/bin/ported/_reader" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands $1 and out
  FX_CMD=(bash -c 'out="$("$1" _reader plugin-repo 2> /dev/null)" && [ -n "${out}" ]' _ "$(reader_plugin_bin)")
}
