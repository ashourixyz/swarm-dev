#!/usr/bin/env bash
# binary_dispatch_test.sh — bin/swarm.sh's dispatch runs the binary for a command with a marker
# bin/ported/<name> (is_ported, binary_run in bin/lib/binary.sh), inside the bash frame. It runs swarm.sh
# from a copy of the plugin with no .git, holding the marker bin/ported/wrapper-fixture, with SWARMDEV_BIN
# naming a wrapper that logs each start and then runs make test's binary, and gh and go stubs first on
# PATH that log any call and exit 1. From a project whose config sets board_dir and two other keys,
# wrapper-fixture prints the project and the board, stdin, and each key's value and source as
# `swarm.sh config` gives them. Its failure line and exit code, or with no line 'failed (exit <n>)', and
# the fields it writes reach the command's events.tsv line, as a bash command's die and event_fields do.
# SWARM_FORBID_PROJECT naming the project refuses it before the binary starts. A name holding / or a
# leading ., and a name with no marker, never start the binary. A caller's SWARMDEV_DIE_FILE,
# SWARMDEV_FIELDS_FILE and SWARMDEV_CFG_ names never reach it, a logged command's or a read-only one's
# (a second copy whose READ_ONLY_COMMANDS names wrapper-fixture). SWARMDEV_BIN a bare name runs the file
# of that name in the cwd, as binary_find checked it, not one found on PATH. Every swarm.sh call first
# starts the binary once as `_settings-load <copy>/bin/settings` (load_settings), before the dispatch;
# the counts of the dispatch's starts leave that one out. With no binary to run, the command dies with
# binary_find's line in load_settings, before main logs it, and with a binary that prints no settings it
# dies naming that binary. Both stub logs stay empty.
# Two forms: wrapper-fixture's Go form gets exactly its arguments, and its bash forms (a first argument
# name or board-rel) reach the _name and _board-rel arms through the bridge (cmd/swarm/bridge.go), from
# a binary run in a cwd outside the project, and print and exit as those arms do run directly, usage
# errors included. Bash runs the binary's _wrapper-fixture entry as it runs its own _ arms, with its
# arguments, and with herdr's socket and a herdr stub present it labels no workspace, which
# wrapper-fixture does.
# The installed copy: with SWARMDEV_BIN unset, the copy's own <copy>/swarm (BINARY_BUILD_PATH), a wrapper
# that logs its arguments and then runs make test's binary, is what binary_ensure exports. swarm.sh
# _trusted <plain folder>, a command with no marker, then starts the binary once per call as
# `_require-trusted <folder> <CLAUDE_CONFIG_DIR>/.claude.json` (require_trusted's helper entry), after
# its one `_settings-load <copy>/bin/settings`, and
# prints trusted for a folder .claude.json trusts and require_trusted's die line for one it does not.
# The report constants and log paths: wrapper-fixture prints each as bash holds it (a test arm
# _frame-values, added to the copy's dispatch, prints bash's), the gh cache empty with SWARM_GH_CACHE set
# empty, and the backlog conductor's name unset, a caller's too. The wrapper's log counts conductor_name's
# `_conductor backlog` runs: none for wrapper-fixture, run once or twice in separate $(...) (a test arm
# _frame-twice), and one for outcomes (a marker in the copy, run by a stand-in binary), which gets the
# name _conductor backlog prints, its hash the one cksum gives the project's path. None of them runs
# _path-hash, and a cksum stub first on PATH shows that none of them starts cksum. With the stand-in's
# _conductor failing, outcomes stops on binary_run's line and never runs. swarm.sh _path-hash <dir> prints the six digits and no newline, read
# from its raw stdout, and logs no events.tsv line.
# The start fields: wrapper-fixture start-fields prints each path and limit an agent start reads as bash
# holds it (a test arm _frame-start prints bash's), the prompt timeout and its reads as
# SWARM_PROMPT_TIMEOUT_MS sets them, the resume dir and the .claude.json under CLAUDE_CONFIG_DIR, or HOME
# with it empty, and SETTLE_READS' default under a caller's own (a test arm _frame-local); never a caller's.
# The writers' fields: wrapper-fixture writer-fields prints board_paths' lines for a board at the root, in
# docs/ and outside the repo (none), and the finding kind rule, as bash holds them; never a caller's, and
# the board's paths unset where board_paths is not defined (a test arm _frame-nopaths).
# The story fields: wrapper-fixture story-fields prints the project brief's path, with no brief file and
# with one, and STARTS_PER_REVIEW and CAP_ROUND, as bash holds them; never a caller's.
# The close fields: wrapper-fixture close-fields prints CLOSE_IDLE_SECONDS (SWARM_CLOSE_IDLE_SECONDS, or 1200),
# CLOSE_CMD_SECONDS, CLOSE_IDLE_POLL, CLOSING_DIR, STEP_UP_PARTWAY and STEP_UP_BUSY as bash holds them.
# The restart fields: wrapper-fixture restart-fields prints LEAD_MANUAL and HERDR_LIST_WAIT as bash holds
# them, with SWARM_RESTART_READ_WAIT set too; never a caller's.
# The merge fields: wrapper-fixture merge-fields prints MERGE_CI_SECONDS and MERGE_BASE_ROUNDS as bash holds
# the bare constants, with SWARM_MERGE_CI_SECONDS set too; never a caller's.
# The exec in place: with a marker, wait-pr and watch (EXEC_PORTED) run a stand-in binary in swarm.sh's
# own process (binary_exec), so a TERM to swarm.sh's pid leaves no process of the run alive, and INT, TERM
# and HUP to the pid or to its group give the stand-in's own exit codes, which wait-pr's EXIT trap leaves
# as they are. A die before the exec still runs that trap: wait-pr with no binary exits 2.
# The exec'd run's name: with wait added to a copy's EXEC_PORTED, wait, wait-pr and watch run a Go
# stand-in whose ps line reads `swarm.sh <command> <arg>`, and _resend-busy over that ps list finds the
# exec'd swarm.sh wait naming its agent and none for another. A binary run as swarm.sh, with no swarm.sh on
# PATH, still starts _report-read's detached copy of itself (bridgeDetached) and prints its read.
# The wait --lead route: with a stand-in marker bin/ported/wait and a binary that logs its argv and
# exits 9 for wait, swarm.sh wait --lead runs its bash lead form (wait_lead_form) in swarm.sh's own
# process and never the binary's wait: its pid holds .swarm/lead/pid, its command line is `swarm.sh wait
# --lead`, and a new wait --lead replaces it (replaced:, 143). wait --past <sha> s --lead prints its
# refusal and the wait-failed: line, exit 1, and wait s 1000 runs the binary's wait once. From the lead's
# workspace, wait --lead labels it (lead_rename) before its lead form runs.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
REAL_BIN="${SWARMDEV_BIN}"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[[ -d "${tmp}" ]] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# A Unix socket path has a short limit (104 bytes on macOS), so herdr's stand-in socket gets a short dir.
sock_dir="$(mktemp -d /tmp/swarm-bd.XXXXXX)" || { echo "mktemp -d failed" >&2; rm -rf "${ROOT}"; exit 1; }
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}" "${sock_dir}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

STUBS="${ROOT}/stubs"; LOGS="${ROOT}/logs"; mkdir -p "${STUBS}" "${LOGS}"
for s in gh go; do
  printf '#!/bin/sh\necho "$*" >> "%s/%s"\nexit 1\n' "${LOGS}" "${s}" > "${STUBS}/${s}"
  chmod +x "${STUBS}/${s}"
done
# The binary every run is handed: a wrapper that logs a start and its entry, then runs make test's binary.
WRAP="${ROOT}/wrap/swarm"; mkdir -p "${ROOT}/wrap"
# shellcheck disable=SC2016 # the $1 is the wrapper script's own
printf '#!/bin/sh\necho "start $1" >> "%s/wrap"\nexec "%s" "$@"\n' "${LOGS}" "${REAL_BIN}" > "${WRAP}"; chmod +x "${WRAP}"

# The plugin copy, with no .git, and the fixture's marker. A file bin/ported/sub/wrapper-fixture and a
# marker .hidden, which a name holding / or a leading . would reach were it not refused.
T="${ROOT}/tree"; mkdir -p "${T}"
# hooks/ too: lead-session.sh's lead_project is what lets a command label the lead's workspace.
cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${REPO}/hooks" "${T}/"; copy_lists "${REPO}" "${T}"
mkdir -p "${T}/bin/ported/sub"
: > "${T}/bin/ported/wrapper-fixture"; : > "${T}/bin/ported/sub/wrapper-fixture"; : > "${T}/bin/ported/.hidden"
: > "${T}/bin/ported/_wrapper-fixture"
check "the copy has no .git" no "$([[ -e "${T}/.git" ]] && echo yes || echo no)"
# The same copy, but with wrapper-fixture read-only, so main runs it with no die file of its own.
T2="${ROOT}/tree-ro"; cp -R "${T}" "${T2}"
perl -pi -e 's/^READ_ONLY_COMMANDS="/READ_ONLY_COMMANDS="wrapper-fixture /' "${T2}/bin/swarm.sh"
check "the read-only copy's READ_ONLY_COMMANDS names wrapper-fixture" 1 \
  "$(grep -c '^READ_ONLY_COMMANDS="wrapper-fixture ' "${T2}/bin/swarm.sh" || true)"

# The project: not a git repo, with board_dir and two other keys set.
P="${ROOT}/proj"; mkdir -p "${P}/.claude/swarm" "${P}/board"
printf 'board_dir = board\nmerge = agent\nstall_minutes = 45\n' > "${P}/.claude/swarm/config"
EVENTS="${P}/.swarm/events.tsv"

# sw <tree> [NAME=value...] -- <swarm args...> — run <tree>'s swarm.sh from the project, stdin from
# ${ROOT}/stdin, with the stubs first on PATH and SWARMDEV_BIN the wrapper. Sets out, err and rc.
sw() {
  local tree="$1" envs=(); shift
  while [[ "$1" != -- ]]; do envs+=("$1"); shift; done; shift
  rc=0
  (cd "${P}" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${WRAP}" ${envs[@]+"${envs[@]}"} \
     "${BASH}" "${tree}/bin/swarm.sh" "$@") < "${ROOT}/stdin" > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  out="$(cat "${ROOT}/out")"; err="$(cat "${ROOT}/err")"
}
# starts, events — how many starts the wrapper logged for the dispatch (every one but load_settings'
# _settings-load, and the config entry the two config calls below read the frame through), and how many
# events.tsv lines; 0 when no file yet.
LOAD_START="start _settings-load"
CONFIG_START="start config"
starts() { if [[ -f "${LOGS}/wrap" ]]; then grep -cvx -e "${LOAD_START}" -e "${CONFIG_START}" "${LOGS}/wrap" || true; else echo 0; fi; }
events() { if [[ -f "${EVENTS}" ]]; then grep -c '' "${EVENTS}"; else echo 0; fi; }
# last_event <field> — the last events.tsv line's command (2), target (3), or its outcome's text (out)
# and tail (tail), split at agents.sh's EVENT_SEP.
last_event() {
  local c t o
  IFS=$'\t' read -r _ c t _ o <<< "$(tail -1 "${EVENTS}")"
  case "$1" in 2) echo "${c}" ;; 3) echo "${t}" ;; out) echo "${o%% ~~ *}" ;; tail) echo "${o#* ~~ }" ;; esac
}
: > "${ROOT}/stdin"

# The frame, as swarm.sh config gives it.
sw "${T}" -- config; config="${out}"
sw "${T}" -- config board_dir; board="${out}"
check "config reads the project's board" "${P}/board" "${board}"
printf 'one\ntwo words\n' > "${ROOT}/stdin"
sw "${T}" -- wrapper-fixture t1
: > "${ROOT}/stdin"
check "wrapper-fixture: exits 0" 0 "${rc}"
check "wrapper-fixture: says nothing on stderr" "" "${err}"
check "wrapper-fixture: the wrapper logged one start" 1 "$(starts)"
check "each of the three calls started _settings-load once, and each config call then started config, wrapper-fixture's before its own start" \
  "${LOAD_START}|${CONFIG_START}|${LOAD_START}|${CONFIG_START}|${LOAD_START}|start wrapper-fixture" "$(paste -sd '|' - < "${LOGS}/wrap")"
check "wrapper-fixture: the project, as config gives it" "$(grep '^project = ' <<< "${config}")" "$(grep '^project = ' <<< "${out}")"
check "wrapper-fixture: the board, as config board_dir gives it" "board = ${board}" "$(grep '^board = ' <<< "${out}")"
check "wrapper-fixture: the plugin root it runs from" "home = ${T}" "$(grep '^home = ' <<< "${out}")"
check "wrapper-fixture: a board in a project with no .git is not in the repo, and its path is from the root" \
  "board_rel = board/|board_in_repo = 0" "$(grep '^board_rel = ' <<< "${out}")|$(grep '^board_in_repo = ' <<< "${out}")"
check "wrapper-fixture: its argument" "arg = t1" "$(grep '^arg = ' <<< "${out}")"
check "wrapper-fixture: stdin, line by line" "stdin = one|stdin = two words" "$(grep '^stdin = ' <<< "${out}" | paste -sd '|' -)"
# REPORT_RE: the report constants' and log paths' lines, which the report fields check below reads.
REPORT_RE='^(claude_projects|agents_log|events_log|sessions_dir|findings_log|finding_reviewers|builder_roles|agent_kinds|no_agent_starts|agent_name_max|gh_cache) = '
settings="$(grep -Ev -e '^(project|board|home|board_rel|board_in_repo|arg|stdin) = ' -e "${REPORT_RE}" -e '^backlog_conductor( = | unset$)' <<< "${out}")"
check "wrapper-fixture: each key's value and source, as config gives them" \
  "$(grep -v '^project = ' <<< "${config}" | LC_ALL=C sort)" "$(LC_ALL=C sort <<< "${settings}")"
check "wrapper-fixture: the config's own lines are among them" 3 "$(grep -c "(${P}/.claude/swarm/config:[123])\$" <<< "${settings}" || true)"
check "wrapper-fixture: logged as a command, ok" "wrapper-fixture|t1|ok" "$(last_event 2)|$(last_event 3)|$(last_event out)"

# A failure with a line, and fields: the line is the outcome, and the fields follow it.
n="$(events)"
sw "${T}" -- wrapper-fixture t2 --field k=v --field two=a_b --fail 3 --line "it broke here"
check "a failure with a line: exits 3" 3 "${rc}"
check "a failure with a line: one events.tsv line" $((n + 1)) "$(events)"
check "a failure with a line: the line is the outcome" "wrapper-fixture|t2|it broke here" "$(last_event 2)|$(last_event 3)|$(last_event out)"
check "a failure with a line: the fields reach the line" "k=v two=a_b" "$(last_event tail | sed 's/ version=.*//')"
sw "${T}" -- wrapper-fixture t3 --fail 3
check "a failure with no line: exits 3" 3 "${rc}"
check "a failure with no line: the outcome says the exit code" "t3|failed (exit 3)" "$(last_event 3)|$(last_event out)"

# The board's place in the repo, as bash computes it (board_rel and BOARD_IN_REPO) and binary_run hands it
# over: a board at the root (empty path, in the repo), in a subdirectory (docs/, in the repo) and outside
# the repo (its full path, not in the repo). The project dir is swapped for each case, as sw runs from P.
P_KEEP="${P}"
for case in root subdir outside; do
  P="${ROOT}/board-${case}"; mkdir -p "${P}/.claude/swarm" "${P}/.git"
  case "${case}" in
    root) bd="."; want_rel=""; want_in=1 ;;
    subdir) bd="docs"; mkdir -p "${P}/docs"; want_rel="docs/"; want_in=1 ;;
    outside) bd="${ROOT}/board-outside-dir"; mkdir -p "${bd}"; want_rel="$(cd "${bd}" && pwd -P)/"; want_in=0 ;;
  esac
  printf 'board_dir = %s\n' "${bd}" > "${P}/.claude/swarm/config"
  sw "${T}" -- wrapper-fixture t-board-"${case}"
  check "board ${case}: exits 0" 0 "${rc}"
  check "board ${case}: board_rel and board_in_repo reach the binary" "board_rel = ${want_rel}|board_in_repo = ${want_in}" \
    "$(grep '^board_rel = ' <<< "${out}")|$(grep '^board_in_repo = ' <<< "${out}")"
  # The writers' fields: board_paths' lines, none outside the repo, and the finding kind rule.
  want_paths=""
  [[ "${want_in}" == 0 ]] || want_paths="${want_rel}stories/|${want_rel}epics/|${want_rel}hld/|${want_rel}Board.base|${want_rel}.obsidian/|${want_rel}retros/*.md"
  sw "${T}" -- wrapper-fixture writer-fields
  check "board ${case}: the writers' fields reach the binary as bash holds them" \
    "0|board_paths = ${want_paths}|finding_kind_re = ^[a-z0-9]+(-[a-z0-9]+)*\$|finding_kind_max = 32" "${rc}|$(paste -sd '|' - <<< "${out}")"
done
sw "${T}" SWARMDEV_BOARD_PATHS=stale SWARMDEV_FINDING_KIND_MAX=stale -- wrapper-fixture writer-fields
check "writer fields: a caller's SWARMDEV_BOARD_PATHS and SWARMDEV_FINDING_KIND_MAX never reach the binary (the board is outside git)" \
  "board_paths = |finding_kind_max = 32" "$(grep -E '^(board_paths|finding_kind_max) = ' <<< "${out}" | paste -sd '|' -)"
# Where board_paths is not defined, as in a run before merge.sh is sourced, the board's paths reach the
# binary unset, never a caller's: a test arm _frame-nopaths runs wrapper-fixture writer-fields with it undefined.
ARM='    _frame-nopaths) unset -f board_paths; binary_run wrapper-fixture writer-fields ;;' \
  perl -0pi -e 's/^(    _board-rel\) )/$ENV{ARM}\n$1/m' "${T}/bin/swarm.sh"
check "the copy's dispatch has the _frame-nopaths test arm" 1 "$(grep -c '^    _frame-nopaths) ' "${T}/bin/swarm.sh" || true)"
sw "${T}" SWARMDEV_BOARD_PATHS=stale -- _frame-nopaths
check "writer fields: with board_paths undefined, the binary gets the board's paths unset, not a caller's" \
  "0|board_paths unset" "${rc}|$(grep '^board_paths' <<< "${out}" || true)"
P="${P_KEEP}"

# SWARM_FORBID_PROJECT naming the project: refused before the binary starts.
was="$(starts)"
sw "${T}" "SWARM_FORBID_PROJECT=${P}" -- wrapper-fixture t4
check "forbidden project: fails" 1 "${rc}"
check "forbidden project: says the refusal" yes "$([[ "${err}" == "swarm: SWARM_FORBID_PROJECT: ${P} is the checkout the tests run from"* ]] && echo yes || echo "no: ${err}")"
check "forbidden project: the binary never started" "${was}" "$(starts)"

# A name that reaches a marker only through a / or a leading ., or that has no marker, never starts it.
check "../ported/wrapper-fixture reaches a marker file" yes "$([[ -f "${T}/bin/ported/../ported/wrapper-fixture" ]] && echo yes)"
for name in ../ported/wrapper-fixture sub/wrapper-fixture .hidden no-marker; do
  was="$(starts)"
  sw "${T}" -- "${name}"
  check "name ${name}: the binary never started" "${was}" "$(starts)"
  check "name ${name}: falls to the usage text and exit 2" 2 "${rc}"
done

# SWARMDEV_BIN a bare name: the file binary_find checked in the cwd runs, not a namesake on PATH.
# shellcheck disable=SC2016 # the $1 is the wrapper script's own
printf '#!/bin/sh\necho "start $1" >> "%s/local"\nexec "%s" "$@"\n' "${LOGS}" "${REAL_BIN}" > "${P}/swarm"; chmod +x "${P}/swarm"
printf '#!/bin/sh\necho start >> "%s/decoy"\nexit 1\n' "${LOGS}" > "${STUBS}/swarm"; chmod +x "${STUBS}/swarm"
sw "${T}" SWARMDEV_BIN=swarm -- wrapper-fixture t7
check "SWARMDEV_BIN a bare name: exits 0" 0 "${rc}"
check "SWARMDEV_BIN a bare name: the cwd's file ran, for load_settings and the dispatch, and the PATH one did not" \
  "${LOAD_START} start wrapper-fixture|" \
  "$(paste -sd ' ' - < "${LOGS}/local" 2>/dev/null || true)|$(cat "${LOGS}/decoy" 2>/dev/null || true)"
rm -f "${P}/swarm" "${STUBS}/swarm"

# No binary to run: the command dies with binary_find's line on stderr, in load_settings, which runs
# before main logs a command, so events.tsv gains no line.
n="$(events)"
sw "${T}" "SWARMDEV_BIN=${ROOT}/none" -- wrapper-fixture t8
check "no binary: fails" 1 "${rc}"
check "no binary: says binary_find's line" "swarm: binary: SWARMDEV_BIN names '${ROOT}/none', which is not a file" "${err}"
check "no binary: stops before main logs the command" "${n}" "$(events)"

# A binary that is not this copy's, which prints one word for _settings-load: load_settings stops, naming it.
printf '#!/bin/sh\necho hello\n' > "${ROOT}/wrap/other"; chmod +x "${ROOT}/wrap/other"
sw "${T}" "SWARMDEV_BIN=${ROOT}/wrap/other" -- config
check "a binary that prints no settings: load_settings' line, exit 1" \
  "1|swarm: ${ROOT}/wrap/other _settings-load printed no settings: it is not this copy's swarm binary" "${rc}|${err}"

# A caller's SWARMDEV_ names: its die file and fields file stay as they were, and its settings never
# reach the binary, whether main logs the command or not.
printf 'kept\n' > "${ROOT}/die"; printf 'kept=1\n' > "${ROOT}/fields"
inherited=("SWARMDEV_DIE_FILE=${ROOT}/die" "SWARMDEV_FIELDS_FILE=${ROOT}/fields" SWARMDEV_CFG_stray=x SWARMDEV_SRC_stray=x
  SWARMDEV_CFG_merge=stale SWARMDEV_SRC_merge=stale)
n="$(events)"
sw "${T}" "${inherited[@]}" -- wrapper-fixture t5 --field k=v --fail 3 --line "logged line"
check "inherited, logged: exits 3" 3 "${rc}"
check "inherited, logged: the line goes to events.tsv" "$((n + 1))|t5|logged line" "$(events)|$(last_event 3)|$(last_event out)"
check "inherited, logged: the caller's die file is as it was" kept "$(cat "${ROOT}/die")"
check "inherited, logged: the caller's fields file is as it was" kept=1 "$(cat "${ROOT}/fields")"
check "inherited, logged: no stray setting reaches the binary" "" "$(grep 'stray' <<< "${out}" || true)"
check "inherited, logged: merge is the config's" "$(grep '^merge = ' <<< "${config}")" "$(grep '^merge = ' <<< "${out}")"
n="$(events)"
sw "${T2}" "${inherited[@]}" -- wrapper-fixture t6 --field k=v --fail 3 --line "read-only line"
check "inherited, read-only: exits 3" 3 "${rc}"
check "inherited, read-only: nothing logged" "${n}" "$(events)"
check "inherited, read-only: the caller's die file is as it was" kept "$(cat "${ROOT}/die")"
check "inherited, read-only: the caller's fields file is as it was" kept=1 "$(cat "${ROOT}/fields")"

# Two forms. The Go form gets exactly its arguments, an empty last one too.
sw "${T}" -- wrapper-fixture a 'b c' ''
check "the Go form: exits 0" 0 "${rc}"
check "the Go form: exactly its arguments, in order" "arg = a|arg = b c|arg = " "$(grep '^arg = ' <<< "${out}" | paste -sd '|' -)"
# The bash forms run from a binary whose cwd is outside the project, so only the bridge's SWARM_PROJECT
# finds it.
AWAY="${ROOT}/away"; mkdir -p "${AWAY}"
WRAP_AWAY="${ROOT}/wrap/swarm-away"
printf '#!/bin/sh
cd "%s" || exit 1
exec "%s" "$@"
' "${AWAY}" "${REAL_BIN}" > "${WRAP_AWAY}"; chmod +x "${WRAP_AWAY}"
# bash_form <name> <label> [args] — run wrapper-fixture's <name> form through the bridge and the _<name>
# arm directly with the same args, and check both print and exit alike.
bash_form() {
  local name="$1" label="$2" via_out via_err via_rc; shift 2
  sw "${T}" "SWARMDEV_BIN=${WRAP_AWAY}" -- wrapper-fixture "${name}" "$@"
  via_out="${out}"; via_err="${err}"; via_rc="${rc}"
  sw "${T}" -- "_${name}" "$@"
  check "the bash form ${label}: prints what _${name} prints" "${out}" "${via_out}"
  check "the bash form ${label}: says what _${name} says on stderr" "${err}" "${via_err}"
  check "the bash form ${label}: exits as _${name} does" "${rc}" "${via_rc}"
}
bash_form name "name 'Some Slug!'" 'Some Slug!'
check "_name 'Some Slug!' run directly: the agent name, exit 0" "some-slug-|0" "${out}|${rc}"
bash_form board-rel "board-rel x 'y z'" x 'y z'
check "_board-rel run directly: the board's path from the project, exit 0" "board/|0" "${out}|${rc}"
# Usage errors: the Go form's line and exit 2, and the bash arm's message and code, unchanged.
sw "${T}" -- wrapper-fixture --fail
check "the Go form's usage error: its line and exit 2" "swarm: wrapper-fixture: --fail takes a value|2" "${err}|${rc}"
bash_form name "name with no slug"
check "_name with no slug run directly: bash's message for \${1:?slug}, exit 1" "yes|1" \
  "$([[ "${err}" == *"${T}/bin/swarm.sh: line "*": 1: slug" ]] && echo yes || echo "no: ${err}")|${rc}"

# Bash runs the binary's _ entry as it runs its own _ arms. herdr's socket and a herdr stub that logs
# each call are there, so a command that labels the lead's workspace calls herdr; _wrapper-fixture must not.
SOCK="${sock_dir}/h.sock"
python3 -c 'import socket, sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "${SOCK}"
printf '#!/bin/sh
echo "$*" >> "%s/herdr"
exit 1
' "${LOGS}" > "${STUBS}/herdr"; chmod +x "${STUBS}/herdr"
herdr_env=(HERDR_ENV=1 HERDR_WORKSPACE_ID=w1 HERDR_TAB_ID=w1:t0 "HERDR_SOCKET_PATH=${SOCK}")
sw "${T}" "${herdr_env[@]}" -- _wrapper-fixture a 'b c'
check "_wrapper-fixture: exits 0" 0 "${rc}"
check "_wrapper-fixture: the binary got exactly its two arguments" "arg = a|arg = b c" "$(grep '^arg = ' <<< "${out}" | paste -sd '|' -)"
check "_wrapper-fixture: no herdr call, so no workspace label" "" "$(cat "${LOGS}/herdr" 2>/dev/null || true)"
# The positive control: wrapper-fixture, with no _, labels the workspace, which calls herdr.
sw "${T}" "${herdr_env[@]}" -- wrapper-fixture c1
check "the control: wrapper-fixture calls herdr to label the workspace" yes \
  "$([[ -s "${LOGS}/herdr" ]] && echo yes || echo no)"
rm -f "${STUBS}/herdr"

# The installed copy: SWARMDEV_BIN unset, so binary_ensure finds the copy's own binary at <copy>/swarm,
# here a wrapper that logs its arguments, one start a line, then runs make test's binary. _trusted has
# no marker: its bash runs require_trusted, which starts the binary's _require-trusted entry.
# shellcheck disable=SC2016 # the $ names are the wrapper script's own
printf '#!/bin/sh\nfor a in "$@"; do printf "[%%s]" "$a"; done >> "%s/installed"\necho >> "%s/installed"\nexec "%s" "$@"\n' \
  "${LOGS}" "${LOGS}" "${REAL_BIN}" > "${T}/swarm"; chmod +x "${T}/swarm"
check "the installed copy: _trusted has no marker" no "$([[ -e "${T}/bin/ported/_trusted" ]] && echo yes || echo no)"
PLAIN="${ROOT}/plain"; mkdir -p "${PLAIN}" "${ROOT}/trust-config"
TRUST_CFG="${ROOT}/trust-config/.claude.json"
check "the installed copy: the plain folder is outside git" no \
  "$(git -C "${PLAIN}" rev-parse --show-toplevel >/dev/null 2>&1 && echo yes || echo no)"
# installed <folder> — run the copy's swarm.sh _trusted <folder> from the project, with SWARMDEV_BIN unset.
installed() {
  rc=0
  (cd "${P}" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT -u SWARMDEV_BIN PATH="${STUBS}:${PATH}" CLAUDE_CONFIG_DIR="${ROOT}/trust-config" \
     "${BASH}" "${T}/bin/swarm.sh" _trusted "$1") < /dev/null > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  out="$(cat "${ROOT}/out")"; err="$(cat "${ROOT}/err")"
}
printf '{"projects": {"%s": {"hasTrustDialogAccepted": true}}}' "${PLAIN}" > "${TRUST_CFG}"
installed "${PLAIN}"
check "the installed copy, a trusted folder: prints trusted, exit 0, nothing on stderr" "trusted|0|" "${out}|${rc}|${err}"
printf '{"projects": {}}' > "${TRUST_CFG}"
installed "${PLAIN}"
check "the installed copy, an untrusted folder: require_trusted's die line, exit 1" \
  "|1|swarm: Claude Code does not trust ${PLAIN} yet, so the agent would stall on its trust prompt. Run claude in ${PLAIN} once, accept the prompt, then try again." \
  "${out}|${rc}|${err}"
check "the installed copy: per call, one _settings-load of its own settings, then one _require-trusted start with the folder and the config" \
  "[_settings-load][${T}/bin/settings]|[_require-trusted][${PLAIN}][${TRUST_CFG}]|[_settings-load][${T}/bin/settings]|[_require-trusted][${PLAIN}][${TRUST_CFG}]" \
  "$(paste -sd '|' - < "${LOGS}/installed" 2>/dev/null || true)"
rm -f "${T}/swarm"

# The report constants and log paths. Three test arms go into the copy's dispatch, before _board-rel:
# _frame-values prints each as bash holds it, and _frame-twice runs binary_run wrapper-fixture twice, each
# in its own $(...). _frame-ifs runs it once under a caller's IFS of a comma.
cat > "${ROOT}/arms" <<'ARMS'
    _frame-values) printf '%s\n' "claude_projects = ${CLAUDE_PROJECTS}" "agents_log = ${AGENTS_LOG}" "events_log = ${EVENTS_LOG}" \
      "sessions_dir = ${SESSIONS_DIR}" "findings_log = ${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}" \
      "finding_reviewers = ${FINDING_REVIEWERS}" "builder_roles = ${BUILDER_ROLES}" "agent_kinds = ${AGENT_KINDS}" \
      "no_agent_starts = ${NO_AGENT_STARTS}" "agent_name_max = ${AGENT_NAME_MAX}" "gh_cache = ${GH_CACHE}" ;;
    _frame-twice) _ft1="$(binary_run wrapper-fixture one)"; _ft2="$(binary_run wrapper-fixture two)"; printf '%s\n' "${_ft1}" "${_ft2}" ;;
    _frame-ifs) ( IFS=,; binary_run wrapper-fixture t-ifs ) ;;
ARMS
ARMS="$(cat "${ROOT}/arms")" perl -0pi -e 's/^(    _board-rel\) )/$ENV{ARMS}\n$1/m' "${T}/bin/swarm.sh"
check "the copy's dispatch has the three test arms" 3 "$(grep -cE '^    _frame-(values|twice|ifs)\) ' "${T}/bin/swarm.sh" || true)"
CP="${ROOT}/claude-projects"
sw "${T}" "CLAUDE_PROJECTS_DIR=${CP}" -- _frame-values; bash_values="${out}"
check "_frame-values: bash holds all eleven, none of them empty" "11|0|0" \
  "$(grep -cE "${REPORT_RE}" <<< "${bash_values}" || true)|$(grep -c ' = $' <<< "${bash_values}" || true)|${rc}"
check "_frame-values: the paths are this project's, and the gh cache is its default with SWARM_GH_CACHE unset" \
  "claude_projects = ${CP}|events_log = ${EVENTS}|findings_log = ${P}/.swarm/findings.tsv|gh_cache = ${P}/.swarm/gh-cache" \
  "$(grep -E '^(claude_projects|events_log|findings_log|gh_cache) = ' <<< "${bash_values}" | paste -sd '|' -)"
sw "${T}" "CLAUDE_PROJECTS_DIR=${CP}" -- wrapper-fixture t-report
check "report fields: wrapper-fixture exits 0" 0 "${rc}"
check "report fields: each reaches the binary as bash holds it" "${bash_values}" "$(grep -E "${REPORT_RE}" <<< "${out}" || true)"
check "report fields: wrapper-fixture is not in BINARY_BACKLOG_ENTRIES, so its backlog conductor's name is unset" \
  "backlog_conductor unset" "$(grep '^backlog_conductor' <<< "${out}" || true)"
# A caller's IFS: bash 3.2 runs the $( ) in `IFS=$'\t' read ... <<< "$(binary_run ...)"` under the tab.
sw "${T}" -- wrapper-fixture t-ifs; plain="${out}"
sw "${T}" -- _frame-ifs
check "a caller's IFS changes nothing the binary gets" "0|${plain}" "${rc}|${out}"
sw "${T}" SWARM_GH_CACHE= -- wrapper-fixture t-cache-off
check "report fields: with SWARM_GH_CACHE set empty, the gh cache reaches the binary empty" "gh_cache = " "$(grep '^gh_cache = ' <<< "${out}" || true)"
sw "${T}" SWARMDEV_EVENTS_LOG=stale SWARMDEV_BACKLOG_CONDUCTOR=stale -- wrapper-fixture t-stale
check "report fields: a caller's SWARMDEV_EVENTS_LOG and SWARMDEV_BACKLOG_CONDUCTOR never reach the binary" \
  "events_log = ${EVENTS}|backlog_conductor unset" "$(grep -E '^(events_log = |backlog_conductor)' <<< "${out}" | paste -sd '|' -)"

# The start fields: the paths and limits an agent start reads. Two more test arms go into the copy's
# dispatch: _frame-start prints each bash holds, and _frame-local runs binary_run wrapper-fixture
# start-fields from a function holding a SETTLE_READS of its own, as start_agent and rung_late do.
cat > "${ROOT}/start-arms" <<'ARMS'
    _frame-start) printf '%s\n' "state_dir = ${STATE_DIR}" "pane_dir = ${PANE_DIR}" "lead_dir = ${LEAD_DIR}" \
      "resume_dir = ${RESUME_DIR}" "versions_dir = ${VERSIONS_DIR}" "retired_log = ${RETIRED_LOG}" \
      "panes_per_tab = ${PANES_PER_TAB}" "herdr_start_ms = ${HERDR_START_MS}" "env_ready_ms = ${ENV_READY_MS}" \
      "prompt_timeout_ms = ${PROMPT_TIMEOUT_MS}" "slow_prompt_timeout_ms = ${SLOW_PROMPT_TIMEOUT_MS}" \
      "settle_reads = ${SETTLE_READS}" "prompt_timeout_set = ${PROMPT_TIMEOUT_SET}" "agent_shell = ${AGENT_SHELL}" ;;
    _frame-local) frame_local() { local SETTLE_READS=99; binary_run wrapper-fixture start-fields; }; frame_local ;;
ARMS
ARMS="$(cat "${ROOT}/start-arms")" perl -0pi -e 's/^(    _board-rel\) )/$ENV{ARMS}\n$1/m' "${T}/bin/swarm.sh"
check "the copy's dispatch has the two start test arms" 2 "$(grep -cE '^    _frame-(start|local)\) ' "${T}/bin/swarm.sh" || true)"
# START_RE: the start fields' lines that bash holds as variables; claude_json is worked out at each run.
START_RE='^(state_dir|pane_dir|lead_dir|resume_dir|versions_dir|retired_log|panes_per_tab|herdr_start_ms|env_ready_ms|prompt_timeout_ms|slow_prompt_timeout_ms|settle_reads|prompt_timeout_set|agent_shell) = '
sw "${T}" -- _frame-start; bash_start="${out}"
check "_frame-start: bash holds all fourteen, none of them empty" "14|0|0" \
  "$(grep -cE "${START_RE}" <<< "${bash_start}" || true)|$(grep -c ' = $' <<< "${bash_start}" || true)|${rc}"
check "_frame-start: the paths are this project's and CLAUDE_CONFIG_DIR's, the limits their defaults" \
  "state_dir = ${P}/.swarm/state|resume_dir = ${CLAUDE_CONFIG_DIR}/swarm-dev/resume|prompt_timeout_ms = 60000|settle_reads = 12|prompt_timeout_set = 0" \
  "$(grep -E '^(state_dir|resume_dir|prompt_timeout_ms|settle_reads|prompt_timeout_set) = ' <<< "${bash_start}" | paste -sd '|' -)"
sw "${T}" -- wrapper-fixture start-fields
check "start fields: wrapper-fixture exits 0" 0 "${rc}"
check "start fields: each reaches the binary as bash holds it" "${bash_start}" "$(grep -E "${START_RE}" <<< "${out}" || true)"
check "start fields: the .claude.json is require_trusted's, under CLAUDE_CONFIG_DIR" \
  "claude_json = ${CLAUDE_CONFIG_DIR}/.claude.json" "$(grep '^claude_json' <<< "${out}" || true)"
sw "${T}" SWARM_PROMPT_TIMEOUT_MS=10000 -- wrapper-fixture start-fields
check "start fields: with SWARM_PROMPT_TIMEOUT_MS=10000, the binary gets its timeout, its reads and that it was set" \
  "prompt_timeout_ms = 10000|settle_reads = 2|prompt_timeout_set = 1" \
  "$(grep -E '^(prompt_timeout_ms|settle_reads|prompt_timeout_set) = ' <<< "${out}" | paste -sd '|' -)"
sw "${T}" "CLAUDE_CONFIG_DIR=${ROOT}/other-config" -- wrapper-fixture start-fields
check "start fields: the resume dir and the .claude.json follow CLAUDE_CONFIG_DIR" \
  "resume_dir = ${ROOT}/other-config/swarm-dev/resume|claude_json = ${ROOT}/other-config/.claude.json" \
  "$(grep -E '^(resume_dir|claude_json) = ' <<< "${out}" | paste -sd '|' -)"
sw "${T}" CLAUDE_CONFIG_DIR= -- wrapper-fixture start-fields
check "start fields: with CLAUDE_CONFIG_DIR empty, both are under HOME" \
  "resume_dir = ${HOME}/.claude/swarm-dev/resume|claude_json = ${HOME}/.claude.json" \
  "$(grep -E '^(resume_dir|claude_json) = ' <<< "${out}" | paste -sd '|' -)"
sw "${T}" -- _frame-local
check "start fields: a caller's own SETTLE_READS leaves the binary the default" "0|settle_reads = 12" \
  "${rc}|$(grep '^settle_reads' <<< "${out}" || true)"
sw "${T}" SWARMDEV_STATE_DIR=stale SWARMDEV_CLAUDE_JSON=stale -- wrapper-fixture start-fields
check "start fields: a caller's SWARMDEV_STATE_DIR and SWARMDEV_CLAUDE_JSON never reach the binary" \
  "state_dir = ${P}/.swarm/state|claude_json = ${CLAUDE_CONFIG_DIR}/.claude.json" \
  "$(grep -E '^(state_dir|claude_json) = ' <<< "${out}" | paste -sd '|' -)"

# The story fields: the project brief's path, whether or not the file exists, and STARTS_PER_REVIEW and
# CAP_ROUND as bash holds them (bin/lib/build.sh); never a caller's.
STORY_RE='^(project_brief|starts_per_review|cap_round)'
BRIEF="${P}/.claude/swarm/brief.md"
rm -f "${BRIEF}"
sw "${T}" -- wrapper-fixture story-fields
check "story fields: with no brief file, each reaches the binary as bash holds it" \
  "0|project_brief = ${BRIEF}|starts_per_review = 3|cap_round = 2" "${rc}|$(grep -E "${STORY_RE}" <<< "${out}" | paste -sd '|' -)"
printf 'a brief\n' > "${BRIEF}"
sw "${T}" SWARMDEV_PROJECT_BRIEF=stale SWARMDEV_STARTS_PER_REVIEW=stale SWARMDEV_CAP_ROUND=stale -- wrapper-fixture story-fields
check "story fields: with a brief file, each reaches the binary as bash holds it, never a caller's" \
  "0|project_brief = ${BRIEF}|starts_per_review = 3|cap_round = 2" "${rc}|$(grep -E "${STORY_RE}" <<< "${out}" | paste -sd '|' -)"
rm -f "${BRIEF}"
# The cap round check: finding_rule's round cap is the frame's CAP_ROUND, never a number of the binary's
# own. A test arm _frame-cap sets CAP_ROUND to 3 and runs finding_rule, which prints round 3.
ARM='    _frame-cap) CAP_ROUND=3; finding_rule ;;' \
  perl -0pi -e 's/^(    _board-rel\) )/$ENV{ARM}\n$1/m' "${T}/bin/swarm.sh"
check "the copy's dispatch has the _frame-cap test arm" 1 "$(grep -c '^    _frame-cap) ' "${T}/bin/swarm.sh" || true)"
sw "${T}" SWARMDEV_CAP_ROUND=stale -- _frame-cap
check "cap round: finding_rule prints the round cap bash holds, CAP_ROUND set to 3" \
  "0|it back (from review round 3) or demote_kinds did (a kind it lists, before that round)." \
  "${rc}|$(grep -F 'it back (from review round' <<< "${out}" || true)"

# The close fields: close_when_idle's waits and dir, and step-up's two exit statuses, as bash holds them
# (bin/lib/lifecycle.sh); SWARM_CLOSE_IDLE_SECONDS and SWARM_CLOSE_IDLE_POLL change the first and the third.
CLOSE_RE='^(close_idle_seconds|close_cmd_seconds|close_idle_poll|closing_dir|step_up_partway|step_up_busy)'
sw "${T}" -- wrapper-fixture close-fields
check "close fields: unset, each reaches the binary with bash's default" \
  "0|close_idle_seconds = 1200|close_cmd_seconds = 1200|close_idle_poll = 5|closing_dir = ${P}/.swarm/closing|step_up_partway = 4|step_up_busy = 5" \
  "${rc}|$(grep -E "${CLOSE_RE}" <<< "${out}" | paste -sd '|' -)"
sw "${T}" SWARM_CLOSE_IDLE_SECONDS=7 SWARM_CLOSE_IDLE_POLL=0.2 SWARMDEV_CLOSE_IDLE_SECONDS=stale SWARMDEV_STEP_UP_BUSY=stale -- wrapper-fixture close-fields
check "close fields: SWARM_CLOSE_IDLE_SECONDS=7 gives 7 and SWARM_CLOSE_IDLE_POLL=0.2 gives 0.2, never a caller's SWARMDEV_ name" \
  "0|close_idle_seconds = 7|close_cmd_seconds = 1200|close_idle_poll = 0.2|closing_dir = ${P}/.swarm/closing|step_up_partway = 4|step_up_busy = 5" \
  "${rc}|$(grep -E "${CLOSE_RE}" <<< "${out}" | paste -sd '|' -)"

# The restart fields: LEAD_MANUAL (lifecycle.sh, under LEAD_DIR) and HERDR_LIST_WAIT (merge.sh) as bash
# holds them, never a caller's SWARMDEV_ names; SWARM_RESTART_READ_WAIT, restart's own wait, never changes the second.
RESTART_RE='^(lead_manual|herdr_list_wait)'
sw "${T}" SWARM_RESTART_READ_WAIT=5 SWARMDEV_LEAD_MANUAL=stale SWARMDEV_HERDR_LIST_WAIT=stale -- wrapper-fixture restart-fields
check "restart fields: each reaches the binary as bash holds it, never a caller's" \
  "0|lead_manual = ${P}/.swarm/lead/manual|herdr_list_wait = 30" "${rc}|$(grep -E "${RESTART_RE}" <<< "${out}" | paste -sd '|' -)"

# The merge fields: the review brief quotes MERGE_CI_SECONDS and MERGE_BASE_ROUNDS as bash holds the bare
# constants (bin/lib/merge.sh); SWARM_MERGE_CI_SECONDS, merge's own wait, never changes the first.
MERGE_RE='^(merge_ci_seconds|merge_base_rounds)'
sw "${T}" -- wrapper-fixture merge-fields
check "merge fields: each reaches the binary as bash's constant" \
  "0|merge_ci_seconds = 1800|merge_base_rounds = 3" "${rc}|$(grep -E "${MERGE_RE}" <<< "${out}" | paste -sd '|' -)"
sw "${T}" SWARM_MERGE_CI_SECONDS=5 SWARMDEV_MERGE_CI_SECONDS=stale SWARMDEV_MERGE_BASE_ROUNDS=stale -- wrapper-fixture merge-fields
check "merge fields: SWARM_MERGE_CI_SECONDS=5 leaves the binary 1800, and a caller's SWARMDEV_ names never reach it" \
  "0|merge_ci_seconds = 1800|merge_base_rounds = 3" "${rc}|$(grep -E "${MERGE_RE}" <<< "${out}" | paste -sd '|' -)"

# The backlog conductor's name: conductor_name backlog runs the binary's _conductor once, which the
# wrapper logs as `start _conductor`, so the log counts the times binary_run works the name out; the
# binary hashes the path in process, so the log has no `start _path-hash`. A cksum stub first on PATH
# logs each start, and bash's path_hash started one before the binary did its hash.
REAL_CKSUM="$(command -v cksum)"
printf '#!/bin/sh\necho start >> "%s/cksum"\nexec "%s" "$@"\n' "${LOGS}" "${REAL_CKSUM}" > "${STUBS}/cksum"; chmod +x "${STUBS}/cksum"
cksums() { if [[ -f "${LOGS}/cksum" ]]; then grep -c '' "${LOGS}/cksum"; else echo 0; fi; }
NAME_START="start _conductor"
names() { grep -cxF "${NAME_START}" "${LOGS}/wrap" || true; }
HASH_START="start _path-hash"
hashes() { grep -cxF "${HASH_START}" "${LOGS}/wrap" || true; }
# HASH: the project's path hash as the real cksum gives it, its CRC mod 2^24 in six hex digits, which
# bash's path_hash printed before the binary took it over.
crc="$(printf '%s' "${P}" | "${REAL_CKSUM}")"; HASH="$(printf '%06x' $((${crc%% *} % 16777216)))"
# counts — the _conductor, _path-hash and cksum starts since the last mark, joined by |.
mark() { k="$(names)"; h="$(hashes)"; n="$(cksums)"; }
counts() { echo "$(( $(names) - k ))|$(( $(hashes) - h ))|$(( $(cksums) - n ))"; }
mark
sw "${T}" -- _conductor backlog; conductor="${out}"
check "the control: _conductor backlog prints the name with cksum's hash of the project's path and exits 0, from 1 _conductor run, 0 _path-hash and 0 cksum" \
  "conduct-backlog-proj-${HASH}|0|1|0|0" "${conductor}|${rc}|$(counts)"
mark
sw "${T}" -- wrapper-fixture t-count
check "backlog count: a binary_run of wrapper-fixture, outside the list, runs 0 _conductor, 0 _path-hash and starts 0 cksum" "0|0|0|0" \
  "${rc}|$(counts)"
mark
sw "${T}" -- _frame-twice
check "backlog count: two binary_runs of wrapper-fixture, each in its own \$(...), run 0 _conductor, 0 _path-hash and start 0 cksum" "0|0|0|0" \
  "${rc}|$(counts)"
check "backlog count: both runs reached the binary, each with the name unset" "arg = one|arg = two|2" \
  "$(grep '^arg = ' <<< "${out}" | paste -sd '|' -)|$(grep -c '^backlog_conductor unset$' <<< "${out}" || true)"
# outcomes, with a marker in the copy, runs a stand-in binary that prints the name it was handed; every
# other entry, load_settings' _settings-load and _conductor among them, goes on through the wrapper, which
# logs it, to make test's binary. With ${ROOT}/name-fails present, the stand-in's _conductor fails.
BACKLOG_BIN="${ROOT}/wrap/backlog"
# shellcheck disable=SC2016 # the $ names are the stand-in script's own
printf '#!/bin/sh\nif [ "$1" = outcomes ]; then printf "backlog_conductor = %%s\\n" "${SWARMDEV_BACKLOG_CONDUCTOR-(unset)}"; exit 0; fi\nif [ "$1" = _conductor ] && [ -e "%s/name-fails" ]; then echo "the name failed" >&2; exit 1; fi\nexec "%s" "$@"\n' \
  "${ROOT}" "${WRAP}" > "${BACKLOG_BIN}"; chmod +x "${BACKLOG_BIN}"
: > "${T}/bin/ported/outcomes"
mark
sw "${T}" "SWARMDEV_BIN=${BACKLOG_BIN}" SWARMDEV_BACKLOG_CONDUCTOR=stale -- outcomes
check "backlog count: a binary_run of outcomes runs 1 _conductor, 0 _path-hash and starts 0 cksum" "0|1|0|0" \
  "${rc}|$(counts)"
check "backlog count: outcomes gets the name _conductor backlog prints, not a caller's" "backlog_conductor = ${conductor}" "${out}"
# A name with no hash would be another project's or none: outcomes stops on binary_run's line instead.
: > "${ROOT}/name-fails"
sw "${T}" "SWARMDEV_BIN=${BACKLOG_BIN}" -- outcomes
check "backlog count: with _conductor failing, outcomes exits 1 on binary_run's line and never runs" \
  "1||1" "${rc}|${out}|$(grep -cxF "swarm: binary: could not work out the backlog conductor's name for outcomes" <<< "${err}" || true)"
rm -f "${T}/bin/ported/outcomes" "${ROOT}/name-fails"
# swarm.sh _path-hash <dir>, read from the raw stdout file (a $(...) would drop a newline after the
# digits): cksum's hash and nothing after it, exit 0, and no events.tsv line, as it is read-only.
e="$(events)"
sw "${T}" -- _path-hash "${P}"
printf '%s' "${HASH}" > "${ROOT}/want-hash"
# raw: the stdout's bytes as od shows them when they are not the hash alone.
raw=same; cmp -s "${ROOT}/want-hash" "${ROOT}/out" || raw="$(od -An -c "${ROOT}/out" | tr -s ' \n' ' ')"
check "_path-hash: prints cksum's hash of the path and no newline, exits 0 and says nothing on stderr" "same|0|" "${raw}|${rc}|${err}"
check "_path-hash: logs no events.tsv line" "${e}" "$(events)"
rm -f "${STUBS}/cksum"

# The exec in place (binary_exec, EXEC_PORTED): with a marker, wait-pr and watch run a stand-in binary
# that writes its pid, then waits until INT, TERM or HUP ends it with 71, 72 or 73. Every other entry
# (load_settings' _settings-load) goes on to make test's binary. swarm.sh runs as the leader of a group of
# its own (in_new_group), so its pid is the group's id.
EXEC_BIN="${ROOT}/wrap/exec"; EXEC_PID="${ROOT}/exec.pid"
# shellcheck disable=SC2016 # the $ names are the stand-in script's own
printf '#!/bin/sh\ncase "$1" in wait-pr|watch) exec perl -e '"'"'$SIG{INT} = sub { exit 71 }; $SIG{TERM} = sub { exit 72 }; $SIG{HUP} = sub { exit 73 }; open(my $h, ">", "$ARGV[0].tmp") or exit 9; print $h "$$\\n"; close $h; rename "$ARGV[0].tmp", $ARGV[0]; select(undef, undef, undef, 0.1) for 1 .. 600; exit 9'"'"' "%s" ;; esac\nexec "%s" "$@"\n' \
  "${EXEC_PID}" "${REAL_BIN}" > "${EXEC_BIN}"; chmod +x "${EXEC_BIN}"
: > "${T}/bin/ported/wait-pr"; : > "${T}/bin/ported/watch"
# exec_start <command> — start swarm.sh <command> in the background as a group leader, and wait until the
# stand-in has written its pid. Sets epid (swarm.sh's pid and group) and spid (the stand-in's).
exec_start() {
  rm -f "${EXEC_PID}"
  (cd "${P}" || exit 1
   in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${EXEC_BIN}" \
     "${BASH}" "${T}/bin/swarm.sh" "$1" > "${ROOT}/out" 2> "${ROOT}/err") < /dev/null &
  epid=$!
  group_record "${epid}" "${ROOT}/groups"
  for _ in $(seq 1 100); do [[ ! -s "${EXEC_PID}" ]] || break; sleep 0.1; done
  spid="$(cat "${EXEC_PID}" 2>/dev/null || echo none)"
}
# exec_end — wait for swarm.sh and set rc; stop its group, whatever is left in it.
exec_end() {
  rc=0; wait "${epid}" || rc=$?
  stop_group "${epid}" "${ROOT}/groups" || true
}
for c in wait-pr watch; do
  exec_start "${c}"
  check "exec in place: ${c}'s stand-in runs in swarm.sh's own process" "${epid}" "${spid}"
  kill -TERM "${epid}" 2>/dev/null || true
  rc=0; wait "${epid}" || rc=$?
  left="$(pgrep -g "${epid}" | paste -sd ' ' - || true)"
  [[ "${spid}" == none ]] || ! kill -0 "${spid}" 2>/dev/null || left="${left} ${spid}"
  check "exec in place: a TERM to ${c}'s swarm.sh pid leaves no process of the run alive, and exits with the stand-in's 72" "72|" "${rc}|${left}"
  stop_group "${epid}" "${ROOT}/groups" || true
done
for target in pid group; do
  for sc in INT:71 TERM:72 HUP:73; do
    exec_start wait-pr
    if [[ "${target}" == pid ]]; then kill "-${sc%%:*}" "${epid}" 2>/dev/null || true
    else kill "-${sc%%:*}" -- "-${epid}" 2>/dev/null || true; fi
    exec_end
    check "exec in place: ${sc%%:*} to wait-pr's swarm.sh ${target} gives the stand-in's own exit code" "${sc#*:}" "${rc}"
  done
done
rm -f "${T}/bin/ported/watch"
# A frame die before the exec still runs wait-pr's EXIT trap: with no binary, it exits 2.
sw "${T}" "SWARMDEV_BIN=${ROOT}/none" -- wait-pr
check "exec in place: wait-pr with a missing SWARMDEV_BIN exits 2, not 1, on binary_find's line" \
  "2|swarm: binary: SWARMDEV_BIN names '${ROOT}/none', which is not a file" "${rc}|${err}"
rm -f "${T}/bin/ported/wait-pr"

# The exec'd run's name in ps: binary_exec gives the binary argv[0] swarm.sh, so ps reads
# `swarm.sh <command> [args]` as the readers that find a running swarm.sh command expect. A script
# stand-in loses argv[0] to the kernel's #! handling, so this one is a Go program: for wait, wait-pr and
# watch it writes its pid and waits for a TERM (exit 72); any other entry goes on to make test's binary.
# A copy of the tree whose EXEC_PORTED adds wait (as lw-switch will) runs all three with markers.
NAME_SRC="${ROOT}/standin/main.go"; NAME_BIN="${ROOT}/wrap/standin"; mkdir -p "${ROOT}/standin"
cat > "${NAME_SRC}" <<'EOF'
package main

import (
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

var real, pidFile string

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "wait" || os.Args[1] == "wait-pr" || os.Args[1] == "watch") {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM)
		if os.WriteFile(pidFile+".tmp", []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600) != nil || os.Rename(pidFile+".tmp", pidFile) != nil {
			os.Exit(9)
		}
		select {
		case <-sig:
			os.Exit(72)
		case <-time.After(60 * time.Second):
			os.Exit(9)
		}
	}
	if err := syscall.Exec(real, append([]string{real}, os.Args[1:]...), os.Environ()); err != nil {
		os.Exit(8)
	}
}
EOF
# A stand-in that does not build, or a copy whose EXEC_PORTED lacks wait, turns the cases below red.
(cd "${ROOT}/standin" || exit 1 && go build -ldflags "-X main.real=${REAL_BIN} -X main.pidFile=${EXEC_PID}" -o "${NAME_BIN}" main.go) \
  || echo "exec name: the Go stand-in did not build"
T3="${ROOT}/tree-wait"; cp -R "${T}" "${T3}"
perl -pi -e 's/^EXEC_PORTED="/EXEC_PORTED="wait /' "${T3}/bin/swarm.sh"
: > "${T3}/bin/ported/wait"; : > "${T3}/bin/ported/wait-pr"; : > "${T3}/bin/ported/watch"
# name_start <command> <arg> — exec_start's form for the copy and the Go stand-in. Sets epid and spid.
name_start() {
  rm -f "${EXEC_PID}"
  (cd "${P}" || exit 1
   in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${NAME_BIN}" \
     "${BASH}" "${T3}/bin/swarm.sh" "$1" "$2" > "${ROOT}/out" 2> "${ROOT}/err") < /dev/null &
  epid=$!
  group_record "${epid}" "${ROOT}/groups"
  for _ in $(seq 1 100); do [[ ! -s "${EXEC_PID}" ]] || break; sleep 0.1; done
  spid="$(cat "${EXEC_PID}" 2>/dev/null || echo none)"
}
for c in wait wait-pr watch; do
  name_start "${c}" exec-agent
  check "exec name: ${c}'s Go stand-in runs in swarm.sh's own process" "${epid}" "${spid}"
  check "exec name: ps shows the exec'd ${c} as swarm.sh ${c} and its argument" "swarm.sh ${c} exec-agent" \
    "$(ps -p "${epid}" -ww -o command= 2>/dev/null | sed 's/ *$//' || true)"
  if [[ "${c}" == wait ]]; then
    # resend_busy's entry, over the poll's ps list (poll_ps' columns), with wait among its asks: the exec'd
    # swarm.sh wait names exec-agent, and no other agent.
    ps -A -ww -o command= > "${ROOT}/stdin" 2>/dev/null || true
    sw "${T}" -- _resend-busy wait exec-agent
    check "exec name: _resend-busy finds the exec'd swarm.sh wait exec-agent" "0|" "${rc}|${err}"
    sw "${T}" -- _resend-busy wait other-agent
    check "exec name: _resend-busy finds no swarm.sh wait for other-agent" "1|" "${rc}|${err}"
    : > "${ROOT}/stdin"
  fi
  kill -TERM "${epid}" 2>/dev/null || true
  exec_end
  check "exec name: a TERM to ${c}'s swarm.sh gives the Go stand-in's 72" 72 "${rc}"
done
# The binary started as swarm.sh still finds itself for its detached form: _report-read runs its reads in
# a copy of the binary (bridge.go's bridgeDetached), which must start from the binary's own file, not
# argv[0], as no swarm.sh is on this PATH. The read's gh is a stub that prints a repo.
GH2="${ROOT}/gh2"; mkdir -p "${GH2}" "${ROOT}/rr"
printf '#!/bin/sh\necho o/r1\n' > "${GH2}/gh"; chmod +x "${GH2}/gh"
rc=0
# shellcheck disable=SC2016 # the $0 and $@ are bash -c's own
out="$(cd "${ROOT}" || exit 1 && PATH="${GH2}:/usr/bin:/bin" "${BASH}" -c 'exec -a swarm.sh "$0" "$@"' \
  "${REAL_BIN}" _report-read "${ROOT}/rr" 20 -- gh repo view https://github.com/o/r1 2> "${ROOT}/err")" || rc=$?
check "exec name: a binary run as swarm.sh starts its detached _report-read copy and prints its read" \
  "0|o/r1|" "${rc}|${out}|$(cat "${ROOT}/err")"

# The wait --lead route (wait_lead_form): with a stand-in marker bin/ported/wait and a binary that logs
# each argv and exits 9 for wait (any other entry goes on to make test's binary), dispatch still runs
# wait --lead's bash, after lead_rename and ahead of the ported line, in swarm.sh's own process. A herdr
# stub that logs each call stands in for herdr.
LW_BIN="${ROOT}/wrap/lead-wait"; LW_LOG="${LOGS}/lead-wait"; : > "${LW_LOG}"
# shellcheck disable=SC2016 # the $ names are the stand-in script's own
printf '#!/bin/sh\necho "$*" >> "%s"\n[ "$1" != wait ] || exit 9\nexec "%s" "$@"\n' "${LW_LOG}" "${REAL_BIN}" > "${LW_BIN}"
chmod +x "${LW_BIN}"
printf '#!/bin/sh\necho "$*" >> "%s/herdr"\nexit 1\n' "${LOGS}" > "${STUBS}/herdr"; chmod +x "${STUBS}/herdr"
: > "${T}/bin/ported/wait"
# stub_waits — the stand-in's wait runs, one argv a line, joined by |.
stub_waits() { grep -e '^wait$' -e '^wait ' "${LW_LOG}" | paste -sd '|' - || true; }
LW=(SWARM_LEAD_DRIVE=off SWARM_LEAD_POLL=1)
LW_OUT="${ROOT}/lw.out"; LW_ERR="${ROOT}/lw.err"
# A wait --lead that polls every second runs as a group leader; its pid holds .swarm/lead/pid once it took the lock.
(cd "${P}" || exit 1
 in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${LW_BIN}" "${LW[@]}" \
   "${BASH}" "${T}/bin/swarm.sh" wait --lead 20000 > "${LW_OUT}" 2> "${LW_ERR}") < /dev/null &
lpid=$!
group_record "${lpid}" "${ROOT}/groups"
for _ in $(seq 1 100); do [[ "$(cat "${P}/.swarm/lead/pid" 2>/dev/null || true)" != "${lpid}" ]] || break; sleep 0.1; done
check "wait --lead route: under a wait marker, swarm.sh's own pid holds the lead's pid file" "${lpid}" \
  "$(cat "${P}/.swarm/lead/pid" 2>/dev/null || echo none)"
check "wait --lead route: its process's command line is swarm.sh wait --lead" "${BASH} ${T}/bin/swarm.sh wait --lead 20000" \
  "$(ps -p "${lpid}" -ww -o command= 2>/dev/null | sed 's/ *$//' || true)"
# A new run takes over: the earlier one gets lead_lock's USR1 and ends on its replaced: line, 143.
sw "${T}" "SWARMDEV_BIN=${LW_BIN}" "${LW[@]}" -- wait --lead 0
check "wait --lead route: a new wait --lead says it stops the earlier run, and ends its single read with 1" \
  "1||swarm: wait --lead: stopping the earlier run (pid ${lpid}); this one watches now" "${rc}|${out}|${err}"
rc=0; wait "${lpid}" || rc=$?
stop_group "${lpid}" "${ROOT}/groups" || true
check "wait --lead route: the earlier run is replaced: one replaced: line, exit 143" \
  "143|replaced: a newer wait --lead watches now" "${rc}|$(cat "${LW_OUT}")"
check "wait --lead route: neither wait --lead ran the binary's wait" "" "$(stub_waits)"
# The same, with the earlier run inside `lead_bases > /dev/null` when the USR1 lands: bash runs the trap with that
# redirect still on fd 1, so its replaced: line must go to the run's real stdout (lead_say), not /dev/null.
# The stand-in's _lead-bases holds the call for 2 s, under lead_lock's 5 s wait for the earlier run to stop.
LB_BIN="${ROOT}/wrap/lead-bases-slow"; LB_MARK="${ROOT}/lead-bases-started"; rm -f "${LB_MARK}"
# shellcheck disable=SC2016 # the $ names are the stand-in script's own
printf '#!/bin/sh\nif [ "$1" = _lead-bases ]; then : > "%s"; sleep 2; fi\nexec "%s" "$@"\n' "${LB_MARK}" "${REAL_BIN}" > "${LB_BIN}"
chmod +x "${LB_BIN}"
LB_OUT="${ROOT}/lb.out"; LB_ERR="${ROOT}/lb.err"
(cd "${P}" || exit 1
 in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${LB_BIN}" "${LW[@]}" \
   "${BASH}" "${T}/bin/swarm.sh" wait --lead 20000 > "${LB_OUT}" 2> "${LB_ERR}") < /dev/null &
lbpid=$!
group_record "${lbpid}" "${ROOT}/groups"
for _ in $(seq 1 100); do [[ ! -e "${LB_MARK}" ]] || break; sleep 0.1; done
check "wait --lead route: the earlier run is inside lead_bases before the newer one starts" yes \
  "$([[ -e "${LB_MARK}" ]] && echo yes || echo no)"
sw "${T}" "SWARMDEV_BIN=${LW_BIN}" "${LW[@]}" -- wait --lead 0
rc=0; wait "${lbpid}" || rc=$?
stop_group "${lbpid}" "${ROOT}/groups" || true
check "wait --lead route: an earlier run replaced inside lead_bases > /dev/null still prints its replaced: line, exit 143" \
  "143|replaced: a newer wait --lead watches now" "${rc}|$(cat "${LB_OUT}")"
# --past with --lead: the bash refusal and its wait-failed: line, exit 1, as before the marker.
sw "${T}" "SWARMDEV_BIN=${LW_BIN}" -- wait --past aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa s --lead
check "wait --lead route: --past <sha> s --lead prints its refusal and the wait-failed: line, exit 1" \
  "1|wait-failed: exit 1, exit: swarm.sh wait --lead|swarm: wait [--stall] --past <sha> <slug> waits on a builder; it takes no --lead" \
  "${rc}|${out}|${err}"
check "wait --lead route: --past <sha> s --lead never ran the binary's wait" "" "$(stub_waits)"
# Without --lead, the marker runs the binary's wait, once.
sw "${T}" "SWARMDEV_BIN=${LW_BIN}" -- wait s 1000
check "wait --lead route: wait s 1000 runs the binary's wait once, which exits 9" "9|wait s 1000" "${rc}|$(stub_waits)"
# From the lead's workspace, lead_rename runs before the lead form: herdr is called to label it, ahead of
# wait --lead's refusal of its timeout, which polls nothing.
: > "${LOGS}/herdr"
sw "${T}" "SWARMDEV_BIN=${LW_BIN}" "${herdr_env[@]}" -- wait --lead bad
check "wait --lead route: from the lead's workspace, wait --lead labels it before its lead form refuses the timeout" \
  "1|wait-failed: exit 1, exit: swarm.sh wait --lead|yes" "${rc}|${out}|$([[ -s "${LOGS}/herdr" ]] && echo yes || echo no)"
rm -f "${T}/bin/ported/wait" "${STUBS}/herdr"

# Every run above had only the stubs for gh and go.
for s in gh go; do
  check "no run called ${s}" "" "$(cat "${LOGS}/${s}" 2>/dev/null || true)"
done
# A positive control: the stubs log a call made through the PATH the runs had.
for s in gh go; do
  PATH="${STUBS}:${PATH}" "${s}" control >/dev/null 2>&1 || true
  check "the ${s} stub logs a call" control "$(cat "${LOGS}/${s}" 2>/dev/null || true)"
done

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
