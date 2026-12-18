#!/usr/bin/env bash
# tell_lock_test.sh — swarm.sh tell against the locks made as note_lock makes them: a mkdir of
# .swarm/tells/<name>.lock or .swarm/inbox/<conductor>.lock, which is how an older version's session
# takes them, so the port must keep that protocol. A findings tell to a busy builder waits note_lock's
# 5 s for its queue's lock, then dies with `its queue's lock (...) is held; tell it again`, logged as
# its line, and queues nothing. A tell sent at once to an idle builder that cannot take the lock to
# replace a queued one dies with tell_unqueue's line, sends nothing and keeps the queued one. A note
# lands in the conductor's inbox and warns `was not prompted to read its inbox (<base>.lock is held)`.
# A lock older than a minute (a killed tell's) is cleared, and the tell goes. herdr and claude are
# stubs on PATH (tell_queue_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # tell_queue_fixture.sh runs SWARM, and sets Q, LOG and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
p="${ROOT}/proj"; Q="${p}/.swarm/tells"
trap 'rm -rf "${Q}"/*.lock; drain; stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
# shellcheck source=tell_queue_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/tell_queue_fixture.sh"

# timed <command...> — run it, then print its output and the whole seconds it took.
timed() { local t0 out; t0="$(date +%s)"; out="$("$@")"; printf '%s|%s' "${out}" "$(( $(date +%s) - t0 ))"; }

fresh; state busy; mkdir -p "${Q}/b1.lock"   # another tell holds the queue's lock
out="$(timed tell "fix round busy")"; rmdir "${Q}/b1.lock"
LINE="tell: b1 is busy, and its queue's lock (${Q}/b1.lock) is held; tell it again"
check "findings to a busy builder while its queue's lock is held: waits note_lock's 5 s, then dies with the lock's line" yes \
  "$([[ "${out%|*}" == *"${LINE}"*"rc=1" ]] && (( ${out##*|} >= 4 )) && echo yes || echo "no (${out})")"
check "findings to a busy builder while its queue's lock is held: its line logged, nothing queued or sent" "${LINE}|no|0" \
  "$(outcomes)|$([[ -e "${Q}/b1.findings" ]] && echo yes || echo no)|$(prompts)"

fresh; state idle; mkdir -p "${Q}/b1.lock"; printf 'b1 w:9 conductor\nfix round A\n' > "${Q}/b1.findings"
out="$(tell "fix round B")"; rmdir "${Q}/b1.lock"
check "findings told at once while the queue's lock is held: dies with tell_unqueue's line, nothing sent, the queued one kept" "yes|0|fix round A" \
  "$([[ "${out}" == *"tell: b1 was not told: its queue's lock (${Q}/b1.lock) could not be taken, so a findings tell queued earlier could not be replaced; tell it again"*"rc=1" ]] && echo yes || echo "no (${out})")|$(prompts)|$(tail -n +2 "${Q}/b1.findings")"

fresh; state idle; mkdir -p "${Q}/b1.lock"; touch -t 202001010000 "${Q}/b1.lock"   # left by a killed tell
out="$(tell "fix round stale")"
check "a queue lock over a minute old: cleared, and the tell goes" "yes|1|no" \
  "$([[ "${out}" == *"rc=0" ]] && echo yes || echo "no (${out})")|$(prompts)|$([[ -e "${Q}/b1.lock" ]] && echo yes || echo no)"

# A note to conduct-e, idle by herdr's list (no session on record): its inbox lock held, it lands and warns.
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e.md"
echo "w:7 conduct-e" > "${p}/.swarm/state/tab"   # its pane, as start_agent records one
BASE="${p}/.swarm/inbox/conduct-e"
note() { echo "$1" > "${ROOT}/note"; (cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=1 PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tell conduct-e note "${ROOT}/note" 2>&1) || true; }
fresh; echo "conduct-e w:7 idle" > "${ROOT}/agents"; rm -rf "${p}/.swarm/inbox"; mkdir -p "${BASE}.lock"   # another tell holds it
out="$(note "start s2 first")"; rmdir "${BASE}.lock"
check "a note while the inbox lock is held: lands, warns that the lock is held, no prompt" "yes|1|0" \
  "$([[ "${out}" == *"warning: conduct-e was not prompted to read its inbox (${BASE}.lock is held)"* ]] && echo yes || echo "no (${out})")|$(grep -c '^start s2 first$' "${BASE}.md" || true)|$(prompts)"
rm -rf "${p}/.swarm/inbox"; mkdir -p "${BASE}.lock"; touch -t 202001010000 "${BASE}.lock"   # left by a killed tell
out="$(note "start s3 first")"
check "an inbox lock over a minute old: cleared, and the note prompts" "noted conduct-e, and prompted it to read its inbox now|1|no" \
  "${out}|$(prompts)|$([[ -e "${BASE}.lock" ]] && echo yes || echo no)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
