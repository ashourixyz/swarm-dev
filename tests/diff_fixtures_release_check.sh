# shellcheck shell=bash
# diff_fixtures_release_check.sh — tests/diff_run.sh's fixtures for merge --release's checks that no
# other fixture covers: release_check's base and plugin.json compare, its read of origin's
# tag, and release_moved's second check when origin/<base> moves before the merge. Each is the same
# swarm.sh merge --release <url> on both trees, on diff_fixtures_release_gates.sh's project
# (diff_gate_release_project, diff_gate_main, diff_gate_release), which this file edits none of. A
# refusal stops there; a check that passes stops at the head's one red check, which merge reads next,
# as fx_gate_release_go_docs does. fx_reader_release_body runs the binary's two forms on their own.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# diff_check_minor <base plugin.json> <head plugin.json> — the minor release PR (1.2.0 to 1.3.0, with
# its retro), its base's plugin.json and its head's as given, its head's one check red.
diff_check_minor() {
  diff_gate_release_project; diff_gate_release minor
  printf '%s\n' "$1" > "${FX}/wf.plugin.json"; printf '%s\n' "$2" > "${FX}/wf.plugin.json.${H1}"
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# diff_check_head <head plugin.json> — diff_check_minor on release_pr's base plugin.json.
diff_check_head() { diff_check_minor '{"name":"x","version":"1.2.0","hooks":{}}' "$1"; }

# --- release_check

# A release PR into dev, which is not the project's base.
fx_release_check_other_base() { diff_check_head '{"name":"x","version":"1.3.0","hooks":{}}'; echo dev > "${FX}/base"; }
# The head's plugin.json is not JSON.
fx_release_check_not_json() { diff_check_head '{"name":"x","version":"1.3.0",'; } # vacuous-test: ok, not JSON on purpose
# The head's plugin.json is a JSON list, which has no keys to pop.
fx_release_check_list() { diff_check_head '["x","1.3.0"]'; }
# The version is a number, null, or two parts: each refusal names it as Python's %r does.
fx_release_check_number() { diff_check_head '{"name":"x","version":130,"hooks":{}}'; }
fx_release_check_null() { diff_check_head '{"name":"x","version":null,"hooks":{}}'; }
fx_release_check_two_parts() { diff_check_head '{"name":"x","version":"1.2","hooks":{}}'; }
# The version is the base's, and below it.
fx_release_check_equal() { diff_check_head '{"name":"x","version":"1.2.0","hooks":{}}'; }
fx_release_check_below() { diff_check_head '{"name":"x","version":"1.1.9","hooks":{}}'; }
# More of plugin.json changed than the version: a key added. speed_list.txt times it as
# release_check_more.
fx_release_check_more() { diff_check_head '{"name":"x","version":"1.3.0","hooks":{},"mcpServers":{}}'; }
# true where the base has 1, which Python's == takes as equal and the sorted JSON text does not.
fx_release_check_true() {
  diff_check_minor '{"name":"x","version":"1.2.0","hooks":{},"strict":1}' '{"name":"x","version":"1.3.0","hooks":{},"strict":true}'
}
# The same keys in another order: it passes, as the compare is sorted JSON text.
fx_release_check_key_order() { diff_check_head '{"hooks":{},"version":"1.3.0","name":"x"}'; }
# NaN in a key other than the version, on both sides: it passes, as json.loads reads NaN.
fx_release_check_nan() {
  diff_check_minor '{"name":"x","version":"1.2.0","hooks":{},"n":NaN}' '{"name":"x","version":"1.3.0","hooks":{},"n":NaN}'
}

# --- The read of origin's tag, through a patch's retro gate

# diff_check_patch — the patch release PR (1.2.0 to 1.2.1) with no change on main since the tag and
# no merged PR, its head's one check red.
diff_check_patch() {
  diff_gate_release_project; DIFF_GATE_PRS='[]'; diff_gate_release patch
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# origin has no v1.2.0 tag.
fx_release_tag_none() { diff_check_patch; git -C "${ROOT}/origin.git" tag -d v1.2.0 > /dev/null; }
# origin's v1.2.0 is on a commit off origin/main.
fx_release_tag_off_base() {
  local c
  diff_check_patch
  c="$(git -C "${P}" commit-tree -p HEAD -m side 'HEAD^{tree}')"
  git -C "${P}" push -q -f origin "${c}:refs/tags/v1.2.0"
}
# origin's v1.2.0 is an annotated tag the project has never fetched, and its fetches take no tags
# (remote.origin.tagOpt), so the check's fetch of main leaves the tag object behind: it passes,
# read by its peeled commit, which the project has, where the tag object's own SHA is one it cannot read.
fx_release_tag_annotated() {
  diff_check_patch
  git -C "${ROOT}/origin.git" tag -f -a -m v1.2.0 v1.2.0 main > /dev/null
  git -C "${P}" tag -d v1.2.0 > /dev/null; git -C "${P}" config remote.origin.tagOpt --no-tags
}

# --- release_moved

# origin/main moves once the head's checks are read, which are green, to a commit whose plugin.json
# already says 1.3.0: release_moved says so and runs the check again, which refuses.
fx_release_moved() {
  local was late
  diff_gate_release_project
  was="$(git -C "${P}" rev-parse HEAD)"
  late="$(diff_gate_main "late" bin/late.sh)"
  git -C "${P}" push -q -f origin "${was}:refs/heads/main"
  diff_gate_release minor
  echo '{"name":"x","version":"1.3.0","hooks":{}}' > "${FX}/wf.plugin.json.${late}"
  moved "${late}"
}

# --- The body: release_check's and release_moved's _reader forms on the tree's binary alone.

# The body: _reader release-check and release-moved on the tree's binary (reader_plugin_bin), with the
# SWARMDEV_ frame set here (the board's paths among it) and never through swarm.sh, whose own start
# runs awk, so tests/nopy_list.txt can bar every program the bash started. On the release project the
# PR bumps 1.2.0 to 1.3.0, a minor whose retro is done, and main has nothing since v1.2.0. A gh stub
# first on PATH serves plugin.json at main and at the head and the PR's empty body, and writes nothing,
# as the other tree runs none. release-check passes with the retro gate's line, then main's commit, an
# empty tag and 1.3.0; release-moved over that commit prints those three alone, and over another says
# origin/main moved and passes again; a PR into dev refuses with one failed: line and exit 1. The
# command checks each answer itself and prints nothing, so the trees match; a wrong answer exits 1,
# which differs. A tree with no cmd/swarm/reader_release.go runs true.
fx_reader_release_body() {
  local p own base passed
  diff_gate_release_project
  FX_GH=""; FX_HERDR=""; FX_CALLS=()
  if [[ ! -f "${TREE}/cmd/swarm/reader_release.go" ]]; then FX_CMD=(true); FX_ENV=(); return 0; fi
  own="$(diff_gate_own)"; base="$(git -C "${ROOT}/origin.git" rev-parse main)"
  mkdir -p "${ROOT}/rc-bin"
  { printf '#!/bin/sh\nHEAD=%q\n' "${H1}"
    cat <<'GH'
case "$*" in
  *"/contents/.claude-plugin/plugin.json?ref=${HEAD}") printf '%s\n' '{"name":"x","version":"1.3.0","hooks":{}}' ;;
  *"/contents/.claude-plugin/plugin.json?ref="*) printf '%s\n' '{"name":"x","version":"1.2.0","hooks":{}}' ;;
  "pr view 7 --repo "*" --json body") printf '{"body":null}\n' ;;
  *) exit 1 ;;
esac
GH
  } > "${ROOT}/rc-bin/gh"
  chmod +x "${ROOT}/rc-bin/gh"
  p="$(cd "${P}" && pwd -P)"
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1
    "SWARMDEV_BOARD_PATHS=$(printf '%s\n' docs/stories/ docs/epics/ docs/hld/ docs/Board.base docs/.obsidian/ 'docs/retros/*.md')")
  passed="retro gate: v1.3.0 is a minor; docs/retros/v1.3.0.md covers v1.2.0..v1.3.0, done 2026-11-01"$'\n'"${base}"$'\n\n'1.3.0
  # shellcheck disable=SC2016,SC2153 # the inner bash expands its arguments; diff_gate_release_project sets DIFF_GATE_URL
  FX_CMD=(bash -c 'x="$1" own="$3" url="$4" base="$5" PATH="$2:${PATH}"
    r() { "${x}" _reader "$1" "" - 30 "${own}" "$2" 1111111111111111111111111111111111111111 7 "${url}" agent "${@:3}" -- ":(exclude)docs/" 2> /dev/null; }
    out="$(r release-check main)" && [[ "${out}" == "$6" ]] || exit 1
    out="$(r release-moved main "${base}" 1.3.0 "")" && [[ "${out}" == "$7" ]] || exit 1
    out="$(r release-moved main 0000000000000000000000000000000000000000 1.3.0 "")" && [[ "${out}" == "$8" ]] || exit 1
    out="$(r release-check dev)"; rc=$?
    [[ ${rc} -eq 1 && "${out}" == "$9" ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/rc-bin" "${own}" "${DIFF_GATE_URL}" "${base}" "${passed}" "${base}"$'\n\n'1.3.0 \
    "origin/main moved from 0000000 to ${base:0:7} since the release check, so it runs again"$'\n'"${passed}" \
    "failed: ${DIFF_GATE_URL} goes into dev, not main, the project's base")
}
