# shellcheck shell=bash
# diff_fixtures_merge_readers.sh — tests/diff_run.sh's fixtures for three of merge's readers: the
# protected-path hold on a story PR (protected_hold, with protected_paths, protected_unlifted and
# own_unknown), merge_grant's refusal of a head that moved off the pin under an HLD merge grant, and
# merge --release's reads of .claude-plugin/plugin.json at the base and the head (pr_contents). Each runs
# the tree under test's own swarm.sh merge on merge_fixture.sh's project, through
# diff_fixtures_merge.sh's diff_merge_project, or, for the release, through
# diff_fixtures_release_gates.sh's project in the plugin's own repo. diff_run.sh sources this file, and
# every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# readers_merge <tree> <url> — the command: <tree>'s swarm.sh merge <url>, through
# diff_fixtures_dropped.sh's DROPPED_MERGE_CMD, which puts <epoch> in the time field of each hold's
# record in the story's board state once merge exits: no diff_run.sh mask covers that field, so a run
# that crossed a second would differ.
readers_merge() { FX_CMD=(bash -c "${DROPPED_MERGE_CMD}" _ "$1" "$2"); }

# readers_changes <path>... — the PR's files: story s's file and each <path>, all modified, as both
# the PR's files API and the compare at the pinned head list them.
readers_changes() {
  local p list='{"filename":"docs/stories/s.md","status":"modified"}'
  for p in "$@"; do list+=",{\"filename\":\"${p}\",\"status\":\"modified\"}"; done
  echo "[${list}]" > "${FX}/files"; echo $(($# + 1)) > "${FX}/nfiles"
}
# readers_compare — the call that reads the PR's files at the pinned head, which every hold fixture
# must make: a fixture that stops before it passes on both trees without testing the hold.
readers_compare() { FX_CALLS=("gh api repos/${1:-o/r}/compare/main...${H1}"); }

# readers_protected <path> [config line]... — merge = agent, then the config lines; story s's PR in
# o/r changes <path>; the command swarm.sh merge on it.
readers_protected() {
  diff_merge_project "${@:2}"; readers_changes "$1"; readers_compare; readers_merge "${TREE}" "${URL}"
}

# readers_own <path> [config line]... — as readers_protected, with story s's PR in the plugin's own
# repo (the tree's plugin.json repository, diff_gate_own), the board's origin that repo too.
readers_own() {
  local own
  diff_merge_project "${@:2}"; own="$(diff_gate_own)"
  item s "status: review" "prs: https://github.com/${own}/pull/7"
  echo "{\"nameWithOwner\":\"${own}\"}" > "${FX}/origin"
  readers_changes "$1"; readers_compare "${own}"; readers_merge "${TREE}" "https://github.com/${own}/pull/7"
}

# A story PR changing hooks/x.sh: held for the user.
fx_merge_readers_protected() { readers_protected hooks/x.sh; }
# The same path in another case of letters: held too, as a case-insensitive checkout reads it as hooks/.
fx_merge_readers_protected_case() { readers_protected Hooks/x.sh; }
# A path outside every protected list: merged, with no protected path line.
fx_merge_readers_unprotected() { readers_protected bin/x.sh; }
# merge_protected = code, in the plugin's own repo, a PR changing internal/merge/x.go, under the code dirs:
# merged, saying the path was merged under the setting.
fx_merge_readers_code() { readers_own internal/merge/x.go "merge_protected = code"; }
# merge_protected = code, in the plugin's own repo, a PR changing .claude-plugin/plugin.json, which
# the code dirs leave out: held.
fx_merge_readers_plugin_dir() { readers_own .claude-plugin/plugin.json "merge_protected = code"; }

# A story PR in o/r changing internal/merge/x.go, run from a copy of the tree whose plugin.json names no
# repository: plugin_repo cannot answer, so the path is held in o/r too, with own_unknown's note. The
# copy holds the tree's bin/ and that plugin.json; it runs the tree's own binary (merge_rule_bin), as
# a copy with no go.mod could build none.
fx_merge_readers_norepo() {
  local copy="${ROOT}/norepo"
  mkdir -p "${copy}/.claude-plugin"; cp -R "${TREE}/bin" "${copy}/"
  # bin/lib/agents.sh reads the agents' environment lists from beside bin/; an older tree keeps them in agents.sh.
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || { mkdir -p "${copy}/internal/agentenv"; cp "${TREE}/internal/agentenv/lists.txt" "${copy}/internal/agentenv/"; }
  python3 -c 'import json, sys; d = json.load(sys.stdin); d.pop("repository", None); print(json.dumps(d))' \
    < "${TREE}/.claude-plugin/plugin.json" > "${copy}/.claude-plugin/plugin.json"
  readers_protected internal/merge/x.go
  FX_ENV+=("SWARMDEV_BIN=$(merge_rule_bin)")
  readers_merge "${copy}" "${URL}"
}

# merge = human, story s under epic g under HLD h granting merge, and the head moves to ${H2} once
# ${H1}'s checks are read, before merge_grant's grant read (_reader pr-hld, once bash's pr_hld) reads
# the PR: refused, as no grant covers a head merge did not pin (the read's exit 3). The call named is the
# read that moves the head. Under macOS's bash 3.2 a tree with bash's pr_hld also printed "view: unbound
# variable": its EXIT trap ran after its exit had dropped the subshell function's locals. bash 5 prints
# no such line, and the Go read none.
fx_merge_readers_grant_moved() {
  diff_merge_project "merge = human"; hld h merge g; item s "status: review" "prs: ${URL}" "epic: g"
  readers_changes bin/x.sh; echo "${H2}" > "${FX}/move-head"
  FX_CALLS=("gh api --paginate repos/o/r/commits/${H1}/check-runs\\\\?per_page=100")
  readers_merge "${TREE}" "${URL}"
}

# --- merge --release: the release PR, 1.2.0 to 1.3.0, in the plugin's own repo, and the reads of
# .claude-plugin/plugin.json at the base (origin's main, as release_check fetched it) and the head.

# readers_release — diff_gate_release_project's project and diff_gate_release's minor release PR, and
# the base's plugin.json read at the base's commit alone, so a fixture can drop either read's answer.
# The base is origin's main, read in origin: the project's own branch is git's default, not always main.
readers_release() {
  diff_gate_release_project; diff_gate_release minor
  READERS_BASE="$(git -C "${ROOT}/origin.git" rev-parse main)"
  mv "${FX}/wf.plugin.json" "${FX}/wf.plugin.json.${READERS_BASE}"
}
# Both files read: release_check passes them, and the head's one red check stops the release at the
# CI read that comes next, short of the merge. The named call is the head's read, as calls:fg logs it
# (printf %q's backslashes doubled, as diff_run.sh hands each name to awk -v, which reads escapes).
fx_merge_readers_release_file() {
  readers_release; checks "${FX}/${H1}.checks" "$(run test completed failure)"
  FX_CALLS=('gh api -H Accept:\\ application/vnd.github.raw repos/'"$(diff_gate_own)"'/contents/.claude-plugin/plugin.json\\?ref='"${H1}")
}
# No plugin.json on the base (a 404): refused, naming the base.
fx_merge_readers_release_base_404() { readers_release; rm "${FX}/wf.plugin.json.${READERS_BASE}"; }
# No plugin.json at the head (a 404): refused, naming the head.
fx_merge_readers_release_head_404() { readers_release; rm "${FX}/wf.plugin.json.${H1}"; }
# A 500 on the head's read: refused, as gh cannot read it.
fx_merge_readers_release_head_500() {
  readers_release; echo 'gh: Server Error (HTTP 500)' > "${FX}/wf.plugin.json.${H1}.1.fail"
}
