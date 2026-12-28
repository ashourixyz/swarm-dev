#!/usr/bin/env bash
# finish_test.sh — on a board outside the project's repo, swarm.sh finish keeps the finished item's
# record: internal/frontmatter's DeleteItem, which _state-drop --item runs, moves the file to done/<slug>.md beside it
# with `status: done` and every other line as it was, and prints `moved: <old> -> <new>`. next and unblock still read the epic as
# finished, since every board reader skips done/. When the board folder is a git checkout and git has
# not committed the file's edits, the moved: line says so, and the edits are in the moved file. A
# second record of the slug never writes over the first, and a move that fails, or a symlinked item,
# leaves the file where it was. A board in the repo still finishes through its board PR, with no done/ folder made,
# but not while a story of the epic has an open PR: finish refuses, naming it, and opens no board PR.
# reconcile takes a merged story off such a board the same way, and its moved file says status: done.
# The in-repo board is merge_fixture.sh's project, with a gh stub that answers pr create; the boards
# outside the repo are each a project of their own under ${ROOT}/q*, with herdr and gh stubbed to fail.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null || true; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

# gh: pr create answers the fixture's URL, logged in gh.log; every other call is merge_fixture's stub.
mv "${ROOT}/bin/gh" "${ROOT}/bin/gh-fixture"
printf '#!/usr/bin/env bash\nURL="%s"; FIXTURE="%s"; R="%s"\n' "${URL}" "${ROOT}/bin/gh-fixture" "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
# It logs the call first, as the fixture's stub does, so a check that no board PR opened can see one.
[ "$1 $2" != "pr create" ] || { echo "$*" >> "${R}/gh.log"; echo "${URL}"; exit 0; }
# The binary's read of the origin's name, which the fixture answers with JSON and no -q.
case "$*" in "repo view "*"-q .nameWithOwner"*) echo o/r; exit 0 ;; esac
# A story's prs: PR, read for its state: ${R}/pr<n>.state.
case "$*" in "pr view https://github.com/o/r/pull/"*" --json state") cat "${R}/pr${3##*/}.state"; exit 0 ;; esac
exec "${FIXTURE}" "$@"
STUB
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/herdr"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/claude"

# sw <project> <args> — swarm.sh in <project>, outside herdr; sets rc, stdout in sw.out, stderr in sw.err.
sw() {
  local p="$1"; shift; rc=0
  (cd "${p}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" \
    > "${ROOT}/sw.out" 2> "${ROOT}/sw.err") || rc=$?
}
# outside <name> — a project ${ROOT}/<name>/proj in git, its board ${ROOT}/<name>/board outside it:
# the epic alpha, finished, and the epic gamma, which depends on alpha and has the blocked story s,
# whose own dependency t has left the board. Sets Q to the project and B to the board.
outside() {
  Q="${ROOT}/$1/proj"; B="${ROOT}/$1/board"
  mkdir -p "${Q}/.claude/swarm" "${B}/stories" "${B}/epics" && git -C "${Q}" init -q
  printf 'board_dir = ../board\n' > "${Q}/.claude/swarm/config"
  echo "# Stories" > "${B}/stories/README.md"
  printf -- '---\nstatus: active\n---\n\n# alpha\n\n## Results\n\nThe numbers.\n' > "${B}/epics/alpha.md"
  printf -- '---\nstatus: active\ndepends_on: [alpha]\n---\n\n# gamma\n' > "${B}/epics/gamma.md"
  printf -- '---\nstatus: blocked\nkind: code\nepic: gamma\ndepends_on: [t]\n---\n\n# s\n' > "${B}/stories/s.md"
}
same() { cmp -s "$1" "$2"; }
# done_copy <file> <copy> — <file> as the move leaves it: its status: active line says done.
done_copy() { sed 's/^status: active$/status: done/' "$1" > "$2"; }
link_kept() { [[ -L "$1" && ! -e "$2" ]]; }   # <link> <done file>: the link still there, no record made

# --- A board outside the repo, not in git: finish alpha moves its file to epics/done/alpha.md, as it
# was but for its status:, which says done, and prints the moved: line; unblock then readies s, whose epic waited on alpha, and next goes
# on to the next epic, as with the file deleted.
outside q1; done_copy "${B}/epics/alpha.md" "${ROOT}/alpha.want"
sw "${Q}" unblock
is "outside: before finish, unblock leaves s blocked while alpha is open" "" "$(grep '^ready: s' "${ROOT}/sw.out" || true)"
sw "${Q}" finish alpha
is "outside: finish exits 0" 0 "${rc}"
is "outside: finish prints the moved: line" "moved: ${B}/epics/alpha.md -> ${B}/epics/done/alpha.md" "$(cat "${ROOT}/sw.out")"
check "outside: epics/done/alpha.md holds the file with status: done" same "${ROOT}/alpha.want" "${B}/epics/done/alpha.md"
check "outside: epics/alpha.md is gone" test ! -e "${B}/epics/alpha.md"
sw "${Q}" unblock
is "outside: after finish, unblock readies s, as alpha has finished" "ready: s" "$(grep '^ready: s' "${ROOT}/sw.out" || true)"
rm "${B}/stories/s.md" "${B}/epics/gamma.md"
printf -- '---\nstatus: active\ndepends_on: [alpha]\n---\n\n# beta\n' > "${B}/epics/beta.md"
sw "${Q}" next
is "outside: next plans beta, whose dependency alpha has finished" "plan-epic beta" "$(head -1 "${ROOT}/sw.out")"

# --- A second alpha finished on the same board: its record goes to alpha.2.md, and the first stays.
printf -- '---\nstatus: active\n---\n\n# alpha again\n' > "${B}/epics/alpha.md"
sw "${Q}" finish alpha
is "outside, again: finish moves the second alpha beside the first" \
  "0|moved: ${B}/epics/alpha.md -> ${B}/epics/done/alpha.2.md" "${rc}|$(cat "${ROOT}/sw.out")"
check "outside, again: the first record is as it was moved" same "${ROOT}/alpha.want" "${B}/epics/done/alpha.md"

# --- A move that fails (done is a file, so no folder can be made) stops finish: the file stays.
printf -- '---\nstatus: active\n---\n\n# delta\n' > "${B}/epics/delta.md"; mv "${B}/epics/done" "${ROOT}/done.was"
: > "${B}/epics/done"
sw "${Q}" finish delta
is "outside, no done folder: finish exits 1, printing no moved: or deleted: line" "1|" "${rc}|$(cat "${ROOT}/sw.out")"
check "outside, no done folder: epics/delta.md stays" test -f "${B}/epics/delta.md"
check "outside, no done folder: it says why" grep -qF "cannot make ${B}/epics/done" "${ROOT}/sw.err"
rm "${B}/epics/done"; mv "${ROOT}/done.was" "${B}/epics/done"

# --- An epic file that is a symlink is refused: the link and its target stay, and it says why.
mkdir -p "${ROOT}/q1/notes"; printf -- '---\nstatus: active\n---\n\n# eta, kept elsewhere\n' > "${ROOT}/q1/notes/eta.md"
ln -s ../../notes/eta.md "${B}/epics/eta.md"
sw "${Q}" finish eta
is "outside, a symlink: finish exits 1, printing no moved: line" "1|" "${rc}|$(cat "${ROOT}/sw.out")"
check "outside, a symlink: the link stays, and nothing is in done/ for it" link_kept "${B}/epics/eta.md" "${B}/epics/done/eta.md"
check "outside, a symlink: it says why" grep -qF "${B}/epics/eta.md is a symlink" "${ROOT}/sw.err"
rm "${B}/epics/eta.md"

# --- _state-drop --item takes only a story, epic or HLD file of the board: any other file stays.
echo notes > "${B}/notes.md"
sw "${Q}" _state-drop --item "${B}/notes.md"
is "outside: _state-drop --item refuses a file outside stories/, epics/ and hld/, exit 1" 1 "${rc}"
check "outside: that file stays" test -f "${B}/notes.md"

# --- A board outside the repo that is a git checkout of its own, alpha committed, then edited and not
# committed: the moved: line names the edits, and they are in the moved file.
outside q2
git -C "${B}" init -q && git -C "${B}" add -A && git -C "${B}" commit -qm board
printf '\n## Lessons\n\nNot committed yet.\n' >> "${B}/epics/alpha.md"; done_copy "${B}/epics/alpha.md" "${ROOT}/alpha2.want"
sw "${Q}" finish alpha
is "git board, uncommitted edits: finish exits 0 and the moved: line names them" \
  "0|moved: ${B}/epics/alpha.md -> ${B}/epics/done/alpha.md (it had edits git has not committed: the moved file holds them)" \
  "${rc}|$(cat "${ROOT}/sw.out")"
check "git board, uncommitted edits: they are in the moved file" same "${ROOT}/alpha2.want" "${B}/epics/done/alpha.md"
sw "${Q}" unblock
is "git board: after finish, unblock readies s" "ready: s" "$(grep '^ready: s' "${ROOT}/sw.out" || true)"
# The same board with every edit committed: the line has no note.
printf -- '---\nstatus: active\n---\n\n# zeta\n' > "${B}/epics/zeta.md"; git -C "${B}" add -A && git -C "${B}" commit -qm zeta
sw "${Q}" finish zeta
is "git board, all committed: the moved: line has no note" "0|moved: ${B}/epics/zeta.md -> ${B}/epics/done/zeta.md" "${rc}|$(cat "${ROOT}/sw.out")"

# --- A board outside the repo, not in git: reconcile finishes the story r, in review with its one PR
# merged, and moves its file to stories/done/r.md, which says status: done.
outside q3
printf -- '---\nstatus: review\nkind: code\nprs: https://github.com/o/r/pull/21\n---\n\n# r\n' > "${B}/stories/r.md"
echo '{"state":"MERGED"}' > "${ROOT}/pr21.state"
sw "${Q}" reconcile
is "outside, reconcile: it exits 0 and moves r to stories/done/" \
  "0|moved: ${B}/stories/r.md -> ${B}/stories/done/r.md" "${rc}|$(grep '^moved: ' "${ROOT}/sw.out" || true)"
is "outside, reconcile: stories/done/r.md says status: done" "status: done" "$(grep '^status:' "${B}/stories/done/r.md" || true)"

# --- A board in the repo: finish deletes the epic in its board PR, and makes no done/ folder, in the
# main checkout or the board PR's worktree.
mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf '.swarm/\n.claude/\n' > "${P}/.gitignore"
git -C "${P}" symbolic-ref HEAD refs/heads/main; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
# The story x counts in e, and its PR is open: the merge queue dropped it, say. finish refuses, naming the
# PR, and opens no board PR. Once x's branch has no open PR, finish goes on as below.
printf -- '---\nstatus: review\nkind: code\nepic: e\nprs: [https://github.com/o/r/pull/11]\n---\n\n# x\n' > "${P}/docs/stories/x.md"
echo '{"state":"MERGED"}' > "${ROOT}/pr11.state"
git -C "${P}" add -A && git -C "${P}" commit -qm init && git -C "${P}" push -q -u origin main
mkdir -p "${FX}"; echo '[{"url":"https://github.com/o/r/pull/9","headRefName":"story/x","isCrossRepository":false}]' > "${FX}/prlist.x"
: > "${ROOT}/gh.log"
sw "${P}" finish e
is "an open story PR: finish exits 1 and prints no deleted: line" "1|" "${rc}|$(cat "${ROOT}/sw.out")"
is "an open story PR: finish names it and its story" \
  "swarm: finish: epic e has an open story PR: https://github.com/o/r/pull/9 (x); finish it once each has merged, or once the user closes one the epic no longer needs" \
  "$(cat "${ROOT}/sw.err")"
check "an open story PR: finish read x's open PRs on its branch" grep -q -- "^pr list -R o/r --head story/x --state open" "${ROOT}/gh.log"
check "an open story PR: no board PR opened" test "$(grep -c '^pr create' "${ROOT}/gh.log")" -eq 0
check "an open story PR: no board PR worktree" test ! -e "${ROOT}/proj-wt/_board-finish-e"
# x's own PR closed, combined into #11, which its prs: names (in YAML's [ ], which pr_words takes) and which is
# open on another branch.
echo '[]' > "${FX}/prlist.x"; echo '{"state":"OPEN"}' > "${ROOT}/pr11.state"
sw "${P}" finish e
is "a combined PR in prs:, open: finish refuses, naming it" \
  "1|swarm: finish: epic e has an open story PR: https://github.com/o/r/pull/11 (x); finish it once each has merged, or once the user closes one the epic no longer needs" \
  "${rc}|$(cat "${ROOT}/sw.err")"
echo '{"state":"MERGED"}' > "${ROOT}/pr11.state"
# A story y planned into e on origin's main and not pulled here, whose PR is open: the board PR's worktree, which
# holds origin's main as just fetched, has it, so finish refuses and removes that worktree.
git clone -q "${ROOT}/origin.git" "${ROOT}/other-clone"
printf -- '---\nstatus: ready\nkind: code\nepic: e\n---\n\n# y\n' > "${ROOT}/other-clone/docs/stories/y.md"
git -C "${ROOT}/other-clone" add -A && git -C "${ROOT}/other-clone" commit -qm y && git -C "${ROOT}/other-clone" push -q origin HEAD:main
echo '[{"url":"https://github.com/o/r/pull/12","headRefName":"story/y","isCrossRepository":false}]' > "${FX}/prlist.y"
sw "${P}" finish e
is "a story only origin's main has, with an open PR: finish refuses, naming it" \
  "1|swarm: finish: epic e has an open story PR: https://github.com/o/r/pull/12 (y); finish it once each has merged, or once the user closes one the epic no longer needs" \
  "${rc}|$(cat "${ROOT}/sw.err")"
check "a story only origin's main has: the board PR's worktree is removed" test ! -e "${ROOT}/proj-wt/_board-finish-e"
check "a story only origin's main has: no board PR opened" test "$(grep -c '^pr create' "${ROOT}/gh.log")" -eq 0
echo '[]' > "${FX}/prlist.y"
sw "${P}" finish e
is "in the repo: finish prints the board PR and its merge --board" \
  "0|deleted: docs/epics/e.md in the board PR ${URL}|land it: swarm.sh merge --board ${URL}" "${rc}|$(paste -sd'|' - < "${ROOT}/sw.out")"
check "in the repo: no done/ folder in the main checkout" test ! -e "${P}/docs/epics/done"
check "in the repo: no done/ folder in the board PR's worktree" test ! -e "${ROOT}/proj-wt/_board-finish-e/docs/epics/done"
check "in the repo: the board PR's worktree has the epic deleted" test ! -e "${ROOT}/proj-wt/_board-finish-e/docs/epics/e.md"

finish finish
