# shellcheck shell=bash
# diff_fixtures_release_gates.sh — tests/diff_run.sh's fixtures for the release gates in the plugin's
# own repo: merge --release's docs gate on a change only to the Go tree; the patch gate's tests-only
# and port: true changes, fix: true stories, fix-main builds and their decoys, fix: x, dependency
# bots' bumps and their decoys and a failing gh, through next and merge --release; next on an answer
# the patch gate's non-fix cache already holds; merge --release, which reads past that cache; and the
# gate's two _reader forms run on the tree's binary alone, for tests/nopy_list.txt. The
# own-repo rules fire only when the repo gh names is the tree under
# test's plugin_repo (its plugin.json's repository), so every fixture's gh stub names that repo, read
# from ${TREE}. Each commit a fixture makes has a fixed author, committer and date, so both trees'
# runs see the same SHAs. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

DIFF_GATE_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge_fixture.sh"

# diff_gate_own — the tree under test's own repo, as plugin_repo reads it: plugin.json's repository,
# lower-cased, past github.com/.
diff_gate_own() {
  python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' \
    < "${TREE}/.claude-plugin/plugin.json"
}

# diff_gate_git_env — from here on in the fixture's build: a fixed author, committer and date for each
# commit, and no signing, whatever the user's git config says. The command runs under env -i, so none
# of it reaches the command.
diff_gate_git_env() {
  export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t \
    GIT_AUTHOR_DATE='2026-11-01T00:00:00Z' GIT_COMMITTER_DATE='2026-11-01T00:00:00Z'
  export GIT_CONFIG_COUNT=3 GIT_CONFIG_KEY_0=tag.gpgSign GIT_CONFIG_VALUE_0=false \
    GIT_CONFIG_KEY_1=tag.forceSignAnnotated GIT_CONFIG_VALUE_1=false GIT_CONFIG_KEY_2=commit.gpgSign GIT_CONFIG_VALUE_2=false
}

# --- next: next_fixture.sh's release_repo, in the own repo.

# diff_gate_next_project — a project at ${ROOT}/proj whose plugin.json says 1.2.0, tagged v1.2.0, with
# an origin at ${ROOT}/origin.git and a board in docs/. Its gh stub, ${ROOT}/bin/gh, names the own repo
# on repo view, lists the merged PRs in ${ROOT}/prs (diff_gate_prs_start) on pr list --state merged,
# which fails as a 502 while ${ROOT}/prs.fail is there, and lists no open PR on pr list --state open;
# any other call fails. No .swarm/: next's release memo starts with the time in seconds, which
# no mask covers, and is written only where .swarm/ is, so the non-fix cache goes to
# ${ROOT}/gh-cache (SWARM_GH_CACHE) instead.
diff_gate_next_project() {
  diff_gate_git_env
  P="${ROOT}/proj"
  mkdir -p "${P}/docs/stories" "${P}/.claude-plugin" "${P}/.claude/swarm" "${P}/bin" "${ROOT}/bin"
  git init -q --bare "${ROOT}/origin.git"
  git -C "${P}" init -q; git -C "${P}" remote add origin "${ROOT}/origin.git"
  echo "# Stories" > "${P}/docs/stories/README.md"; : > "${P}/.claude/swarm/config"
  echo '{"name":"x","version":"1.2.0"}' > "${P}/.claude-plugin/plugin.json"
  git -C "${P}" add -A; git -C "${P}" commit -q -m init; git -C "${P}" tag v1.2.0
  diff_gate_prs_start
  { printf '#!/bin/sh\nOWN=%q PRS=%q\n' "$(diff_gate_own)" "${ROOT}/prs"
    cat <<'GH'
case "$1 $2" in
  "repo view") printf '{"nameWithOwner":"%s"}\n' "${OWN}"; exit 0 ;;
  "pr list") case "$*" in
    *"--state merged"*) [ ! -e "${PRS}.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
      exec awk -f "${PRS}.awk" "${PRS}" ;;
    *"--state open"*) echo '[]'; exit 0 ;;
  esac ;;
esac
exit 1
GH
  } > "${ROOT}/bin/gh"
  chmod +x "${ROOT}/bin/gh"
  cd "${P}"
}
# diff_gate_prs_start — ${ROOT}/prs, the merged PRs the gh stubs of both projects list, with
# release/v1.2.0's merge at the tag's commit; and ${ROOT}/prs.awk, which prints them as gh pr list's
# JSON. A line of ${ROOT}/prs is "<commit> <head> [<author login>]", its PR numbered by its line; a line
# with no login gives its PR no author.
diff_gate_prs_start() {
  echo "$(git -C "${P}" rev-parse 'v1.2.0^{commit}') release/v1.2.0" > "${ROOT}/prs"
  cat > "${ROOT}/prs.awk" <<'AWK'
BEGIN { printf "[" }
{ printf "%s{\"number\":%d,\"headRefName\":\"%s\",\"mergeCommit\":{\"oid\":\"%s\"}%s}", (NR > 1 ? "," : ""), NR, $2, $1,
    (NF > 2 ? ",\"author\":{\"login\":\"" $3 "\"}" : "") }
END { print "]" }
AWK
}
# diff_gate_prs_json — ${ROOT}/prs as gh pr list --state merged prints it.
diff_gate_prs_json() { awk -f "${ROOT}/prs.awk" "${ROOT}/prs"; }
# diff_gate_planned <slug> [<front-matter line>]... — docs/stories/<slug>.md (kind: code, then those
# lines), committed alone as board/plan-<slug>'s merge: the base its story PR merges onto.
diff_gate_planned() {
  local s="$1"; shift
  { echo ---; echo 'kind: code'; [[ $# -eq 0 ]] || printf '%s\n' "$@"; echo ---; } > "${P}/docs/stories/${s}.md"
  git -C "${P}" add -f "docs/stories/${s}.md"; git -C "${P}" commit -q -m "Plan ${s}"
  echo "$(git -C "${P}" rev-parse HEAD) board/plan-${s}" >> "${ROOT}/prs"
}
# diff_gate_pr <head> <author> <file>... — each <file> written, and docs/stories/<slug>.md deleted when
# <head> is story/<slug> and that file is there; the lot committed as the merge of <head>'s PR, which
# <author> opened (a login as gh names it, such as app/dependabot), or no one with -.
diff_gate_pr() {
  local h="$1" a="$2" f s; shift 2
  for f in "$@"; do mkdir -p "$(dirname "${P}/${f}")"; echo x >> "${P}/${f}"; git -C "${P}" add -f "${f}"; done
  s="docs/stories/${h#story/}.md"
  [[ "${h}" != story/* || ! -e "${P}/${s}" ]] || git -C "${P}" rm -q "${s}"
  git -C "${P}" commit -q -m "Merge ${h}"
  if [[ "${a}" == - ]]; then a=""; else a=" ${a}"; fi
  echo "$(git -C "${P}" rev-parse HEAD) ${h}${a}" >> "${ROOT}/prs"
}
# diff_gate_story_pr <slug> <file>... — diff_gate_pr for story/<slug>, which no one opened.
diff_gate_story_pr() { local s="$1"; shift; diff_gate_pr "story/${s}" - "$@"; }
# diff_gate_next — the command: the tree's swarm.sh next, once main and every tag are pushed (next
# reads the release tag from origin) and origin/HEAD is main.
# Its report reads get SWARM_REPORT_SECONDS=240, under diff_run.sh's 300 s timeout: at the default
# 30 s a loaded machine cuts the last read (the open-PR list) on one side and not the other, which
# reads as a difference between the trees.
diff_gate_next() {
  git push -q --tags origin HEAD:main; git fetch -q origin; git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"; FX_ENV=("SWARM_GH_CACHE=${ROOT}/gh-cache" SWARM_REPORT_SECONDS=240)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# A story PR with neither fix: nor port:, its whole diff under tests/ once its own story file is deleted.
fx_gate_next_tests_only() {
  diff_gate_next_project; diff_gate_planned t1; diff_gate_story_pr t1 tests/a_test.sh; diff_gate_next
}
# A port: true story PR that changes bin/x and the one tests/ file its touches list at the base.
fx_gate_next_port_listed() {
  diff_gate_next_project; diff_gate_planned p1 'port: true' 'touches: [bin/x:f, tests/a_test.sh:case a]'
  diff_gate_story_pr p1 bin/x tests/a_test.sh; diff_gate_next
}
# A port: true story PR that also changes tests/b_test.sh, which its touches do not list.
fx_gate_next_port_unlisted() {
  diff_gate_next_project; diff_gate_planned p2 'port: true' 'touches: [bin/x, tests/a_test.sh]'
  diff_gate_story_pr p2 bin/x tests/a_test.sh tests/b_test.sh; diff_gate_next
}
# A port: true story PR that changes tests/b_test.sh and adds it to its own story's touches: the
# base's touches count, so it is still unlisted.
fx_gate_next_port_self_listed() {
  diff_gate_next_project; diff_gate_planned p3 'port: true' 'touches: [bin/x]'
  mkdir -p tests; echo x > bin/x; echo x > tests/b_test.sh
  printf -- '---\nkind: code\nport: true\ntouches: [bin/x, tests/b_test.sh]\n---\n' > docs/stories/p3.md
  git add -A; git commit -q -m "Merge story/p3"
  echo "$(git rev-parse HEAD) story/p3" >> "${ROOT}/prs"
  diff_gate_next
}
# A story with neither fix: nor port: that changes bin/x.
fx_gate_next_neither() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x; diff_gate_next
}
# port: x, a value other than true.
fx_gate_next_port_x() {
  diff_gate_next_project; diff_gate_planned p8 'port: x' 'touches: [bin/x]'; diff_gate_story_pr p8 bin/x; diff_gate_next
}

# DIFF_GATE_RULE: the rule version (NonFixRule in internal/release/nonfix_rules.go) the planted non-fix caches are
# filed under. It is fixed, so no fixture reads a tree's source. A PR that bumps the rule changes the
# output of every fixture that plants one on purpose: its tree no longer reads the old rule's answer.
DIFF_GATE_RULE=3
# diff_gate_plant <cache dir> <JSON> <from> <to> — the non-fix cache under <cache dir> (GH_CACHE) holds
# <JSON> as the patch gate's answer for <from>..<to> on the board in docs/, under DIFF_GATE_RULE.
diff_gate_plant() {
  local own d
  own="$(diff_gate_own)"; d="$1/${own//\//--}/non-fix"
  mkdir -p "${d}"
  printf '%s' "$2" > "${d}/rule${DIFF_GATE_RULE}-docs%2F-$3-$4.json"
}
# diff_gate_cached <JSON> — after diff_gate_next: the non-fix cache holds <JSON> as next's answer for the
# tag's commit to origin/main, before next runs, so each tree's next reads it. Each fixture that calls
# it holds an answer next could not work out, so a tree whose read of the cache misses prints another.
diff_gate_cached() {
  diff_gate_plant "${ROOT}/gh-cache" "$1" "$(git -C "${P}" rev-parse 'v1.2.0^{commit}')" "$(git -C "${P}" rev-parse 'origin/main^{commit}')"
}
# A tests-only story PR, whose worked-out answer is no line, with a cached line naming PR #99, which the
# fixture lacks: next prints that line.
fx_gate_next_cached() {
  diff_gate_next_project; diff_gate_planned t1; diff_gate_story_pr t1 tests/a_test.sh; diff_gate_next
  diff_gate_cached "\"$(git rev-parse --short=7 HEAD) #99 story/ghost: docs/stories/ghost.md had no fix: true before the merge\""
}
# A story PR with neither fix: nor port:, whose worked-out answer is a line, with "" cached: next prints
# no line.
fx_gate_next_cached_empty() {
  diff_gate_next_project; diff_gate_planned s9; diff_gate_story_pr s9 bin/x; diff_gate_next; diff_gate_cached '""'
}

# --- merge --release: merge_rules_test.sh's release cases, in the own repo.

# diff_gate_release_project — merge_fixture.sh's project under ${ROOT} with its release origin: main
# tagged v1.2.0, holding a done docs/retros/v1.3.0.md, and gh naming the own repo. The command runs in
# the project with the stubs as gh and herdr and the claude stub first on PATH, under merge_fixture.sh's
# merge() env (no poll, the zero waits), so no poll count follows the clock.
diff_gate_release_project() {
  export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
  # shellcheck source=tests/merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${DIFF_GATE_FIXTURE}"
  diff_gate_git_env
  release_origin
  DIFF_GATE_URL="https://github.com/$(diff_gate_own)/pull/7"
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"; FX_HERDR="${ROOT}/bin/herdr"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0
    SWARM_MERGE_CI_SECONDS=60 SWARM_RELEASE_WAIT=0 "GIT_CONFIG_COUNT=${GIT_CONFIG_COUNT}"
    "GIT_CONFIG_KEY_0=${GIT_CONFIG_KEY_0}" "GIT_CONFIG_VALUE_0=${GIT_CONFIG_VALUE_0}"
    "GIT_CONFIG_KEY_1=${GIT_CONFIG_KEY_1}" "GIT_CONFIG_VALUE_1=${GIT_CONFIG_VALUE_1}"
    "GIT_CONFIG_KEY_2=${GIT_CONFIG_KEY_2}" "GIT_CONFIG_VALUE_2=${GIT_CONFIG_VALUE_2}")
}
# diff_gate_main <message> <file>... — a commit on main that writes each <file>, pushed to origin;
# prints it.
diff_gate_main() {
  local m="$1" f; shift
  for f in "$@"; do mkdir -p "$(dirname "${P}/${f}")"; echo x >> "${P}/${f}"; git -C "${P}" add -f "${f}"; done
  git -C "${P}" commit -q -m "${m}"; git -C "${P}" push -q origin HEAD:refs/heads/main; git -C "${P}" rev-parse HEAD
}
# diff_gate_retag — v1.2.0 moved to main's head, on origin too.
diff_gate_retag() { git -C "${P}" tag -f v1.2.0 > /dev/null; git -C "${P}" push -q -f origin v1.2.0; }
# diff_gate_release <minor|patch> — the release PR, after merge_fixture.sh's release_pr: 1.2.0 to 1.3.0,
# or to 1.2.1 with the stub's merged PRs ${DIFF_GATE_PRS}; and the command, merge --release on it.
diff_gate_release() {
  mkdir -p "${P}/docs/stories"; release_pr; echo "{\"nameWithOwner\":\"$(diff_gate_own)\"}" > "${FX}/origin"
  if [[ "$1" == patch ]]; then
    echo '{"name":"x","version":"1.2.1","hooks":{}}' > "${FX}/wf.plugin.json.${H1}"; echo "${DIFF_GATE_PRS}" > "${FX}/prlist"
  fi
  FX_CMD=(bash "${TREE}/bin/swarm.sh" merge --release "${DIFF_GATE_URL}")
}
# diff_gate_port_patch <touches> — port-a's story, port: true with <touches>, landed on main and tagged
# v1.2.0; then its PR, squash-merged as #9, changing bin/f.sh, tests/a_test.sh and tests/b_test.sh and
# deleting the story; then merge --release of a patch. No doc changed, so the docs gate, which runs
# after the retro gate, refuses the release: the run stops before the merge, and a retro gate that
# passes leaves its pass line alone on stdout.
diff_gate_port_patch() {
  local c
  diff_gate_release_project
  { echo ---; echo 'kind: code'; echo 'port: true'; echo "touches: $1"; echo ---; } > "${P}/docs/stories/port-a.md"
  git -C "${P}" add -f docs/stories/port-a.md; git -C "${P}" commit -q -m "Plan port-a"; git -C "${P}" push -q origin HEAD:refs/heads/main
  diff_gate_retag
  git -C "${P}" rm -q docs/stories/port-a.md
  c="$(diff_gate_main "port-a (#9)" bin/f.sh tests/a_test.sh tests/b_test.sh)"
  DIFF_GATE_PRS="[{\"number\":1,\"headRefName\":\"release/v1.2.0\",\"mergeCommit\":{\"oid\":\"$(git -C "${P}" rev-parse 'v1.2.0^{commit}')\"}},{\"number\":9,\"headRefName\":\"story/port-a\",\"mergeCommit\":{\"oid\":\"${c}\"}}]"
  diff_gate_release patch
}

# The docs gate: since the tag, main changed only cmd/x/main.go, go.mod and internal/guard/x.go, with
# no doc and no Docs: none line; a minor, with its retro. The head's one check failed, so a docs gate
# that passes stops at the CI read that comes next, not at the merge.
fx_gate_release_go_docs() {
  diff_gate_release_project; diff_gate_main "Go tree" cmd/x/main.go go.mod internal/guard/x.go > /dev/null
  diff_gate_release minor; checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# The patch gate: a port: true story's PR whose tests/ files its touches all list at the base.
fx_gate_release_port_listed() { diff_gate_port_patch '[bin/f.sh, tests/a_test.sh, tests/b_test.sh:case b]'; }
# The patch gate: a port: true story's PR that changes tests/b_test.sh, which its touches do not list.
fx_gate_release_port_unlisted() { diff_gate_port_patch '[bin/f.sh, tests/a_test.sh]'; }

# --- The patch gate's other cases, each through next and merge --release (diff_gate_patch). A case
# builds its PRs on whichever project the fixture made first.

# diff_gate_patch <case> — diff_gate_release_project with its merged PRs in ${ROOT}/prs; then <case>,
# pushed to main; then merge --release of a patch, its head's one check failed. So a retro gate that
# passes stops at the docs gate (a change to bin/ or go.mod with no doc) or at the CI read after it.
# With ${ROOT}/prs.fail, gh's list of merged PRs fails as a 502.
diff_gate_patch() {
  diff_gate_release_project; diff_gate_prs_start; "$1"
  git -C "${P}" push -q origin HEAD:refs/heads/main
  DIFF_GATE_PRS="$(diff_gate_prs_json)"; diff_gate_release patch
  checks "${FX}/${H1}.checks" "$(run test completed failure)"
  [[ ! -e "${ROOT}/prs.fail" ]] || : > "${FX}/prlist.fail"
}

# A fix: true story, with a # comment after the value, which the read cuts off.
diff_gate_case_fix_true() { diff_gate_planned f1 'fix: true  # the base went red'; diff_gate_story_pr f1 bin/x; }
# A fix-main build: story/fix-main-<sha7>, which has no story file.
diff_gate_case_fix_main() { diff_gate_pr story/fix-main-abc1234 - bin/x; }
# A planner's story/fix-main-docs, no fix-main build, with no fix: of its own.
diff_gate_case_fix_main_docs() { diff_gate_planned fix-main-docs; diff_gate_story_pr fix-main-docs bin/x; }
# A planner's story/fix-main-abc1234-docs: a fix-main build's name with more after it, so a read of the
# name that does not end at the <sha7> takes it for one.
diff_gate_case_fix_main_long() { diff_gate_planned fix-main-abc1234-docs; diff_gate_story_pr fix-main-abc1234-docs bin/x; }
# fix: x, which port: true does not make a fix.
diff_gate_case_fix_x() { diff_gate_planned x1 'fix: x' 'port: true' 'touches: [bin/x]'; diff_gate_story_pr x1 bin/x; }
# Dependabot's bump of a pinned action: only .github/workflows/ changes.
diff_gate_case_dependabot() { diff_gate_pr dependabot/github_actions/actions/checkout-4 app/dependabot .github/workflows/ci.yml; }
# Renovate's bump of go.mod and of a go.sum below the root.
diff_gate_case_renovate() { diff_gate_pr renovate/go-deps app/renovate go.mod tools/lint/go.sum; }
# Dependabot's PR that changes bin/x beside go.mod: more than pins.
diff_gate_case_bot_bin() { diff_gate_pr dependabot/go_modules/golang.org/x/sys-0.30.0 app/dependabot go.mod bin/x; }
# A user's PR on a dependabot/ branch that changes only go.mod: no bot opened it.
diff_gate_case_user_dependabot() { diff_gate_pr dependabot/go_modules/golang.org/x/sys-0.30.0 octocat go.mod; }
# A fix: true story, with gh's list of merged PRs failing.
diff_gate_case_gh_fails() { diff_gate_case_fix_true; : > "${ROOT}/prs.fail"; }
# A story with neither fix: nor port: that changes bin/x.
diff_gate_case_neither() { diff_gate_planned s9; diff_gate_story_pr s9 bin/x; }

fx_gate_next_fix_true() { diff_gate_next_project; diff_gate_case_fix_true; diff_gate_next; }
fx_gate_release_fix_true() { diff_gate_patch diff_gate_case_fix_true; }
fx_gate_next_fix_main() { diff_gate_next_project; diff_gate_case_fix_main; diff_gate_next; }
fx_gate_release_fix_main() { diff_gate_patch diff_gate_case_fix_main; }
fx_gate_next_fix_main_docs() { diff_gate_next_project; diff_gate_case_fix_main_docs; diff_gate_next; }
fx_gate_release_fix_main_docs() { diff_gate_patch diff_gate_case_fix_main_docs; }
fx_gate_next_fix_main_long() { diff_gate_next_project; diff_gate_case_fix_main_long; diff_gate_next; }
fx_gate_release_fix_main_long() { diff_gate_patch diff_gate_case_fix_main_long; }
fx_gate_next_fix_x() { diff_gate_next_project; diff_gate_case_fix_x; diff_gate_next; }
fx_gate_release_fix_x() { diff_gate_patch diff_gate_case_fix_x; }
fx_gate_next_dependabot() { diff_gate_next_project; diff_gate_case_dependabot; diff_gate_next; }
fx_gate_release_dependabot() { diff_gate_patch diff_gate_case_dependabot; }
fx_gate_next_renovate() { diff_gate_next_project; diff_gate_case_renovate; diff_gate_next; }
fx_gate_release_renovate() { diff_gate_patch diff_gate_case_renovate; }
fx_gate_next_bot_bin() { diff_gate_next_project; diff_gate_case_bot_bin; diff_gate_next; }
fx_gate_release_bot_bin() { diff_gate_patch diff_gate_case_bot_bin; }
fx_gate_next_user_dependabot() { diff_gate_next_project; diff_gate_case_user_dependabot; diff_gate_next; }
fx_gate_release_user_dependabot() { diff_gate_patch diff_gate_case_user_dependabot; }
fx_gate_next_gh_fails() { diff_gate_next_project; diff_gate_case_gh_fails; diff_gate_next; }
fx_gate_release_gh_fails() { diff_gate_patch diff_gate_case_gh_fails; }
# merge --release of a patch over a story with neither fix: nor port:, with "" (every change a fix)
# cached for the tag's commit to main. release_retro reads the gate fresh, so the patch is refused.
fx_gate_release_cached_fresh() {
  diff_gate_patch diff_gate_case_neither
  diff_gate_plant "${P}/.swarm/gh-cache" '""' "$(git -C "${P}" rev-parse 'v1.2.0^{commit}')" "$(git -C "${P}" rev-parse HEAD)"
}

# --- The body: the patch gate's two _reader forms on the tree's binary alone.

# The body: _reader non-fix-change and _reader release-fixes on the tree's binary, with the SWARMDEV_
# frame set here and never through swarm.sh, whose frame starts awk. On the next project, a port: true
# story's PR changes bin/x and the one tests/ file its touches list, then a story with neither fix:
# nor port: changes bin/y. So each form reads gh's list and the port: true story's touches, and prints
# the one line for the second story; non-fix-change on a ref git cannot read exits 1 with its failed:
# line, and calls no gh. The gh stub, of sh's printf alone, names the own repo on repo view and lists
# the merged PRs on pr list. It goes first on the command's own PATH, past diff_run.sh's shim: a tree
# with no cmd/swarm/reader_nonfix.go runs true, so the calls would be the only difference. The command
# checks each answer itself and prints nothing, so the trees match; a wrong answer exits 1, which
# differs.
fx_reader_nonfix_body() {
  local p own n want
  diff_gate_next_project
  diff_gate_planned p1 'port: true' 'touches: [bin/x:f, tests/a_test.sh:case a]'; diff_gate_story_pr p1 bin/x tests/a_test.sh
  diff_gate_planned s9; diff_gate_story_pr s9 bin/y
  diff_gate_next
  FX_GH=""; FX_CALLS=(); FX_ENV=()
  if [[ ! -f "${TREE}/cmd/swarm/reader_nonfix.go" ]]; then FX_CMD=(true); return 0; fi
  own="$(diff_gate_own)"; n="$(grep -c '' "${ROOT}/prs")"
  want="$(git -C "${P}" rev-parse --short=7 HEAD) #${n} story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
  mkdir -p "${ROOT}/nf-bin"
  { printf '#!/bin/sh\nVIEW=%q PRS=%q\n' "{\"nameWithOwner\":\"${own}\"}" "$(diff_gate_prs_json)"
    cat <<'GH'
case "$1 $2" in
  "repo view") printf '%s\n' "${VIEW}"; exit 0 ;;
  "pr list") printf '%s\n' "${PRS}"; exit 0 ;;
esac
exit 1
GH
  } > "${ROOT}/nf-bin/gh"
  chmod +x "${ROOT}/nf-bin/gh"
  p="$(cd "${P}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1)
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" own="$3" want="$4" failed="$5" ex=":(exclude)docs/"; PATH="$2:${PATH}"
    out="$("${x}" _reader non-fix-change "" - 30 "${own}" refs/tags/v1.2.0 origin/main -- "${ex}" 2> /dev/null)" &&
      [[ "${out}" == "${want}" ]] || exit 1
    out="$("${x}" _reader release-fixes "" - 30 v1.2.0 main -- "${ex}" 2> /dev/null)" && [[ "${out}" == "${want}" ]] || exit 1
    out="$("${x}" _reader non-fix-change "" - 30 "${own}" refs/tags/v1.2.0 no-such-ref -- "${ex}" 2> /dev/null)"; rc=$?
    [[ ${rc} -eq 1 && "${out}" == "${failed}" ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/nf-bin" "${own}" "${want}" "failed: non_fix_change: git cannot read the commit 'no-such-ref'")
}
