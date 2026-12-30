#!/usr/bin/env bash
# tell_queue_test.sh — `tell b1 findings <file>` to a builder that Claude Code lists as busy (herdr:
# working) is queued, not refused: it prints queued:, exits 0 and logs the tell as queued, not ok. A
# check left in the background looks once a minute (SWARM_NOTE_WAKE_SECS, 1 here): while the builder
# stays busy nothing is sent, and once it is idle the findings go through a tell of their own, logged
# ok, so they are delivered once and count as one findings round. Two findings tells queued for one busy
# builder deliver only the newer. A look while herdr's list fails (${ROOT}/listfail) drops nothing. A
# tell sent at once to an idle builder replaces a queued one of its kind, which is never sent after it
# (a pending check's .later keeps the queue from starting one until the direct tell is done; a nudge
# queued next starts the check that would send what is left), nor is one already on its way
# (b1.findings.sending.<token>, as the check's take leaves it): its delivery, run as the check runs it
# (VIA), finds it gone and sends nothing. A delivery that finds the builder busy again leaves it on its
# way, for the check to put back, and one that claims it sends it. One a dead check left on its way is
# sent by the next check, and a delivery never claims another check's tell (its token). A direct tell
# that cannot take the queue's lock to replace a queued one sends nothing. The newer of two tells is the
# one that read the builder's state later: an older one that stalls in its read of the pane
# (${ROOT}/readslow, for a tell run with TQ_CALLER=slow) while a newer one is sent at once or queued is
# dropped as replaced when it takes the lock, and one sent at once that read the state before the time
# in b1.findings.sent (the last sent at once) or in a queued one's line is dropped the same way, the
# queued one kept. While a tell is on its way to the builder (herdr's prompt for "fix round A" waits for
# ${ROOT}/promptslow to go, and keys.log gets a prompt once herdr returns it), a queued one its delivery
# claimed or one sent at once, a newer tell that reads the builder idle is queued behind it, and lands
# after it, its check stamped live meanwhile; a mark whose process is dead (b1.findings.direct.<pid>,
# b1.findings.claimed.<token>) holds nothing up. A queued tell to a builder whose pane closed, or whose
# name a new pane holds, is sent to no pane: it is dropped, and wait --lead prints a tell undelivered:
# line for the lead, again for a later drop of its kind. A queued delivery goes to the pane its check
# read (TELL_PANE), not to a new pane that took the name before it prompts (${ROOT}/movepane).
# cmd/swarm/moved_tell_test.go holds the rest of its cases. herdr and claude are stubs on PATH
# (tell_queue_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # tell_queue_fixture.sh runs SWARM, and sets QUEUED, LOG and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
p="${ROOT}/proj"; Q="${p}/.swarm/tells"
trap 'drain; stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
# shellcheck source=tell_queue_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/tell_queue_fixture.sh"

fresh; state busy
check "a findings tell to a busy builder: queued, exit 0" "${QUEUED} rc=0" "$(tell "fix round one")"
check "a findings tell to a busy builder: nothing sent" 0 "$(prompts)"
check "a findings tell to a busy builder: logged as queued, not ok, so no round yet" "${QUEUED}|0" "$(outcomes)|$(rounds)"
sleep 2.5   # two looks
check "while the builder stays busy, the check sends nothing" 0 "$(prompts)"
state idle; settle
check "once the builder is idle: delivered once" 1 "$(prompts)"
check "once the builder is idle: the findings, from the conductor" "yes yes" "$(sent "From the conductor:") $(sent "fix round one")"
check "once the builder is idle: its own tell logged ok, so the round count rises once" "${QUEUED}|ok|1" "$(outcomes)|$(rounds)"
check "once the builder is idle: nothing left queued, its time recorded" "b1.findings.sent" "$(ls "${Q}" 2>/dev/null)"

fresh; state busy
tell "fix round one" >/dev/null
touch "${ROOT}/listfail"; sleep 2.5; rm -f "${ROOT}/listfail"   # two looks with no list from herdr
state idle; settle
check "a look herdr gave no agent list drops nothing: delivered once the builder is idle" "1 yes" "$(prompts) $(sent "fix round one")"

fresh; state busy
tell "fix round A" >/dev/null; tell "fix round B" >/dev/null
state idle; settle
check "two findings tells queued for a busy builder: one prompt" 1 "$(prompts)"
check "two findings tells queued for a busy builder: only the newer is delivered" "yes no" "$(sent "fix round B") $(sent "fix round A")"
check "two findings tells queued for a busy builder: one round" 1 "$(rounds)"

fresh; state busy
mkdir -p "${Q}"; echo "$(date +%s) held" > "${Q}/b1.later"   # a check pending, so this queue starts none
tell "fix round A" >/dev/null
state idle
check "findings told at once to the builder, now idle: sent" "told b1 rc=0" "$(tell "fix round B")"
rm -f "${Q}/b1.later"; state busy
KIND=nudge tell "carry on" >/dev/null   # its check would send findings still queued, the older first
state idle; settle
check "findings told at once replace the queued ones: never sent after them" "2 yes yes no" \
  "$(prompts) $(sent "fix round B") $(sent "carry on") $(sent "fix round A")"
check "findings told at once replace the queued ones: one round" 1 "$(rounds)"

fresh; state idle
mkdir -p "${Q}/b1.lock"; printf 'b1 w:9 conductor\nfix round A\n' > "${Q}/b1.findings"   # another tell holds the queue's lock
out="$(tell "fix round B")"; rmdir "${Q}/b1.lock"
check "findings told at once while the queue's lock is held: refused, nothing sent, the queued ones kept" "yes 0 yes" \
  "$([[ "${out}" == *"b1 was not told: its queue's lock ("*") could not be taken, so a findings tell queued earlier could not be replaced"*"rc=1" ]] && echo yes || echo no) $(prompts) $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no)"

# Two tells overlap. The older reads the builder busy, then stalls in its read of the pane (the stub
# waits for ${ROOT}/readslow to go) while the builder goes idle and a newer tell is sent at once. The
# older then takes the queue's lock, finds a tell of its kind sent since it read the state, and is
# dropped: never queued behind the newer one, never sent after it.
fresh; state busy; touch "${ROOT}/readslow"
TQ_CALLER=slow tell "fix round older" > "${ROOT}/older.out" &
older=$!
until_ok grep -q '^slow | agent read' "${ROOT}/reads.log" || true   # the older tell has read busy, and waits in its pane read
state idle
check "two tells overlap, the newer sent at once while the older stalls: the newer is sent" "told b1 rc=0" "$(tell "fix round newer")"
rm -f "${ROOT}/readslow"; wait "${older}" || true
check "the older, finding one sent since it read the state: replaced, not queued, no check started, exit 0" "${REPLACED} rc=0 no no" \
  "$(cat "${ROOT}/older.out") $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no) $([[ -e "${Q}/b1.later" ]] && echo yes || echo no)"
check "the older, dropped: one prompt, the newer, one round" "1 yes no 1" "$(prompts) $(sent "fix round newer") $(sent "fix round older") $(rounds)"
check "the older, dropped: logged replaced, not ok" "ok|${REPLACED}" "$(outcomes)"

# The same with the builder busy throughout: the newer tell is queued while the older stalls. The older
# finds a newer one queued since it read the state and is dropped; the newer is delivered once idle.
fresh; state busy; touch "${ROOT}/readslow"
TQ_CALLER=slow tell "fix round older" > "${ROOT}/older.out" &
older=$!
until_ok grep -q '^slow | agent read' "${ROOT}/reads.log" || true
check "two tells overlap, the newer queued while the older stalls: the newer is queued" "${QUEUED} rc=0" "$(tell "fix round newer")"
rm -f "${ROOT}/readslow"; wait "${older}" || true
check "the older, finding a newer one queued since it read the state: replaced, and the newer kept" "${REPLACED} rc=0|fix round newer" \
  "$(cat "${ROOT}/older.out")|$(tail -n +2 "${Q}/b1.findings" 2>/dev/null)"
state idle; settle
check "the older, dropped: the newer delivered once, one round" "1 yes no 1" "$(prompts) $(sent "fix round newer") $(sent "fix round older") $(rounds)"

# A tell sent at once that read the state before the time in b1.findings.sent (the last of its kind sent
# at once), or in a queued one's line, is the older: it is dropped, and a queued newer one is kept.
fresh; state idle; mkdir -p "${Q}"
after="$(python3 -c 'import time; print(time.time_ns() + 60 * 10**9)')"   # a tell that read the state after this case's does
echo "${after}" > "${Q}/b1.findings.sent"
check "findings told at once, older than the last sent at once: replaced, nothing sent" "${REPLACED} rc=0 0" "$(tell "fix round older") $(prompts)"
rm -f "${Q}/b1.findings.sent"; printf 'b1 w:9 conductor %s\nfix round newer\n' "${after}" > "${Q}/b1.findings"
check "findings told at once, older than one queued: replaced, nothing sent, the queued one kept" "${REPLACED} rc=0 0 yes" \
  "$(tell "fix round older") $(prompts) $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no)"

# order <a> <b> — yes when herdr got a prompt holding <a> before one holding <b>.
order() { local a b; a="$(grep -n -F -- "$1" "${ROOT}/keys.log" | head -1 | cut -d: -f1)"; b="$(grep -n -F -- "$2" "${ROOT}/keys.log" | head -1 | cut -d: -f1)"; [[ -n "${a}" && -n "${b}" && ${a} -lt ${b} ]] && echo yes || echo "no (${a:-none} ${b:-none})"; }

# A queued tell's delivery has claimed it and is sending it (herdr's prompt waits) when a newer tell
# reads the builder idle: the newer is queued behind it, not sent at once, and lands after it.
fresh; state busy
tell "fix round A" >/dev/null
touch "${ROOT}/promptslow"; state idle
until_ok compgen -G "${Q}/b1.findings.claimed.*" >/dev/null || true   # the check's delivery claimed it, and waits in herdr's prompt
later_time() { local t; t="$(cut -d' ' -f1 "${Q}/b1.later" 2>/dev/null)"; echo "${t:-0}"; }
# later_after <time> — succeed once b1.later holds a stamp after <time> (a rewrite read half-written gives
# 0), keeping the stamp it read in LATER: a second read could land in the next rewrite.
LATER=0
later_after() { LATER="$(later_time)"; [[ ${LATER} -gt $1 ]]; }
until_ok later_after 0 || true; t0="${LATER}"
check "findings told at once while a queued one's delivery is sending: queued behind it, nothing sent at once" "${QUEUED} rc=0 yes 0" \
  "$(tell "fix round B") $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no) $(prompts)"
until_ok later_after "${t0}" || true; t1="${LATER}"   # the delivery is held in herdr's prompt (promptslow) throughout
check "findings told at once while a queued one's delivery is sending: its check stays stamped live through the delivery" yes \
  "$([[ ${t1} -gt ${t0} ]] && echo yes || echo "no (${t0} ${t1})")"
rm -f "${ROOT}/promptslow"; settle
check "findings told at once while a queued one's delivery is sending: the older lands first, two rounds in that order" "2 yes 2" \
  "$(prompts) $(order "fix round A" "fix round B") $(rounds)"

# The same with the older sent at once: it is marked on its way (b1.findings.direct.<pid>) until it ends.
fresh; state idle; touch "${ROOT}/promptslow"
tell "fix round A" > "${ROOT}/a.out" &
apid=$!
until_ok compgen -G "${Q}/b1.findings.direct.*" >/dev/null || true
check "findings told at once while another is being sent at once: queued behind it, nothing more sent" "${QUEUED} rc=0 yes 0" \
  "$(tell "fix round B") $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no) $(prompts)"
WAITS="queued: b1 (a findings tell is already on its way to it); sent at the next look"
until_ok grep -qF "${WAITS}" "${p}/.swarm/events.tsv" || true   # B's check looked while A was still on its way
check "a queued one's delivery that meets a tell sent at once on its way: waits for the next look, sends nothing" "yes 0" \
  "$(grep -qF "${WAITS}" "${p}/.swarm/events.tsv" && echo yes || echo no) $(prompts)"
rm -f "${ROOT}/promptslow"; wait "${apid}" || true; settle
check "findings told at once while another is being sent at once: the first lands first, its mark gone, two rounds" "told b1 rc=0|2 yes 2|no" \
  "$(cat "${ROOT}/a.out")|$(prompts) $(order "fix round A" "fix round B") $(rounds)|$(compgen -G "${Q}/b1.findings.direct.*" >/dev/null && echo yes || echo no)"

# A mark whose process is dead holds nothing up: a tell killed sending leaves a .direct, a check that
# died leaves a .claimed. The tell goes, the dead .direct is removed, the .claimed is left for the lead.
fresh; state idle; mkdir -p "${Q}"
: > "${Q}/b1.findings.direct.999999"; printf 'b1 w:9 conductor\nfix round stale\n' > "${Q}/b1.findings.claimed.t9"
check "findings told at once past marks whose processes are dead: sent, the dead .direct removed, the .claimed kept for the lead" "told b1 rc=0 1 no yes" \
  "$(tell "fix round C") $(prompts) $([[ -e "${Q}/b1.findings.direct.999999" ]] && echo yes || echo no) $([[ -e "${Q}/b1.findings.claimed.t9" ]] && echo yes || echo no)"

fresh; state idle
mkdir -p "${Q}"; printf 'b1 w:9 conductor\nfix round A\n' > "${Q}/b1.findings.sending.t1"   # on its way, as the check takes it
check "findings told at once while a queued one is on its way: sent" "told b1 rc=0" "$(tell "fix round B")"
check "the queued one's delivery, after them: sends nothing" "replaced: b1's queued findings tell, by a newer one; not sent rc=0" \
  "$(VIA="w:9 conductor t1" tell "fix round A")"
check "the queued one's delivery, after them: one prompt, the newer, one round" "1 yes no 1" \
  "$(prompts) $(sent "fix round B") $(sent "fix round A") $(rounds)"
check "the queued one's delivery, after them: logged replaced, not ok" "ok|replaced: b1's queued findings tell, by a newer one; not sent" "$(outcomes)"
fresh; state busy
mkdir -p "${Q}"; printf 'b1 w:9 conductor\nfix round left\n' > "${Q}/b1.findings.sending.t0"   # a check died sending it
KIND=nudge tell "carry on" >/dev/null   # the next queued tell starts a check
state idle; settle
check "a tell a dead check left on its way: the next check sends it, then the rest" "2 yes yes" \
  "$(prompts) $(sent "fix round left") $(sent "carry on")"

fresh; state busy
mkdir -p "${Q}"; printf 'b1 w:9 conductor 1700000000000000000\nfix round A\n' > "${Q}/b1.findings.sending.t1"   # its line's fourth word: when it read the state
check "a queued tell's delivery that finds the builder busy again: sends nothing" "${QUEUED} rc=0 0" "$(VIA="w:9 conductor t1" tell "fix round A") $(prompts)"
check "a queued tell's delivery that finds the builder busy again: leaves it on its way, for its check to put back" yes \
  "$([[ -e "${Q}/b1.findings.sending.t1" && ! -e "${Q}/b1.findings" ]] && echo yes || echo no)"
state idle
check "a queued tell's delivery that claims it: sent, from the sender that queued it" "told b1 rc=0 1 yes" \
  "$(VIA="w:9 review t1" tell "fix round A") $(prompts) $(sent "From the review agent:")"
check "a queued tell's delivery that claims it: records its time as the last of its kind that went" 1700000000000000000 "$(cat "${Q}/b1.findings.sent" 2>/dev/null)"

fresh; state idle   # two checks overlap: a stalled one's delivery (t1) after a newer tell went on its way (t2)
mkdir -p "${Q}"; printf 'b1 w:9 conductor\nfix round newer\n' > "${Q}/b1.findings.sending.t2"
check "a delivery whose tell another check's newer one replaced: sends nothing, leaves the newer on its way" \
  "replaced: b1's queued findings tell, by a newer one; not sent rc=0 0 yes" \
  "$(VIA="w:9 conductor t1" tell "fix round older") $(prompts) $([[ -e "${Q}/b1.findings.sending.t2" ]] && echo yes || echo no)"

fresh; state busy
tell "fix round one" >/dev/null
state idle -; settle
check "a queued tell to a builder whose pane closed: sent to no pane" 0 "$(prompts)"
out="$(lead)"
# alert <wait --lead's output> — yes when it is the one line for b1's dropped findings (its drop time aside).
alert() { [[ "$1" == "tell undelivered: b1 findings at "*" (b1 is no longer in pane w:9), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" && "$1" != *$'\n'* ]] && echo yes || echo "no: $1"; }
check "a queued tell to a builder whose pane closed: wait --lead prints its line for the lead" yes "$(alert "${out}")"
check "a queued tell to a builder whose pane closed: its text is kept for the lead" "fix round one" "$(cat "${U}.md" 2>/dev/null)"
check "a queued tell to a builder whose pane closed: logged undelivered, no round" "${QUEUED}|undelivered: b1 is no longer in pane w:9|0" "$(outcomes)|$(rounds)"
state busy; tell "fix round two" >/dev/null; state idle -; settle   # dropped the same way, after the lead saw the first
check "a second drop of the kind, for the same reason, wakes the lead again with its text" "yes|fix round two" "$(alert "$(lead)")|$(cat "${U}.md" 2>/dev/null)"

fresh; state busy
tell "fix round one" >/dev/null
state idle w:10; settle   # a new b1, idle in another pane
check "a queued tell to a builder whose name a new pane holds: not sent to that pane" 0 "$(prompts)"
check "a queued tell to a builder whose name a new pane holds: wait --lead prints its line" yes "$(alert "$(lead)")"

# A queued delivery whose pane check passed goes to that pane (TELL_PANE), even when a new b1 holds the
# name by the time it prompts (${ROOT}/movepane: herdr lists b1 in w:10 after the delivery's own read):
# never to whatever pane the name points at then.
fresh; state idle; mkdir -p "${Q}"
printf 'b1 w:9 conductor\nfix round pinned\n' > "${Q}/b1.findings.sending.t1"   # on its way, as the check takes it
touch "${ROOT}/movepane"
out="$(VIA="w:9 conductor t1" tell "fix round pinned")"
check "a queued delivery prompts the pane its check read, not a new pane that took the name meanwhile" "told b1 rc=0|w:10 idle|1 0" \
  "${out}|$(cut -d' ' -f2- "${ROOT}/agents")|$(grep -c '^agent prompt w:9 ' "${ROOT}/keys.log" || true) $(grep -c '^agent prompt w:10 ' "${ROOT}/keys.log" || true)"
rm -f "${ROOT}/movepane"


[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
