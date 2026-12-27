#!/usr/bin/env bash
# writer_bounds_test.sh — the writers' git, gh and herdr calls each stop at their family's bound:
# UNBLOCK_WAIT for open_pr and build_exists (swarm.sh unblock), SWARM_REMOVE_WAIT for internal/boarditem's
# RemoveItem and Unstart (swarm.sh finish and drop, on a board in the repo with a local bare origin), SWARM_HANDOVER_WAIT for
# internal/handover's Report (cmd/swarm/handover.go, swarm.sh handover). Each case runs a command
# twice, its override at 1: once with the named calls failing, once with them hanging (a stub that
# sleeps 30 s). The hung run ends within 10 s with the failing run's output and exit, so a hang fails
# as the call failing does.
# git, gh and herdr are stubs on PATH; the git stub runs the real git for every call it is not told to
# fail or hang.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
printf '[user]\n\tname = t\n\temail = t@t\n[init]\n\tdefaultBranch = main\n' > "${ROOT}/gitconfig"
export GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS
fails=0
LIMIT=10   # seconds a hung run may take: its bound is 1 s a call, and the stub sleeps 30
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}

# The stubs. Each logs its arguments to ${H}/calls-<program>. ${H}/act holds "<mode> <n> <program> <words>"
# lines: the <n>th call of <program> whose arguments hold <words> fails (mode fail) or sleeps 30 s first
# (mode hang), and logs a line to ${H}/fired.
H="${ROOT}/h"; BIN="${ROOT}/bin"; mkdir -p "${H}" "${BIN}" "${ROOT}/open"
REAL_GIT="$(command -v git)"
# stub <program> — the act check, then the rest of the stub from stdin.
stub() {
  { printf '#!/bin/sh\nH="%s"; PROG=%s; REAL_GIT="%s"\n' "${H}" "$1" "${REAL_GIT}"
    cat <<'STUB'
echo "$*" >> "$H/calls-${PROG}"
i=0
if [ -f "$H/act" ]; then
  while read -r mode n prog words; do
    i=$((i + 1))
    [ "${prog}" = "${PROG}" ] || continue
    case " $* " in *" ${words} "*) ;; *) continue ;; esac
    c=$(($(cat "$H/count.$i" 2>/dev/null || echo 0) + 1)); echo "$c" > "$H/count.$i"
    [ "$c" = "$n" ] || continue
    echo "${mode} ${PROG} ${words}" >> "$H/fired"
    [ "${mode}" != hang ] || sleep 30
    exit 1
  done < "$H/act"
fi
STUB
    cat
  } > "${BIN}/$1"
  chmod +x "${BIN}/$1"
}
stub git <<'STUB'
exec "${REAL_GIT}" "$@"
STUB
# gh: pr list --head <b> prints ${ROOT}/open/<b, / as ->, the open PR's URL, with --jq, else a JSON list
# of it (or []); pr create fails, so a board PR never opens.
printf 'O="%s"\n' "${ROOT}/open" | stub gh
cat >> "${BIN}/gh" <<'STUB'
case "$1 $2" in
  "pr list") h=""; jq=""; while [ $# -gt 0 ]; do [ "$1" = --head ] && h="$2"; [ "$1" = --jq ] && jq=1; shift; done
             f="$O/$(echo "$h" | tr / -)"
             if [ -n "$jq" ]; then [ ! -e "$f" ] || cat "$f"
             elif [ -e "$f" ]; then echo "[{\"number\":1,\"state\":\"OPEN\",\"url\":\"$(cat "$f")\",\"headRefOid\":\"x\"}]"
             else echo '[]'; fi ;;
  *) exit 1 ;;
esac
STUB
stub herdr <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) exit 1 ;;
esac
STUB

# act <mode> <spec> — set the stubs to <mode> the calls <spec> names, one "<n> <program> <words>" a line.
act() { local l; rm -f "${H}/fired" "${H}"/count.* "${H}"/calls-*; while IFS= read -r l; do echo "$1 ${l}"; done <<< "$2" > "${H}/act"; }
# sw <dir> <args>... — swarm.sh from <dir> with every override at 1, outside herdr unless HE=1; its
# output (both streams) in ${ROOT}/out, its exit in rc and its seconds in took.
sw() {
  local d="$1" t0="${SECONDS}"; shift; rc=0
  (cd "${d}" && env -u SWARM_PROJECT -u SWARM_AGENT -u HERDR_PANE_ID -u HERDR_ENV ${HE:+HERDR_ENV=1} PATH="${BIN}:${PATH}" \
    SWARM_UNBLOCK_WAIT=1 SWARM_REMOVE_WAIT=1 SWARM_HANDOVER_WAIT=1 bash "${SWARM}" "$@" > "${ROOT}/out" 2>&1) || rc=$?
  took=$((SECONDS - t0))
}
# both <name> <dir> <reset> <spec> <args>... — <reset>, then swarm.sh <args> in <dir> with <spec>'s calls
# failing; <reset> again, then with them hanging. The hung run fires each call, prints and exits as the
# failing run did, and ends within LIMIT seconds. SEEN, when set, is a command whose output joins
# each run's (a file the command wrote).
both() {
  local name="$1" dir="$2" reset="$3" spec="$4" want n; shift 4
  n="$(grep -c . <<< "${spec}")"
  "${reset}"; act fail "${spec}"; sw "${dir}" "$@"
  want="${rc}|$(grep -c . "${H}/fired" 2>/dev/null || echo 0)|$(cat "${ROOT}/out")${SEEN:+|$(${SEEN})}"
  check "${name}: each call fails in the failing run" "${n}" "$(grep -c '^fail ' "${H}/fired" 2>/dev/null || echo 0)"
  "${reset}"; act hang "${spec}"; sw "${dir}" "$@"
  check "${name}: the hung run prints and exits as the failing run" "${want}" \
    "${rc}|$(grep -c . "${H}/fired" 2>/dev/null || echo 0)|$(cat "${ROOT}/out")${SEEN:+|$(${SEEN})}"
  check "${name}: the hung run ends within ${LIMIT} s" yes "$(if ((took < LIMIT)); then echo yes; else echo "no, ${took} s"; fi)"
  rm -f "${H}/act" "${H}/fired" "${H}"/count.*
}

# --- unblock: child depends on par, ready with an open PR, so unblock stacks child on it (open_pr's
# remote get-url and gh pr list, build_exists' show-ref) in svc, a repo of its own with a bare origin.
"${REAL_GIT}" init -q --bare "${ROOT}/svc.git"
"${REAL_GIT}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
echo base > "${ROOT}/svc/f.txt"; "${REAL_GIT}" -C "${ROOT}/svc" add f.txt; "${REAL_GIT}" -C "${ROOT}/svc" commit -q -m init
"${REAL_GIT}" -C "${ROOT}/svc" push -q origin main
"${REAL_GIT}" -C "${ROOT}/svc" push -q origin main:story/par
echo https://github.com/o/svc/pull/1 > "${ROOT}/open/story-par"
U="${ROOT}/proj"; mkdir -p "${U}/.claude/swarm" "${U}/docs/stories"; : > "${U}/.claude/swarm/config"
story() { # <board> <slug> <front-matter line>...
  local f="$1/stories/$2.md" slug="$2"; rm -f "$(dirname "$1")/.swarm/board-state/stories/$2"; shift 2
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${slug}"; } > "${f}"
}
unblock_reset() {
  story "${U}/docs" par "status: ready" "kind: code" "repo: svc"
  story "${U}/docs" child "status: blocked" "kind: code" "repo: svc" "depends_on: [par]"
}
# The case is real: with no call failing, unblock stacks child.
unblock_reset; rm -f "${H}/act"; sw "${U}" unblock
check "unblock: with no call failing, it stacks child on par" "0|ready: child (stacked on par)" \
  "${rc}|$(grep '^ready: child' "${ROOT}/out" || true)"
both "unblock: open_pr's gh pr list" "${U}" unblock_reset "1 gh pr list -R" unblock
both "unblock: open_pr's git remote get-url" "${U}" unblock_reset "1 git remote get-url origin" unblock
both "unblock: build_exists' git show-ref" "${U}" unblock_reset "1 git show-ref -q --verify refs/heads/story/child" unblock

# --- finish and drop: a board in the repo, on a local bare origin. done-one is a story in review, esc an
# escalated one, and h an HLD with nothing left to plan.
P="${ROOT}/p"; "${REAL_GIT}" init -q --bare "${ROOT}/p.git"; "${REAL_GIT}" init -q "${P}"
"${REAL_GIT}" -C "${P}" remote add origin "${ROOT}/p.git"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/hld"; : > "${P}/.claude/swarm/config"
printf '.swarm/\n.claude/\n' > "${P}/.gitignore"
story "${P}/docs" done-one "status: review" "kind: code"
story "${P}/docs" esc "status: ready" "kind: lead" "escalated_from: code"
printf -- '---\nstatus: agreed\nplanned: [e1]\n---\n\n# h\n' > "${P}/docs/hld/h.md"
"${REAL_GIT}" -C "${P}" add -A; "${REAL_GIT}" -C "${P}" commit -qm init; "${REAL_GIT}" -C "${P}" push -q -u origin main
# board_reset — no board PR left from a run: its worktree, branch and origin branch go.
board_reset() {
  local n
  for n in finish-h finish-done-one drop-esc; do
    "${REAL_GIT}" -C "${P}" worktree remove --force "${ROOT}/p-wt/_board-${n}" >/dev/null 2>&1 || true
    "${REAL_GIT}" -C "${P}" branch -q -D "board/${n}" >/dev/null 2>&1 || true
    "${REAL_GIT}" -C "${P}" push -q origin --delete "board/${n}" >/dev/null 2>&1 || true
  done
  "${REAL_GIT}" -C "${P}" worktree prune
}
both "finish: remove_item's ls-tree of the HLD and unstart's branch -D" "${P}" board_reset \
  "1 git ls-tree --name-only origin/main -- docs/hld/h.md
1 git branch -q -D board/finish-h" finish h
both "finish: remove_item's show" "${P}" board_reset "1 git show origin/main:docs/hld/h.md" finish h
both "finish: remove_item's ls-tree of the epics" "${P}" board_reset \
  "1 git ls-tree --name-only origin/main -- docs/epics/" finish h
both "finish: remove_item's git rm and unstart's worktree remove" "${P}" board_reset \
  "1 git rm -q -- docs/stories/done-one.md
1 git worktree remove --force" finish done-one
# drop pushes board/drop-esc before gh pr create fails, so unstart's ls-remote finds it and push --delete
# runs; that ls-remote is the second, after board-pr start's.
both "drop: unstart's push --delete" "${P}" board_reset "1 git push -q origin --delete board/drop-esc" drop esc gone
both "drop: unstart's ls-remote" "${P}" board_reset "2 git ls-remote --exit-code origin refs/heads/board/drop-esc" drop esc gone

# --- handover: from P, into ${ROOT}/ho, inside herdr for its agent list.
handover_reset() { rm -rf "${ROOT}/ho"; }
# snapshot_errs — what snapshot.md says of the PRs and agents it could not read.
snapshot_errs() { grep -E 'gh pr list failed|herdr gave no agent list' "${ROOT}/ho/snapshot.md" 2>/dev/null || echo "no snapshot.md"; }
handover_reset; rm -f "${H}/act" "${H}"/calls-*; HE=1 sw "${P}" handover "${ROOT}/ho"; cp "${H}/calls-git" "${H}/calls.clean"
check "handover: with no call failing, it writes a snapshot that reads both" "0|no snapshot errors" \
  "${rc}|$(grep -qE 'gh pr list failed|herdr gave no agent list' "${ROOT}/ho/snapshot.md" && echo errors || echo "no snapshot errors")"
HE=1 SEEN=snapshot_errs both "handover: gh pr list and herdr agent list" "${P}" handover_reset \
  "1 gh pr list --state open
1 herdr agent list" handover "${ROOT}/ho"
# Report's rev-parse calls repeat ones swarm.sh makes before it (main_checkout's, the project's
# own), so each is found in a run with no call failing: the <k>th git call before handover's first read of
# its out folder (git -C ${ROOT}/ho), whose order in Report is --show-toplevel, -q --verify HEAD,
# --abbrev-ref HEAD, the board's common dir and the project's. calls.clean is the run above's log.
# before_ho <k> <words> — that call as an act spec, "<n> git <words>"; fails when it does not hold <words>.
before_ho() {
  awk -v k="$1" -v w=" $2 " -v ho=" -C ${ROOT}/ho " '{ l[NR] = " " $0 " " } !L && index(l[NR], ho) { L = NR }
    END { t = L - k; if (!L || t < 1 || !index(l[t], w)) exit 1
          for (i = 1; i <= t; i++) n += (index(l[i], w) > 0); print n " git " substr(w, 2, length(w) - 2) }' "${H}/calls.clean"
}
HE=1; COMMON="-C ${P} rev-parse --path-format=absolute --git-common-dir"
for c in "4|rev-parse -q --verify HEAD" "3|rev-parse --abbrev-ref HEAD" "2|${COMMON}"; do
  spec="$(before_ho "${c%%|*}" "${c#*|}")" || { check "handover: ${c#*|} is the call before its out folder's read" found missing; continue; }
  both "handover: git ${c#*|}" "${P}" handover_reset "${spec}" handover "${ROOT}/ho"
done
both "handover: git read-tree" "${P}" handover_reset "1 git read-tree HEAD" handover "${ROOT}/ho"
# Of those, a hung branch or common-dir read fails with its own line and exit 1, never a set -e stop on the
# timeout's 142.
for c in "3|rev-parse --abbrev-ref HEAD|cannot read the branch of ${P}" "2|${COMMON}|cannot read the git folder of ${P}"; do
  IFS='|' read -r k words line <<< "${c}"
  spec="$(before_ho "${k}" "${words}")" || continue
  handover_reset; act hang "${spec}"; sw "${P}" handover "${ROOT}/ho"
  check "handover: a hung '${words}' exits 1 with its line" "1|yes" \
    "${rc}|$(if grep -qxF "swarm: handover: ${line}" "${ROOT}/out"; then echo yes; else cat "${ROOT}/out"; fi)"
done
rm -f "${H}/act"; HE=""

if ((fails > 0)); then echo "${fails} failed"; exit 1; fi
echo "all passed"
