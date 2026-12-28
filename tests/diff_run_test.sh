#!/usr/bin/env bash
# diff_run_test.sh — tests/diff_run.sh, the differential run, on two copies of this tree at different
# paths. (1) A fixed set of fixtures builds, and the copies compare clean on it, next's and status's
# run-times.tsv rows included, and resend_backlog compares clean while a swarm.sh conduct --backlog runs.
# The set is usage, next and status, and the first fx_ function each tests/diff_fixtures_<area>.sh file
# defines. The diff-run job (.github/workflows/diff-run.yml) runs every fixture, base against head, on
# each PR, so this test does not run them all again. That set runs in PARTS parts, as one file running it
# took over 20 minutes on a loaded machine: this file is part 1, which runs usage, next and status and all
# of (2) to (10), and tests/diff_run_part<k>_test.sh, which sets TEST_PART and sources this one, is part k,
# which runs its share of the first fixtures alone. With TEST_PART_LIST set, a part prints its fixtures and
# runs none: tests/test_shard_test.sh checks so that the parts run each one once. scripts/select_tests.py
# picks the parts wherever it picks this file. To add a part, raise PARTS and add its file. (2) With copy b changed, the run exits 1 naming the fixture and stream
# for one byte of stdout, a stdout line moved to stderr, a changed exit code, an extra file, one byte of
# a file both write, a written file deleted, a built file deleted, a run-times.tsv row's command
# column, that row missing, an extra gh call and an extra herdr call. (3) A time stamp is masked, but a
# one-byte change on its line is red; so is .swarm/lead/stuck's idle:<epoch>, a changed word beside it or another
# fixed, earlier epoch being red. (4) An unanswered gh call fails with the shim's own line while a
# real gh sits on PATH, the caller's or a fixture's own, and a stub's answer reaches the command.
# (5) A gh call a backgrounded child makes after the command exits is compared, in its step, and a process alive
# past --bound is red by its argv, and with FX_STEPS=one two processes' calls are one stream.
# (6) A copy's swarm.sh that forks past --max-procs is killed and
# named, and none of its processes is left; a stub's own gh call is refused, so none loops back
# through the shim; a command past --timeout is killed and named; and a tree with no plugin.json
# still compares.
# And two calls whose arguments split differently log different lines, a file the command writes
# after a build that wrote none is compared by its content, a line of a file that looks like a header
# masks nothing nor passes for another file, nor moves where one ends, a symbolic link is compared by
# its target, a run-times.tsv row keeps a missing newline, a tree path with a space is replaced in a
# logged call, the run's own paths in a written file compare clean, masked names set no order, and a
# backlog conductor's path hash is masked when it is a root project's, while a changed project name beside
# it, and a hash no root project has, are red; the tree's own version is masked wherever it stands,
# while a changed word beside it is red; and the run's own day is masked as <today>, a fixed day not.
# (7) SHARD=i/N splits the fixtures round-robin: the shards together run each once.
# (8) fx_test_running_lead compares clean when b's fixture starts a second or more after a's, and a PR
# opened time one second off in b's code is still red.
# (9) A fixture's build gets <root>/claude-config as CLAUDE_CONFIG_DIR, the caller's HOME and none of the
# caller's SWARM_GH_CACHE or CLAUDE_PROJECTS_DIR, on both trees.
# (10) A git-checkout tree's binary is built before its first fixture; a build that fails stops the run.
# shellcheck disable=SC2016 # the mutations are swarm.sh code, expanded when that copy runs it
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PARTS=12
PART="${TEST_PART:-1}"
[[ ${PART} -ge 1 && ${PART} -le ${PARTS} ]] || { echo "TEST_PART=${PART} is not 1 to ${PARTS}" >&2; exit 1; }
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
# A diff_run.sh still running gets a TERM and is waited on first: its own EXIT trap kills the fixture
# commands' groups, which stop_test_group, holding only this test's group, never reaches.
DR_PID=""
trap '[[ -z "${DR_PID}" ]] || { kill -TERM "${DR_PID}" 2>/dev/null; wait "${DR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/out"; fails=$((fails + 1)); }

# The set (1) compares clean: usage, next and status, then the first fx_ function each
# tests/diff_fixtures_<area>.sh file defines at the start of a line, in the files' sorted order; a file
# that defines none adds none. So one fixture of each file builds and runs in the copies below, which hold
# few of the other test files. Part 1 runs the first three, and parts 2 to PARTS deal the rest out.
clean_fx=() picked=0
[[ ${PART} -ne 1 ]] || clean_fx=(usage next status)
for f in "${REPO}"/tests/diff_fixtures_*.sh; do
  first="$(awk 'match($0, /^fx_[A-Za-z0-9_]+ *\(\)/) { s = substr($0, 4, RLENGTH - 3); sub(/[ (].*/, "", s); print s; exit }' "${f}")"
  [[ -n "${first}" ]] || continue
  picked=$((picked + 1))
  [[ " usage next status " != *" ${first} "* ]] || continue
  ((picked % (PARTS - 1) != PART - 2)) || clean_fx+=("${first}")
done
[[ -z "${TEST_PART_LIST:-}" ]] || { printf '%s\n' "${clean_fx[@]}"; exit 0; }

# Two copies at paths of different lengths, of what the fixtures run: bin/, hooks/, templates/, the
# plugin manifest and the harness with its fixtures. A copy of the whole tree takes a minute on a Mac
# that scans each new file.
# Each copy also gets tests/merge_fixture.sh, whose project and stubs the merge fixtures build on.
# The screen fixtures read tests/claude_stub.sh and the pane screens in tests/fixtures/panes.
# bin/lib/agents.sh reads internal/agentenv/lists.txt when it is sourced, so each copy has it too.
A="${ROOT}/a" B="${ROOT}/copies/b"
for t in "${A}" "${B}"; do
  mkdir -p "${t}/tests"
  (cd "${REPO}" && tar -cf - bin hooks templates .claude-plugin internal/agentenv/lists.txt tests/diff_run.sh tests/swarm_commands.sh tests/diff_fixtures_*.sh tests/claude_stub.sh tests/fixtures/panes) | tar -C "${t}" -xf -
  cp "${REPO}/tests/merge_fixture.sh" "${t}/tests/"
  # The next-step fixtures build on tests/next_fixture.sh, and their auth fixture reads the login transcript.
  cp "${REPO}/tests/next_fixture.sh" "${t}/tests/"
  # The upgrade fixtures build on tests/upgrade_fixture.sh's scene and stubs.
  cp "${REPO}/tests/upgrade_fixture.sh" "${t}/tests/"
  mkdir -p "${t}/tests/fixtures"; cp "${REPO}/tests/fixtures/login-expired.jsonl" "${t}/tests/fixtures/"
done

# run <rc> [diff_run args...] — run a's diff_run.sh, its output in ${ROOT}/out, and check its exit.
run() {
  local want="$1" rc=0; shift
  bash "${A}/tests/diff_run.sh" "$@" > "${ROOT}/out" 2>&1 &
  DR_PID=$!; wait "${DR_PID}" || rc=$?; DR_PID=""
  [[ ${rc} == "${want}" ]] || { echo "exit ${rc}, not ${want}"; return 1; }
}
# diffs — the DIFF lines of the last run, one per line, sorted.
diffs() { sed -n 's/^DIFF //p' "${ROOT}/out" | LC_ALL=C sort | tr '\n' ';'; }

# mutate <tree> <file> <old> <new> — replace the text <old> in <tree>/<file> with <new>, after a copy
# to <file>.orig that restore puts back. An <old> the file lacks fails the test: the file is not what
# this test thinks.
mutated=()
mutate() {
  grep -qF -- "$3" "$1/$2" || { echo "FAIL mutate: no '$3' in $2"; exit 1; }
  [[ -e "$1/$2.orig" ]] || { cp "$1/$2" "$1/$2.orig"; mutated+=("$1/$2"); }
  DR_OLD="$3" DR_NEW="$4" perl -pi -e 's/\Q$ENV{DR_OLD}\E/$ENV{DR_NEW}/' "$1/$2"
}
restore() { local f; for f in ${mutated[@]+"${mutated[@]}"}; do mv "${f}.orig" "${f}"; done; mutated=(); }

# expect <name> <fixture> <DIFF streams, ;-separated and sorted> — b as mutated is red on exactly
# those streams of <fixture>; then b is restored.
expect() {
  local got
  if ! run 1 "${A}" "${B}" "$2" > "${ROOT}/why"; then bad "$1" "$(cat "${ROOT}/why")"
  elif got="$(diffs)" && [[ "${got}" != "$3" ]]; then bad "$1" "DIFF lines '${got}', not '$3'"
  else ok "$1"; fi
  restore
}

# (1) Clean, on this part's fixtures, with the rows next and status log compared as masked.
if [[ ${picked} -gt 0 ]]; then ok "a first fixture picked from ${picked} fixture files"; else bad "a first fixture picked from each fixture file" "none picked from ${REPO}/tests"; fi
KEEP="${ROOT}/keep"
if run 0 --keep "${KEEP}" "${A}" "${B}" "${clean_fx[@]}" > "${ROOT}/why"; then ok "two copies compare clean"; else bad "two copies compare clean" "$(cat "${ROOT}/why")"; fi
missed=""
for fx in "${clean_fx[@]}"; do grep -qxF "same ${fx}" "${ROOT}/out" || missed+=" ${fx}"; done
if [[ -z "${missed}" ]]; then ok "each of the set's ${#clean_fx[@]} fixtures ran"; else bad "each of the set's ${#clean_fx[@]} fixtures ran" "no 'same' line for:${missed}"; fi
if [[ ${PART} -ne 1 ]]; then   # the rest is part 1's
  [[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
  echo "all passed"; exit 0
fi
for fx in usage next status; do
  if grep -qxF "same ${fx}" "${ROOT}/out"; then ok "${fx} ran"; else bad "${fx} ran" "no 'same ${fx}' line"; fi
done
for fx in next status; do
  row="$(printf '<time>\t%s\t<seconds>\t<load>' "${fx}")"
  for side in a b; do
    if grep -qxF -- "${row}" "${KEEP}/${fx}/${side}/files"; then ok "${fx}'s run-times row compared (${side})"
    else bad "${fx}'s run-times row compared (${side})" "no row in: $(cat "${KEEP}/${fx}/${side}/files")"; fi
  done
done
rm -rf "${KEEP}"
# A decoy whose command line reads <dir>/swarm.sh conduct --backlog, as another test's conduct --backlog
# does: resend_backlog's stub ps hides it, so the pass still reaches the backlog conductor in both trees.
sh -c 'while :; do sleep 1; done' decoy "${ROOT}/decoy/swarm.sh" conduct --backlog &
DECOY=$!
if run 0 "${A}" "${B}" resend_backlog > "${ROOT}/why"; then ok "resend_backlog compares clean while a swarm.sh conduct --backlog runs"
else bad "resend_backlog compares clean while a swarm.sh conduct --backlog runs" "$(cat "${ROOT}/why")"; fi
kill "${DECOY}" 2>/dev/null || true; wait "${DECOY}" 2>/dev/null || true

# (2) One change to b at a time.
# Each change is to status's line in dispatch, which runs the binary in a subshell here, so the change comes
# after it. The binary writes the run-times row, so a change to that row edits the log after the run
# (rows <sed script>).
STATUS_ARM='      status) binary_exec status "${1:-}" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" ;;'
arm() { printf '      status) ( binary_exec status "${1:-}" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" ) || exit $?; %s; exit ;;' "$1"; }
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'printf x')"
expect "one byte of stdout" status "status stdout;"
mutate "${A}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo moved')"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo moved >&2')"
expect "a stdout line moved to stderr" status "status stderr;status stdout;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'exit 3')"
expect "a changed exit code" status "status exit;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm ': > "${PROJECT_DIR}/.swarm/extra"')"
expect "one extra file" status "status files;"
rows() { arm "f=\"\${PROJECT_DIR}/.swarm/run-times.tsv\"; sed '$1' \"\${f}\" > \"\${f}.new\"; mv \"\${f}.new\" \"\${f}\""; }
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(rows 's/\./,/')"
expect "one byte of a file both write (run-times.tsv's seconds, past their mask's shape)" status "status files;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'rm -f "${PROJECT_DIR}/.swarm/run-times.tsv"')"
expect "a written file deleted" status "status files;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'rm -f "${CONFIG_FILE}"')"
expect "a built file deleted" status "status files;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(rows 's/status/statuz/')"
expect "a run-times.tsv row's command column changed" status "status files;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(rows d)"
expect "a run-times.tsv row missing" status "status files;"
# The call is bash's own, so it writes no .swarm/gh-calls.tsv line: only what the binary starts gets the gh shim.
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'gh api extra > /dev/null 2>&1 || true')"
expect "one extra gh call" status "status calls:fg;"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm '"${HERDR_BIN_PATH}" agent list > /dev/null 2>&1 || true')"
expect "one extra herdr call" status "status calls:fg;"

# (3) Two different time stamps on one stderr line compare clean; one byte more on that line is red.
mutate "${A}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo "at 2026-01-01T00:00:00Z: x" >&2')"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo "at 2027-12-31T23:59:59Z: x" >&2')"
if run 0 "${A}" "${B}" status > "${ROOT}/why"; then ok "a time stamp is masked"; else bad "a time stamp is masked" "$(cat "${ROOT}/why")"; fi
restore
mutate "${A}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo "at 2026-01-01T00:00:00Z: x" >&2')"
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm 'echo "at 2027-12-31T23:59:59Z: y" >&2')"
expect "a one-byte change on a masked time stamp's line" status "status stderr;"

# Fixtures of this test's own, in a's checkout: diff_run.sh loads them by its glob.
cat > "${A}/tests/diff_fixtures_probe.sh" <<'FX'
# shellcheck shell=bash disable=SC2034
fx_probe_gh() { FX_CMD=(gh api user); }
fx_probe_stub() { printf '#!/bin/sh\necho "answered: $*"\n' > "${ROOT}/gh-stub"; chmod +x "${ROOT}/gh-stub"; FX_GH="${ROOT}/gh-stub"; FX_CMD=(gh api user); }
fx_probe_late() { FX_CMD=(bash "${TREE}/late.sh"); }
fx_probe_one() { FX_STEPS=one; FX_CMD=(bash "${TREE}/late.sh"); }
fx_probe_args() { FX_CMD=(bash "${TREE}/args.sh"); }
fx_probe_write() { FX_CMD=(bash "${TREE}/write.sh"); }
fx_probe_path() { FX_CMD=(bash "${TREE}/path.sh"); }
fx_probe_env() { FX_CMD=(sh -c 'echo "${PATH} ${GH_CONFIG_DIR} ${HERDR_BIN_PATH}" > env.txt'); }
fx_probe_reenter() { printf '#!/bin/sh\ngh api again\n' > "${ROOT}/gh-stub"; chmod +x "${ROOT}/gh-stub"; FX_GH="${ROOT}/gh-stub"; FX_CMD=(gh api user); }
fx_probe_slow() { FX_CMD=(sleep 20); }
FX
# A fixture whose own PATH puts the real gh first.
printf 'fx_probe_envpath() { FX_ENV=("PATH=%s:/usr/bin:/bin"); FX_CMD=(gh api user); }\n' "${ROOT}/real" >> "${A}/tests/diff_fixtures_probe.sh"

# (4) A real gh first on the caller's PATH, which the shim never runs.
mkdir -p "${ROOT}/real"
printf '#!/bin/sh\necho "the real gh ran"\n: > "%s/real/ran"\n' "${ROOT}" > "${ROOT}/real/gh"; chmod +x "${ROOT}/real/gh"
K="${ROOT}/keep"
if PATH="${ROOT}/real:${PATH}" run 0 --keep "${K}" "${A}" "${B}" probe_gh probe_stub probe_envpath > "${ROOT}/why"; then
  if [[ "$(cat "${K}/probe_gh/a/exit")" != 0 ]] && grep -qF 'diff_run: no stub answers this gh call, so it fails; a real gh is never run: gh api user' "${K}/probe_gh/a/stderr" \
    && [[ ! -s "${K}/probe_gh/a/stdout" && ! -e "${ROOT}/real/ran" ]]; then ok "an unanswered gh call fails with the shim's line"
  else bad "an unanswered gh call fails with the shim's line" "exit $(cat "${K}/probe_gh/a/exit"), stderr: $(cat "${K}/probe_gh/a/stderr"), stdout: $(cat "${K}/probe_gh/a/stdout")"; fi
  if [[ "$(cat "${K}/probe_gh/a/calls:fg")" == "gh api user" ]]; then ok "the unanswered call is logged"; else bad "the unanswered call is logged" "calls: $(cat "${K}/probe_gh/a/calls:fg")"; fi
  if grep -qF 'diff_run: no stub answers this gh call' "${K}/probe_envpath/a/stderr" && [[ ! -s "${K}/probe_envpath/a/stdout" && ! -e "${ROOT}/real/ran" ]]; then
    ok "a fixture's own PATH goes behind the shims"
  else bad "a fixture's own PATH goes behind the shims" "stderr: $(cat "${K}/probe_envpath/a/stderr"), stdout: $(cat "${K}/probe_envpath/a/stdout")"; fi
  if [[ "$(cat "${K}/probe_stub/a/stdout")" == "answered: api user" ]]; then ok "a stub answers the shim's call"; else bad "a stub answers the shim's call" "stdout: $(cat "${K}/probe_stub/a/stdout")"; fi
else bad "an unanswered gh call fails with the shim's line" "$(cat "${ROOT}/why")"; fi
rm -rf "${K}"

# (5) A child the command leaves running calls gh a second after the command exits.
late() { printf '(sleep 1; gh api %s > /dev/null 2>&1) &\n%s\nexit 0\n' "$2" "${3-}" > "$1/late.sh"; }
late "${A}" late-a; late "${B}" late-b
# Its step is labelled by its argv and first call, so each side's step is one the other lacks.
if run 1 "${A}" "${B}" probe_late > "${ROOT}/why" \
  && [[ "$(diffs)" == "probe_late calls:[bash <tree>/late.sh] gh api late-a;probe_late calls:[bash <tree>/late.sh] gh api late-b;" ]] \
  && grep -qxF '+gh api late-b' "${ROOT}/out"; then ok "a backgrounded child's late gh call is compared, in its step"
else bad "a backgrounded child's late gh call is compared, in its step" "$(cat "${ROOT}/why")"; fi
late "${A}" late-a "sleep 37.25 & echo \$! > ${A}/stuck.pid"; late "${B}" late-a "sleep 37.25 & echo \$! > ${B}/stuck.pid"
if run 1 --bound 2 "${A}" "${B}" probe_late > "${ROOT}/why" && grep -qE '^STUCK probe_late \(a\): still running 2s after the command exited: sleep 37.25$' "${ROOT}/out" \
  && grep -qE '^STUCK probe_late \(b\): ' "${ROOT}/out"; then ok "a process past the bound is red by its argv"
else bad "a process past the bound is red by its argv" "$(cat "${ROOT}/why")"; fi
# This run's own sleeps, by the pids late.sh wrote, so another run's never counts.
for t in "${A}" "${B}"; do
  if [[ -s "${t}/stuck.pid" ]] && ! ps -p "$(cat "${t}/stuck.pid")" > /dev/null; then ok "the stuck process was killed (${t##*/})"
  else echo "FAIL the stuck process was killed (${t##*/}): pid $(cat "${t}/stuck.pid" 2>/dev/null) still runs, or none was written"; fails=$((fails + 1)); fi
done

# With FX_STEPS=one, a's subshell and b's bash -c, two steps of their own labels, make the same calls in one
# stream; a call more on b's side is red on that stream.
late "${A}" one; printf 'bash -c "sleep 1; gh api one" > /dev/null 2>&1 &\nexit 0\n' > "${B}/late.sh"
if run 0 "${A}" "${B}" probe_one > "${ROOT}/why"; then ok "FX_STEPS=one compares background calls whatever process made them"
else bad "FX_STEPS=one compares background calls whatever process made them" "$(cat "${ROOT}/why")"; fi
printf 'bash -c "sleep 1; gh api one; gh api two" > /dev/null 2>&1 &\nexit 0\n' > "${B}/late.sh"
expect "a call more in FX_STEPS=one's stream" probe_one "probe_one calls:[background calls (FX_STEPS=one)] gh api one;"

# Two calls whose arguments differ only in where one splits log two different lines.
printf 'gh api x -f "title=a b"\n' > "${A}/args.sh"; printf 'gh api x -f title=a b\n' > "${B}/args.sh"
expect "argument boundaries in a logged call" probe_args "probe_args calls:fg;"
# A build that leaves no file, then a command that writes one: its content is compared.
printf 'printf abc > result\n' > "${A}/write.sh"; printf 'printf abd > result\n' > "${B}/write.sh"
expect "a file written after a build that wrote none" probe_write "probe_write files;"
# A line of a file that looks like a run-times.tsv header does not mask the lines after it.
printf 'printf "==> /r/.swarm/run-times.tsv <==\\nt\\tnext\\t1.234\\t0.1\\n" > result\n' > "${A}/write.sh"
printf 'printf "==> /r/.swarm/run-times.tsv <==\\nt\\tnext\\t9.234\\t0.1\\n" > result\n' > "${B}/write.sh"
expect "a file's content cannot pass for a header" probe_write "probe_write files;"
# One file whose content holds a second file's header, against those two files.
printf 'printf "a\\n\\n==> %%s/y <==\\nb\\n" "$(pwd -P)" > x\n' > "${A}/write.sh"; printf 'printf "a\\n" > x; printf "b\\n" > y\n' > "${B}/write.sh"
expect "a file's content cannot pass for another file" probe_write "probe_write files;"
# The same two files on both sides, with a line of y's header moved from x's content into y's.
printf 'printf "a\\n==> %%s/y <==\\nb" "$(pwd -P)" > x; printf c > y\n' > "${A}/write.sh"
printf 'printf a > x; printf "b\\n==> %%s/y <==\\nc" "$(pwd -P)" > y\n' > "${B}/write.sh"
expect "where one file's content ends" probe_write "probe_write files;"
printf 'ln -s t1 link\n' > "${A}/write.sh"; printf 'ln -s t2 link\n' > "${B}/write.sh"
expect "a symbolic link's target" probe_write "probe_write files;"
printf 'mkdir .swarm; printf "2026-01-01T00:00:00Z\\tnext\\t1.234\\t0.5\\n" > .swarm/run-times.tsv\n' > "${A}/write.sh"
printf 'mkdir .swarm; printf "2026-01-01T00:00:00Z\\tnext\\t1.234\\t0.5" > .swarm/run-times.tsv\n' > "${B}/write.sh"
expect "a run-times.tsv row's missing newline" probe_write "probe_write files;"
# The stuck record, its key's epoch a second apart between the trees: the same, but a changed word beside it is
# red, and so are two different epochs from before the run. stuck <tree> <epoch, as sh> <kind> writes the record.
stuck() { printf 'mkdir -p .swarm/lead; printf "x\\tw:b\\tidle:%%s\\t%s\\t1\\n" "%s" > .swarm/lead/stuck\n' "$3" "$2" > "$1/write.sh"; }
stuck "${A}" '$(date +%s)' -; stuck "${B}" '$(($(date +%s) + 1))' -
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "the stuck record's idle:<epoch> is masked"; else bad "the stuck record's idle:<epoch> is masked" "$(cat "${ROOT}/why")"; fi
stuck "${B}" '$(($(date +%s) + 1))' prompt
expect "a changed word beside the stuck record's masked epoch" probe_write "probe_write files;"
stuck "${A}" 1790000000 -; stuck "${B}" 1790000001 -
expect "the stuck record's epoch from before the run" probe_write "probe_write files;"
# .swarm/lead/events-at: its offset is the size of the tree's plugin.json here, so a version a character longer
# moves it by one byte, as v0.48.10 did. The offset is masked; its second field, the inode, is not.
# shellcheck disable=SC2016 # write.sh's own shell expands $0
EA='mkdir -p .swarm/lead; printf "%s %s\\n" "$(wc -c < "$(dirname "$0")/.claude-plugin/plugin.json" | tr -d " ")" INODE > .swarm/lead/events-at'
printf '%s\n' "${EA//INODE/42}" > "${A}/write.sh"; printf '%s\n' "${EA//INODE/42}" > "${B}/write.sh"
EV="$(sed -nE 's/^[[:space:]]*"version": "([^"]+)".*/\1/p' "${B}/.claude-plugin/plugin.json" | head -1)"
[[ -n "${EV}" ]] || { echo "FAIL events-at: no version in ${B}/.claude-plugin/plugin.json"; exit 1; }
mutate "${B}" .claude-plugin/plugin.json "\"version\": \"${EV}\"" "\"version\": \"${EV}0\""
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "events-at's offset is masked when the plugin versions differ in length"
else bad "events-at's offset is masked when the plugin versions differ in length" "$(cat "${ROOT}/why")"; fi
restore
printf '%s\n' "${EA//INODE/43}" > "${B}/write.sh"
expect "events-at's inode is not masked" probe_write "probe_write files;"
# Two temp files whose names a mask makes the same, their suffixes in the other order on b's side.
printf 'printf x > tmp/tmp.AAAAAA; printf y > tmp/tmp.ZZZZZZ\n' > "${A}/write.sh"; printf 'printf y > tmp/tmp.AAAAAA; printf x > tmp/tmp.ZZZZZZ\n' > "${B}/write.sh"
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "masked names set no order"; else bad "masked names set no order" "$(cat "${ROOT}/why")"; fi
# A backlog conductor's name whose hash is its project's under the fixture root, which differs on each run: the
# same; but a changed project name beside it is red, and so is a name of a fixed path's hash, which is no root
# project's. backlog_name <tree> <name> writes the probe: it makes project proj, then writes <name>-<proj's hash>.
backlog_name() {
  { echo 'mkdir -p proj/.claude/swarm && : > proj/.claude/swarm/config && d="$(cd proj && pwd -P)"'
    printf 'printf "%%s-%%06x\\n" %s "$(($(printf %%s "${d}" | cksum | cut -d" " -f1) %% 16777216))" > result\n' "$2"; } > "$1/write.sh"
}
backlog_name "${A}" conduct-backlog-proj; backlog_name "${B}" conduct-backlog-proj
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "a backlog conductor's path hash is masked"; else bad "a backlog conductor's path hash is masked" "$(cat "${ROOT}/why")"; fi
backlog_name "${B}" conduct-backlog-prof
expect "a changed project name beside a backlog conductor's masked path hash" probe_write "probe_write files;"
printf 'printf "conduct-backlog-app-2640d6\\n" > result\n' > "${A}/write.sh"; printf 'printf "conduct-backlog-app-2640d7\\n" > result\n' > "${B}/write.sh"
expect "a backlog conductor name of a hash no root project has" probe_write "probe_write files;"
# The day the run started, as a's command dates a file by it: masked, so it reads as b's <today>; a fixed day is not.
printf 'printf "handover-e-%%s-2.md\\n" "$(date +%%F)" > result\n' > "${A}/write.sh"; printf 'printf "handover-e-<today>-2.md\\n" > result\n' > "${B}/write.sh"
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "the run's own day is masked as <today>"; else bad "the run's own day is masked as <today>" "$(cat "${ROOT}/why")"; fi
printf 'printf "handover-e-2001-01-01-2.md\\n" > result\n' > "${A}/write.sh"
expect "a fixed day is not masked as <today>" probe_write "probe_write files;"
# The tree's own version wherever it stands, b's tree on another: the same; but a changed word beside it is red.
cp "${B}/.claude-plugin/plugin.json" "${ROOT}/plugin.json.b"
perl -pi -e 's/"version": *"[^"]*"/"version": "9.8.7"/' "${B}/.claude-plugin/plugin.json"
for t in "${A}" "${B}"; do
  cat > "${t}/write.sh" <<'WRITE'
v="$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$(dirname "$0")/.claude-plugin/plugin.json")"
echo "moved to swarm-dev ${v}, tag v${v}; upgrade-${v}.log" > result
WRITE
done
if run 0 "${A}" "${B}" probe_write > "${ROOT}/why"; then ok "the tree's own version is masked wherever it stands"; else bad "the tree's own version is masked wherever it stands" "$(cat "${ROOT}/why")"; fi
sed -i.bak 's/moved to/moves to/' "${B}/write.sh"
expect "a changed word beside the tree's masked version" probe_write "probe_write files;"
cp "${ROOT}/plugin.json.b" "${B}/.claude-plugin/plugin.json"

# b at a path with a space: a gh call naming a path under it logs the same line as a's.
mv "${B}" "${ROOT}/copies/b c"; B="${ROOT}/copies/b c"
for t in "${A}" "${B}"; do printf 'gh api "$(cd "$(dirname "$0")" && pwd -P)/result" "$(pwd -P)/x"\n' > "${t}/path.sh"; done
if run 0 "${A}" "${B}" probe_path > "${ROOT}/why"; then ok "a tree path with a space is replaced in a logged call"
else bad "a tree path with a space is replaced in a logged call" "$(cat "${ROOT}/why")"; fi

# Three gh arguments as long as a long brief, 110 KB each with 100 paths under the tree (Linux takes 128 KB at
# most in one), and one that ends in a newline: the shim logs each, each path replaced. If it goes back to
# replacing them in the whole text at once, macOS's bash 3.2 takes over 40 s, or minutes in a UTF-8 locale, the
# call passes the 30 s here, and this goes red there (bash 5 is fast at it).
for t in "${A}" "${B}"; do
  cat > "${t}/path.sh" <<'BRIEF'
t="$(cd "$(dirname "$0")" && pwd -P)"
b="$(for i in $(seq 100); do echo "run \`${t}/bin/swarm.sh\`"; printf 'a line of the brief that names no path, as most do: %s\n' 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; done)"
gh api "${b}" "${b}" "${b}" $'end\n'
BRIEF
done
K="${ROOT}/keep"
if run 0 --timeout 30 --keep "${K}" "${A}" "${B}" probe_path > "${ROOT}/why" \
  && [[ "$(grep -o '<tree>/bin/swarm\.sh' "${K}/probe_path/a/calls:fg" | wc -l | tr -d ' ')" == 300 ]] && grep -qF " \$'end\\n'" "${K}/probe_path/a/calls:fg"; then
  ok "a logged call with arguments as long as a brief has each tree path replaced, in time"
else bad "a logged call with arguments as long as a brief has each tree path replaced, in time" "$(cat "${ROOT}/why")"; fi
rm -rf "${K}"

# The run's own paths that reach the command (the shims, GH_CONFIG_DIR) differ by side; a file that
# records them compares clean.
if run 0 "${A}" "${B}" probe_env > "${ROOT}/why"; then ok "the run's own paths in a written file compare clean"
else bad "the run's own paths in a written file compare clean" "$(cat "${ROOT}/why")"; fi

# A copy whose swarm.sh status starts 300 sleeps: the run kills its group once it passes --max-procs,
# and names it. The sleeps' pids are in ${B}/pids, so this checks each is gone, and kills any left
# (they are in the command's own group, which the EXIT trap's stop_test_group does not reach).
mutate "${B}" bin/swarm.sh "${STATUS_ARM}" "$(arm "for i in \$(seq 300); do sleep 31.5 & echo \$! >> '${B}/pids'; done; wait")"
if run 1 --max-procs 100 "${A}" "${B}" status > "${ROOT}/why" \
  && grep -qE '^RUNAWAY status \(b\): more than 100 processes in its group; killed; it ran: .*sleep 31.5' "${ROOT}/out"; then
  ok "a copy's swarm.sh that forks past --max-procs is killed and named"
else bad "a copy's swarm.sh that forks past --max-procs is killed and named" "$(cat "${ROOT}/why")"; fi
restore
left=""; while read -r p; do ps -p "${p}" > /dev/null && left+=" ${p}"; done < "${B}/pids"
if [[ -s "${B}/pids" && -z "${left}" ]]; then ok "every process of the killed group is gone"
else echo "FAIL every process of the killed group is gone: still running:${left:- none were recorded}"; fails=$((fails + 1))
  for p in ${left}; do kill -KILL "${p}" 2>/dev/null || true; done; fi
rm -f "${B}/pids"

# A stub that calls gh again is refused by the shim, so no stub loops back through it.
K="${ROOT}/keep"
if run 0 --max-procs 50 --keep "${K}" "${A}" "${B}" probe_reenter > "${ROOT}/why" \
  && grep -qF "diff_run: the gh shim was called again from inside gh's stub, so it fails: gh api again" "${K}/probe_reenter/a/stderr" \
  && [[ "$(cat "${K}/probe_reenter/a/calls:fg")" == "gh api user"$'\n'"gh re-entered from gh" && "$(cat "${K}/probe_reenter/a/exit")" != 0 ]]; then
  ok "a stub's own gh call is refused"
else bad "a stub's own gh call is refused" "$(cat "${ROOT}/why"; cat "${K}/probe_reenter/a/stderr" "${K}/probe_reenter/a/calls:fg" 2>/dev/null)"; fi
rm -rf "${K}"
# A tree with no plugin.json: no version to replace, and the run still compares.
mv "${B}/.claude-plugin/plugin.json" "${B}/plugin.json.aside"
if run 0 "${A}" "${B}" probe_gh > "${ROOT}/why"; then ok "a tree with no plugin.json still compares"; else bad "a tree with no plugin.json still compares" "$(cat "${ROOT}/why")"; fi
mv "${B}/plugin.json.aside" "${B}/.claude-plugin/plugin.json"
# A command that outlives --timeout is killed and named.
if run 1 --timeout 1 "${A}" "${B}" probe_slow > "${ROOT}/why" && grep -qE '^TIMEOUT probe_slow \(a\): still running after 1s; killed; it ran: .*sleep 20' "${ROOT}/out"; then
  ok "a command past --timeout is killed and named"
else bad "a command past --timeout is killed and named" "$(cat "${ROOT}/why")"; fi

# (7) SHARD=i/N: 1/3, 2/3 and 3/3 together run each fixture exactly once, SHARD unset runs all, and a
# bad SHARD or a shard with no fixture is refused.
sh_fx=(probe_gh probe_stub probe_env probe_reenter)
ran_in() { grep -E '^same ' "${ROOT}/out" | sed 's/^same //' | LC_ALL=C sort | paste -sd' ' -; }
want="$(printf '%s\n' "${sh_fx[@]}" | LC_ALL=C sort | paste -sd' ' -)"
got=""
for i in 1 2 3; do
  SHARD="${i}/3" run 0 "${A}" "${B}" "${sh_fx[@]}" > "${ROOT}/why" || { bad "SHARD=${i}/3 runs" "$(cat "${ROOT}/why")"; continue; }
  got+="$(ran_in) "
done
got="$(tr ' ' '\n' <<< "${got}" | grep . | LC_ALL=C sort | paste -sd' ' -)"
if [[ "${got}" == "${want}" ]]; then ok "SHARD=1/3, 2/3 and 3/3 together run each fixture exactly once"
else bad "SHARD=1/3, 2/3 and 3/3 together run each fixture exactly once" "ran '${got}', not '${want}'"; fi
SHARD="" run 0 "${A}" "${B}" "${sh_fx[@]}" > "${ROOT}/why" || true
if [[ "$(ran_in)" == "${want}" ]]; then ok "SHARD unset runs every fixture"; else bad "SHARD unset runs every fixture" "ran '$(ran_in)'"; fi
SHARD=2/3 run 0 "${A}" "${B}" "${sh_fx[@]}" > "${ROOT}/why" || true
if [[ "$(ran_in)" == "probe_stub" ]]; then ok "shard 2/3 keeps the fixture at position 2, in the order given"; else bad "shard 2/3 keeps the fixture at position 2, in the order given" "ran '$(ran_in)'"; fi
if SHARD=4/3 run 2 "${A}" "${B}" "${sh_fx[@]}" > "${ROOT}/why" && SHARD=9/9 run 2 "${A}" "${B}" "${sh_fx[@]}" > "${ROOT}/why" \
  && grep -qF 'shard 9/9 keeps no fixture' "${ROOT}/out"; then ok "a bad SHARD, or a shard with no fixture, is refused"
else bad "a bad SHARD, or a shard with no fixture, is refused" "$(cat "${ROOT}/why")"; fi

# (8) fx_test_running_lead, its two sides a second or more apart. The two sides' fixtures run at once,
# so b's waits until a's has written its gh stub's PR list, then sleeps a second. A side is told by
# its directory (-ef), since TREE is its pwd -P path and ${A} may run through a symbolic link. Each
# side copies that list to ${ROOT}/lead.<a|b>.json, whose createdAt shows the two runs did start apart.
{ printf 'fx_probe_lead_apart() {\n  local side=b i=0\n  [[ ! "${TREE}" -ef %q ]] || side=a\n' "${A}"
  printf '  if [[ ${side} == b ]]; then\n    while [[ ! -s %q ]] && (( i++ < 600 )); do sleep 0.1; done\n    sleep 1\n  fi\n' "${ROOT}/lead.a.json"
  printf '  fx_test_running_lead\n  cp "${ROOT}/prs.json" %q.${side}.tmp && mv %q.${side}.tmp %q.${side}.json\n}\n' "${ROOT}/lead" "${ROOT}/lead" "${ROOT}/lead"
} >> "${A}/tests/diff_fixtures_probe.sh"
opened() { sed -nE 's/.*"createdAt":"([^"]+)".*/\1/p' "${ROOT}/lead.$1.json" 2>/dev/null; }
if run 0 "${A}" "${B}" probe_lead_apart > "${ROOT}/why" && grep -qxF "same probe_lead_apart" "${ROOT}/out"; then
  if [[ -n "$(opened a)" && -n "$(opened b)" && "$(opened a)" != "$(opened b)" ]]; then ok "fx_test_running_lead compares clean with its sides a second or more apart"
  else bad "fx_test_running_lead compares clean with its sides a second or more apart" "the sides did not start apart: opened '$(opened a)' and '$(opened b)'"; fi
else bad "fx_test_running_lead compares clean with its sides a second or more apart" "$(cat "${ROOT}/why")"; fi
# The opened second is the binary's (wait --lead's open story PRs read), which both trees run, so b's dispatch runs
# wait in a subshell, logged as a's is, then adds a second to each `+` row of .swarm/lead/prs, as a later createdAt would.
LEAD_LIST='    binary_exec "${cmd}" "$@"'
# shellcheck disable=SC2016 # b's own bash expands the wrapper's variables
mutate "${B}" bin/swarm.sh "${LEAD_LIST}" '    if [[ "${cmd}" == wait ]]; then rc=0; ( binary_exec wait "$@" ) || rc=$?; [[ ! -f .swarm/lead/prs ]] || perl -pi -e "s/^(\+ .* )(\d+)\$/\$1 . (\$2 + 1)/e" .swarm/lead/prs; exit "${rc}"; fi; '"${LEAD_LIST}"
expect "fx_test_running_lead with b's PR opened a second later" test_running_lead "test_running_lead files;"

# (9) A fixture's build runs with the command's CLAUDE_CONFIG_DIR and HOME and none of the caller's
# SWARM_GH_CACHE or CLAUDE_PROJECTS_DIR: if the build ran in the caller's environment, a build that captures state for the
# command would read the real ~/.claude/projects or gh cache. Each side writes what it saw to
# ${ROOT}/build-env.<a|b>, one value to a line.
{ printf 'fx_probe_build_env() {\n  local side=b\n  [[ ! "${TREE}" -ef %q ]] || side=a\n' "${A}"
  printf '  printf "%%s\\n" "${ROOT}/claude-config" "${CLAUDE_CONFIG_DIR:-}" "${HOME:-}" "${SWARM_GH_CACHE:-}" "${CLAUDE_PROJECTS_DIR:-}" > %q.${side}\n' "${ROOT}/build-env"
  printf '  FX_CMD=(true)\n}\n'
} >> "${A}/tests/diff_fixtures_probe.sh"
if SWARM_GH_CACHE="${ROOT}/gh-cache" CLAUDE_PROJECTS_DIR="${ROOT}/projects" run 0 "${A}" "${B}" probe_build_env > "${ROOT}/why"; then
  for side in a b; do
    want_cfg="" cfg="" home="" cache="" projects=""
    { read -r want_cfg; read -r cfg; read -r home; read -r cache; read -r projects; } < "${ROOT}/build-env.${side}" || true
    if [[ -n "${want_cfg}" && "${cfg}" == "${want_cfg}" && "${home}" == "${HOME}" && -z "${cache}${projects}" ]]; then ok "a fixture's build gets <root>/claude-config, the caller's HOME and no SWARM_GH_CACHE or CLAUDE_PROJECTS_DIR (${side})"
    else bad "a fixture's build gets <root>/claude-config, the caller's HOME and no SWARM_GH_CACHE or CLAUDE_PROJECTS_DIR (${side})" "CLAUDE_CONFIG_DIR '${cfg}' (want '${want_cfg}'), HOME '${home}', SWARM_GH_CACHE '${cache}', CLAUDE_PROJECTS_DIR '${projects}'"; fi
  done
else bad "a fixture's build gets <root>/claude-config, the caller's HOME and no SWARM_GH_CACHE or CLAUDE_PROJECTS_DIR" "$(cat "${ROOT}/why")"; fi

# (10) A git-checkout tree's binary is built before its first fixture, and a tree with no .git is not:
# the fixture's command checks <tree>/swarm is an executable file, and prints built or missing. Both
# trees are a .git folder, binary.sh and a Go module of one empty main, so binary_path builds them;
# GOFLAGS=-buildvcs=false, as the .git folder is no repository for go to stamp the build from.
printf 'fx_probe_tree_built() {\n  FX_CMD=(bash -c %q _ "${TREE}")\n}\n' \
  '[[ -f "$1/swarm" && -x "$1/swarm" ]] && echo built || echo missing' >> "${A}/tests/diff_fixtures_probe.sh"
mk_git_tree() {
  mkdir -p "$1/.git" "$1/bin/lib" "$1/cmd/swarm"
  cp "${REPO}/bin/lib/binary.sh" "$1/bin/lib/"
  printf 'module probe\n\ngo 1.21\n' > "$1/go.mod"
  printf 'package main\n\nfunc main() {}\n' > "$1/cmd/swarm/main.go"
}
G1="${ROOT}/g1" G2="${ROOT}/copies/g2"
mk_git_tree "${G1}"; mk_git_tree "${G2}"
KEEP="${ROOT}/keep-built"
if GOFLAGS=-buildvcs=false run 0 --keep "${KEEP}" "${G1}" "${G2}" probe_tree_built > "${ROOT}/why"; then
  for side in a b; do
    if [[ "$(cat "${KEEP}/probe_tree_built/${side}/stdout")" == built ]]; then ok "a git-checkout tree's binary is built before its first fixture (${side})"
    else bad "a git-checkout tree's binary is built before its first fixture (${side})" "stdout: $(cat "${KEEP}/probe_tree_built/${side}/stdout")"; fi
  done
else bad "a git-checkout tree's binary is built before its first fixture" "$(cat "${ROOT}/why")"; fi
rm -rf "${KEEP}"
# A tree whose build fails stops the run, exit 2, naming the tree (by its tail: the run prints the real path).
printf 'package main\n\nfunc main() { broken }\n' > "${G2}/cmd/swarm/main.go"; rm -f "${G2}/swarm"
if GOFLAGS=-buildvcs=false run 2 "${G1}" "${G2}" probe_tree_built > "${ROOT}/why" && grep -qF "BUILD-FAIL tree " "${ROOT}/out" && grep -qF "/copies/g2: its binary did not build" "${ROOT}/out"; then ok "a tree whose binary does not build stops the run, naming the tree"
else bad "a tree whose binary does not build stops the run, naming the tree" "$(cat "${ROOT}/why")"; fi

# The workflow's shard list is 1 to N, each once, N being the one its SHARD names.
wf="${REPO}/.github/workflows/diff-run.yml"
list="$(sed -nE 's/^ +shard: \[(.*)\]$/\1/p' "${wf}")"
n="$(sed -nE 's|^ +SHARD: \$\{\{ matrix.shard \}\}/([0-9]+)$|\1|p' "${wf}")"
if [[ -n "${n}" && "${list// /}" == "$(seq 1 "${n}" | paste -sd, -)" ]]; then ok "diff-run.yml's shard list is 1 to N, each once"
else echo "FAIL diff-run.yml's shard list is 1 to N, each once: '${list}' for N '${n}'"; fails=$((fails + 1)); fi

# The diff-run job's check: red when any needed job did not succeed, green when all did, red on no context.
res="${REPO}/scripts/diff-run-result.sh"
if NEEDS='{"a":{"result":"success"},"b":{"result":"success"}}' bash "${res}" > "${ROOT}/why" 2>&1; then ok "diff-run-result.sh passes when every job succeeded"
else bad "diff-run-result.sh passes when every job succeeded" "$(cat "${ROOT}/why")"; fi
for r in failure cancelled skipped; do
  if NEEDS='{"a":{"result":"success"},"b":{"result":"'"${r}"'"}}' bash "${res}" > "${ROOT}/why" 2>&1; then bad "diff-run-result.sh fails when a job is ${r}" "exited 0"
  elif grep -qF 'b: '"${r}" "${ROOT}/why"; then ok "diff-run-result.sh fails when a job is ${r}, and names it"
  else bad "diff-run-result.sh fails when a job is ${r}, and names it" "$(cat "${ROOT}/why")"; fi
done
if NEEDS='{}' bash "${res}" > "${ROOT}/why" 2>&1; then bad "diff-run-result.sh fails on an empty needs context" "exited 0"; else ok "diff-run-result.sh fails on an empty needs context"; fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
