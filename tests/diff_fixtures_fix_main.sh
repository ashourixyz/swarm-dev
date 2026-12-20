# shellcheck shell=bash
# diff_fixtures_fix_main.sh — tests/diff_run.sh's fixtures for a red base outside a merge: the `_fix-main` run
# wait --lead starts (cmd/swarm/fix_main.go, in bash before it), the fix-main stories it retires or moves, and
# the red main reconcile clears (green_mains). Two more run a merge whose base CI passed on a rerun
# (main_notes). fx_fix_main_body runs the binary's _fix-main alone, for tests/nopy_list.txt. Each runs the tree's own swarm.sh on merge_fixture.sh's project,
# through diff_merge_project (tests/diff_fixtures_merge.sh, which also has the merge that turns main red).
# The fix-main stories and events.tsv are in the files stream. .git is not, so the run copies
# .git/info/exclude to ${ROOT}/exclude, which is.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# fm_project — diff_merge_project with no story s, and two commits on the clone's main: FM_A, then FM_B, which
# descends from it, their dates fixed so their shas are. ${ROOT}/repos/rx is a clone of a second repo, o/rx. gh is
# the merge stub behind a wrapper that names each clone's own repo, with -q or not.
fm_project() {
  diff_merge_project "repos_dir = ${ROOT}/repos"
  rm "${S}"
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  fm_commit a; FM_A="$(git -C "${P}" rev-parse HEAD)"
  fm_commit b; FM_B="$(git -C "${P}" rev-parse HEAD)"
  git init -q "${ROOT}/repos/rx"; git -C "${ROOT}/repos/rx" remote add origin https://github.com/o/rx.git
  cat > "${ROOT}/gh-fm" <<STUB
#!/bin/sh
case "\$1 \$2 \$*" in
  "repo view "*/rx.git*nameWithOwner*) o=o/rx ;;
  "repo view "*nameWithOwner*) o=o/r ;;
  *) exec "${ROOT}/bin/gh" "\$@" ;;
esac
case "\$*" in *" -q "*) echo "\$o" ;; *) printf '{"nameWithOwner":"%s"}\n' "\$o" ;; esac
STUB
  chmod +x "${ROOT}/gh-fm"; FX_GH="${ROOT}/gh-fm"
}
fm_commit() {
  GIT_AUTHOR_DATE=2026-12-01T09:00:00Z GIT_COMMITTER_DATE=2026-12-01T09:00:00Z git -C "${P}" -c user.name=fx \
    -c user.email=fx@example.com -c commit.gpgsign=false commit -q --allow-empty -m "$1"
}

# fm_ci <sha> <check run>... — the check runs on <sha>, with no commit status and the push workflow finished.
fm_ci() {
  checks "${FX}/$1.checks" "${@:2}"; statuses "${FX}/$1.status"
  wfruns "${FX}/$1.runs" "$(run ci completed success "$1")"
}

# fm_requires <contexts> — main requires these checks, by a ruleset.
fm_requires() { echo "[{\"type\":\"required_status_checks\",\"parameters\":{\"required_status_checks\":[$1]}}]" > "${FX}/rules"; }

# fm_red <sha> <run> <FAIL line> — test failed on <sha> in Actions run <run>, whose log has <FAIL line>.
fm_red() {
  fm_ci "$1" "$(job test completed failure "$2/job/5")"
  echo completed > "${FX}/run.$2.status"
  printf 'test\tRun tests\t2026-12-01T10:00:00.1234567Z ok   a passing line\ntest\tRun tests\t2026-12-01T10:00:01.1234567Z %s\n' \
    "$3" > "${FX}/run.$2.log"
}

# fm_run <step>... — the command: each step in turn, its exit printed after it, then the copy of the
# exclude file. A step is "<head> <swarm.sh args>": main's head becomes <head>, then the tree's swarm.sh runs.
fm_run() {
  cat > "${ROOT}/run.sh" <<'RUN'
sw="$1"; shift
for step in "$@"; do
  read -r head args <<< "${step}"
  echo "${head}" > ../fx/commit.main
  rc=0; bash "${sw}" ${args} || rc=$?   # unquoted: the args are words
  echo "exit ${rc}"
done
cp .git/info/exclude ../exclude
RUN
  FX_CMD=(bash "${ROOT}/run.sh" "${TREE}/bin/swarm.sh" "$@")
}

# Every answer _fix-main gives on a base that requires test and lint, in turn: main's head has moved off the
# sha; CI there reads green now; pending now; red only on scorecard, which main does not require; scorecard red
# and lint with no run; scorecard red and lint still running; then test red, which writes the story, its fence
# longer than the backticks in the FAIL line; and the same red again, which writes no second story or main-red.
fx_fix_main_run() {
  local green=2222222222222222222222222222222222222222 pending=3333333333333333333333333333333333333333
  local other=4444444444444444444444444444444444444444 absent=5555555555555555555555555555555555555555
  local running=6666666666666666666666666666666666666666 test lint card
  fm_project
  fm_requires '{"context":"test"},{"context":"lint"}'
  test="$(run test completed success)"; lint="$(run lint completed success)"; card="$(run scorecard completed failure)"
  fm_ci "${green}" "${test}" "${lint}"
  fm_ci "${pending}" "${test}" "$(run lint in_progress)"
  fm_ci "${other}" "${test}" "${lint}" "${card}"
  fm_ci "${absent}" "${test}" "${card}"
  fm_ci "${running}" "${test}" "$(run lint in_progress)" "${card}"
  # shellcheck disable=SC2016 # the backticks are the log line's own
  fm_red "${FM_A}" 99 'FAIL ```` a fence in a log line'
  fm_run "${TIP} _fix-main . main ${FM_A}" "${green} _fix-main . main ${green}" "${pending} _fix-main . main ${pending}" \
    "${other} _fix-main . main ${other}" "${absent} _fix-main . main ${absent}" "${running} _fix-main . main ${running}" \
    "${FM_A} _fix-main . main ${FM_A}" "${FM_A} _fix-main . main ${FM_A}"
  FX_CALLS=("gh run view 99")
}

# Two reds of main, the second on a commit that descends from the first's: the second run retires the first's
# fix-main story, which no build has started.
fx_fix_main_retire() {
  fm_project
  fm_red "${FM_A}" 98 "FAIL tests/a_test.sh"; fm_red "${FM_B}" 99 "FAIL tests/b_test.sh"
  fm_run "${FM_A} _fix-main . main ${FM_A}" "${FM_B} _fix-main . main ${FM_B}"
  FX_CALLS=("gh run view 98" "gh run view 99")
}

# A red main, then reconcile with main's head on a green commit: it logs main-green and retires the fix.
fx_fix_main_green() {
  fm_project
  fm_red "${FM_A}" 99 "FAIL tests/a_test.sh"; fm_ci "${FM_B}" "$(run test completed success)"
  fm_run "${FM_A} _fix-main . main ${FM_A}" "${FM_B} reconcile"
  FX_CALLS=("gh run view 99")
}

# Two reds of o/rx, whose commits the project's clone does not have, so nothing says which is newer: the second
# run moves the first's open story into its own, and retires it.
fx_fix_main_move() {
  local a=8888888888888888888888888888888888888888 b=9999999999999999999999999999999999999999
  fm_project
  fm_red "${a}" 98 "FAIL tests/a_test.sh"; fm_red "${b}" 99 "FAIL tests/b_test.sh"
  fm_run "${a} _fix-main rx main ${a}" "${b} _fix-main rx main ${b}"
  FX_CALLS=("gh run view 98" "gh run view 99")
}

# FM_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
FM_BODY_LINE="fix_main_body: one fix-main story written, and its main-red logged"

# A red head's _fix-main run alone, for tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame
# set here and never through swarm.sh, whose own start runs awk. Its gh is a stub of the body's own, first on PATH
# and all sh, so no call reaches diff_run.sh's shim. The body prints FM_BODY_LINE only when the run exited 0, named
# its story, put the log's FAIL line in it and logged main-red; it then removes both files. A tree with no marker for the
# entry prints the line alone, so both trees' streams match.
fx_fix_main_body() {
  local p="${ROOT}/body" sha
  mkdir -p "${p}/docs/stories" "${p}/.swarm" "${ROOT}/fm-gh"
  git init -q "${p}"; git -C "${p}" remote add origin https://github.com/o/r.git
  P="${p}" fm_commit red; sha="$(git -C "${p}" rev-parse HEAD)"
  printf '#!/bin/sh\nS=%s\n' "${sha}" > "${ROOT}/fm-gh/gh"
  cat >> "${ROOT}/fm-gh/gh" <<'STUB'
case "$*" in
  "repo view "*" -q "*) echo o/r ;;
  "repo view "*) echo '{"nameWithOwner":"o/r"}' ;;
  "run view 99 "*--log-failed) printf 'test\tRun tests\t2026-12-01T10:00:01.1234567Z FAIL tests/a_test.sh\n' ;;
  "run view 99 "*) echo completed ;;
  */check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/99/job/5"}]}' ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  */rules/branches/*) echo '[]' ;;
  */protection) echo 'gh: Branch not protected (HTTP 404)' >&2; exit 1 ;;
  "api --jq .sha repos/o/r/commits/main") echo "$S" ;;
  */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
  *) echo "gh stub: no answer for $*" >&2; exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/fm-gh/gh"
  FX_CWD="${p}"; FX_CALLS=(); FX_EXPECT="${FM_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_fix-main" ]]; then FX_CMD=(echo "${FM_BODY_LINE}"); return 0; fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1
    "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv" "SWARMDEV_AGENT_KINDS=code docs" SWARMDEV_BOARD_PATHS=$'docs/stories/\ndocs/epics/')
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'export PATH="$1:${PATH}"; f="$3/docs/stories/fix-main-${4:0:7}.md"
    out="$("$2" _fix-main . main "$4")" || exit 1
    [[ "${out}" == *"story: ${f}" ]] || exit 1
    [[ "$(< "${f}")" == *"FAIL tests/a_test.sh"* ]] || exit 1
    [[ "$(< "$3/.swarm/events.tsv")" == *"main-red"*"$4"*"o/r main test (failure)"* ]] || exit 1
    rm "${f}" "$3/.swarm/events.tsv"
    echo "$5"' _ "${ROOT}/fm-gh" "$(config_bin)" "${p}" "${sha}" "${FM_BODY_LINE}")
}

# fm_attempt <n> <conclusion> — run 99 of the ci workflow on the merge commit ${M}, at its attempt <n>.
fm_attempt() {
  printf '{"id":99,"run_attempt":%s,"name":"ci","status":"completed","conclusion":"%s","path":".github/workflows/ci.yml","head_sha":"%s"}' "$1" "$2" "${M}"
}
# fm_flaky — on diff_merge_project: test, which main requires (merge reruns no other), fails on the merge commit
# ${M} in run 99, and passes once merge reruns the run's failed jobs, as its second attempt. The first attempt's
# log has the FAIL line.
fm_flaky() {
  fm_requires '{"context":"test"}'
  checks "${FX}/${M}.checks" "$(job test completed failure 99/job/5)"
  wfruns "${FX}/${M}.runs" "$(fm_attempt 1 failure)"
  checks "${FX}/rerun.checks" "$(job test completed success 99/job/6)"
  wfruns "${FX}/rerun.runs" "$(fm_attempt 2 success)"
  printf "cp '%s' '%s'\n" "${FX}/rerun.checks" "${FX}/${M}.checks" "${FX}/rerun.runs" "${FX}/${M}.runs" > "${FX}/rerun.99"
  echo completed > "${FX}/run.99.status"
  printf 'test\tRun tests\t2026-12-01T10:00:01.1234567Z FAIL tests/x_test.sh\n' > "${FX}/run.99.log"
  FX_CALLS=("gh run rerun 99" "gh run view 99")
}
# A story's merge whose base CI passed on a rerun: the flaky: line, and a flake event whose target is the story.
fx_merge_flaky() { diff_merge_project; fm_flaky; diff_merge "${URL}"; }
# The same under --board, where the flake event's target is the PR URL.
fx_merge_board_flaky() { diff_merge_project; rm "${S}"; fm_flaky; diff_merge --board "${URL}"; }
