#!/usr/bin/env bash
# idle_queue_test.sh — next's idle: line reaches wait --lead and status. A blocked story
# whose dependency, still to build, shares no touches part with it gives the same idle: line in
# `swarm.sh wait --lead 0` (once: the next poll is quiet) and in `swarm.sh status`. Once the
# dependency's PR merges and reconcile and unblock run, the line is gone from both, and the story
# that merge readied, with no build, shows in status's next.
# A poll whose check fails (a stand-in binary that fails the check's form alone) keeps the line the last poll
# saw, warns (one line per poll, no traceback; status too), and the good poll after it wakes no one again.
# gh is a stub answering the dependency's PR as merged; herdr a stub listing no agent; claude the
# shared stub.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HOME_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${HOME_DIR}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp"
P="${ROOT}/proj"; B="${P}/docs/stories"; URL=https://github.com/na-owner/na-repo/pull/7
LINE="idle: s waits on d but shares no touches part with it and needs nothing from it"
mkdir -p "${P}/.claude/swarm" "${B}" "${P}/.swarm/lead" "${ROOT}/bin" "${ROOT}/projects" "${TMPDIR}"
git -C "${P}" init -q
echo "merge = human" > "${P}/.claude/swarm/config"
: > "${B}/README.md"   # a board init made
: > "${P}/.swarm/lead/seen"   # a lead that has read its queue before: wait --lead prints what is new
cp "${HOME_DIR}/tests/claude_stub.sh" "${ROOT}/bin/claude"

cat > "${ROOT}/bin/gh" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "pr view") echo '{"state":"MERGED"}' ;;
  *) exit 1 ;;
esac
STUB
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
chmod +x "${ROOT}/bin/claude" "${ROOT}/bin/gh" "${ROOT}/bin/herdr"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
story() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${B}/$1.md"; }
run() { (cd "${P}" || exit 1; env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 COLUMNS=120 bash "${SWARM}" "$@" 2>&1) || true; }
# count <text> <out> — how many lines of <out> hold <text>.
count() { grep -cF -- "$1" <<< "$2" || true; }

# s waits on d, which it shares no file with; d is still to build.
story s "kind: code" "status: blocked" "depends_on: [d]" "touches: [a.sh]"
story d "kind: code" "status: ready" "touches: [b.sh]"

out="$(run wait --lead 0)"
check "wait --lead prints the idle: line" grep -qxF "${LINE}" <<< "${out}"
check "wait --lead prints it once" test "$(count "${LINE}" "${out}")" = 1
out="$(run wait --lead 0)"
check "the next poll does not print it again" test "$(count "${LINE}" "${out}")" = 0
out="$(run status)"
check "status prints the idle: line under next" grep -qxF "  ${LINE}" <<< "${out}"

# The check fails for one poll. It is the binary's _next-form idle-warned, which says its warning on
# stderr and exits 1 when it fails (internal/next's IdleWarned, whose Go test holds the warning's text);
# a stand-in binary fails that form alone, as a story file reconcile removes between the check's list of
# the stories and its read does, and runs make test's binary for every other entry.
FAIL_BIN="${ROOT}/fail-idle-bin"
# shellcheck disable=SC2016 # the $1, $2, $3 and $@ are the stand-in's own
printf '#!/bin/sh\n[ "$1 $2" = "_next-form idle-warned" ] && { echo "warning: the idle check failed (touches_rows.py --idle)${3:+; $3}" >&2; exit 1; }\nexec "%s" "$@"\n' \
  "${SWARMDEV_BIN:?run this test through make test, which builds the binary}" > "${FAIL_BIN}"
chmod +x "${FAIL_BIN}"
REAL_BIN="${SWARMDEV_BIN}"; export SWARMDEV_BIN="${FAIL_BIN}"
out="$(run wait --lead 0)"
# The warning's own text names idle: lines, so the count is of lines that start as one.
check "a failed check prints no idle: line and wakes no one" test "$(grep -c '^idle: ' <<< "${out}" || true)" = 0
check "a failed check keeps the idle: line in the lead's seen queue" grep -qxF "${LINE}" "${P}/.swarm/lead/seen"
check "a failed check's poll prints one warning in wait --lead, with no traceback" test "$(count "warning: the idle check failed" "${out}")" = 1 -a "$(count "Traceback" "${out}")" = 0
out="$(run status)"
check "status warns on a failed check, with no traceback" test "$(count "warning: the idle check failed" "${out}")" = 1 -a "$(count "Traceback" "${out}")" = 0
export SWARMDEV_BIN="${REAL_BIN}"
out="$(run wait --lead 0)"
check "the good poll after a failed check does not wake the lead again" test "$(count "${LINE}" "${out}")" = 0

# d's PR merges: reconcile takes it off the board, and unblock readies s, which has no build.
story d "kind: code" "status: review" "prs: ${URL}" "touches: [b.sh]"
run reconcile > /dev/null
run unblock > /dev/null
check "reconcile took d off the board" test ! -e "${B}/d.md"
run wait --lead 0 > /dev/null
check "wait --lead's queue no longer holds the idle: line" test "$(grep -c '^idle: ' "${P}/.swarm/lead/seen" || true)" = 0
out="$(run status)"
check "status no longer prints the idle: line" test "$(count "idle: " "${out}")" = 0
check "status's Next ends with no blank line where no story is idle" test "$(grep -c '^  $' <<< "${out}" || true)" = 0
check "status's next names s, readied by the merge" grep -qx "  story s" <<< "${out}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
