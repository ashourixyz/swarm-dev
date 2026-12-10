#!/usr/bin/env bash
# queue_dropped_test.sh — wait --lead's `queue-dropped:` line, for an open story PR the merge queue dropped while no
# swarm.sh merge waits on it. One repo has three open story PRs: a's last queue event is a removal (failed_checks),
# b's too, but a live swarm.sh merge claims it (.swarm/merge-waiters, as merge's claim writes it), and c's last
# event is an add (still queued), and story d's prs: names PR 4, the PR its own was combined into, on fix/combined,
# whose last event is a removal. One read of the queue (`swarm.sh wait --lead 0`) names a and d; once b's claim
# goes, the next read names b too; and a heads pass whose GraphQL read fails, or that cannot name the repo, keeps
# both rows, so they wake no one again.
# gh is a stub: repo view names the origin's owner/repo (failing while ${ROOT}/repo-fail exists), open_story_prs' pr list prints ${ROOT}/prs.json, and the
# queue read (api graphql naming isInMergeQueue) prints ${ROOT}/queue.json, failing while ${ROOT}/gql-fail exists;
# every other call fails. herdr lists no agent.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HOME_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${HOME_DIR}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; B="${P}/docs/stories"
H=1111111111111111111111111111111111111111
O="qdr-$$"
mkdir -p "${P}/.claude/swarm" "${B}" "${P}/.swarm/lead" "${ROOT}/bin"
git -C "${P}" init -q
git -C "${P}" remote add origin "https://github.com/${O}/qd-repo.git"
printf 'merge = human\n' > "${P}/.claude/swarm/config"
: > "${P}/.swarm/lead/seen"

printf '#!/bin/sh\nR="%s"\nO="%s"\n' "${ROOT}" "${O}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${R}/gh.log"
case "$*" in
  "repo view "*) [ ! -e "${R}/repo-fail" ] || exit 1; echo "${O}/qd-repo" ;;
  "pr list"*"--json url,headRefName,headRefOid,"*) cat "${R}/prs.json" ;;
  "api graphql "*isInMergeQueue*) [ ! -e "${R}/gql-fail" ] || exit 1; cat "${R}/queue.json" ;;
  *) exit 1 ;;
esac
STUB
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/claude"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
url() { echo "https://github.com/${O}/qd-repo/pull/$1"; }
has() { grep -qxF "$1" <<< "$2"; }
none() { ! grep -q "^queue-dropped: $1 " <<< "$2"; }

# The stories, ready, and their open PRs as open_story_prs lists them.
for s in a b c; do printf -- '---\nstatus: ready\nkind: code\n---\n\n# %s\n' "${s}" > "${B}/${s}.md"; done
# d's PR was combined into PR 4, on a branch that is no story's: its prs: names it.
printf -- '---\nstatus: review\nkind: code\nprs: [%s]\n---\n\n# d\n' "$(url 4)" > "${B}/d.md"
pr() { printf '{"url":"%s","headRefName":"story/%s","headRefOid":"%s","mergeable":"MERGEABLE","createdAt":"2026-12-09T10:00:00Z","statusCheckRollup":[]}' "$(url "$1")" "$2" "${H}"; }
printf '[%s,%s,%s]\n' "$(pr 1 a)" "$(pr 2 b)" "$(pr 3 c)" > "${ROOT}/prs.json"
# node <n> <slug> <event JSON> — one open PR of the queue read, with that last queue event.
node() { printf '{"number":%s,"url":"%s","headRefName":"story/%s","isCrossRepository":false,"isInMergeQueue":false,"timelineItems":{"nodes":[%s]}}' "$1" "$(url "$1")" "$2" "$3"; }
GONE='{"__typename":"RemovedFromMergeQueueEvent","createdAt":"2026-12-09T15:31:35Z","reason":"failed_checks"}'
printf '{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[%s,%s,%s,%s]}}}}\n' \
  "$(node 1 a "${GONE}")" "$(node 2 b "${GONE}")" "$(node 3 c '{"__typename":"AddedToMergeQueueEvent"}')" \
  "$(node 4 d "${GONE}" | sed 's#story/d#fix/combined#')" > "${ROOT}/queue.json"
# b's PR is claimed by a live swarm.sh merge: this test's own shell, started now, as merge_claim writes it.
CLAIM="${P}/.swarm/merge-waiters/${O}/qd-repo/2"
mkdir -p "${CLAIM%/*}"; echo "$$ $(date +%s) swarm.sh merge $(url 2)" > "${CLAIM}"

lead() { (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 bash "${SWARM}" wait --lead 0 2>&1) || true; }
line() { echo "queue-dropped: $1 $(url "$2") (the merge queue removed it at 2026-12-09T15:31:35Z: failed_checks, and no swarm.sh merge waits on it), exit: find why with gh pr view $(url "$2"), have its builder fix it, then queue it again"; }

out="$(lead)"
check "a PR whose last queue event is a removal, with no merge waiting, gets the queue-dropped: line" has "$(line a 1)" "${out}"
check "a PR a live swarm.sh merge claims gets none" none b "${out}"
check "a PR whose last queue event is an add gets none" none c "${out}"
check "a PR a story's prs: names, on a branch that is no story's, gets the line under that story" has "$(line d 4)" "${out}"
check "the heads pass made one queue read" test "$(grep -c "^api graphql -f o=${O} -f r=qd-repo -f query=" "${ROOT}/gh.log")" -eq 1

rm "${CLAIM}"
out="$(lead)"
check "once b's merge claim goes, b gets the line too" has "$(line b 2)" "${out}"

# A heads pass whose queue read fails keeps the rows it had: the lines stand in the queue, and wake no one again.
touch "${ROOT}/gql-fail"
out="$(lead)"
check "a failed queue read wakes no one with a line it had" none a "${out}"
check "and the lines stand in the queue" has "$(line a 1)" "$(cat "${P}/.swarm/lead/seen")"
check "both of them" has "$(line b 2)" "$(cat "${P}/.swarm/lead/seen")"

# A heads pass that cannot name the repo (gh repo view fails) keeps its rows too: nothing wakes the lead again.
rm "${ROOT}/gql-fail"; touch "${ROOT}/repo-fail"
out="$(lead)"
check "a repo gh cannot name wakes no one with a line it had" none a "${out}"
check "and its lines stand in the queue" has "$(line a 1)" "$(cat "${P}/.swarm/lead/seen")"
rm "${ROOT}/repo-fail"
out="$(lead)"
check "once gh names it again, the same lines wake no one" none a "${out}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
