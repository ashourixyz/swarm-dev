#!/usr/bin/env bash
# select_tests_test.sh — scripts/select-tests.sh on a fixture git repo that carries the real
# scripts/test-map.tsv and fixture tests: each named path's change selects the test that names it
# plus its row's floor and no other, a doc adds the doc floor, scripts/test.sh, the Makefile and
# a bin/lib top-level line select every test, a test selects itself, a board story nothing, a board README its
# template test, and a rename both paths' tests; committed, staged, unstaged and untracked changes
# all count, and a test adds the four tests that read every test file. Any doubt selects every test: a path no row matches, a `named` path no test names (the
# selector's own test, whose fixture names real paths, never counts as naming one), no origin/main.
# An empty selection says so on stderr. bin/ goes by reach: a change to a function the go arm reaches
# selects the tests that run that arm (directly, through a wrapper function or a hook), a test that
# sources the lib and calls a caller, and the bin floor, not a test that runs only the stop arm; a
# call by a built name, a test that runs swarm.sh with no command word and a function no test reaches
# each select every test, and say why. --known keeps only the row's floor of each path that would select every
# test and names it (a bin/ path alone, when the bin/ paths together would), or every path when git fails.
# --run hands --known's list to a stub make with JOBS=4, naming the paths it leaves to CI, or runs
# nothing and says so; it never runs every test. On a branch whose only new commit is a clean merge of the
# base it runs nothing and says why; a commit of its own, a resolved conflict, a merge of another branch,
# an uncommitted file, a branch origin never had or one rewound past origin's copy runs the tests. On a slow machine (a git whose --version sleeps 0.6 s),
# --run and make test send the file to test-docker.sh when docker answers, or triple its timeout when not;
# a nested run, one inside docker, one with SWARM_SLOW_CHECK=off and one under a run's tests skip the check.
# --functions names the bin/ functions and dispatch arms a change reaches,
# from both sides of the diff, and the functions that run a changed .py; a line in no function, or a
# .py no function runs, gives full. A Go file under cmd/ selects the Go row's tests, one under internal/merge/
# or the _poll-cache entry ci_gate_cases_test.sh and poll_cache_lock_test.sh beside them, and a marker under bin/ported/ the tests that read the markers. Last,
# --check-map: it names each unmapped path under bin/, scripts/, commands/, hooks/ and docs/, and each
# unmapped Go file, go.mod or go.sum anywhere, refuses a map that lists a missing test, and passes the
# real repo's ls-files.
# A helper under tests/ that only a fixture names selects the tests that source the fixture.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SEL="${REPO}/scripts/select-tests.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
export HOME="${tmp}/home"   # the slow-machine cases start top-level runs: no ~/.swarm/test-cap of the real one
trap 'rm -rf "${tmp}"' EXIT
G="${tmp}/repo"; fails=0
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
# The fixture's git reads no user or system config: a global setting that signs commits would use
# the user's key and fail with a cold agent.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

check() { # <name> <got> <want>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
lines() { printf '%s\n' "$@" | LC_ALL=C sort -u; }

# The fixture: the files the cases change, the real map, each row's floor tests (which name none of
# those files), the selector's own test naming a hook it does not test, and a test naming each named
# path, one per test.
DOC_FLOOR=(); for t in doc_check features llms config epic_codex board_pr merge skill removed flow_sections command_names epic_briefs plan_epic upgrade_backlog; do DOC_FLOOR+=("tests/${t}_test.sh"); done
CMD_FLOOR=(); for t in doc_check roles epic_codex skill removed command_names; do CMD_FLOOR+=("tests/${t}_test.sh"); done
SHELL_FLOOR=(tests/loose_match_test.sh tests/timeouts_test.sh)
BIN_FLOOR=(); for t in agent_state command_names doc_check events_fixture events_tail_agents events_tail_flow events_tail_lead events_tail_merge events_tail_stall events lib_path loose_match outcome_scan removed roles skill timeouts port_sites port_copies port_swarm_names port_locks port_names port_fields; do BIN_FLOOR+=("tests/${t}_test.sh"); done
HOOK_FLOOR=("${SHELL_FLOOR[@]}" tests/port_sites_test.sh tests/port_copies_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_names_test.sh tests/port_fields_test.sh)
SHIM_FLOOR=("${SHELL_FLOOR[@]}" tests/removed_test.sh tests/port_sites_test.sh tests/port_copies_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_names_test.sh tests/port_fields_test.sh)
RULES_FLOOR=(tests/epic_briefs_test.sh tests/review_test.sh tests/llms_test.sh tests/doc_check_test.sh)
TEST_FLOOR=(tests/sleep_scale_test.sh tests/test_cap_test.sh tests/removed_test.sh tests/test_shard_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)
git init -q -b main "${G}"
mkdir -p "${G}/bin/lib" "${G}/bin/gh-shim" "${G}/board/stories" "${G}/commands" "${G}/docs" "${G}/hooks" "${G}/scripts" "${G}/tests"
for f in bin/lib/x.sh bin/gh-shim/gh board/stories/a.md board/stories/README.md commands/swarm.md commands/plan-epic.md docs/method.md \
  hooks/merge-guard.sh hooks/agent-state.sh scripts/board-only.sh scripts/test.sh Makefile tests/helper.sh rules.md; do echo base > "${G}/${f}"; done
cp "${REPO}/scripts/test-map.tsv" "${G}/scripts/"
for t in "${DOC_FLOOR[@]}" "${CMD_FLOOR[@]}" "${SHIM_FLOOR[@]}" "${TEST_FLOOR[@]}" "${BIN_FLOOR[@]}" "${RULES_FLOOR[@]}" tests/board_readme_test.sh tests/retro_test.sh tests/retro_findings_test.sh tests/retro_incidents_test.sh tests/retro_reaped_test.sh tests/retro_recurring_test.sh tests/handover_test.sh tests/build_test.sh tests/binary_dispatch_test.sh tests/nopy_test.sh tests/dropped_lines_test.sh tests/merge_rules_test.sh tests/merge_rules_gates_test.sh tests/ci_gate_cases_test.sh tests/poll_cache_lock_test.sh tests/non_fix_cache_test.sh tests/non_fix_test.sh tests/next_test.sh tests/optimise_test.sh tests/doctor_test.sh tests/stalls_test.sh tests/next_release_test.sh tests/reconcile_combined_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The review carry's row (internal/merge/carry*.go cmd/swarm/carry*.go) names these.
for t in tests/review_head_test.sh tests/merge_base_accept_test.sh tests/review_agent_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The poll loop's row (internal/herdrwait/poll_loop*.go cmd/swarm/poll_loop*.go) names these.
for t in tests/wait_poll_loop_test.sh tests/wait_stall_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The Go sections' row's test (internal/sections), which the selector needs on disk.
echo 'echo floor' > "${G}/tests/conductor_wakes_test.sh"
# The flow sections' row (internal/sections/flow_*.go and the packages they share) names these too.
for t in flow_holds flow_panes flow_start_failures flow_tell_refusals flow_run_times flow_test_runs gh_calls incidents intervene ci_health exact_names flow time_in_state start_cold_shell; do echo 'echo floor' > "${G}/tests/${t}_test.sh"; done
# The flow review sections' tests, which that row names too.
for t in flow_review_loops review_yield rework flow_totals flow_merges prediction_scores; do echo 'echo floor' > "${G}/tests/${t}_test.sh"; done
# The list-file row's tests (internal/listfile, the clash rule and merge's union), which the selector needs on disk.
for t in tests/merge_base_moved_test.sh tests/concurrency_check_test.sh tests/epic_overlap_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The clash check's rows' row (internal/touchesrows/rows*.go cmd/swarm/touches_rows*.go) names these too.
for t in tests/stacked_test.sh tests/board_state_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# unblock's board read's row (internal/unblockscan/** cmd/swarm/unblock_scan*.go) names these too.
for t in tests/unblock_scan_test.sh tests/backlog_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The stacked builder's text row (internal/stacktext/** cmd/swarm/stack_text*.go) names this too.
echo 'echo floor' > "${G}/tests/stacked_restack_test.sh"
# flow's ci_health row (internal/sections/flow_ci_health.go internal/cihealth/**) names this too.
echo 'echo floor' > "${G}/tests/ci_health_limit_test.sh"
# The guard's story-branch merge row (internal/guard/** cmd/swarm/stack_allow*.go) names this too.
echo 'echo floor' > "${G}/tests/merge_guard_test.sh"
# The stacked PR's parents row (internal/stackparents/** cmd/swarm/stack_parents*.go) names this too.
echo 'echo floor' > "${G}/tests/fail_lines_test.sh"
# The merge waiter's row (internal/merge/waiter_ends*.go cmd/swarm/merge_waiter*.go) names these too.
for t in tests/merge_waiter_test.sh tests/merge_lock_test.sh tests/merge_queue_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The board lock's row (internal/boardlock/** cmd/swarm/board_lock*.go) names these too.
for t in tests/board_lock_test.sh tests/reconcile_pull_test.sh tests/close_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The stacked builder's text row (internal/stacktext/** cmd/swarm/stack_text*.go) names this too.
echo 'echo floor' > "${G}/tests/stacked_restack_test.sh"
# watch's merged line's row (internal/watch/** cmd/swarm/watch_merged*.go) names this too.
echo 'echo floor' > "${G}/tests/watch_test.sh"
# status's Agents rows' row (internal/statusagents/** cmd/swarm/status_agents*.go) names these too.
for t in tests/status_states_test.sh tests/status_time_limit_test.sh tests/status_section_budget_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# where's _agent-where row (cmd/swarm/agent_where*.go) names these too.
for t in tests/where_test.sh tests/agent_labels_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# close's _close-cut row (internal/closeagent/cut*.go cmd/swarm/close_cut*.go) names this too.
echo 'echo floor' > "${G}/tests/name_cut_test.sh"
# upgrade's _whats-new row (internal/whatsnew/** cmd/swarm/whats_new*.go) names these too.
for t in tests/upgrade_test.sh tests/upgrade_detached_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# upgrade's _upgrade-closed row (internal/upgradeclosed/** cmd/swarm/upgrade_closed*.go) names this too.
echo 'echo floor' > "${G}/tests/upgrade_reads_test.sh"
# The held review record's row (internal/review/held*.go cmd/swarm/review_held*.go) names this too.
echo 'echo floor' > "${G}/tests/review_held_test.sh"
# A passed story's red runs' row (internal/review/redruns*.go cmd/swarm/red_runs*.go) names this too.
echo 'echo floor' > "${G}/tests/review_handoff_gaps_test.sh"
# delete_item's _finish-safe row (internal/finishsafe/** cmd/swarm/finish_safe*.go) names this too.
echo 'echo floor' > "${G}/tests/finish_test.sh"
# login_expired's _login-expired row (cmd/swarm/login_expired*.go) names these too.
for t in tests/epic_wait_test.sh tests/next_agents_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# sign_blocked's _sign-blocked row (internal/signing/** and cmd/swarm/sign_blocked*.go) names this too.
echo 'echo floor' > "${G}/tests/agent_liveness_test.sh"
# A pane codex's start flags' row (internal/codexstart/** cmd/swarm/codex_web*.go) names this too.
echo 'echo floor' > "${G}/tests/codex_test.sh"
# lead-stop's row (internal/leadstop/** cmd/swarm/lead_stop*.go) names these too.
for t in tests/lead_stop_test.sh tests/live_logs_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# The lead-bottleneck line's row (internal/leadqueue/bottleneck*.go cmd/swarm/lead_bottleneck*.go) names this too.
echo 'echo floor' > "${G}/tests/lead_bottleneck_test.sh"
# wait --lead's outage row (internal/leadqueue/outage*.go internal/adapter/herdr/reach*.go) names this too.
echo 'echo floor' > "${G}/tests/wait_lead_outage_test.sh"
# wait --lead's _stuck-kinds row (internal/screen/lead_kind*.go cmd/swarm/stuck_kinds*.go) names these too.
for t in tests/stuck_work_watch_test.sh tests/wait_lead_test.sh tests/lead_queue_wait_test.sh tests/tell_blocked_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# goal_entry's _goal-entry row (internal/goalentry/** cmd/swarm/goal_entry*.go) names this too.
echo 'echo floor' > "${G}/tests/epic_goal_test.sh"
# restart's _restart-took row (internal/sessions/restart*.go cmd/swarm/restart_took*.go) names this too.
echo 'echo floor' > "${G}/tests/restart_test.sh"
# stalls' row (internal/stalls/** cmd/swarm/stalls*.go cmd/swarm/review_idle.go) names this too.
echo 'echo floor' > "${G}/tests/review_idle_test.sh"
# dataset's _dataset row (internal/dataset/** cmd/swarm/dataset*.go) names this too.
echo 'echo floor' > "${G}/tests/dataset_test.sh"
# outcomes' row reader's row (internal/outcomesrows/** cmd/swarm/outcomesrows*.go) names these too.
for t in tests/outcomes_test.sh tests/subagent_cost_test.sh tests/cost_test.sh tests/model_fit_test.sh tests/flow_test.sh; do echo 'echo floor' > "${G}/${t}"; done
# outcomes' join and retro's runner's row (internal/outcomesjoin/** internal/recurring/** ...) names this too.
echo 'echo floor' > "${G}/tests/recurring_kinds_test.sh"
# The drive's row (internal/drive/** cmd/swarm/drive*.go) names this one.
echo 'echo floor' > "${G}/tests/wait_lead_drive_test.sh"
echo 'echo floor' > "${G}/tests/diff_run_test.sh"
echo 'echo floor' > "${G}/tests/diff_run_hooks_test.sh"
echo 'echo floor' > "${G}/tests/diff_allow_test.sh"
echo 'echo hooks/agent-state.sh' > "${G}/tests/select_tests_test.sh"
echo 'cat docs/method.md' > "${G}/tests/names_method_test.sh"
echo 'cat commands/swarm.md' > "${G}/tests/names_swarm_test.sh"
echo 'cat commands/plan-epic.md' > "${G}/tests/names_plan_epic_test.sh"
echo 'bash hooks/merge-guard.sh' > "${G}/tests/names_guard_test.sh"
echo 'cp scripts/board-only.sh .' > "${G}/tests/names_gate_test.sh"
echo 'bin/gh-shim/gh api' > "${G}/tests/names_shim_test.sh"
echo 'cat commands/renamed.md' > "${G}/tests/names_renamed_test.sh"
echo 'source tests/helper.sh' > "${G}/tests/names_helper_test.sh"
# A stub only a fixture names: the test that sources the fixture names the stub through it.
echo base > "${G}/tests/stub.sh"; echo 'cp tests/stub.sh x' > "${G}/tests/via_fixture.sh"
echo 'source tests/via_fixture.sh' > "${G}/tests/names_fixture_test.sh"
echo 'cat rules.md' > "${G}/tests/names_rules_test.sh"
echo 'echo plan-swarm.md old-board-only.sh merge-guard.shx' > "${G}/tests/x_test.sh"   # near misses
# --functions' fixture: a dispatch case in bin/swarm.sh, and functions of both forms in bin/lib/x.sh,
# one of which runs named.py, which imports helper.py, which imports util.py; another imports
# inline.py after a ;. lone.py is named only in a top-level comment, quiet.py only in a comment in a
# function. named.py mentions solo.py only in a comment and aside.py only in its docstring. noted is a
# one-liner with a comment.
cat > "${G}/bin/swarm.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

# go_to — what the go arm runs.
go_to() {
  echo go $(( 1 << 2 ))
  uses_step
}

dispatch() {
  cmd="${1:-}"; shift || true
  case "${cmd}" in
    go) go_to ;;
    # halt: stop's old name
    stop|halt) echo stop
               echo stopped ;;
    *) exit 2 ;;
  esac
}

dispatch "$@"
EOF
cat > "${G}/bin/lib/x.sh" <<'EOF'
# x.sh — the fixture's helpers; it names named.py, and lone.py only here.
LIB_SETTING=1

run_named() {
  python3 bin/lib/named.py
}

sub_two() (
  # quiet.py is not run here
  echo two
)
gone() { echo gone; }
run_inline() {
  python3 -c 'import sys; sys.path.insert(0, "bin/lib"); from inline import X'
}
noted() { echo noted; }  # a one-liner with a comment
after() {
  echo after
}

step_one() {
  echo one
}

uses_step() {
  step_one
}

run_go_py() {
  python3 bin/lib/runs_go.py
}

by_var() {
  local fn="step_one"
  "$fn"
}
EOF
cat > "${G}/bin/lib/handle.sh" <<'EOF'
# handle.sh — functions that run the go arm through a name set outside them.
SW="bin/swarm.sh"
by_file_name() {
  "$SW" go
}
by_self() {
  "$0" go
}
by_swarm_var() {
  "$SWARM" go
}
EOF
cat > "${G}/bin/lib/top.sh" <<'EOF'
# top.sh — the fixture's calls at a file's top level, inside "$(...)".
top_dir() { echo d; }
top_abs() { echo "$1"; }
TOP_DIR="$(top_dir)"
TOP_ABS="$(top_abs "${TOP_DIR}")"
EOF
# reach's fixture: tests that run the go arm (directly, by a wrapper function, by a hook, by a script
# whose path to swarm.sh is unquoted, by a hook that runs it through PATH, by a hook whose function
# passes "$@" on, by a hook that passes "$@" on and names go, by a .py a function runs and the test
# runs itself), run only the stop arm, source the lib to call step_one's caller (by name, or by a
# quoted name in a variable), call step_one itself, read x.sh as text, call top.sh's functions, and
# call handle.sh's, which run the go arm through a file-level name, $0 or $SWARM.
# shellcheck disable=SC2016 # the hook's text, expanded when it runs
printf '#!/usr/bin/env bash\n"$(dirname "$0")/../bin/swarm.sh" go\n' > "${G}/hooks/runs-go.sh"
echo 'bash bin/swarm.sh go' > "${G}/tests/runs_go_test.sh"
echo 'bash bin/swarm.sh stop' > "${G}/tests/runs_stop_test.sh"
printf 'going() { bash bin/swarm.sh go "$@"; }\ngoing --fast\n' > "${G}/tests/wrapper_test.sh"
echo 'bash hooks/runs-go.sh' > "${G}/tests/hook_test.sh"
echo 'bash bin/swarm.sh go' > "${G}/scripts/start.sh"
echo 'bash scripts/start.sh' > "${G}/tests/script_test.sh"
echo 'swarm.sh go' > "${G}/hooks/bare.sh"
echo 'bash hooks/bare.sh' > "${G}/tests/bare_hook_test.sh"
printf 'source bin/lib/x.sh\nstep_one\n' > "${G}/tests/names_step_test.sh"
# shellcheck disable=SC2016 # fixture text, expanded when it runs
echo 'bash bin/swarm.sh "$@"   # go' > "${G}/hooks/fwd.sh"
# shellcheck disable=SC2016 # fixture text, expanded when it runs
echo 'bash hooks/fwd.sh "$1"' > "${G}/tests/fwd_test.sh"
printf 'f() { bash bin/swarm.sh "$@"; }\nf go\n' > "${G}/hooks/fn-fwd.sh"
echo 'bash hooks/fn-fwd.sh' > "${G}/tests/fn_fwd_test.sh"
printf 'source bin/lib/x.sh\nuses_step\n' > "${G}/tests/sources_lib_test.sh"
# shellcheck disable=SC2016 # fixture text, expanded when it runs
printf 'for f in bin/lib/*.sh; do source "$f"; done\nby_var\n' > "${G}/tests/by_var_test.sh"
echo 'wc -l bin/lib/x.sh' > "${G}/tests/reads_x_test.sh"
for f in by_file_name by_self by_swarm_var; do printf 'source bin/lib/handle.sh\n%s\n' "${f}" > "${G}/tests/${f}_test.sh"; done
printf 'source bin/lib/top.sh\ntop_dir\ntop_abs x\n' > "${G}/tests/top_test.sh"
printf 'import subprocess\nsubprocess.run(["bash", "bin/swarm.sh", "go"])\n' > "${G}/bin/lib/runs_go.py"
echo 'python3 bin/lib/runs_go.py' > "${G}/tests/py_go_test.sh"
printf '"""Prints helper.X; aside.py is only mentioned here."""\nimport helper  # solo.py is only mentioned here\nprint(helper.X)\n' \
  > "${G}/bin/lib/named.py"
echo 'print(3)' > "${G}/bin/lib/solo.py"
echo 'print(4)' > "${G}/bin/lib/aside.py"
printf 'import util\nX = util.Y\n' > "${G}/bin/lib/helper.py"
echo 'Y = 1' > "${G}/bin/lib/util.py"
echo 'print(1)' > "${G}/bin/lib/lone.py"
echo 'X = 1' > "${G}/bin/lib/inline.py"
echo 'print(2)' > "${G}/bin/lib/quiet.py"
git -C "${G}" add -A; git -C "${G}" commit -qm base
git -C "${G}" update-ref refs/remotes/origin/main HEAD
BASE="$(git -C "${G}" rev-parse HEAD)"
ALL="$(cd "${G}" && lines tests/*_test.sh)"

# sel <shell> [args] — select-tests.sh's stdout in the fixture after <shell>'s changes on a branch
# off the base; a fresh branch each time, with nothing left from the last case.
sel() {
  git -C "${G}" checkout -q -f -B case "${BASE}"; git -C "${G}" clean -qfd
  (cd "${G}" && eval "$1")
  (cd "${G}" && bash "${SEL}" "${@:2}" 2>/dev/null)
}
commit='git add -A && git commit -qm change'

check "a doc selects the doc floor and the test that names it" "$(sel "echo 1 >> docs/method.md; ${commit}")" \
  "$(lines "${DOC_FLOOR[@]}" tests/names_method_test.sh)"
check "rules.md selects the briefs' and the docs' tests its row names, and the test that names it" "$(sel "echo 1 >> rules.md; ${commit}")" \
  "$(lines "${RULES_FLOOR[@]}" tests/names_rules_test.sh)"
check "an unstaged command selects the command floor and the test that names it, no other" "$(sel 'echo 1 >> commands/swarm.md')" \
  "$(lines "${CMD_FLOOR[@]}" tests/names_swarm_test.sh)"
check "a command only its own test names still selects command_names_test.sh, which greps every command" \
  "$(sel "echo 1 >> commands/plan-epic.md; ${commit}")" "$(lines "${CMD_FLOOR[@]}" tests/names_plan_epic_test.sh)"
check "a staged hook selects the shell-scan floor and the test that names it, no other" "$(sel 'echo 1 >> hooks/merge-guard.sh; git add -A')" \
  "$(lines "${HOOK_FLOOR[@]}" tests/names_guard_test.sh)"
check "a script selects the test that names it, alone" "$(sel "echo 1 >> scripts/board-only.sh; ${commit}")" tests/names_gate_test.sh
check "the gh shim selects the shell-scan and removed-name floor and the test that names it, no other" "$(sel "echo 1 >> bin/gh-shim/gh; ${commit}")" \
  "$(lines "${SHIM_FLOOR[@]}" tests/names_shim_test.sh)"
check "scripts/test.sh selects every test" "$(sel "echo 1 >> scripts/test.sh; ${commit}")" "${ALL}"
check "the Makefile selects every test" "$(sel "echo 1 >> Makefile; ${commit}")" "${ALL}"
check "a bin/lib file's top level selects every test" "$(sel "echo 1 >> bin/lib/x.sh; ${commit}")" "${ALL}"
check "a test selects itself and the six tests that read every test file" "$(sel "echo 1 >> tests/x_test.sh; ${commit}")" \
  "$(lines "${TEST_FLOOR[@]}" tests/x_test.sh)"
check "a new untracked test selects itself and those six" "$(sel 'echo 1 > tests/new_test.sh')" "$(lines "${TEST_FLOOR[@]}" tests/new_test.sh)"
check "a test helper selects the test that names it, removed_test.sh, which greps every tests/*.sh, port_tests_list_test.sh and port_copies_test.sh" \
  "$(sel "echo 1 >> tests/helper.sh; ${commit}")" "$(lines tests/names_helper_test.sh tests/removed_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)"
check "a stub only a fixture names selects the test that sources the fixture, beside the helper row's floor" \
  "$(sel "echo 1 >> tests/stub.sh; ${commit}")" "$(lines tests/names_fixture_test.sh tests/removed_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)"
check "a differential-run fixture file selects diff_run_test.sh, which loads every one by a glob, diff_run_hooks_test.sh, which runs the hook ones, removed_test.sh, port_tests_list_test.sh and port_copies_test.sh" \
  "$(sel "echo x > tests/diff_fixtures_x.sh; ${commit}")" "$(lines tests/diff_run_test.sh tests/diff_run_hooks_test.sh tests/removed_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)"
check "an allow list entry selects diff_allow_test.sh, which parses every entry on disk" \
  "$(sel "mkdir -p scripts/allow/stage-1 && echo x > scripts/allow/stage-1/a.md; ${commit}")" tests/diff_allow_test.sh
check "a Go file selects doc_check_test.sh, which checks the docs that name Go paths, the port tests that scan Go, command_names_test.sh, which greps it for a bare /swarm, binary_dispatch_test.sh, which runs the binary, removed_test.sh, which greps it for a removed name, and events_fixture_test.sh, whose redact.py takes its words from it, and no other" \
  "$(sel "mkdir -p cmd/swarm && echo 'package main' > cmd/swarm/main.go; ${commit}")" \
  "$(lines tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a dropped-lines Go file selects the tests that drive its check (dropped_lines_test.sh, merge_rules_test.sh, merge_rules_gates_test.sh and nopy_test.sh) beside the Go row's, as its row comes first" \
  "$(sel "mkdir -p internal/merge && echo 'package merge' > internal/merge/dropped_diff.go; ${commit}")" \
  "$(lines tests/dropped_lines_test.sh tests/merge_rules_test.sh tests/merge_rules_gates_test.sh tests/nopy_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a change to ci_gate's Go alone selects ci_gate_cases_test.sh, which runs its case files on the binary, beside the Go floor, and no other" \
  "$(sel "mkdir -p internal/merge && echo 'package merge' > internal/merge/cigate.go; ${commit}")" \
  "$(lines tests/ci_gate_cases_test.sh tests/poll_cache_lock_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a change to the _poll-cache entry alone selects poll_cache_lock_test.sh, which runs its command form and lock, with the merge row's tests, and no other" \
  "$(sel "mkdir -p cmd/swarm && echo 'package main' > cmd/swarm/pollcache.go; ${commit}")" \
  "$(lines tests/ci_gate_cases_test.sh tests/poll_cache_lock_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a marker under bin/ported/ selects the tests that read the markers, binary_dispatch_test.sh and the port list tests, and no other" \
  "$(sel "mkdir -p bin/ported && : > bin/ported/x; ${commit}")" \
  "$(lines tests/doc_check_test.sh tests/skill_test.sh tests/port_names_test.sh tests/events_test.sh tests/binary_dispatch_test.sh tests/port_sites_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh)"
check "a board story selects nothing" "$(sel "echo 1 >> board/stories/a.md; ${commit}")" ""
check "a board README selects the test that checks it against its template" "$(sel "echo 1 >> board/stories/README.md; ${commit}")" \
  tests/board_readme_test.sh
check "a rename selects for both paths" "$(sel "git mv commands/swarm.md commands/renamed.md; ${commit}")" \
  "$(lines "${CMD_FLOOR[@]}" tests/names_renamed_test.sh tests/names_swarm_test.sh)"
check "an untracked file no row matches selects every test" "$(sel 'echo 1 > notes.txt')" "${ALL}"
check "a named file only the selector's own test names selects every test" "$(sel "echo 1 >> hooks/agent-state.sh; ${commit}")" "${ALL}"
check "a mapped and an unmapped file together select every test" "$(sel 'echo 1 >> commands/swarm.md; echo 1 > notes.txt')" "${ALL}"
check "no origin/main selects every test" \
  "$(sel "echo 1 >> board/stories/a.md; ${commit}; git update-ref -d refs/remotes/origin/main")" "${ALL}"
git -C "${G}" update-ref refs/remotes/origin/main "${BASE}"
sel 'echo 1 > notes.txt' > /dev/null
check "it says why it selects every test" "$(cd "${G}" && bash "${SEL}" 2>&1 >/dev/null)" \
  "select-tests: every test: notes.txt: no row in scripts/test-map.tsv matches it"
sel "echo 1 >> board/stories/a.md; ${commit}" > /dev/null
check "an empty selection says so on stderr" "$(cd "${G}" && bash "${SEL}" 2>&1 >/dev/null)" \
  "select-tests: no test file covers this branch's changes"

# reach: the bin/ row, by function.
GO=(tests/runs_go_test.sh tests/wrapper_test.sh tests/hook_test.sh tests/script_test.sh tests/bare_hook_test.sh
  tests/fn_fwd_test.sh tests/fwd_test.sh tests/py_go_test.sh tests/by_file_name_test.sh tests/by_self_test.sh tests/by_swarm_var_test.sh)
X_NAMERS=(tests/sources_lib_test.sh tests/names_step_test.sh tests/reads_x_test.sh)   # source or read x.sh
check "a function the go arm reaches selects the go tests (handle.sh's through a file-level name, \$0 and \$SWARM), its callers' (by_var's through a quoted name), x.sh's namers and the bin floor, not the stop test" \
  "$(sel "perl -pi -e 's/echo one/echo 1/' bin/lib/x.sh; ${commit}")" "$(lines "${GO[@]}" "${X_NAMERS[@]}" tests/by_var_test.sh "${BIN_FLOOR[@]}")"
check "a deleted function still selects the tests of its callers" \
  "$(sel "perl -0pi -e 's/step_one\\(\\) \\{\\n  echo one\\n\\}\\n//' bin/lib/x.sh; ${commit}")" \
  "$(lines "${GO[@]}" "${X_NAMERS[@]}" tests/by_var_test.sh "${BIN_FLOOR[@]}")"
check "the stop arm (and its other name, halt) selects the test that runs it, swarm.sh's namers and the bin floor, no other" \
  "$(sel "perl -pi -e 's/echo stop/echo stopping/' bin/swarm.sh")" \
  "$(lines tests/runs_stop_test.sh tests/runs_go_test.sh tests/wrapper_test.sh "${BIN_FLOOR[@]}")"
check "a call after an arithmetic shift (\$(( 1 << 2 ))) still reaches its arm" \
  "$(sel "perl -pi -e 's/^  step_one\\b/  step_one; :/' bin/lib/x.sh; ${commit}")" "$(lines "${GO[@]}" "${X_NAMERS[@]}" "${BIN_FLOOR[@]}")"
# why — what select-tests.sh says on stderr in the fixture as the last case left it.
why() { (cd "${G}" && { bash "${SEL}" > /dev/null; } 2>&1); }
check "a function a top-level line calls in \"\$(...)\" selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo d;/echo e;/' bin/lib/top.sh; ${commit}")|$(why)" \
  "${ALL}|select-tests: every test: bin/lib/top.sh:top_dir: top_dir runs outside any function, at bin/lib/top.sh:4"
check "a function a top-level line calls in \"\$(... args)\" selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo \"\\\$1\";/echo \"\\\$1\/\";/' bin/lib/top.sh; ${commit}")|$(why)" \
  "${ALL}|select-tests: every test: bin/lib/top.sh:top_abs: top_abs runs outside any function, at bin/lib/top.sh:5"
check "a call by a built name that may be the function selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo one/echo 1/; s/^  step_one\\b/  \"step_\\\${1:-one}\"/' bin/lib/x.sh; ${commit}")|$(why)" \
  "${ALL}|select-tests: every test: bin/lib/x.sh:step_one: bin/lib/x.sh:26 calls a function by a name it builds, which may be step_one"
check "a variable set to a built name and run selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo one/echo 1/; s/^  step_one\\b/  fn=\"step_\\\${1:-one}\"; \"\\\$fn\"/' bin/lib/x.sh; ${commit}")|$(why)" \
  "${ALL}|select-tests: every test: bin/lib/x.sh:step_one: bin/lib/x.sh:26 calls a function by a name it builds, which may be step_one"
check "a test that runs swarm.sh with no command word selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo one/echo 1/' bin/lib/x.sh; echo 'for c in a b; do bash bin/swarm.sh \"\$c\"; done' > tests/blind_test.sh")|$(why)" \
  "$(lines "${ALL}" tests/blind_test.sh)|select-tests: every test: tests/blind_test.sh runs swarm.sh with no command word in it"
check "a function no test reaches selects every test, and says so" \
  "$(sel "perl -pi -e 's/echo two/echo 2/' bin/lib/x.sh; ${commit}")|$(why)" \
  "${ALL}|select-tests: every test: bin/lib/x.sh:sub_two: no test reaches it"

# --known, on the bin/ fixture above: a top-level call in top.sh would select every test for the
# bin/ paths together, so top.sh keeps only its floor and the test that names it, and x.sh's
# step_one still selects its tests.
check "--known keeps a hook's floor when no test names it, and names the hook" \
  "$(sel "echo 1 >> hooks/agent-state.sh; ${commit}" --known)|$( (cd "${G}" && { bash "${SEL}" --known > /dev/null; } 2>&1) )" \
  "$(lines "${HOOK_FLOOR[@]}")|select-tests: hooks/agent-state.sh: not run here, as CI's full run covers it: no test names agent-state.sh"
check "--known keeps a bin/ path's floor when it cannot follow it, selects for the bin/ path it can, and names the first" \
  "$(sel "perl -pi -e 's/echo d;/echo e;/' bin/lib/top.sh; perl -pi -e 's/echo one/echo 1/' bin/lib/x.sh; ${commit}" --known)|$( (cd "${G}" && { bash "${SEL}" --known > /dev/null; } 2>&1) )" \
  "$(lines "${GO[@]}" "${X_NAMERS[@]}" tests/by_var_test.sh tests/top_test.sh "${BIN_FLOOR[@]}")|select-tests: bin/lib/top.sh: not run here, as CI's full run covers it: bin/lib/top.sh:top_dir: top_dir runs outside any function, at bin/lib/top.sh:4"
check "--known with no origin/main selects nothing and says every path is left to CI" \
  "$(sel "echo 1 >> board/stories/a.md; ${commit}; git update-ref -d refs/remotes/origin/main" --known)|$( (cd "${G}" && { bash "${SEL}" --known > /dev/null; } 2>&1) | sed 's/failed: .*/failed: …/')" \
  "|select-tests: every path: not run here, as CI's full run covers it: git merge-base failed: …"
git -C "${G}" update-ref refs/remotes/origin/main "${BASE}"

# --functions, on the bin/ fixture above.
fn() { sel "$1" --functions; }
check "an edit inside a function gives that function" \
  "$(fn "perl -pi -e 's/echo two/echo 2/' bin/lib/x.sh; ${commit}")" bin/lib/x.sh:sub_two
check "edits to a dispatch arm's line and its next line give each arm's commands" \
  "$(fn "perl -pi -e 's/go_to ;;/go_to \"\\\$@\" ;;/; s/echo stopped/echo halted/' bin/swarm.sh")" \
  "$(lines 'bin/swarm.sh:arm go' 'bin/swarm.sh:arm halt' 'bin/swarm.sh:arm stop')"
check "an edit to the comment above an arm gives that arm" \
  "$(fn "perl -pi -e 's/old name/former name/' bin/swarm.sh")" "$(lines 'bin/swarm.sh:arm halt' 'bin/swarm.sh:arm stop')"
check "an edit to a function's doc comment gives that function" \
  "$(fn "perl -pi -e 's/what the go arm runs/the go arm/' bin/swarm.sh; ${commit}")" bin/swarm.sh:go_to
check "a deleted function gives its name from the base" \
  "$(fn "perl -ni -e 'print unless /^gone\\(\\)/' bin/lib/x.sh; ${commit}")" bin/lib/x.sh:gone
check "an edit at file top level gives full" "$(fn "perl -pi -e 's/LIB_SETTING=1/LIB_SETTING=2/' bin/lib/x.sh; ${commit}")" full
check "--functions says why it gives full" "$(cd "${G}" && bash "${SEL}" --functions 2>&1 >/dev/null)" \
  "select-tests: full: bin/lib/x.sh:2 at the base is in no function"
check "a new function with its doc comment gives that function alone" \
  "$(fn "printf '\\n# added — new\\nadded() {\\n  :\\n}\\n' >> bin/lib/x.sh; ${commit}")" bin/lib/x.sh:added
check "a new untracked .sh gives its functions" \
  "$(fn "printf '# new.sh\\nNEW=1\\nnew_one() {\\n  :\\n}\\nnew_two() { :; }\\n' > bin/lib/new.sh")" \
  "$(lines bin/lib/new.sh:new_one bin/lib/new.sh:new_two)"
check "a mode change to a bin file gives full" "$(fn "chmod +x bin/lib/x.sh; ${commit}")" full
check "an edit to a .py gives the shell functions whose bodies name it" "$(fn 'echo 1 >> bin/lib/named.py')" bin/lib/x.sh:run_named
check "an edit to a .py two imports away gives the functions that run the first" \
  "$(fn "echo 'Z = 2' >> bin/lib/util.py; ${commit}")" bin/lib/x.sh:run_named
check "an edit to a .py imported after a ; gives the function that imports it" \
  "$(fn "echo 'Y = 2' >> bin/lib/inline.py; ${commit}")" bin/lib/x.sh:run_inline
check "a .py named only in a top-level comment gives full" "$(fn "echo 1 >> bin/lib/lone.py; ${commit}")" full
check "a .py named only in a comment in a function gives full" "$(fn "echo 1 >> bin/lib/quiet.py; ${commit}")" full
check "a .py named only in another .py's comment gives full" "$(fn "echo 1 >> bin/lib/solo.py; ${commit}")" full
check "a .py named only in another .py's docstring gives full" "$(fn "echo 1 >> bin/lib/aside.py; ${commit}")" full
check "a .py a script runs gives full" \
  "$(fn "echo 'python3 bin/lib/named.py' >> scripts/board-only.sh; echo 1 >> bin/lib/named.py")" full
check "a .py a test runs gives full" \
  "$(fn "echo 'python3 bin/lib/named.py' > tests/direct_test.sh; echo 1 >> bin/lib/named.py")" full
check "an edit after a one-liner with a comment gives the next function" \
  "$(fn "perl -pi -e 's/echo after/echo later/' bin/lib/x.sh; ${commit}")" bin/lib/x.sh:after
check "a function it cannot parse gives full" \
  "$(fn "printf 'odd() { echo x; } ; echo y\\nlater() {\\n  :\\n}\\n' >> bin/lib/x.sh; ${commit}")" full
check "--functions reads no map" \
  "$(fn "echo bad > scripts/test-map.tsv; perl -pi -e 's/echo two/echo 2/' bin/lib/x.sh")" bin/lib/x.sh:sub_two
check "a change outside bin/ gives no function" "$(fn "echo 1 >> docs/method.md; ${commit}")" ""
check "--functions says so on stderr when it gives no function" "$(cd "${G}" && bash "${SEL}" --functions 2>&1 >/dev/null)" \
  "select-tests: no bin/ function: no change reaches a function in bin/swarm.sh, bin/lib/*.sh or bin/lib/*.py"
check "no origin/main gives full" \
  "$(fn "echo 1 >> bin/lib/named.py; git update-ref -d refs/remotes/origin/main")" full
git -C "${G}" update-ref refs/remotes/origin/main "${BASE}"

# --run: a stub make records its arguments and any SHARD it was left.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/make" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$@" "SHARD \${SHARD-unset}" > "${tmp}/make.args"
STUB
chmod +x "${tmp}/bin/make"
out="$(PATH="${tmp}/bin:${PATH}" SHARD=1/8 sel 'echo 1 >> commands/swarm.md; echo 1 >> docs/method.md' --run)"
want="$(lines "${DOC_FLOOR[@]}" "${CMD_FLOOR[@]}" tests/names_method_test.sh tests/names_swarm_test.sh | tr '\n' ' ')"
check "--run runs make test on the whole selection, JOBS=4, with no SHARD" "${out}|$(cat "${tmp}/make.args")" \
  "|$(printf '%s\n' test "TESTS=${want% }" JOBS=4 "SHARD unset")"
rm -f "${tmp}/make.args"
out="$(cd "${G}" && PATH="${tmp}/bin:${PATH}" bash "${SEL}" --run --functions 2>&1)" && rc=0 || rc=$?
check "--run with --functions is refused and runs nothing" "${out}|${rc}|$([[ -e "${tmp}/make.args" ]] && echo ran)" \
  "select-tests: --run takes no other option but --docker, so it cannot run --functions' or --check-map's output|2|"
rm -f "${tmp}/make.args"
out="$(PATH="${tmp}/bin:${PATH}" SHARD=1/8 sel 'echo 1 >> commands/swarm.md' --run --docker)"
want="$(lines "${CMD_FLOOR[@]}" tests/names_swarm_test.sh | tr '\n' ' ')"
check "--run --docker runs make test-docker on the same selection, JOBS=4, with no SHARD" "${out}|$(cat "${tmp}/make.args")" \
  "|$(printf '%s\n' test-docker "TESTS=${want% }" JOBS=4 "SHARD unset")"
rm -f "${tmp}/make.args"
out="$(cd "${G}" && PATH="${tmp}/bin:${PATH}" bash "${SEL}" --run --docker --functions 2>&1)" && rc=0 || rc=$?
check "--run --docker with --functions is refused and runs nothing" "${out}|${rc}|$([[ -e "${tmp}/make.args" ]] && echo ran)" \
  "select-tests: --run takes no other option but --docker, so it cannot run --functions' or --check-map's output|2|"
out="$(PATH="${tmp}/bin:${PATH}" sel "echo 1 >> board/stories/a.md; ${commit}" --run)"
check "--run on an empty selection runs nothing and says so" "${out}|$([[ -e "${tmp}/make.args" ]] && echo ran)" \
  "select-tests: nothing to run|"
# run_all — select-tests.sh --run's stdout and stderr in the fixture as the last case left it, then its exit status.
run_all() { (cd "${G}" && PATH="${tmp}/bin:${PATH}" bash "${SEL}" --run 2>&1) && echo "rc 0" || echo "rc $?"; }
LEFT="select-tests: notes.txt: not run here, as CI's full run covers it: no row in scripts/test-map.tsv matches it"
sel 'echo 1 >> commands/swarm.md; echo 1 > notes.txt' > /dev/null
out="$(run_all)"
want="$(lines "${CMD_FLOOR[@]}" tests/names_swarm_test.sh | tr '\n' ' ')"
check "--run with a mapped and an unmapped file runs only the mapped file's tests and names the unmapped one" \
  "${out}|$(cat "${tmp}/make.args")" "$(printf '%s\n' "${LEFT}" "rc 0")|$(printf '%s\n' test "TESTS=${want% }" JOBS=4 "SHARD unset")"
rm -f "${tmp}/make.args"
sel 'echo 1 > notes.txt' > /dev/null
out="$(run_all)"
check "--run with only an unmapped file runs nothing, exits 0 and says CI covers it" "${out}|$([[ -e "${tmp}/make.args" ]] && echo ran)" \
  "$(printf '%s\n' "${LEFT}" "select-tests: nothing to run" "rc 0")|"

# The slow-machine check (scripts/test.sh), reached through select-tests.sh --run and through make test.
# The fixture S has the real Makefile and a scripts/test.sh that runs the real runner, so its runs reuse
# this run's binary; its map sends notes/** to tests/slow_fx_test.sh, which sleeps FX_SLEEP seconds.
# The stubs: slow/git, whose --version (the start the check times) sleeps 0.6 s and is logged; dock/docker,
# whose daemon answers and whose run logs SWARM_IN_DOCKER and the container's make arguments, then exits 7;
# nodock/docker, whose daemon does not answer. If test.sh stopped sending a slow machine with docker to
# test-docker.sh (or lost TESTS, JOBS or its status), stopped raising the watchdog's timeout with none,
# or ran the check in a nested run, inside docker, with SWARM_SLOW_CHECK=off or under a run's tests,
# or test-docker.sh stopped setting SWARM_IN_DOCKER, a case below goes red.
S="${tmp}/slow"; SB="${tmp}/slowbin"; real_git="$(command -v git)"
mkdir -p "${S}/scripts" "${S}/tests" "${S}/notes" "${SB}/slow" "${SB}/dock" "${SB}/nodock" "${HOME}"
git init -q -b main "${S}"
cp "${REPO}/Makefile" "${S}/"
printf '#!/usr/bin/env bash\nexec bash %q "$@"\n' "${REPO}/scripts/test.sh" > "${S}/scripts/test.sh"
printf 'notes/**\ttests/slow_fx_test.sh\n' > "${S}/scripts/test-map.tsv"
# shellcheck disable=SC2016 # the fixture test expands it
printf '%s\n' 'sleep "${FX_SLEEP:-0}"' 'echo slept' > "${S}/tests/slow_fx_test.sh"
echo base > "${S}/notes/a.md"
git -C "${S}" add -A && git -C "${S}" commit -qm base && git -C "${S}" update-ref refs/remotes/origin/main HEAD
echo 1 >> "${S}/notes/a.md" && git -C "${S}" commit -qam change
cat > "${SB}/slow/git" <<STUB
#!/usr/bin/env bash
if [[ "\${1:-}" == --version ]]; then echo version >> "${tmp}/git.versions"; sleep 0.6; fi
exec "${real_git}" "\$@"
STUB
cat > "${SB}/dock/docker" <<STUB
#!/usr/bin/env bash
[[ "\${1:-}" == run ]] || exit 0
on=""
for a in "\$@"; do
  [[ "\${a}" != SWARM_IN_DOCKER=1 ]] || echo "env \${a}" >> "${tmp}/docker.log"
  [[ -z "\${on}" ]] || echo "make \${a}" >> "${tmp}/docker.log"
  [[ "\${a}" != test-docker ]] || on=1
done
exit 7
STUB
printf '#!/bin/sh\nexit 1\n' > "${SB}/nodock/docker"
chmod +x "${SB}"/*/*
# in_s <PATH dirs> [NAME=value...] <command>... — the command in S as a top-level run (TEST_SH_RUN and
# TEST_SH_SLOW_CHECK, which this run gave this test, dropped; a NAME=value puts one back), under this
# file's HOME (no test cap) and with no runs log, the stub dirs first on PATH; its output, then "rc <status>".
in_s() {
  local dirs="$1"; shift
  rm -f "${tmp}/git.versions" "${tmp}/docker.log"
  (cd "${S}" && env -u TEST_SH_RUN -u TEST_SH_SLOW_CHECK TEST_RUNS_LOG= PATH="${dirs}:${PATH}" "$@" 2>&1) && echo "rc 0" || echo "rc $?"
}
# seen <output> — the verdict line, whether make reported its recipe's exit 7, whether the file ran here
# and how it ended, what the docker stub logged and whether the check timed git.
seen() {
  local ran
  ran="$(grep -E '^(ok   |FAIL |TIMEOUT )tests/slow_fx_test.sh' <<< "$1" | head -1 | cut -d' ' -f1)" || true
  printf '%s|%s|%s|%s|%s' "$(head -1 <<< "$1")" "$(grep -cE 'Error 7$' <<< "$1")" "${ran:-not run}" \
    "$(cat "${tmp}/docker.log" 2>/dev/null)" "$([[ -s "${tmp}/git.versions" ]] && echo checked || echo unchecked)"
}
for how in sel mk; do
  if [[ "${how}" == sel ]]; then jobs=4 cmd=(bash "${SEL}" --run); else jobs=3 cmd=(make test TESTS=tests/slow_fx_test.sh JOBS=3); fi
  dock="$(printf '%s\n' "env SWARM_IN_DOCKER=1" "make test" "make JOBS=${jobs}" "make TESTS=tests/slow_fx_test.sh")"
  out="$(in_s "${SB}/slow:${SB}/dock" "${cmd[@]}")"
  check "${how}: a slow machine with docker runs the file through test-docker.sh with its TESTS and JOBS, and exits with its status" \
    "$(seen "${out}")|$(tail -1 <<< "${out}")" "docker|1|not run|${dock}|checked|rc 2"
  out="$(in_s "${SB}/slow:${SB}/nodock" TEST_FILE_TIMEOUT=2 FX_SLEEP=3 "${cmd[@]}")"
  check "${how}: a slow machine with no docker gives the file three times its timeout, so a 3 s file passes under TEST_FILE_TIMEOUT=2" \
    "$(seen "${out}")|$(tail -1 <<< "${out}")" "timeout 6|0|ok||checked|rc 0"
  for skip in "TEST_SH_RUN=${TEST_SH_RUN:-}" SWARM_IN_DOCKER=1; do
    out="$(in_s "${SB}/slow:${SB}/dock" "${skip}" "${cmd[@]}")"
    check "${how}: a run with ${skip%%=*} set (nested, or inside docker) never runs the check" \
      "$(seen "${out}" | cut -d'|' -f3-)|$(tail -1 <<< "${out}")" "ok||unchecked|rc 0"
  done
done
# The control, with the check off so the host's own speed cannot raise the limit.
out="$(in_s "${SB}/slow:${SB}/nodock" SWARM_SLOW_CHECK=off TEST_FILE_TIMEOUT=2 FX_SLEEP=3 make test TESTS=tests/slow_fx_test.sh)"
check "with no raise the same 3 s file times out under TEST_FILE_TIMEOUT=2" "$(seen "${out}" | cut -d'|' -f3-)" "TIMEOUT||unchecked"
for skip in SWARM_SLOW_CHECK=off TEST_SH_SLOW_CHECK=1; do
  out="$(in_s "${SB}/slow:${SB}/dock" "${skip}" make test TESTS=tests/slow_fx_test.sh)"
  check "a run with ${skip} (switched off, or started under a run's tests) never runs the check" \
    "$(seen "${out}" | cut -d'|' -f3-)|$(tail -1 <<< "${out}")" "ok||unchecked|rc 0"
done

# The Go siblings check, before --run's tests. The fixture GS is a project P cloned from a bare origin,
# whose board (docs/, excluded from git like .claude/ and .swarm/) has stories in review; each story's
# worktree hangs off P on story/<slug>, cut from origin/main, with one pushed commit. a and b add
# different files to package internal/x, each declaring func helper(). The real bin/swarm.sh names the
# refs (_go-siblings), and the stub make records the tests the run goes on to. If the check stops
# running, stops building a sibling's branch or origin/main, stops fetching (main moves only on origin
# here), leaves a scratch worktree or changes a worktree, stops type-checking _test.go files, or fails
# a clean branch, a case below goes red.
GS="${tmp}/gs"; P="${GS}/proj"; mkdir -p "${GS}/scratch" "${HOME}"
git init -q --bare -b main "${GS}/origin.git"
git clone -q "${GS}/origin.git" "${P}" 2>/dev/null
mkdir -p "${P}/internal/x" "${P}/internal/y" "${P}/scripts" "${P}/tests" "${P}/.claude/swarm" "${P}/docs/stories"
printf 'module example.com/gs\n\ngo 1.21\n' > "${P}/go.mod"
echo 'package x' > "${P}/internal/x/x.go"
echo 'package y' > "${P}/internal/y/y.go"
printf '**\ttests/gs_fx_test.sh\n' > "${P}/scripts/test-map.tsv"
echo 'echo ran' > "${P}/tests/gs_fx_test.sh"
: > "${P}/.claude/swarm/config"
printf '%s\n' .claude/ .swarm/ docs/ >> "${P}/.git/info/exclude"
git -C "${P}" add -A && git -C "${P}" commit -qm base && git -C "${P}" push -q origin main 2>/dev/null
# gs_story <slug> <file> <text> — story <slug> in review touching <file>, and its worktree with <text>
# in <file>, committed and pushed to origin's story/<slug>.
gs_story() {
  printf '%s\n' --- "status: review" "kind: code" "touches: [$2]" --- "" "# $1" > "${P}/docs/stories/$1.md"
  git -C "${P}" worktree add -q -b "story/$1" "${GS}/wt-$1" origin/main 2>/dev/null
  printf '%s\n' "$3" > "${GS}/wt-$1/$2"
  git -C "${GS}/wt-$1" add -A && git -C "${GS}/wt-$1" commit -qm "$1" && git -C "${GS}/wt-$1" push -q origin "story/$1" 2>/dev/null
}
# gs_run <slug> — select-tests.sh --run in story <slug>'s worktree, its check's lines (or "no check"),
# whether make ran and on what, and its exit status.
gs_run() {
  local out rc
  rm -f "${tmp}/make.args"
  out="$(cd "${GS}/wt-$1" && SWARM_PROJECT="${P}" TMPDIR="${GS}/scratch" GOTOOLCHAIN=local PATH="${tmp}/bin:${PATH}" \
    bash "${SEL}" --run 2>&1)" && rc=0 || rc=$?
  out="$(grep '^select-tests: go siblings check: ' <<< "${out}" || echo "no check")"
  printf '%s|%s|rc %s' "${out}" "$(sed -n 2p "${tmp}/make.args" 2>/dev/null || echo "no make")" "${rc}"
}
# gs_state — git status in a's and b's worktrees, P's worktree list and the scratch folder's contents.
gs_state() { printf '%s|' "$(git -C "${GS}/wt-a" status --porcelain)" "$(git -C "${GS}/wt-b" status --porcelain)" \
  "$(git -C "${P}" worktree list --porcelain)" "$(ls -A "${GS}/scratch")"; }
TAG="select-tests: go siblings check"
gs_story a internal/x/a.go "$(printf 'package x\n\nfunc helper() {}')"
gs_story b internal/x/b.go "$(printf 'package x\n\nfunc helper() {}')"
before="$(gs_state)"
out="$(gs_run a)"
check "--run on a Go story fails before its tests, naming the open sibling's branch and the redeclared name" \
  "$(sed -E 's/(does not build: internal\/x\/b\.go:[0-9]+:[0-9]+: helper redeclared)[^|]*/\1/' <<< "${out}")" \
  "${TAG}: story/a merged with origin/story/b does not build: internal/x/b.go:3:6: helper redeclared|no make|rc 1"
check "the failed check leaves both worktrees, the worktree list and the scratch folder as they were" "$(gs_state)" "${before}"
# b merges to main on origin alone (this clone's origin/main stays behind) and leaves the board.
git -C "${GS}/origin.git" update-ref refs/heads/main "$(git -C "${GS}/wt-b" rev-parse HEAD)"
git -C "${GS}/origin.git" update-ref -d refs/heads/story/b
rm -f "${P}/docs/stories/b.md"
out="$(gs_run a)"
check "once the sibling merged and left the board, the check fetches origin/main and fails naming it" \
  "$(sed -E 's/(does not build: internal\/x\/b\.go:[0-9]+:[0-9]+: helper redeclared)[^|]*/\1/' <<< "${out}")" \
  "${TAG}: story/a merged with origin/main does not build: internal/x/b.go:3:6: helper redeclared|no make|rc 1"
check "the second failed check also leaves both worktrees, the worktree list and the scratch folder as they were" "$(gs_state)" "${before}"
# c, in package internal/y, has no sibling (a is in internal/x), and main builds with its helper.
gs_story c internal/y/c.go "$(printf 'package y\n\nfunc helper() {}')"
check "a Go story with no sibling and a clean build of main passes the check and runs its tests" "$(gs_run c)" \
  "${TAG}: story/c builds merged with origin/main|TESTS=tests/gs_fx_test.sh|rc 0"
rm -f "${P}/docs/stories/c.md"   # c leaves the board, so it is no sibling of d below
# d and e each add a _test.go file to internal/y declaring helperT, which go build alone never compiles.
gs_story d internal/y/d_test.go "$(printf 'package y\n\nfunc helperT() {}')"
gs_story e internal/y/e_test.go "$(printf 'package y\n\nfunc helperT() {}')"
check "a name two siblings' _test.go files both declare fails the check too" \
  "$(gs_run d | sed -E 's/(does not build: ).*helperT redeclared.*\|no make/\1helperT redeclared|no make/')" \
  "${TAG}: story/d merged with origin/story/e does not build: helperT redeclared|no make|rc 1"
# A merge of the base with no change of the builder's own: --run runs no test and says why. Story f,
# pushed with one file, then merges origin/main once main has moved; the conflict case comes last. If merge_only stops seeing a
# clean merge, the first case goes red; if it waves through a commit of the builder's own, a resolved
# conflict, a merge of a branch that is not the base, an uncommitted edit, a branch origin never had or
# one rewound past origin's copy, the case for it goes red.
MO_WHY="select-tests: no test to run: every commit since origin/story/f is a merge of origin/main that git made clean, with no change of your own: push it now and let CI's full run test it"
MO_RAN="TESTS=tests/gs_fx_test.sh"
# mo_main <file> <text> — origin's main gains a commit putting <text> in <file>, and f fetches it.
mo_main() {
  git -C "${P}" fetch -q origin && git -C "${P}" checkout -q --detach origin/main
  printf '%s\n' "$2" > "${P}/$1"; git -C "${P}" add -A && git -C "${P}" commit -qm "main $1" && git -C "${P}" push -q origin HEAD:main 2>/dev/null
  git -C "${GS}/wt-f" fetch -q origin
}
# mo_run — select-tests.sh --run in f's worktree: its stdout and stderr, what make ran on (or "no make") and its exit status.
mo_run() {
  local out rc
  rm -f "${tmp}/make.args"
  out="$(cd "${GS}/wt-f" && SWARM_PROJECT="${P}" TMPDIR="${GS}/scratch" PATH="${tmp}/bin:${PATH}" bash "${SEL}" --run 2>&1)" && rc=0 || rc=$?
  printf '%s|%s|rc %s' "${out}" "$(sed -n 2p "${tmp}/make.args" 2>/dev/null || echo "no make")" "${rc}"
}
# mo_reset — f back at its pushed head, its worktree clean.
mo_reset() { git -C "${GS}/wt-f" reset -q --hard origin/story/f && git -C "${GS}/wt-f" clean -qfd; }
gs_story f f.txt "f's line"
mo_main m1.txt "main's line"
git -C "${GS}/wt-f" merge -q --no-edit origin/main
check "--run on a branch whose only new commit is a clean merge of the base runs no test and says why" "$(mo_run)" \
  "$(printf '%s\n' "${MO_WHY}" "select-tests: nothing to run")|no make|rc 0"
echo "f's own" > "${GS}/wt-f/f2.txt"
check "an uncommitted file beside the clean merge runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
git -C "${GS}/wt-f" add -A && git -C "${GS}/wt-f" commit -qm "f's own"
check "a commit of the builder's own after the clean merge runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
mo_reset
git -C "${P}" checkout -q --detach origin/main && echo side > "${P}/side.txt"
git -C "${P}" add -A && git -C "${P}" commit -qm side && git -C "${P}" push -q origin HEAD:refs/heads/side 2>/dev/null
git -C "${GS}/wt-f" fetch -q origin && git -C "${GS}/wt-f" merge -q --no-edit origin/side
check "a clean merge of a branch that is not the base runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
mo_reset
git -C "${GS}/wt-f" branch -q -m story/g
git -C "${GS}/wt-f" merge -q --no-edit origin/main
check "a clean merge on a branch origin never had runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
git -C "${GS}/wt-f" branch -q -m story/f
mo_reset
# f pushes a second commit, then drops it and merges the base: the branch still differs from main.
echo "f's second" > "${GS}/wt-f/f3.txt"
git -C "${GS}/wt-f" add -A && git -C "${GS}/wt-f" commit -qm "f's second" && git -C "${GS}/wt-f" push -q origin story/f 2>/dev/null
git -C "${GS}/wt-f" reset -q --hard HEAD~1 && git -C "${GS}/wt-f" merge -q --no-ff --no-edit origin/main
check "a clean merge on a branch rewound past what origin has runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
# Last, as main's own f.txt conflicts with f's from here on.
mo_reset
mo_main f.txt "main's f line"
git -C "${GS}/wt-f" merge -q --no-edit origin/main > /dev/null 2>&1 || true
echo "f's resolved line" > "${GS}/wt-f/f.txt"; git -C "${GS}/wt-f" add -A && git -C "${GS}/wt-f" commit -q --no-edit
check "a merge of the base whose conflict the builder resolved runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
# AGENTS.md's select-tests paragraph has the check as its own sentence: if it goes, this goes red.
# shellcheck disable=SC2016 # the backticks are the doc's own, matched as text
check "AGENTS.md says --run builds the branch merged with each _go-siblings ref first" \
  "$(grep -c '^On a `story/<slug>` branch that changes a `.go` file, `scripts/select-tests.sh --run` first builds and vets HEAD merged with each ref `swarm.sh _go-siblings <slug> --refs` prints' "${REPO}/AGENTS.md" || true)" 1

# --check-map, on a map with no row for any of these, then on one that lists a missing test.
M="${tmp}/map"; mkdir -p "${M}/scripts"; git init -q "${M}"
printf 'board/**\tnone\n' > "${M}/scripts/test-map.tsv"
UNMAPPED=(bin/new.sh scripts/new.sh commands/new.md hooks/new.sh docs/new.md cmd/swarm/main.go internal/x/y.go go.mod tools/z.go)
out="$(cd "${M}" && printf '%s\n' "${UNMAPPED[@]}" README.md .github/x.yml board/a.md main.golden go.mod.bak \
  | bash "${SEL}" --check-map)" && rc=0 || rc=$?
check "--check-map names each unmapped path under bin, scripts, commands, hooks and docs, and each unmapped Go file, and fails" "${out}|${rc}" \
  "$(printf 'select-tests: %s: no row in scripts/test-map.tsv matches it\n' "${UNMAPPED[@]}")|1"
printf 'docs/**\tnamed tests/gone_test.sh\n' > "${M}/scripts/test-map.tsv"
out="$(cd "${M}" && bash "${SEL}" --check-map < /dev/null 2>&1)" && rc=0 || rc=$?
check "a map that lists a missing test is refused" "${out}|${rc}" "select-tests: scripts/test-map.tsv:1: tests/gone_test.sh does not exist|2"
out="$(cd "${REPO}" && git ls-files | bash "${SEL}" --check-map)" && rc=0 || rc=$?
check "the real map covers every tracked file under bin, scripts, commands, hooks and docs" "${out}|${rc}" "|0"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
