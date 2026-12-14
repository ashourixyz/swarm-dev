#!/usr/bin/env bash
# finished_test.sh — which finished stories swarm.sh next counts, read from outside: each case's story
# is in an active epic of its own, deleted from a board under board/ by a commit, with no story file
# left in the epic. next sends a built epic (one whose story counts as finished) to conduct, and an
# epic whose story does not count to planning. A story counts when its deleting commit names
# story/<slug>, or is the story's own work (it also changes a file that is not the board's own nor a
# repo-root *.md, under a subject that names no board/, close/ or epic/ branch), or events.tsv
# finished it (finish ok, reconcile finished), or its deleted file's status was done or review or it
# listed prs. A re-scope counts as nothing, a slug added again is open, and an after: story never
# counts. A slug counts once, in its newest deletion's epic. Every case shares one project, read by the next runs of finished_epics.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
# The claude stub goes first on PATH, so no swarm.sh next run here reaches the real claude.
mkdir -p "${ROOT}/bin" && cp "${REPO}/tests/claude_stub.sh" "${ROOT}/bin/claude"
export PATH="${ROOT}/bin:${PATH}"
fails=0
Q="${ROOT}/repo"; B="${Q}/board"
GQ=(git -C "${Q}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false)
mkdir -p "${B}/stories" "${B}/epics" "${B}/hld" "${B}/.obsidian" "${Q}/src" "${Q}/.claude/swarm" "${Q}/.swarm"
echo "board_dir = board" > "${Q}/.claude/swarm/config"
git -C "${Q}" init -q -b main

# finished_epics — run swarm.sh next in the current directory until its step is no conduct, writing
# each conduct epic's conductor report so the next run moves on, then remove those reports. It prints
# "built <epic>" for each epic a conduct step named, then "open <epic>" for the plan-epic step's epic
# and each epic an idle line says has no plan running, sorted. A next that fails prints "failed".
finished_epics() {
  local out="" step="" epic n=0 reports=() open
  while :; do
    out="$(env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" next 2>&1)" || { echo "failed: ${out}"; break; }
    # The step is the first line past the idle line each report written below gets.
    step="$(sed '/^idle: conductor .* has reported (.*), exit: read .* and relay it, then swarm.sh close .*$/d' <<< "${out}" | sed -n 1p)"
    [[ "${step}" == "conduct "* && ${n} -lt 40 ]] || break
    epic="${step#conduct }"; echo "built ${epic}"
    : > ".swarm/conduct-${epic}.report.md"; reports+=(".swarm/conduct-${epic}.report.md"); n=$((n + 1))
  done
  open="$({ sed -n 's/^plan-epic //p' <<< "${step}"
    sed -n 's/^idle: epic \([^ ]*\) has no plan running, .*/\1/p' <<< "${out}"; } | sort)"
  while IFS= read -r epic; do [[ -z "${epic}" ]] || echo "open ${epic}"; done <<< "${open}"
  rm -f ${reports[@]+"${reports[@]}"}
}

# Each case <c> is an active epic e-<c> with one story s-<c>: the front-matter lines given, then
# status ready and kind code where they give none, and no prs:, so only its deleting commit can
# finish it.
case_story() { # <c> [<front-matter line>...]
  local c="$1" k; shift
  printf -- '---\nstatus: active\n---\n\n# e-%s\n' "${c}" > "${B}/epics/e-${c}.md"
  {
    echo "---"; echo "epic: e-${c}"; printf '%s\n' "$@"
    for k in "status: ready" "kind: code"; do [[ " $* " == *" ${k%% *} "* ]] || echo "${k}"; done
    printf -- '---\n\n# s-%s\n' "${c}"
  } > "${B}/stories/s-${c}.md"
}
for c in named code beside bak hld obs root rescope bookcode fin rec failed twice again; do case_story "${c}"; done
case_story wasdone "status: done"; case_story review "status: review"
case_story prs "prs: [https://github.com/o/r/pull/1]"
case_story after "kind: lead" "after: e-after" "status: done"
echo "# HLD" > "${B}/hld/plan.md"; echo '{}' > "${B}/.obsidian/app.json"; echo 1 > "${Q}/src/a"; echo "# Status" > "${Q}/STATUS.md"
"${GQ[@]}" add -A && "${GQ[@]}" commit -qm "seed"

# drop <c> <subject> [<path> <line>]... — one commit that deletes s-<c> and writes each <line> to its
# <path> under the repo.
drop() {
  local c="$1" subject="$2"; shift 2
  "${GQ[@]}" rm -q "board/stories/s-${c}.md"
  while [[ $# -ge 2 ]]; do mkdir -p "$(dirname "${Q}/$1")"; echo "$2" >> "${Q}/$1"; shift 2; done
  "${GQ[@]}" add -A && "${GQ[@]}" commit -qm "${subject}"
}
drop named "Merge pull request #1 from o/story/s-named"                 # names its branch, board only
drop code "Ship the code" src/a 2                                       # its own work, in code
drop beside "Ship the runbook" board/operations.md "# Ops"              # its own work, beside the board
drop bak "Ship the backup" board/README.md.bak old                      # README.md alone is the board's own
drop hld "Edit the plan" board/hld/plan.md more                         # only the board's hld/
drop obs "Tidy the vault" board/.obsidian/app.json '{"a":1}'            # only the board's .obsidian/
drop root "Note the status" STATUS.md ok                                # only a repo-root note
drop rescope "Merge pull request #2 from o/board/rescope"               # a re-scope
drop bookcode "Merge pull request #3 from o/close/bookcode" src/a 3     # bookkeeping, events.tsv silent
drop fin "Merge pull request #4 from o/board/fin" src/a 4               # bookkeeping, finish ok
drop rec "Merge pull request #5 from o/epic/rec" src/a 5                # bookkeeping, reconcile finished
drop failed "Merge pull request #6 from o/board/failed" src/a 6         # bookkeeping, finish failed
drop wasdone "Drop the done story"                                      # its last status was done
drop review "Drop the story in review"                                  # its last status was review
drop prs "Drop the story with a PR"                                     # it listed prs
drop again "Merge pull request #7 from o/story/s-again"                 # named, then added again below
drop after "Merge pull request #8 from o/story/s-after" src/a 8         # an after: story, named and done
drop twice "Merge pull request #9 from o/story/s-twice"                 # named, then back in e-twice2 below
# s-twice comes back in a new epic e-twice2 and its PR merges again: the slug counts once, in e-twice2,
# so e-twice, whose story finished first, is open.
mkdir -p "${B}/stories"
printf -- '---\nstatus: active\n---\n\n# e-twice2\n' > "${B}/epics/e-twice2.md"
printf -- '---\nepic: e-twice2\nstatus: ready\nkind: code\n---\n\n# s-twice\n' > "${B}/stories/s-twice.md"
"${GQ[@]}" add -A && "${GQ[@]}" commit -qm "Add s-twice in e-twice2"
drop twice "Merge pull request #10 from o/story/s-twice"
# s-again is back on the board, in no epic and done, so it is open and e-again holds no story. The
# git rm of the last story file took board/stories/ with it.
mkdir -p "${B}/stories"
printf -- '---\nstatus: done\nkind: code\n---\n\n# s-again\n' > "${B}/stories/s-again.md"
"${GQ[@]}" add -A && "${GQ[@]}" commit -qm "Add s-again again"
{
  printf '2026-12-01T00:00:00Z\tfinish\ts-fin\twa:pa\tok\n'
  printf '2026-12-01T00:01:00Z\treconcile\ts-rec\t-\tok (finished by its PR)\n'
  printf '2026-12-01T00:02:00Z\tfinish\ts-failed\twa:pa\tfailed (exit 1)\n'
} > "${Q}/.swarm/events.tsv"

out="$(cd "${Q}" && finished_epics)"
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; printf '     %s\n' "${out}"; fails=$((fails + 1)); fi
}
has() { grep -qxF "$1" <<< "${out}"; }
check "a commit that names story/<slug> finishes its story" has "built e-named"
check "a commit that also changes code finishes its story" has "built e-code"
check "a squash-merged story's work beside the board finishes it" has "built e-beside"
check "a commit that changes board/README.md.bak finishes its story" has "built e-bak"
check "a commit that changes only hld/ finishes no story" has "open e-hld"
check "a commit that changes only .obsidian/ finishes no story" has "open e-obs"
check "a commit that changes only a repo-root note finishes no story" has "open e-root"
check "a re-scope finishes no story" has "open e-rescope"
check "a bookkeeping commit's code is not the story's own work" has "open e-bookcode"
check "a bookkeeping commit's story that finish finished counts" has "built e-fin"
check "a bookkeeping commit's story that reconcile finished counts" has "built e-rec"
check "a bookkeeping commit's story whose finish failed does not count" has "open e-failed"
check "a deleted story whose status was done counts" has "built e-wasdone"
check "a deleted story whose status was review counts" has "built e-review"
check "a deleted story that listed prs counts" has "built e-prs"
check "a slug added again is open" has "open e-again"
check "an after: story never counts in its epic" has "open e-after"
check "a slug finished twice counts in its newest deletion's epic" has "built e-twice2"
check "a slug finished twice does not count in its older epic" has "open e-twice"
# Every epic once, and nothing else: a next that failed, or an epic in both lists, fails here.
want="$(printf 'built e-%s\n' bak beside code fin named prs rec review twice2 wasdone | sort; printf 'open e-%s\n' after again bookcode failed hld obs rescope twice root | sort)"
check "each epic is built or open, once" [ "$(grep '^built ' <<< "${out}" | sort; grep '^open ' <<< "${out}")" == "${want}" ]

[[ ${fails} -eq 0 ]]
