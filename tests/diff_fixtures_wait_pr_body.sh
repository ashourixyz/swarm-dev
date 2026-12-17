# shellcheck shell=bash
# diff_fixtures_wait_pr_body.sh — tests/diff_run.sh's body fixtures for wait-pr, for tests/nopy_list.txt:
# each is a fixture of tests/diff_fixtures_wait_pr.sh (its project, stubs and calls) whose command, on a
# tree with wait-pr's marker (bin/ported/wait-pr), is the tree's binary run straight as `wait-pr`, with
# the frame that tree's swarm.sh hands it, as wb_body (tests/diff_fixtures_watch_body.sh) runs watch's.
# A run through swarm.sh starts awk at its start, so only the binary's own run can show that wait-pr
# starts none of the programs the port removes. On a tree with no marker the command is the fixture's
# own, the bash wait-pr through swarm.sh, so the two trees make the same lines, files and calls.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# wpb_body [<line>] — the body's command, after a fixture of diff_fixtures_wait_pr.sh set its FX_CMD to
# `bash <tree>/bin/swarm.sh wait-pr [args]`: on a marked tree, the tree's binary (nxf_bin) with those
# args, its frame read in the build through a stand-in binary that writes its environment for wait-pr
# and passes every other call (such as _settings-load) to the real one, and swarm.sh's gh shim first on
# its PATH. FX_EXPECT is <line>, for a fixture that exits 0.
wpb_body() {
  local bin line args=("${FX_CMD[@]:3}")
  FX_EXPECT="${1:-}"
  [[ -f "${TREE}/bin/ported/wait-pr" ]] || return 0
  bin="$(nxf_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = wait-pr ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  # shellcheck disable=SC2153 # FX_CWD is the plain fixture's, which ran first
  (cd "${FX_CWD}" && env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" wait-pr "${URL}" > /dev/null)
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*|SWARM_GH_LOG=*|SWARM_GH_VIA=*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  # swarm.sh's gh shim goes first on PATH at the run, as swarm.sh puts it there, so the binary's gh calls
  # log to gh-calls.tsv and read conditionally as a run through swarm.sh does. bash only sets PATH and
  # execs the binary, as swarm.sh's dispatch does (argv[0] swarm.sh).
  # shellcheck disable=SC2016 # the inner bash expands $1, $@ and PATH
  FX_CMD=(bash -c 'PATH="$1:${PATH}"; shift; exec -a swarm.sh "$@"' _ "${TREE}/bin/gh-shim" "${bin}" wait-pr ${args[@]+"${args[@]}"})
}

# Green, red with the ladder's review-pane scan below its threshold, and each exit-2 form, as their
# fixtures in diff_fixtures_wait_pr.sh.
fx_wait_pr_green_body() { fx_wait_pr_green; wpb_body "green:"; }
fx_wait_pr_red_scan_body() { fx_wait_pr_red_scan; wpb_body; }
fx_wait_pr_gh_error_body() { fx_wait_pr_gh_error; wpb_body; }
fx_wait_pr_conflict_body() { fx_wait_pr_conflict; wpb_body; }
fx_wait_pr_no_checks_body() { fx_wait_pr_no_checks; wpb_body; }
fx_wait_pr_no_run_body() { fx_wait_pr_no_run; wpb_body; }
fx_wait_pr_stale_head_body() { fx_wait_pr_stale_head; wpb_body; }
fx_wait_pr_deadline_body() { fx_wait_pr_deadline; wpb_body; }
fx_wait_pr_budget_body() { fx_wait_pr_budget; wpb_body; }
fx_wait_pr_usage_body() { fx_wait_pr_usage; wpb_body; }
fx_wait_pr_bad_setting_body() { fx_wait_pr_bad_setting; wpb_body; }
