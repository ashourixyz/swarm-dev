# shellcheck shell=bash
# diff_fixtures_dropped.sh — tests/diff_run.sh's fixtures for dropped-lines-own-story-file (#1021):
# `swarm.sh dropped-lines --story` and merge's story route skip a story PR's own story file when its
# head deletes it. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets. scripts/allow/stage-1/dropped-lines-own-story-file.md names
# what #1021 changed on each of them, and on the seed usage fixture.
# The fixtures need nothing else under tests/: tests/diff_run_test.sh copies only diff_run.sh and the
# diff_fixtures_*.sh files into the trees it compares.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# Every commit has this date, so its SHA is the same in each run and on each tree.
DROPPED_GIT_DATE="2026-11-19T12:00:00Z"
DROPPED_URL=https://github.com/o/r/pull/7
DROPPED_MERGE_SHA=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa   # the merge commit gh pr merge makes

# dropped_git <args> — git with no user config and the fixed date.
dropped_git() {
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${DROPPED_GIT_DATE}" \
    GIT_COMMITTER_DATE="${DROPPED_GIT_DATE}" git -c user.name=t -c user.email=t@t -c init.defaultBranch=main "$@"
}

# dropped_stubs <head> — ${ROOT}/bin/gh and ${ROOT}/bin/herdr. gh answers PR 7 of o/r, its head
# <head>, with fixed answers: open until gh pr merge (pinned to <head>) marks it merged in
# ${ROOT}/fx/state, its merge commit then ${DROPPED_MERGE_SHA}; one green check run on <head> and on
# that commit, and on that commit a green run of ci.yml, the one workflow, which runs on push to main,
# and on <head> no run (its pull_request types skip synchronize); the base's head 7777777, with no
# check run or status yet, which reads pending; a read of the head alone (gh pr view --json headRefOid,
# dropped_hold's and review's) the head in ${ROOT}/fx/now while a fixture has written it, and a failed
# read when that holds fail, gh pr merge then pinned to that head; gh pr list PR 7 as story/s's one open PR;
# its commits from ${ROOT}/fx/prcommits through --jq; the PRs that hold any commit
# (commits/<sha>/pulls, merged_parent's read) from ${ROOT}/fx/pulls through --jq, while a fixture has
# written it; its one file the story's; no merge queue, no rules and no branch protection; the base
# gained nothing since the head; and the project's origin named o/r, so the board is in the PR's repo.
# Any other call fails, naming itself. herdr lists no agent.
dropped_stubs() {
  mkdir -p "${ROOT}/bin" "${ROOT}/fx"; echo OPEN > "${ROOT}/fx/state"
  printf '#!/usr/bin/env bash\nFX=%q H=%q M=%q\n' "${ROOT}/fx" "$1" "${DROPPED_MERGE_SHA}" > "${ROOT}/bin/gh"
  cat >> "${ROOT}/bin/gh" <<'DROPPED_GH'
run() { printf '{"name":"%s","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/%s","path":".github/workflows/%s.yml","head_sha":"%s"}' "$1" "$1" "$1" "$2"; }
st="$(cat "${FX}/state")"; mc=null; [ "${st}" != MERGED ] || mc="{\"oid\":\"${M}\"}"
files='[{"filename":"docs/stories/s.md","status":"modified"}]'
for a in "$@"; do path="${a}"; done
q=.; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
case "$1 $2" in
  "pr view") case "$*" in
               *" --json headRefOid") now="${H}"; [ ! -f "${FX}/now" ] || now="$(cat "${FX}/now")"
                                      [ "${now}" != fail ] || { echo "stub: gh pr view failed" >&2; exit 1; }
                                      printf '{"headRefOid":"%s"}\n' "${now}"; exit ;;
             esac
             printf '{"state":"%s","headRefOid":"%s","baseRefName":"main","mergeCommit":%s,"changedFiles":1,"body":null,"commits":[{}],"mergeable":"MERGEABLE","headRefName":"story/s","isDraft":false}\n' "${st}" "${H}" "${mc}" ;;
  "pr list") echo '[{"url":"https://github.com/o/r/pull/7"}]' ;;
  "pr merge") want=""; prev=""; for a in "$@"; do [ "${prev}" != --match-head-commit ] || want="${a}"; prev="${a}"; done
              now="${H}"; [ ! -f "${FX}/now" ] || now="$(cat "${FX}/now")"
              [ "${want}" = "${now}" ] || { echo "GraphQL: Head branch was modified. Review and try the merge again." >&2; exit 1; }
              echo MERGED > "${FX}/state" ;;
  "repo view") case "$*" in *nameWithOwner*) echo '{"nameWithOwner":"o/r"}' ;;
                 *) echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' ;; esac ;;
  # merge's read of the PR's review threads (_pr-ready --merge) finds none open.
  "api graphql") case "$*" in
                   *reviewThreads*) printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' "${H}" ;;
                   *) echo '{"data":{"repository":{"mergeQueue":null}}}' ;;
                 esac ;;
  api*) case "$*" in *"/pulls/7/commits?"*) jq -r "${q}" "${FX}/prcommits"; exit ;;   # its --jq comes after the path
          *"/commits/"*"/pulls?"*) [ -f "${FX}/pulls" ] || { echo "stub: no answer for gh $*" >&2; exit 1; }
                                   jq -r "${q}" "${FX}/pulls"; exit ;;
        esac
        case "${path}" in
          */pulls/7/files\?*) echo "${files}" ;;
          */commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
          # The base's head (merge's red-base read, --jq .sha): 7777777, with no check run or status yet,
          # so it reads pending and the merge goes on.
          */commits/main) echo 7777777777777777777777777777777777777777 ;;
          */commits/7777777777777777777777777777777777777777/check-runs\?*) echo '{"total_count":0,"check_runs":[]}' ;;
          */commits/7777777777777777777777777777777777777777/status\?*) echo '{"total_count":0,"statuses":[]}' ;;
          */commits/"${H}"/check-runs\?*|*/commits/"${M}"/check-runs\?*) printf '{"total_count":1,"check_runs":[%s]}\n' "$(run test "${M}")" ;;
          */commits/"${H}"/status\?*|*/commits/"${M}"/status\?*) echo '{"total_count":0,"statuses":[]}' ;;
          */contents/.github/workflows\?*) echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]' ;;
          */contents/.github/workflows/ci.yml\?*) printf 'name: ci\non:\n  pull_request:\n    types: [opened]\n  push:\n    branches: [main]\n' ;;
          */actions/workflows\?*) echo '{"total_count":0,"workflows":[]}' ;;
          */actions/runs\?head_sha="${M}"\&*) printf '{"total_count":1,"workflow_runs":[%s]}\n' "$(run ci "${M}")" ;;
          */actions/runs\?head_sha="${H}"\&*) echo '{"total_count":0,"workflow_runs":[]}' ;;   # ci.yml's types skip synchronize: no run on the head
          */compare/main..."${H}") echo "{\"files\":${files}}" ;;
          */compare/"${H}"...main) echo '{"ahead_by":0,"files":[]}' ;;
          */rules/branches/main\?*) echo '[]' ;;
          */branches/main/protection) echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
          *) echo "stub: no answer for gh $*" >&2; exit 1 ;;
        esac ;;
  *) echo "stub: no answer for gh $*" >&2; exit 1 ;;
esac
DROPPED_GH
  cat > "${ROOT}/bin/herdr" <<'DROPPED_HERDR'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) echo "stub: no answer for herdr $*" >&2; exit 1 ;;
esac
DROPPED_HERDR
  chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"
}

# dropped_pr <head> — PR 7's head is <head>, a commit of ${ROOT}/w: pushed to refs/pull/7/head, gh's
# stubs written for it (dropped_stubs), and gh listing w's main..<head> as its commits, each with its
# parents.
dropped_pr() {
  local c ps sep="" json="["
  dropped_git -C "${ROOT}/w" push -q -f "${ROOT}/o/r.git" "$1:refs/pull/7/head"
  dropped_stubs "$1"
  for c in $(dropped_git -C "${ROOT}/w" rev-list --reverse "main..$1"); do
    ps="$(dropped_git -C "${ROOT}/w" rev-list --parents -n 1 "${c}" | cut -d' ' -f2- | sed -E 's/([0-9a-f]+)/{"sha":"\1"}/g; s/ /,/g')"
    json+="${sep}{\"sha\":\"${c}\",\"parents\":[${ps}]}"; sep=,
  done
  echo "${json}]" > "${ROOT}/fx/prcommits"
}

# dropped_project — a project ${ROOT}/proj under merge = agent, its board docs/ in its own repo, with
# story s in review on PR 7, and its origin a local bare repo that gh names o/r. The user's settings
# allow swarm.sh merge. Beside it, the bare ${ROOT}/o/r.git and its clone ${ROOT}/r, which
# dropped-lines reads. With DROPPED_TOP set, the project and the clone are <top>/proj and <top>/r
# instead (repos_dir is the project's parent). A work repo ${ROOT}/w pushes main there with docs/stories/s.md; its branch own
# deletes that file, main then adds `fix: true` to it (as board PR #1002 did), and own's merge of main
# keeps the deletion. With DROPPED_LATE set, own's commit adds a file and only its merge deletes s.md, so
# main's line is dropped whatever the story (a line in a file a commit of the PR's own deleted is not).
# PR 7's head is that merge (OWN): pushed to refs/pull/7/head, and gh lists
# main..OWN as its commits (dropped_pr). The command's cwd is the project, with no waits for merge's polls and reads
# and 5 s for its CI waits.
dropped_project() {
  local top="${DROPPED_TOP:-${ROOT}}" w="${ROOT}/w" p
  p="${top}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/.swarm" "${ROOT}/claude-config" "${ROOT}/o"
  echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${ROOT}/claude-config/settings.json"
  echo "merge = agent" > "${p}/.claude/swarm/config"
  printf -- '---\nstatus: review\nprs: %s\n---\n\n# s\n' "${DROPPED_URL}" > "${p}/docs/stories/s.md"
  dropped_git init -q "${p}"; dropped_git init -q --bare "${ROOT}/origin.git"; dropped_git -C "${p}" remote add origin "${ROOT}/origin.git"
  dropped_git init -q "${w}"; mkdir -p "${w}/docs/stories"; dropped_git init -q --bare "${ROOT}/o/r.git"
  printf '%s\n' one two > "${w}/f"; printf '%s\n' 'status: ready' x > "${w}/docs/stories/s.md"
  dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -qm main0
  dropped_git -C "${w}" checkout -q -b own
  if [[ -n "${DROPPED_LATE:-}" ]]; then echo w > "${w}/ownwork"; dropped_git -C "${w}" add ownwork; else dropped_git -C "${w}" rm -q docs/stories/s.md; fi
  dropped_git -C "${w}" commit -qm 'the story is done'
  dropped_git -C "${w}" checkout -q main; printf '%s\n' 'status: ready' 'fix: true' x > "${w}/docs/stories/s.md"
  dropped_git -C "${w}" commit -qam 'fix: true'; dropped_git -C "${w}" push -q "${ROOT}/o/r.git" main
  dropped_git clone -q "${ROOT}/o/r.git" "${top}/r"
  dropped_git -C "${w}" checkout -q own; dropped_git -C "${w}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
  rm -f "${w}/docs/stories/s.md"; dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -q --no-edit
  OWN="$(dropped_git -C "${w}" rev-parse HEAD)"
  dropped_pr "${OWN}"
  FX_CWD="${p}"; FX_GH="${ROOT}/bin/gh"; FX_HERDR="${ROOT}/bin/herdr"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0
    SWARM_MERGE_CI_SECONDS=5 SWARM_RELEASE_WAIT=0)
}

# dropped-lines with a --story that is no slug: a usage error on both trees, whose usage line #1021
# changed.
fx_dropped_story_usage() { dropped_project; FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines --story ../s o/r 7 "${OWN}" main); }
# dropped-lines --story s on OWN: a usage error on v0.31.2, which has no --story; from v0.31.3, no
# line of s's own story file is a drop, so it exits 0.
fx_dropped_own_story() { dropped_project; FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines --story s o/r 7 "${OWN}" main); }
# dropped-lines on OWN with no --story (a board or lead PR): `fix: true` is a drop on both trees.
fx_dropped_no_story() { dropped_project; FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines o/r 7 "${OWN}" main); }
# merge of story s's PR, its head OWN: v0.31.2 holds it for `fix: true`; from v0.31.3 dropped_hold
# passes --story s, origin_repo's gh repo view names the board's repo, and it merges.
# A hold's record in the story's board state carries the time it was written (`protected: <url> <head>
# <epoch seconds> <what>`, from date +%s), which no diff_run.sh mask covers. Once merge exits, the
# command puts <epoch> in that field of each entry, and only there, so the record compares run to run.
# shellcheck disable=SC2016 # bash -c's own arguments
DROPPED_MERGE_CMD='rc=0; bash "$1/bin/swarm.sh" merge "$2" || rc=$?
for s in .swarm/board-state/stories/*; do
  [ ! -f "${s}" ] || perl -pi -e '"'"'s/(^protected: | \| )(\S+ [0-9a-f]{40}) \d+ /$1$2 <epoch> /g'"'"' "${s}"
done
exit "${rc}"'
fx_dropped_merge_own_story() { dropped_project; FX_CMD=(bash -c "${DROPPED_MERGE_CMD}" _ "${TREE}" "${DROPPED_URL}"); }

# dropped_merge <branch> [<line>...] — w merges <branch> into the branch checked out, with t resolved to
# the lines given (else the auto-merge's result), and commits
dropped_merge() {
  local w="${ROOT}/w" b="$1"; shift
  dropped_git -C "${w}" merge -q --no-ff --no-commit "${b}" > /dev/null 2>&1 || true
  [[ $# -eq 0 ]] || printf '%s\n' "$@" > "${w}/t"
  dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -q --no-edit
}

# dropped_octopus — dropped_project, then PR 7's head is OCT, an octopus: w's branch oct, off main, adds p
# and merges b1 and b2, each off main with a file of its own, in one merge of three parents.
dropped_octopus() {
  local w="${ROOT}/w" b
  dropped_project
  for b in b1 b2 oct; do
    dropped_git -C "${w}" checkout -q -b "${b}" main; echo "${b}" > "${w}/${b}"
    dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -qm "${b}"
  done
  dropped_git -C "${w}" merge -q --no-edit b1 b2 > /dev/null
  OCT="$(dropped_git -C "${w}" rev-parse HEAD)"
  dropped_pr "${OCT}"
}
# dropped-lines on OCT: sides() stops on its three parents, exit 2.
fx_dropped_octopus() { dropped_octopus; FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines o/r 7 "${OCT}" main); }
# merge of story s's PR, its head OCT: dropped_hold holds it as `dropped base lines unchecked: <the
# octopus stop line>` and records that in s's board state, its time masked as in fx_dropped_merge_own_story.
fx_dropped_merge_unchecked() { dropped_octopus; FX_CMD=(bash -c "${DROPPED_MERGE_CMD}" _ "${TREE}" "${DROPPED_URL}"); }

# dropped-lines on a stacked build's merge of a merged parent's branch that drops a base line
# (tests/dropped_lines_test.sh's PMD, in w on t): par, off main, replaces t2; kid, stacked on par, adds
# k; main appends t-main, which kid merges and par lacks; par appends t-par, so kid's merge of par
# conflicts, and its resolution keeps t-par alone (PMD), dropping main's line from kid's side. par then
# merges main, keeping both, and squash-merges into main (SQ), pushed to o/r. gh lists PR #6, which
# holds PMD's second parent, as merged with SQ, so merged_parent passes `--merged <par's tip>:<SQ>` and
# the scan prints t-main, exit 1.
fx_dropped_merged_parent() {
  local w="${ROOT}/w" sq
  dropped_project
  dropped_git -C "${w}" checkout -q main; printf '%s\n' t1 t2 t3 > "${w}/t"
  dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -qm t
  dropped_git -C "${w}" checkout -q -b par main; printf '%s\n' t1 t2-par t3 > "${w}/t"; dropped_git -C "${w}" commit -qam 'par: t2'
  dropped_git -C "${w}" checkout -q -b kid par; echo k > "${w}/k"
  dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -qm 'kid: k'
  dropped_git -C "${w}" checkout -q main; printf '%s\n' t1 t2 t3 t-main > "${w}/t"; dropped_git -C "${w}" commit -qam 'main: t-main'
  dropped_git -C "${w}" checkout -q kid; dropped_merge main
  dropped_git -C "${w}" checkout -q par; printf '%s\n' t1 t2-par t3 t-par > "${w}/t"; dropped_git -C "${w}" commit -qam 'par: t-par'
  dropped_git -C "${w}" checkout -q kid; dropped_merge par t1 t2-par t3 t-par
  PMD="$(dropped_git -C "${w}" rev-parse HEAD)"
  dropped_git -C "${w}" checkout -q par; dropped_merge main t1 t2-par t3 t-main t-par
  dropped_git -C "${w}" checkout -q main; dropped_git -C "${w}" merge -q --squash par > /dev/null
  dropped_git -C "${w}" commit -qm 'the parent (#6)'; sq="$(dropped_git -C "${w}" rev-parse HEAD)"
  dropped_git -C "${w}" push -q "${ROOT}/o/r.git" main
  dropped_pr "${PMD}"
  printf '[{"number":6,"merged_at":"2026-11-22T00:00:00Z","merge_commit_sha":"%s"}]\n' "${sq}" > "${ROOT}/fx/pulls"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines o/r 7 "${PMD}" main)
}

# The fixtures below run their command through DROPPED_RUN_CMD: bash -c with the clone's path, then
# the command's words. Once the command exits, it masks each hold record's time as DROPPED_MERGE_CMD
# does, reads the protected: records back onto stdout, and prints how many refs/swarm/dropped-lines
# refs the run left in the clone, so a fetch's refs left behind are red. It exits with the command's code.
# shellcheck disable=SC2016 # bash -c's own arguments
DROPPED_RUN_CMD='clone="$1"; shift; rc=0; "$@" || rc=$?
for s in .swarm/board-state/stories/*; do
  [ ! -f "${s}" ] || perl -pi -e '"'"'s/(^protected: | \| )(\S+ [0-9a-f]{40}) \d+ /$1$2 <epoch> /g'"'"' "${s}"
done
echo "protected records: $(cat .swarm/board-state/stories/* 2>/dev/null | grep "^protected:" || echo none)"
echo "refs/swarm/dropped-lines refs left: $(git -C "${clone}" for-each-ref refs/swarm/dropped-lines | grep -c "" || true)"
exit "${rc}"'

# dropped_run <swarm.sh args>... — FX_CMD runs swarm.sh with them through DROPPED_RUN_CMD.
dropped_run() { FX_CMD=(bash -c "${DROPPED_RUN_CMD}" _ "${DROPPED_TOP:-${ROOT}}/r" bash "${TREE}/bin/swarm.sh" "$@"); }

# dropped_commit <file> <line>... — w's <file> holds the lines, committed on the branch checked out;
# prints the commit.
dropped_commit() {
  local w="${ROOT}/w"
  mkdir -p "$(dirname "${w}/$1")"; printf '%s\n' "${@:2}" > "${w}/$1"
  dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -qm "$1"; dropped_git -C "${w}" rev-parse HEAD
}

# dropped_land <file> <line>... — a commit on w's main that writes <file>, pushed to o/r.
dropped_land() {
  dropped_git -C "${ROOT}/w" checkout -q main; dropped_commit "$@" > /dev/null
  dropped_git -C "${ROOT}/w" push -q "${ROOT}/o/r.git" main
}

# merge of story s's PR, its head a commit off main: gh lists no merge in it, so dropped_hold passes
# with no fetch and the PR merges.
fx_dropped_merge_no_merge() {
  dropped_project; dropped_git -C "${ROOT}/w" checkout -q -b nm main
  dropped_pr "$(dropped_commit n.txt n1)"; dropped_run merge "${DROPPED_URL}"
}

# dropped_moved_list <now> — dropped_project, then PR 7's head is A, a commit off main, while gh lists
# the commits of B, a commit off main beside A, which lack A; a read of the head alone gives <now>:
# B, A or fail.
dropped_moved_list() {
  local w="${ROOT}/w" a b
  dropped_project
  dropped_git -C "${w}" checkout -q -b mb main; b="$(dropped_commit b.txt b1)"
  dropped_pr "${b}"; mv "${ROOT}/fx/prcommits" "${ROOT}/fx/b"
  dropped_git -C "${w}" checkout -q -b ma main; a="$(dropped_commit a.txt a1)"
  dropped_pr "${a}"; mv "${ROOT}/fx/b" "${ROOT}/fx/prcommits"
  case "$1" in B) echo "${b}" ;; A) echo "${a}" ;; *) echo "$1" ;; esac > "${ROOT}/fx/now"
}
# merge with gh's list lacking the pinned head while gh pr view reads another head: the PR moved, so
# dropped_hold passes, and the merge pinned to the old head is refused.
fx_dropped_merge_list_moved() { dropped_moved_list B; dropped_run merge "${DROPPED_URL}"; }
# The same, gh pr view reading the pinned head: held unchecked, its why ending `yet`.
fx_dropped_merge_list_stale() { dropped_moved_list A; dropped_run merge "${DROPPED_URL}"; }
# The same, gh pr view failing: held unchecked, with no `yet`.
fx_dropped_merge_list_unread() { dropped_moved_list fail; dropped_run merge "${DROPPED_URL}"; }

# merge with gh listing PR_COMMITS_MAX (250) commits, none a merge: held unchecked, as gh lists no more.
fx_dropped_merge_max_commits() {
  local i json=""
  dropped_project
  for i in $(seq 1 250); do json+="${json:+,}{\"sha\":\"$(printf '%040x' "${i}")\",\"parents\":[{\"sha\":\"${OWN}\"}]}"; done
  echo "[${json}]" > "${ROOT}/fx/prcommits"
  dropped_run merge "${DROPPED_URL}"
}

# merge of OWN while o/r's refs/pull/7/head is main's head: the fetch finds the PR moved, so merge
# refuses it for a new review, with no hold and no record.
fx_dropped_merge_moved_ref() {
  dropped_project; dropped_git -C "${ROOT}/w" push -q -f "${ROOT}/o/r.git" "main:refs/pull/7/head"
  dropped_run merge "${DROPPED_URL}"
}

# merge of a head whose merge of main drops main's line t-main: d, off main, adds d.txt; main then
# appends t-main to t; d's merge of main keeps t without it. Held, and the hold's protected: record,
# read back, names the line.
fx_dropped_merge_held_record() {
  local w="${ROOT}/w"
  dropped_project; dropped_land t t1 t2
  dropped_git -C "${w}" checkout -q -b d main; dropped_commit d.txt d1 > /dev/null
  dropped_land t t1 t2 t-main
  dropped_git -C "${w}" checkout -q d; dropped_merge main t1 t2
  dropped_pr "$(dropped_git -C "${w}" rev-parse HEAD)"; dropped_run merge "${DROPPED_URL}"
}

# dropped_head <case> [<top>] — dropped_project (under <top>, when given), then <case> sets REV, the
# head a review passed, and PR 7's head past it:
#   clean    a, off main, adds a.txt (REV); main then adds g; a merges main, git's own merge
#   carried  main adds d1/a; c, off main, adds d1/new (REV); main then renames d1 to d2; c merges main,
#            keeping d1/new where it was where git's merge would move it: its remerge-diff is not
#            empty, and the PR's own diff is the same
#   own      n, off main, writes n.txt (REV), then writes it again: a commit of its own
dropped_head() {
  local w="${ROOT}/w"
  DROPPED_TOP="${2:-}"; dropped_project
  case "$1" in
    clean) dropped_git -C "${w}" checkout -q -b a main; REV="$(dropped_commit a.txt a1)"
           dropped_land g g1; dropped_git -C "${w}" checkout -q a; dropped_merge main ;;
    carried) dropped_land d1/a a
             dropped_git -C "${w}" checkout -q -b c main; REV="$(dropped_commit d1/new n)"
             dropped_git -C "${w}" checkout -q main; dropped_git -C "${w}" mv d1 d2; dropped_git -C "${w}" commit -qm 'd1 to d2'
             dropped_git -C "${w}" push -q "${ROOT}/o/r.git" main
             dropped_git -C "${w}" checkout -q c; dropped_git -C "${w}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
             mkdir -p "${w}/d1"; echo n > "${w}/d1/new"; rm -f "${w}/d2/new"
             dropped_git -C "${w}" add -A; dropped_git -C "${w}" commit -q --no-edit ;;
    own) dropped_git -C "${w}" checkout -q -b n main; REV="$(dropped_commit n.txt n1)"; dropped_commit n.txt n2 > /dev/null ;;
  esac
  dropped_pr "$(dropped_git -C "${w}" rev-parse HEAD)"
}
# merge --head REV: a head past it by git's clean merges of main is accepted and merged; one whose
# merge leaves the PR's own diff as it was carries the review; one with a commit of its own is refused
# for a new review.
fx_dropped_merge_head_clean() { dropped_head clean; dropped_run merge --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_merge_head_carried() { dropped_head carried; dropped_run merge --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_merge_head_own() { dropped_head own; dropped_run merge --head "${REV}" "${DROPPED_URL}"; }
# review s --head REV on the same three heads: taken, taken as carried, refused.
fx_dropped_review_head_clean() { dropped_head clean; dropped_run review s --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_review_head_carried() { dropped_head carried; dropped_run review s --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_review_head_own() { dropped_head own; dropped_run review s --head "${REV}" "${DROPPED_URL}"; }
# Both again with the project and the clone under a path that holds a space: each leaves no ref.
fx_dropped_merge_head_space_clean() { dropped_head clean "${ROOT}/a b"; dropped_run merge --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_merge_head_space_own() { dropped_head own "${ROOT}/a b"; dropped_run merge --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_review_head_space_clean() { dropped_head clean "${ROOT}/a b"; dropped_run review s --head "${REV}" "${DROPPED_URL}"; }
fx_dropped_review_head_space_own() { dropped_head own "${ROOT}/a b"; dropped_run review s --head "${REV}" "${DROPPED_URL}"; }

# dropped-lines on OWN with the clone's origin another repo's: a stop after the argument check, exit 2,
# and no refs/swarm/dropped-lines ref left.
fx_dropped_lines_other_origin() {
  dropped_project; dropped_git -C "${ROOT}/r" remote set-url origin "${ROOT}/o/x.git"
  dropped_run dropped-lines o/r 7 "${OWN}" main
}
