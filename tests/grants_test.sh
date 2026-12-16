#!/usr/bin/env bash
# grants_test.sh — swarm.sh grants: the agreed HLD over a story, epic or PR and its grants, on a
# fixture board. A story walks epic: then parent: up to an epic with hld:; a draft, superseded or
# missing HLD, a story with no epic and a parent: cycle print none; a bad grant dies with the file and
# line. A name that is no story or epic but an HLD in hld/ is that HLD (an agreed one prints itself and
# its grants, any other none); a story or epic of the same name wins; a path as the name dies with bad
# slug. A PR under no HLD prints held: and why, the one line, and so does a PR under one that merge's
# money holds hold: a costs: money story, or a board PR whose diff changes a costs: line. gh is a stub on PATH answering a
# PR's files and head contents from ${FX}.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; B="${P}/docs"; FX="${ROOT}/fx"; HEAD=1111111111111111111111111111111111111111
mkdir -p "${P}/.claude/swarm" "${B}/hld" "${B}/epics" "${B}/stories" "${FX}" "${ROOT}/bin"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/o/r.git
fails=0

# gh: repo view names O/R, or ${FX}/repo-name's repo when there is one (fails with ${FX}/repo-view.fail);
# pr view <n> answers ${FX}/pr.<n>; pr diff <n> answers ${FX}/diff.<n>, or nothing (fails with
# ${FX}/diff.<n>.fail); api
# <path> answers ${FX}/<path with / and ? as _>, else a 404. Each call is a line in ${FX}/gh.log.
printf '#!/usr/bin/env bash\nFX="%s"\n' "${FX}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${FX}/gh.log"
case "$1 $2" in
  "repo view") [ ! -e "${FX}/repo-view.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
               r=O/R; [ ! -e "${FX}/repo-name" ] || r="$(cat "${FX}/repo-name")"; echo "{\"nameWithOwner\":\"${r}\"}" ;;
  "pr view") cat "${FX}/pr.$3" ;;
  "pr diff") [ ! -e "${FX}/diff.$3.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             [ ! -e "${FX}/diff.$3" ] || cat "${FX}/diff.$3" ;;
  *) for a in "$@"; do p="${a}"; done; p="${p//\//_}"; p="${p//\?/_}"
     if [ -e "${FX}/${p}" ]; then cat "${FX}/${p}"; else echo "gh: Not Found (HTTP 404)" >&2; exit 1; fi ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# item <file> <front-matter line>... — a board item with that front matter and a body.
item() { local f="$1" t; t="$(basename "$1" .md)"; shift; { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${t}"; } > "${f}"; }
item "${B}/hld/2026-01-01-a.md" "title: A" "status: agreed" "grants: [merge, stories]"
item "${B}/hld/2026-01-01-b.md" "title: B" "status: agreed" "grants: [release]"
item "${B}/hld/draft.md" "status: draft" "grants: [merge]"
item "${B}/hld/old.md" "status: superseded" "grants: [merge]"
item "${B}/hld/bad.md" "title: Bad" "status: agreed" "grants: [merge, deploy]"
item "${B}/hld/blk.md" "title: Block" "status: agreed" "grants:" "  - merge"
item "${B}/hld/blk2.md" "title: Block" "status: agreed" "grants:" "" "# the grants" "  - merge"
item "${B}/hld/open.md" "title: Open" "status: agreed" "grants: [merge," "  deploy]"
item "${B}/epics/top.md" "status: split" "hld: 2026-01-01-a"
item "${B}/epics/child.md" "status: active" "parent: top"
item "${B}/epics/top-b.md" "status: active" "hld: 2026-01-01-b"
item "${B}/epics/e-draft.md" "status: active" "hld: draft"
item "${B}/epics/e-old.md" "status: active" "hld: old"
item "${B}/epics/e-gone.md" "status: active" "hld: no-such-hld"
item "${B}/epics/e-bad.md" "status: active" "hld: bad"
item "${B}/epics/e-blk.md" "status: active" "hld: blk"
item "${B}/epics/e-blk2.md" "status: active" "hld: blk2"
item "${B}/epics/e-open.md" "status: active" "hld: open"
item "${B}/epics/cyc-a.md" "status: active" "parent: cyc-b"
item "${B}/epics/cyc-b.md" "status: active" "parent: cyc-a"
item "${B}/stories/s-child.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/3"
item "${B}/stories/s-hld.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/4"
item "${B}/stories/s-cross.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/12"
item "${B}/stories/s-draft.md" "status: ready" "epic: e-draft"
item "${B}/stories/s-old.md" "status: ready" "epic: e-old"
item "${B}/stories/s-gone.md" "status: ready" "epic: e-gone"
item "${B}/stories/s-orphan.md" "status: ready" "epic: no-such-epic"
item "${B}/stories/s-cyc.md" "status: ready" "epic: cyc-a"
item "${B}/stories/s-bad.md" "status: ready" "epic: e-bad"
item "${B}/stories/s-blk.md" "status: ready" "epic: e-blk"
item "${B}/stories/s-blk2.md" "status: ready" "epic: e-blk2"
item "${B}/stories/s-open.md" "status: ready" "epic: e-open"
item "${B}/stories/s-cfg.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/15"
# No epic: in the front matter; a body line naming one is not read.
item "${B}/stories/s-none.md" "status: ready"
echo "epic: child" >> "${B}/stories/s-none.md"

# grants <arg> — swarm.sh grants in the project, its output (stdout and stderr) in ${ROOT}/out
# (a walk that loops is ended by make test's per-file timeout).
grants() {
  rc=0
  (cd "${PROJ:-${P}}" && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" grants "$1" > "${ROOT}/out" 2>&1) || rc=$?
}
expect() { # <name> <arg> <expected output>
  grants "$2"
  if [[ ${rc} -eq 0 && "$(cat "${ROOT}/out")" == "$3" ]]; then echo "ok   $1"
  else echo "FAIL $1 (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
}

A="${B}/hld/2026-01-01-a.md"
# The tail of the held line for a PR that changes an HLD and does not only plan one.
NOPLAN=', and is not a board PR that only plans one agreed HLD into epics'
expect child-epic-parent-hld s-child "$(printf '%s\nmerge\nstories' "${A}")"
expect epic-itself child "$(printf '%s\nmerge\nstories' "${A}")"
expect draft-hld-none s-draft none
expect superseded-hld-none s-old none
expect missing-hld-file-none s-gone none
expect missing-epic-none s-orphan none
expect no-epic-none s-none none
expect parent-cycle-ends s-cyc none
# An HLD named directly: an agreed one prints itself and its grants, none for no grants, a draft or
# superseded one prints none, a bad grant dies with its file and line, and a story or epic of the
# same name wins.
item "${B}/hld/2026-01-01-c.md" "title: C" "status: agreed"
item "${B}/hld/clash.md" "title: Clash" "status: agreed" "grants: [release]"
item "${B}/stories/clash.md" "status: ready" "epic: child"
expect hld-arg-agreed 2026-01-01-a "$(printf '%s\nmerge\nstories' "${A}")"
expect hld-arg-no-grants-none 2026-01-01-c "$(printf '%s\nnone' "${B}/hld/2026-01-01-c.md")"
expect hld-arg-draft-none draft none
expect hld-arg-superseded-none old none
item "${B}/hld/2026-01-01-d.md" "title: D" "status: agreed" "grants: [epics, merge]"
expect hld-arg-epics-and-merge 2026-01-01-d "$(printf '%s\nepics\nmerge' "${B}/hld/2026-01-01-d.md")"
item "${B}/hld/clash-e.md" "title: Clash E" "status: agreed" "grants: [release]"
item "${B}/epics/clash-e.md" "status: active" "parent: top"
expect hld-arg-and-epic-same-name-epic-wins clash-e "$(printf '%s\nmerge\nstories' "${A}")"
expect hld-arg-and-story-same-name-story-wins clash "$(printf '%s\nmerge\nstories' "${A}")"
grants bad
if [[ ${rc} -ne 0 ]] && grep -qF "${B}/hld/bad.md:4: grants must be epics, stories, merge or release" "${ROOT}/out"; then
  echo "ok   hld-arg-bad-grant-dies-with-file-and-line"
else echo "FAIL hld-arg-bad-grant-dies-with-file-and-line (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
# No argument: the usage line names every kind of argument, an HLD's name among them.
rc=0; (cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" \
  bash "${SWARM}" grants > "${ROOT}/out" 2>&1) || rc=$?
if [[ ${rc} -ne 0 ]] && grep -qF "usage: swarm.sh grants <story | epic | hld | PR URL>" "${ROOT}/out"; then echo "ok   no-arg-usage-names-hld"
else echo "FAIL no-arg-usage-names-hld (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
grants ../epics/x
if [[ ${rc} -ne 0 ]] && grep -qF "bad slug" "${ROOT}/out"; then echo "ok   path-arg-dies-bad-slug"
else echo "FAIL path-arg-dies-bad-slug (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi

# story PRs: #3 changes code; #4 changes an HLD too, so it is held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.3"
echo '[{"filename":"bin/x.sh"}]' > "${FX}/repos_o_r_pulls_3_files_per_page=100"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.4"
echo '[{"filename":"bin/x.sh"},{"filename":"docs/hld/2026-01-01-a.md"}]' > "${FX}/repos_o_r_pulls_4_files_per_page=100"
expect story-pr https://github.com/o/r/pull/03 "$(printf '%s\nmerge\nstories' "${A}")"
expect story-pr-touching-hld-held https://github.com/o/r/pull/4 "held: the PR changes docs/hld/2026-01-01-a.md${NOPLAN}"
expect story-pr-host-case-touching-hld-held https://GitHub.com/O/r/pull/4 "held: the PR changes docs/hld/2026-01-01-a.md${NOPLAN}"
expect story-pr-host-case https://GitHub.com/O/r/pull/3 "$(printf '%s\nmerge\nstories' "${A}")"
# pr_stories reads it as #4, but its files cannot be listed by that spelling: held.
expect story-pr-odd-spelling-held 'https://github.com/o/r/pull/4,' "held: the URL is not a GitHub PR URL, https://github.com/<owner>/<repo>/pull/<number>"

grants s-bad
if [[ ${rc} -ne 0 ]] && grep -qF "${B}/hld/bad.md:4: grants must be epics, stories, merge or release" "${ROOT}/out"; then
  echo "ok   bad-grant-dies-with-file-and-line"
else echo "FAIL bad-grant-dies-with-file-and-line (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi

# dies <name> <slug> <hld> — swarm.sh grants <slug> fails, naming line 4 of <hld> as no one-line list.
dies() {
  grants "$2"
  if [[ ${rc} -ne 0 ]] && grep -qF "${B}/hld/$3:4: grants must be a one-line [..] list" "${ROOT}/out"; then echo "ok   $1"
  else echo "FAIL $1 (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
}
dies block-list-grants-dies-with-file-and-line s-blk blk.md
dies block-list-after-blank-and-comment-dies s-blk2 blk2.md
dies open-bracket-grants-dies s-open open.md

# board PR #7 touches epics under two HLDs: held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.7"
echo '[{"filename":"docs/epics/child.md"},{"filename":"docs/epics/top-b.md"}]' > "${FX}/repos_o_r_pulls_7_files_per_page=100"
cp "${B}/epics/child.md" "${FX}/repos_o_r_contents_docs_epics_child.md_ref=${HEAD}"
cp "${B}/epics/top-b.md" "${FX}/repos_o_r_contents_docs_epics_top-b.md_ref=${HEAD}"
expect board-pr-two-hlds-held https://github.com/o/r/pull/7 "held: the PR is under two HLDs: docs/hld/2026-01-01-a.md over docs/epics/child.md, and docs/hld/2026-01-01-b.md over docs/epics/top-b.md"

# board PR #8 adds a story under a new child epic and deletes s-child (read at the base): all under A.
echo '[{"filename":"docs/epics/grandchild.md"},{"filename":"docs/stories/new.md"},{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_8_files_per_page=100"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":3}" > "${FX}/pr.8"
item "${FX}/repos_o_r_contents_docs_epics_grandchild.md_ref=${HEAD}" "status: active" "parent: child"
item "${FX}/repos_o_r_contents_docs_stories_new.md_ref=${HEAD}" "status: ready" "epic: grandchild"
expect board-pr-one-hld https://github.com/o/r/pull/8 "$(printf '%s\nmerge\nstories' "${A}")"

# board PR #9 moves child under top-b at its head: the board's child and the head's differ, so held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.9"
echo '[{"filename":"docs/epics/child.md"}]' > "${FX}/repos_o_r_pulls_9_files_per_page=100"
item "${FX}/repos_o_r_contents_docs_epics_child.md_ref=${HEAD}" "status: active" "parent: top-b"
expect board-pr-rehomed-held https://github.com/o/r/pull/9 "held: the PR is under two HLDs: docs/hld/2026-01-01-a.md over docs/epics/child.md, and docs/hld/2026-01-01-b.md over docs/epics/child.md at the PR's head"

# board PR #10 touches an HLD: held, though its story is under A.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.10"
echo '[{"filename":"docs/hld/2026-01-01-a.md"},{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_10_files_per_page=100"
expect board-pr-touching-hld-held https://github.com/o/r/pull/10 "held: the PR changes docs/hld/2026-01-01-a.md${NOPLAN}"

# board PR #11 changes epics/child.md outside the board (docs/): held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.11"
echo '[{"filename":"epics/child.md"}]' > "${FX}/repos_o_r_pulls_11_files_per_page=100"
expect board-pr-outside-board-held https://github.com/o/r/pull/11 "held: no story's prs: lists the PR, and it changes epics/child.md, which is no story or epic file"

# story PR #12 (s-cross, under A) also changes top-b, an epic under B: held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.12"
echo '[{"filename":"bin/x.sh"},{"filename":"docs/epics/top-b.md"}]' > "${FX}/repos_o_r_pulls_12_files_per_page=100"
expect story-pr-touching-other-hld-held https://github.com/o/r/pull/12 "held: the PR is under two HLDs: docs/hld/2026-01-01-a.md over docs/stories/s-cross.md, and docs/hld/2026-01-01-b.md over docs/epics/top-b.md"

# With no origin, or no nameWithOwner for it, story PR #3's files cannot be checked: held.
git -C "${P}" remote remove origin
expect no-origin-held https://github.com/o/r/pull/3 "held: git or gh could not name the board's repo, so the PR's files could not be checked"
git -C "${P}" remote add origin https://github.com/o/r.git
: > "${FX}/repo-view.fail"
expect no-repo-name-held https://github.com/o/r/pull/3 "held: git or gh could not name the board's repo, so the PR's files could not be checked"
rm "${FX}/repo-view.fail"

# board PR #13 adds we#ird.md under child and deletes s-child: the # is read as itself, so both are A.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.13"
echo '[{"filename":"docs/stories/we#ird.md"},{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_13_files_per_page=100"
item "${FX}/repos_o_r_contents_docs_stories_we%23ird.md_ref=${HEAD}" "status: ready" "epic: child"
expect board-pr-odd-name https://github.com/o/r/pull/13 "$(printf '%s\nmerge\nstories' "${A}")"

# board PR #14 touches ghost.md, on neither the board nor the head, beside s-child (A): held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.14"
echo '[{"filename":"docs/stories/ghost.md"},{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_14_files_per_page=100"
expect board-pr-no-version-held https://github.com/o/r/pull/14 "held: the PR changes docs/stories/ghost.md, which neither the board nor the PR's head has, so no HLD is over it"

# story PR #15 (s-cfg, under A, which grants merge) also changes .claude/, .github/, a root Makefile
# or hooks/: held. Changing none of them, it is A's.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.15"
for f in config:.claude/swarm/config workflow:.github/workflows/ci.yml board-only:.github/swarm-board-only.sh \
  makefile:Makefile gnumakefile:GNUmakefile hooks:hooks/hooks.json settings:.claude/settings.json \
  claude-hooks:.claude/hooks/x.sh; do
  echo "[{\"filename\":\"bin/x.sh\"},{\"filename\":\"${f#*:}\"}]" > "${FX}/repos_o_r_pulls_15_files_per_page=100"
  expect "story-pr-touching-${f%%:*}-held" https://github.com/o/r/pull/15 "held: the PR changes ${f#*:}, which only the user merges"
done
echo '[{"filename":"bin/x.sh"},{"filename":"README.md"}]' > "${FX}/repos_o_r_pulls_15_files_per_page=100"
expect story-pr-touching-no-protected-path https://github.com/o/r/pull/15 "$(printf '%s\nmerge\nstories' "${A}")"
# The root Makefile renamed away (its previous_filename), or deleting s-child (A) on the board beside
# .github/: held.
echo '[{"filename":"bin/x.sh"},{"status":"renamed","filename":"old/Makefile","previous_filename":"Makefile"}]' \
  > "${FX}/repos_o_r_pulls_15_files_per_page=100"
expect story-pr-renaming-makefile-away-held https://github.com/o/r/pull/15 "held: the PR changes Makefile, which only the user merges"
echo '[{"filename":"docs/stories/s-child.md"},{"filename":".github/workflows/ci.yml"}]' > "${FX}/repos_o_r_pulls_15_files_per_page=100"
expect story-pr-touching-board-and-protected-path-held https://github.com/o/r/pull/15 "held: the PR changes .github/workflows/ci.yml, which only the user merges"
# In o/r internal/merge/ is no one's: story PR #15 touching it is A's, as before.
echo '[{"filename":"bin/x.sh"},{"filename":"internal/merge/x.go"}]' > "${FX}/repos_o_r_pulls_15_files_per_page=100"
expect o-r-story-pr-touching-internal-merge https://github.com/o/r/pull/15 "$(printf '%s\nmerge\nstories' "${A}")"
# With a plugin.json that names no repository, plugin_repo cannot answer, so internal/merge/ is
# protected in o/r too (fails closed): held; a PR touching none of the paths is still A's.
NOREPO="${ROOT}/norepo"; mkdir -p "${NOREPO}/.claude-plugin"; cp -R "$(dirname "${SWARM}")" "${NOREPO}/bin"; copy_lists "${SWARM%/bin/swarm.sh}" "${NOREPO}"
python3 -c 'import json, sys; d = json.load(sys.stdin); d.pop("repository"); print(json.dumps(d))' \
  < "$(dirname "${SWARM}")/../.claude-plugin/plugin.json" > "${NOREPO}/.claude-plugin/plugin.json"
# norepo_expect <name> <arg> <expected output> — expect, run from that copy of the plugin.
norepo_expect() { local SWARM="${NOREPO}/bin/swarm.sh"; expect "$@"; }
norepo_expect no-plugin-repo-story-pr-touching-internal-merge-held https://github.com/o/r/pull/15 "held: the PR changes internal/merge/x.go, which only the user merges (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo)"
echo '[{"filename":"bin/x.sh"},{"filename":"README.md"}]' > "${FX}/repos_o_r_pulls_15_files_per_page=100"
norepo_expect no-plugin-repo-story-pr-touching-no-protected-path https://github.com/o/r/pull/15 "$(printf '%s\nmerge\nstories' "${A}")"
# The protected-path check runs inside the binary's grants entry (internal/merge's Protected and
# Unlifted), with no process of its own to fail. When the binary fails on that entry, story PR #15,
# touching no protected path, gets no HLD and no grant: grants exits non-zero (it fails closed).
# SWARMDEV_BIN is a script that exits 1 on grants and runs the real binary for every other call, as
# swarm.sh's own start runs the binary too.
REAL_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
# shellcheck disable=SC2016 # the script expands $1 and $@ when it runs
printf '#!/bin/sh\n[ "$1" != grants ] || exit 1\nexec "%s" "$@"\n' "${REAL_BIN}" > "${ROOT}/fail-grants"
chmod +x "${ROOT}/fail-grants"
SWARMDEV_BIN="${ROOT}/fail-grants" grants https://github.com/o/r/pull/15
if [[ ${rc} -ne 0 ]] && ! grep -q '/hld/' "${ROOT}/out"; then echo "ok   binary-failing-on-grants-story-pr-no-hld"
else echo "FAIL binary-failing-on-grants-story-pr-no-hld (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
# In the plugin's own repo (plugin.json's repository, read as merge_fixture.sh reads it), with the
# board in it: story PR #20 (s-own, under A) touching internal/merge/ is held; touching
# bin/x.sh alone, it is A's.
OWN_REPO="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' < "$(dirname "${SWARM}")/../.claude-plugin/plugin.json")"
OWN_FILES="${FX}/repos_${OWN_REPO//\//_}_pulls_20_files_per_page=100"
echo "${OWN_REPO}" > "${FX}/repo-name"
item "${B}/stories/s-own.md" "status: review" "epic: child" "prs: https://github.com/${OWN_REPO}/pull/20"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.20"
echo '[{"filename":"bin/x.sh"},{"filename":"internal/merge/x.go"}]' > "${OWN_FILES}"
expect own-repo-story-pr-touching-internal-merge-held "https://github.com/${OWN_REPO}/pull/20" "held: the PR changes internal/merge/x.go, which only the user merges"
echo '[{"filename":"bin/x.sh"},{"filename":"README.md"}]' > "${OWN_FILES}"
expect own-repo-story-pr-touching-no-protected-path "https://github.com/${OWN_REPO}/pull/20" "$(printf '%s\nmerge\nstories' "${A}")"
rm "${FX}/repo-name" "${B}/stories/s-own.md"

# board PR #16 deletes s-child (A) and changes docs/README.md, a board file that is no epic or story: held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.16"
echo '[{"filename":"docs/stories/s-child.md"},{"filename":"docs/README.md"}]' > "${FX}/repos_o_r_pulls_16_files_per_page=100"
expect board-pr-other-board-file-held https://github.com/o/r/pull/16 "held: no story's prs: lists the PR, and it changes docs/README.md, which is no story or epic file"

# board PR #17 changes bin/x.sh beside s-child (A): no story lists it, so held.
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.17"
echo '[{"filename":"bin/x.sh"},{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_17_files_per_page=100"
expect board-pr-code-file-held https://github.com/o/r/pull/17 "held: no story's prs: lists the PR, and it changes bin/x.sh, which is no story or epic file"
# expect_fail <name> <arg> — grants fails and prints no HLD.
expect_fail() {
  grants "$2"
  if [[ ${rc} -ne 0 ]] && ! grep -q '/hld/' "${ROOT}/out"; then echo "ok   $1"
  else echo "FAIL $1 (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
}
# Story s-null (under A) lists PR #57, which touches s-child.md; gh gives its head as null, then as no
# SHA: grants fails rather than read the board at a head that is none and print A.
item "${B}/stories/s-null.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/57"
echo '[{"filename":"docs/stories/s-child.md"}]' > "${FX}/repos_o_r_pulls_57_files_per_page=100"
echo '{"headRefOid":null,"changedFiles":1}' > "${FX}/pr.57"
expect_fail null-head-fails https://github.com/o/r/pull/57
echo '{"headRefOid":"None","changedFiles":1}' > "${FX}/pr.57"
expect_fail no-sha-head-fails https://github.com/o/r/pull/57
rm "${B}/stories/s-null.md"

# a PR in another repo is held.
expect other-repo-held https://github.com/x/y/pull/7 "held: no story's prs: lists the PR, and it is in x/y, not in the board's repo o/r"

# /plan-hld's board PRs, each at head h<n>. A PR that sets plan's planned: and ## Epics links and adds
# two epics with hld: plan is under plan; any other change to the HLD, a second HLD, deleting it, an
# epic under another HLD, or an epic the PR changes rather than adds is held.
# hld <file> <front-matter line>... — an HLD whose last section, ## Epics, holds ${EPICS} then ${AFTER},
# with ${BEFORE} at the end of its ## Design.
hld() {
  local f="$1"; shift
  { echo ---; printf '%s\n' "$@"; echo ---
    printf '\n# Plan\n\n## Design\nthe design\n%s\n## Open questions\nnone\n\n## Epics\n%s\n%s' "${BEFORE:-}" "${EPICS:-}" "${AFTER:-}"; } > "${f}"
}
# pr <n> <path>... — PR #<n>, at head h<n>, changes <path>s: an hld/ file modified, any other added
# (status <n> <path> <status> sets one).
pr() {
  local n="$1" p l="" st; shift
  for p in "$@"; do st=added; [[ "${p}" != *hld/* ]] || st=modified; l+="${l:+,}{\"status\":\"${st}\",\"filename\":\"${p}\"}"; done   # loose-match: ok a path under hld/
  echo "{\"headRefOid\":\"$(printf '%040d' "${n}")\",\"changedFiles\":$#}" > "${FX}/pr.${n}"
  echo "[${l}]" > "${FX}/repos_o_r_pulls_${n}_files_per_page=100"
}
at() { local p="$2"; echo "${FX}/repos_o_r_contents_${p//\//_}_ref=$(printf '%040d' "$1")"; }   # at <n> <path> — <path>'s copy at #<n>'s head, <n> as 40 digits
status() { sed -i.bak "s|\"status\":\"[a-z]*\",\"filename\":\"$2\"|\"status\":\"$3\",\"filename\":\"$2\"|" "${FX}/repos_o_r_pulls_$1_files_per_page=100"; }
# planned <n> <hld> [hld: of the second epic] — PR #<n> plans <hld>: its planned: (today, as /plan-hld
# writes it) and ## Epics links (${EPICS}, by default one list-item link each) at the head, and epics
# p-one and p-two added with hld: <hld>, status: ${EPIC_STATUS} (draft).
planned() {
  local h="$2" g
  pr "$1" docs/epics/p-one.md docs/epics/p-two.md "docs/hld/$2.md"
  item "$(at "$1" docs/epics/p-one.md)" "status: ${EPIC_STATUS:-draft}" "hld: ${h}"
  item "$(at "$1" docs/epics/p-two.md)" "status: ${EPIC_STATUS:-draft}" "hld: ${3:-${h}}"
  g="$(get "${B}/hld/$2.md" grants)"
  EPICS="${EPICS-$'- [p-one](../epics/p-one.md)\n- [p-two](../epics/p-two.md)\n'}" \
    hld "$(at "$1" "docs/hld/$2.md")" "title: Plan" "status: $(get "${B}/hld/$2.md" status)" "planned: ${TODAY}" ${g:+"grants: ${g}"}
}
get() { sed -n "s/^$2: //p" "$1" | head -1; }   # get <file> <key> — its first <key>: value
TODAY="$(date +%Y-%m-%d)"
hld "${B}/hld/plan.md" "title: Plan" "status: agreed" "grants: [merge]"
hld "${B}/hld/plan-nm.md" "title: Plan" "status: agreed"
hld "${B}/hld/plan-draft.md" "title: Plan" "status: draft" "grants: [merge]"

# Both grant outputs: under merge = human the plan PR merges with grants: [merge] and waits without it.
planned 30 plan; planned 31 plan-nm
grants https://github.com/o/r/pull/30; a="$(cat "${ROOT}/out")"; r30=${rc}
grants https://github.com/o/r/pull/31; b="$(cat "${ROOT}/out")"
if [[ ${r30} -eq 0 && ${rc} -eq 0 && "${a}" == "$(printf '%s\nmerge' "${B}/hld/plan.md")" && "${b}" == "$(printf '%s\nnone' "${B}/hld/plan-nm.md")" ]]; then
  echo "ok   plan-pr-merge-grant-or-none"
else echo "FAIL plan-pr-merge-grant-or-none (exit ${r30}, ${rc}):"; printf '%s\n%s\n' "${a}" "${b}" | sed 's/^/     /'; fails=$((fails + 1)); fi
planned 32 plan-draft
expect plan-pr-draft-hld-held https://github.com/o/r/pull/32 "held: the PR changes docs/hld/plan-draft.md${NOPLAN}"
# The draft HLD alone, its epics untouched: held.
pr 33 docs/hld/plan-draft.md; cp "$(at 32 docs/hld/plan-draft.md)" "$(at 33 docs/hld/plan-draft.md)"
expect plan-pr-draft-hld-only-held https://github.com/o/r/pull/33 "held: the PR changes docs/hld/plan-draft.md${NOPLAN}"
planned 34 plan; sed -i.bak 's/^status: agreed$/status: superseded/' "$(at 34 docs/hld/plan.md)"
expect plan-pr-status-change-held https://github.com/o/r/pull/34 "held: the PR changes docs/hld/plan.md above its last ## Epics"
planned 35 plan; sed -i.bak 's/^grants: \[merge\]$/grants: [merge, release]/' "$(at 35 docs/hld/plan.md)"
expect plan-pr-grants-change-held https://github.com/o/r/pull/35 "held: the PR changes docs/hld/plan.md above its last ## Epics"
planned 36 plan; sed -i.bak 's/^the design$/another design/' "$(at 36 docs/hld/plan.md)"
expect plan-pr-body-line-outside-epics-held https://github.com/o/r/pull/36 "held: the PR changes docs/hld/plan.md above its last ## Epics"
# plan and plan-nm, each changed as a plan PR would.
planned 37 plan; planned 99 plan-nm; cp "$(at 99 docs/hld/plan-nm.md)" "$(at 37 docs/hld/plan-nm.md)"
pr 37 docs/epics/p-one.md docs/epics/p-two.md docs/hld/plan-nm.md docs/hld/plan.md
expect plan-pr-second-hld-held https://github.com/o/r/pull/37 "held: the PR changes docs/hld/plan-nm.md${NOPLAN}"
planned 38 plan; rm "$(at 38 docs/hld/plan.md)"
expect plan-pr-deleting-hld-held https://github.com/o/r/pull/38 "held: the PR's head deletes docs/hld/plan.md, a board file the PR changes"
planned 39 plan 2026-01-01-b
expect plan-pr-epic-under-other-hld-held https://github.com/o/r/pull/39 "held: the PR is under two HLDs: docs/hld/plan.md over docs/epics/p-one.md at the PR's head, and docs/hld/2026-01-01-b.md over docs/epics/p-two.md at the PR's head"
# planned: and ## Epics set on agreed plan with no epic beside them: held.
planned 42 plan; pr 42 docs/hld/plan.md
expect plan-pr-agreed-hld-only-held https://github.com/o/r/pull/42 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# A story PR under A (s-hld43) that touches A's file and code, its head unread: held.
item "${B}/stories/s-hld43.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/43"
pr 43 bin/x.sh docs/hld/2026-01-01-a.md; echo '{"headRefOid":"","changedFiles":2}' > "${FX}/pr.43"
expect story-pr-touching-hld-no-head-held https://github.com/o/r/pull/43 "held: the PR changes docs/hld/2026-01-01-a.md${NOPLAN}"
# The plan PR also adds a story under p-one: held.
planned 44 plan; pr 44 docs/epics/p-one.md docs/epics/p-two.md docs/hld/plan.md docs/stories/p-story.md
item "$(at 44 docs/stories/p-story.md)" "status: ready" "epic: p-one"
expect plan-pr-with-story-held https://github.com/o/r/pull/44 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# s-p45 (under plan, through p-board) lists a plan PR that also changes epics/stray.md outside the board: held.
item "${B}/epics/p-board.md" "status: active" "hld: plan"
item "${B}/stories/s-p45.md" "status: review" "epic: p-board" "prs: https://github.com/o/r/pull/45"
planned 45 plan; pr 45 docs/epics/p-one.md docs/hld/plan.md epics/stray.md
expect plan-pr-with-file-outside-board-held https://github.com/o/r/pull/45 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# p-board leaves plan, so no epic on the board names it and plan is due a plan again (hld_due).
item "${B}/epics/p-board.md" "status: active"
# The plan PR moves top-b, an epic under B on the board, to hld: plan: held.
planned 46 plan; pr 46 docs/epics/top-b.md docs/hld/plan.md; status 46 docs/epics/top-b.md modified
item "$(at 46 docs/epics/top-b.md)" "status: active" "hld: plan"
expect plan-pr-rehoming-epic-held https://github.com/o/r/pull/46 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# unread <name> <pr> <held line> — swarm.sh grants <pr> prints that held line and reads no file at the
# PR's head.
unread() {
  : > "${FX}/gh.log"; grants "$2"
  if [[ ${rc} -eq 0 && "$(cat "${ROOT}/out")" == "$3" ]] && ! grep -q /contents/ "${FX}/gh.log"; then echo "ok   $1"
  else echo "FAIL $1 (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out" "${FX}/gh.log"; fails=$((fails + 1)); fi
}
# The finish PR deletes plan; #4 touches A's file and code; #32 plans a draft HLD.
pr 48 docs/hld/plan.md
unread finish-pr-held-head-unread https://github.com/o/r/pull/48 "held: the PR changes docs/hld/plan.md${NOPLAN}"
unread story-pr-touching-hld-head-unread https://github.com/o/r/pull/4 "held: the PR changes docs/hld/2026-01-01-a.md${NOPLAN}"
unread plan-pr-draft-hld-head-unread https://github.com/o/r/pull/32 "held: the PR changes docs/hld/plan-draft.md${NOPLAN}"
# Only lines after the board's last ## Epics may change, and only to blank lines and list-item links.
# Each HLD hides a ## Epics line or a heading in its Design (in <pre>, <details>, a code fence, a list
# item, indented, setext): #40 changes a line there and is held; #41 adds only the Epics links and is
# under the HLD, so a code fence in Design no longer holds it.
# bypass <name> <end of ## Design> — both PRs on plan-<name>, whose ## Design ends with the hidden line.
bypass() {
  local h="plan-$1"
  BEFORE="$2" hld "${B}/hld/${h}.md" "title: Plan" "status: agreed" "grants: [merge]"
  BEFORE="$2" planned 40 "${h}"; sed -i.bak 's/^hidden$/changed/' "$(at 40 "docs/hld/${h}.md")"
  expect "plan-pr-$1-before-last-epics-held" https://github.com/o/r/pull/40 "held: the PR changes docs/hld/${h}.md above its last ## Epics"
  BEFORE="$2" planned 41 "${h}"
  expect "plan-pr-$1-after-last-epics" https://github.com/o/r/pull/41 "$(printf '%s\nmerge' "${B}/hld/${h}.md")"
}
bypass pre $'<pre>\n## Epics\nhidden\n</pre>\n'
bypass details $'<details>\n## Epics\nhidden\n</details>\n'
bypass fence $'```\n## Epics\nhidden\n```\n'
bypass list $'- ## Epics\nhidden\n'
bypass indented $'   ## Epics\nhidden\n'
bypass setext $'Epics\n-----\nhidden\n'
# A line after the board's last ## Epics that is no blank line or list-item link (a heading in any
# form, HTML, text, a link with no bullet) opens a section the plan check would leave unpinned: held, though
# the PR adds only the Epics links (#60), and held when it drops that line and adds them (#65).
for c in 'h1:# Appendix' 'h3:### Sub' 'indented:   ## Risks' $'setext:Risks\n-----' 'list:- ## Risks' 'quoted:> # Note' \
  'html:<h2>Risks</h2>' 'text:the risk' 'bare-link:[p-x](../epics/p-x.md)'; do
  h="plan-after-${c%%:*}"
  AFTER="${c#*:}"$'\n' hld "${B}/hld/${h}.md" "title: Plan" "status: agreed" "grants: [merge]"
  AFTER="${c#*:}"$'\n' planned 60 "${h}"
  expect "plan-pr-${c%%:*}-after-epics-held" https://github.com/o/r/pull/60 "held: the PR changes docs/hld/${h}.md${NOPLAN}"
  planned 65 "${h}"
  expect "plan-pr-${c%%:*}-after-epics-dropped-held" https://github.com/o/r/pull/65 "held: the PR changes docs/hld/${h}.md${NOPLAN}"
done
# The head may add nothing but links after the board's last ## Epics: a section appended there, or an
# HTML heading, is held. Each link is exactly `- [text](../epics/<slug>.md)`, to an epic the board has
# or the PR adds: text after the link, another target, an epic in neither place, or a * bullet is held;
# blank lines between the links are fine.
planned 70 plan; printf '\n## Decisions\nwe drop the design\n' >> "$(at 70 docs/hld/plan.md)"
expect plan-pr-head-section-after-epics-held https://github.com/o/r/pull/70 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
planned 71 plan; printf '<h2>Constraints</h2>\n' >> "$(at 71 docs/hld/plan.md)"
expect plan-pr-head-html-after-epics-held https://github.com/o/r/pull/71 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'- [p-one](../epics/p-one.md) Design change: auth layer dropped\n- [p-two](../epics/p-two.md)\n' planned 72 plan
expect plan-pr-link-trailing-text-held https://github.com/o/r/pull/72 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'- [p-one](https://evil.example)\n- [p-two](../epics/p-two.md)\n' planned 74 plan
expect plan-pr-external-link-held https://github.com/o/r/pull/74 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'- [p-one](../epics/p-one.md)\n- [p-x](../epics/p-x.md)\n' planned 75 plan
expect plan-pr-link-to-missing-epic-held https://github.com/o/r/pull/75 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'* [p-one](../epics/p-one.md)\n- [p-two](../epics/p-two.md)\n' planned 76 plan
expect plan-pr-star-bullet-held https://github.com/o/r/pull/76 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'- [p-one](../epics/p-one.md)\n\n- [p-board](../epics/p-board.md)\n- [p-two](../epics/p-two.md)\n' planned 77 plan
expect plan-pr-links-to-added-and-board-epics https://github.com/o/r/pull/77 "$(printf '%s\nmerge' "${B}/hld/plan.md")"
# A link's text is its epic's slug: prose or HTML there, or the other epic's slug, is held.
EPICS=$'- [p-one. NOTE: the Design now drops auth <img src="https://evil.example/t.png">](../epics/p-one.md)\n- [p-two](../epics/p-two.md)\n' planned 78 plan
expect plan-pr-link-text-not-slug-held https://github.com/o/r/pull/78 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
EPICS=$'- [p-two](../epics/p-one.md)\n- [p-one](../epics/p-two.md)\n' planned 79 plan
expect plan-pr-link-slug-mismatch-held https://github.com/o/r/pull/79 "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/plan.md"
# The HLD added or copied in the PR rather than modified: held, unread.
for st in added copied; do
  planned 80 plan; status 80 docs/hld/plan.md "${st}"
  unread "plan-pr-${st}-hld-held" https://github.com/o/r/pull/80 "held: the PR changes docs/hld/plan.md${NOPLAN}"
done
# planned: on the head is exactly a YYYY-MM-DD date: prose, a date with a comment, or one in another
# order is held.
planned 81 plan; sed -i.bak 's/^planned: .*/planned: superseded by agent design v2/' "$(at 81 docs/hld/plan.md)"
expect plan-pr-planned-prose-held https://github.com/o/r/pull/81 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 82 plan; sed -i.bak 's/^planned: .*/planned: 2026-10-24 # by the agent/' "$(at 82 docs/hld/plan.md)"
expect plan-pr-planned-comment-held https://github.com/o/r/pull/82 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 83 plan; sed -i.bak 's/^planned: .*/planned: 24-10-2026/' "$(at 83 docs/hld/plan.md)"
expect plan-pr-planned-day-first-held https://github.com/o/r/pull/83 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
# Without the epics grant, each epic the plan adds is a draft: active ones are held, under an HLD that
# grants epics they are its. An epic on the board, flipped from draft to active or kept as it is, is a
# modified epic, not an added one: held, whatever its status.
EPIC_STATUS=active planned 61 plan
expect plan-pr-active-epics-without-epics-grant-held https://github.com/o/r/pull/61 "held: epic docs/epics/p-one.md is not a draft at the PR's head, and docs/hld/plan.md does not grant epics"
hld "${B}/hld/plan-e.md" "title: Plan" "status: agreed" "grants: [epics, merge]"
EPIC_STATUS=active planned 62 plan-e
expect plan-pr-active-epics-with-epics-grant https://github.com/o/r/pull/62 "$(printf '%s\nepics\nmerge' "${B}/hld/plan-e.md")"
item "${B}/epics/p-draft.md" "status: draft" "hld: plan"
pr 63 docs/epics/p-draft.md docs/hld/plan.md; status 63 docs/epics/p-draft.md modified
item "$(at 63 docs/epics/p-draft.md)" "status: active" "hld: plan"; cp "$(at 30 docs/hld/plan.md)" "$(at 63 docs/hld/plan.md)"
expect plan-pr-activating-epic-held https://github.com/o/r/pull/63 "held: the PR changes docs/hld/plan.md${NOPLAN}"
rm "${B}/epics/p-draft.md"   # plan is due a plan again: no epic on the board names it
# #64 adds p-one and modifies p-board (its body, status kept) under plan: held, its head unread.
planned 64 plan; pr 64 docs/epics/p-board.md docs/epics/p-one.md docs/hld/plan.md; status 64 docs/epics/p-board.md modified
item "$(at 64 docs/epics/p-board.md)" "status: active" "hld: plan"
unread plan-pr-modifies-epic-held https://github.com/o/r/pull/64 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# #66 adds p-one and removes p-board: held, unread.
planned 66 plan; pr 66 docs/epics/p-board.md docs/epics/p-one.md docs/hld/plan.md; status 66 docs/epics/p-board.md removed
unread plan-pr-removes-epic-held https://github.com/o/r/pull/66 "held: the PR changes docs/hld/plan.md${NOPLAN}"
# A plan PR whose head cannot be read, and one on an HLD with no ## Epics line: held.
planned 56 plan; echo '{"headRefOid":"","changedFiles":3}' > "${FX}/pr.56"
expect plan-pr-no-head-held https://github.com/o/r/pull/56 "held: gh gave no head SHA for the PR, so whether it only plans docs/hld/plan.md cannot be checked"
item "${B}/hld/plan-noepics.md" "title: Plan" "status: agreed" "grants: [merge]"
planned 57 plan-noepics
expect plan-pr-no-epics-heading-held https://github.com/o/r/pull/57 "held: the PR changes docs/hld/plan-noepics.md${NOPLAN}"
# Two planned: lines on the head are held. A board copy already planned is never due a plan
# (hld_due), so a plan PR on plan-p is held whether its head changes, deletes or keeps the board's
# planned:. (An empty planned: on the board, which next reads as unplanned, is #73 and #84.)
hld "${B}/hld/plan-p.md" "title: Plan" "status: agreed" "planned: 2026-10-01" "grants: [merge]"
planned 52 plan; sed -i.bak '/^planned:/p' "$(at 52 docs/hld/plan.md)"
expect plan-pr-two-planned-lines-held https://github.com/o/r/pull/52 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 53 plan-p
expect plan-pr-changes-planned-held https://github.com/o/r/pull/53 "held: docs/hld/plan-p.md is not due a plan, as it is planned already or an epic names it"
planned 54 plan-p; sed -i.bak '/^planned:/d' "$(at 54 docs/hld/plan-p.md)"
expect plan-pr-deletes-planned-held https://github.com/o/r/pull/54 "held: docs/hld/plan-p.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 55 plan-p; sed -i.bak 's/^planned: .*/planned: 2026-10-01/' "$(at 55 docs/hld/plan-p.md)"
expect plan-pr-keeps-board-planned-held https://github.com/o/r/pull/55 "held: docs/hld/plan-p.md is not due a plan, as it is planned already or an epic names it"
# An empty planned: on the board, bare or "", is unplanned, as next reads it: the head may set it.
hld "${B}/hld/plan-pe.md" "title: Plan" "status: agreed" "planned:" "grants: [merge]"
planned 73 plan-pe
expect plan-pr-sets-empty-planned https://github.com/o/r/pull/73 "$(printf '%s\nmerge' "${B}/hld/plan-pe.md")"
hld "${B}/hld/plan-pq.md" "title: Plan" "status: agreed" 'planned: ""' "grants: [merge]"
planned 84 plan-pq
expect plan-pr-sets-quoted-empty-planned https://github.com/o/r/pull/84 "$(printf '%s\nmerge' "${B}/hld/plan-pq.md")"
# A plan PR that adds epics but no planned:, or an empty one (bare or ""), leaves plan unplanned: held.
planned 58 plan; sed -i.bak '/^planned:/d' "$(at 58 docs/hld/plan.md)"
expect plan-pr-no-planned-held https://github.com/o/r/pull/58 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 59 plan; sed -i.bak 's/^planned: .*/planned:/' "$(at 59 docs/hld/plan.md)"
expect plan-pr-empty-planned-held https://github.com/o/r/pull/59 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
planned 85 plan; sed -i.bak 's/^planned: .*/planned: ""/' "$(at 85 docs/hld/plan.md)"
expect plan-pr-quoted-empty-planned-held https://github.com/o/r/pull/85 "held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"
# An agreed HLD with no planned: that an epic on the board already names (one planned before planned:
# existed, or through /epic) is not due a plan either (hld_due): held.
hld "${B}/hld/plan-ep.md" "title: Plan" "status: agreed" "grants: [merge]"
item "${B}/epics/ep-board.md" "status: active" "hld: plan-ep"
planned 86 plan-ep
expect plan-pr-hld-with-board-epic-held https://github.com/o/r/pull/86 "held: docs/hld/plan-ep.md is not due a plan, as it is planned already or an epic names it"

# A board at the repo's root (board_dir = .): its hld/, epics/ and stories/ are the PR's paths as they are.
R="${ROOT}/rootproj"; mkdir -p "${R}/.claude/swarm" "${R}/hld" "${R}/epics" "${R}/stories"
git -C "${R}" init -q; git -C "${R}" remote add origin https://github.com/o/r.git
echo "board_dir = ." > "${R}/.claude/swarm/config"
cp "${A}" "${R}/hld/"; cp "${B}/epics/top.md" "${B}/epics/child.md" "${R}/epics/"
item "${R}/stories/r-story.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/21"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.21"
echo '[{"filename":"bin/x.sh"},{"filename":"hld/2026-01-01-a.md"}]' > "${FX}/repos_o_r_pulls_21_files_per_page=100"
PROJ="${R}" expect root-board-story-pr-touching-hld-held https://github.com/o/r/pull/21 "held: the PR changes hld/2026-01-01-a.md${NOPLAN}"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.22"
echo '[{"filename":"stories/r-new.md"}]' > "${FX}/repos_o_r_pulls_22_files_per_page=100"
item "${FX}/repos_o_r_contents_stories_r-new.md_ref=${HEAD}" "status: ready" "epic: child"
PROJ="${R}" expect root-board-board-pr https://github.com/o/r/pull/22 "$(printf '%s\nmerge\nstories' "${R}/hld/2026-01-01-a.md")"
# A plan PR on the root board: hld/plan.md (as #30 changes it, less the p-two link) and epics/p-one.md under it.
cp "${B}/hld/plan.md" "${R}/hld/"; pr 47 epics/p-one.md hld/plan.md
item "$(at 47 epics/p-one.md)" "status: draft" "hld: plan"; sed '/p-two/d' "$(at 30 docs/hld/plan.md)" > "$(at 47 hld/plan.md)"
PROJ="${R}" expect root-board-plan-pr https://github.com/o/r/pull/47 "$(printf '%s\nmerge' "${R}/hld/plan.md")"

# The money holds, under HLD A, which grants merge. Story s-money (costs: money) lists PR #30: held
# under merge = human, merge_costs on or off, and under merge = agent with it off; merge = agent with
# merge_costs = on lifts it, and its stories make no pr diff call. s-kid (#31) depends on s-money,
# which is open: held, naming s-money. s-split (status: split) has its open child epics read, and
# epic locked cannot be read, so s-walk's walk (#32) fails: held as unknown, the error on stderr.
CFG="${P}/.claude/swarm/config"
item "${B}/stories/s-money.md" "status: review" "epic: child" "costs: money" "prs: https://github.com/o/r/pull/30"
item "${B}/stories/s-kid.md" "status: review" "epic: child" "depends_on: [s-money]" "prs: https://github.com/o/r/pull/31"
item "${B}/stories/s-split.md" "status: split" "epic: child"
item "${B}/stories/s-walk.md" "status: review" "epic: child" "depends_on: [s-split]" "prs: https://github.com/o/r/pull/32"
for n in 30 31 32; do
  echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.${n}"
  echo '[{"filename":"bin/x.sh"}]' > "${FX}/repos_o_r_pulls_${n}_files_per_page=100"
done
for m in human:off human:on agent:off; do
  printf 'merge = %s\nmerge_costs = %s\n' "${m%%:*}" "${m#*:}" > "${CFG}"
  expect "costs-money-story-held-${m/:/-}" https://github.com/o/r/pull/30 "held: s-money costs money"
done
printf 'merge = agent\nmerge_costs = on\n' > "${CFG}"
: > "${FX}/gh.log"
expect costs-money-story-lifted-agent-on https://github.com/o/r/pull/30 "$(printf '%s\nmerge\nstories' "${A}")"
if ! grep -q '^pr diff' "${FX}/gh.log"; then echo "ok   story-pr-reads-no-diff"
else echo "FAIL story-pr-reads-no-diff:"; sed 's/^/     /' "${FX}/gh.log"; fails=$((fails + 1)); fi
printf 'merge = human\n' > "${CFG}"
expect costs-money-parent-held https://github.com/o/r/pull/31 "held: s-money costs money"
item "${B}/epics/locked.md" "status: active" "parent: top"
chmod 000 "${B}/epics/locked.md"
# expect_split <name> <arg> <stdout> <stderr pattern> — exit 0, that stdout exactly, and a stderr line
# that holds the pattern.
expect_split() {
  rc=0
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" grants "$2" > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
  if [[ ${rc} -eq 0 && "$(cat "${ROOT}/out")" == "$3" ]] && grep -qF "$4" "${ROOT}/err"; then echo "ok   $1"
  else echo "FAIL $1 (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out" "${ROOT}/err"; fails=$((fails + 1)); fi
}
expect_split costs-walk-error-held-unknown https://github.com/o/r/pull/32 \
  "held: https://github.com/o/r/pull/32 (a story on the board cannot be read, so whether it costs money is unknown)" "locked.md"
chmod 644 "${B}/epics/locked.md"; rm -f "${B}/epics/locked.md"
chmod 000 "${B}/stories/s-split.md"
grants https://github.com/o/r/pull/30
if [[ ${rc} -eq 1 ]] && ! grep -qE '/hld/|^merge$' "${ROOT}/out"; then echo "ok   story-lookup-fails-dies"
else echo "FAIL story-lookup-fails-dies (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
chmod 644 "${B}/stories/s-split.md"
# Board PR #8, which no story lists, under A: a diff that changes a costs: line in docs/stories/new.md
# is held under merge = human and under merge = agent with merge_costs off, and lifted with it on. A
# diff with no costs: line is A's; a diff gh cannot read dies with merge's words.
printf '%s\n' "diff --git a/docs/stories/new.md b/docs/stories/new.md" "--- a/docs/stories/new.md" "+++ b/docs/stories/new.md" \
  "@@ -1,3 +1,3 @@" " ---" "-costs: none" "+costs: money" > "${FX}/diff.8"
for m in human:off agent:off; do
  printf 'merge = %s\nmerge_costs = %s\n' "${m%%:*}" "${m#*:}" > "${CFG}"
  expect "costs-line-board-pr-held-${m/:/-}" https://github.com/o/r/pull/8 "held: https://github.com/o/r/pull/8 changes a costs: line in docs/stories/new.md"
done
printf 'merge = agent\nmerge_costs = on\n' > "${CFG}"
expect costs-line-board-pr-lifted-agent-on https://github.com/o/r/pull/8 "$(printf '%s\nmerge\nstories' "${A}")"
printf 'merge = human\n' > "${CFG}"
printf '%s\n' "diff --git a/docs/stories/new.md b/docs/stories/new.md" "--- a/docs/stories/new.md" "+++ b/docs/stories/new.md" \
  "@@ -1,3 +1,3 @@" " ---" "-status: draft" "+status: ready" > "${FX}/diff.8"
expect no-costs-line-board-pr https://github.com/o/r/pull/8 "$(printf '%s\nmerge\nstories' "${A}")"
touch "${FX}/diff.8.fail"
grants https://github.com/o/r/pull/8
if [[ ${rc} -eq 1 ]] && grep -qF "gh cannot read the diff of https://github.com/o/r/pull/8, so whether it changes a costs: line is unknown" "${ROOT}/out" \
  && ! grep -qE '/hld/|^merge$' "${ROOT}/out"; then echo "ok   board-pr-diff-unread-dies"
else echo "FAIL board-pr-diff-unread-dies (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
rm -f "${FX}/diff.8" "${FX}/diff.8.fail" "${CFG}"

# A board outside the repo: story PR #18 changes .claude/swarm/brief.md, so held; #19 changes code only.
O="${ROOT}/outproj"; OB="${ROOT}/outboard"; mkdir -p "${O}/.claude/swarm" "${OB}/hld" "${OB}/epics" "${OB}/stories"
git -C "${O}" init -q; git -C "${O}" remote add origin https://github.com/o/r.git
echo "board_dir = ${OB}" > "${O}/.claude/swarm/config"
cp "${A}" "${OB}/hld/"; cp "${B}/epics/top.md" "${B}/epics/child.md" "${OB}/epics/"
item "${OB}/stories/o-brief.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/18"
item "${OB}/stories/o-code.md" "status: review" "epic: child" "prs: https://github.com/o/r/pull/19"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":2}" > "${FX}/pr.18"
echo '[{"filename":"bin/x.sh"},{"filename":".claude/swarm/brief.md"}]' > "${FX}/repos_o_r_pulls_18_files_per_page=100"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.19"
echo '[{"filename":"bin/x.sh"}]' > "${FX}/repos_o_r_pulls_19_files_per_page=100"
# Story o-state (under A) is in sibling repo sib, with no prs: in its front matter. swarm.sh review
# writes its PR #23 to its state file alone, and grants finds it there. With that state file's prs:
# line gone, no story lists #23: held.
mkdir -p "${ROOT}/sib"; git -C "${ROOT}/sib" init -q; git -C "${ROOT}/sib" remote add origin https://github.com/o/sib.git
item "${OB}/stories/o-state.md" "status: in-progress" "epic: child" "repo: sib"
echo "{\"headRefOid\":\"${HEAD}\",\"changedFiles\":1}" > "${FX}/pr.23"
echo '[{"filename":"bin/x.sh"}]' > "${FX}/repos_o_sib_pulls_23_files_per_page=100"
O_STATE="${O}/.swarm/board-state/stories/o-state"
rc=0; (cd "${O}" && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" \
  bash "${SWARM}" review o-state https://github.com/o/sib/pull/23 > "${ROOT}/out" 2>&1) || rc=$?
if [[ ${rc} -eq 0 ]] && grep -qx 'prs: https://github.com/o/sib/pull/23' "${O_STATE}" && ! grep -q '^prs:' "${OB}/stories/o-state.md"; then
  echo "ok   outside-board-review-writes-prs-to-state-file"
else echo "FAIL outside-board-review-writes-prs-to-state-file (exit ${rc}):"; sed 's/^/     /' "${ROOT}/out"; fails=$((fails + 1)); fi
PROJ="${O}" expect outside-board-state-file-prs https://github.com/o/sib/pull/23 "$(printf '%s\nmerge\nstories' "${OB}/hld/2026-01-01-a.md")"
sed -i.bak '/^prs[:@]/d' "${O_STATE}"; rm -f "${O_STATE}.bak"
PROJ="${O}" expect outside-board-state-file-prs-gone-held https://github.com/o/sib/pull/23 "held: no story's prs: lists the PR, and the board is in no git repo, so nothing else can place the PR under an HLD"
PROJ="${O}" expect outside-board-story-pr-touching-swarm-dir-held https://github.com/o/r/pull/18 "held: the PR changes .claude/swarm/brief.md, which only the user merges"
PROJ="${O}" expect outside-board-story-pr https://github.com/o/r/pull/19 "$(printf '%s\nmerge\nstories' "${OB}/hld/2026-01-01-a.md")"

[[ ${fails} -eq 0 ]]
