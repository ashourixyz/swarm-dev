# shellcheck shell=bash
# diff_fixtures_release_check.sh — tests/diff_run.sh's fixtures for merge --release's checks that no
# other fixture covers: release_check's base and plugin.json compare, release_tag's read of origin's
# tag, and release_moved's second check when origin/<base> moves before the merge. Each is the same
# swarm.sh merge --release <url> on both trees, on diff_fixtures_release_gates.sh's project
# (diff_gate_release_project, diff_gate_main, diff_gate_release), which this file edits none of. A
# refusal stops there; a check that passes stops at the head's one red check, which merge reads next,
# as fx_gate_release_go_docs does. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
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

# --- release_tag, through a patch's retro gate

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
# (remote.origin.tagOpt), so release_base's fetch of main leaves the tag object behind: it passes,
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
