#!/usr/bin/env bash
# tell_queue_reach_test.sh — tell_queue_test.sh's other cases. Five looks in a row while herdr's list
# fails hand a queued tell to the lead, counted afresh by each check. Queued findings due a step-up or a
# top-rung hold while the story's lock is held go back in the queue; with no lock held, a top-rung hold
# takes them into its block and kept file, never sent nor handed to the lead. A check (swarm.sh
# _tell-queue-check) puts a tell left on its way back once: under the queue's lock when it is free, and with another
# caller's lock held all the same, leaving that lock; never over a newer one. One herdr sent but never
# showed taken up (${ROOT}/nosend: no status in its reply, idle on every read) is not to be sent again
# as findings: its line says it may have arrived, and it counts as one round. One herdr refused as
# blocked before sending anything (${ROOT}/blocked), whose pane then could not be read, was never sent:
# its line says to send it again. A builder at its prompt with a background shell (busy, its turn over)
# gets its queued tell; mid-turn it waits. A queued tell whose check died goes to the lead through wait
# --lead, and so does one whose delivery failed before claiming it three times (${ROOT}/childfail). One
# a newer tell replaced on its way while its delivery failed before claiming it (${ROOT}/childreplace)
# goes nowhere. The check is its own process, so wait --lead's resend pass still reads the pane of an
# agent a tell waits for. With goal on, findings delivered whose goal then failed (${ROOT}/goalwait)
# count one round, and the lead is told not to send them again. A tell to an agent with no pane, or
# whose session has ended, is refused once as could not reach, naming its exit by role (a builder's
# no-agent:, a review agent's no-review:, a conductor's no conductor started:, any other agent's
# starting command), and its pane first while that is open; a note to a gone conductor too. One while
# herdr cannot list its agents, or lists none, is refused as one to send again. A queued tell to a
# builder whose session ended reaches the lead once over three wait --lead polls. herdr and claude are
# stubs on PATH (tell_queue_fixture.sh).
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

# With the ladder on, the next findings round is a step-up's (round 3 of the build, sonnet,opus,fable)
# or a top-rung hold's (round 2 on the top rung: b1 runs opus, sonnet,opus), and a step-up, restart or
# hold of b1 holds the story's lock: the queued findings go back in the queue, never to the lead,
# until the lock is gone.
for how in "a step-up:sonnet,opus,fable:2" "a top-rung hold:sonnet,opus:1"; do
  what="${how%%:*}" ladder="${how#*:}" prior="${how##*:}" ladder="${ladder%:*}"
  fresh; state busy
  echo "escalate_ladder = ${ladder}" > "${p}/.claude/swarm/config"
  for ((r = 1; r <= prior; r++)); do printf '2026-10-27T09:0%s:00Z\ttell:findings\tb1\t-\tok\n' "${r}" >> "${p}/.swarm/events.tsv"; done
  mkdir -p "${p}/.swarm/locks/step-up-b1"; echo "$$" > "${p}/.swarm/locks/step-up-b1/pid"
  tell "fix round three" >/dev/null
  state idle
  # Its delivery meets the lock (its tell's own line says so), then the check puts it back or drops it.
  until_ok grep -q $'\ttell:findings\tb1\t.*of it is running' "${p}/.swarm/events.tsv" || true
  back_or_dropped() { [[ -e "${Q}/b1.findings" ]] || compgen -G "${Q}/*.undelivered" >/dev/null; }
  until_ok back_or_dropped || true
  check "queued findings due ${what} while the story's lock is held: not sent, queued again, no line for the lead" "0 yes no" \
    "$(prompts) $([[ -e "${Q}/b1.findings" ]] && echo yes || echo no) $(compgen -G "${Q}/*.undelivered" >/dev/null && echo yes || echo no)"
  : > "${p}/.claude/swarm/config"; rm -rf "${p}/.swarm/locks"; settle
  check "queued findings due ${what} while the story's lock was held: sent once it is gone" "1 yes" "$(prompts) $(sent "fix round three")"
done

# The same top-rung hold with no lock held and a story a step-up could run on (ready, kind: code, a
# worktree, gh listing no PR on story/b1): the hold takes the queued findings. They go into its block and
# its kept file, are never sent, and nothing is left queued or handed to the lead.
fresh; state busy
echo "escalate_ladder = sonnet,opus" > "${p}/.claude/swarm/config"
printf '2026-10-27T09:01:00Z\ttell:findings\tb1\t-\tok\n' > "${p}/.swarm/events.tsv"
printf -- '---\nkind: code\nstatus: ready\n---\n' > "${p}/docs/stories/b1.md"
mkdir -p "${ROOT}/proj-wt/b1"; git -C "${p}" remote add origin https://github.com/o/proj.git
# shellcheck disable=SC2016 # the stub's own shell expands $*
printf '#!/bin/sh\ncase "$*" in "pr list"*"--state all"*) echo "[]" ;; *) exit 1 ;; esac\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"
# Queued first: a hold run on the tell sent at once would leave this case no queue path to check.
check "findings due a top-rung hold, told to a busy builder: queued, exit 0" "${QUEUED} rc=0" "$(tell "fix round held")"
state idle; settle
# Its claim leaves b1.findings.sent (when it went), and nothing else of the tell: not queued, on its way,
# claimed or undelivered.
check "queued findings a top-rung hold takes: not sent, nothing left queued, no line for the lead" "0|b1.findings.sent" \
  "$(prompts)|$(cd "${Q}" 2>/dev/null && compgen -G 'b1.findings*' | tr '\n' ' ' | sed 's/ $//' || true)"
# The hold's own record: its held line, and the story's board state (kind: lead, held_for: top-rung).
S="${p}/.swarm/board-state/stories/b1"
check "queued findings a top-rung hold takes: in its block and its kept file, the story held for the lead" \
  "yes|fix round held|held ok (top-rung: findings round 2 on opus)|lead top-rung" \
  "$(grep -qx 'fix round held' "${p}/.swarm/escalated/b1" 2>/dev/null && echo yes || echo no)|$(cat "${p}/.swarm/briefs/b1.held-findings.md" 2>/dev/null)|$(awk -F'\t' "${EVENT_AWK}"' $2 == "held" && $3 == "b1" { print $2, outcome($5) }' "${p}/.swarm/events.tsv")|$(awk '/^kind:/ { k = $2 } /^held_for:/ { h = $2 } END { print k, h }' "${S}" 2>/dev/null)"
: > "${p}/.claude/swarm/config"; git -C "${p}" remote remove origin
rm -rf "${ROOT}/bin/gh" "${ROOT}/proj-wt" "${p}/docs/stories/b1.md" "${p}/.swarm/escalated" "${p}/.swarm/briefs" "${p}/.swarm/board-state"

# tell_requeue, driven from outside: a check (swarm.sh _tell-queue-check b1 t9, its token in b1.later)
# finds a tell left on its way (.sending.t5) and puts it back in the queue under its name, keeping its
# age, before it reads herdr's list (b1 busy, so nothing is sent). With the lock free it takes it for the
# move (an mv stub first on the check's PATH logs to ${ROOT}/mv.log whether b1.lock was there when the
# put-back's mv ran) and lets it go after. With another caller's lock held (made
# as note_lock makes it) it puts the tell back all the same, after note_lock's wait, and leaves that lock
# as it was. A newer tell queued meanwhile is kept, never overwritten (mv -n): the tell is not doubled.
mkdir -p "${ROOT}/mvbin"
printf '#!/bin/sh\ncase "$*" in *.sending.t5*) if [ -d "%s/b1.lock" ]; then echo locked; else echo unlocked; fi >> "%s/mv.log" ;; esac\nexec %s "$@"\n' \
  "${Q}" "${ROOT}" "$(command -v mv)" > "${ROOT}/mvbin/mv"
chmod +x "${ROOT}/mvbin/mv"
# requeue — seed b1.later and a .sending.t5 dated 2020 (its age, also on ${ROOT}/aged), run the check
# in the background and wait (60 s at most) until the .sending is gone.
requeue() {
  mkdir -p "${Q}"; echo "$(date +%s) t9 -" > "${Q}/b1.later"; : > "${ROOT}/mv.log"
  printf 'b1 w:9 conductor\nfix round back\n' > "${Q}/b1.findings.sending.t5"
  touch -t 202001010000 "${Q}/b1.findings.sending.t5" "${ROOT}/aged"
  (cd "${p}" && exec env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=1 PATH="${ROOT}/mvbin:${ROOT}/bin:${PATH}" \
    bash "${SWARM}" _tell-queue-check b1 t9 </dev/null >/dev/null 2>&1) &
  CHECK=$!
  until_ok test ! -e "${Q}/b1.findings.sending.t5" || true
}
# stop_check — end the check: with the queue's lock taken, remove its b1.later (its next look then ends
# it), and wait for it, so no look holds the lock when the case reads the queue.
stop_check() {
  until_ok mkdir "${Q}/b1.lock" 2>/dev/null || true
  rm -f "${Q}/b1.later"; rmdir "${Q}/b1.lock"
  wait "${CHECK}" || true
}
# requeued — the queue's findings entries, the text of b1.findings, whether it kept the age the .sending
# had, and whether b1.lock is there.
requeued() {
  local aged=no
  [[ "${Q}/b1.findings" -nt "${ROOT}/aged" || "${Q}/b1.findings" -ot "${ROOT}/aged" ]] || aged=yes
  echo "$(cd "${Q}" && compgen -G 'b1.findings*' | tr '\n' ' ')|$(tail -n +2 "${Q}/b1.findings" 2>/dev/null)|${aged}|$([[ -d "${Q}/b1.lock" ]] && echo locked || echo free)"
}
fresh; state busy
requeue; stop_check
check "a check that finds a tell left on its way, the queue's lock free: puts it back once under its name, its age kept, under the lock, then lets it go" \
  "b1.findings |fix round back|yes|free|locked" "$(requeued)|$(cat "${ROOT}/mv.log")"
fresh; state busy; mkdir -p "${Q}/b1.lock"; touch -r "${Q}/b1.lock" "${ROOT}/lockmade"
requeue   # another caller holds the lock past note_lock's wait
check "a check that finds a tell left on its way, another caller's lock held: puts it back once all the same, that lock left as it was" \
  "b1.findings |fix round back|yes|locked|yes" \
  "$(requeued)|$([[ "${Q}/b1.lock" -nt "${ROOT}/lockmade" || "${Q}/b1.lock" -ot "${ROOT}/lockmade" ]] && echo no || echo yes)"
rmdir "${Q}/b1.lock"; stop_check
fresh; state busy; mkdir -p "${Q}"
printf 'b1 w:9 conductor\nfix round newer\n' > "${Q}/b1.findings"
requeue; stop_check
check "a check that finds a tell left on its way, a newer one queued meanwhile: keeps the newer, the older not put back over it or left on its way" \
  "b1.findings |fix round newer|no|free" "$(requeued)"

fresh; state busy
tell "fix round one" >/dev/null
touch "${ROOT}/nosend"; state idle; settle; rm -f "${ROOT}/nosend"   # herdr sends it, and no turn ever shows
check "a queued findings tell herdr sent and never showed taken up: sent twice, as any tell, and one round" "2 1" "$(prompts) $(rounds)"
check "a queued findings tell herdr sent and never showed taken up: its one round's line carries verdict=findings" 1 "$(verdicts)"
check "a queued findings tell herdr sent and never showed taken up: wait --lead says it may have arrived, never to send it as findings again" yes \
  "$(grep -qF "herdr sent it the brief twice" <<< "$(lead)" && grep -qF "exit: it may have arrived, so do as that says and never send it again as findings; then rm ${U} ${U}.md" "${U}" && echo yes || echo no)"

# A queued delivery herdr refuses as blocked before sending anything, whose pane then cannot be read
# (the stub's read prints nothing): herdr sent nothing, so the lead is told to send it again if it
# still applies, not that it may have arrived.
fresh; state busy
tell "fix round blocked" >/dev/null
touch "${ROOT}/blocked"; state idle; settle; rm -f "${ROOT}/blocked"
check "a queued tell herdr refused as blocked before sending it, its pane unreadable: to the lead as never sent, to send again" "yes|fix round blocked|0" \
  "$([[ "$(lead)" == "tell undelivered: b1 findings at "*"(b1: herdr did not send it the brief: it is blocked on a question (agent_blocked); answer it, see herdr agent read b1; its pane could not be read), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" ]] && echo yes || echo no)|$(cat "${U}.md" 2>/dev/null)|$(rounds)"
check "a queued findings tell herdr never sent counts no round: no line carries verdict=findings" 0 "$(verdicts)"

# A builder at its prompt with a test running in the background: Claude Code lists it busy, its session
# log ends on the reply that ended its turn. Mid-turn (its log ends on a prompt) the tell waits.
fresh; state busy
printf '%s\n' '{"type":"user","message":{"content":"run the tests in the background"}}' > "${LOG}"
tell "fix round background" >/dev/null
sleep 2.5   # a look or two mid-turn
check "a builder busy mid-turn: its queued tell waits" 0 "$(prompts)"
printf '%s\n' '{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"The tests run in the background."}]}}' >> "${LOG}"
settle
check "a builder at its prompt with a background shell (busy, its turn over): gets the queued tell" "1 yes" "$(prompts) $(sent "fix round background")"

# A check that dies (its pane closed, a restart, an update) leaves its queued tell to wait --lead.
fresh; state busy
tell "fix round stranded" >/dev/null
read -r _ _ pid < "${Q}/b1.later"
dead() { ! kill -0 "$1" 2>/dev/null; }
kill -9 "${pid}" 2>/dev/null; until_ok dead "${pid}" || true
out="$(lead)"
check "a queued tell whose check died: wait --lead hands it to the lead, never sent" "yes|fix round stranded|no|0" \
  "$([[ "${out}" == "tell undelivered: b1 findings at "*" (its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" ]] && echo yes || echo "no: ${out}")|$(cat "${U}.md" 2>/dev/null)|$([[ -e "${Q}/b1.findings" ]] && echo yes || echo no)|$(prompts)"

# A tell a delivery claimed (.claimed.<token>) whose check then stopped: wait --lead hands it to the lead as
# one that may have arrived, never to be sent again.
fresh; state busy
mkdir -p "${Q}"; printf 'b1 w:9 conductor\nfix round claimed\n' > "${Q}/b1.findings.claimed.t3"   # no check holds .later
check "a tell claimed when its check stopped: wait --lead says it may have arrived, never to send it again" "yes|fix round claimed" \
  "$([[ "$(lead)" == "tell undelivered: b1 findings at "*" (its check stopped while a delivery of it ran, so b1 may or may not have the brief), exit: it may have arrived, so do as that says and never send it again as findings; then rm ${U} ${U}.md" ]] && echo yes || echo no)|$(cat "${U}.md" 2>/dev/null)"

# The same with a newer tell queued behind the claimed one: the lead has one line per kind, and it is the
# newer's, never sent, not the older's over it.
fresh; state busy
mkdir -p "${Q}"; printf 'b1 w:9 conductor\nfix round claimed older\n' > "${Q}/b1.findings.claimed.t3"; printf 'b1 w:9 conductor\nfix round newer queued\n' > "${Q}/b1.findings"
check "a stopped check's claimed tell with a newer one queued behind it: the lead sees the newer, never sent" "yes|fix round newer queued" \
  "$([[ "$(lead)" == "tell undelivered: b1 findings at "*" (its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" ]] && echo yes || echo no)|$(cat "${U}.md" 2>/dev/null)"

# herdr giving the check no agent list look after look: after TELL_LIST_TRIES (5) looks in a row it hands
# the tell to the lead, never sent.
fresh; state busy
tell "fix round no list" >/dev/null
touch "${ROOT}/listfail"; settle; rm -f "${ROOT}/listfail"
check "a queued tell whose check never gets an agent list: to the lead after five looks, never sent" "yes|fix round no list|no|0" \
  "$([[ "$(lead)" == "tell undelivered: b1 findings at "*" (herdr gave its check no agent list for 5 looks in a row, so it was never sent), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" ]] && echo yes || echo no)|$(cat "${U}.md" 2>/dev/null)|$([[ -e "${Q}/b1.findings" ]] && echo yes || echo no)|$(prompts)"

# Each check counts those looks afresh: a count a check that ended left behind (its queue emptied
# before a look got a list) does not hand the next check's tell to the lead short of five.
fresh; state busy
mkdir -p "${Q}"; echo 4 > "${Q}/b1.listfail"   # left by a check that ended one look short of five
tell "fix round fresh count" >/dev/null
touch "${ROOT}/listfail"; sleep 2.5; rm -f "${ROOT}/listfail"   # a look or two with no list: five with the count left, else one or two
state idle; settle
check "a new check counts looks with no agent list afresh: a count a check that ended left does not hand its tell to the lead" "1 yes no" \
  "$(prompts) $(sent "fix round fresh count") $(compgen -G "${Q}/*.undelivered" >/dev/null && echo yes || echo no)"

# A delivery whose own tell fails before it claims the tell (here herdr cannot list its agents for it)
# puts it back, TELL_QUEUE_TRIES (3) times, then hands it to the lead.
fresh; state busy
tell "fix round unreachable" >/dev/null
touch "${ROOT}/childfail"; state idle; settle; rm -f "${ROOT}/childfail"
check "a queued tell whose delivery fails before claiming it: three tries, then to the lead, never sent" "3|yes|0" \
  "$(no_version < "${p}/.swarm/events.tsv" | awk -F'\t' '$2 == "tell:findings" && $3 == "b1" && $5 == "tell: b1 was not told: herdr could not list its agents; tell it again" { n++ } END { print n + 0 }')|$([[ "$(lead)" == "tell undelivered: b1 findings at "*"; its delivery failed before sending it 3 times), exit: if it still applies, swarm.sh tell b1 findings ${U}.md; then rm ${U} ${U}.md" ]] && echo yes || echo no)|$(prompts)"

# A delivery that fails before claiming its tell while a newer tell replaces it on its way
# (${ROOT}/childreplace): nothing goes to the lead, so the older findings are never offered again.
fresh; state busy
tell "fix round older" >/dev/null
touch "${ROOT}/childreplace"; state idle; settle; rm -f "${ROOT}/childreplace"
check "a delivery that fails before claiming a tell a newer one replaced on its way: nothing to the lead, nothing sent" "no|0" \
  "$(compgen -G "${Q}/*.undelivered" >/dev/null && echo yes || echo no)|$(prompts)"

# The check is its own process (swarm.sh _tell-queue-check), so wait --lead's resend pass still reads the
# pane of an agent herdr lists idle while a tell waits for it (its session busy).
fresh; state busy
printf '2026-10-27T09:00:00Z\tstory\tb1\t-\tok\n' > "${p}/.swarm/events.tsv"   # its brief went in
tell "fix round later" >/dev/null
echo "b1 w:9 idle" > "${ROOT}/agents"   # herdr: idle; its session: busy
lead >/dev/null
check "a tell queued for an agent: wait --lead's resend pass still reads its pane" yes \
  "$(grep -q '^lead | agent read w:9' "${ROOT}/reads.log" && echo yes || echo no)"

# With goal on, queued findings that reach the builder and then hit a goal failure count as a round, and
# the lead is told they were delivered, never to send them again.
fresh; state busy; echo "goal = 4" > "${p}/.claude/swarm/config"
tell "fix round goal" >/dev/null
touch "${ROOT}/goalwait"; state idle; settle; rm -f "${ROOT}/goalwait"; : > "${p}/.claude/swarm/config"
check "queued findings delivered whose goal then failed: one prompt, one round, and the lead told not to resend" "1 1 yes" \
  "$(prompts) $(rounds) $([[ "$(lead)" == "tell goal failed: b1 findings at "*" (b1: the findings were delivered, but its builder is waiting on permission prompt, so no /goal was sent"*"), exit: the findings were delivered and count as a round, and only their goal failed, so never send them again; then rm ${U} ${U}.md" ]] && echo yes || echo no)"

# A tell to an agent with no pane, or whose session has ended (gone), is refused once as could not
# reach, naming its exit by its role: a story's builder's wait --lead no-agent: line, a review agent's
# no-review: line, a conductor's next no conductor started: line, and for any other agent (skeptic-e1)
# the command that started it. A note to a conductor whose pane is open and whose session is gone is
# refused too, and its inbox stays empty. review-x is a story's builder (its agents.tsv role and story
# file), whatever its name says; conduct-e2 has no agents.tsv line, so its name decides. herdr lists
# another project's agent meanwhile: a list with no agents at all proves nothing.
printf '2026-10-27\treview\treview-b1\tclaude\topus\thigh\tsr\n2026-10-27\tconduct\tconduct-e1\tclaude\topus\thigh\tsc\n2026-10-27\tcode\treview-x\tclaude\topus\thigh\tsx\n2026-10-27\tskeptic\tskeptic-e1\tclaude\topus\thigh\tsk\n' >> "${p}/.swarm/agents.tsv"
printf 'w:11 review-b1\nw:12 conduct-e1\nw:13 review-x\nw:14 conduct-e2\nw:15 skeptic-e1\n' > "${p}/.swarm/state/e1"
printf -- '---\nstatus: ready\n---\n' > "${p}/docs/stories/b1.md"; cp "${p}/docs/stories/b1.md" "${p}/docs/stories/review-x.md"
# tell_to <name> <kind> — tell <name> <kind> a file; its output, then `rc=<exit>`.
tell_to() {
  local rc=0 out m
  m="$(mktemp "${ROOT}/msg.XXXXXX")"; echo "look again" > "${m}"
  out="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tell "$1" "$2" "${m}" 2>&1)" || rc=$?
  printf '%s rc=%s' "${out}" "${rc}"
}
# told <name> <kind> — each tell:<kind> outcome events.tsv logged for <name>, without its tail, joined by |.
told() { awk -F'\t' -v c="tell:$2" -v n="$1" "${EVENT_AWK}"' $2 == c && $3 == n { printf "%s%s", (k++ ? "|" : ""), outcome($5) }' "${p}/.swarm/events.tsv" 2>/dev/null; }
FINAL="this refusal is final, so do not tell it again"
NOAGENT="swarm.sh wait --lead's no-agent: line names its exit"
NOREVIEW="swarm.sh wait --lead's no-review: line names its exit"
NOCOND="swarm.sh next starts a new conductor, or its no conductor started: line says why not"
OTHER="it is no story's builder, review agent or conductor, so no swarm.sh line names its exit: start it again with the command that started it, or tell the user"
NOPANE="no agent this project started holds the name"
GONE="its Claude session has ended (gone)"
for c in "b1 findings ${NOAGENT}" "review-b1 nudge ${NOREVIEW}" "conduct-e1 note ${NOCOND}" "review-x nudge ${NOAGENT}" "conduct-e2 note ${NOCOND}" "skeptic-e1 nudge ${OTHER}"; do
  read -r who kind exit <<< "${c}"
  fresh; echo '[]' > "${ROOT}/claude.json"; echo "other w:99 idle" > "${ROOT}/agents"   # no pane of this project's holds it
  check "a ${kind} tell to ${who} with no pane: one could-not-reach refusal naming its exit, exit 1" \
    "swarm: could not reach ${who}: ${NOPANE}; ${FINAL}: ${exit} rc=1" "$(tell_to "${who}" "${kind}")"
  check "a ${kind} tell to ${who} with no pane: one tell:${kind} event, the refusal" \
    "could not reach ${who}: ${NOPANE}; ${FINAL}: ${exit}" "$(told "${who}" "${kind}")"
done
for c in "b1 w:9 findings ${NOAGENT}" "review-b1 w:11 nudge ${NOREVIEW}" "conduct-e1 w:12 note ${NOCOND}" "skeptic-e1 w:15 nudge ${OTHER}"; do
  read -r who pane kind exit <<< "${c}"
  fresh; echo '[]' > "${ROOT}/claude.json"; echo "${who} ${pane} idle" > "${ROOT}/agents"   # its pane open, its session gone
  open="its pane ${pane} is still open: read it (herdr agent read ${who}) and close it; after that, ${exit}"
  check "a ${kind} tell to ${who}, its session gone: one could-not-reach refusal naming its open pane, then its exit, exit 1" \
    "swarm: could not reach ${who}: ${GONE}; ${FINAL}: ${open} rc=1" "$(tell_to "${who}" "${kind}")"
  check "a ${kind} tell to ${who}, its session gone: one tell:${kind} event, the refusal, no ok, nothing sent" \
    "could not reach ${who}: ${GONE}; ${FINAL}: ${open}|0" "$(told "${who}" "${kind}")|$(prompts)"
done
check "a note to a conductor whose session is gone: its inbox gets nothing" no \
  "$(compgen -G "${p}/.swarm/inbox/*" >/dev/null && echo yes || echo no)"
rm -f "${p}/docs/stories/b1.md" "${p}/docs/stories/review-x.md"
AGAIN="swarm: tell: b1 was not told: herdr could not list its agents; tell it again rc=1"
fresh; state idle; touch "${ROOT}/listfail"
check "a tell while herdr cannot list its agents: refused as one to send again, never as could not reach" \
  "${AGAIN}|0" "$(tell_to b1 findings)|$(prompts)"
rm -f "${ROOT}/listfail"
fresh; state idle -
check "a tell while herdr lists no agents at all: refused as one to send again, never as could not reach" \
  "${AGAIN}|0" "$(tell_to b1 findings)|$(prompts)"
fresh; state busy
check "a tell to a live busy builder: queued, exit 0, no refusal logged" "${QUEUED} rc=0|${QUEUED}" "$(tell "fix round live")|$(told b1 findings)"

# A queued findings tell whose builder's session then ends goes to the lead once: three wait --lead
# polls print one tell undelivered: line, and log no further tell:findings line after the first.
fresh; state busy
tell "fix round gone" >/dev/null
echo '[]' > "${ROOT}/claude.json"; echo "b1 w:9 idle" > "${ROOT}/agents"; settle
polls="$(lead)"; n1="$(told b1 findings | tr '|' '\n' | grep -c . || true)"
polls="${polls}"$'\n'"$(lead)"$'\n'"$(lead)"; n3="$(told b1 findings | tr '|' '\n' | grep -c . || true)"
check "a queued tell to a builder whose session ended: three wait --lead polls, one tell undelivered: line, no new tell:findings line" \
  "1 ${n1}" "$(grep -c '^tell undelivered: b1 findings ' <<< "${polls}" || true) ${n3}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
