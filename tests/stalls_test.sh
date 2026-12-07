#!/usr/bin/env bash
# stalls_test.sh — swarm.sh stalls on a stand-in project. On a board with one stall of each kind it
# prints each once: a ready story with no build past queue_minutes, a blocked story whose depends_on
# have all merged, a ready story whose PR's head passed review and nobody handed on, and a conductor
# herdr shows idle with a ready story to start (an epic slug past herdr's 32-character name cut). On a
# board with none it prints nothing. It writes nothing in the project, and takes no lock. With --ready,
# on a board with a passed PR, a PR held for the user and an unreviewed one, it lists the first two
# with who merges each, under merge = agent and under merge = human with an HLD that grants merge.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
P="${ROOT}/proj"
fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi; }

# want — W is stdin, less its last newline (bash 3.2 misparses a heredoc with a quote inside $(...)).
want() { IFS= read -r -d '' W || true; W="${W%$'\n'}"; }

# The clock: every board file is dated OLD (touch -t, local time), and stalls runs at OLD plus 3h05m
# (SWARM_DASH_NOW), so each age is known. utc <seconds after OLD> is that time as events.tsv writes it.
OLD=202001010000
OLD_EPOCH="$(perl -MPOSIX -e 'print mktime(0, 0, 0, 1, 0, 120)')"
NOW_EPOCH=$((OLD_EPOCH + 3 * 3600 + 5 * 60))
utc() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime($ARGV[0]))' $((OLD_EPOCH + $1)); }

# A long epic slug: herdr holds its conductor's name cut at 32 characters.
EPIC=a-long-epic-slug-past-the-name-cut
COND=conduct-a-long-epic-slug-past-th

# board — a fresh project: a git repo whose origin is github.com/o/r, with the board in docs/.
board() {
  rm -rf "${P}" "${P}-wt"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/state"
  git -C "${P}" init -q
  git -C "${P}" remote add origin https://github.com/o/r.git
  printf 'board_dir = docs\nqueue_minutes = 30\n' > "${P}/.claude/swarm/config"
  : > "${P}/.swarm/events.tsv"
}

# story <slug> <front-matter line>... — a story file dated OLD.
story() {
  local f="${P}/docs/stories/$1.md"; shift
  { echo "---"; printf '%s\n' "$@"; printf -- '---\n\n# story\n'; } > "${f}"
  touch -t "${OLD}" "${f}"
}

# event <command> <target> <seconds after OLD> — an ok events.tsv line.
event() { printf '%s\t%s\t%s\t-\tok\n' "$(utc "$3")" "$1" "$2" >> "${P}/.swarm/events.tsv"; }

mkdir -p "${ROOT}/bin"
# gh: the open story PRs of o/r in ${ROOT}/prs.json (by default story/passed, its head abc); anything else fails. herdr: conduct-<EPIC>, cut, idle in
# pane w1:p1. Each logs its call.
cat > "${ROOT}/bin/gh" <<STUB
#!/usr/bin/env bash
echo "\$*" >> "${ROOT}/gh.log"
[[ "\$*" == "pr list -R o/r --state open --limit 1000 --json url,headRefName,headRefOid,isCrossRepository"* ]] || exit 1
cat "${ROOT}/prs.json"
STUB
cat > "${ROOT}/bin/herdr" <<STUB
#!/usr/bin/env bash
echo "\$*" >> "${ROOT}/herdr.log"
[[ "\$*" == "agent list" ]] || exit 1
echo '{"result":{"agents":[{"name":"${COND}","pane_id":"w1:p1","agent_status":"idle"}]}}'
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"
echo '[{"url":"https://github.com/o/r/pull/7","headRefName":"story/passed","headRefOid":"abc"}]' > "${ROOT}/prs.json"

# sw [arg] — swarm.sh stalls from the project, outside herdr, at NOW_EPOCH; stdout in out, stderr in err.
sw() {
  rc=0
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT SWARM_DASH_NOW="${NOW_EPOCH}" PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" stalls "$@" > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
}

# tree — every file and folder of the project and its worktrees but .git, with each file's checksum,
# less .swarm/gh-calls.tsv, where the gh shim logs each gh call of any swarm.sh command.
tree() {
  (cd "${ROOT}" && find proj proj-wt -path proj/.git -prune -o -path proj/.swarm/gh-calls.tsv -prune -o -print 2>/dev/null \
    | LC_ALL=C sort | while IFS= read -r f; do if [[ -f "${f}" ]]; then cksum "${f}"; else echo "${f}/"; fi; done)
}

# --- A board with one stall of each kind.
board
# ready: a ready story with no build, ready since OLD.
story ready "status: ready" "kind: code"
# blocked: blocked on gone, whose PR merged 40 minutes before now and took its story file off the board.
story blocked "status: blocked" "kind: code" "depends_on: [gone]"
event merge gone $((2 * 3600 + 25 * 60))
# passed: building (its worktree is there), its PR's head abc passed review at OLD, and nobody merged
# it or ran swarm.sh review, which would have set it in review.
story passed "status: ready" "kind: code"
mkdir -p "${P}-wt/passed" "${P}/.swarm/reviews"
printf 'head: abc\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/passed.md"; touch -t "${OLD}" "${P}/.swarm/reviews/passed.md"
# idle-conductor: a ready story of an active epic whose conductor started at OLD, idle in herdr, in a
# pane this project opened (its tab record).
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/${EPIC}.md"
story waiting "status: ready" "kind: code" "epic: ${EPIC}"
event conduct "${EPIC}" 0
echo "w1:p1" > "${P}/.swarm/state/${COND}"

before="$(tree)"
sw
want <<EOF
idle: blocked is blocked but every story it depends on has merged, for 40m, exit: swarm.sh unblock
unmerged: passed https://github.com/o/r/pull/7, for 3h05m, exit: swarm.sh review passed --head abc https://github.com/o/r/pull/7
idle: ready is ready with no build, for 3h05m, exit: swarm.sh story --strict ready
idle: conductor ${COND} is idle with waiting startable, for 3h05m, exit: swarm.sh tell ${COND} note <file>
EOF
is "a board with one stall of each kind prints each once" "${W}" "$(cat "${ROOT}/out")"
is "it exits 0 and says nothing on stderr" "0|" "${rc}|$(cat "${ROOT}/err")"
is "it wrote nothing in the project or its worktrees" "${before}" "$(tree)"
is "it read gh once, for the one repo with a passed review" "pr list -R o/r --state open --limit 1000 --json url,headRefName,headRefOid,isCrossRepository" "$(cat "${ROOT}/gh.log")"
is "it took no lock: no lock file or folder is left under .swarm" "" "$(cd "${P}/.swarm" && find . -name '*lock*')"

# --- The same board with each stall resolved: nothing to print.
board
# ready: its build started (a story event since it went ready).
story ready "status: ready" "kind: code"
event story ready 60
# blocked: its dependency is still on the board, open.
story blocked "status: blocked" "kind: code" "depends_on: [gone]"
story gone "status: ready" "kind: code"
mkdir -p "${P}-wt/gone"
# passed: handed over, so the board reads it in review.
story passed "status: review" "kind: code"
mkdir -p "${P}/.swarm/reviews"
printf 'head: abc\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/passed.md"; touch -t "${OLD}" "${P}/.swarm/reviews/passed.md"
# the epic's story: its build started, so its idle conductor has nothing to start.
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/${EPIC}.md"
story waiting "status: ready" "kind: code" "epic: ${EPIC}"
mkdir -p "${P}-wt/waiting"
event conduct "${EPIC}" 0
echo "w1:p1" > "${P}/.swarm/state/${COND}"
rm -f "${ROOT}/gh.log" "${ROOT}/herdr.log"
sw
is "a board with no stall prints nothing, and exits 0 with nothing on stderr" "0||" "${rc}|$(cat "${ROOT}/out")|$(cat "${ROOT}/err")"
is "with no ready story under review and no running conductor's ready story, it reads neither gh nor herdr" "no|no" \
  "$([[ -e "${ROOT}/gh.log" ]] && echo yes || echo no)|$([[ -e "${ROOT}/herdr.log" ]] && echo yes || echo no)"

# --- --ready: a passed PR, a held PR and an unreviewed one, under merge = agent.
board
printf 'board_dir = docs\nqueue_minutes = 30\nmerge = agent\n' > "${P}/.claude/swarm/config"
mkdir -p "${P}/.swarm/reviews" "${P}/.swarm/board-state/stories" "${P}-wt"   # tree reads proj-wt
# Every head's checks are green but red's.
G='"statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]'
cat > "${ROOT}/prs.json" <<'EOF'
[{"url":"https://github.com/o/r/pull/7","headRefName":"story/passed","headRefOid":"aaa","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]},
 {"url":"https://github.com/o/r/pull/8","headRefName":"story/held","headRefOid":"bbb","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]},
 {"url":"https://github.com/o/r/pull/9","headRefName":"story/unreviewed","headRefOid":"ccc","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]},
 {"url":"https://github.com/o/r/pull/12","headRefName":"story/red","headRefOid":"ggg","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"}]},
 {"url":"https://github.com/o/r/pull/10","headRefName":"story/stale","headRefOid":"ddd","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]}]
EOF
# passed: its findings file is a pass on its PR's head, aaa.
story passed "status: ready" "kind: code"
printf 'head: aaa\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/passed.md"
# held: handed on, then held by swarm.sh merge at its head, bbb, for a protected path.
story held "status: review" "kind: code"
printf 'head: bbb\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/held.md"
echo "protected: https://github.com/o/r/pull/8 bbb 1577836800 .github/workflows/ci.yml" > "${P}/.swarm/board-state/stories/held"
# unreviewed: an open PR with no findings file; stale: its pass is on an older head than its PR's;
# red: its pass is on its PR's head, whose checks failed.
story unreviewed "status: ready" "kind: code"
story red "status: ready" "kind: code"
printf 'head: ggg\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/red.md"
story stale "status: ready" "kind: code"
printf 'head: old\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/stale.md"
rm -f "${ROOT}/gh.log" "${ROOT}/herdr.log"
before="$(tree)"
sw --ready
want <<'EOF'
ready: held https://github.com/o/r/pull/8 head bbb, merges: the user (held by swarm.sh merge: .github/workflows/ci.yml)
ready: passed https://github.com/o/r/pull/7 head aaa, merges: the swarm (merge = agent)
EOF
is "--ready lists the passed and the held PR, not the unreviewed, stale or red one, with who merges each" "${W}" "$(cat "${ROOT}/out")"
is "--ready exits 0, says nothing on stderr, and reads no herdr" "0||no" \
  "${rc}|$(cat "${ROOT}/err")|$([[ -e "${ROOT}/herdr.log" ]] && echo yes || echo no)"
is "--ready reads gh once, with the heads' checks" \
  "pr list -R o/r --state open --limit 1000 --json url,headRefName,headRefOid,isCrossRepository,statusCheckRollup,mergeable,isDraft" "$(cat "${ROOT}/gh.log")"
is "--ready wrote nothing in the project or its worktrees" "${before}" "$(tree)"

# --- --ready under merge = human: an HLD that grants merge lets the swarm merge, but not a PR that costs money.
printf 'board_dir = docs\nqueue_minutes = 30\n' > "${P}/.claude/swarm/config"
mkdir -p "${P}/docs/hld"
printf -- '---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n' > "${P}/docs/hld/plan.md"
printf -- '---\nstatus: active\nhld: plan\n---\n\n# e\n' > "${P}/docs/epics/e.md"
story passed "status: ready" "kind: code" "epic: e"
story stale "status: ready" "kind: code" "epic: e" "costs:" "  - Money"
printf 'head: ddd\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/stale.md"
# carried: its pass is on eee, and swarm.sh merge made its PR's head, fff, by merging the base into eee.
story carried "status: review" "kind: code"
printf 'head: eee\n\n## Findings\n\nnone\n' > "${P}/.swarm/reviews/carried.md"
printf '%s\tmerge\tcarried\t-\tbase-merged fff from eee\n' "$(utc 60)" >> "${P}/.swarm/events.tsv"
sed 's|}]}]$|}]},{"url":"https://github.com/o/r/pull/11","headRefName":"story/carried","headRefOid":"fff",'"${G}"'}]|' "${ROOT}/prs.json" > "${ROOT}/prs.json.new"
mv "${ROOT}/prs.json.new" "${ROOT}/prs.json"
sw --ready
want <<'EOF'
ready: carried https://github.com/o/r/pull/11 head fff, merges: the user (merge = human, and no HLD grants merge for it)
ready: held https://github.com/o/r/pull/8 head bbb, merges: the user (held by swarm.sh merge: .github/workflows/ci.yml)
ready: passed https://github.com/o/r/pull/7 head aaa, merges: the swarm (HLD plan grants merge to its stories; swarm.sh grants https://github.com/o/r/pull/7 checks its files)
ready: stale https://github.com/o/r/pull/10 head ddd, merges: the user (held: stale costs money)
EOF
is "--ready under merge = human: the HLD's merge grant, the costs: hold under it, and a pass carried over a base merge" "${W}" "$(cat "${ROOT}/out")"
printf -- '---\nstatus: draft\ngrants: [merge]\n---\n\n# h\n' > "${P}/docs/hld/plan.md"
sw --ready
is "--ready under merge = human with the HLD not agreed: the user merges" \
  "ready: passed https://github.com/o/r/pull/7 head aaa, merges: the user (merge = human, and no HLD grants merge for it)" \
  "$(grep '^ready: passed ' "${ROOT}/out")"
sw --all
is "stalls refuses any other argument, with its usage" "2|swarm: usage: swarm.sh stalls [--ready]" "${rc}|$(cat "${ROOT}/err")"

if (( fails > 0 )); then echo "${fails} failure(s)"; exit 1; fi
echo "all ok"
