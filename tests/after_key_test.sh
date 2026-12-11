#!/usr/bin/env bash
# after_key_test.sh — a kind: lead story whose after: names its own epic does not count in it: an epic
# that had code stories planned, with only such a story open, counts as done in next and
# status, and the story is still listed as a lead story. With the after: line removed, the epic is
# open in both. An epic whose only story ever was an after: one is planned, never done.
# A throwaway board in git: the active epic alpha, whose stories are the lead story check and a code
# story, and the active epic beta, which depends_on alpha. herdr and gh are stubbed to fail.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
P="${ROOT}/proj"
# The claude stub goes first on PATH, so no run here reaches the real claude.
mkdir -p "${ROOT}/stub-bin" "${ROOT}/tmp"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/stub-bin/claude"
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/stub-bin/herdr"
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/stub-bin/gh"
chmod +x "${ROOT}/stub-bin/herdr" "${ROOT}/stub-bin/gh"
export PATH="${ROOT}/stub-bin:${PATH}" TMPDIR="${ROOT}/tmp" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
unset COLUMNS LINES

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}
has() { grep -qF -- "$1" <<< "$2"; }

item() { # <path under docs> <front-matter line>...
  local path="${P}/docs/$1" title; shift
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

run() { # <command> — swarm.sh <command> in the project, outside herdr
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" "$1" 2>&1) || true
}
commit() { # <subject> — commit the whole board
  git -C "${P}" add -A && git -C "${P}" -c user.name=t -c user.email=t@example.com commit -qm "$1"
}
# first <output> — its first line: next's step.
# first <out> — next's step: its first line past the `lead <slug> is ready and holds ...` front lines.
first() { sed '/^lead .* is ready and holds .*, exit: do its steps, then swarm.sh finish /d' <<< "$1" | sed -n 1p; }
# step <status output> — the step under status's Next heading.
step() { sed -n '/^Next$/{n;s/^  //;p;}' <<< "$1"; }

mkdir -p "${P}/docs/stories" && git -C "${P}" init -q
echo "# Stories" > "${P}/docs/stories/README.md"   # init's mark of a board
item epics/alpha.md 'status: active'
item epics/beta.md 'status: active' 'depends_on: [alpha]'
commit "epics"   # a history to read from the start: no history reads as planned (epic_planned)

# alpha's code story is done and its after: story waits: alpha counts as done, so beta can be planned.
item stories/built.md 'status: done' 'kind: code' 'epic: alpha'
out="$(run next)"
check "next: with no after: story, a done code story alone still holds the epic after it" test "$(first "${out}")" = "done"
item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha' 'after: alpha'
out="$(run next)"
check "next: an after: lead story leaves its epic done, so the epic after it is planned" test "$(first "${out}")" = "plan-epic beta"
out="$(run status)"
check "status: an after: lead story leaves its epic done" test "$(step "${out}")" = "plan-epic beta"
check "status: the after: story is listed as a lead story" has "lead: check" "${out}"

# after: is read as a slug list: brackets, quotes, a comment, trailing spaces and a CR name alpha.
for v in '[alpha]' '[alpha, beta]' '"alpha"' 'alpha  # once the code is in' 'alpha   ' $'alpha\r'; do
  item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha' "after: ${v}"
  out="$(run next)"
  check "next: after: ${v%$'\r'}$([[ "${v}" == *$'\r' ]] && echo ' (CRLF)') names its epic" test "$(first "${out}")" = "plan-epic beta"
done
item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha' 'after: alpha'

# built merged and left the board; an earlier after: story of alpha finished too. History says alpha
# was planned, so it is still done.
item stories/old-check.md 'status: review' 'kind: lead' 'epic: alpha' 'after: alpha'
commit "board"
# finish on a board outside the repo deletes the file and commits nothing: alpha is still done.
rm "${P}/docs/stories/built.md"
out="$(run next)"
check "next: an epic whose code story was deleted and not committed is done" test "$(first "${out}")" = "plan-epic beta"
git -C "${P}" checkout -q -- docs/stories/built.md
git -C "${P}" rm -q docs/stories/built.md && commit "Merge pull request #1 from o/story/built"
git -C "${P}" rm -q docs/stories/old-check.md && commit "Merge pull request #2 from o/story/old-check"
out="$(run next)"
check "next: an epic whose code story finished and left the board is done" test "$(first "${out}")" = "plan-epic beta"
# The after: story done but still on the board: alpha, built and gone, stays done, never planned again.
item stories/check.md 'status: done' 'kind: lead' 'epic: alpha' 'after: alpha'
out="$(run next)"
check "next: an epic whose code left the board and whose after: story is done is not planned again" test "$(first "${out}")" = "plan-epic beta"
item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha' 'after: alpha'

# With beta gone, nothing is left but the lead's: next stops at the gate and lists check, and alpha,
# done, is not planned again.
mv "${P}/docs/epics/beta.md" "${ROOT}/beta.md"
out="$(run next)"
check "next: the after: story is listed as a lead story" has "lead: check" "${out}"
check "next: the after: story's done epic is not planned again" test "$(first "${out}")" = "gate"
mv "${ROOT}/beta.md" "${P}/docs/epics/beta.md"

# A draft or later epic is not planned, so an after: story never makes it done: beta waits.
for st in draft later; do
  item epics/alpha.md "status: ${st}"
  out="$(run next)"
  check "next: a ${st} epic with only an after: story holds the epic after it" test "$(first "${out}")" = "gate"
  check "next: a ${st} epic with only an after: story is still waiting on you" has "${st} epic: alpha" "${out}"
done
item epics/alpha.md 'status: active'

# An after: that names anything but the story's own epic is ignored: the story holds alpha open.
for v in beta tbd '[beta, tbd]'; do
  item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha' "after: ${v}"
  out="$(run next)"
  check "next: after: ${v} (not its epic) holds its epic open" test "$(first "${out}")" = "gate"
done

# kind is read state-aware, as next reads it: a board-state kind: lead over the file's kind: code
# makes it an after: story, as next reads it.
item stories/check.md 'status: ready' 'kind: code' 'epic: alpha' 'after: alpha'
mkdir -p "${P}/.swarm/board-state/stories" && echo 'kind: lead' > "${P}/.swarm/board-state/stories/check"
out="$(run next)"
check "next: a board-state kind: lead makes it an after: story" test "$(first "${out}")" = "plan-epic beta"
rm -r "${P}/.swarm/board-state"

# Without after: the lead story holds alpha open, so beta waits and next stops at the gate.
item stories/check.md 'status: ready' 'kind: lead' 'epic: alpha'
out="$(run next)"
check "next: without after: the lead story holds its epic open" test "$(first "${out}")" = "gate"
check "next: its front line names alpha and beta, which waits on alpha" has "lead check is ready and holds alpha beta, exit: do its steps, then swarm.sh finish check" "${out}"
check "next: the gate lists it as a lead story" has "lead: check" "${out}"
out="$(run status)"
check "status: without after: the epic is open" test "$(step "${out}")" = "gate"
check "status: without after: the story is listed as a lead story" has "lead: check" "${out}"

# A check story written before /plan-epic: gamma's only story ever is an after: one. gamma is planned,
# not done: delta waits, and unblock leaves a story that depends on gamma blocked.
rm "${P}"/docs/epics/*.md "${P}"/docs/stories/check.md
item epics/gamma.md 'status: active'
item epics/delta.md 'status: active' 'depends_on: [gamma]'
item stories/gcheck.md 'status: ready' 'kind: lead' 'epic: gamma' 'after: gamma'
item stories/waiter.md 'status: blocked' 'kind: code' 'depends_on: [gamma]'
out="$(run next)"
check "next: an epic whose only story is an after: one is planned" test "$(first "${out}")" = "plan-epic gamma"
out="$(run status)"
check "status: an epic whose only story is an after: one is planned" test "$(step "${out}")" = "plan-epic gamma"
out="$(run unblock)"
check "unblock: a story that depends on an epic with only an after: story stays blocked" test "$(grep -c waiter <<< "${out}")" -eq 0
# Once gamma's code is planned and done, it is done: unblock readies the story.
item stories/gcode.md 'status: done' 'kind: code' 'epic: gamma'
out="$(run unblock)"
check "unblock: a story that depends on a done epic with an after: story is readied" has "waiter" "${out}"

# A board outside the repo and not in git has no history to read, which never reads as unplanned:
# alpha, built and gone, keeps only its after: story and is done, never planned again.
Q="${ROOT}/ext"
mkdir -p "${Q}/proj/.claude/swarm" "${Q}/board/stories" "${Q}/board/epics" && git -C "${Q}/proj" init -q
printf 'board_dir = ../board\n' > "${Q}/proj/.claude/swarm/config"
echo "# Stories" > "${Q}/board/stories/README.md"
printf -- '---\nstatus: active\n---\n\n# alpha\n' > "${Q}/board/epics/alpha.md"
printf -- '---\nstatus: active\ndepends_on: [alpha]\n---\n\n# beta\n' > "${Q}/board/epics/beta.md"
printf -- '---\nstatus: ready\nkind: lead\nepic: alpha\nafter: alpha\n---\n\n# check\n' > "${Q}/board/stories/check.md"
out="$( (cd "${Q}/proj" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" next 2>&1) || true)"
check "next: on a board not in git, an epic with only an after: story is done, not planned again" test "$(first "${out}")" = "plan-epic beta"

# A deleted lead story whose after: is in brackets is read through _reader slug-list. With that read
# failing (BAD's swarm exits 2 for it), whether the story waited on its epic is not known, so it counts
# as no finished work: not in stories_finished, epic_deleted_here or epic_story_gone. after: [elsewhere]
# names another epic, so with a good read the story counts, as it did before.
BAD="${ROOT}/bad-slug"; mkdir -p "${BAD}"
# shellcheck disable=SC2016 # the $1, $2 and $@ are the wrapper's own
printf '#!/bin/sh\ncase "$1 $2" in "_reader slug-list") echo "swarm: _reader slug-list: made to fail" >&2; exit 2 ;; esac\nexec "%s" "$@"\n' "${SWARMDEV_BIN}" > "${BAD}/swarm"
chmod +x "${BAD}/swarm"
run_bin() { # <binary> <command> [arg] — swarm.sh <command> in the project with that binary
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT SWARMDEV_BIN="$1" bash "${SWARM}" "${@:2}" 2> /dev/null) || true
}
P="${ROOT}/fail"
mkdir -p "${P}/docs/stories" && git -C "${P}" init -q
echo "# Stories" > "${P}/docs/stories/README.md"
# epic_story_gone: sigma's code story finished, then sigma's file was dropped and added again, and
# since then only its lead story left the board. With a good read that story is sigma's work, so sigma
# is built; with the read failing, nothing of the new sigma left the board, so it has no stories yet.
item epics/sigma.md 'status: active'
item stories/scode.md 'status: review' 'kind: code' 'epic: sigma'
commit "sigma"
git -C "${P}" rm -q docs/stories/scode.md && commit "Merge pull request #3 from o/story/scode"
git -C "${P}" rm -q docs/epics/sigma.md && commit "drop sigma"
item epics/sigma.md 'status: active'
item stories/scheck.md 'status: review' 'kind: lead' 'epic: sigma' 'after: [elsewhere]'
commit "sigma again"
git -C "${P}" rm -q docs/stories/scheck.md && commit "Merge pull request #4 from o/story/scheck"
check "next: with a good read, an epic whose lead story merged since it was added is built" \
  test "$(first "$(run_bin "${SWARMDEV_BIN}" next)")" = "conduct sigma"
check "next: with slug-list failing, that lead story is no work of the epic, which is not built" \
  test "$(first "$(run_bin "${BAD}/swarm" next)")" = "plan-epic sigma"
# stories_finished: omega's only story, a lead one, merged and left the board. tau's waited on tau.
item epics/omega.md 'status: active'
item epics/tau.md 'status: active'
item stories/ocheck.md 'status: review' 'kind: lead' 'epic: omega' 'after: [elsewhere]'
item stories/tcheck.md 'status: review' 'kind: lead' 'epic: tau' 'after: [tau]'
commit "omega and tau"
git -C "${P}" rm -q docs/stories/ocheck.md docs/stories/tcheck.md && commit "Merge pull request #5 from o/story/ocheck"
check "_epic-planned: with a good read, a merged lead story whose after: names another epic is planned work" \
  test "$(run_bin "${SWARMDEV_BIN}" _epic-planned omega)" = "yes"
check "_epic-planned: with a good read, a merged lead story that waited on its epic is no planned work" \
  test "$(run_bin "${SWARMDEV_BIN}" _epic-planned tau)" = "no"
check "_epic-planned: with slug-list failing, stories_finished does not count the merged lead story" \
  test "$(run_bin "${BAD}/swarm" _epic-planned omega)" = "no"
# epic_deleted_here: rho's lead story is deleted and the deletion is not committed.
item epics/rho.md 'status: active'
item stories/rcheck.md 'status: ready' 'kind: lead' 'epic: rho' 'after: [elsewhere]'
commit "rho"
rm "${P}/docs/stories/rcheck.md"
check "_epic-planned: with a good read, a lead story deleted and not committed is planned work" \
  test "$(run_bin "${SWARMDEV_BIN}" _epic-planned rho)" = "yes"
check "_epic-planned: with slug-list failing, epic_deleted_here does not count the deleted lead story" \
  test "$(run_bin "${BAD}/swarm" _epic-planned rho)" = "no"

# epic_planned: kappa's only story, a lead one still on the board, counts in it with a good read. With
# the read failing it counts nothing: _unblock-scan and _next-front ask this of an epic whose open
# stories are all after: ones, and a yes would read kappa as done.
item epics/kappa.md 'status: active'
item stories/kcheck.md 'status: ready' 'kind: lead' 'epic: kappa' 'after: [elsewhere]'
commit "kappa"
check "_epic-planned: with a good read, a lead story on the board whose after: names another epic is planned work" \
  test "$(run_bin "${SWARMDEV_BIN}" _epic-planned kappa)" = "yes"
check "_epic-planned: with slug-list failing, a lead story on the board is no planned work" \
  test "$(run_bin "${BAD}/swarm" _epic-planned kappa)" = "no"

if [[ ${fails} -eq 0 ]]; then echo "all passed"; else echo "${fails} failed"; exit 1; fi
