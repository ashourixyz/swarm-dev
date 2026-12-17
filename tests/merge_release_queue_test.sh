#!/usr/bin/env bash
# merge_release_queue_test.sh — swarm.sh merge --release on a base with a merge queue: it joins only
# a queue that holds no other PR, holds merge's lock until the release has merged so no other merge in
# the project enqueues behind it, and wants the release's tag on its own merge commit. On
# merge_fixture.sh, as merge_queue_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# origin's main, tagged v1.2.0, with the retro file a 1.3.0 release needs.
release_origin

# The fixture's gh, wrapped. The wrapper answers the read of the queue's entries from ${FX}/entries
# (with entries.fail, a 5xx). With ${FX}/at-lock, its read of whether the base has a queue, the last gh
# call before merge takes its lock, touches ${ROOT}/at-lock. With ${FX}/hold, its first read of the PR
# in the queue waits for ${ROOT}/at-lock (20 s at most), then 2 s more, so the other merge is at the
# lock while this one is still queued. Each read of the PR in the queue under ${FX}/name logs
# "queue read by <name>".
mv "${ROOT}/bin/gh" "${ROOT}/fixture-gh"
# shellcheck disable=SC2016 # ${STUB_FX} is the stub's, expanded when it runs
printf '#!/usr/bin/env bash\nFX="${STUB_FX:-%s}"; LOG="%s"; ROOT="%s"\n' "${FX}" "${ROOT}/gh.log" "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  *"entries(first"*) echo "$*" >> "${LOG}"
                     [ ! -e "${FX}/entries.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
                     cat "${FX}/entries"; exit 0 ;;
  *"mergeQueue(branch"*) [ ! -e "${FX}/at-lock" ] || touch "${ROOT}/at-lock" ;;
  *"pullRequest(number"*)
    [ ! -e "${FX}/name" ] || echo "queue read by $(cat "${FX}/name")" >> "${LOG}"
    if [ -e "${FX}/hold" ]; then
      rm -f "${FX}/hold"
      for _ in $(seq 200); do [ ! -e "${ROOT}/at-lock" ] || break; sleep 0.1; done
      sleep 2
    fi ;;
esac
exec "$(dirname "${LOG}")/fixture-gh" "$@"
STUB
chmod +x "${ROOT}/bin/gh"

OWN_REPO="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' < "${REPO}/.claude-plugin/plugin.json")"
OWN="https://github.com/${OWN_REPO}/pull/7"
URL2=https://github.com/o/r/pull/8
# The new version's swarm.sh, which the plugin update leaves: logs each call.
NEW="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh"
mkdir -p "${NEW%/*}"
# shellcheck disable=SC2016 # expanded when the stub runs
printf '#!/bin/sh\necho "${SWARM_PROJECT} $*" >> "%s"\n' "${ROOT}/upgrade.log" > "${NEW}"; chmod +x "${NEW}"
FIVE="SHA256SUMS swarm-darwin-amd64 swarm-darwin-arm64 swarm-linux-amd64 swarm-linux-arm64"

# qread <file> <state> <in queue> <merge commit|-> [reason] — one graphql read of PR <n> in the queue,
# its head ${H1}; a reason is a removal from the queue a minute from now (after the enqueue).
qread() {
  local m=null r="" g=null
  [[ "$4" == - ]] || m="{\"oid\":\"$4\"}"
  [[ "$3" != true ]] || g="{\"state\":\"AWAITING_CHECKS\",\"headCommit\":{\"oid\":\"${G}\"}}"
  [[ -z "${5:-}" ]] || r="{\"reason\":\"$5\",\"createdAt\":\"$(python3 -c 'import time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 60)))')\"}"
  printf '{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"%s","headRefOid":"%s","isInMergeQueue":%s,"autoMergeRequest":null,"mergeCommit":%s,"mergeQueueEntry":%s,"timelineItems":{"nodes":[%s]}}}}}\n' \
    "$2" "${H1}" "$3" "${m}" "${g}" "${r}" > "$1"
}
G=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb   # the merge group's commit
# entries <n>... — the queue holds these PRs.
entries() {
  local n l=""
  for n in "$@"; do l+="${l:+,}{\"pullRequest\":{\"number\":${n}}}"; done
  echo "{\"data\":{\"repository\":{\"mergeQueue\":{\"entries\":{\"totalCount\":$#,\"nodes\":[${l}]}}}}}" > "${FX}/entries"
}
# queue_release — release_pr on a base with a merge queue that holds no PR; the release reads in the
# queue once, then merged at ${M}.
queue_release() {
  release_pr; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"; entries
  qread "${FX}/queue.1" OPEN true -; qread "${FX}/queue.2" MERGED false "${M}"
  rm -f "${ROOT}/claude.log" "${ROOT}/upgrade.log" "${ROOT}/at-lock"
}
# own_queue_release — queue_release in the plugin's own repo, its tag v1.3.0 on ${M} with the five
# files uploaded and prerelease there; a tag on a later commit of main would pass the direct path.
own_queue_release() {
  queue_release; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"
  printf '{"object":{"sha":"%s"}}' "${M}" > "${FX}/tagref"; echo '{"status":"behind"}' > "${FX}/compare.main"
  local a l=""; for a in ${FIVE}; do l+="${l:+,}{\"name\":\"${a}\",\"state\":\"uploaded\"}"; done
  echo "{\"assets\":[${l}],\"draft\":false}" > "${FX}/release"
  printf '{"object":{"sha":"%s"}}' "${M}" > "${FX}/preref"
}
# line_of <pattern> [last] — the gh.log line number of <pattern>'s first match (its last with "last"), or
# nothing.
line_of() {
  local l
  l="$(grep -n -- "$1" "${ROOT}/gh.log" | cut -d: -f1)" || true
  if [[ "${2:-}" == last ]]; then echo "${l##*$'\n'}"; else echo "${l%%$'\n'*}"; fi
}

# --- An empty queue: the release joins it, waits for its merge, then runs the release checks.
own_queue_release; merge --release "${OWN}" < /dev/null
is "empty queue: exits 0" 0 "${rc}"
read_at="$(line_of 'entries(first')"; enq_at="$(line_of "^pr merge 7 --repo ${OWN_REPO} --auto --match-head-commit ${H1}\$")"
check "empty queue: reads the queue's entries, then enqueues the pinned head" test "${read_at:-999999}" -lt "${enq_at:-0}"
check "empty queue: no direct merge" bash -c "! grep -E -- '^pr merge .*--(squash|merge|rebase)' '${ROOT}/gh.log'"
check "empty queue: waits for the queue to merge it" said "merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa)"
check "empty queue: then reads v1.3.0's tag" grep -q "git/ref/tags/v1.3.0" "${ROOT}/gh.log"
is "empty queue: then updates the marketplace and the plugin" "plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
check "empty queue: frees merge's lock" bash -c "[ -z \"\$(ls -d '${P}'/.swarm/merge-*.lock 2>/dev/null)\" ]"
# The release itself already in the queue (an earlier run's enqueue) does not count.
own_queue_release; entries 7; merge --release "${OWN}" < /dev/null
is "a queue holding only the release itself: exits 0, and merges" "0|yes" "${rc}|$(said 'merged: #7 through the merge queue' && echo yes)"

# --- A queue holding another PR: refused, naming it, and nothing enqueued.
queue_release; entries 7 12; merge --release --upgrade "${URL}"
is "queue holds #12: exits 1" 1 "${rc}"
check "queue holds #12: names it, and says to run the same command again" \
  said "--release: the merge queue on main holds #12, so #7 was not enqueued: a PR queued with the release could land in its push and take its tag; run swarm.sh merge --release --upgrade ${URL} again once they have landed"
check "queue holds #12: enqueues nothing" bash -c "! grep -q -- '^pr merge' '${ROOT}/gh.log'"
is "queue holds #12: one merge line" 1 "$(merge_lines)"
check "queue holds #12: frees merge's lock" bash -c "[ -z \"\$(ls -d '${P}'/.swarm/merge-*.lock 2>/dev/null)\" ]"
queue_release; touch "${FX}/entries.fail"; merge --release "${URL}"
check "queue entries unreadable: refused, naming the read, nothing enqueued" \
  bash -c "[ ${rc} -eq 1 ] && grep -qF -- '--release: cannot read the merge queue on main (gh: HTTP 502), so #7 was not enqueued' '${ROOT}/out' && ! grep -q -- '^pr merge' '${ROOT}/gh.log'"
# A binary that dies at the queue read prints no failed: line: still refused, naming the read and the
# binary's exit, and nothing enqueued.
# shellcheck disable=SC2016 # expanded when the stub runs
{ echo '#!/bin/sh'; echo '[ "$1 $2" != "_reader release-queue-empty" ] || exit 3'; printf 'exec %q "$@"\n' "${SWARMDEV_BIN:-}"; } > "${ROOT}/dying-bin"
chmod +x "${ROOT}/dying-bin"
queue_release; merge SWARMDEV_BIN="${ROOT}/dying-bin" --release "${URL}"
check "binary dies at the queue read: refused, naming the binary's exit, nothing enqueued" \
  bash -c "[ ${rc} -eq 1 ] && grep -qF -- '--release: cannot read the merge queue on main (the swarm binary exited 3), so #7 was not enqueued: run swarm.sh merge --release ${URL} again' '${ROOT}/out' && ! grep -q -- '^pr merge' '${ROOT}/gh.log'"

# --- A second merge while the release is queued: it waits on merge's lock, and enqueues only once
# the release has merged. The release (fxa) is held in the queue until the story merge (fxb, #8) has
# read whether main has a queue, the last read before the lock, and 2 s more.
queue_release; echo a > "${FX}/name"; touch "${FX}/hold"
rm -rf "${ROOT}/fxa" "${ROOT}/fxb"; cp -R "${FX}" "${ROOT}/fxa"
fresh; echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"; touch "${FX}/at-lock"
qread "${FX}/queue.1" MERGED false "${M}"; cp -R "${FX}" "${ROOT}/fxb"
item t "status: review" "prs: ${URL2}"; rm -f "${S}"
racer() { # <fixtures> <out> <args>...
  local fx="$1" out="$2"; shift 2
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 \
    SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=20 SWARM_RELEASE_WAIT=0 \
    STUB_FX="${fx}" bash "${SWARM}" merge "$@" < /dev/null > "${out}" 2>&1) &
}
racer "${ROOT}/fxa" "${ROOT}/outa" --release "${URL}"; pa=$!
for _ in $(seq 300); do grep -q '^queued: ' "${ROOT}/outa" 2>/dev/null && break; kill -0 "${pa}" 2>/dev/null || break; sleep 0.1; done
racer "${ROOT}/fxb" "${ROOT}/outb" "${URL2}"; pb=$!
ra=0; wait "${pa}" || ra=$?
rb=0; wait "${pb}" || rb=$?
is "a merge while the release is queued: both exit 0" "0|0" "${ra}|${rb}"
check "a merge while the release is queued: it reached the lock while the release was queued" test -e "${ROOT}/at-lock"
last_a="$(line_of '^queue read by a$' last)"
enq_b="$(line_of "^pr merge 8 --repo o/r --auto --match-head-commit ${H1}\$")"
check "a merge while the release is queued: enqueues only after the release's last read in the queue" \
  test "${enq_b:-0}" -gt "${last_a:-999999}"
check "a merge while the release is queued: the release merged through the queue" grep -qF "merged: #7 through the merge queue" "${ROOT}/outa"
rm -rf "${ROOT}/fxa" "${ROOT}/fxb" "${P}/docs/stories/t.md"

# --- The tag on another commit than the release's own merge commit: a warning naming both, and no
# plugin update or upgrade. On the direct path a tag on a later commit of main passes.
own_queue_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/preref"
merge --release --upgrade "${OWN}" < /dev/null
is "tag on another commit: exits 0" 0 "${rc}"
check "tag on another commit: a warning naming both commits" \
  said "warning: v1.3.0's tag is on 2222222, not on aaaaaaa, the release's own merge commit through the merge queue, so the plugin was not updated and no agent was moved"
check "tag on another commit: no plugin update, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"

# --- The exact-tag pair, through release_confirmed's one release_reader call: the same later tag, on
# main after the merge commit, passes on the direct path, and through the queue gives the `other`
# warning with no claude call. If the wrapper stopped passing RELEASE_EXACT, the queue side would pass.
later_tag() {
  printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/preref"
  echo '{"status":"ahead"}' > "${FX}/compare.${M}"
}
own_queue_release; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"; later_tag; merge --release "${OWN}" < /dev/null
is "exact-tag pair, direct: exits 0, merged directly" "0|no" "${rc}|$(said 'merged: #7 through the merge queue' && echo yes || echo no)"
is "exact-tag pair, direct: the later tag passes, and the plugin is updated" "plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
own_queue_release; later_tag; merge --release "${OWN}" < /dev/null
is "exact-tag pair, queue: exits 0, merged through the queue" "0|yes" "${rc}|$(said 'merged: #7 through the merge queue' && echo yes)"
check "exact-tag pair, queue: the other warning" \
  said "warning: v1.3.0's tag is on 2222222, not on aaaaaaa, the release's own merge commit through the merge queue"
check "exact-tag pair, queue: no claude call" test ! -e "${ROOT}/claude.log"

# --- The binary's release-confirmed form crashing: release_confirmed fails closed, as no tag, with the
# failed line on stderr, and the plugin is not updated. Every other binary call runs the real binary.
# shellcheck disable=SC2016 # expanded when the wrapper runs
printf '#!/bin/sh\n[ "$1 $2" != "_reader release-confirmed" ] || exit 70\nexec %q "$@"\n' "${SWARMDEV_BIN}" > "${ROOT}/crashing-swarm"
chmod +x "${ROOT}/crashing-swarm"
own_queue_release; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"; merge SWARMDEV_BIN="${ROOT}/crashing-swarm" --release "${OWN}" < /dev/null
is "release-confirmed crashing: exits 0" 0 "${rc}"
check "release-confirmed crashing: names the binary's exit" said "failed: the swarm binary exited 70"
check "release-confirmed crashing: warns as for no tag" said "warning: no tag v1.3.0 on the base at or after aaaaaaa with a published GitHub release, so the plugin was not updated"
check "release-confirmed crashing: no claude call" test ! -e "${ROOT}/claude.log"

# --- Dropped from the queue on a failed check: the checks red on the merge group's commit, exit 1 as
# for a red head, and nothing run again.
own_queue_release; qread "${FX}/queue.1" OPEN true -; qread "${FX}/queue.2" OPEN false - MERGE_QUEUE_STATUS_CHECK_FAILED
checks "${FX}/${G}.checks" "$(run test completed success)" "$(run lint completed failure)"; statuses "${FX}/${G}.status"
merge --release "${OWN}" < /dev/null
is "dequeued: exits 1" 1 "${rc}"
check "dequeued: names the red check on the merge group's commit" said "dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): lint (failure) https://github.com/o/r/runs/lint"
check "dequeued: reruns nothing, and updates nothing" bash -c "! grep -q '^run rerun' '${ROOT}/gh.log' && [ ! -e '${ROOT}/claude.log' ]"

finish "merge release queue"
