#!/usr/bin/env bash
# shellcheck disable=SC2016,SC2034 # run evals its script in a subshell: the variables expand there
# retire_fixes_ancestry_test.sh — which fix-main story a red main no longer needs is judged by commit
# ancestry, read in the project's clone, not by the order events.tsv logged the reds in: CI on an older
# commit can finish after CI on a newer one. A red whose commit the clone lacks retires nothing. Where no
# ancestry can be read (another repo's red, a clone with no origin), a second red takes the open story
# into its own. A green main retires them all.
# Every case drives swarm.sh from outside: a red is `swarm.sh _fix-main <repo> main <sha>`, a green is
# `swarm.sh reconcile`, and the red that covers the base is the fix-main step `swarm.sh next` names.
# The git fixture: A then B on origin's main, B descending from A, and X and Y, two commits neither of
# which descends from the other. C, B's child, reaches origin later from another clone, so only a fetch
# brings it to the project's clone.
# A git that hangs on a read (fetch, ls-remote, merge-base --is-ancestor) holds a red's run no longer
# than the binary's bound a read, which the bound cases set to 1 s through SWARM_REF_READ_WAIT.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
P="${ROOT}/proj"

gd() { local d="$1"; shift; git -C "${d}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
g() { gd "${P}" "$@"; }
git init -q --bare "${ROOT}/origin.git"; git init -q "${P}"; g remote add origin "${ROOT}/origin.git"
g commit -q --allow-empty -m root; ROOTC="$(g rev-parse HEAD)"
g commit -q --allow-empty -m a; A="$(g rev-parse HEAD)"
g commit -q --allow-empty -m b; B="$(g rev-parse HEAD)"
g push -q origin HEAD:main
X="$(g commit-tree -p "${ROOTC}" -m x "$(g rev-parse 'HEAD^{tree}')")"
Y="$(g commit-tree -p "${ROOTC}" -m y "$(g rev-parse 'HEAD^{tree}')")"
F=ffffffffffffffffffffffffffffffffffffffff   # in no clone

# gh, a stub that logs every call. repo view names the repo of the origin it is given: other/repo for
# ${ROOT}/repos/rx's, else the project's, ${STUB_NWO} (Me/Proj, the case GitHub gives, when unset). With
# ${ROOT}/gh-sleep there, it first sleeps that many seconds. main's head is ${STUB_HEAD}, whose one check,
# test, ended ${STUB_CI} (failure when unset); main requires no check, and has no workflow run.
mkdir -p "${ROOT}/bin"
printf '#!/usr/bin/env bash\nROOT="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${ROOT}/gh.log"
case "$*" in
  "repo view "*)
    [ ! -f "${ROOT}/gh-sleep" ] || sleep "$(cat "${ROOT}/gh-sleep")"
    nwo="${STUB_NWO:-Me/Proj}"; case "$3" in *other/repo*) nwo=other/repo ;; esac
    case "$*" in *" -q "*) echo "${nwo}" ;; *) echo "{\"nameWithOwner\":\"${nwo}\"}" ;; esac ;;
  api*/check-runs*) echo "{\"total_count\":1,\"check_runs\":[{\"name\":\"test\",\"status\":\"completed\",\"conclusion\":\"${STUB_CI:-failure}\",\"html_url\":\"u\"}]}" ;;
  api*/status*) echo '{"total_count":0,"statuses":[]}' ;;
  api*/actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  api*/rules/branches/*) echo '[]' ;;
  api*/branches/*) echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
  api*/compare/*) echo '{"status":"ahead","behind_by":0}' ;;
  api*/commits/main) echo "${STUB_HEAD}" ;;
  api*/commits/*) echo '{"files":[{"filename":"bin/x"}]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"
export PATH="${ROOT}/bin:${PATH}"
# The repo rx is other/repo, and px is the project's own repo under another name.
for r in rx:other/repo px:me/proj; do git init -q "${ROOT}/repos/${r%%:*}"; git -C "${ROOT}/repos/${r%%:*}" remote add origin "https://github.com/${r#*:}.git"; done

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

# swarm [VAR=value]... <args> — swarm.sh in the project, outside herdr.
swarm() {
  local envs=()
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && exec env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT ${envs[@]+"${envs[@]}"} bash "${SWARM}" "$@")
}
BOARD="${P}/docs"; EVENTS="${P}/.swarm/events.tsv"
# run <script> — the script in a subshell on a fresh board with no events, and no build started.
run() {
  (
    rm -rf "${BOARD}" "${P}/.swarm" "${ROOT}"/out-* "${ROOT}/gh.log" "${ROOT}/proj-wt" "${ROOT}/repos/rx-wt"
    mkdir -p "${BOARD}/stories" "${P}/.swarm" "${P}/.claude/swarm"; echo "repos_dir = ${ROOT}/repos" > "${P}/.claude/swarm/config"
    eval "$1"
  )
}
# red [VAR=value]... <repo> <sha> — CI on <repo>'s main is red at its head, <sha>: the run wait --lead starts
# for it, its output in ${ROOT}/out-<short sha>. <repo> is the board's name: . for the project's own.
red() {
  local envs=()
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  swarm ${envs[@]+"${envs[@]}"} STUB_HEAD="$2" _fix-main "$1" main "$2" > "${ROOT}/out-${2:0:7}" 2>&1
}
# green <sha> — CI on every red main is green at its head, <sha>, and reconcile reads it.
green() { swarm STUB_HEAD="$1" STUB_CI=success reconcile > "${ROOT}/out-green" 2>&1; }
# start <sha> [repo] — the build of fix-main-<short sha> has started: its worktree is there. stop undoes it.
wt() { case "${2:-.}" in .) echo "${ROOT}/proj-wt/fix-main-${1:0:7}" ;; *) echo "${ROOT}/repos/$2-wt/fix-main-${1:0:7}" ;; esac; }
start() { mkdir -p "$(wt "$@")"; }
stop() { rmdir "$(wt "$@")"; }
# log <command> <target> <outcome> — a line events.tsv holds from before the case.
log() { printf '2026-10-18T10:00:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${EVENTS}"; }
# on_board prints the fix-main stories left, retired the retired: lines logged.
on_board() { find "${BOARD}/stories" -name 'fix-main-*' -exec basename {} .md \; | sort | paste -sd' ' -; }
retired() { awk -F'\t' '$2 == "fix-main" { sub(/ ~~ .*/, "", $5); print $3 " " $5 }' "${EVENTS}" | paste -sd'|' -; }
# base_red — "<sha> <owner/repo> <base>" of the red that covers the base: the main-red line of the story
# next's fix-main step names. Nothing when next names another step.
base_red() {
  local out s; out="$(swarm next 2>/dev/null)" || { echo "next failed"; return; }
  s="$(sed -n 's/^fix-main fix-main-\([0-9a-f]*\)$/\1/p' <<< "${out}")"
  [[ -z "${s}" ]] || awk -F'\t' -v s="${s}" '$2 == "main-red" && index($3, s) == 1 { split($5, w, " "); r = $3 " " w[1] " " w[2] } END { print r }' "${EVENTS}"
}
a="${A:0:7}"; b="${B:0:7}"; x="${X:0:7}"; y="${Y:0:7}"
# sorted <sep> <word>... — the words in sha order, as on_board and the retired: lines give them, joined by <sep>.
sorted() { local d="$1"; shift; printf '%s\n' "$@" | sort | paste -sd"${d}" -; }

# B's red logged before A's, neither built: A's fix goes, B's fix stays and covers A's red. GitHub gives the
# repo's name in two cases.
is "B's red logged before A's: fix-main-B stays, fix-main-A retired, superseded by fix-main-B" \
  "fix-main-${b}|fix-main-${a} retired: superseded by fix-main-${b}" \
  "$(run 'red . "${B}"; red STUB_NWO=me/proj . "${A}"; echo "$(on_board)|$(retired)"')"
is "B's red logged before A's: the output for A names fix-main-B as the story that covers the red" \
  "story: ${BOARD}/stories/fix-main-${b}.md, whose red descends from ${a}, so it covers this red too" \
  "$(run 'red . "${B}"; red . "${A}"; grep "^story:" "${ROOT}/out-${a}"')"
is "B's red logged before A's: B's red is the base's, so next names fix-main-B" "${B} me/proj main" \
  "$(run 'red . "${B}"; red . "${A}"; base_red')"
# In log order, as before.
is "A's red logged first: B's red retires fix-main-A" \
  "fix-main-${b}|fix-main-${a} retired: superseded by fix-main-${b}" \
  "$(run 'red . "${A}"; red . "${B}"; echo "$(on_board)|$(retired)"')"
is "A's red logged first: the output for B names its own story" \
  "story: ${BOARD}/stories/fix-main-${b}.md" "$(run 'red . "${A}"; red . "${B}"; grep "^story:" "${ROOT}/out-${b}"')"
# A started fix is left to its builder, and its red still covers an older one.
is "B's red logged before A's, fix-main-B started: fix-main-A retired, fix-main-B kept" \
  "fix-main-${b}|fix-main-${a} retired: superseded by fix-main-${b}" \
  "$(run 'start "${B}"; red . "${B}"; red . "${A}"; echo "$(on_board)|$(retired)"')"
is "A's red logged first, fix-main-A started: both stay" "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")|" \
  "$(run 'start "${A}"; red . "${A}"; red . "${B}"; echo "$(on_board)|$(retired)"')"
# A red whose story is gone (a green main cleared it) covers nothing: A's fix stays.
is "B's red logged and its story gone before A's red: fix-main-A stays" "fix-main-${a}|" \
  "$(run 'red . "${B}"; rm "${BOARD}/stories/fix-main-${b}.md"; red . "${A}"; echo "$(on_board)|$(retired)"')"
# Neither descends from the other, or the clone lacks one: both stay.
is "two reds where neither descends from the other: both stay" "$(sorted ' ' "fix-main-${x}" "fix-main-${y}")|" \
  "$(run 'red . "${X}"; red . "${Y}"; echo "$(on_board)|$(retired)"')"
is "a red whose commit the clone lacks, logged after A's: both stay" "$(sorted ' ' "fix-main-${a}" fix-main-fffffff)|" \
  "$(run 'red . "${A}"; red . "${F}"; echo "$(on_board)|$(retired)"')"
is "a red whose commit the clone lacks, logged before A's: both stay" "$(sorted ' ' "fix-main-${a}" fix-main-fffffff)|" \
  "$(run 'red . "${F}"; red . "${A}"; echo "$(on_board)|$(retired)"')"
# Another repo's commits are not in this clone, so no ancestry is read: the second red, whichever commit
# is newer, takes the open story into its own, and next names that red's; a green retires the one left.
is "another repo's reds, logged out of order: fix-main-B moves into fix-main-A, and A's red is the base's" \
  "fix-main-${a}|fix-main-${b} retired: moved into fix-main-${a}|${A}" \
  "$(run 'red rx "${B}"; red rx "${A}"; echo "$(on_board)|$(retired)|$(base_red | cut -d" " -f1)"')"
is "another repo's reds: a green on that key retires the one story left" \
  "|fix-main-${b} retired: moved into fix-main-${a}|fix-main-${a} retired: CI on main is green at ${b}" \
  "$(run 'red rx "${B}"; red rx "${A}"; green "${B}"; echo "$(on_board)|$(retired)"')"
# A's main-red that never reaches events.tsv, read-only here, leaves B's red the base's, so fix-main-B stays,
# and A's run says so.
is "another repo's reds, A's main-red not logged: fix-main-B stays beside fix-main-A, with a warning" \
  "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")||yes" \
  "$(run 'red rx "${B}"; chmod a-w "${EVENTS}"; red rx "${A}"; chmod u+w "${EVENTS}"
    echo "$(on_board)|$(retired)|$(grep -q "^warning: main-red ${a} is not in" "${ROOT}/out-${a}" && echo yes)"')"
# A fix the lead holds (hold --lead, held_for:, or escalated: kind: lead) stays where the hold is: A's
# red writes its own story beside it, as with no move.
is "another repo's reds, fix-main-B under the lead's hold: both stay" "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")|" \
  "$(run 'red rx "${B}"; swarm hold --lead "fix-main-${b}" "reading its logs" > /dev/null; red rx "${A}"; echo "$(on_board)|$(retired)"')"
is "another repo's reds, fix-main-B held_for: the lead: both stay" "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")|" \
  "$(run 'red rx "${B}"; perl -pi -e "s/^(kind: code)\$/\$1\nheld_for: paused/" "${BOARD}/stories/fix-main-${b}.md"; red rx "${A}"; echo "$(on_board)|$(retired)"')"
is "another repo's reds, fix-main-B escalated to the lead: both stay" "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")|" \
  "$(run 'red rx "${B}"; perl -pi -e "s/^kind: code\$/kind: lead/" "${BOARD}/stories/fix-main-${b}.md"; red rx "${A}"; echo "$(on_board)|$(retired)"')"
# A build of fix-main-B that starts while A's story is written is seen by the read just before the delete:
# fix-main-B stays, and A's run says so. ${ROOT}/late/date is the real date, but once A's story is on the
# board it starts fix-main-B first: bash runs date next as it logs A's main-red.
mkdir -p "${ROOT}/late"
printf '#!/bin/sh\n[ ! -e "%s" ] || mkdir -p "%s"\nexec "%s" "$@"\n' "${BOARD}/stories/fix-main-${a}.md" "$(wt "${B}" rx)" "$(command -v date)" > "${ROOT}/late/date"
chmod +x "${ROOT}/late/date"
is "another repo's reds, fix-main-B started while A's story is written: both stay, with a warning" \
  "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")||yes" \
  "$(run 'red rx "${B}"; red PATH="${ROOT}/late:${PATH}" rx "${A}"
    echo "$(on_board)|$(retired)|$(grep -q "^warning: fix-main-${b} was started or held" "${ROOT}/out-${a}" && echo yes)"')"
# A clone with no origin cannot tell which repo it is: nothing retires by ancestry, and the second red
# takes the open story into its own. The reds name the repo by px, whose clone has its origin.
is "a project clone with no origin: fix-main-B moves into fix-main-A" "fix-main-${a}|fix-main-${b} retired: moved into fix-main-${a}" \
  "$(run 'git -C "${P}" remote remove origin; red px "${B}"; red px "${A}"; git -C "${P}" remote add origin "${ROOT}/origin.git"; echo "$(on_board)|$(retired)"')"
# A red that a main-green cleared covers nothing, even with its fix started and still on the board:
# A's late red keeps its own fix, and is the base's.
is "B's red cleared by a green while its fix was building, then A's red: fix-main-A stays, A's red is the base's" \
  "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")||${A}" \
  "$(run 'start "${B}"; red . "${B}"; green "${B}"; red . "${A}"; echo "$(on_board)|$(retired)|$(base_red | cut -d" " -f1)"')"
is "B's red cleared by an older green naming no red, then A's red: fix-main-A stays, A's red is the base's" \
  "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")||${A}" \
  "$(run 'start "${B}"; red . "${B}"; log main-green g "me/proj main"; red . "${A}"; echo "$(on_board)|$(retired)|$(base_red | cut -d" " -f1)"')"
# A red logged again on B after that green (CI re-run) is live again: it covers A's late red. next names no
# started fix, so B's build is gone by then.
is "B red, cleared by a green, then red again, then A's red: fix-main-A retired by fix-main-B, B's red is the base's" \
  "fix-main-${b}|fix-main-${a} retired: superseded by fix-main-${b}|${B}" \
  "$(run 'start "${B}"; red . "${B}"; green "${B}"; red . "${B}"; red . "${A}"; stop "${B}"
    echo "$(on_board)|$(retired)|$(base_red | cut -d" " -f1)"')"
# Both stories are on the board, so next names whichever red is the base's.
is "a red superseded by one a main-green already cleared stays the base's red" "${A}" \
  "$(run 'for s in "${a}" "${b}"; do printf -- "---\nkind: code\nstatus: ready\n---\n\n# Fix main, red at %s\n" "${s}" > "${BOARD}/stories/fix-main-${s}.md"; done
    log main-red "${B}" "me/proj main test (failure)"; log main-green g "me/proj main ${B}"
    log main-red "${A}" "me/proj main test (failure)"; log fix-main "fix-main-${a}" "retired: superseded by fix-main-${b}"
    base_red | cut -d" " -f1')"
# A red's run asks gh before it takes the key's lock, even with no other red on the board: two red merges
# at once on an empty board, gh taking 8 s a read and the lock waited on 6 s, both write their stories, and
# B's covers A's.
is "two reds at once on an empty board while gh is slow: both print fix-main:, and fix-main-B covers fix-main-A" \
  "2|fix-main-${b}" \
  "$(run 'echo 8 > "${ROOT}/gh-sleep"; red SWARM_LOCK_WAIT=6 . "${A}" & red SWARM_LOCK_WAIT=6 . "${B}" & wait; rm "${ROOT}/gh-sleep"
    echo "$(grep -l "^fix-main:" "${ROOT}"/out-* | wc -l | tr -d " ")|$(on_board)"')"
# The fetch: C reaches origin from another clone, so the project's clone has it only once a red's run
# fetches the base.
git clone -q --branch main "${ROOT}/origin.git" "${ROOT}/other"; gd "${ROOT}/other" commit -q --allow-empty -m c
C="$(gd "${ROOT}/other" rev-parse HEAD)"; c="${C:0:7}"; gd "${ROOT}/other" push -q origin HEAD:main
is "C, pushed from another clone, is not in the project's clone yet" no "$(g cat-file -e "${C}^{commit}" 2>/dev/null && echo yes || echo no)"
is "a red at a commit only a fetch brings (C): it retires fix-main-B" "fix-main-${c}|fix-main-${b} retired: superseded by fix-main-${c}" \
  "$(run 'red . "${B}"; red . "${C}"; echo "$(on_board)|$(retired)"')"
# A hung git: ${ROOT}/hang/git runs the real git, but for fetch, ls-remote and merge-base --is-ancestor
# it logs the subcommand to ${ROOT}/hang.log and execs a 37 s sleep. A check puts it first on PATH and
# exports SWARM_REF_READ_WAIT=1, which the binary's _fetch-branch and _ref-in read, so each such read is
# cut at 1 s.
REAL_GIT="$(command -v git)"
mkdir -p "${ROOT}/hang"
{ printf '#!/usr/bin/env bash\nreal=%q\nlog=%q\n' "${REAL_GIT}" "${ROOT}/hang.log"
  cat <<'STUB'
i=1
while (( i <= $# )); do case "${!i}" in -C|-c) i=$((i + 2)) ;; -*) i=$((i + 1)) ;; *) break ;; esac; done
case "${!i:-} $*" in
  "fetch "*|"ls-remote "*|"merge-base "*--is-ancestor*) echo "${!i}" >> "${log}"; exec sleep 37 ;;
esac
exec "${real}" "$@"
STUB
} > "${ROOT}/hang/git"
chmod +x "${ROOT}/hang/git"
# now — the epoch to the millisecond. under <s> <t0> — fast when under <s> seconds have passed since
# <t0>, else how many did.
now() { perl -MTime::HiRes=time -e 'printf "%.3f\n", time'; }
under() { perl -MTime::HiRes=time -e 'my $d = time - $ARGV[1]; print(($d < $ARGV[0]) ? "fast" : sprintf("slow: %.1f s", $d))' -- "$1" "$2"; }
# F is in no clone, so its red's run fetches. The fetch is cut at the bound, ls-remote is asked and cut
# too, and the run goes on to judge by what the clone has: A's story stays beside F's, where a run that
# could not judge would move it into F's. One read left unbounded takes 37 s, so the limit leaves two 1 s
# bounds and the run's own process starts wide slack on a loaded machine.
is "fetch and ls-remote hang: F's red is still judged by ancestry, after both reads, within 30 s (two 1 s bounds and slack)" \
  "$(sorted ' ' "fix-main-${a}" fix-main-fffffff)||fetch ls-remote|fast" \
  "$(run 'red . "${A}"; rm -f "${ROOT}/hang.log"; t0="$(now)"; red SWARM_REF_READ_WAIT=1 PATH="${ROOT}/hang:${PATH}" . "${F}"; t="$(under 30 "${t0}")"
    echo "$(on_board)|$(retired)|$(paste -sd" " - < "${ROOT}/hang.log")|${t}"')"
# B descends from A, so a merge-base that answers retires fix-main-A (the first check). Cut, it
# cannot tell: _ref-in gives 2, and both fixes stay. The log names the merge-base of A's run, then the
# one this check's own _ref-in asks.
is "merge-base hangs: A's red retires nothing, as _ref-in gives 2" \
  "$(sorted ' ' "fix-main-${a}" "fix-main-${b}")||merge-base merge-base|2" \
  "$(run 'export SWARM_REF_READ_WAIT=1; PATH="${ROOT}/hang:${PATH}"; rm -f "${ROOT}/hang.log"; red . "${B}"; red . "${A}"
    rc=0; swarm _ref-in "${P}" "${A}" "${B}" || rc=$?
    echo "$(on_board)|$(retired)|$(paste -sd" " - < "${ROOT}/hang.log")|${rc}"')"

echo
if [[ ${fails} -eq 0 ]]; then echo "all retire_fixes_ancestry tests passed"; else echo "${fails} retire_fixes_ancestry test(s) failed"; exit 1; fi
