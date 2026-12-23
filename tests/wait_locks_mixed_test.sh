#!/usr/bin/env bash
# wait_locks_mixed_test.sh — the two locks of `swarm.sh wait` (docs/port/locks.tsv), driven only through
# commands, so the cases hold as their takers move to Go: bash against bash now, bash against Go while
# wait-agent-pane-wire and wait-agent-stall-wire land, Go against Go after.
#
# PANE_DIR/<name>.lock (pane_check): two `swarm.sh wait <agent>` runs are the takers, on an idle builder
# whose pane ends on an API error, with goal on, so each run logs the stop and ends stuck at once. The
# holder stalls in its herdr stub's `agent read` on a FIFO. While it holds, the lock is a directory at that
# path, and the other run writes no PANE_DIR/<name> record, logs no api-error incident and ends as it
# does with no lock. The holder's read then ends empty, so it writes nothing, and the next run writes the
# record and logs the incident once.
#
# PANE_DIR/<name>.sign.lock (internal/stall's SignHeld): `swarm.sh wait --stall <agent>` and `swarm.sh step-up <slug>
# stalled` (escalate_ladder set) are the takers, on stall_scene's builder s-sign, whose unsigned work its
# stub signer cannot sign (tests/diff_fixtures_sign.sh). The sign hold asks the probe before it takes the
# lock, so stalling the probe holds nothing: the holder's gpg-connect-agent stalls on a FIFO only long
# enough for the test to put a FIFO at events.tsv, which the hold reads next, once it holds the lock.
# The test opens the FIFO's write end (which returns once the holder reads it) and puts the plain file
# back for the other run. While it holds, the other run logs no sign-blocked incident and ends as it does
# with no lock; once the holder ends, the incident is logged once.
#
# For each lock, a directory the test makes itself, as a killed reader leaves one, blocks a run while
# it is fresh, and is cleared and taken once it is two minutes old.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
mkdir -p "${CLAUDE_CONFIG_DIR}"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# shellcheck source=tests/diff_fixtures_stall_scene.sh
source "${HERE}/diff_fixtures_stall_scene.sh"
# shellcheck source=tests/diff_fixtures_sign.sh
source "${HERE}/diff_fixtures_sign.sh"

# there <path> — wait up to 20 seconds for <path> to exist; fail if it never does.
there() { local n=0; until [[ -e "$1" ]]; do ((n++ < 200)) || return 1; sleep 0.1; done; }
# reap <pid> — wait up to 30 seconds for <pid>, a job of this shell, to end, and set REAPED to its exit;
# past that, kill it and set 124. Never in $(...): a subshell cannot wait on this shell's jobs.
reap() {
  local n=0
  REAPED=0
  while kill -0 "$1" 2>/dev/null; do ((n++ < 300)) || { kill "$1" 2>/dev/null || true; break; }; sleep 0.1; done
  wait "$1" || REAPED=$?
  [[ ${n} -le 300 ]] || REAPED=124
}
# aged <dir> — set <dir>'s times to two minutes ago, as a lock a killed reader left behind.
aged() { perl -e 'my $t = time - 120; utime $t, $t, $ARGV[0] or exit 1' "$1"; }
# count <events> <name> <kind> — how many <kind> incidents <events> holds for <name>.
count() { awk -F'\t' -v n="$2" -v k="$3: " '$2 == "incident" && $3 == n && index($5, k) == 1 { c++ } END { print c + 0 }' "$1" 2>/dev/null || echo 0; }
# isdir <path> — "dir" when <path> is a directory.
isdir() { if [[ -d "$1" ]]; then echo dir; else echo none; fi; }
# ends <output> <exit> — the last line of a run's output and its exit, which is how a run ends.
ends() { printf '%s|%s' "$(tail -n 1 <<< "$1")" "$2"; }

# ---------------------------------------------------------------------------------------------------
# The pane lock: PANE_DIR/s-pane.lock, taken by pane_check under `swarm.sh wait s-pane`.
stall_scene "${ROOT}/pane" s-pane 5
PP="${SCENE_PROJ}" PH="${ROOT}/pane" PANE_ENV=("${SCENE_ENV[@]}") PANE_BIN="${SCENE_BIN}"
PLOCK="${PP}/.swarm/panes/s-pane.lock" PREC="${PP}/.swarm/panes/s-pane"
mkdir -p "${PP}/.claude/swarm"
echo "goal = 3" > "${PP}/.claude/swarm/config"
printf '[{"sessionId":"sess-s-pane","status":"idle"}]' > "${PH}/agents.json"
printf '%s\n' '⏺ Running the tests.' '⏺ API Error: Connection error (ECONNRESET)' '' '> ' > "${PH}/pane.txt"
mkfifo "${PH}/gate"
# herdr: s-pane idle in w:7; `agent read` prints pane.txt. While the file hold is there, the first read
# made while PANE_DIR/s-pane.lock is a directory (pane_check's; wait reads the pane for its usage limit
# first) takes it, says held and blocks on the FIFO gate, then prints nothing.
printf '#!/bin/sh\nH="%s" L="%s"\n' "${PH}" "${PLOCK}" > "${PANE_BIN}/herdr"
cat >> "${PANE_BIN}/herdr" <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"s-pane","agent_status":"idle","pane_id":"w:7"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:7"}]}}' ;;
  "pane process-info") ;;
  "agent read") if [ -e "$H/hold" ] && [ -d "$L" ]; then rm -f "$H/hold"; : > "$H/held"; cat "$H/gate" > /dev/null; exit 0; fi
                cat "$H/pane.txt" ;;
  *) exit 1 ;;
esac
STUB
# pw — swarm.sh wait s-pane in the project, its output and stderr together.
pw() { (cd "${PP}" || exit 1; env -u HERDR_SOCKET_PATH "${PANE_ENV[@]}" PATH="${PANE_BIN}:${PATH}" bash "${SWARM}" wait s-pane 30000 2>&1); }
# pane_reset — no record, no lock, no events, no hold.
pane_reset() { rm -f "${PREC}" "${PP}/.swarm/events.tsv" "${PH}/hold" "${PH}/held"; rmdir "${PLOCK}" 2>/dev/null || true; }

# How a wait ends with no lock: stuck on the API error, the record written and the stop logged once.
pane_reset
rc=0; out="$(pw)" || rc=$?
PANE_END="$(ends "${out}" "${rc}")"
echo "with no lock, wait s-pane ends: ${PANE_END}"
check "with no lock, wait logs the api-error once, writes the record and ends stuck" \
  "1|yes|stuck: api error|4" "$(count "${PP}/.swarm/events.tsv" s-pane api-error)|$([[ -f "${PREC}" ]] && echo yes)|${PANE_END}"

# One wait holds the lock in its pane read; the other runs meanwhile.
pane_reset; : > "${PH}/hold"
pw > "${PH}/holder.out" 2>&1 & holder=$!
there "${PH}/held" && held=yes || held=no
check "the holding wait reached its pane read" yes "${held}"
check "while it reads, the lock is a directory at PANE_DIR/s-pane.lock" dir "$(isdir "${PLOCK}")"
rc=0; out="$(pw)" || rc=$?
check "a wait while the lock is held ends as with no lock" "${PANE_END}" "$(ends "${out}" "${rc}")"
check "a wait while the lock is held writes no PANE_DIR/s-pane record" no "$([[ -e "${PREC}" ]] && echo yes || echo no)"
check "a wait while the lock is held logs no api-error incident" 0 "$(count "${PP}/.swarm/events.tsv" s-pane api-error)"
[[ "${held}" != yes ]] || : > "${PH}/gate"
reap "${holder}"
check "the holder, its read ending empty, ends as a wait on an idle pane does" "idle|0" "$(ends "$(cat "${PH}/holder.out")" "${REAPED}")"
check "the holder leaves no lock and no record" "none|no" "$(isdir "${PLOCK}")|$([[ -e "${PREC}" ]] && echo yes || echo no)"
rc=0; out="$(pw)" || rc=$?
check "once the holder ends, the next wait writes the record and logs the api-error once" \
  "1|yes|${PANE_END}" "$(count "${PP}/.swarm/events.tsv" s-pane api-error)|$([[ -f "${PREC}" ]] && echo yes)|$(ends "${out}" "${rc}")"

# A lock a killed reader left: fresh, it blocks; two minutes old, it is cleared and taken.
pane_reset; mkdir "${PLOCK}"
rc=0; out="$(pw)" || rc=$?
check "a fresh lock left behind: wait ends as with no lock, writes no record and logs nothing" \
  "${PANE_END}|no|0" "$(ends "${out}" "${rc}")|$([[ -e "${PREC}" ]] && echo yes || echo no)|$(count "${PP}/.swarm/events.tsv" s-pane api-error)"
aged "${PLOCK}"
rc=0; out="$(pw)" || rc=$?
check "a lock two minutes old is cleared and taken: the record written, the api-error logged once, no lock left" \
  "${PANE_END}|yes|1|none" "$(ends "${out}" "${rc}")|$([[ -f "${PREC}" ]] && echo yes)|$(count "${PP}/.swarm/events.tsv" s-pane api-error)|$(isdir "${PLOCK}")"

# ---------------------------------------------------------------------------------------------------
# The sign lock: PANE_DIR/s-sign.sign.lock, taken by the sign hold under `swarm.sh wait --stall s-sign` and
# `swarm.sh step-up s-sign stalled`. The signing subkey's passphrase is not cached: blocked.
TREE="${HERE}/.."
sg_scene
sg_gpg stub - P
SP="${SCENE_PROJ}" SLOCK="${SCENE_PROJ}/.swarm/panes/s-sign.sign.lock" EV="${SCENE_PROJ}/.swarm/events.tsv"
mkdir -p "${SP}/.claude/swarm"
echo "escalate_ladder = opus,fable" > "${SP}/.claude/swarm/config"
printf '{"projects": {"%s": {"hasTrustDialogAccepted": true}}}' "${SCENE_WT}" > "${CLAUDE_CONFIG_DIR}/.claude.json"
# step-up lists the story's PRs on origin first: gh lists none.
git -C "${SP}" remote add origin https://github.com/o/proj
# shellcheck disable=SC2016 # the stub expands them when it runs
printf '#!/bin/sh\ncase "$1 $2" in "pr list") echo "[]" ;; *) exit 1 ;; esac\n' > "${SCENE_BIN}/gh"; chmod +x "${SCENE_BIN}/gh"
# and it checks Claude Code's version: stall_scene's claude stub answers that too.
# shellcheck disable=SC2016 # the stub expands it when it runs
printf '#!/bin/sh\ncase "$*" in "--version") echo "2.1.300 (Claude Code)" ;; "agents --json") cat "${CLAUDE_STUB_AGENTS}" ;; *) exit 1 ;; esac\n' > "${SCENE_BIN}/claude"
SH="${ROOT}/signhold"; mkdir -p "${SH}"; mkfifo "${SH}/gate"
# gpg-connect-agent, the probe's last signer call: while the file hold is there it takes it, says held
# and blocks on the FIFO gate, then answers as sg_gpg set it.
printf '#!/bin/sh\nH="%s" S="%s"\n' "${SH}" "${SG}/stub/gpg-connect-agent" > "${SG}/bin/gpg-connect-agent"
cat >> "${SG}/bin/gpg-connect-agent" <<'STUB'
if [ -e "$H/hold" ]; then rm -f "$H/hold"; : > "$H/held"; cat "$H/gate" > /dev/null; fi
cat "$S.out"
STUB
# sw — wait --stall s-sign, its 1 ms timeout run out by its first stall check: one probe, then it ends.
# su — step-up s-sign stalled, which reads the probe fresh (stall_reads) before it closes the builder.
sw() { (cd "${SP}" || exit 1; env -u HERDR_SOCKET_PATH "${FX_ENV[@]}" bash "${SWARM}" wait --stall s-sign 1 2>&1); }
su() { (cd "${SP}" || exit 1; env -u HERDR_SOCKET_PATH "${FX_ENV[@]}" bash "${SWARM}" step-up s-sign stalled 2>&1); }
sign_reset() { rm -f "${EV}" "${SH}/hold" "${SH}/held" "${SH}/open" "${SH}/release" "${SH}/keep"; rmdir "${SLOCK}" 2>/dev/null || true; }
blocked() { count "${EV}" s-sign sign-blocked; }

# How each taker ends with no lock, logging sign-blocked once.
declare -a SIGN_END=()
for cmd in sw su; do
  sign_reset
  rc=0; out="$("${cmd}")" || rc=$?
  SIGN_END+=("$(ends "${out}" "${rc}")")
  echo "with no lock, ${cmd} ends: ${SIGN_END[${#SIGN_END[@]}-1]}"
  check "${cmd}: with no lock, the blocked probe logs sign-blocked once" 1 "$(blocked)"
done
end_of() { if [[ "$1" == sw ]]; then echo "${SIGN_END[0]}"; else echo "${SIGN_END[1]}"; fi; }

# sign_round <holder> <taker> — <holder> takes the sign lock and holds it in its read of events.tsv,
# while <taker> runs; then the holder ends.
sign_round() {
  local h="$1" t="$2" holder writer held=no opened=no rc out
  sign_reset; : > "${SH}/hold"
  "${h}" > "${SH}/holder.out" 2>&1 & holder=$!
  if there "${SH}/held"; then
    held=yes
    # The probe has answered but for this call: events.tsv becomes a FIFO, kept aside as it was.
    if [[ -f "${EV}" ]]; then cp "${EV}" "${SH}/keep"; else : > "${SH}/keep"; fi
    mkfifo "${SH}/fifo"; mv "${SH}/fifo" "${EV}"
    : > "${SH}/gate"
  fi
  check "${h} holds, ${t} takes: the holder reached its probe" yes "${held}"
  there "${SLOCK}" || true
  check "${h} holds, ${t} takes: the held lock is a directory at PANE_DIR/s-sign.sign.lock" dir "$(isdir "${SLOCK}")"
  if [[ "${held}" == yes ]]; then
    # The FIFO's write end opens once the holder's read has it open; it stays open until release.
    perl -e '$SIG{ALRM} = sub { exit 1 }; alarm 20; open(my $w, ">", $ARGV[0]) or exit 1; alarm 0;
      open(my $o, ">", $ARGV[1]) or exit 1; close $o; select(undef, undef, undef, 0.1) until -e $ARGV[2]; close $w' \
      "${EV}" "${SH}/open" "${SH}/release" & writer=$!
    there "${SH}/open" && opened=yes
    mv "${SH}/keep" "${EV}"
  fi
  check "${h} holds, ${t} takes: the holder reads events.tsv under the lock" yes "${opened}"
  rc=0; out="$("${t}")" || rc=$?
  check "${h} holds, ${t} takes: ${t} ends as with no lock" "$(end_of "${t}")" "$(ends "${out}" "${rc}")"
  check "${h} holds, ${t} takes: ${t} logs no sign-blocked incident" 0 "$(blocked)"
  : > "${SH}/release"
  [[ -z "${writer:-}" ]] || reap "${writer}"
  reap "${holder}"
  check "${h} holds, ${t} takes: the holder ends as with no lock, and leaves no lock" "$(end_of "${h}")|none" \
    "$(ends "$(cat "${SH}/holder.out")" "${REAPED}")|$(isdir "${SLOCK}")"
  check "${h} holds, ${t} takes: once the holder ends, sign-blocked is logged once" 1 "$(blocked)"
  rc=0; out="$("${t}")" || rc=$?
  check "${h} holds, ${t} takes: ${t} again takes the lock and logs nothing more" "$(end_of "${t}")|1|none" \
    "$(ends "${out}" "${rc}")|$(blocked)|$(isdir "${SLOCK}")"
}
sign_round sw su
sign_round su sw

# A lock a killed wait left: fresh, it blocks; two minutes old, it is cleared and taken.
for cmd in sw su; do
  sign_reset; mkdir "${SLOCK}"
  rc=0; out="$("${cmd}")" || rc=$?
  check "${cmd}: a fresh sign lock left behind: it ends as with no lock and logs nothing" "$(end_of "${cmd}")|0" "$(ends "${out}" "${rc}")|$(blocked)"
  aged "${SLOCK}"
  rc=0; out="$("${cmd}")" || rc=$?
  check "${cmd}: a sign lock two minutes old is cleared and taken: sign-blocked logged once, no lock left" \
    "$(end_of "${cmd}")|1|none" "$(ends "${out}" "${rc}")|$(blocked)|$(isdir "${SLOCK}")"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all wait lock checks passed"
