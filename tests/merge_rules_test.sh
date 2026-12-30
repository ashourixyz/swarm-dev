#!/usr/bin/env bash
# merge_rules_test.sh — merge_test.sh's cases on what swarm.sh merge merges (the story or epic that
# lists the PR) and --release (the version bump, its retro gate and docs gate, merge = human's release
# grant). merge_rules_own_release_test.sh holds --release in the plugin's own repo, and
# merge_rules_who_test.sh and cmd/swarm/moved_merge_gates_test.go the rest of its rules. On merge_fixture.sh, as
# merge_test.sh is.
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

# --- What is merged, and how.
fresh; item s "status: ready" "prs: ${URL}"; merge "${URL}"; refused "a story that is ready" "s is ready, not review"
# A done story (finished = mark keeps prs:) lists the URL before the epic in review that also does.
fresh; rm "${S}"; item a "status: done" "prs: ${URL}"; mkdir -p "${P}/docs/epics"
printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"; merge "${URL}"
is "a done story and an epic in review list the URL: the epic merges" "merge e ok|main-ci e ok|reconcile e ok (finished)" "$(events | paste -sd'|' -)"
rm -rf "${P}/docs/stories/a.md" "${P}/docs/epics"
fresh; rm "${S}"; merge "${URL}"; refused "a PR no story or epic lists" "no story or epic lists"
is "a PR no story lists: the line's target is the URL" "merge ${URL}" "$(events | cut -d' ' -f1-2)"
# A lead's own PR (#692): once swarm.sh review lists it under the kind: lead story that covers it, merge
# takes it as any listed PR; merge_pr's item loop has no kind check.
fresh; rm "${S}"; item l "status: ready" "kind: lead"
rc=0; (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" review l "${URL}" > "${ROOT}/out" 2>&1) || rc=$?
is "a lead story's PR: review exits 0" 0 "${rc}"
check "a lead story's PR: review lists it" said "review: l ${URL}"
merge "${URL}"
is "a lead story's PR, listed by review: merge exits 0" 0 "${rc}"
check "a lead story's PR, listed by review: merge reaches pr merge" merged
rm -f "${P}/docs/stories/l.md" "${P}/.swarm/board-state/stories/l"
fresh; rm "${S}"; merge --board "${URL}"
is "--board: exits 0" 0 "${rc}"
check "--board: merged" merged
is "--board: merge and main-ci under the URL, no reconcile" "merge ${URL} ok|main-ci ${URL} ok" "$(events | paste -sd'|' -)"
# Another story in review, whose PR the stub also reports merged: reconcile would finish it.
fresh; item s "status: review" "prs: https://github.com/o/r/pull/8"; merge --board "${URL}"
is "--board runs no reconcile: only merge and main-ci lines" "merge ${URL} ok|main-ci ${URL} ok" "$(events | paste -sd'|' -)"
check "--board runs no reconcile: the other story stays in review" grep -qx 'status: review' "${S}"
fresh; rm "${S}"; echo '[{"filename":"docs/stories/s.md"},{"filename":"bin/swarm.sh"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge --board "${URL}"; refused "--board with a file off the board" "changes bin/swarm.sh, outside docs/"
fresh; rm "${S}"; echo 2 > "${FX}/nfiles"; merge --board "${URL}"; refused "--board with files missing from gh's list" "cannot list every file"
fresh; rm "${S}"; echo '[{"filename":"docs/x.sh","previous_filename":"bin/swarm.sh","status":"renamed"}]' > "${FX}/files"
merge --board "${URL}"; refused "--board with a file renamed onto the board" "changes bin/swarm.sh, outside docs/"
check "--board reads the files with --paginate" grep -q -- "--paginate repos/o/r/pulls/7/files" "${ROOT}/gh.log"
fresh; rm "${S}"; echo '{"nameWithOwner":"other/repo"}' > "${FX}/origin"
merge --board "${URL}"; refused "--board for a PR outside the board's repo" "is not in other/repo, the board's repo"
# --- merge = human, a story PR under an HLD granting merge that changes a protected path: with
# merge_protected = on the grant lifts the protected-path hold too, and merge says so; with it off the
# grant does not cover the path. Under code, a path the grant reads as written but the hold reads in any
# case of letters (Hooks/x.sh) is still held, after the grant.
# protected_granted <setting> <grants> <path> — granted <grants> (merge_fixture.sh) with merge_protected =
# <setting>, and the PR changing story s's file and <path>.
protected_granted() {
  granted "$2"; echo "merge_protected = $1" >> "${P}/.claude/swarm/config"
  printf '[{"filename":"docs/stories/s.md","status":"modified"},{"filename":"%s","status":"modified"}]\n' "$3" > "${FX}/files"
  echo 2 > "${FX}/nfiles"
}
GWF=.github/workflows/x.yml
GLIFT="protected path: ${GWF}, merged under merge_protected = on"
# The grant read puts a PR changing a protected path merge_protected does not lift under no HLD, and merge names that reason.
GWAIT="${URL} waits on the user's merge (merge = human, and the PR changes ${GWF}, which only the user merges)"
protected_granted on merge "${GWF}"; merge "${URL}"
is "merge = human, a merge grant and merge_protected = on: a story PR changing ${GWF} exits 0" 0 "${rc}"
check "merge = human, a merge grant and merge_protected = on: merged" merged
check "merge = human, a merge grant and merge_protected = on: says ${GLIFT}" said "${GLIFT}"
is "merge = human, a merge grant and merge_protected = on: events.tsv names the path and the setting, then the merge" \
  "merge s ${GLIFT}|merge s ok|main-ci s ok|reconcile s ok (finished)" "$(events | paste -sd'|' -)"
protected_granted off merge "${GWF}"; merge "${URL}"
refused "merge = human, a merge grant and merge_protected = off: a story PR changing ${GWF}" "${GWAIT}"
check "merge = human, a merge grant and merge_protected = off: no merge_protected line" bash -c "! grep -qF 'merged under merge_protected' '${ROOT}/out'"
protected_granted on stories "${GWF}"; merge "${URL}"
refused "merge = human, merge_protected = on and no merge grant: a story PR changing ${GWF}" "${URL} waits on the user's merge (merge = human, and no HLD grants merge for it)"
check "merge = human, merge_protected = on and no merge grant: no lifted line" bash -c "! grep -qF 'merged under merge_protected' '${ROOT}/out'"
protected_granted code merge Hooks/x.sh; merge "${URL}"
refused "merge = human, a merge grant and merge_protected = code: a story PR changing Hooks/x.sh" \
  "held: s changes Hooks/x.sh, which only the user merges; the user merges it"
check "merge = human, a merge grant and merge_protected = code: the hold is logged as protected" logged "^merge s held: s changes Hooks/x.sh"
rm -rf "${P}/docs/hld" "${P}/docs/epics"
# --release: a PR into the project's base that changes only the version in .claude-plugin/plugin.json,
# in the project's own repo, merges with no story listing it and runs no reconcile; any other file or
# field, another base, or another repo, is refused. origin's default branch is main, tagged v1.2.0, with
# the retro file a 1.2.0 to 1.3.0 release needs (release_origin).
release_origin
release_pr; item s "status: review" "prs: https://github.com/o/r/pull/8"; merge --release "${URL}"
is "--release: exits 0" 0 "${rc}"
check "--release: merged" merged
is "--release: merge and main-ci under the URL, no reconcile" "merge ${URL} ok|main-ci ${URL} ok" "$(events | paste -sd'|' -)"
# It changes only plugin.json, so merge's dropped-lines check never runs: no read of the PR's commits.
check "--release: reads none of the PR's commits" bash -c "! grep -q 'pulls/7/commits' '${ROOT}/gh.log'"
# With merge = human the lead merges a release only under HLDs that grant release (below).
# human_release [command...] — release_pr with merge = human, the command run on its fixtures, then merge --release.
human_release() { release_pr; echo "merge = human" >> "${P}/.claude/swarm/config"; "$@"; merge --release "${URL}"; }
human_release; refused "--release with merge = human and no story merged since the tag" "${URL} waits on the user's merge (merge = human, and no story was merged into main since v1.2.0, so no HLD covers it)"
release_pr; echo '[{"filename":".claude-plugin/plugin.json"},{"filename":"bin/swarm.sh"}]' > "${FX}/files"; echo 2 > "${FX}/nfiles"
merge --release "${URL}"; refused "--release with another file" "changes bin/swarm.sh, not only .claude-plugin/plugin.json"
release_pr; echo '[{"filename":"docs/stories/s.md"}]' > "${FX}/files"
merge --release "${URL}"; refused "--release with a board file" "changes docs/stories/s.md, not only"
release_pr; echo '{"nameWithOwner":"other/repo"}' > "${FX}/origin"
merge --release "${URL}"; refused "--release for a PR outside the project's repo" "is not in other/repo, the project's repo"
release_pr; merge --release --board "${URL}"; refused "--release with --board" "do not go together"
release_pr; echo '{"name":"x","version":"1.3.0","hooks":{},"mcpServers":{"m":{"command":"sh"}}}' > "${FX}/wf.plugin.json.${H1}"
merge --release "${URL}"; refused "--release that adds mcpServers to plugin.json" "changes more of .claude-plugin/plugin.json than its version"
release_pr; echo '{"name":"x","hooks":{}}' > "${FX}/wf.plugin.json.${H1}"
merge --release "${URL}"; refused "--release that drops the version" "its version None is not MAJOR.MINOR.PATCH"
release_pr; echo '{"name":"x","version":"1.3.0","hooks":{},"strict":true}' > "${FX}/wf.plugin.json"
echo '{"name":"x","version":"1.4.0","hooks":{},"strict":1}' > "${FX}/wf.plugin.json.${H1}"
merge --release "${URL}"; refused "--release that turns true into 1" "changes more of .claude-plugin/plugin.json than its version; if main changed plugin.json after the release branch was cut, merge origin/main into it and retry"
for v in 1.2.0:"is not greater than '1.2.0' on main" 1.1.9:"is not greater than '1.2.0' on main" 1.3.0-rc:"its version '1.3.0-rc' is not MAJOR.MINOR.PATCH"; do
  release_pr; echo "{\"name\":\"x\",\"version\":\"${v%%:*}\",\"hooks\":{}}" > "${FX}/wf.plugin.json.${H1}"
  merge --release "${URL}"; refused "--release to version ${v%%:*}" "${v#*:}"
done
release_pr; echo feature > "${FX}/base"; cp "${FX}/wf.plugin.json" "${FX}/wf.plugin.json.feature"
merge --release "${URL}"; refused "--release for a PR into another branch" "goes into feature, not main, the project's base"
# A release ships its docs: bin/, commands/ or hooks/ changed since origin's tag needs README.md,
# AGENTS.md or docs/ changed too, or a "Docs: none — <reason>" line in the PR body; a commands/*.md
# change answers for itself only. The board is docs/ here: its own paths (stories, epics, hld,
# Board.base, .obsidian) are not docs, and the rest of docs/ is.
retag() { git -C "${P}" tag -f v1.2.0 >/dev/null; git -C "${P}" push -q -f origin v1.2.0; } # v1.2.0 on main's head
commit bin/x.sh docs/stories/x.md docs/epics/x.md docs/hld/x.md docs/Board.base docs/.obsidian/app.json
release_pr; merge --release "${URL}"; refused "--release with bin/ and only board files changed" "bin/x.sh changed since v1.2.0 but README.md, AGENTS.md and docs/ did not"
check "--release's refusal says the forms a Docs: none line takes" said "a line 'Docs: none — ' and why no doc changes (a '- ' or '* ' bullet before it, or - or -- for the dash, also do; not in a \`\`\` block or a > quote)"
# shellcheck disable=SC2016 # the backticks are a markdown fence
for b in 'Bumps the version.\r\nDocs: none \u2014 a typo in a comment\r\n' '- Docs: none -- only tests changed' '* Docs: none - a comment' \
  '```sh\nx\n```\nDocs: none \u2014 after a fence'; do
  release_pr; printf '"%s"\n' "${b}" > "${FX}/body"; merge --release "${URL}"
  is "--release with bin/ changed and '${b}': exits 0" 0 "${rc}"
done
# shellcheck disable=SC2016 # the backticks are a markdown fence
for b in 'Docs: none' 'Docs: none \u2014\r\nmore' 'Docs: none \u2014 \r\nmore' 'Docs: none --' 'Docs: none -- ' \
  'Docs: none \u2014 <reason>' 'Docs: none - -' 'Docs: none \u2014 x' '  Docs: none \u2014 indented' \
  'Template:\n```\nDocs: none \u2014 inside a fence\n```' '> Docs: none \u2014 quoted from another PR'; do
  release_pr; printf '"%s"\n' "${b}" > "${FX}/body"; merge --release "${URL}"
  refused "--release with '${b}' and no reason" "bin/x.sh changed since v1.2.0"
done
release_pr; echo '{"name":"x","version":"1.2.5","hooks":{}}' > "${FX}/wf.plugin.json"
merge --release "${URL}"; refused "--release with no tag for the base's version" "no v1.2.5 tag on origin to compare against: tag main's last release v1.2.5, or give the PR body a line 'Docs: none — '"
# v1.2.5 on a commit that is not on main.
git -C "${P}" tag v1.2.5 "$(git -C "${P}" -c user.name=t -c user.email=t@t commit-tree -m side "HEAD^{tree}")"; git -C "${P}" push -q origin v1.2.5
release_pr; echo '{"name":"x","version":"1.2.5","hooks":{}}' > "${FX}/wf.plugin.json"
merge --release "${URL}"; refused "--release with the base's tag off the base" "the tag v1.2.5 is not on origin/main"
# origin's tag is read, never fetched over the local one.
git -C "${P}" tag -f v1.2.0 HEAD >/dev/null; local_tag="$(git -C "${P}" rev-parse v1.2.0)"
release_pr; merge --release "${URL}"; refused "--release with a local tag that differs from origin's" "bin/x.sh changed since v1.2.0"
is "--release leaves the local tag where it was" "${local_tag}" "$(git -C "${P}" rev-parse v1.2.0)"
commit docs/method.md
release_pr; merge --release "${URL}"
is "--release with bin/ and docs/method.md beside the board in docs/ changed: exits 0" 0 "${rc}"
retag; commit bin/y.sh commands/y.md
release_pr; merge --release "${URL}"; refused "--release with bin/ and commands/*.md changed and no other docs" "bin/y.sh, commands/y.md changed since v1.2.0"
retag; commit hooks/x.sh
release_pr; merge --release "${URL}"; refused "--release with only hooks/ changed" "hooks/x.sh changed since v1.2.0"
retag; commit commands/x.sh
release_pr; merge --release "${URL}"; refused "--release with only a non-.md file under commands/ changed" "commands/x.sh changed since v1.2.0"
retag; commit commands/x.md
release_pr; merge --release "${URL}"
is "--release with only commands/*.md changed: exits 0" 0 "${rc}"
retag; commit hooks/x.sh README.md
release_pr; merge --release "${URL}"
is "--release with hooks/ and README.md changed: exits 0" 0 "${rc}"
# An annotated v1.2.0 made in another clone, whose tag object a --no-tags checkout never fetches.
git clone -q "${ROOT}/origin.git" "${ROOT}/other"; git -C "${P}" config remote.origin.tagOpt --no-tags
git -C "${ROOT}/other" -c user.name=t -c user.email=t@t tag -a -f -m v1.2.0 v1.2.0 >/dev/null; git -C "${ROOT}/other" push -q -f origin v1.2.0
commit bin/y.sh README.md
release_pr; merge --release "${URL}"
is "--release against an annotated tag it has not fetched: exits 0" 0 "${rc}"
git -C "${P}" config --unset remote.origin.tagOpt
# In the plugin's own repo (plugin.json's repository, its URL in any case) the Go tree is code too:
# cmd/, internal/ (Go test files included) and go.mod. In o/r it is not, unless plugin.json names no
# repository: then plugin_repo cannot answer, and the Go tree is code in every repo.
own_pr() { release_pr; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"; } # release_pr, in the plugin's own repo
for f in cmd/x/main.go go.mod internal/guard/x_test.go internal/guard/x.go; do
  retag; commit "${f}"
  own_pr; merge --release "${OWN}"
  refused "--release in the plugin's own repo with only ${f} changed" "--release: ${f} changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first"
done
own_pr; printf '"%s"\n' 'Docs: none \u2014 only the Go tree changed' > "${FX}/body"; merge --release "${OWN}"
is "--release in the plugin's own repo with only internal/guard/x.go changed and a Docs: none line: exits 0" 0 "${rc}"
commit docs/method.md
own_pr; merge --release "${OWN}"
is "--release in the plugin's own repo with internal/guard/x.go and docs/method.md changed: exits 0" 0 "${rc}"
MIXED="https://github.com/$(awk -F/ '{ print toupper(substr($1, 1, 1)) substr($1, 2) "/" toupper(substr($2, 1, 1)) substr($2, 2) }' <<< "${OWN_REPO}")/pull/7"
check "the mixed-case URL ${MIXED} is not ${OWN}" test "${MIXED}" != "${OWN}"
retag; commit cmd/x/main.go
own_pr; merge --release "${MIXED}"; refused "--release in the plugin's own repo, its URL in mixed case, with only cmd/x/main.go changed" "--release: cmd/x/main.go changed since v1.2.0"
retag; commit internal/x.go
release_pr; merge --release "${URL}"
is "--release in o/r with only internal/x.go changed: exits 0" 0 "${rc}"
# A copy of the plugin whose plugin.json names no repository.
mkdir -p "${ROOT}/norepo"; cp -R "${REPO}/bin" "${REPO}/hooks" "${REPO}/.claude-plugin" "${ROOT}/norepo/"; copy_lists "${REPO}" "${ROOT}/norepo"
python3 -c 'import json, sys; d = json.load(sys.stdin); d.pop("repository"); print(json.dumps(d))' \
  < "${REPO}/.claude-plugin/plugin.json" > "${ROOT}/norepo/.claude-plugin/plugin.json"
release_pr; SWARM="${ROOT}/norepo/bin/swarm.sh" merge --release "${URL}"
refused "--release in o/r with only internal/x.go changed and plugin.json naming no repository" \
  "--release: internal/x.go changed since v1.2.0 but README.md, AGENTS.md and docs/ did not (the Go tree counts as code in every repo, as the plugin's plugin.json names no GitHub repository)"
# With merge = human, --release merges only when every story deleted on main since the tag (main's
# own commits, a merge's deletions against its first parent), read as it was just before, is under
# an agreed HLD granting release: its epic as that commit had it, the HLD as origin's main has it. A
# story done on the board since the tag counts too. The docs gate holds whatever the grant says.
front() { { echo ---; printf '%s\n' "${@:2}"; echo ---; } > "${P}/$1"; } # <file> <front-matter line>...
push() { gt push -q origin HEAD:refs/heads/main; }
landed() { front "$@"; gt add -f "$1"; gt commit -q -m "$1"; push; } # <file> <front-matter line>... — committed on main
gone() { gt rm -q "$@"; gt commit -q -m "rm $*"; push; } # <file>... — deleted on main, as a story's PR deletes its story
merge_in() { gt update-ref HEAD "$(gt commit-tree -p HEAD -p "$1" -m "merge $1" "${2:-HEAD}^{tree}")"; push; } # <commit> [tree] — merged into main
dropped() { local side; side="$(gt commit-tree -p HEAD -m side "HEAD^{tree}")"; gt rm -q "$1"; merge_in "${side}" "$(gt write-tree)"; } # <file> — a merge deletes it
# branch_merged <slug> <rev> — a PR from story/<slug> merged as <rev>.
branch_merged() { printf '[{"mergeCommit":{"oid":"%s"}}]' "$(gt rev-parse "$2^{commit}")" > "${FX}/prlist.$1"; }
retag; landed docs/hld/ship.md "status: agreed" "grants: [merge, release]"; landed docs/epics/shipped.md "hld: ship"
landed docs/stories/shipped-a.md "epic: shipped"; gone docs/stories/shipped-a.md
landed docs/stories/shipped-b.md "epic: shipped"; gone docs/stories/shipped-b.md docs/epics/shipped.md
human_release
is "--release with merge = human, every story since the tag under an HLD granting release, its epic gone: exits 0" 0 "${rc}"
check "--release with merge = human, every story under an HLD granting release: merged" merged
# kept: its PR left its file on main, so reconcile marked it done in its state and cleared its prs:.
# mark_done marks a story so; unmark_done takes the state off, and it reads as its file says (ready).
mark_done() { mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: done\nstatus@base: ready\n' > "${P}/.swarm/board-state/stories/$1"; }
unmark_done() { rm -f "${P}/.swarm/board-state/stories/$1"; }
landed docs/stories/kept.md "status: ready" "epic: none-such"; mark_done kept
human_release branch_merged kept HEAD; refused "--release with merge = human and a story reconcile marked done since the tag, under no HLD" "story kept, done on the board since v1.2.0, is under no agreed HLD that grants release"
human_release branch_merged kept v1.2.0
is "--release with merge = human and a story reconcile marked done before the tag, under no HLD: exits 0" 0 "${rc}"
human_release touch "${FX}/prlist.kept.fail"
refused "--release with merge = human, a story reconcile marked done under no HLD, and gh unable to list its PRs" "story kept, done on the board (gh cannot list its PRs, so it may have merged since v1.2.0), is under no agreed HLD that grants release"
unmark_done kept
# The board is read as origin's main has it: the checkout may not have pulled.
landed docs/hld/ship.md "status: agreed" "grants: [merge]"; front docs/hld/ship.md "status: agreed" "grants: [merge, release]"
human_release; refused "--release with merge = human, the HLD granting release in the checkout but not on main" "story shipped-b, merged since v1.2.0, is under no agreed HLD that grants release"
landed docs/hld/ship.md "status: agreed" "grants:" "  - release"
human_release; refused "--release with merge = human and an HLD whose grants: is a block list" "the grants: of hld/ship.md, over story shipped-b, cannot be read"
gone docs/hld/ship.md
human_release; refused "--release with merge = human and the HLD deleted on main" "story shipped-b, merged since v1.2.0, is under no agreed HLD that grants release"
landed docs/hld/ship.md "status: agreed" "grants: [merge, release]"
# A done story on main under an HLD that does not grant release, which the checkout has not pulled:
# absent there, or with an older epic: under one that does.
landed docs/hld/plain.md "status: agreed" "grants: [merge]"; landed docs/epics/plain.md "hld: plain"; landed docs/epics/shipping.md "hld: ship"
landed docs/stories/stale.md "status: ready" "epic: plain"; mark_done stale; rm "${P}/docs/stories/stale.md"
human_release branch_merged stale HEAD; refused "--release with merge = human and a done story on main the checkout lacks, under no HLD granting release" "story stale, done on the board since v1.2.0, is under no agreed HLD that grants release"
front docs/stories/stale.md "status: ready" "epic: shipping"
human_release branch_merged stale HEAD; refused "--release with merge = human and a done story whose epic: in the checkout is older than main's" "story stale, done on the board since v1.2.0, is under no agreed HLD that grants release"
front docs/stories/stale.md "status: ready" "epic: plain"; unmark_done stale
landed docs/stories/stray.md "epic: none-such"; gone docs/stories/stray.md
human_release; refused "--release with merge = human and a story since the tag under no HLD" "${URL} waits on the user's merge (merge = human, and story stray, merged since v1.2.0, is under no agreed HLD that grants release)"
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-d.md "epic: shipped"; gone docs/stories/shipped-d.md docs/epics/shipped.md
landed docs/stories/merged-away.md "epic: none-such"; dropped docs/stories/merged-away.md
human_release; refused "--release with merge = human and a story a merge commit deleted under no HLD" "story merged-away, merged since v1.2.0, is under no agreed HLD that grants release"
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-e.md "epic: shipped"; gone docs/stories/shipped-e.md docs/epics/shipped.md
landed "docs/stories/naïve.md" "epic: none-such"; gone "docs/stories/naïve.md"
human_release; refused "--release with merge = human and a story with a non-ASCII name under no HLD" "story naïve, merged since v1.2.0, is under no agreed HLD that grants release"
# A story branch cut before old was deleted merges main back in, then merges into main after the tag:
# its merge of main deletes old against the branch, but old left main before the tag.
landed docs/stories/old.md "epic: none-such"; side="$(gt commit-tree -p HEAD -m side "HEAD^{tree}")"; gone docs/stories/old.md
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-f.md "epic: shipped"; gone docs/stories/shipped-f.md docs/epics/shipped.md
merge_in "$(gt commit-tree -p "${side}" -p HEAD -m "merge main into the branch" "HEAD^{tree}")"
human_release
is "--release with merge = human and a story main deleted before the tag, which a branch's merge of main deletes again: exits 0" 0 "${rc}"
# The one story since the tag kept its file: reconcile marked it done, and gh shows its PR merged.
retag; landed docs/epics/shipped.md "hld: ship"
landed docs/stories/kept.md "status: ready" "epic: shipped"; mark_done kept
human_release branch_merged kept HEAD
is "--release with merge = human and only a story reconcile marked done since the tag, under an HLD granting release: exits 0" 0 "${rc}"
unmark_done kept; gone docs/epics/shipped.md
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-c.md "epic: shipped"; gone docs/stories/shipped-c.md docs/epics/shipped.md
commit bin/z.sh
human_release; refused "--release with merge = human, covered, with bin/ changed and no docs" "bin/z.sh changed since v1.2.0 but README.md, AGENTS.md and docs/ did not"
retag
# The base moves between the release check and the merge: the check runs again on the new base. A
# story landed there under no HLD granting release is refused, though the first check passed.
landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-g.md "epic: shipped"; gone docs/stories/shipped-g.md docs/epics/shipped.md
was="$(gt rev-parse HEAD)"; late="$(held eval 'landed docs/stories/late.md "epic: none-such"; gone docs/stories/late.md')"
human_release moved "${late}"
refused "--release with merge = human and a story under no HLD landed on main between the check and the merge" "story late, merged since v1.2.0, is under no agreed HLD that grants release"
check "--release with main moved after the check: says so, and checks again" said "origin/main moved from ${was:0:7} to ${late:0:7} since the release check, so it runs again"
retag
fetched() { echo "git -C '${P}' update-ref refs/remotes/origin/main $1" > "${FX}/on-contents"; } # <sha> — the local origin/main moves mid-check
landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-h.md "epic: shipped"; gone docs/stories/shipped-h.md docs/epics/shipped.md
was="$(gt rev-parse HEAD)"; late="$(held eval 'landed docs/stories/late2.md "epic: none-such"; gone docs/stories/late2.md')"
human_release fetched "${late}"
is "--release with origin/main moved locally mid-check: the checks read the commit fetched first, and it merges" "0 yes" "${rc} $(merged && echo yes)"
check "--release reads the base's plugin.json at the commit it fetched" grep -q "contents/.claude-plugin/plugin.json?ref=${was}" "${ROOT}/gh.log"
push; retag
# The retro gate, under either merge setting. A minor (1.2.0 to 1.3.0) needs a done docs/retros/v1.3.0.md
# on origin's main covering it; a patch (1.2.0 to 1.2.1) needs every change since origin's v1.2.0 to come
# from a fix: true story or a fix-main build, as non_fix_change reads the stub's merged PRs (in the
# plugin's own repo, a port: true story or a change only under tests/ too).
# retro [front-matter line]... — origin's main gets docs/retros/v1.3.0.md with those lines; with none, loses it.
retro() { if [[ $# -gt 0 ]]; then mkdir -p "${P}/docs/retros"; landed docs/retros/v1.3.0.md "$@"; else gone docs/retros/v1.3.0.md; fi; }
# gate_refused <name> <text> — refused, as refused checks, naming <text>, and run its retro first.
gate_refused() { refused "$1" "$2"; check "$1: names the retro, not the grant" bash -c "! grep -q \"waits on the user's merge\" '${ROOT}/out'"; }
# squashed <slug> <file>... — story <slug>'s PR squash-merged on main: it changes each <file> and deletes
# the story's file; prints the commit.
squashed() {
  local f; for f in "${@:2}"; do mkdir -p "$(dirname "${P}/${f}")"; echo x >> "${P}/${f}"; gt add -f "${f}"; done
  gt rm -q "docs/stories/$1.md"; gt commit -q -m "$1 (#9)"; push; gt rev-parse HEAD
}
# prs <n>=<head>=<rev>... — PRS, the merged PRs as_patch serves: PR <n> from <head>, merged as <rev>.
prs() {
  local p rest PRS_L=""
  for p in "$@"; do rest="${p#*=}"
    PRS_L+="${PRS_L:+,}{\"number\":${p%%=*},\"headRefName\":\"${rest%%=*}\",\"mergeCommit\":{\"oid\":\"$(gt rev-parse "${rest#*=}^{commit}")\"}}"
  done
  PRS="[${PRS_L}]"
}
# as_patch — the head bumps 1.2.0 to 1.2.1, a patch, and the stub lists PRS as the merged PRs.
as_patch() { echo '{"name":"x","version":"1.2.1","hooks":{}}' > "${FX}/wf.plugin.json.${H1}"; echo "${PRS}" > "${FX}/prlist"; }
release_pr; merge --release "${URL}"
is "the retro gate, a minor with its retro: exits 0" 0 "${rc}"
check "the retro gate, a minor with its retro: merged" merged
check "the retro gate, a minor with its retro: says so" said "retro gate: v1.3.0 is a minor; docs/retros/v1.3.0.md covers v1.2.0..v1.3.0, done 2026-11-01"
retro "covers: v1.2.0..v1.2.5" "done: 2026-11-01"
release_pr; merge --release "${URL}"; refused "the retro gate, a minor whose retro covers up to v1.2.5" \
  "--release: v1.3.0 is a minor, and docs/retros/v1.3.0.md at $(gt rev-parse HEAD): covers: v1.2.0..v1.2.5 ends at v1.2.5, not v1.3.0: run its retro first (swarm.sh next prints retro v1.3.0)"
retro; release_pr; merge --release "${URL}"; refused "the retro gate, a minor with no retro file" \
  "--release: v1.3.0 is a minor, and no docs/retros/v1.3.0.md at $(gt rev-parse HEAD): run its retro first"
retro "covers: v1.2.0..v1.3.0"; release_pr; merge --release "${URL}"; refused "the retro gate, a minor whose retro has no done:" \
  "--release: v1.3.0 is a minor, and docs/retros/v1.3.0.md at $(gt rev-parse HEAD) has no done: in its front matter: run its retro first"
# merge = human: the gate runs before the grant, so a release the grant covers is still refused without
# its retro, and one with neither is refused naming the retro.
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-i.md "epic: shipped"; gone docs/stories/shipped-i.md docs/epics/shipped.md
human_release; gate_refused "the retro gate, merge = human, a grant and a retro with no done:" "--release: v1.3.0 is a minor, and docs/retros/v1.3.0.md at"
retro; human_release; gate_refused "the retro gate, merge = human, a grant and no retro file" "--release: v1.3.0 is a minor, and no docs/retros/v1.3.0.md at"
retag; human_release; gate_refused "the retro gate, merge = human, no grant and no retro file" "--release: v1.3.0 is a minor, and no docs/retros/v1.3.0.md at"
retro "covers: v1.2.0..v1.3.0" "done: 2026-11-01"
retag; landed docs/epics/shipped.md "hld: ship"; landed docs/stories/shipped-j.md "epic: shipped"; gone docs/stories/shipped-j.md docs/epics/shipped.md
human_release
is "the retro gate, merge = human, a grant and the retro: exits 0" 0 "${rc}"
check "the retro gate, merge = human, a grant and the retro: merged" merged
# A patch under the grant: a story's PR, squash-merged after the tag, with no fix: line, is refused
# naming it; with fix: true, it merges. origin's v1.2.0 is the release PR's merge commit (#1).
landed docs/epics/shipped.md "hld: ship"; landed docs/stories/feat-a.md "epic: shipped"; retag
c="$(squashed feat-a bin/f.sh README.md)"; gone docs/epics/shipped.md; prs 1=release/v1.2.0=v1.2.0 9=story/feat-a="${c}"
human_release as_patch; gate_refused "the retro gate, merge = human, a grant and a patch with a story with no fix: line" \
  "--release: v1.2.1 is a patch, but ${c:0:7} #9 story/feat-a: docs/stories/feat-a.md had no fix: true before the merge: cut a minor after its retro"
landed docs/epics/shipped.md "hld: ship"; landed docs/stories/fix-a.md "epic: shipped" "fix: true"; retag
c="$(squashed fix-a bin/f.sh README.md)"; gone docs/epics/shipped.md; prs 1=release/v1.2.0=v1.2.0 9=story/fix-a="${c}"
human_release as_patch
is "the retro gate, merge = human, a grant and a fix-only patch: exits 0" 0 "${rc}"
check "the retro gate, merge = human, a grant and a fix-only patch: merged" merged
check "the retro gate, merge = human, a grant and a fix-only patch: says so" said "retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true story, a fix-main build or a dependency bot's version bump"
# merge = agent, the same patch; then a commit no PR lists since origin's tag, read from origin's tag
# whatever the local one says.
release_pr; as_patch; merge --release "${URL}"
is "the retro gate, a fix-only patch: exits 0" 0 "${rc}"
check "the retro gate, a fix-only patch: merged" merged
# In the plugin's own repo a port: true story's PR is a fix too, when every tests/ file it changes is a
# file its touches list at the base. One tests/ file it does not list refuses the patch, naming it. The
# pass line there names port: true and tests-only changes beside fix: true stories and fix-main builds.
landed docs/stories/port-a.md "kind: code" "port: true" "touches: [bin/f.sh, tests/a_test.sh]"; retag
c="$(squashed port-a bin/f.sh tests/a_test.sh tests/b_test.sh README.md)"; prs 1=release/v1.2.0=v1.2.0 9=story/port-a="${c}"
own_pr; as_patch; merge --release "${OWN}"; refused "the retro gate in the plugin's own repo, a port: true patch with a tests/ file its touches do not list" \
  "--release: v1.2.1 is a patch, but ${c:0:7} #9 story/port-a: port: true, but it changes tests/b_test.sh, not in docs/stories/port-a.md's touches before the merge: cut a minor after its retro"
# The lead's way past it: a board PR whose commit has a Patch-touches trailer for that path and PR.
echo "#9 tests/b_test.sh" > "${P}/docs/patch-touches.md"; gt add -f docs/patch-touches.md
gt commit -q -m "Accept port-a's tests/b_test.sh (#10)" -m "Patch-touches: #9 tests/b_test.sh"; push
prs 1=release/v1.2.0=v1.2.0 9=story/port-a="${c}" 10=board/accept-port-a=HEAD
own_pr; as_patch; merge --release "${OWN}"
is "the retro gate, a tests/ file its touches do not list, with a Patch-touches trailer: exits 0" 0 "${rc}"
check "the retro gate, a tests/ file its touches do not list, with a Patch-touches trailer: merged" merged
check "the retro gate, a tests/ file its touches do not list, with a Patch-touches trailer: prints it" \
  said "accepted: #9 tests/b_test.sh (Patch-touches in $(gt rev-parse --short=7 HEAD))"
landed docs/stories/port-b.md "kind: code" "port: true" "touches: [bin/f.sh, tests/a_test.sh, tests/b_test.sh:case b]"; retag
c="$(squashed port-b bin/f.sh tests/a_test.sh tests/b_test.sh README.md)"; prs 1=release/v1.2.0=v1.2.0 9=story/port-b="${c}"
own_pr; as_patch; merge --release "${OWN}"
is "the retro gate in the plugin's own repo, a port: true patch whose tests/ files its touches all list: exits 0" 0 "${rc}"
check "the retro gate in the plugin's own repo, a port: true patch whose tests/ files its touches all list: merged" merged
check "the retro gate in the plugin's own repo, a port: true patch: its pass line names port: true and tests-only changes" \
  said "retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/"
# The epic's gate case: trusted-go-port's own PR, replayed. Before the tag, main holds
# bin/lib/require_trusted.py and the story with port: true and its touches as main had them (copied
# word for word, plus tests/select_tests_test.sh, which the lead added to the story; the fixture's
# board is docs/). One squashed commit then changes exactly the PR's paths,
# as git diff --name-status gave them on its last head, deleting the .py and the story file. Its tests/
# files are all in those touches, so the patch passes, naming port: true.
TGP_TOUCHES='touches: [internal/iface/iface.go:Store, internal/adapter/store/store.go:ReadFile, internal/adapter/store/store_test.go:ReadFile cases, cmd/swarm/trusted.go, cmd/swarm/trusted_test.go, cmd/swarm/frame.go:entries, cmd/swarm/main.go:package comment, bin/ported/_require-trusted, bin/swarm.sh:READ_ONLY_COMMANDS, bin/lib/agents.sh:require_trusted, bin/lib/binary.sh:binary_path comment, bin/lib/binary.sh:binary_run comment, bin/lib/require_trusted.py (deleted), tests/events_test.sh:RO_EXPECTED, tests/nopy_list.txt:fx_trusted lines, tests/binary_dispatch_test.sh:header comment, tests/binary_dispatch_test.sh:installed-copy case, tests/select_tests_test.sh:fixture floor tests, tests/merge_rules_test.sh:port: true patch cases, scripts/allow/stage-1/trusted-go-port.md, scripts/test-map.tsv:internal/trust row, docs/port/README.md:§ Two forms, docs/port/README.md:§ Porting a helper, AGENTS.md:layout block (cmd/swarm, internal/iface, internal/trust and internal/layers lines)]'
TGP_M=(AGENTS.md bin/lib/agents.sh bin/lib/binary.sh bin/swarm.sh cmd/swarm/frame.go cmd/swarm/main.go docs/port/README.md
  internal/adapter/store/store.go internal/iface/iface.go internal/trust/json.go internal/trust/trust.go internal/trust/trust_test.go
  scripts/test-map.tsv tests/binary_dispatch_test.sh tests/events_test.sh tests/merge_rules_test.sh tests/nopy_list.txt
  tests/select_tests_test.sh)
TGP_A=(bin/ported/_require-trusted cmd/swarm/trusted.go cmd/swarm/trusted_test.go internal/adapter/store/store_test.go
  scripts/allow/stage-1/trusted-go-port.md)
commit "${TGP_M[@]}" bin/lib/require_trusted.py
landed docs/stories/trusted-go-port.md "kind: code" "port: true" "${TGP_TOUCHES}"; retag
gt rm -q bin/lib/require_trusted.py
c="$(squashed trusted-go-port "${TGP_M[@]}" "${TGP_A[@]}")"; prs 1=release/v1.2.0=v1.2.0 9=story/trusted-go-port="${c}"
is "the gate case: the squash changes exactly trusted-go-port's paths" \
  "M AGENTS.md|M bin/lib/agents.sh|M bin/lib/binary.sh|D bin/lib/require_trusted.py|A bin/ported/_require-trusted|M bin/swarm.sh|M cmd/swarm/frame.go|M cmd/swarm/main.go|A cmd/swarm/trusted.go|A cmd/swarm/trusted_test.go|M docs/port/README.md|D docs/stories/trusted-go-port.md|M internal/adapter/store/store.go|A internal/adapter/store/store_test.go|M internal/iface/iface.go|M internal/trust/json.go|M internal/trust/trust.go|M internal/trust/trust_test.go|A scripts/allow/stage-1/trusted-go-port.md|M scripts/test-map.tsv|M tests/binary_dispatch_test.sh|M tests/events_test.sh|M tests/merge_rules_test.sh|M tests/nopy_list.txt|M tests/select_tests_test.sh" \
  "$(gt diff --name-status --no-renames v1.2.0 "${c}" | tr '\t' ' ' | paste -sd'|' -)"
own_pr; as_patch; merge --release "${OWN}"
is "the gate case, trusted-go-port's PR as a patch: exits 0" 0 "${rc}"
check "the gate case, trusted-go-port's PR as a patch: merged" merged
check "the gate case, trusted-go-port's PR as a patch: its pass line names port: true" \
  said "retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/"
retag   # the next patch's window starts after the port stories, which are no fix in o/r
commit bin/g.sh README.md; c="$(gt rev-parse HEAD)"
release_pr; as_patch; merge --release "${URL}"; refused "the retro gate, a patch with a commit no PR lists" \
  "--release: v1.2.1 is a patch, but ${c:0:7}: no merged PR has this commit: cut a minor after its retro"
gt tag -f v1.2.0 "${c}" >/dev/null
release_pr; as_patch; merge --release "${URL}"; refused "the retro gate, a patch with the local v1.2.0 moved past a commit no PR lists" \
  "--release: v1.2.1 is a patch, but ${c:0:7}: no merged PR has this commit"
gt tag -d v1.2.0 >/dev/null
release_pr; as_patch; merge --release "${URL}"; refused "the retro gate, a patch with no local v1.2.0" \
  "--release: v1.2.1 is a patch, but ${c:0:7}: no merged PR has this commit"
gt push -q origin :refs/tags/v1.2.0
release_pr; as_patch; printf '"%s"\n' 'Docs: none \u2014 a fix' > "${FX}/body"; merge --release "${URL}"
refused "the retro gate, a Docs: none patch with no v1.2.0 on origin" \
  "--release: v1.2.1 is a patch, but no v1.2.0 tag on origin to compare against: tag main's last release v1.2.0"
retag

finish merge-rules
