# shellcheck shell=bash
# diff_fixtures_red_scan.sh — tests/diff_run.sh's body fixtures for the binary's red scan entries
# (cmd/swarm/red_scan.go): _ci-red-scan, as a conductor's watch runs it, and _review-red-scan, as wait-pr's
# red arm runs it in story s's review pane. They are for tests/nopy_test.sh, which bars python3, awk, sed,
# perl and curl for them. Each runs the tree's binary straight, with the frame the tree's swarm.sh hands that
# entry (read as ll_body reads it, tests/diff_fixtures_lead_lines.sh), never through swarm.sh. SWARMDEV_HOME
# stays the tree, so a scan that ran the bridge would start the tree's swarm.sh, which runs awk. Each scan is
# of one red head, below STEP_UP_RED_HEADS (2), so nothing steps up: the entry must exit 1, print nothing
# and note ${H1} red in .swarm/red-heads.tsv. The command then removes that file and .swarm/repo-names, and
# prints RS_DONE. A tree with no marker for the entry prints RS_DONE alone, so a --base run against a tree
# from before the switch matches; tests/diff_fixtures_wait_pr.sh and diff_fixtures_watch.sh compare the
# scans through wait-pr and watch on both trees. Each runs on diff_ci_gate_project's project and gh stub.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and H1

# RS_DONE: the line each body prints once its entry did its work.
RS_DONE="red scan body: done"

# RS_CHECK: the body's command, as bash -c's program. Its words: <binary> <entry> <done line> <project>
# [arg...]. It runs <binary> <entry> [arg...] and prints <done line> when that exits 1 with no output and
# <project>/.swarm/red-heads.tsv has a red line, else says what it did on stderr and exits 1. Either way it
# removes red-heads.tsv and repo-names first, so the trees' files match.
# shellcheck disable=SC2016 # the program's own $1 to $4 and names
RS_CHECK='bin="$1" entry="$2" done="$3" p="$4"; shift 4
out="$("${bin}" "${entry}" "$@" 2>&1)" && rc=0 || rc=$?
red=0; grep -q " red$" "${p}/.swarm/red-heads.tsv" 2>/dev/null || red=1
rm -f "${p}/.swarm/red-heads.tsv" "${p}/.swarm/repo-names"
if [[ ${rc} -ne 1 || -n "${out}" || ${red} -ne 0 ]]; then
  printf "%s exited %s, noted red: %s, and printed:\n%s\n" "${entry}" "${rc}" "${red}" "${out}" >&2; exit 1
fi
printf "%s\n" "${done}"'

# rs_body <entry> [arg...] — the body's command: <entry> as the tree's binary, with [arg...], in the
# fixture's project, under the frame the tree's swarm.sh hands <entry> there (all its SWARMDEV_ names
# but SWARMDEV_BIN). A tree with no marker for <entry> prints RS_DONE alone.
rs_body() {
  local entry="$1" bin line
  shift
  FX_CALLS=(); FX_EXPECT="${RS_DONE}"
  if [[ ! -f "${TREE}/bin/ported/${entry}" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${RS_DONE}")
    return 0
  fi
  bin="$(ll_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = %q ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${entry}" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" \
    bash "${TREE}/bin/swarm.sh" "${entry}" < /dev/null > /dev/null 2>&1 || true
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${RS_CHECK}" _ "${bin}" "${entry}" "${RS_DONE}" "${P}" "$@")
}

# _ci-red-scan on story s's PR head ${H1}, whose one check failed: seen, judged red, one red head.
fx_ci_red_scan_body() {
  diff_ci_gate_project
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
  rs_body _ci-red-scan o/r "${H1}" s
}

# _review-red-scan under escalate_ladder in review-s's own pane (w:r: its tab record, its agents.tsv role
# and herdr's list), on ${H1}, still the PR's head, whose one check failed: the scan runs, as above.
fx_review_red_scan_body() {
  diff_ci_gate_project
  echo "escalate_ladder = sonnet,opus" >> "${P}/.claude/swarm/config"
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
  mkdir -p "${P}/.swarm/state"
  echo 'w:r review-s' > "${P}/.swarm/state/review-s"; echo 'review-s w:r' >> "${ROOT}/agents"
  printf '2026-10-18\treview\treview-s\tclaude\tsonnet\thigh\tsess-r\n' >> "${P}/.swarm/agents.tsv"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:r)
  rs_body _review-red-scan o/r "${H1}" story/s "${URL}"
}
