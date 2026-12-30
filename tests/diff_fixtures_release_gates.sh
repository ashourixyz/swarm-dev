# shellcheck shell=bash
# diff_fixtures_release_gates.sh — tests/speed_run.sh's fixtures for the release gates in the plugin's
# own repo: merge --release's docs gate on a change only to the Go tree; the patch gate's tests-only
# and port: true changes, fix: true stories, fix-main builds and their decoys, fix: x, dependency
# bots' bumps and their decoys and a failing gh, through next and merge --release; next on an answer
# the patch gate's non-fix cache already holds; merge --release, which reads past that cache; and the
# gate's two _reader forms run on the tree's binary alone, for tests/nopy_list.txt. The
# own-repo rules fire only when the repo gh names is the tree under
# test's plugin_repo (its plugin.json's repository), so every fixture's gh stub names that repo, read
# from ${TREE}. Each commit a fixture makes has a fixed author, committer and date, so both trees'
# runs see the same SHAs. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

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
# Its report reads get SWARM_REPORT_SECONDS=240, under speed_run.sh's 300 s timeout: at the default
# 30 s a loaded machine cuts the last read (the open-PR list) on one side and not the other, which
# reads as a difference between the trees.
diff_gate_next() {
  git push -q --tags origin HEAD:main; git fetch -q origin; git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"; FX_ENV=("SWARM_GH_CACHE=${ROOT}/gh-cache" SWARM_REPORT_SECONDS=240)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# DIFF_GATE_RULE: the rule version (NonFixRule in internal/release/nonfix_rules.go) the planted non-fix caches are
# filed under. It is fixed, so no fixture reads a tree's source. A PR that bumps the rule changes the
# output of every fixture that plants one on purpose: its tree no longer reads the old rule's answer.
DIFF_GATE_RULE=5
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
# diff_gate_release — the release PR, after merge_fixture.sh's release_pr: 1.2.0 to 1.3.0; and the command, merge --release on it.
diff_gate_release() {
  mkdir -p "${P}/docs/stories"; release_pr; echo "{\"nameWithOwner\":\"$(diff_gate_own)\"}" > "${FX}/origin"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" merge --release "${DIFF_GATE_URL}")
}

# --- The patch gate's other cases, each through next and merge --release. A case
# builds its PRs on whichever project the fixture made first.

# A fix: true story, with a # comment after the value, which the read cuts off.
diff_gate_case_fix_true() { diff_gate_planned f1 'fix: true  # the base went red'; diff_gate_story_pr f1 bin/x; }

fx_gate_next_fix_true() { diff_gate_next_project; diff_gate_case_fix_true; diff_gate_next; }
