#!/usr/bin/env bash
# select_tests_test.sh — scripts/select-tests.sh on a fixture git repo that carries the real
# scripts/test-map.tsv and a stand-in for every test file that map names (read from it, so a new row needs no edit here): each named path's change selects the test that names it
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
# or the _poll-cache entry ci_gate_cases_test.sh, merge_asked_test.sh and poll_cache_lock_test.sh beside them, and a marker under bin/ported/ the tests that read the markers. Last,
# --check-map: it names each unmapped path under bin/, scripts/, commands/, hooks/ and docs/, and each
# unmapped Go file, go.mod or go.sum anywhere, refuses a map that lists a missing test, and passes the
# real repo's ls-files.
# A helper under tests/ that only a fixture names selects the tests that source the fixture.
# A test split into parts (x_part<k>_test.sh) selects its parts, and the selector reads each test once a run.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SEL="${REPO}/scripts/select-tests.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
export HOME="${tmp}/home"   # the slow-machine cases start top-level runs: no ~/.swarm/test-cap of the real one
# The fixtures hold a few test files, so one selected file is over the default limit: every case but the limit's own runs with it off.
export SELECT_TESTS_LOCAL_LIMIT_PCT=100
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
BIN_FLOOR=(); for t in agent_state command_names doc_check events_fixture events_tail_flow events_tail_lead events_tail_merge events_tail_stall events lib_path loose_match outcome_scan removed roles skill timeouts port_sites port_copies port_swarm_names port_locks port_names port_fields; do BIN_FLOOR+=("tests/${t}_test.sh"); done
HOOK_FLOOR=("${SHELL_FLOOR[@]}" tests/port_sites_test.sh tests/port_copies_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_names_test.sh tests/port_fields_test.sh)
SHIM_FLOOR=("${SHELL_FLOOR[@]}" tests/removed_test.sh tests/port_sites_test.sh tests/port_copies_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_names_test.sh tests/port_fields_test.sh)
RULES_FLOOR=(tests/epic_briefs_test.sh tests/review_test.sh tests/llms_test.sh tests/doc_check_test.sh)
TEST_FLOOR=(tests/sleep_scale_test.sh tests/test_cap_test.sh tests/removed_test.sh tests/test_shard_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)
git init -q -b main "${G}"
mkdir -p "${G}/bin/lib" "${G}/bin/gh-shim" "${G}/board/stories" "${G}/commands" "${G}/docs" "${G}/hooks" "${G}/scripts" "${G}/tests"
for f in bin/lib/x.sh bin/gh-shim/gh board/stories/a.md board/stories/README.md commands/swarm.md commands/plan-epic.md docs/method.md \
  hooks/merge-guard.sh hooks/agent-state.sh scripts/board-only.sh scripts/test.sh Makefile tests/helper.sh rules.md; do echo base > "${G}/${f}"; done
cp "${REPO}/scripts/test-map.tsv" "${G}/scripts/"
# A stand-in for every test file the real map names, read from the map itself, so a row added to
# scripts/test-map.tsv needs no edit here. The floors the cases expect come first, in case a row drops one.
for t in "${DOC_FLOOR[@]}" "${CMD_FLOOR[@]}" "${SHIM_FLOOR[@]}" "${TEST_FLOOR[@]}" "${BIN_FLOOR[@]}" "${RULES_FLOOR[@]}"; do echo 'echo floor' > "${G}/${t}"; done
while IFS= read -r t; do
  [[ -e "${G}/${t}" ]] || echo 'echo floor' > "${G}/${t}"
done < <(awk -F'\t' '!/^#/ && NF > 1 { n = split($2, w, " "); for (i = 1; i <= n; i++) if (w[i] ~ /^tests\/[^\/]+_test\.sh$/) print w[i] }' "${REPO}/scripts/test-map.tsv" | sort -u)
echo 'echo hooks/agent-state.sh' > "${G}/tests/select_tests_test.sh"
echo 'cat docs/method.md' > "${G}/tests/names_method_test.sh"
echo 'cat commands/swarm.md' > "${G}/tests/names_swarm_test.sh"
echo 'cat commands/plan-epic.md' > "${G}/tests/names_plan_epic_test.sh"
echo 'bash hooks/merge-guard.sh' > "${G}/tests/names_guard_test.sh"
echo 'cp scripts/board-only.sh .' > "${G}/tests/names_gate_test.sh"
echo 'bin/gh-shim/gh api' > "${G}/tests/names_shim_test.sh"
echo 'cat commands/renamed.md' > "${G}/tests/names_renamed_test.sh"
echo 'source tests/helper.sh' > "${G}/tests/names_helper_test.sh"
# A test split into parts.
for t in split split_part2 split_part10; do echo 'echo part' > "${G}/tests/${t}_test.sh"; done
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
check "a test split into parts selects its parts too" "$(sel "echo 1 >> tests/split_test.sh; ${commit}")" \
  "$(lines "${TEST_FLOOR[@]}" tests/split_test.sh tests/split_part2_test.sh tests/split_part10_test.sh)"
check "a part selects itself, not the rest of its test" "$(sel "echo 1 >> tests/split_part2_test.sh; ${commit}")" "$(lines "${TEST_FLOOR[@]}" tests/split_part2_test.sh)"
# Each changed path asks for every test's text. Reading them again for each took most of a run, and this
# file past its 600 s cap: if test_text stops keeping them, or lists the helpers for each test, this goes red.
once="$(python3 -B - "${REPO}/scripts" "${G}" <<'PY'
import sys
sys.path.insert(0, sys.argv[1])
import select_tests as s
root, reads, globs, read, find = sys.argv[2], [], [], s.read, s.glob.glob
s.read = lambda r, p: (reads.append(p), read(r, p))[1]
tests = s.all_tests(root)
s.glob.glob = lambda p: (globs.append(p), find(p))[1]
for path in ("commands/swarm.md", "docs/method.md"):
    s.naming(root, tests, path)
print(len(reads) - len(set(t for t in reads if t.endswith("_test.sh"))) < len(tests), len(globs))
PY
)"
check "two changed paths read each test once and list the helpers once" "${once}" "True 1"
check "a differential-run fixture file selects diff_run_test.sh, which loads every one by a glob, diff_run_hooks_test.sh, which runs the hook ones, removed_test.sh, port_tests_list_test.sh and port_copies_test.sh" \
  "$(sel "echo x > tests/diff_fixtures_x.sh; ${commit}")" "$(lines tests/diff_run_test.sh tests/diff_run_hooks_test.sh tests/removed_test.sh tests/port_tests_list_test.sh tests/port_copies_test.sh)"
check "an allow list entry selects diff_allow_test.sh, which parses every entry on disk" \
  "$(sel "mkdir -p scripts/allow/stage-1 && echo x > scripts/allow/stage-1/a.md; ${commit}")" tests/diff_allow_test.sh
check "a Go file selects doc_check_test.sh, which checks the docs that name Go paths, the port tests that scan Go, command_names_test.sh, which greps it for a bare /swarm, binary_dispatch_test.sh, which runs the binary, removed_test.sh, which greps it for a removed name, and events_fixture_test.sh, whose redact.py takes its words from it, and no other" \
  "$(sel "mkdir -p cmd/swarm && echo 'package main' > cmd/swarm/main.go; ${commit}")" \
  "$(lines tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a dropped-lines Go file selects the tests that drive its check (dropped_lines_test.sh, dropped_holds_test.sh, merge_rules_test.sh, merge_rules_gates_test.sh and nopy_test.sh) beside the Go row's, as its row comes first" \
  "$(sel "mkdir -p internal/merge && echo 'package merge' > internal/merge/dropped_diff.go; ${commit}")" \
  "$(lines tests/dropped_lines_test.sh tests/dropped_holds_test.sh tests/merge_rules_test.sh tests/merge_rules_gates_test.sh tests/nopy_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a change to ci_gate's Go alone selects ci_gate_cases_test.sh, which runs its case files on the binary, with the merge row's tests, beside the Go floor, and no other" \
  "$(sel "mkdir -p internal/merge && echo 'package merge' > internal/merge/cigate.go; ${commit}")" \
  "$(lines tests/ci_gate_cases_test.sh tests/merge_asked_test.sh tests/poll_cache_lock_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
check "a change to the _poll-cache entry alone selects poll_cache_lock_test.sh, which runs its command form and lock, with the merge row's tests, and no other" \
  "$(sel "mkdir -p cmd/swarm && echo 'package main' > cmd/swarm/pollcache.go; ${commit}")" \
  "$(lines tests/ci_gate_cases_test.sh tests/merge_asked_test.sh tests/poll_cache_lock_test.sh tests/command_names_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh tests/port_locks_test.sh tests/port_fields_test.sh tests/binary_dispatch_test.sh tests/removed_test.sh tests/events_fixture_test.sh)"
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
echo base_fixture > "${P}/tests/speed_list.txt"
mkdir -p "${P}/.github/workflows"
printf '    env:\n      ERRCHECK_MODULE: example.com/ec/errcheck\n      ERRCHECK_VERSION: v9.9.9\n' > "${P}/.github/workflows/go.yml"
# The shellcheck job's file list, which the merge checks read: scripts/*.sh only, so tests/ stays out.
printf '        run: |\n          all=(scripts/*.sh)\n' > "${P}/.github/workflows/ci.yml"
# The errcheck stand-in (a Go change runs the real one at the version go.yml pins): `-version` says
# EC_FX_VERSION; a run over ./... logs its folder and arguments, prints EC_FX_OUT and exits EC_FX_RC.
mkdir -p "${tmp}/ecbin"
cat > "${tmp}/ecbin/errcheck" <<STUB
#!/usr/bin/env bash
[[ "\$1" != -version ]] || { echo "errcheck \${EC_FX_VERSION:-v9.9.9}"; exit 0; }
echo "\$(basename "\$PWD") \$*" >> "${tmp}/errcheck.calls"
printf '%s' "\${EC_FX_OUT:-}"; exit "\${EC_FX_RC:-0}"
STUB
chmod +x "${tmp}/ecbin/errcheck"
: > "${P}/.claude/swarm/config"
printf '%s\n' .claude/ .swarm/ docs/ >> "${P}/.git/info/exclude"
git -C "${P}" add -A && git -C "${P}" commit -qm base && git -C "${P}" push -q origin main 2>/dev/null
# gs_story <slug> <file> <text> [<row>] — story <slug> in review touching <file>, and its worktree with
# <text> in <file> and <row> added to tests/speed_list.txt, committed and pushed to origin's story/<slug>.
gs_story() {
  printf '%s\n' --- "status: review" "kind: code" "touches: [$2]" --- "" "# $1" > "${P}/docs/stories/$1.md"
  git -C "${P}" worktree add -q -b "story/$1" "${GS}/wt-$1" origin/main 2>/dev/null
  mkdir -p "$(dirname "${GS}/wt-$1/$2")"
  printf '%s\n' "$3" > "${GS}/wt-$1/$2"
  [[ -z "${4:-}" ]] || printf '%s\n' "$4" >> "${GS}/wt-$1/tests/speed_list.txt"
  git -C "${GS}/wt-$1" add -A && git -C "${GS}/wt-$1" commit -qm "$1" && git -C "${GS}/wt-$1" push -q origin "story/$1" 2>/dev/null
}
# gs_run <slug> — select-tests.sh --run in story <slug>'s worktree, its check's lines (or "no check"),
# whether make ran and on what, and its exit status.
gs_run() {
  local out rc
  rm -f "${tmp}/make.args"
  out="$(cd "${GS}/wt-$1" && SWARM_PROJECT="${P}" TMPDIR="${GS}/scratch" GOTOOLCHAIN=local PATH="${tmp}/ecbin:${tmp}/bin:${PATH}" \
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
# h and i each add their own Go file to internal/z and a row to tests/speed_list.txt, so they conflict
# only in that list file. A go on PATH ahead of the real one logs the list file each go build sees,
# as build and vet never read it. If the check stops keeping both sides there, as swarm.sh merge does,
# h fails to merge, or its build sees a list short of a side's row, and a case goes red.
mkdir -p "${GS}/gobin"
# shellcheck disable=SC2016 # the wrapper's own $1 and $@, expanded when it runs
printf '#!/usr/bin/env bash\n[[ "$1" != build ]] || { echo "build:"; cat tests/speed_list.txt; } >> %q\nexec %q "$@"\n' \
  "${GS}/seen.txt" "$(command -v go)" > "${GS}/gobin/go"
chmod +x "${GS}/gobin/go"
gs_story h internal/z/h.go "$(printf 'package z\n\nfunc hOnly() {}')" h_fixture
gs_story i internal/z/i.go "$(printf 'package z\n\nfunc iOnly() {}')" i_fixture
check "a sibling that conflicts only in tests/speed_list.txt keeps both sides of it, builds and runs the tests" "$(PATH="${GS}/gobin:${PATH}" gs_run h)" \
  "$(printf '%s\n' "${TAG}: story/h merged with origin/story/i conflicts only in list files, so it kept both sides of tests/speed_list.txt" \
    "${TAG}: story/h builds merged with origin/story/i" "${TAG}: story/h builds merged with origin/main")|TESTS=tests/gs_fx_test.sh|rc 0"
check "the build merged with i sees main's row, then h's, then i's, and the build merged with main sees main's and h's" \
  "$(paste -sd' ' - < "${GS}/seen.txt")" "build: base_fixture h_fixture i_fixture build: base_fixture h_fixture"
rm -f "${P}/docs/stories/h.md" "${P}/docs/stories/i.md"
# j and k both add zz/w.go, and a row to tests/speed_list.txt. The list file sorts first, so if the
# check stops looking past it, or keeps both sides of a file that is no list file, this goes red.
gs_story j zz/w.go "$(printf 'package w\n\nfunc jOnly() {}')" j_fixture
gs_story k zz/w.go "$(printf 'package w\n\nfunc kOnly() {}')" k_fixture
check "a sibling that also conflicts in a .go file fails the check, naming that file" "$(gs_run j)" \
  "${TAG}: story/j does not merge with origin/story/k: zz/w.go conflicts, and it is not one of the list files whose conflicts swarm.sh merge keeps both sides of|no make|rc 1"
rm -f "${P}/docs/stories/j.md" "${P}/docs/stories/k.md"
# l and m each make tests/speed_list.txt a symlink, to their own target. If the check stops asking
# that every version be a plain file, it writes through l's symlink and the build passes: this goes red.
for s in l m; do
  gs_story "${s}" "internal/v/${s}.go" "$(printf 'package v\n\nfunc %sOnly() {}' "${s}")"
  rm "${GS}/wt-${s}/tests/speed_list.txt" && ln -s "${s}_target" "${GS}/wt-${s}/tests/speed_list.txt"
  git -C "${GS}/wt-${s}" add -A && git -C "${GS}/wt-${s}" commit -qm "${s} link" && git -C "${GS}/wt-${s}" push -q origin "story/${s}" 2>/dev/null
done
check "a sibling whose list file conflicts as a symlink fails the check, naming the file" "$(gs_run l)" \
  "${TAG}: story/l does not merge with origin/story/m: tests/speed_list.txt conflicts, and a side deleted it or made it no plain file (100644:1 120000:2 120000:3)|no make|rc 1"
rm -f "${P}/docs/stories/l.md" "${P}/docs/stories/m.md"
# errcheck, after the siblings check: a .go change runs errcheck over ./... at the version go.yml pins
# (v9.9.9 here, so a version written into the script goes red), and fails on its exit status; a branch
# with no .go change never runs it. n changes a Go file in a package with no sibling, o only a text file.
# If the check stops running, runs on a branch with no .go change, ignores a failing run, accepts a
# missing or other-version errcheck, or stops looking in go's install folder, a case below goes red.
gs_story n internal/n/n.go "$(printf 'package n\n\nfunc nOnly() {}')"
gs_story o o.txt "o's line"
EC_BIN="${tmp}/ecbin"
# ec_path_without — PATH after the stub make's folder, with errcheck hidden: a folder holding one is
# replaced by a mirror of symlinks to everything else in it, so a go or git beside it stays found.
ec_path_without() {
  local d e m n=0 out="${tmp}/bin" IFS=:
  for d in ${PATH}; do
    if [[ -x "${d}/errcheck" ]]; then
      n=$((n + 1)); m="${tmp}/pathmirror/${n}"; mkdir -p "${m}"
      for e in "${d}"/*; do [[ "${e##*/}" == errcheck ]] || ln -sf "${e}" "${m}/${e##*/}"; done
      d="${m}"
    fi
    out="${out}:${d}"
  done
  printf '%s' "${out}"
}
# ec_run <slug> <env assignment>... — select-tests.sh --run in story <slug>'s worktree with errcheck's
# stand-in on PATH unless EC_PATH is set: what it printed apart from the siblings check, the folder and
# arguments of each errcheck run (or "no errcheck"), whether make ran (or "no make"), and its exit status.
ec_run() {
  local slug="$1" out rc; shift
  rm -f "${tmp}/make.args" "${tmp}/errcheck.calls"
  out="$(cd "${GS}/wt-${slug}" && env "$@" SWARM_PROJECT="${P}" TMPDIR="${GS}/scratch" GOTOOLCHAIN=local \
    PATH="${EC_PATH:-${EC_BIN}:${tmp}/bin:${PATH}}" bash "${SEL}" --run 2>&1)" && rc=0 || rc=$?
  printf '%s|%s|%s|rc %s' "$(grep -v '^select-tests: go siblings check: ' <<< "${out}")" "$(cat "${tmp}/errcheck.calls" 2>/dev/null || echo 'no errcheck')" \
    "$(sed -n 2p "${tmp}/make.args" 2>/dev/null || echo 'no make')" "${rc}"
}
EC="select-tests: errcheck"
check "a .go change runs errcheck over ./... in the checkout, then the tests" "$(ec_run n X=1)" \
  "${EC}: errcheck v9.9.9 found nothing over ./...|wt-n ./...|TESTS=tests/gs_fx_test.sh|rc 0"
check "an errcheck run that exits 1 fails the run, printing its output, before the tests" \
  "$(ec_run n EC_FX_RC=1 'EC_FX_OUT=internal/n/n.go:3:2: os.Unsetenv(k)')" \
  "$(printf '%s\n' 'internal/n/n.go:3:2: os.Unsetenv(k)' "${EC}: errcheck v9.9.9 exited 1 over ./..., as go-checks would fail it: fix each line above")|wt-n ./...|no make|rc 1"
check "a branch with no .go change never runs errcheck, even one that would fail" "$(ec_run o EC_FX_RC=1)" "|no errcheck|TESTS=tests/gs_fx_test.sh|rc 0"
echo 'package o' > "${GS}/wt-o/o.go"
check "an untracked .go file counts as a .go change" "$(ec_run o X=1)" \
  "${EC}: errcheck v9.9.9 found nothing over ./...|wt-o ./...|TESTS=tests/gs_fx_test.sh|rc 0"
rm -f "${GS}/wt-o/o.go"
NO_EC_PATH="$(ec_path_without)"
check "with errcheck on neither PATH nor go's install folder it prints the go install line at go.yml's version and fails" \
  "$(EC_PATH="${NO_EC_PATH}" ec_run n "GOBIN=${tmp}/no-gobin")" \
  "${EC}: errcheck is not installed, and go-checks runs it on a .go change: run \`go install example.com/ec/errcheck@v9.9.9\`, with its folder on PATH, then run this again|no errcheck|no make|rc 1"
mkdir -p "${tmp}/gobin" && cp "${EC_BIN}/errcheck" "${tmp}/gobin/errcheck"
check "an errcheck in go's install folder (GOBIN) is found when PATH has none" "$(EC_PATH="${NO_EC_PATH}" ec_run n "GOBIN=${tmp}/gobin")" \
  "${EC}: errcheck v9.9.9 found nothing over ./...|wt-n ./...|TESTS=tests/gs_fx_test.sh|rc 0"
check "an errcheck of another version than go.yml pins fails, naming both and the go install line" "$(ec_run n EC_FX_VERSION=v1.0.0)" \
  "${EC}: ${EC_BIN}/errcheck is 'errcheck v1.0.0', not the v9.9.9 that .github/workflows/go.yml pins: run \`go install example.com/ec/errcheck@v9.9.9\`, with its folder first on PATH, then run this again|no errcheck|no make|rc 1"
cp "${GS}/wt-n/.github/workflows/go.yml" "${tmp}/go.yml.keep"
grep -v '^ *ERRCHECK_VERSION' "${tmp}/go.yml.keep" > "${GS}/wt-n/.github/workflows/go.yml"
check "a go.yml with no ERRCHECK_VERSION fails the run, as no pin can be read" "$(ec_run n X=1)" \
  "${EC}: .github/workflows/go.yml has no single ERRCHECK_MODULE and ERRCHECK_VERSION line to read the pin from|no errcheck|no make|rc 1"
cp "${tmp}/go.yml.keep" "${GS}/wt-n/.github/workflows/go.yml"
rm -f "${P}/docs/stories/n.md" "${P}/docs/stories/o.md"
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
  out="$(grep -v '^select-tests: merge checks: ' <<< "${out}" || true)"   # the merge checks' own cases come after these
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
# The resolution keeps main's line, so the merge checks below pass it and only merge_only is on trial.
printf '%s\n' "main's f line" "f's resolved line" > "${GS}/wt-f/f.txt"; git -C "${GS}/wt-f" add -A && git -C "${GS}/wt-f" commit -q --no-edit
check "a merge of the base whose conflict the builder resolved runs the tests" "$(mo_run | cut -d'|' -f2-)" "${MO_RAN}|rc 0"
# The merge checks: on a branch with merges of origin/main since origin last had it, --run runs the
# dropped-lines check over them, shellcheck over the shell files they changed (ci.yml's all=(...)
# list, scripts/*.sh here) and a check that each plain path the test map names is in the tree, before
# its tests. Story r, pushed with one file, merges origin/main as main moves. If a check stops
# running, stops failing on what it guards, or fails a clean merge, a case below goes red.
MC="select-tests: merge checks"
# The shellcheck stand-in: it logs its arguments, prints SC_FX_OUT and exits SC_FX_RC.
mkdir -p "${tmp}/scbin"
cat > "${tmp}/scbin/shellcheck" <<STUB
#!/usr/bin/env bash
echo "\$*" >> "${tmp}/shellcheck.calls"
[[ -z "\${SC_FX_OUT:-}" ]] || echo "\${SC_FX_OUT}"
exit "\${SC_FX_RC:-0}"
STUB
chmod +x "${tmp}/scbin/shellcheck"
# mc_main <shell> — origin's main gains a commit of <shell>'s changes, run in P, and r fetches it.
mc_main() {
  git -C "${P}" fetch -q origin && git -C "${P}" checkout -q --detach origin/main
  (cd "${P}" && eval "$1") && git -C "${P}" add -A && git -C "${P}" commit -qm "main: $1" && git -C "${P}" push -q origin HEAD:main 2>/dev/null
  git -C "${GS}/wt-r" fetch -q origin
}
# mc_run [env assignment]... — select-tests.sh --run in r's worktree with the shellcheck stand-in on
# PATH: its stdout and stderr without the lines MC_DROP matches (a grep -E pattern; none when empty),
# the files shellcheck ran on (or "no shellcheck"), what make ran on (or "no make") and its exit status.
MC_DROP=""
mc_run() {
  local out rc
  rm -f "${tmp}/make.args" "${tmp}/shellcheck.calls"
  out="$(cd "${GS}/wt-r" && env "$@" SWARM_PROJECT="${P}" TMPDIR="${GS}/scratch" PATH="${tmp}/scbin:${tmp}/bin:${PATH}" \
    bash "${SEL}" --run 2>&1)" && rc=0 || rc=$?
  [[ -z "${MC_DROP}" ]] || out="$(grep -Ev -- "${MC_DROP}" <<< "${out}" || true)"
  printf '%s|%s|%s|rc %s' "${out}" "$(cat "${tmp}/shellcheck.calls" 2>/dev/null || echo 'no shellcheck')" \
    "$(sed -n 2p "${tmp}/make.args" 2>/dev/null || echo 'no make')" "${rc}"
}
# mc_merge — r merges origin/main (a conflict is left for the case to resolve); mc_sha — r's HEAD,
# short; mc_reset — r back at its pushed head, its worktree clean.
mc_merge() { git -C "${GS}/wt-r" merge -q --no-edit origin/main > /dev/null 2>&1 || true; }
mc_sha() { git -C "${GS}/wt-r" rev-parse --short=7 HEAD; }
mc_reset() { git -C "${GS}/wt-r" reset -q --hard origin/story/r && git -C "${GS}/wt-r" clean -qfd; }
MC_MAP_OK="${MC}: every plain path a scripts/test-map.tsv row names is in the tree, or is one origin/main maps and lacks too"
MC_R_WHY="select-tests: no test to run: every commit since origin/story/r is a merge of origin/main that git made clean, with no change of your own: push it now and let CI's full run test it"
gs_story r r.txt "r's line"
mc_main 'echo "main line" > m_r.txt'
mc_merge; m="$(mc_sha)"
check "a clean merge of the base passes all three merge checks, then runs no test, as merge_only says" "$(mc_run X=1)" \
  "$(printf '%s\n' "${MC}: the dropped-lines check finds no line of origin/main dropped by merge ${m}" \
    "${MC}: merge ${m} changed no shell file the shellcheck job checks" "${MC_MAP_OK}" "${MC_R_WHY}" "select-tests: nothing to run")|no shellcheck|no make|rc 0"
# Main adds its own r.txt; r's merge conflicts there and keeps only r's line, dropping main's.
mc_reset
mc_main "echo \"main's r line\" > r.txt"
mc_merge; echo "r's line" > "${GS}/wt-r/r.txt"; git -C "${GS}/wt-r" add -A && git -C "${GS}/wt-r" commit -q --no-edit
m="$(mc_sha)"
check "a merge that drops one of main's lines fails before the tests, naming the merge, the file and the line" "$(mc_run X=1)" \
  "$(printf '%s\n' "${m} r.txt: main's r line" \
    "${MC}: merge ${m} dropped each line of origin/main above (<merge> <file>: <line>), and swarm.sh merge holds the PR for it: put each back" \
    "${MC}: merge ${m} changed no shell file the shellcheck job checks" "${MC_MAP_OK}")|no shellcheck|no make|rc 1"
printf '%s\n' "main's r line" "r's line" > "${GS}/wt-r/r.txt"; git -C "${GS}/wt-r" add -A && git -C "${GS}/wt-r" commit -qm "r puts main's line back"
check "a later commit that puts the dropped line back passes the check, and the tests run" "$(mc_run X=1)" \
  "$(printf '%s\n' "${MC}: the dropped-lines check finds no line of origin/main dropped by merge ${m}" \
    "${MC}: merge ${m} changed no shell file the shellcheck job checks" "${MC_MAP_OK}")|no shellcheck|TESTS=tests/gs_fx_test.sh|rc 0"
git -C "${GS}/wt-r" push -q origin story/r 2>/dev/null
# Main adds scripts/r.sh, a file the shellcheck job checks, and r merges it clean.
mc_main 'mkdir -p scripts && echo "echo r" > scripts/r.sh'
mc_merge; m="$(mc_sha)"
MC_DROP="^(${MC}: the dropped-lines|${MC_MAP_OK})"
check "a shell file a merge brought in fails the run when shellcheck fails on it, printing its findings" \
  "$(mc_run 'SC_FX_OUT=scripts/r.sh:1:6: note: Double quote to prevent globbing. [SC2086]' SC_FX_RC=1)" \
  "$(printf '%s\n' "scripts/r.sh:1:6: note: Double quote to prevent globbing. [SC2086]" \
    "${MC}: shellcheck fails on the shell files merge ${m} changed (scripts/r.sh): fix each finding above")|scripts/r.sh|no make|rc 1"
check "a shell file shellcheck passes passes the check, naming the file" "$(mc_run X=1)" \
  "$(printf '%s\n' "${MC}: shellcheck passes on the shell files merge ${m} changed: scripts/r.sh" "${MC_R_WHY}" "select-tests: nothing to run")|scripts/r.sh|no make|rc 0"
# Main adds old.txt and a map row for stale.txt, which no tree has; r merges that, adds its own row
# for old.txt and pushes; then main deletes old.txt and r merges it clean. stale.txt is main's own.
mc_reset
mc_main "echo old > old.txt; printf 'stale.txt\\ttests/gs_fx_test.sh\\n' >> scripts/test-map.tsv"
mc_merge
{ printf 'old.txt\ttests/gs_fx_test.sh\n'; cat "${GS}/wt-r/scripts/test-map.tsv"; } > "${GS}/wt-r/map.new" && mv "${GS}/wt-r/map.new" "${GS}/wt-r/scripts/test-map.tsv"
git -C "${GS}/wt-r" add -A && git -C "${GS}/wt-r" commit -qm "r maps old.txt" && git -C "${GS}/wt-r" push -q origin story/r 2>/dev/null
mc_main 'git rm -q old.txt'
mc_merge
MC_DROP="^${MC}: (the dropped-lines|merge [0-9a-f]+ changed no shell file)"
check "a map row naming a file main's merge deleted fails, naming the row, and main's own row for a file it lacks does not" "$(mc_run X=1)" \
  "${MC}: scripts/test-map.tsv:1 names old.txt, which the tree lacks: drop the row's path, or name the file that took its place|no shellcheck|no make|rc 1"
printf 'new.txt\n' > "${GS}/wt-r/old.txt"
check "with the row's file back, main's row for stale.txt alone passes the check" "$(mc_run X=1)" \
  "${MC_MAP_OK}|no shellcheck|TESTS=tests/gs_fx_test.sh|rc 0"
rm -f "${GS}/wt-r/old.txt"
MC_DROP=""
git -C "${GS}/wt-r" push -q origin story/r 2>/dev/null
check "a merge origin's copy of the branch already has is not checked again" "$(mc_run X=1)" "|no shellcheck|TESTS=tests/gs_fx_test.sh|rc 0"
# shellcheck disable=SC2016 # the backticks are the doc's own, matched as text
check "AGENTS.md says --run runs the merge checks on a branch's merges of origin/main" \
  "$(grep -c '^On a branch with merges of `origin/main` that origin does not have yet, `scripts/select-tests.sh --run` runs `swarm.sh _dropped-lines` over them' "${REPO}/AGENTS.md" || true)" 1
# AGENTS.md's select-tests paragraph has the check as its own sentence: if it goes, this goes red.
# shellcheck disable=SC2016 # the backticks are the doc's own, matched as text
check "AGENTS.md says --run builds the branch merged with each _go-siblings ref first" \
  "$(grep -c '^On a `story/<slug>` branch that changes a `.go` file, `scripts/select-tests.sh --run` first builds and vets HEAD merged with each ref `swarm.sh _go-siblings <slug> --refs` prints' "${REPO}/AGENTS.md" || true)" 1
# shellcheck disable=SC2016 # the backticks are the doc's own, matched as text
check "AGENTS.md says --run runs errcheck at go.yml's pinned version on a .go change" \
  "$(grep -c '^On a branch that changes a `.go` file, `scripts/select-tests.sh --run` then runs errcheck over `./...` at the version `.github/workflows/go.yml` pins' "${REPO}/AGENTS.md" || true)" 1

# The local limit: --run leaves a selection over SELECT_TESTS_LOCAL_LIMIT_PCT percent (50 by default) of the
# tests/*_test.sh files to CI, prints the counts and the changed files that pulled in the most, and runs
# no test. If the check goes, or runs on the wrong count or the wrong side of the limit, a case below goes red.
L="${tmp}/limit"; mkdir -p "${L}/scripts" "${L}/tests"; git init -q -b main "${L}"
printf 'big.txt\ttests/a_test.sh tests/b_test.sh tests/c_test.sh\nhalf.txt\ttests/a_test.sh tests/b_test.sh\nsmall.txt\ttests/d_test.sh\n' > "${L}/scripts/test-map.tsv"
for t in a b c d; do echo 'echo floor' > "${L}/tests/${t}_test.sh"; done
echo base > "${L}/big.txt"; echo base > "${L}/half.txt"; echo base > "${L}/small.txt"
git -C "${L}" add -A && git -C "${L}" commit -qm base && git -C "${L}" update-ref refs/remotes/origin/main HEAD
# lim_run <changed files> [env assignment] — --run's output and exit status, and whether make ran.
lim_run() {
  git -C "${L}" checkout -q -f -B case origin/main; git -C "${L}" clean -qfd
  local f; for f in $1; do mkdir -p "$(dirname "${L}/${f}")"; echo 1 >> "${L}/${f}"; done
  rm -f "${tmp}/make.args"
  local out rc
  out="$(cd "${L}" && env -u SELECT_TESTS_LOCAL_LIMIT_PCT "${2:-X=1}" PATH="${tmp}/bin:${PATH}" bash "${SEL}" --run 2>&1)" && rc=0 || rc=$?
  echo "${out}|rc ${rc}|$([[ -e "${tmp}/make.args" ]] && echo ran || echo 'no make')"
}
check "a selection of 3 of 4 test files is over the default 50%: no test runs, the counts and the file are named, exit 0" "$(lim_run big.txt)" \
  "$(printf '%s\n' "local run skipped: 3 of 4 test files selected, over 50%; CI's full run covers them" \
  "the changed files that pulled in the most tests:" "  big.txt: 3 test files")|rc 0|no make"
check "a selection of exactly half is not over the limit: it runs" "$(lim_run half.txt | sed 's/ *TESTS.*//')" "|rc 0|ran"
check "a selection of 1 of 4 runs as before" "$(lim_run small.txt)" "|rc 0|ran"
check "SELECT_TESTS_LOCAL_LIMIT_PCT=20 lowers the limit: 1 of 4 is over it and runs nothing" \
  "$(lim_run small.txt SELECT_TESTS_LOCAL_LIMIT_PCT=20 | head -1)" "local run skipped: 1 of 4 test files selected, over 20%; CI's full run covers them"
check "SELECT_TESTS_LOCAL_LIMIT_PCT=100 raises it: 3 of 4 runs" "$(lim_run big.txt SELECT_TESTS_LOCAL_LIMIT_PCT=100 | sed 's/ *TESTS.*//')" "|rc 0|ran"
check "the files that pulled in the most come first, three at most" "$(lim_run 'big.txt half.txt small.txt' | sed -n '3,$p')" \
  "$(printf '%s\n' "  big.txt: 3 test files" "  half.txt: 2 test files" "  small.txt: 1 test files")|rc 0|no make"
# A change of hundreds of long-named files makes --pulls print more than a pipe holds: the skip must still exit 0.
LONG="$(printf 'a%.0s' $(seq 1 200))"
BIGN="$(for i in $(seq 1 400); do printf 'zz/%s%s.txt\n' "${LONG}" "${i}"; done | tr '\n' ' ')"
check "a change of hundreds of long-named files over the limit still skips and exits 0" \
  "$(lim_run "big.txt ${BIGN}" | grep -a -e '^local run skipped' -e 'rc [0-9]*|' | sed 's/.*|rc/rc/')" \
  "$(printf '%s\n' "local run skipped: 3 of 4 test files selected, over 50%; CI's full run covers them" "rc 0|no make")"
check "a limit that is not a whole number is refused and runs nothing" "$(lim_run small.txt SELECT_TESTS_LOCAL_LIMIT_PCT=half)" \
  "select-tests: SELECT_TESTS_LOCAL_LIMIT_PCT must be a whole number of percent, not 'half'|rc 2|no make"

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
