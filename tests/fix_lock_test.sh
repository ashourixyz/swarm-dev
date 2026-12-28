#!/usr/bin/env bash
# fix_lock_test.sh — the lock a red main's fix-main story is written and cleared under,
# .swarm/fix-main.<owner>-<repo>-<base>.lock, as the binary takes it (cmd/swarm/fix_main.go). Each taker,
# _fix-main and _clear-red-main, waits while another process holds it, made here with mkdir and a holder
# file that names this test's pid, and does its work once it is freed. Two takers at once hold it one at a
# time: each judges which red is newer under the lock, through a git here that logs the read's start and end.
# The clear _lead-reads runs in bash (clear_red_main) names that swarm.sh command in the lock's holder file,
# as dispatch was given it (CALL_LINE).
# Every case drives swarm.sh. gh is a stub; git is the real one behind that wrapper.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group || true; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
P="${ROOT}/proj"; EV="${P}/.swarm/events.tsv"; LOCK="${P}/.swarm/fix-main.o-r-main.lock"
mkdir -p "${HOME}" "${ROOT}/bin" "${P}/docs/stories" "${P}/.swarm"

# O, then A, then B on main, each the child of the one before.
g() { git -C "${P}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
git init -q "${P}"; g remote add origin https://github.com/o/r.git
for c in O A B; do g commit -q --allow-empty -m "${c}"; printf -v "${c}" '%s' "$(g rev-parse HEAD)"; done

# gh logs each call; main's head is ${STUB_HEAD}, whose one check, test, ended ${STUB_CI} (failure when unset).
printf '#!/usr/bin/env bash\necho "$*" >> "%s"\n' "${ROOT}/gh.log" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  "repo view "*" -q "*) echo o/r ;;
  "repo view "*) echo '{"nameWithOwner":"o/r"}' ;;
  *check-runs*) echo "{\"total_count\":1,\"check_runs\":[{\"name\":\"test\",\"status\":\"completed\",\"conclusion\":\"${STUB_CI:-failure}\",\"html_url\":\"u\"}]}" ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  */rules/branches/*) echo '[]' ;;
  */branches/*) echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
  */compare/*) echo '{"behind_by":0}' ;;
  */commits/main) echo "${STUB_HEAD}" ;;
  */commits/*) echo '{"files":[{"filename":"bin/x"}]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
# git logs in and out around the one read a taker makes under the lock with two reds on the board, and holds it a
# second, so takers that do not take turns show as in, in.
# shellcheck disable=SC2016 # the wrapper expands its own $*, $@ and $?
printf '#!/usr/bin/env bash\ncase "$*" in *--batch-check=*) echo in >> "%s"; sleep 1; "%s" "$@"; rc=$?; echo out >> "%s"; exit "${rc}" ;; esac\nexec "%s" "$@"\n' \
  "${ROOT}/git.log" "$(command -v git)" "${ROOT}/git.log" "$(command -v git)" > "${ROOT}/bin/git"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/git"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

# swarm <out> [VAR=value]... <args> — swarm.sh in the project, outside herdr, in the background: its pid is $!.
swarm() {
  local out="$1" envs=(); shift
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && exec env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT SWARM_LOCK_WAIT=120 \
    PATH="${ROOT}/bin:${PATH}" ${envs[@]+"${envs[@]}"} bash "${SWARM}" "$@" > "${out}" 2>&1) &
}
# until_log <n> <text> — wait, 60 s at most, until n lines of gh's log hold <text>.
until_log() {
  local i
  for ((i = 0; i < 600; i++)); do [[ "$(grep -cF -- "$2" "${ROOT}/gh.log" 2>/dev/null)" -lt "$1" ]] || return 0; sleep 0.1; done
  echo "gh's log never held $1 of '$2'" >&2; return 1
}
# red <sha> / logged — put a red of main on the board and in events.tsv; what the binary logged of reds and fixes.
red() {
  printf '2026-12-01T00:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "$1" >> "${EV}"
  printf -- '---\nkind: code\nstatus: ready\ntouches: [.]\n---\n\n# Fix main, red at %s\n' "${1:0:7}" > "${P}/docs/stories/fix-main-${1:0:7}.md"
}
logged() { awk -F'\t' '$2 ~ /^(main-red|main-green|fix-main)$/ { print $2, substr($3, 1, 40) }' "${EV}" 2>/dev/null | paste -sd, -; }
on_board() { find "${P}/docs/stories" -name 'fix-main-*' -exec basename {} .md \; | sort | paste -sd' ' -; }
hold() { mkdir "${LOCK}"; echo "$$ 2026-12-08T09:08:00Z fix_lock_test" > "${LOCK}/holder"; }
fresh() { rm -rf "${P}/.swarm" "${P}"/docs/stories/fix-main-* "${ROOT}/gh.log" "${ROOT}/git.log"; mkdir "${P}/.swarm"; : > "${EV}"; }
alive() { if kill -0 "$1" 2>/dev/null; then echo waits; else echo ended; fi; }

# _fix-main reads which repo the clone is last, then takes the lock. A second more would let it write.
fresh; hold; swarm "${ROOT}/out" STUB_HEAD="${A}" _fix-main . main "${A}"; pid=$!
until_log 2 "repo view https://github.com/o/r.git --json nameWithOwner"; sleep 2
is "_fix-main waits while another holds the lock, with nothing written" "waits||" "$(alive "${pid}")|$(on_board)|$(logged)"
rm -r "${LOCK}"; rc=0; wait "${pid}" || rc=$?
is "_fix-main writes its story and main-red once the lock is freed, and lets go" "0|fix-main-${A:0:7}|main-red ${A}|no" \
  "${rc}|$(on_board)|$(logged)|$([[ -e "${LOCK}" ]] && echo yes || echo no)"

# _clear-red-main reads CI at the green commit, then takes the lock.
fresh; red "${A}"; hold; swarm "${ROOT}/out" STUB_CI=success _clear-red-main "o/r main" "${B}" "CI on main is green"; pid=$!
until_log 1 "/commits/${B}/check-runs"; sleep 2
is "_clear-red-main waits while another holds the lock, with nothing cleared" "waits|fix-main-${A:0:7}|main-red ${A}" "$(alive "${pid}")|$(on_board)|$(logged)"
rm -r "${LOCK}"; rc=0; wait "${pid}" || rc=$?
is "_clear-red-main logs main-green and retires the fix once the lock is freed, and lets go" \
  "0||main-red ${A},main-green ${B},fix-main fix-main-${A:0:7}|no" "${rc}|$(on_board)|$(logged)|$([[ -e "${LOCK}" ]] && echo yes || echo no)"

# The lead's clear, still bash's clear_red_main: its holder file is read by spinning on builtins while it
# runs. The fix's body is long, so the hold lasts long enough to catch, and a round that missed it runs again.
# If dispatch leaves CALL_LINE unset, a lock it left behind names no command of the lead's: this goes red.
CATCH_ROUNDS=20 HELD=""
for ((round = 1; round <= CATCH_ROUNDS; round++)); do
  fresh; red "${A}"
  awk 'BEGIN { for (i = 0; i < 20000; i++) print "a line of the body, so a read of it takes a moment" }' >> "${P}/docs/stories/fix-main-${A:0:7}.md"
  swarm "${ROOT}/out" STUB_CI=success _lead-reads clear-red "o/r main" "${B}" "CI on main is green"; pid=$!
  until read -r _ _ HELD 2>/dev/null < "${LOCK}/holder" || ! kill -0 "${pid}" 2>/dev/null; do :; done
  rc=0; wait "${pid}" || rc=$?
  [[ -z "${HELD}" ]] || break
done
is "_lead-reads clear-red holds the lock under its own swarm.sh command, and clears the red" \
  "0|clear-red 0|_lead-reads clear-red o/r main ${B} CI on main is green||no" \
  "${rc}|$(tr '\t' ' ' < "${ROOT}/out")|${HELD}|$(on_board)|$([[ -e "${LOCK}" ]] && echo yes || echo no)"

# Two at once, A's red and B's, beside O's. The lock is held until both wait on it.
fresh; red "${O}"; hold
swarm "${ROOT}/outa" STUB_HEAD="${A}" _fix-main . main "${A}"; pa=$!
swarm "${ROOT}/outb" STUB_HEAD="${B}" _fix-main . main "${B}"; pb=$!
until_log 4 "repo view https://github.com/o/r.git --json nameWithOwner"; sleep 2
is "two _fix-main runs at once both wait while another holds the lock" "waits waits||main-red ${O}" "$(alive "${pa}") $(alive "${pb}")|$(cat "${ROOT}/git.log" 2>/dev/null)|$(logged)"
rm -r "${LOCK}"; rc=0; wait "${pa}" || rc=$?; wait "${pb}" || rc=$?
is "two _fix-main runs at once take the lock one at a time, and leave the newest red's story" "0|in out in out|fix-main-${B:0:7}|no" \
  "${rc}|$(paste -sd' ' - < "${ROOT}/git.log")|$(on_board)|$([[ -e "${LOCK}" ]] && echo yes || echo no)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
