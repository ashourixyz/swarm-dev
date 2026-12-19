#!/usr/bin/env bash
# merge_waiter_test.sh — a swarm.sh merge stops waiting on its PR (internal/merge/waiter_ends.go, through
# the binary's _merge-waiter): while it waits for merge's lock it looks at the PR, and a PR merged
# elsewhere ends it with its already merged: line, a closed one refuses, and a wait past the whole wait's
# limit (SWARM_MERGE_WAIT_LIMIT here) refuses saying to run the merge again, as it does after a base
# merge's wait for the new head's CI; in the merge queue that limit stops the PR. A second merge of a PR another merge still waits on refuses at once, naming it.
# On merge_fixture.sh. A gh in front of its stub answers the waiter's own read (pr view --json state)
# from ${ROOT}/pr-state, so the PR can read as merged or closed there and open everywhere else.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
live=""
trap '[[ -z "${live}" ]] || kill "${live}" 2>/dev/null || true; stop_groups "${ROOT}/groups"; stop_test_group; stop_named "${ROOT}"; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# The waiter's read: the state in ${ROOT}/pr-state, else the stub's answer.
mkdir -p "${ROOT}/wbin"
cat > "${ROOT}/wbin/gh" <<EOF
#!/usr/bin/env bash
if [[ "\$1 \$2" == "pr view" && "\${*: -2}" == "--json state" && -s "${ROOT}/pr-state" ]]; then
  printf '{"state":"%s"}\n' "\$(cat "${ROOT}/pr-state")"; exit 0
fi
exec "${ROOT}/bin/gh" "\$@"
EOF
chmod +x "${ROOT}/wbin/gh"
WPATH="PATH=${ROOT}/wbin:${ROOT}/bin:${PATH}"

LOCK="${P}/.swarm/merge-o-r-main.lock"
CLAIM="${P}/.swarm/merge-waiters/o/r/7"
# hold — a live swarm.sh merge into o/r's main holds merge's lock, so this one waits for it.
hold() { sleep 120 & live=$!; mkdir -p "${LOCK}"; echo "${live}" > "${LOCK}/pid"; }
unhold() { kill "${live}" 2>/dev/null || true; wait "${live}" 2>/dev/null || true; live=""; rm -rf "${LOCK}"; }
# quick <name> — the last merge ended well inside its 60 s lock wait.
quick() { is "$1: ends within seconds, not at the lock wait's end" yes "$( (( took < 30 )) && echo yes || echo no)"; }
# timed <args> — merge, with the waiter's gh, timing it in took.
timed() { local t0=${SECONDS}; merge "${WPATH}" SWARM_MERGE_LOCK_WAIT=60 "$@"; took=$((SECONDS - t0)); }

# --- The PR merges elsewhere while this merge waits for the lock: it ends at once, merging nothing.
fresh; hold; echo MERGED > "${ROOT}/pr-state"
timed --head "${H1}" "${URL}"
is "merged elsewhere while waiting on the lock: exits 0" 0 "${rc}"
check "merged elsewhere: says so" said "already merged: ${URL} merged while this run waited, by another swarm.sh merge or by hand; this run merged nothing"
check "merged elsewhere: logs merged elsewhere" logged "^merge s merged elsewhere$"
check "merged elsewhere: no pr merge" not_merged
check "merged elsewhere: the other merge's lock is left as it was" test "$(cat "${LOCK}/pid" 2>/dev/null)" = "${live}"
check "merged elsewhere: its claim is let go" test ! -e "${CLAIM}"
quick "merged elsewhere"
unhold

# --- The PR closes while this merge waits for the lock: it refuses at once.
fresh; hold; echo CLOSED > "${ROOT}/pr-state"
timed --head "${H1}" "${URL}"
refused "closed while waiting on the lock" "merge: ${URL} is CLOSED, not open: it closed while this run waited; nothing was merged"
check "closed: its claim is let go" test ! -e "${CLAIM}"
quick "closed"
unhold

# --- The whole wait goes past its limit while this merge waits for the lock: it refuses, saying to run it again.
fresh; hold; rm -f "${ROOT}/pr-state"
timed SWARM_MERGE_WAIT_LIMIT=2 --head "${H1}" "${URL}"
refused "past the limit while waiting on the lock" "merge: timed out: this run has waited on ${URL} for"
check "past the limit: names the limit and says to run it again" said "past merge's limit of 2s on the whole wait; nothing was merged: run this swarm.sh merge again"
quick "past the limit"
unhold

# --- A second merge of the PR while the first still waits on it: refuses at once, naming the first.
fresh; hold; rm -f "${ROOT}/pr-state"
(cd "${P}" && in_new_group env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT "${WPATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 \
  SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=5 SWARM_MERGE_LOCK_WAIT=60 bash "${SWARM}" merge --head "${H1}" "${URL}") > "${ROOT}/first.out" 2>&1 &
first=$!; group_record "${first}" "${ROOT}/groups"
for _ in $(seq 100); do [[ ! -s "${CLAIM}" ]] || break; sleep 0.1; done
check "the first merge claims the PR" test -s "${CLAIM}"
timed "${URL}"
refused "a second merge of the same PR" "merge: another swarm.sh merge already waits on ${URL} (pid ${first}, swarm.sh merge --head ${H1} ${URL}, since "
check "a second merge: says the first says how the merge ends" said "this run did nothing, and that one says how the merge ends"
check "a second merge: the first's claim is left as it was" test "$(cut -d' ' -f1 "${CLAIM}" 2>/dev/null)" = "${first}"
quick "a second merge"
# A gh read the merge had in flight can outlive its TERM and write into ${FX} while the next fresh removes it, so
# wait for all it started: the rest of its group, then a gh stub in a group of within's making.
kill "${first}" 2>/dev/null || true; wait "${first}" 2>/dev/null || true
stop_group "${first}" "${ROOT}/groups"; stop_named "${ROOT}"
unhold

# --- After a base merge's wait for the new head's CI, a whole wait past its limit refuses before the merge.
# main gained bin/x.sh after H1's CI ran; GitHub's merge of main into the PR's branch makes H3, whose CI
# is in progress for one 2 s poll, then green.
H3=3333333333333333333333333333333333333333; B=dddddddddddddddddddddddddddddddddddddddd
fresh; rm -f "${ROOT}/pr-state"
x='{"filename":"bin/x.sh","status":"modified","sha":"ddddddd"}'
echo "{\"ahead_by\":1,\"files\":[${x}]}" > "${FX}/behind.${H1}"
echo "${H3}" > "${FX}/update-head.${H1}"; echo '{"message":"Updating pull request branch."}' > "${FX}/update"
printf '{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "${H1}" "${B}" > "${FX}/commit.${H3}"
echo "{\"files\":[${x}]}" > "${FX}/compare.${H1}...${H3}"; echo "{\"files\":[${x}]}" > "${FX}/compare.${H1}...${B}"
echo '{"files":[{"filename":"bin/pr.sh","status":"modified","sha":"p1"}]}' > "${FX}/compare.${B}...${H1}"
printf '{"commit":{"sha":"%s"}}\n' "${B}" > "${FX}/basehead"
checks "${FX}/${H3}.checks" "$(run test completed success)"; statuses "${FX}/${H3}.status"
checks "${FX}/${H3}.checks.1" "$(run test in_progress)"
timed SWARM_MERGE_WAIT_LIMIT=1 SWARM_MERGE_POLL=2 SWARM_MERGE_CI_SECONDS=60 "${URL}"
check "past the limit after a base merge's wait: merged main in first" said "base merged: ${URL} is now 3333333"
refused_base() { is "$1: exits non-zero" 1 "${rc}"; check "$1: says $2" said "$2"; check "$1: no pr merge" not_merged; }
refused_base "past the limit after a base merge's wait" "merge: timed out: this run has waited on ${URL} for"

# --- In the merge queue, the whole wait's limit stops the PR: auto-merge off and out of the queue. Its group
# runs on past MERGE_CI_SECONDS (1 s), which ends nothing there.
fresh; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"
qread "${FX}/queue" OPEN true '{"enabledAt":"x"}' "${G}" -
timed SWARM_MERGE_WAIT_LIMIT=6 SWARM_MERGE_CI_SECONDS=1 SWARM_MERGE_POLL=0.3 "${URL}"
is "past the limit in the queue: exits non-zero" 1 "${rc}"
check "past the limit in the queue: says so, and that the PR was stopped" \
  logged "^merge s timed out: this run has waited on ${URL} for .*, past merge's limit of 6s on the whole wait; nothing was merged: run this swarm.sh merge again; auto-merge is off and it is out of the merge queue$"
check "past the limit in the queue: auto-merge off and out of the queue" bash -c "grep -q disablePullRequestAutoMerge '${ROOT}/gh.log' && grep -q dequeuePullRequest '${ROOT}/gh.log'"
is "past the limit in the queue: ends soon after the limit" yes "$( (( took < 18 )) && echo yes || echo no)"

finish merge_waiter
