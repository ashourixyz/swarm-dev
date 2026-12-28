#!/usr/bin/env bash
# merge_protected_hold_test.sh — with merge = agent, swarm.sh merge holds a story PR that changes a
# protected path (.claude/, .github/, hooks/ or a root Makefile, GNUmakefile or makefile, in any case of
# letters, a renamed or removed file's old path too) for the user, reading the PR's files at the pinned
# head (compare <base>...<head>) after the story lookup and the head's CI check. A read that fails holds
# it too, saying why: a transient gh error is read again, a 404 is not, a hung read stops at
# BASE_MOVED_WAIT, and a PR of over 300 files or of no file is never listed. A PR that changes none of
# the paths merges, a --board PR reads no compare, and under merge = human merge_grant still refuses one
# under an HLD granting merge, the names as written (Hooks/x.sh is not hooks/x.sh to it), while the
# grant's protected hold holds the path in any other case of letters whatever merge_protected says,
# unless it lifts it: one case per path of the full list, as written, in other case and dropped. In the
# plugin's own repo (plugin.json's repository, its URL in any case) internal/guard/, internal/merge/,
# internal/release/, internal/agentenv/, internal/layers/ and .claude-plugin/ hold too, in any case of
# letters, but not internal/guardian/ or internal/layersx/; in o/r they merge, unless plugin.json names
# no repository, which holds them
# saying plugin_repo could not answer. On merge_fixture.sh, whose gh stub answers
# compare/main...<head> with ${FX}/compare.main, else the PR's files.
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

OK="merge s ok|main-ci s ok|reconcile s ok (finished)"
# changes <path>... — the PR's files: story s's file and each <path>, all modified.
changes() {
  local p list='{"filename":"docs/stories/s.md","status":"modified"}'
  for p in "$@"; do list+=",{\"filename\":\"${p}\",\"status\":\"modified\"}"; done
  echo "[${list}]" > "${FX}/files"; echo $(($# + 1)) > "${FX}/nfiles"
}
pinned_read() { grep -qF "repos/o/r/compare/main...${H1}" "${ROOT}/gh.log"; }
compare_reads() { grep -cF "repos/o/r/compare/main...${H1}" "${ROOT}/gh.log" || true; }
# held_s <name> <path> — the last merge held story s for <path>, and logged it.
held_s() {
  refused "$1" "held: s changes $2, which only the user merges; the user merges it"
  check "$1: events.tsv has merge s held:" logged "^merge s held: s changes $2"
}

# --- Each protected path holds the story's PR, naming the path, with no merge and a held event; the
# case of its letters does not matter.
for p in hooks/x.sh .github/workflows/ci.yml .claude/settings.json Makefile GNUmakefile makefile .CLAUDE/settings.json Hooks/x.sh MAKEFILE; do
  fresh; changes "${p}"; merge "${URL}"
  held_s "a story PR changing ${p}" "${p}"
  check "a story PR changing ${p}: read its files at the pinned head" pinned_read
done

# --- A file renamed out of hooks/, or removed from it, holds it, naming its old path.
fresh; changes; echo 2 > "${FX}/nfiles"
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"bin/x.sh","status":"renamed","previous_filename":"hooks/x.sh"}]}' > "${FX}/compare.main"
merge "${URL}"; held_s "a story PR renaming hooks/x.sh to bin/x.sh" hooks/x.sh
fresh; echo '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"hooks/x.sh","status":"removed"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge "${URL}"; held_s "a story PR removing hooks/x.sh" hooks/x.sh

# --- Paths outside them merge: the pattern is anchored at the root.
for p in bin/x.sh sub/Makefile docs/hooks/x.md; do
  fresh; changes "${p}"; merge "${URL}"
  is "a story PR changing ${p} merges" "${OK}" "$(events | paste -sd'|' -)"
  check "a story PR changing ${p}: gh pr merge ran" merged
done

# --- A file list it cannot read at the pin holds the PR (fails closed), saying why.
fresh; changes bin/x.sh; touch "${FX}/compare.fail"; merge "${URL}"
refused "a story PR whose files at the pin cannot be read" "held: s (its files at ${H1:0:7} could not be read"
check "a story PR whose files at the pin cannot be read: says so, and that the user merges it" \
  said "so whether it changes a path only the user merges is unknown); the user merges it"
check "a story PR whose files at the pin cannot be read: events.tsv has merge s held:" logged '^merge s held: s (its files'
is "a story PR whose files at the pin cannot be read: a 502 is read three times" 3 "$(compare_reads)"
# A transient error on the first read, then the list: the PR merges.
fresh; changes bin/x.sh; echo "{\"files\":$(cat "${FX}/files")}" > "${FX}/compare.main"; touch "${FX}/compare.main.1.fail"; merge "${URL}"
is "a story PR whose first compare read fails with a 502 merges on the second" "${OK}" "$(events | paste -sd'|' -)"
is "a story PR whose first compare read fails with a 502: two compare reads" 2 "$(compare_reads)"
# A 404 is no transient error: held at once.
fresh; changes bin/x.sh; echo 'Not Found' > "${FX}/compare.main.404"; merge "${URL}"
refused "a story PR whose compare is a 404" "held: s (its files at ${H1:0:7} could not be read"
check "a story PR whose compare is a 404: names the 404" said "HTTP 404"
is "a story PR whose compare is a 404: one compare read, no retry" 1 "$(compare_reads)"
# A read that hangs stops at BASE_MOVED_WAIT and holds.
fresh; changes bin/x.sh; touch "${FX}/compare.hang"; merge SWARM_BASE_MOVED_WAIT=2 "${URL}"
refused "a story PR whose compare hangs" "held: s (its files at ${H1:0:7} could not be read: the compare took over 2s"
# Fewer files at the pin than the PR changes is a list it cannot read too, and it says how many.
fresh; changes bin/x.sh; echo 3 > "${FX}/nfiles"; merge "${URL}"
refused "a story PR whose pinned compare lists fewer files than it changes" "held: s (its files at ${H1:0:7} could not be read: the compare of main with ${H1:0:7} lists 2 of the 3 files the PR changes"
# Over 300 files, or none: never listed, so the hold says it stands, with no read.
fresh; changes bin/x.sh; echo 301 > "${FX}/nfiles"; merge "${URL}"
refused "a story PR of 301 files" "held: s (its files at ${H1:0:7} could not be read: the compare of main with ${H1:0:7} lists at most 300 files, and the PR changes 301, so it cannot list them all"
is "a story PR of 301 files: no compare read" 0 "$(compare_reads)"
fresh; echo '[]' > "${FX}/files"; echo 0 > "${FX}/nfiles"; merge "${URL}"
refused "a story PR of no file" "held: s (its files at ${H1:0:7} could not be read: the PR changes no file"
# The PR's files API lists a later head's harmless files; the pinned head adds hooks/x.sh.
fresh; changes bin/x.sh
echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"hooks/x.sh","status":"added"}]}' > "${FX}/compare.main"
merge "${URL}"; refused "a story PR whose pinned head adds hooks/x.sh behind a harmless later file list" "held: s changes hooks/x.sh"

# --- The hold runs after the story lookup and the head's CI check: those refusals come first, with no read.
fresh; rm "${S}"; changes hooks/x.sh; merge "${URL}"
refused "a PR no story lists, changing hooks/x.sh" "no story or epic lists ${URL} on its prs: line: run swarm.sh review"
is "a PR no story lists, changing hooks/x.sh: no compare read" 0 "$(compare_reads)"
fresh; changes hooks/x.sh; item s "status: ready" "prs: ${URL}"; merge "${URL}"
refused "a PR whose story is not in review, changing hooks/x.sh" "s is ready, not review"
is "a PR whose story is not in review, changing hooks/x.sh: no compare read" 0 "$(compare_reads)"
fresh; changes hooks/x.sh; checks "${FX}/${H1}.checks" "$(run test completed failure)"; merge "${URL}"
refused "a PR with a red head, changing hooks/x.sh" "the head ${H1:0:7} is not green"
is "a PR with a red head, changing hooks/x.sh: no compare read" 0 "$(compare_reads)"

# --- A --board PR under merge = agent reads no compare of main with its head.
fresh; merge --board "${URL}"
check "a --board PR under merge = agent: gh pr merge ran" merged
is "a --board PR under merge = agent: no compare of main with the head" 0 "$(compare_reads)"

# --- merge = human: an HLD granting merge does not cover a protected path, in any case of letters.
# granted [url] [config line]... — merge = human and each config line; story s in review listing <url>
# (URL when none), under epic g, under agreed HLD h granting merge; the board's origin <url>'s repo.
granted() {
  local url="${1:-${URL}}" repo
  [[ $# -eq 0 ]] || shift
  repo="${url#https://github.com/}"
  fresh "merge = human" "$@"; hld h merge g
  item s "status: review" "prs: ${url}" "epic: g"; echo "{\"nameWithOwner\":\"${repo%/pull/*}\"}" > "${FX}/origin"
}
# hold_field — the hold= field of events.tsv's last merge line, "" with none.
hold_field() { awk -F'\t' '$2 == "merge"' "${P}/.swarm/events.tsv" | tail -1 | grep -o 'hold=[a-z-]*' || true; }
granted; changes hooks/x.sh; merge "${URL}"
refused "merge = human, granted, a story PR changing hooks/x.sh" "${URL} waits on the user's merge (merge = human, and the PR changes hooks/x.sh, which only the user merges)"
granted; changes bin/x.sh; merge "${URL}"
is "merge = human, granted, a story PR changing bin/x.sh merges" "${OK}" "$(events | paste -sd'|' -)"
is "merge = human, granted: two pinned compare reads, the one the epic guard and the grant's hold share, and the grant lookup's" 2 "$(compare_reads)"
# The grant's rule takes the names as written, so Hooks/x.sh passes it, but the grant's protected hold
# reads them in any case under merge_protected = off too, and holds it.
granted; changes Hooks/x.sh; merge "${URL}"
held_s "merge = human, granted, a story PR changing Hooks/x.sh" Hooks/x.sh
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- In the plugin's own repo (plugin.json's repository, read as merge_fixture.sh reads it), a story
# PR that changes one of its four Go packages, internal/layers/ (the checks that keep their rules in
# them) or .claude-plugin/ is held too, in any case of letters.
OWN_REPO="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' < "${REPO}/.claude-plugin/plugin.json")"
# own_fresh [owner/repo] — fresh, with story s listing PR 7 of [owner/repo] (the plugin's own repo, as
# written) as OWN_URL, and the board's origin that repo.
own_fresh() {
  OWN_URL="https://github.com/${1:-${OWN_REPO}}/pull/7"
  fresh; item s "status: review" "prs: ${OWN_URL}"; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"
}
for p in internal/guard/x.go internal/merge/x.go internal/release/x.go internal/agentenv/x.go internal/layers/x_test.go .claude-plugin/marketplace.json; do
  own_fresh; changes "${p}"; merge "${OWN_URL}"
  held_s "the plugin's own repo: a story PR changing ${p}" "${p}"
done
# The PR's URL keeps the case it was written in, and the repo is matched in any case.
MIXED="$(python3 -c 'import sys; print(sys.argv[1].title())' "${OWN_REPO}")"
mixed_both() { [[ "${MIXED%/*}" != "${OWN_REPO%/*}" && "${MIXED#*/}" != "${OWN_REPO#*/}" ]]; }
check "the plugin's own repo in mixed case: ${MIXED} differs from ${OWN_REPO} in owner and name" mixed_both
own_fresh "${MIXED}"; changes internal/merge/x.go; merge "${OWN_URL}"
held_s "the plugin's own repo written ${MIXED}: a story PR changing internal/merge/x.go" internal/merge/x.go
for p in Internal/Merge/x.go .Claude-Plugin/x.json; do
  own_fresh; changes "${p}"; merge "${OWN_URL}"
  held_s "the plugin's own repo: a story PR changing ${p}" "${p}"
done
# A whole directory with its slash: internal/guardian/ is not internal/guard/, and internal/layersx/ is
# not internal/layers/.
for p in internal/guardian/x.go internal/layersx/x.go; do
  own_fresh; changes "${p}"; merge "${OWN_URL}"
  is "the plugin's own repo: a story PR changing ${p} merges" "${OK}" "$(events | paste -sd'|' -)"
  check "the plugin's own repo: a story PR changing ${p}: gh pr merge ran" merged
done
# In o/r those paths are no one's: the PR merges.
fresh; changes internal/merge/x.go .claude-plugin/plugin.json; merge "${URL}"
is "o/r: a story PR changing internal/merge/x.go and .claude-plugin/plugin.json merges" "${OK}" "$(events | paste -sd'|' -)"
check "o/r: a story PR changing internal/merge/x.go and .claude-plugin/plugin.json: gh pr merge ran" merged
# With a plugin.json that names no repository, plugin_repo cannot answer, so the paths are held in o/r
# too, the line saying why (fails closed); a path of every repo's list needs no such note, and a PR
# changing none of them still merges.
NOREPO="${ROOT}/norepo"; mkdir -p "${NOREPO}/.claude-plugin"; cp -R "${REPO}/bin" "${NOREPO}/"; copy_lists "${REPO}" "${NOREPO}"
python3 -c 'import json, sys; d = json.load(sys.stdin); d.pop("repository"); print(json.dumps(d))' \
  < "${REPO}/.claude-plugin/plugin.json" > "${NOREPO}/.claude-plugin/plugin.json"
# norepo_merge <args> — merge, run from the copy of the plugin whose plugin.json names no repository.
# shellcheck disable=SC2034 # merge_fixture.sh's merge runs ${SWARM}
norepo_merge() { local SWARM="${NOREPO}/bin/swarm.sh"; merge "$@"; }
fresh; changes internal/merge/x.go; norepo_merge "${URL}"
refused "o/r, plugin.json naming no repository: a story PR changing internal/merge/x.go" \
  "held: s changes internal/merge/x.go, which only the user merges (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo); the user merges it"
check "o/r, plugin.json naming no repository: events.tsv has merge s held:" logged '^merge s held: s changes internal/merge/x.go'
fresh; changes hooks/x.sh; norepo_merge "${URL}"
held_s "o/r, plugin.json naming no repository: a story PR changing hooks/x.sh" hooks/x.sh
fresh; changes bin/x.sh; norepo_merge "${URL}"
is "o/r, plugin.json naming no repository: a story PR changing bin/x.sh merges" "${OK}" "$(events | paste -sd'|' -)"

# --- merge = human, merge_protected = off, under an HLD granting merge: one case per path of the full
# list, in o/r for every repo's and in the plugin's own repo for its own. As written, the grant lookup
# refuses it with no hold=; in other case of letters the lookup passes it and the grant's protected
# hold holds it with hold=protected (before protected-hold-grant it merged); with the path dropped, the
# same PR merges.
# grant_cases <url> <path>:<path in other case>... — the three cases for each pair, on <url>.
grant_cases() {
  local url="$1" pair p q; shift
  for pair in "$@"; do
    p="${pair%%:*}"; q="${pair#*:}"
    granted "${url}"; changes "${p}"; merge "${url}"
    refused "merge = human, off, granted, ${p}" "${url} waits on the user's merge (merge = human, and the PR changes ${p}, which only the user merges)"
    is "merge = human, off, granted, ${p}: no hold= field" "" "$(hold_field)"
    granted "${url}"; changes "${q}"; merge "${url}"
    held_s "merge = human, off, granted, ${q}" "${q}"
    is "merge = human, off, granted, ${q}: hold=protected" hold=protected "$(hold_field)"
    granted "${url}"; changes; merge "${url}"
    is "merge = human, off, granted, ${p} dropped: merges" "${OK}" "$(events | paste -sd'|' -)"
  done
}
OWN_GRANT="https://github.com/${OWN_REPO}/pull/7"
grant_cases "${URL}" .claude/swarm/config:.Claude/swarm/config .claude/settings.json:.CLAUDE/settings.json \
  .github/workflows/ci.yml:.GitHub/workflows/ci.yml Makefile:MAKEFILE GNUmakefile:GNUMakefile makefile:MakeFile hooks/x.sh:Hooks/x.sh
grant_cases "${OWN_GRANT}" internal/guard/x.go:Internal/Guard/x.go internal/merge/x.go:Internal/Merge/x.go \
  internal/release/x.go:INTERNAL/release/x.go internal/agentenv/x.go:internal/AgentEnv/x.go \
  internal/layers/x_test.go:internal/Layers/x_test.go .claude-plugin/plugin.json:.Claude-Plugin/plugin.json
# The boundary merge_protected sets under the grant: on lifts Hooks/x.sh, saying and logging so; code
# lifts Internal/Merge/x.go in the plugin's own repo and still holds Hooks/x.sh.
granted "${URL}" "merge_protected = on"; changes Hooks/x.sh; merge "${URL}"
is "merge = human, on, granted, Hooks/x.sh: merges with the lifted line" \
  "merge s protected path: Hooks/x.sh, merged under merge_protected = on|${OK}" "$(events | paste -sd'|' -)"
check "merge = human, on, granted, Hooks/x.sh: gh pr merge ran" merged
granted "${OWN_GRANT}" "merge_protected = code"; changes Internal/Merge/x.go; merge "${OWN_GRANT}"
is "merge = human, code, granted, the plugin's own repo, Internal/Merge/x.go: merges with the lifted line" \
  "merge s protected path: Internal/Merge/x.go, merged under merge_protected = code|${OK}" "$(events | paste -sd'|' -)"
granted "${URL}" "merge_protected = code"; changes Hooks/x.sh; merge "${URL}"
held_s "merge = human, code, granted, Hooks/x.sh" Hooks/x.sh
rm -rf "${P}/docs/hld" "${P}/docs/epics"

# --- The protected-path check runs in merge's process now, so no binary can fail it: internal/merge's
# TestProtectedHoldCheckErrorHolds holds a PR whose check cannot run, saying so.

finish "merge protected hold"
