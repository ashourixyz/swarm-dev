# shellcheck shell=bash
# diff_fixtures_release_check.sh — tests/speed_run.sh's fixtures for merge --release's checks that no
# other fixture covers: release_check's base and plugin.json compare, its read of origin's
# tag, and release_moved's second check when origin/<base> moves before the merge. Each is the same
# swarm.sh merge --release <url> on both trees, on diff_fixtures_release_gates.sh's project
# (diff_gate_release_project, diff_gate_release), which this file edits none of. A
# refusal stops there; a check that passes stops at the head's one red check, which merge reads next.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# diff_check_minor <base plugin.json> <head plugin.json> — the minor release PR (1.2.0 to 1.3.0, with
# its retro), its base's plugin.json and its head's as given, its head's one check red.
diff_check_minor() {
  diff_gate_release_project; diff_gate_release
  printf '%s\n' "$1" > "${FX}/wf.plugin.json"; printf '%s\n' "$2" > "${FX}/wf.plugin.json.${H1}"
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# diff_check_head <head plugin.json> — diff_check_minor on release_pr's base plugin.json.
diff_check_head() { diff_check_minor '{"name":"x","version":"1.2.0","hooks":{}}' "$1"; }

# --- release_check

# More of plugin.json changed than the version: a key added. speed_list.txt times it as
# release_check_more.
fx_release_check_more() { diff_check_head '{"name":"x","version":"1.3.0","hooks":{},"mcpServers":{}}'; }
