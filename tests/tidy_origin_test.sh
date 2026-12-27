#!/usr/bin/env bash
# tidy_origin_test.sh — swarm.sh tidy --delete-origin deletes a board/* or release/v* branch on origin only
# when a PR on its tip merged or closed, none of its own is open and no open PR is stacked on it. It keeps
# every other one, saying why: a read that failed, and a branch that moved after it was read, among them. A
# rate limit stops it, a failed ls-remote starts nothing, and an agent's call or one with another argument
# is refused. It never reads a story/* branch, and plain tidy and tidy --yes never read origin this way.
# origin is a local bare repo. gh, git and herdr are stubs on PATH that log each call. gh answers pr list
# from the file ${ROOT}/answers/<head or base>/<branch>: its JSON, or fail, or limit; [] with no file. git is the
# real one, but ls-remote fails while ${ROOT}/ls-remote.fail exists.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

P="${ROOT}/proj"; O="${ROOT}/origin.git"; WT="${ROOT}/proj-wt/gone"
mkdir -p "${P}/.claude/swarm" "${P}/board/stories" "${P}/.swarm" "${ROOT}/bin"
printf 'board_dir = board\n' > "${P}/.claude/swarm/config"
echo .swarm/ > "${P}/.gitignore"
echo story > "${P}/board/stories/a.md"
git init -q --bare "${O}"; git -C "${O}" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q -b main
git -C "${P}" add -A
git -C "${P}" commit -qm init
git -C "${P}" remote add origin "${O}"
git -C "${P}" push -q -u origin main
# A worktree tidy --yes removes: its story is off the board, and its HEAD is on origin.
git -C "${P}" worktree add -q -b story/gone "${WT}" origin/main

printf '#!/bin/sh\nR="%s"; GIT="%s"\n' "${ROOT}" "$(command -v git)" | tee "${ROOT}/bin/git" "${ROOT}/bin/herdr" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/git" <<'STUB'
echo "$*" >> "$R/git.log"
case " $* " in *" ls-remote "*) [ ! -e "$R/ls-remote.fail" ] || { echo "fatal: could not read from remote" >&2; exit 128; } ;; esac
exec "$GIT" "$@"
STUB
cat >> "${ROOT}/bin/herdr" <<'STUB'
echo "$*" >> "$R/herdr.log"
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  *) echo "stub: unexpected herdr $*" >&2; exit 1 ;;
esac
STUB
# board/g's --base read pushes a new commit to it, so the branch moves after ls-remote gave its tip.
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "$R/gh.log"
[ "$1 $2 $3" = "pr list -R" ] || { echo "stub: unexpected gh $*" >&2; exit 1; }
[ "$5 $6" != "--base board/g" ] || "$GIT" -C "$R/origin.git" update-ref refs/heads/board/g refs/heads/main
f="$R/answers/${5#--}/$6"
[ -e "$f" ] || { echo '[]'; exit 0; }
case "$(cat "$f")" in
  fail) echo "HTTP 502: Bad Gateway" >&2; exit 1 ;;
  limit) echo "GraphQL: API rate limit exceeded for user ID 1." >&2; exit 1 ;;
  *) cat "$f" ;;
esac
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/git" "${ROOT}/bin/herdr"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
has() { if grep -qF -- "$2" "$3"; then echo "ok   $1"; else echo "FAIL $1: no '$2' in: $(cat "$3")"; fails=$((fails + 1)); fi; }
# tidy [VAR=value]... [--] <args> — swarm.sh tidy in the project with those variables; sets rc, stdout in
# out and stderr in err, each call logged afresh.
tidy() {
  local vars=(); while [[ "$1" != -- ]]; do vars+=("$1"); shift; done; shift
  rc=0; : > "${ROOT}/gh.log"; : > "${ROOT}/git.log"; : > "${ROOT}/herdr.log"
  (cd "${P}" && env -u SWARM_PROJECT -u SWARM_AGENT -u SWARM_GH_CALLER -u SWARM_GH_VIA -u HERDR_ENV -u HERDR_PANE_ID PATH="${ROOT}/bin:${PATH}" \
    ${vars[@]+"${vars[@]}"} bash "${SWARM}" tidy "$@" > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
}
heads() { git -C "${O}" for-each-ref --format='%(refname:lstrip=2)' refs/heads/board refs/heads/release refs/heads/story | paste -sd' ' -; }
tip() { git -C "${O}" rev-parse "refs/heads/$1"; }
short() { tip "$1" | cut -c1-7; }
# answer <head|base> <branch> <text> — what gh answers for that read.
answer() { mkdir -p "$(dirname "${ROOT}/answers/$1/$2")"; printf '%s\n' "$3" > "${ROOT}/answers/$1/$2"; }
# pr <branch> <state> [head] — the branch's one PR, on its tip or on head.
pr() { answer head "$1" "[{\"state\":\"$2\",\"headRefOid\":\"${3:-$(tip "$1")}\"}]"; }

BRANCHES=(board/a board/b board/c board/d board/e board/f board/f2 board/g release/v1.0.0 story/h)
# fresh — origin's branches again, each with a commit of its own, and gh's answers for them.
fresh() {
  local b
  rm -rf "${ROOT}/answers"
  for b in "${BRANCHES[@]}"; do
    git -C "${O}" update-ref "refs/heads/${b}" "$(git -C "${O}" commit-tree 'main^{tree}' -p main -m "${b}")"
    pr "${b}" MERGED
  done
  pr board/b CLOSED
  answer head board/c "[{\"state\":\"MERGED\",\"headRefOid\":\"$(tip board/c)\"},{\"state\":\"OPEN\",\"headRefOid\":\"$(tip board/a)\"}]"
  answer base board/d '[{"number":7}]'
  answer head board/e fail
  answer base board/f fail
  answer base board/f2 'no JSON'
  pr release/v1.0.0 MERGED "$(tip board/a)"
}
fresh
# A tag with a branch's name: a delete by the short name is ambiguous, and with the branch gone would take the tag.
git -C "${O}" tag board/a main

# --- The whole rule, outside herdr.
a="$(short board/a)" b="$(short board/b)" v="$(short release/v1.0.0)"
tidy -- --delete-origin
is "it exits 1, as three reads and a delete failed" 1 "${rc}"
is "it deletes the merged and the closed branch, and keeps every other one" \
  "board/c board/d board/e board/f board/f2 board/g release/v1.0.0 story/h" "$(heads)"
is "a tag with a deleted branch's name stays" board/a "$(git -C "${O}" tag)"
is "it gives each branch a line with its reason, then the count" "deleted board/a (its PR MERGED at tip ${a})
deleted board/b (its PR CLOSED at tip ${b})
kept board/c: it has an open PR
kept board/d: an open PR is stacked on it
kept board/e: its --head read failed: HTTP 502: Bad Gateway
kept board/f: its --base read failed: HTTP 502: Bad Gateway
kept board/f2: its --base read gave no JSON list
kept board/g: its delete failed
kept release/v1.0.0: no PR has its tip ${v}
deleted 2 of 9 board and release branches on origin" "$(sed 's/^\(kept board\/g: its delete failed\): .*/\1/' "${ROOT}/out")"
has "board/g, which moved after it was read, is named with git's reason" "(stale info)" "${ROOT}/out"
is "board/g is at the commit it moved to" "$(tip main)" "$(tip board/g)"
is "no gh call names a story branch" "" "$(grep story/ "${ROOT}/gh.log" || true)"
is "it reads origin's branches once" 1 "$(grep -c ls-remote "${ROOT}/git.log")"
is "it makes no herdr call" "" "$(cat "${ROOT}/herdr.log")"
is "it leaves a worktree tidy --yes would remove" yes "$([[ -d "${WT}" ]] && echo yes || echo no)"
is "gh-calls.tsv has its calls as swarm.sh tidy's" yes "$(grep -q 'swarm\.sh tidy' "${P}/.swarm/gh-calls.tsv" && echo yes || echo no)"
is "it logs no events.tsv line" "" "$(cat "${P}/.swarm/events.tsv" 2>/dev/null || true)"

# --- GitHub's rate limit on the third branch's read.
fresh; answer head board/c limit
tidy -- --delete-origin
is "a rate limit exits 1" 1 "${rc}"
is "it deletes only what it settled before the limit" "board/c board/d board/e board/f board/f2 board/g release/v1.0.0 story/h" "$(heads)"
is "it says where it stopped and how many it left" "stopped at board/c: GitHub's rate limit refused a read; 7 of 9 branches left unread
deleted 2 of 9 board and release branches on origin" "$(tail -n 2 "${ROOT}/out")"
is "it makes no gh call after the limit" "pr list -R ${O} --head board/c --state all --json state,headRefOid --limit 100" "$(tail -n 1 "${ROOT}/gh.log")"

# --- Calls that start nothing.
fresh; all="$(heads)"
touch "${ROOT}/ls-remote.fail"
tidy -- --delete-origin
rm "${ROOT}/ls-remote.fail"
is "a failed ls-remote exits 1 with no gh call, and deletes nothing" "1||${all}" "${rc}|$(cat "${ROOT}/gh.log")|$(heads)"
has "it says ls-remote failed, with git's reason" "git ls-remote failed, so nothing was deleted: fatal: could not read from remote" "${ROOT}/err"

# refused <what> <text> [VAR=value]... -- <args> — inside herdr, where a call that fell through to tidy --yes
# would remove the worktree.
refused() {
  local what="$1" text="$2"; shift 2
  tidy HERDR_ENV=1 HERDR_PANE_ID=w:1 "$@"
  is "${what}: exits 1 with no push, ls-remote or gh call, and removes nothing" "1|||yes|${all}" \
    "${rc}|$(grep -E ' (push|ls-remote) ' "${ROOT}/git.log" || true)|$(cat "${ROOT}/gh.log")|$([[ -d "${WT}" ]] && echo yes || echo no)|$(heads)"
  has "${what}: says why" "${text}" "${ROOT}/err"
}
refused "SWARM_AGENT set" "an agent's session deletes no branch on origin" SWARM_AGENT=build-x -- --delete-origin
refused "SWARM_GH_CALLER set" "an agent's session deletes no branch on origin" SWARM_GH_CALLER=build-x -- --delete-origin
refused "a word after the flag" "--delete-origin takes nothing before or after it" -- --delete-origin x
refused "the flag after --yes" "--delete-origin takes nothing before or after it" -- --yes --delete-origin
refused "the flag after a word" "--delete-origin takes nothing before or after it" -- x --delete-origin

# --- The other forms never read origin's branches or their ended PRs.
for form in "" --yes; do
  tidy HERDR_ENV=1 HERDR_PANE_ID=w:1 -- ${form:+"${form}"}
  is "tidy ${form:-with no flag} exits 0 with no ls-remote, push or --state all read" "0||${all}" \
    "${rc}|$(grep -hE '(^| )(ls-remote|push)( |$)|--state all' "${ROOT}/git.log" "${ROOT}/gh.log" || true)|$(heads)"
done
is "tidy --yes removed the worktree the runs above left" no "$([[ -d "${WT}" ]] && echo yes || echo no)"

# --- Runs with nothing left unsettled exit 0.
for ref in board/c board/d board/e board/f board/f2 board/g release/v1.0.0; do git -C "${O}" update-ref -d "refs/heads/${ref}"; done
tidy -- --delete-origin
is "a run that settles every branch exits 0" "0|story/h" "${rc}|$(heads)"
tidy -- --delete-origin
is "with no such branch it says so, exits 0 and makes no gh call" "0|no board/* or release/v* branch on origin|" "${rc}|$(cat "${ROOT}/out")|$(cat "${ROOT}/gh.log")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
