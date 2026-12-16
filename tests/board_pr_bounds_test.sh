#!/usr/bin/env bash
# board_pr_bounds_test.sh — each git and gh call of swarm.sh board-pr runs within its bound
# (bin/lib/lifecycle.sh: BOARD_PR_WAIT for one that reaches origin or GitHub, BOARD_PR_LOCAL_WAIT for a
# local git call). In each case one call hangs (its stub starts a sleeping child and waits on it), with
# its kind's wait set to 1 s and the other kind's left at its default, so only the calls of its own kind
# run under 1 s with it (git's local calls take milliseconds). board-pr ends within 10 s of that call's start as that call failing does (timed
# from the call, so a loaded machine's slow setup does not count): start's ls-remote dies
# with "cannot tell whether origin has", open's gh pr list with "gh cannot list the PRs on", its push
# with "cannot push", its signed commit with "the commit failed in", and done's bare worktree prune
# exits 142, within's code, with no die line. A read whose failure would pass a check dies with "cannot
# tell" when killed, so no guard passes on a kill: start's and done's show-ref of the branch here, open's
# two merge-base --is-ancestor reads of a closed PR's head, and done's rev-parse of the branch, status of
# the worktree and read of its git dir. So does a read that ends on a signal's status, 130 as within exits
# on a Ctrl-C, or with git's 128 where only 1 means absent: open's first merge-base, its check for staged
# changes, and done's rev-parse. No process of the hung call's group is left. Every run
# has the test's own alarm (ALARM, 60 s), which KILLs its process group, so a call with no bound fails
# its case there and never hangs the test.
# git and gh are stubs on PATH: git runs the real git unless ${ROOT}/hang or ${ROOT}/fail names words
# its arguments hold; gh lists the PRs in ${ROOT}/prs (none without it) and creates
# https://github.com/o/r/pull/9, unless one of them names its call.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
P="${ROOT}/proj"
ALARM=60   # seconds any one run may take before the test KILLs it
LIMIT=10   # seconds a run may take past its hung call's start
fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

# A project whose board is in its repo, its origin a local bare repo.
mkdir -p "${P}/.claude/swarm" "${P}/board/stories" "${ROOT}/bin"
printf 'board_dir = board\n' > "${P}/.claude/swarm/config"
echo .swarm/ > "${P}/.gitignore"; echo story > "${P}/board/stories/a.md"
git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q -b main
git -C "${P}" add -A
git -C "${P}" commit -qm init
git -C "${P}" remote add origin "${ROOT}/origin.git"
git -C "${P}" push -q -u origin main
echo "A board edit." > "${ROOT}/body"

# The stubs. ${ROOT}/hang holds "<program> <words>": the call of <program> whose arguments hold <words>
# logs its process group to ${ROOT}/hung and its start to ${ROOT}/hung.at, then sleeps in a child it waits on.
# ${ROOT}/fail holds "<program> <code> <words>": that call logs ${ROOT}/failed and exits <code>.
for prog in git gh; do
  printf '#!/usr/bin/env bash\nR="%s"; PROG=%s; GIT="%s"\n' "${ROOT}" "${prog}" "$(command -v git)" > "${ROOT}/bin/${prog}"
  cat >> "${ROOT}/bin/${prog}" <<'STUB'
if [ -f "${R}/fail" ]; then
  read -r prog code words < "${R}/fail"
  if [ "${prog}" = "${PROG}" ]; then
    case " $* " in *" ${words} "*) : > "${R}/failed"; exit "${code}" ;; esac
  fi
fi
if [ -f "${R}/hang" ]; then
  read -r prog words < "${R}/hang"
  if [ "${prog}" = "${PROG}" ]; then
    case " $* " in
      *" ${words} "*) date +%s > "${R}/hung.at"; ps -o pgid= -p $$ | tr -d ' ' > "${R}/hung"; sleep 600 & wait; exit 1 ;;
    esac
  fi
fi
[ "${PROG}" = git ] && exec "${GIT}" "$@"
case "$1 $2" in
  "pr list") cat "${R}/prs" 2>/dev/null || echo '[]' ;;
  "pr create") echo "https://github.com/o/r/pull/9" ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/bin/${prog}"
done

# bpr <args>... — swarm.sh board-pr from the main checkout, with the waits hang set (none: both defaults),
# in a process group of its own that is KILLed after ALARM seconds; rc, took (seconds from the hung call's start, or the run's when none
# ran), stderr in ${ROOT}/err.
bpr() {
  local t0; t0="$(date +%s)"; rc=0
  # shellcheck disable=SC2016 # a perl program: its $t, $c and $? are perl's
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_PANE_ID PATH="${ROOT}/bin:${PATH}" \
    SWARM_BOARD_PR_WAIT="${W_NET}" SWARM_BOARD_PR_LOCAL_WAIT="${W_LOCAL}" \
    perl -e 'my $t = shift; defined(my $c = fork) or exit 127;
      if (!$c) { setpgrp; exec @ARGV or exit 127 }
      setpgrp $c, $c; $SIG{ALRM} = sub { kill "KILL", -$c, $c; exit 142 };
      alarm $t; waitpid $c, 0; exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' -- "${ALARM}" bash "${SWARM}" board-pr "$@" \
    < /dev/null > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
  took=$(($(date +%s) - $(cat "${ROOT}/hung.at" 2>/dev/null || echo "${t0}")))
}
# hang net|local <program> <words> — the stubs hang that call from now on, and that kind's wait is 1 s
# (an empty wait is ignored, so the other stays at its default); none — no call hangs or fails, both
# waits at their defaults; fail <program> <code> <words> — that call exits <code>, both waits at defaults.
W_NET=""; W_LOCAL=""
hang() {
  none
  if [[ "$1" == net ]]; then W_NET=1; else W_LOCAL=1; fi
  echo "$2 $3" > "${ROOT}/hang"
}
none() { rm -f "${ROOT}/hang" "${ROOT}/hung" "${ROOT}/hung.at" "${ROOT}/fail" "${ROOT}/failed"; W_NET=""; W_LOCAL=""; }
fail() { none; echo "$1 $2 $3" > "${ROOT}/fail"; }
# refused <name> <text> — the run that a fail set up exited 1, naming <text>, and the failing call ran.
refused() {
  is "$1: exits 1" 1 "${rc}"
  is "$1: says $2" yes "$(if grep -qF -- "$2" "${ROOT}/err"; then echo yes; else cat "${ROOT}/err"; fi)"
  is "$1: the call ran" yes "$(if [[ -e "${ROOT}/failed" ]]; then echo yes; else echo no; fi)"
}
# left — the processes of the hung call's group, after up to 5 s for the KILL to land.
left() {
  local g i l=""
  g="$(cat "${ROOT}/hung" 2>/dev/null)" || { echo "the hung call never ran"; return; }
  for ((i = 0; i < 50; i++)); do l="$(pgrep -g "${g}" || true)"; [[ -n "${l}" ]] || break; sleep 0.1; done
  echo "${l}"
}
# ended <name> <rc> <text> — the run exited <rc> within LIMIT of the hung call's start, its stderr names
# <text>, and the hung call's group is gone.
ended() {
  is "$1: exits ${2}" "$2" "${rc}"
  is "$1: ends within ${LIMIT} s of the hung call" yes "$(if ((took <= LIMIT)); then echo yes; else echo "no, ${took} s"; fi)"
  if [[ -n "$3" ]]; then is "$1: says $3" yes "$(if grep -qF -- "$3" "${ROOT}/err"; then echo yes; else cat "${ROOT}/err"; fi)"; fi
  is "$1: no process of the hung call's group is left" "" "$(left)"
}

# --- start: origin_has's ls-remote hangs.
hang net git "ls-remote --exit-code origin refs/heads/board/x"; bpr start x
ended "start, ls-remote hung" 1 "board-pr: cannot tell whether origin has board/x"
hang local git "show-ref -q --verify refs/heads/board/z"; bpr start z
ended "start, show-ref hung" 1 "board-pr: cannot tell whether board/z is here"
none; bpr start x
is "start x then starts" 0 "${rc}"
WT="$(cat "${ROOT}/out")"
echo edit > "${WT}/board/stories/b.md"

# --- open: gh pr list hangs.
hang net gh "pr list"; bpr open x "Board edit" "${ROOT}/body"
ended "open, gh pr list hung" 1 "board-pr: gh cannot list the PRs on board/x"

# --- open: a closed PR's head is read against the branch, and that merge-base --is-ancestor hangs.
printf '[{"state":"CLOSED","url":"https://github.com/o/r/pull/8","headRefOid":"%s"}]\n' "$(git -C "${WT}" rev-parse HEAD)" > "${ROOT}/prs"
hang local git "merge-base --is-ancestor"; bpr open x "Board edit" "${ROOT}/body"
ended "open, merge-base --is-ancestor hung" 1 "board-pr: cannot tell whether the PR on board/x has merged or closed"
fail git 130 "merge-base --is-ancestor"; bpr open x "Board edit" "${ROOT}/body"
refused "open, merge-base --is-ancestor ends on a Ctrl-C's 130" "board-pr: cannot tell whether the PR on board/x has merged or closed"
# The head is board/x's start, so the first read (against HEAD) is true and the second (against the
# branch's first reflog entry, the same commit) hangs.
SHA="$(git -C "${WT}" rev-parse HEAD)"
hang local git "merge-base --is-ancestor ${SHA} ${SHA}"; bpr open x "Board edit" "${ROOT}/body"
ended "open, the second merge-base --is-ancestor hung" 1 "board-pr: cannot tell whether the PR on board/x has merged or closed"
rm -f "${ROOT}/prs"

# --- open: the check for staged changes ends on a Ctrl-C's 130.
fail git 130 "diff --cached --quiet"; bpr open x "Board edit" "${ROOT}/body"
refused "open, diff --cached ends on a Ctrl-C's 130" "board-pr: cannot tell whether ${WT} has changes to commit"

# --- open: the signed commit hangs.
printf 'board_dir = board\nsign_commits = true\n' > "${P}/.claude/swarm/config"
hang local git "commit -q -S"; bpr open x "Board edit" "${ROOT}/body"
ended "open, the signed commit hung" 1 "board-pr: the commit failed in ${WT}"
printf 'board_dir = board\n' > "${P}/.claude/swarm/config"

# --- open: the push hangs.
hang net git "push -q -u origin board/x"; bpr open x "Board edit" "${ROOT}/body"
ended "open, the push hung" 1 "board-pr: cannot push board/x"

# --- done: worktree prune hangs, bare under set -e. A fresh y with no PR and nothing past the base.
none; bpr start y
is "start y" 0 "${rc}"
WTY="$(cat "${ROOT}/out")"
fail git 128 "rev-parse -q --verify refs/heads/board/y"; bpr "done" y
refused "done, rev-parse of the branch fails with 128" "board-pr: cannot tell whether board/y is here"
hang local git "rev-parse -q --verify refs/heads/board/y"; bpr "done" y
ended "done, rev-parse of the branch hung" 1 "board-pr: cannot tell whether board/y is here"
is "done, rev-parse of the branch hung: board/y stays" yes "$(if git -C "${P}" show-ref -q --verify refs/heads/board/y; then echo yes; else echo no; fi)"
hang local git "-C ${WTY} status --porcelain"; bpr "done" y
ended "done, the worktree's status hung" 1 "board-pr: cannot tell whether ${WTY} has uncommitted changes"
is "done, the worktree's status hung: board/y stays" yes "$(if git -C "${P}" show-ref -q --verify refs/heads/board/y; then echo yes; else echo no; fi)"
hang local git "-C ${WTY} rev-parse --absolute-git-dir"; bpr "done" y
ended "done, the worktree's git dir hung" 1 "board-pr: cannot tell whether ${WTY} is locked"
is "done, the worktree's git dir hung: board/y stays" yes "$(if git -C "${P}" show-ref -q --verify refs/heads/board/y; then echo yes; else echo no; fi)"
# The last read: the worktree is gone by then, and board/y stays for the next done.
hang local git "show-ref -q --verify refs/heads/board/y"; bpr "done" y
ended "done, show-ref hung" 1 "board-pr: cannot tell whether board/y is here"
is "done, show-ref hung: board/y stays" yes "$(if git -C "${P}" show-ref -q --verify refs/heads/board/y; then echo yes; else echo no; fi)"
hang local git "worktree prune"; bpr "done" y
ended "done, worktree prune hung" 142 ""
is "done, worktree prune hung: no die line" "" "$(grep '^swarm: ' "${ROOT}/err" || true)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
