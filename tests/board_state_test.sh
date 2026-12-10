#!/usr/bin/env bash
# board_state_test.sh — the front-matter keys swarm.sh writes (SET_FM_KEYS) go to .swarm/board-state/,
# never to a tracked story or epic file, and every reader takes them from there first: review leaves
# git status clean while next and status show the story in review; a story lead_block hands on is
# refused as kind: lead though its file says kind: code; merge holds a costs: money story whose prs:
# is only in state; an epic and a story with one slug keep separate state; a later commit to a key
# wins over its state line; a failed state write fails the command; a tab record named board is no
# clash; review and unblock write an item's keys in one write; two writers to one item keep both keys,
# and a lock left behind stops a write; touches_rows (_touches-rows) compares a value with a trailing space as
# state_value does; a state directory that cannot be written and a state file that cannot be read
# each stop the command, naming the file; story refuses a story whose file in the main checkout has an
# edit origin lacks (uncommitted, staged or in a local commit), and starts one only behind origin, one
# whose edit origin has, one whose edit is to swarm.sh's own keys, one in a sibling repo and an
# untracked one. gh is a stub on PATH that logs every call to gh.log: pr
# view answers the state in ${ROOT}/pr-<n> (OPEN without one) and a head. mv is a wrapper that, on a
# board-state path, waits 0.5s while ${ROOT}/mv.slow exists, and fails while ${ROOT}/mv.fail exists,
# after the number of moves it holds. Only the cases no fault from outside can make use it: one write
# for several keys, and two writers overlapping.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
TEST_PATH="${PATH}"   # the test's own PATH, for st: read here, before bs exports one in its subshell
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; ST="${P}/.swarm/board-state"; U=https://github.com/o/r/pull
H=1111111111111111111111111111111111111111
mkdir -p "${P}/.claude/swarm" "${P}/board/stories" "${P}/board/epics" "${ROOT}/bin"
printf 'board_dir = board\nmerge = agent\n' > "${P}/.claude/swarm/config"
echo .swarm/ > "${P}/.gitignore"
item() { { echo ---; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $2"; } > "${P}/board/$1/$2.md"; }
# commit — commit every board file, so git status starts clean.
commit() { git -C "${P}" -c user.name=t -c user.email=t@t add -A; git -C "${P}" -c user.name=t -c user.email=t@t commit -qm "$1"; }
git -C "${P}" init -q -b main
item stories s "status: ready" "kind: code"
item epics same "status: review" "prs: ${U}/30"
commit init

printf '#!/usr/bin/env bash\nR="%s"; H="%s"\n' "${ROOT}" "${H}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${R}/gh.log"
case "$1 $2" in
  "pr view") n="${3##*/}"; printf '{"state":"%s","headRefOid":"%s","baseRefName":"main","changedFiles":1}\n' "$(cat "${R}/pr-${n}" 2>/dev/null || echo OPEN)" "${H}" ;;
  "pr list") echo '[]' ;;
  # reconcile's read of who closed a PR (_combined-into): no one named, so no comment counts.
  "api repos/"*/issues/*) echo '{"closed_by":null}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
# herdr: no agents, panes or tabs, so close finds no builder open.
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
esac
STUB
printf '#!/bin/sh\nR="%s"; MV="%s"\n' "${ROOT}" "$(command -v mv)" > "${ROOT}/bin/mv"
cat >> "${ROOT}/bin/mv" <<'STUB'
case "$*" in *board-state*)
  [ ! -e "${R}/mv.slow" ] || sleep 0.5
  if [ -e "${R}/mv.fail" ]; then n="$(cat "${R}/mv.fail")"; [ "${n:-0}" -gt 0 ] || exit 1; echo $((n - 1)) > "${R}/mv.fail"; fi ;;
esac
exec "${MV}" "$@"
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/mv"
# A tab record named board, as a story or epic slug of that name makes one in .swarm/state.
mkdir -p "${P}/.swarm/state"; echo "w:9 board" > "${P}/.swarm/state/board"

# sw [VAR=value]... <args> — swarm.sh outside herdr, unless VARs say otherwise, from the main
# checkout; sets rc, stdout and stderr in ${ROOT}/out.
sw() {
  local envs=()
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  rc=0
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 \
    SWARM_MERGE_READ_WAIT=0 ${envs[@]+"${envs[@]}"} bash "${SWARM}" "$@" > "${ROOT}/out" 2>&1) || rc=$?
}
lead() { sw HERDR_ENV=1 HERDR_PANE_ID=w:me "$@"; }
clean() { git -C "${P}" status --porcelain; }
# bs <function> <arg>... — a board.sh function on ${P}'s board, with the stubs on PATH, as swarm.sh runs it.
# A state write takes its lock through the binary (binary.sh's binary_run, make test's SWARMDEV_BIN), so
# bs sets what binary_run reads: the plugin root, no config keys and no die file.
# shellcheck source=/dev/null disable=SC2317,SC2329,SC2034   # die is board.sh's, called from there; binary_run reads the rest
bs() { (export PATH="${ROOT}/bin:${PATH}" BOARD="${P}/board" PROJECT_DIR="${P}"; die() { echo "swarm: $*" >&2; exit 1; }
  SWARM_HOME="${SWARM%/bin/swarm.sh}"; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0; DIE_FILE=""; DIE_LEVEL=-1
  . "${SWARM%/*}/lib/binary.sh"; . "${SWARM%/*}/lib/board.sh"; "$@"); }
v() { bs get_fm "${P}/board/stories/$1.md" "$2"; }   # <slug> <key>: as swarm.sh reads it

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
said() { grep -qF -- "$1" "${ROOT}/out"; }

# --- review writes status and prs to the story's state file, each with the file's value as its
# base; the tracked file is as committed, and the tab record named board is left alone.
sw review s "${U}/10"
is "review s beside a tab record named board: exits 0, git status clean" "0|" "${rc}|$(clean)"
is "review s: its state file holds status and prs, with their bases" "status: review|status@base: ready|prs: ${U}/10|prs@base:" \
  "$(paste -sd'|' - < "${ST}/stories/s")"
sw next
check "next lists s as awaiting your merge" said "awaiting your merge: s ${U}/10"
sw status
check "status lists s as awaiting your merge" said "awaiting your merge: s ${U}/10"

# --- A board PR then commits s as blocked: the file's value now differs from the base, so it wins.
perl -pi -e 's/^status: ready$/status: blocked/' "${P}/board/stories/s.md"; commit "s blocked"
sw status --all
is "a committed status: blocked wins over s's review in state" "yes|no" \
  "$(said 'blocked: s (' && echo yes)|$(said "awaiting your merge: s ${U}/10" && echo yes || echo no)"

# --- A costs: money story whose prs: is only in state: merge holds its PR (merge = agent).
item stories m "status: ready" "kind: code" "costs: money"
item stories c "status: ready" "kind: code"
item stories same "status: ready" "kind: code"
item stories s3 "status: ready" "kind: code"
commit more

# --- A state write that fails (s3's state folder cannot be written) fails review, and s3 is not in review.
chmod a-w "${ST}/stories"; sw review s3 "${U}/11"; chmod u+w "${ST}/stories"
is "review s3 with its state write failing: exits non-zero, no state file" "1|none" "${rc}|$([[ -e "${ST}/stories/s3" ]] && echo some || echo none)"

sw review m "${U}/20"
is "review m: prs: in state only, git status clean" "|${U}/20|" "$(sed -n 's/^prs: *//p' "${P}/board/stories/m.md")|$(sed -n 's/^prs: *//p' "${ST}/stories/m")|$(clean)"
: > "${ROOT}/gh.log"; sw merge --head "${H}" "${U}/20"
is "merge of m's PR: refused" 1 "${rc}"
check "merge of m's PR: held, m costs money" said "held: m costs money"
check "merge of m's PR: held before its checks are read, no pr merge" bash -c "! grep -qE '^(api|pr merge)' '${ROOT}/gh.log'"

# --- An epic and a story named same: review writes the story's state, reconcile the epic's.
sw review same "${U}/31"
echo CLOSED > "${ROOT}/pr-30"; sw reconcile
is "reconcile: exits 0, sends the epic back to ready" "0|yes" "${rc}|$(said 'back to ready: same' && echo yes)"
is "the story's state is review, the epic's ready" "review|ready" "$(sed -n 's/^status: //p' "${ST}/stories/same")|$(sed -n 's/^status: //p' "${ST}/epics/same")"
sw status
is "status: the story awaits your merge, the epic no longer does" "yes|no" \
  "$(said "awaiting your merge: same ${U}/31" && echo yes)|$(said 'awaiting your merge: epic same' && echo yes || echo no)"
is "after review, merge and reconcile, git status is clean" "" "$(clean)"

# --- close impossible (lead_block) hands c to the lead in state; story refuses it as kind: lead.
lead close c impossible --drop
is "close c impossible --drop: exits 0, kind: lead in state" "0|lead" "${rc}|$(sed -n 's/^kind: //p' "${ST}/stories/c")"
lead story c
is "story c: refused as kind: lead" "1|yes" "${rc}|$(said 'c is kind: lead' && echo yes)"
is "c's tracked file still says kind: code" "code" "$(sed -n 's/^kind: //p' "${P}/board/stories/c.md")"

item stories par "status: ready" "kind: code"
item stories kid "status: ready" "kind: code" "depends_on: [par]"
item stories w "status: ready" "kind: code"
item stories t "status: ready " "kind: code" "touches: [lib.sh]"
item stories o "status: ready" "kind: code" "touches: [lib.sh]"
commit last

# --- review holds kid, whose parent is open, in one write: with the second state mv failing, its
# status, prs and held_by are all there.
echo 1 > "${ROOT}/mv.fail"; sw review kid "${U}/40"; rm -f "${ROOT}/mv.fail"
is "review of kid, held with only one state write left: status, prs and held_by written together" "1|yes|blocked|${U}/40|par" \
  "${rc}|$(said 'held: kid waits for par' && echo yes)|$(v kid status)|$(v kid prs)|$(v kid held_by)"
# --- par finishes; unblock readies kid, its worktree gone, in one write too.
perl -pi -e 's/^status: ready$/status: done/' "${P}/board/stories/par.md"; commit "par done"
echo 1 > "${ROOT}/mv.fail"; sw unblock; rm -f "${ROOT}/mv.fail"
is "unblock of kid with only one state write left: ready, without held_by or prs" "0|ready||" "${rc}|$(v kid status)|$(v kid held_by)|$(v kid prs)"

# --- Two writers to w at once, each move slowed so their reads and writes overlap: the lock keeps both keys.
touch "${ROOT}/mv.slow"; rc=0
bs set_fm "${P}/board/stories/w.md" attempts 2 & a=$!
bs set_fm "${P}/board/stories/w.md" held_for pause & b=$!
wait "${a}" || rc=1; wait "${b}" || rc=1; rm "${ROOT}/mv.slow"
is "two writers to w at once: both succeed, both keys survive, no temp file or lock left" "0|2|pause|" \
  "${rc}|$(v w attempts)|$(v w held_for)|$(cd "${ST}/stories" && ls -d w.* 2>/dev/null)"
# --- A lock a running writer holds (this test's own pid): review waits SWARM_LOCK_WAIT seconds, then dies
# naming it, and writes nothing.
mkdir "${ST}/stories/w.lock"; echo "$$ 2026-12-08T09:08:00Z" > "${ST}/stories/w.lock/holder"
sw SWARM_LOCK_WAIT=1 review w "${U}/60"; rm -r "${ST}/stories/w.lock"
is "review of w with its lock left behind: dies naming the lock, w still ready" "1|yes|ready" \
  "${rc}|$(said "stories/w.lock is still there after 1s" && echo yes)|$(v w status)"

# --- t's status had a trailing space when review wrote its base; a board PR then drops the space.
# The file's value now differs from the base, so status and touches_rows (swarm.sh _touches-rows) both read it, as ready.
sw review t "${U}/50"
perl -pi -e 's/^status: ready $/status: ready/' "${P}/board/stories/t.md"; commit "t trimmed"
sw status; trimmed="$(said "awaiting your merge: t ${U}/50" && echo yes || echo no)"
sw _touches-rows o
is "t's committed status, a trailing space dropped since review: status and touches_rows read it as ready" "no|0|ready" \
  "${trimmed}|${rc}|$(cut -f3 "${ROOT}/out")"

# --- A state directory that cannot be written: review dies naming the state file.
chmod u-w "${ST}/stories"; sw review o "${U}/70"; chmod u+w "${ST}/stories"
is "review of o with its state directory unwritable: dies naming the state file" "1|yes|ready" \
  "${rc}|$(said "board state: cannot write ${ST}/stories/o" && echo yes)|$(v o status)"
# --- A state file that cannot be read: m, in review there, is not read as the ready its file says.
chmod 000 "${ST}/stories/m"; lead story m; chmod 644 "${ST}/stories/m"
is "story m with its state file unreadable: refused as not ready, naming the file" "1|yes|yes" \
  "${rc}|$(said "board state: cannot read ${ST}/stories/m" && echo yes)|$(said "m is not status: ready" && echo yes)"

# --- story refuses a story whose file in the main checkout has an edit origin/main lacks: its builder
# reads origin's copy. E is a clone of E.git with its board in the repo; sib, beside it, is a sibling
# repo. herdr takes every call and claude is tests/claude_stub.sh, so a story that passes starts.
E="${ROOT}/E"; SB="${ROOT}/start-bin"; G=(git -c user.name=t -c user.email=t@t)
mkdir -p "${SB}"; cp "${SWARM%/bin/*}/tests/claude_stub.sh" "${SB}/claude"; printf '#!/bin/sh\necho "[]"\n' > "${SB}/gh"
cat > "${SB}/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split")   echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")   echo '{"result":{"agents":[]}}' ;;
esac
STUB
chmod +x "${SB}/claude" "${SB}/gh" "${SB}/herdr"
for r in E sib; do
  "${G[@]}" init -q --bare -b main "${ROOT}/${r}.git"; "${G[@]}" clone -q "${ROOT}/${r}.git" "${ROOT}/${r}" 2>/dev/null
done
"${G[@]}" -C "${ROOT}/sib" commit -q --allow-empty -m init; "${G[@]}" -C "${ROOT}/sib" push -q origin main
mkdir -p "${E}/.claude/swarm" "${E}/board/stories" "${E}/board/epics"
printf 'board_dir = board\n' > "${E}/.claude/swarm/config"; echo .swarm/ > "${E}/.gitignore"
# story <slug> [front-matter line] — a ready story in E's board with a Done when.
story() { { printf -- '---\nstatus: ready\nkind: code\n'; [[ -z "${2:-}" ]] || echo "$2"
  printf -- '---\n\n# %s\n\n**Done when:**\n- it holds\n' "$1"; } > "${E}/board/stories/$1.md"; }
for s in ed st lc bh up ky; do story "${s}"; done
story sib "repo: sib"; story own "repo: E"
"${G[@]}" -C "${E}" add -A; "${G[@]}" -C "${E}" commit -qm init; "${G[@]}" -C "${E}" push -q origin main
story fx   # untracked, as fix_main writes one
# st <slug> — swarm.sh story <slug> from E's main checkout, in herdr, with a Claude config that trusts every folder (no .claude.json); sets rc and ${ROOT}/out.
st() { rc=0; (cd "${E}" && env -u SWARM_PROJECT CLAUDE_CONFIG_DIR="${ROOT}/start-config" HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${SB}:${TEST_PATH}" \
  bash "${SWARM}" story "$1" > "${ROOT}/out" 2>&1) || rc=$?; }
# built <repo> <slug> — "built" when story/<slug> or its worktree exists, else "none".
built() { if "${G[@]}" -C "${ROOT}/$1" rev-parse -q --verify "refs/heads/story/$2" >/dev/null || [[ -e "${ROOT}/$1-wt/$2" ]]; then echo built; else echo none; fi; }
# refused <slug> — the refusal: non-zero, naming the file, what it lacks and board-pr, with no build left.
refused() { echo "${rc}|$(said "${E}/board/stories/$1.md in the main checkout has an edit origin/main lacks" && said 'swarm.sh board-pr' && echo named)|$(built E "$1")"; }
# edit <slug> [clone] — a review item added to the story's file in E, or in <clone>.
edit() { echo "- a review item" >> "${2:-${E}}/board/stories/$1.md"; }

cp "${E}/board/stories/ed.md" "${ROOT}/ed.md"; edit ed; st ed
is "story ed with an uncommitted edit to its body: refused, naming the file and board-pr, nothing built" \
  "1|named|none" "$(refused ed)"
cp "${ROOT}/ed.md" "${E}/board/stories/ed.md"; st ed
is "story ed with no local edit: starts" "0|built" "${rc}|$(built E ed)"
edit st; "${G[@]}" -C "${E}" add board/stories/st.md; st st
is "story st with a staged, uncommitted edit: refused like an unstaged one" "1|named|none" "$(refused st)"
edit own; st own
is "story own, whose repo: names the project's own repo, with an edit: refused" "1|named|none" "$(refused own)"
edit sib; st sib
is "story sib, whose repo: names a sibling repo, with an edit to its board file: starts" "0|built" "${rc}|$(built sib sib)"
edit fx; st fx
is "story fx, untracked (fix_main's), with an edit: starts" "0|built" "${rc}|$(built E fx)"
perl -pi -e 's/^kind: code$/kind: code\nattempts: 1/' "${E}/board/stories/ky.md"; st ky
is "story ky with an uncommitted edit to swarm.sh's own keys alone (attempts:): starts" "0|built" "${rc}|$(built E ky)"
story nw; "${G[@]}" -C "${E}" add board/stories/nw.md; "${G[@]}" -C "${E}" commit -qm "nw: a new story" board/stories/nw.md; st nw
is "story nw, committed here and never pushed: refused" "1|named|none" "$(refused nw)"
edit lc; "${G[@]}" -C "${E}" commit -qm "lc: a review item" board/stories/lc.md; st lc
is "story lc with a local commit origin/main lacks: refused" "1|named|none" "$(refused lc)"
# Another clone lands the same edits to lc (as a squash merge would) and up, and one to bh, then
# renames lc in a later commit, and pushes; E pulls none of it. E holds up's edit uncommitted.
"${G[@]}" clone -q "${ROOT}/E.git" "${ROOT}/other"
for s in lc bh up; do edit "${s}" "${ROOT}/other"; done; "${G[@]}" -C "${ROOT}/other" commit -qam "board: review items"
perl -pi -e 's/^# lc$/# lc, renamed/' "${ROOT}/other/board/stories/lc.md"; "${G[@]}" -C "${ROOT}/other" commit -qam "board: rename lc"
"${G[@]}" -C "${ROOT}/other" push -q origin main
edit up
st bh
is "story bh, its main checkout behind origin/main (which changed its file), with no local edit: starts" "0|built" "${rc}|$(built E bh)"
st lc
is "story lc, its local commit's edit on origin/main under another commit, with a later origin change: starts" "0|built" "${rc}|$(built E lc)"
st up
is "story up, its uncommitted edit already on origin/main: starts" "0|built" "${rc}|$(built E up)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all passed"
