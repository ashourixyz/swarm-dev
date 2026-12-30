# shellcheck shell=bash
# diff_fixtures_fix_main.sh — tests/speed_run.sh's fixtures for a red base outside a merge: the `_fix-main` run
# wait --lead starts (cmd/swarm/fix_main.go, in bash before it), the fix-main stories it retires or moves, and
# the red main reconcile clears (green_mains). Two more run a merge whose base CI passed on a rerun
# (main_notes). Each runs the tree's own swarm.sh on merge_fixture.sh's project,
# through diff_merge_project (tests/diff_fixtures_merge.sh, which also has the merge that turns main red).
# The fix-main stories and events.tsv are in the files stream. .git is not, so the run copies
# .git/info/exclude to ${ROOT}/exclude, which is.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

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

# FM_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
FM_BODY_LINE="fix_main_body: one fix-main story written, and its main-red logged"
