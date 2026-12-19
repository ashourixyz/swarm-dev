# shellcheck shell=bash
# diff_fixtures_fix_notes.sh — tests/diff_run.sh's fixture for the binary's _main-notes entry, which bash's
# main_notes (bin/lib/merge.sh) runs. The public command's fixtures (diff_fixtures_fix_main.sh's
# fx_merge_flaky and fx_merge_board_flaky) are the parity proof, and fx_merge_red_main and its _fix-main
# ones are _run-fail-lines'. fx_main_notes_body runs _main-notes alone, for tests/nopy_list.txt: the tree's
# binary, straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk.
# Its gh is a stub of the fixture's own, first on PATH, so no call reaches diff_run.sh's shim and both
# trees make the same calls (none). The stub has the log of run 99's first attempt alone. Both trees print
# MAIN_NOTES_BODY_LINE and exit 0: a tree with bin/ported/_main-notes only when the entry exited 0, printed
# its warning: line and its flaky: line with that log's FAIL line, and logged a flake event under the target
# it was given, which the body then deletes, so the files stream is the same on both trees.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# MAIN_NOTES_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
MAIN_NOTES_BODY_LINE="main_notes_body: the warning and the flaky run printed, the flake logged"

fx_main_notes_body() {
  local p bin
  mkdir -p "${ROOT}/body" "${ROOT}/main-notes-gh"
  p="$(cd "${ROOT}/body" && pwd -P)"
  cat > "${ROOT}/main-notes-gh/gh" <<'EOF'
#!/bin/sh
case "$*" in
  "run view 99 --repo o/r --attempt 1 --log-failed")
    printf 'test\tRun tests\t2026-12-01T10:00:00.1234567Z ok   a passing line\ntest\tRun tests\t2026-12-01T10:00:01.1234567Z FAIL tests/x_test.sh\n' ;;
  *) exit 1 ;;
esac
EOF
  chmod +x "${ROOT}/main-notes-gh/gh"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${MAIN_NOTES_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_main-notes" ]]; then
    FX_CMD=(echo "${MAIN_NOTES_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $8
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4" SWARMDEV_BOARD="$4/docs"
    out="$("$2" _main-notes o/r my-story "$6")" || exit 1
    [[ "${out}" == "$7" ]] || exit 1
    [[ "$(< "$4/.swarm/events.tsv")" == *"$8"* ]] || exit 1
    rm -rf "$4/.swarm"
    echo "$5"' _ "${ROOT}/main-notes-gh" "${bin}" "${TREE}" "${p}" "${MAIN_NOTES_BODY_LINE}"
    $'ok\nwarning: lint was not waited on\nflaky 99 1 test (linux)'
    $'warning: lint was not waited on\nflaky: test (linux) (FAIL tests/x_test.sh), green on rerun'
    $'\tflake\tmy-story\t')
}
