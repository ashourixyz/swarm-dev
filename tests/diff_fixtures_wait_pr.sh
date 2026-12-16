# shellcheck shell=bash
# diff_fixtures_wait_pr.sh — tests/diff_run.sh's wait-pr fixtures: each way `swarm.sh wait-pr` ends, so
# the Go port (the port-wait-pr epic) is held to what the bash does. Green, a story PR's first green, red
# with the ladder off and red in the story's review pane under the ladder below its threshold; each
# exit-2 form; and TERM, HUP and INT in a pause, each sent to swarm.sh's pid alone and to its process
# group. Each runs on tests/merge_fixture.sh's project and gh stub, through diff_fixtures_ci_gate.sh's
# diff_ci_gate_project, with SWARM_MERGE_POLL=1 so no fixture pauses past a second.
# tests/diff_fixtures_ci_gate.sh holds fx_ci_gate_wait_pr_green and fx_ci_gate_wait_pr_pending.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# wait_pr_project [config line]... — diff_ci_gate_project's project, with each line added to its
# config; FX_CMD is swarm.sh wait-pr, the caller's arguments to come.
wait_pr_project() {
  diff_ci_gate_project
  [[ $# -eq 0 ]] || printf '%s\n' "$@" >> "${P}/.claude/swarm/config"
  WAIT_PR=(bash "${TREE}/bin/swarm.sh" wait-pr)
}

# wait_pr_calls <sha> — FX_CALLS: the head read and ci_gate's check-runs read on <sha>.
wait_pr_calls() { diff_ci_gate_calls "$1"; FX_CALLS+=("gh pr view 7"); }

# Green on a PR off any story branch: the head line, then each check indented under green:; exit 0, and
# no first-green line, as the branch names no story.
fx_wait_pr_green() {
  wait_pr_project
  echo feature > "${FX}/headref"
  checks "${FX}/${H1}.checks" "$(run test completed success)" "$(run lint completed success)"
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# A story PR's first green, twice: the first wait logs first-green s with sha=${H1} and makes the
# PR's marker, a folder, which the command lists; the second finds the marker and logs nothing.
fx_wait_pr_first_green() {
  wait_pr_project
  wait_pr_calls "${H1}"
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c '"$@" && "$@" && find .swarm/first-green' _ "${WAIT_PR[@]}" --head "${H1}" "${URL}")
  FX_CWD="${P}"
}

# Red with escalate_ladder off: red: names the failed check; exit 1, and no red-heads.tsv.
fx_wait_pr_red() {
  wait_pr_project
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# Red in review-s's own pane (w:r: its tab record, its agents.tsv role and herdr's list) under
# escalate_ladder: the scan notes ${H1} seen and judges it red in .swarm/red-heads.tsv, one red head,
# fewer than STEP_UP_RED_HEADS (2), so nothing steps up; exit 1.
fx_wait_pr_red_scan() {
  wait_pr_project "escalate_ladder = sonnet,opus"
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
  echo 'w:r review-s' > "${P}/.swarm/state/review-s"; echo 'review-s w:r' >> "${ROOT}/agents"
  printf '2026-10-18\treview\treview-s\tclaude\tsonnet\thigh\tsess-r\n' >> "${P}/.swarm/agents.tsv"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:r)
  wait_pr_calls "${H1}"
  FX_CALLS+=("herdr agent list" "gh api repos/o/r/commits/${H1} --jq")
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# A gh error that is not transient (a 401 on the check read) ends it at once; exit 2.
fx_wait_pr_gh_error() {
  wait_pr_project
  echo "gh: Bad credentials (HTTP 401)" > "${FX}/${H1}.checks.1.fail"
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# A PR that conflicts with its base runs no checks: exit 2, naming the base, with no check read.
fx_wait_pr_conflict() {
  wait_pr_project
  echo CONFLICTING > "${FX}/mergeable"
  FX_CALLS=("gh pr view 7")
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# No check runs on the head, with SWARM_WAIT_PR_GRACE=0: past the grace at the first read; exit 2.
fx_wait_pr_no_checks() {
  wait_pr_project
  checks "${FX}/${H1}.checks"
  FX_ENV+=(SWARM_WAIT_PR_GRACE=0)
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# A workflow a pull_request into main runs, ci.yml, with no run on the head, its check green, with
# SWARM_WAIT_PR_GRACE=0: past the grace at the first read, naming it; exit 2.
fx_wait_pr_no_run() {
  wait_pr_project
  echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]' > "${FX}/workflows.${H1}"
  printf 'name: ci\non:\n  pull_request:\n' > "${FX}/wf.ci.yml"
  wfruns "${FX}/${H1}.runs"
  FX_ENV+=(SWARM_WAIT_PR_GRACE=0)
  wait_pr_calls "${H1}"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# --head names ${H2}, and the PR's head is ${H1}, with SWARM_WAIT_PR_GRACE=0: past the grace at the
# first read, naming both; exit 2, with no check read.
fx_wait_pr_stale_head() {
  wait_pr_project
  FX_ENV+=(SWARM_WAIT_PR_GRACE=0)
  FX_CALLS=("gh pr view 7")
  FX_CMD=("${WAIT_PR[@]}" --head "${H2:0:7}" "${URL}")
}

# --timeout 0: no read starts at or past the deadline, so it reads nothing and times out; exit 2.
fx_wait_pr_deadline() {
  wait_pr_project
  FX_CMD=("${WAIT_PR[@]}" --timeout 0 --head "${H1}" "${URL}")
}

# The check read hits a rate limit with the REST budget spent until 2100, past --timeout 60: it ends at
# once, naming the reset; exit 2.
fx_wait_pr_budget() {
  wait_pr_project
  echo "gh: API rate limit exceeded for user ID 1. (HTTP 403)" > "${FX}/${H1}.checks.1.fail"
  echo "4102444800 2100-01-01T00:00:00Z" > "${FX}/rate_limit"
  wait_pr_calls "${H1}"
  FX_CALLS+=("gh api rate_limit")
  FX_CMD=("${WAIT_PR[@]}" --timeout 60 --head "${H1}" "${URL}")
}

# No PR URL: the usage line; exit 2, with no read.
fx_wait_pr_usage() {
  wait_pr_project
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}")
}

# SWARM_MERGE_POLL=1s is no whole seconds: exit 2, naming it, with no read.
fx_wait_pr_bad_setting() {
  wait_pr_project
  FX_ENV+=(SWARM_MERGE_POLL=1s)
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# A config line with no key: the frame dies before wait-pr runs, and its EXIT trap makes that exit 2.
fx_wait_pr_frame_die() {
  wait_pr_project "no key here"
  FX_CMD=("${WAIT_PR[@]}" --head "${H1}" "${URL}")
}

# wait_pr_signal <TERM|HUP|INT> <pid|group> — wait-pr on a head whose check is in progress at the first
# read and green from the next, started in the background by perl with INT and QUIT as they were (a
# background job of a shell with no job control ignores both) and leading a process group of its own.
# Once it has printed its pending: line and its pause's sleep has started, gh.log gets a `-- signal`
# line and the signal goes to its pid alone or to its group: a wait the signal leaves running reads
# again after the pause, finds the head green and exits 0. The command prints what wait-pr printed, its
# exit code, and the gh calls gh.log holds after the signal line. Bash's notice of a child a signal
# killed (`<file>: line <n>: <pid> Terminated ...`, which 3.2 prints for the pause's sleep) is left out
# of wait-pr's stderr, as its pid differs on every run; the wrapper's own notices are dropped too.
wait_pr_signal() {
  local to=""
  wait_pr_project
  checks "${FX}/${H1}.checks.1" "$(run test in_progress)"
  [[ "$2" == pid ]] || to=-
  wait_pr_calls "${H1}"
  # shellcheck disable=SC2016 # the inner bash and perl expand their own
  FX_CMD=(bash -c 'perl -e '"'"'$SIG{INT} = $SIG{QUIT} = "DEFAULT"; setpgrp(0, 0) or exit 126; exec { $ARGV[0] } @ARGV or exit 127'"'"' -- "${@:3}" > wait.out 2> wait.err &
    p=$!
    until grep -qs "^pending:" wait.out && pgrep -P "${p}" -x sleep > /dev/null; do kill -0 "${p}" || break; sleep 0.05; done
    echo "-- signal" >> "${G}"; kill -"$1" -- "$2${p}"
    rc=0; { wait "${p}"; } 2> /dev/null || rc=$?
    cat wait.out; grep -vE ": line [0-9]+: +[0-9]+ (Terminated|Hangup|Interrupt)" wait.err >&2 || true
    rm -f wait.out wait.err
    echo "exit ${rc}"
    echo "gh calls after the signal: $(sed "1,/^-- signal$/d" "${G}" | grep -c .)"' \
    _ "$1" "${to}" "${WAIT_PR[@]}" --head "${H1}" "${URL}")
  FX_ENV+=("G=${ROOT}/gh.log")
  FX_CWD="${P}"
}
fx_wait_pr_term_pid() { wait_pr_signal TERM pid; }
fx_wait_pr_term_group() { wait_pr_signal TERM group; }
fx_wait_pr_hup_pid() { wait_pr_signal HUP pid; }
fx_wait_pr_hup_group() { wait_pr_signal HUP group; }
fx_wait_pr_int_pid() { wait_pr_signal INT pid; }
fx_wait_pr_int_group() { wait_pr_signal INT group; }
