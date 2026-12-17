# shellcheck shell=bash
# diff_fixtures_watch_body.sh — tests/diff_run.sh's body fixtures for watch, for tests/nopy_list.txt:
# each is a fixture of tests/diff_fixtures_watch.sh (its project, stubs, rows and calls) whose command,
# on a tree with watch's marker (bin/ported/watch), is the tree's binary run straight as `watch`, with
# the frame that tree's swarm.sh hands it, as nxf_body (tests/diff_fixtures_next.sh) runs next's. A run
# through swarm.sh starts awk at its start, so only the binary's own run can show that watch starts none
# of the programs the port removes. On a tree with no marker the command is the fixture's own, the
# bash watch through swarm.sh, so the two trees make the same lines, files and calls. FX_EXPECT is the
# line the watch returns on. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# wb_body <line> — the body's command, after a fixture of diff_fixtures_watch.sh set its FX_CMD to
# `bash <tree>/bin/swarm.sh watch [args]`: on a marked tree, the tree's binary (nxf_bin) with those
# args, its frame read in the build through a stand-in binary that writes its environment for watch
# and passes every other call (such as _settings-load) to the real one, and swarm.sh's gh shim first on
# its PATH. FX_EXPECT is <line>.
wb_body() {
  local bin line args=("${FX_CMD[@]:3}")
  FX_EXPECT="$1"
  [[ -f "${TREE}/bin/ported/watch" ]] || return 0
  bin="$(nxf_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = watch ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  # shellcheck disable=SC2153 # FX_CWD is the plain fixture's, which ran first
  (cd "${FX_CWD}" && env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${ROOT}/proj" bash "${TREE}/bin/swarm.sh" watch > /dev/null)
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*|SWARM_GH_LOG=*|SWARM_GH_VIA=*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  # swarm.sh's gh shim goes first on PATH at the run, as swarm.sh puts it there, ahead of diff_run.sh's
  # own shims, so the binary's gh calls log to gh-calls.tsv and read conditionally as a run through
  # swarm.sh does. bash only sets PATH and execs the binary, as swarm.sh's dispatch does (argv[0] swarm.sh).
  # shellcheck disable=SC2016 # the inner bash expands $1, $@ and PATH
  FX_CMD=(bash -c 'PATH="$1:${PATH}"; shift; exec -a swarm.sh "$@"' _ "${TREE}/bin/gh-shim" "${bin}" watch ${args[@]+"${args[@]}"})
}

# The bare watch's finished, conflict, stall and queued polls, --epic's opened and red-scan polls, and
# a list failure, as their fixtures in diff_fixtures_watch.sh.
fx_watch_finished_body() { fx_watch_finished; wb_body "o/svc #2 story/y checks finished on 1234567"; }
fx_watch_conflict_body() { fx_watch_conflict; wb_body "o/svc #2 story/y CONFLICTS with its base"; }
fx_watch_stall_body() { fx_watch_stall; wb_body "o/svc #2 story/y has had no checks for 0s"; }
fx_watch_queued_body() { fx_watch_queued; wb_body "queued: o/svc #2 story/y green 45m with no review on 1234567"; }
fx_watch_opened_body() { fx_watch_opened; wb_body "o/svc #2 story/y opened"; }
fx_watch_red_head_body() { fx_watch_red_head; wb_body "o/svc #2 story/y checks finished on 1234567"; }
fx_watch_list_failed_body() { fx_watch_list_failed; wb_body "epic-done: fin has no agent work left"; }
