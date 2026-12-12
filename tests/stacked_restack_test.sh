#!/usr/bin/env bash
# stacked_restack_test.sh — once reconcile sees a parent story's PR merged, each story stacked on it
# (its depends_on names the parent, and its open PR's body says `Merge after` the parent's PR) is
# restacked once. One whose builder is open is told, as a nudge, to merge origin/<base> in and push.
# One with no builder open gets wait --lead's `restack: <slug> <PR URL> (parent <p> merged)` line,
# until a heads pass read after the merge sees its PR's head move. A story that does not name the parent in depends_on, or whose PR body
# does not say `Merge after` the parent's exact PR URL, or whose PR is a fork's, gets nothing.
# A builder the tell cannot reach gets the restack: line in its place.
# A poll whose _restack-lines entry fails ends with the entry's status, and keeps the seen file as it was.
# herdr, gh and claude are stubs on PATH. herdr lists the agents in ${ROOT}/agents (`<name> <pane>
# [status]`, idle without one) and logs each prompt to ${ROOT}/keys.log. gh answers pr view from ${ROOT}/state-<n>
# (OPEN without one), pr list --head story/<slug> from ${ROOT}/prs-<slug>.json, and the heads pass's
# open PR list from ${ROOT}/open.json, failing while ${ROOT}/openfail exists. The remote is a bare repo.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group || true; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
P="${ROOT}/proj"
GIT=(git -c user.name=t -c user.email=t@t)
mkdir -p "${HOME}" "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/bin" "${CLAUDE_PROJECTS_DIR}"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" | tee "${ROOT}/bin/gh" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, ($3 != "" ? $3 : "idle"), $2 }
                     END { print "]}}" }' "$H/agents" ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent read") echo 'Working on the story.' ;;
  "agent prompt") printf '%s\n' "$*" >> "$H/keys.log"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
esac
STUB
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in
  "pr view") cat "$H/state-${3##*/}" 2>/dev/null || echo '{"state":"OPEN"}' ;;
  "pr list") head=""; prev=""
    for a in "$@"; do [ "${prev}" != --head ] || head="${a}"; prev="${a}"; done
    if [ -n "${head}" ]; then cat "$H/prs-${head#story/}.json" 2>/dev/null || echo '[]'
    elif [ -e "$H/openfail" ]; then exit 1
    else cat "$H/open.json" 2>/dev/null || echo '[]'; fi ;;
  "repo view") echo o/r ;;
  *) echo '[]' ;;
esac
STUB
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/claude"

git init -q --bare "${ROOT}/origin.git" && git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q && git -C "${P}" remote add origin "${ROOT}/origin.git"
"${GIT[@]}" -C "${P}" commit -q --allow-empty -m init && git -C "${P}" push -q origin HEAD:refs/heads/main

U=https://github.com/o/r/pull
item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; }
# pr <slug> <n> <head> <body> [fork] — the open PR gh lists on story/<slug>; with fork, a fork's.
pr() { python3 -c 'import json, sys; print(json.dumps([{"url": sys.argv[1], "headRefOid": sys.argv[2], "body": sys.argv[3], "isCrossRepository": sys.argv[4] == "fork"}]))' "${U}/$2" "$3" "$4" "${5:-}" > "${ROOT}/prs-$1.json"; }
parent() { item p 'status: review' 'kind: code' "prs: ${U}/1"; echo '{"state":"MERGED"}' > "${ROOT}/state-1"; }
parent
# c1 has its builder open, c2 has none; c3's PR says nothing of Merge after, c4 does not depend on p,
# c5's PR is stacked on pull/10, a URL p's is a prefix of, and c6's PR on story/c6 is a fork's. All but
# c2 have a builder that a wrong match would tell. c8 is stacked on p too, but herdr lists its builder
# as exited, which the tell refuses, and c9's repo has an origin that is gone, so its base cannot be read.
item c1 'status: blocked' 'kind: code' 'depends_on: [p]' 'held_by: p' "prs: ${U}/11"
item c2 'status: blocked' 'kind: code' 'depends_on: [p, q]' 'held_by: p' "prs: ${U}/12"
item c3 'status: ready' 'kind: code' 'depends_on: [p]'
item c4 'status: ready' 'kind: code'
item c5 'status: ready' 'kind: code' 'depends_on: [p]'
item c6 'status: ready' 'kind: code' 'depends_on: [p]'
item c8 'status: blocked' 'kind: code' 'depends_on: [p]' 'held_by: p' "prs: ${U}/18"
item c9 'status: blocked' 'kind: code' 'repo: broken' 'depends_on: [p]' 'held_by: p' "prs: ${U}/19"
mkdir -p "${P}/.claude/swarm"; printf 'repos_dir = %s\n' "${ROOT}" > "${P}/.claude/swarm/config"
git init -q "${ROOT}/broken" && git -C "${ROOT}/broken" remote add origin "${ROOT}/gone.git"
pr c1 11 aaa1 "Does c1."$'\n\n'"Merge after ${U}/1"
pr c2 12 bbb1 "Does c2. Merge after \`${U}/1\`, ${U}/9."
pr c3 13 ccc1 "Builds on ${U}/1."
pr c4 14 ddd1 "Merge after ${U}/1"
pr c5 15 eee1 "Merge after ${U}/10"
pr c6 16 fff1 "Merge after ${U}/1" fork
pr c8 18 hhh1 "Merge after ${U}/1"
pr c9 19 iii1 "Merge after ${U}/1"
printf 'c1 w:1\nc3 w:3\nc4 w:4\nc5 w:5\nc6 w:6\nc8 w:8 exited\nc9 w:9\n' > "${ROOT}/agents"
printf 'w:1 c1\nw:3 c3\nw:4 c4\nw:5 c5\nw:6 c6\nw:8 c8\nw:9 c9\n' > "${P}/.swarm/state/builders"

run() { (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1) || true; }
# lead [slug] — after one wait --lead poll, the restack: lines it holds (only <slug>'s with one).
lead() { run wait --lead 0 > /dev/null; grep "^restack: ${1:-}" "${P}/.swarm/lead/seen" 2>/dev/null || true; }
prompts() { grep -c '^agent prompt ' "${ROOT}/keys.log" 2>/dev/null || true; }

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }

# c1's record, as its stacked start would have left it (an empty one is enough); c2 to c9 have none,
# as builds started before the guard read one.
mkdir -p "${P}/.swarm/stack" && : > "${P}/.swarm/stack/c1"
out="$(run reconcile)"
is "the parent merged: only the stacked child with a builder it can tell is prompted, in its pane" \
  "1|agent prompt w:1" "$(prompts)|$(grep -o '^agent prompt w:[0-9]*' "${ROOT}/keys.log" 2>/dev/null)"
nudge="$(cat "${ROOT}/keys.log" 2>/dev/null || true)"
is "the nudge names the parent's PR, the child's and the base to merge in" "yes|yes|yes" \
  "$(grep -qF "p's PR ${U}/1 has merged, and your PR ${U}/11 is stacked on it" <<< "${nudge}" && echo yes || echo no)|$(grep -qF "run \`git fetch origin\` and \`git merge origin/main\`, and keep your own changes" <<< "${nudge}" && echo yes || echo no)|$(grep -qF 'git pull --ff-only origin story/c1' <<< "${nudge}" && echo yes || echo no)"
# If the nudge drops the go build and vet step, or names it after the push, a restacked builder pushes
# a merge whose Go may not build (a sibling story's file redeclaring a name), and this goes red.
is "the nudge has the builder build and vet the Go after the base merge, before the push" "yes" \
  "$(awk '/git merge origin\/main/ { m = NR } /go build \.\/\.\.\. && go vet \.\/\.\.\./ { b = NR } /push that merge at once/ { p = NR } END { print (m && b > m && p > b) ? "yes" : "no" }' <<< "${nudge}")"
# If reconcile stops recording the parent beside the nudge, the guard refuses c1's builder a merge of
# story/p, and this goes red.
is "the nudge's parent is in c1's .swarm/stack/c1, which the guard reads" "story/p" "$(cat "${P}/.swarm/stack/c1" 2>&1)"
# If the nudge makes a record for a build from before the guard, its other open parents' Stacked lines
# are refused, and this goes red.
is "  ... and c8, whose nudge was written too but which had no record, still has none" "no" "$([[ -e "${P}/.swarm/stack/c8" ]] && echo yes || echo no)"
is "reconcile says what it did for each stacked child" "yes|yes" \
  "$(grep -qF "restacked: c1 ${U}/11 (parent p merged): told c1" <<< "${out}" && echo yes || echo "no: ${out}")|$(grep -qF "restack: c2 ${U}/12 (parent p merged) has no builder to tell, so wait --lead lists it" <<< "${out}" && echo yes || echo no)"
is "nothing for the stories not stacked on p's PR" "" "$(grep -E 'c3|c4|c5|c6' <<< "${out}" | grep -i restack || true)"
is "reconcile says when a builder could not be told" "yes" \
  "$(grep -qF "restack: c8 ${U}/18 (parent p merged) has a builder, but it was not told (" <<< "${out}" && echo yes || echo "no: ${out}")"
is "and when its base could not be read, so that the nudge would name none" "yes" \
  "$(grep -qxF "restack: c9 ${U}/19 (parent p merged) has a builder, but its base could not be read, so it was not told, so wait --lead lists it" <<< "${out}" && echo yes || echo "no: ${out}")"
LINE="restack: c2 ${U}/12 (parent p merged), exit: start a builder in c2's worktree to merge the base in and push, as its Stacked line in swarm.sh status says"
LINE8="restack: c8 ${U}/18 (parent p merged), exit: start a builder in c8's worktree to merge the base in and push, as its Stacked line in swarm.sh status says"$'\n'"restack: c9 ${U}/19 (parent p merged), exit: start a builder in c9's worktree to merge the base in and push, as its Stacked line in swarm.sh status says"
is "wait --lead lists the children with no builder told, and only them" "${LINE}"$'\n'"${LINE8}" "$(lead)"

# A poll whose _restack-lines entry fails: a stand-in binary fails that entry alone, and runs make test's
# binary for every other. If restack_lines swallowed the failure, the poll would end as one with nothing
# new and write a seen file with no restack: line, and this goes red.
FAIL_BIN="${ROOT}/fail-restack-bin"
# shellcheck disable=SC2016 # the stand-in's own $1 and $@
printf '#!/bin/sh\n[ "$1" != _restack-lines ] || exit 1\nexec %q "$@"\n' \
  "${SWARMDEV_BIN:?run this test through make test, which builds the binary}" > "${FAIL_BIN}"
chmod +x "${FAIL_BIN}"
seen1="$(cat "${P}/.swarm/lead/seen")"
rc=0
(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" SWARMDEV_BIN="${FAIL_BIN}" \
  bash "${SWARM}" wait --lead 0 > "${ROOT}/fail.out" 2>&1) || rc=$?
is "a poll whose _restack-lines entry fails ends with its status and says so, keeping the last good poll's seen file" \
  "1|wait-failed: exit 1, exit: swarm.sh wait --lead|${seen1}" \
  "${rc}|$(grep '^wait-failed: ' "${ROOT}/fail.out" || true)|$(cat "${P}/.swarm/lead/seen")"

# The same merge seen again (p back in review, as after a reconcile that died before the pull): nothing more.
parent
out="$(run reconcile)"
is "a second reconcile of the same merge tells no one again" "1|" "$(prompts)|$(grep -i restack <<< "${out}" || true)"
is "and adds no second restack: line" "${LINE}"$'\n'"${LINE8}" "$(lead)"

# The heads pass lists c2's PR on its old head, then on a new one.
# row <head> [<n> <slug>] — the heads pass's open PR list: c2's PR (or <slug>'s, number <n>) on <head>.
row() { printf '[{"url":"%s/%s","headRefName":"story/%s","headRefOid":"%s","mergeable":"MERGEABLE","statusCheckRollup":[],"createdAt":"2026-10-01T00:00:00Z","isCrossRepository":false}]\n' "${U}" "${2:-12}" "${3:-c2}" "$1" > "${ROOT}/open.json"; }
row bbb1
is "on the head it had at the merge, the line stays" "${LINE}" "$(lead c2)"
row bbb2
is "once the child pushed, the line goes" "" "$(lead c2)"
touch "${ROOT}/openfail"
is "and a later heads pass that cannot read the PRs does not bring it back" "" "$(lead c2)"
rm "${ROOT}/openfail"
rm "${P}/docs/stories/c2.md"
run wait --lead 0 > /dev/null
is "a child off the board loses its restack record" "no" "$([[ -e "${P}/.swarm/restack/c2" ]] && echo yes || echo no)"


# A heads pass from before the merge says nothing of a push since. A wait --lead that read c7's PR on
# ggg1, and runs no heads pass for an hour, sees p2 merge with c7 on ggg2 (pushed before the merge,
# and its builder closed): that older head must not clear the line, so the next poll prints it.
item p2 'status: review' 'kind: code' "prs: ${U}/2"; echo '{"state":"MERGED"}' > "${ROOT}/state-2"
item c7 'status: blocked' 'kind: code' 'depends_on: [p2]' 'held_by: p2' "prs: ${U}/17"
row ggg1 17 c7
lead > /dev/null
# seen_id — the inode of wait --lead's seen file, which every read replaces (mv).
# shellcheck disable=SC2012 # one fixed path; stat -c and stat -f differ between Linux and macOS
seen_id() { { ls -i "${P}/.swarm/lead/seen" 2>/dev/null || true; } | awk '{ print $1 }'; }
seen0="$(seen_id)"
(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=3600 \
  bash "${SWARM}" wait --lead 40000 > "${ROOT}/long.out" 2>&1) &
long=$!
# Its first read (and heads pass) is done once it has written a new seen file.
for ((i = 0; i < 300; i++)); do
  [[ "$(seen_id)" == "${seen0}" ]] || break
  sleep 0.1
done
sleep 1   # so the record's second is past the heads pass's
pr c7 17 ggg2 "Merge after ${U}/2"
run reconcile > /dev/null
wait "${long}" || true
is "a heads pass from before the merge does not clear the line" \
  "restack: c7 ${U}/17 (parent p2 merged), exit: start a builder in c7's worktree to merge the base in and push, as its Stacked line in swarm.sh status says" \
  "$(grep '^restack: ' "${ROOT}/long.out" || cat "${ROOT}/long.out")"

exit "$((fails > 0))"
