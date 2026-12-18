# shellcheck shell=bash
# diff_fixtures_base_ci.sh — tests/diff_run.sh's fixture for the binary's _base-ci and _base-pr-now
# entries, which bash's base_ci and base_pr_now (bin/lib/merge.sh) run. The public commands' fixtures
# (diff_fixtures_merge_base.sh's, whose merges wait on the head a base merge made and read the PR after
# it) are the parity proof. fx_base_ci_body runs both entries alone, for tests/nopy_list.txt: the tree's
# binary, straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk.
# _base-pr-now reads each answer base_pr_now reads (open at the head, a read that fails, merged, closed,
# another head) and _base-ci waits on a head that is green on its first read. Its gh is a stub of the
# fixture's own, first on PATH, that runs no program, so the calls never reach diff_run.sh's shim and
# both trees make the same calls (none). Both trees print BASE_CI_BODY_LINE and exit 0: a tree with
# bin/ported/_base-ci only when each entry exited as base_ci and base_pr_now read that answer.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BASE_CI_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
BASE_CI_BODY_LINE="base_ci_body: each answer read, and the new head green"

fx_base_ci_body() {
  local p bin new=3333333333333333333333333333333333333333 old=1111111111111111111111111111111111111111
  mkdir -p "${ROOT}/body/.swarm" "${ROOT}/base-ci-gh"
  p="$(cd "${ROOT}/body" && pwd -P)"
  # The PR's head read answers <new>, mergeable, with no changed file count, on a branch no story has;
  # the state read answers BASE_CI_PR, or fails with fail. GraphQL fails, so the wait reads by REST.
  cat > "${ROOT}/base-ci-gh/gh" <<EOF
#!/bin/sh
case "\$*" in
  "api graphql"*) exit 1 ;;
  *"--json state,headRefOid") [ "\${BASE_CI_PR}" != fail ] || exit 1; echo "\${BASE_CI_PR}" ;;
  "pr view"*) echo "${new} MERGEABLE main OPEN - feature" ;;
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success"}]}' ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) exit 1 ;;
esac
EOF
  chmod +x "${ROOT}/base-ci-gh/gh"
  FX_CWD="${p}"
  FX_CALLS=()
  FX_EXPECT="${BASE_CI_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_base-ci" ]]; then
    FX_CMD=(echo "${BASE_CI_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $7
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$3" SWARMDEV_PROJECT="$4" SWARMDEV_BOARD="$4/docs" SWARM_MERGE_POLL=1
    now() { local rc=0; BASE_CI_PR="$1" "$2" _base-pr-now o/r 7 "$3" main https://github.com/o/r/pull/7 60 > /dev/null 2>&1 || rc=$?; [[ ${rc} -eq $4 ]]; }
    pr() { printf "{\"state\":\"%s\",\"headRefOid\":\"%s\"}" "$1" "$2"; }
    now "$(pr OPEN "$6")" "$2" "$6" 0 && now fail "$2" "$6" 0 && now "$(pr MERGED "$6")" "$2" "$6" 3 \
      && now "$(pr CLOSED "$6")" "$2" "$6" 1 && now "$(pr OPEN "$7")" "$2" "$6" 1 || exit 1
    "$2" _base-ci o/r 7 "$7" "$6" main 60 - "$4/.swarm/why" > /dev/null 2>&1 || exit 1
    echo "$5"' _ "${ROOT}/base-ci-gh" "${bin}" "${TREE}" "${p}" "${BASE_CI_BODY_LINE}" "${new}" "${old}")
}
