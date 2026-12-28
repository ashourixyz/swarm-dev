# shellcheck shell=bash
# diff_fixtures_grants.sh — tests/diff_run.sh's fixtures for swarm.sh grants <PR URL>: the same command
# on both trees, against a gh stub, on a PR that touches one path. Each PR is listed by story s, under
# epic e, under agreed HLD a, which grants merge: the tree prints HLD a and merge when the PR is under
# it, and held: <why> when a protected path (protected_paths) or another rule puts it under no HLD.
# In the plugin's own repo (plugin_repo, read from the tree's own .claude-plugin/plugin.json): one PR
# per protected entry, one in another letter case, and paths that only look like one. In a foreign repo
# (o/r): an own-repo directory and .github/. With a plugin.json that names no repository, so
# plugin_repo cannot answer: an own-repo directory in o/r, held as protected_paths fails closed.
# Then the board PRs that plan an HLD (internal/merge's PlanHLD and PlanRides), the money holds (a
# costs: money story, and a board PR whose diff changes a costs: line) and the PRs no story lists.
# fx_grants_body, last, runs the grants entry and the _reader pr-hld form on the tree's binary alone,
# for tests/nopy_list.txt.
# diff_fixtures_go_paths.sh keeps its own grants fixture (fx_go_paths_grants) on merge_fixture.sh's
# project. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034,SC2153 # diff_run.sh reads the FX_ settings, and sets ROOT and TREE

# GRANTS_HEAD: every PR's head SHA. GRANTS_PLANNED: the date a plan PR's head sets as planned:, fixed,
# since the plan check reads only its form.
GRANTS_HEAD=1111111111111111111111111111111111111111
GRANTS_PLANNED=2026-01-02

# grants_item <file> <front-matter line>... — a board item with that front matter and a title.
grants_item() {
  local f="$1" t; t="$(basename "$1" .md)"; shift
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${t}"; } > "${f}"
}

# grants_project <repo> — the project under ${ROOT}/proj, its board in docs/ and its origin <repo>,
# with HLD a (agreed, grants merge) over epic e, and the gh stub as FX_GH. The stub answers repo view
# with <repo>, pr view <n> from ${FX}/pr.<n>, pr diff <n> from ${FX}/diff.<n> or with nothing, and an api call from ${FX}/<its repos/ path, / and ? as
# _>, else a 404, so a call is answered by what it asks for, never by its order.
grants_project() {
  P="${ROOT}/proj"; FX="${ROOT}/fx"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/hld" "${P}/docs/epics" "${P}/docs/stories" "${FX}" "${ROOT}/bin"
  git -C "${P}" init -q; git -C "${P}" remote add origin "https://github.com/$1.git"
  echo "{\"nameWithOwner\":\"$1\"}" > "${FX}/origin"
  printf '#!/usr/bin/env bash\nFX="%s"\n' "${FX}" > "${ROOT}/bin/gh"
  cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in
  "repo view") cat "${FX}/origin" ;;
  "pr view") cat "${FX}/pr.$3" ;;
  "pr diff") [ ! -e "${FX}/diff.$3" ] || cat "${FX}/diff.$3" ;;
  *) p=""; for a in "$@"; do case "${a}" in repos/*|/repos/*) p="${a#/}" ;; esac; done
     p="${p//\//_}"; p="${p//\?/_}"
     if [ -n "${p}" ] && [ -e "${FX}/${p}" ]; then cat "${FX}/${p}"; else echo "gh: Not Found (HTTP 404)" >&2; exit 1; fi ;;
esac
STUB
  chmod +x "${ROOT}/bin/gh"
  grants_item "${P}/docs/hld/a.md" "title: A" "status: agreed" "grants: [merge]"
  grants_item "${P}/docs/epics/e.md" "status: active" "hld: a"
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"; FX_CALLS=("gh pr view")
}

# grants_pr <repo> <n> <status>:<path>... — PR #<n> of <repo> at GRANTS_HEAD changes those files, and
# the command is the tree's swarm.sh grants on it.
grants_pr() {
  local repo="$1" n="$2" l="" f; shift 2
  for f in "$@"; do l+="${l:+,}{\"filename\":\"${f#*:}\",\"status\":\"${f%%:*}\"}"; done
  echo "{\"headRefOid\":\"${GRANTS_HEAD}\",\"changedFiles\":$#,\"baseRefName\":\"main\"}" > "${FX}/pr.${n}"
  echo "[${l}]" > "${FX}/repos_${repo//\//_}_pulls_${n}_files_per_page=100"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" grants "https://github.com/${repo}/pull/${n}")
}

# grants_at <repo> <path> — the file the stub answers for <path> at the PR's head.
grants_at() { local p="$2"; echo "${FX}/repos_${1//\//_}_contents_${p//\//_}_ref=${GRANTS_HEAD}"; }

# grants_own — the plugin's own repo: the tree's plugin.json repository, in lower case, as plugin_repo
# reads it.
grants_own() {
  python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' \
    < "${TREE}/.claude-plugin/plugin.json"
}

# grants_listed <repo> <path> — a project in <repo> where story s lists PR #7 of <repo>, which changes
# <path>.
grants_listed() {
  grants_project "$1"
  grants_item "${P}/docs/stories/s.md" "status: review" "epic: e" "prs: https://github.com/$1/pull/7"
  grants_pr "$1" 7 "modified:$2"
}

# grants_in_own <path> — grants_listed in the plugin's own repo.
grants_in_own() { grants_listed "$(grants_own)" "$1"; }

# The protected entries in the plugin's own repo: each PR is held.
fx_grants_claude() { grants_in_own .claude/settings.json; }
fx_grants_github() { grants_in_own .github/workflows/ci.yml; }
fx_grants_hooks() { grants_in_own hooks/x.sh; }
fx_grants_makefile() { grants_in_own Makefile; }
fx_grants_gnumakefile() { grants_in_own GNUmakefile; }
fx_grants_makefile_lower() { grants_in_own makefile; }
fx_grants_guard() { grants_in_own internal/guard/x.go; }
fx_grants_merge() { grants_in_own internal/merge/x.go; }
fx_grants_release() { grants_in_own internal/release/x.go; }
fx_grants_agentenv() { grants_in_own internal/agentenv/x.go; }
fx_grants_layers() { grants_in_own internal/layers/x.go; }
fx_grants_plugin() { grants_in_own .claude-plugin/marketplace.json; }
# grants reads the paths in their case (the merge hold reads any case): Hooks/ is not hooks/, so HLD a.
fx_grants_hooks_case() { grants_in_own Hooks/x.sh; }
# Paths that only look like a protected entry: each PR is under HLD a.
fx_grants_guardian() { grants_in_own internal/guardian/x; }
fx_grants_layersx() { grants_in_own internal/layersx/y; }
fx_grants_sub_makefile() { grants_in_own sub/Makefile; }
fx_grants_docs_hooks() { grants_in_own docs/hooks/x; }
# The speed line's PR: a code file and story s's own file in the plugin's repo, so grants also reads
# the story at the head. Under HLD a.
fx_grants_paths() {
  local own; own="$(grants_own)"
  grants_listed "${own}" bin/x.sh
  grants_pr "${own}" 7 modified:bin/x.sh modified:docs/stories/s.md
  grants_item "$(grants_at "${own}" docs/stories/s.md)" "status: review" "epic: e" "prs: https://github.com/${own}/pull/7"
}

# In a foreign repo an own-repo directory is no one's, so HLD a; .github/ is held there too.
fx_grants_foreign_own_dir() { grants_listed o/r internal/merge/x.go; }
fx_grants_foreign_github() { grants_listed o/r .github/workflows/ci.yml; }

# grants_tree_bin — the swarm binary the tree's swarm.sh runs: binary_path's answer, which builds it in
# a git checkout, with SWARMDEV_BIN dropped there, as diff_run.sh passes it only to a tree with no .git.
# A tree with no bin/lib/binary.sh (v0.31.2, the stage run's) has no binary: it prints nothing.
grants_tree_bin() (
  [[ -f "${TREE}/bin/lib/binary.sh" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN
  # shellcheck source=bin/lib/binary.sh disable=SC1091 # the tree under test's copy
  . "${TREE}/bin/lib/binary.sh"
  binary_path "${TREE}"
)

# With a plugin.json that names no repository, plugin_repo cannot answer, so internal/merge/ in o/r is
# held (fails closed). The command runs from ${ROOT}/plugin, whose bin/ links to the tree's and
# whose plugin.json is that one, fixed, so a release PR's version bump changes nothing here. The binary
# is the tree's own (grants_tree_bin), since the copy has no source to build one from.
fx_grants_norepo_own_dir() {
  local bin
  grants_listed o/r internal/merge/x.go
  mkdir -p "${ROOT}/plugin/.claude-plugin"
  ln -s "${TREE}/bin" "${ROOT}/plugin/bin"
  echo '{"name":"swarm-dev","version":"0.0.0"}' > "${ROOT}/plugin/.claude-plugin/plugin.json"
  bin="$(grants_tree_bin)"
  FX_ENV=("SWARMDEV_BIN=${bin}")
  FX_CMD=(bash "${ROOT}/plugin/bin/swarm.sh" grants https://github.com/o/r/pull/7)
}

# grants_hld <file> <front-matter line>... — an HLD whose last section, ## Epics, holds ${EPICS}.
grants_hld() {
  local f="$1"; shift
  { echo ---; printf '%s\n' "$@"; echo ---
    printf '\n# Plan\n\n## Design\nthe design\n\n## Epics\n%s' "${EPICS:-}"; } > "${f}"
}

# grants_plan <grants> <epic status> — the board PR #8 of o/r that plans HLD plan (agreed, grants:
# <grants>, not yet planned): it adds epic p-one (hld: plan, <epic status>) and sets plan's planned:
# and its ## Epics link, at the head. No story lists it.
grants_plan() {
  local at
  grants_project o/r
  grants_hld "${P}/docs/hld/plan.md" "title: Plan" "status: agreed" "grants: $1"
  grants_pr o/r 8 added:docs/epics/p-one.md modified:docs/hld/plan.md
  grants_item "$(grants_at o/r docs/epics/p-one.md)" "status: $2" "hld: plan"
  at="$(grants_at o/r docs/hld/plan.md)"
  EPICS=$'- [p-one](../epics/p-one.md)\n' grants_hld "${at}" "title: Plan" "status: agreed" "planned: ${GRANTS_PLANNED}" "grants: $1"
}

# A plan PR whose epic is a draft, under an HLD without the epics grant: under plan, so plan and merge.
fx_grants_plan() { grants_plan '[merge]' draft; }
# An active epic under the epics grant: plan, epics and merge.
fx_grants_plan_epics_grant() { grants_plan '[epics, merge]' active; }
# An active epic without the epics grant waits on the user's /epic: held.
fx_grants_plan_active_epic() { grants_plan '[merge]' active; }
# The head changes the HLD's text above ## Epics, which the plan check compares with the board's: held.
fx_grants_plan_text() {
  grants_plan '[merge]' draft
  perl -pi -e 's/^the design$/another design/' "$(grants_at o/r docs/hld/plan.md)"
}
# The head has two planned: lines: held.
fx_grants_plan_two_planned() {
  grants_plan '[merge]' draft
  perl -ni -e 'print; print if /^planned:/' "$(grants_at o/r docs/hld/plan.md)"
}
# The plan PR also deletes epic old, which the board has (no HLD over it): a plan PR only adds epics,
# so held.
fx_grants_plan_deletes_epic() {
  grants_plan '[merge]' draft
  grants_item "${P}/docs/epics/old.md" "status: active"
  grants_pr o/r 8 added:docs/epics/p-one.md removed:docs/epics/old.md modified:docs/hld/plan.md
}
# Story s, under HLD a, lists a PR that changes code and HLD a's own file, which is no plan: held.
fx_grants_hld_no_plan() {
  grants_listed o/r bin/x.sh
  grants_pr o/r 7 modified:bin/x.sh modified:docs/hld/a.md
}
# No story lists PR #9, which changes story s's file and code outside the board: held.
fx_grants_unlisted() {
  grants_project o/r
  grants_item "${P}/docs/stories/s.md" "status: ready" "epic: e"
  grants_pr o/r 9 modified:docs/stories/s.md modified:bin/x.sh
  grants_item "$(grants_at o/r docs/stories/s.md)" "status: ready" "epic: e"
}
# Story s, under HLD a, has costs: money and lists PR #7: held by the money hold, as merge holds it.
fx_grants_money() {
  grants_listed o/r bin/x.sh
  grants_item "${P}/docs/stories/s.md" "status: review" "epic: e" "costs: money" "prs: https://github.com/o/r/pull/7"
}
# No story lists board PR #9, which changes story s's file (under a) at the head, and its diff
# changes s's costs: line: held by merge's --board hold.
fx_grants_costs_line() {
  grants_project o/r
  grants_item "${P}/docs/stories/s.md" "status: ready" "epic: e" "costs: none"
  grants_pr o/r 9 modified:docs/stories/s.md
  grants_item "$(grants_at o/r docs/stories/s.md)" "status: ready" "epic: e" "costs: money"
  printf '%s\n' "diff --git a/docs/stories/s.md b/docs/stories/s.md" "--- a/docs/stories/s.md" "+++ b/docs/stories/s.md" \
    "@@ -1,4 +1,4 @@" " ---" " status: ready" " epic: e" "-costs: none" "+costs: money" > "${FX}/diff.9"
}
# A PR in x/y, outside the board's repo, that no story lists: held, its files unread.
fx_grants_other_repo() {
  grants_project o/r
  grants_pr x/y 7 modified:bin/x.sh
  FX_CALLS=("gh repo view")
}

# GRANTS_MOVED: a head the body pins that is not the PR's, so _reader pr-hld finds the head moved.
GRANTS_MOVED=2222222222222222222222222222222222222222

# The body: on the tree's binary alone, with the SWARMDEV_ frame set here and never through swarm.sh,
# whose frame starts awk. Story s lists PR #7 of o/r, which changes bin/x.sh and s's own file, read at
# the head too, so grants on the PR, grants on story s and _reader pr-hld at the PR's head and base
# each give HLD a, which grants merge; pinned at GRANTS_MOVED, pr-hld prints the PR's head and base
# and exits 3. The gh stub goes first on the command's own PATH, past diff_run.sh's shim: a tree with
# no grants entry prints the two lines itself, so the calls would be the only difference. The command
# checks each answer itself, then prints the first, whose HLD's path FX_EXPECT names; a wrong answer
# exits 1, which differs.
fx_grants_body() {
  local p
  grants_listed o/r bin/x.sh
  grants_pr o/r 7 modified:bin/x.sh modified:docs/stories/s.md
  grants_item "$(grants_at o/r docs/stories/s.md)" "status: review" "epic: e" "prs: https://github.com/o/r/pull/7"
  echo '{"files":[{"filename":"bin/x.sh","status":"modified"},{"filename":"docs/stories/s.md","status":"modified"}]}' \
    > "${FX}/repos_o_r_compare_main...${GRANTS_HEAD}"
  FX_CALLS=()
  FX_EXPECT="<root>/proj/docs/hld/a.md"
  if ! tree_runs "${TREE}" grants; then FX_CMD=(printf '%s\n' "${FX_EXPECT}" merge); return 0; fi
  p="$(cd "${P}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1)
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" b="$3/hld/a.md" u=https://github.com/o/r/pull/7 n="$6"; PATH="$2:${PATH}"
    got="$("${x}" grants "${u}" 2> /dev/null)" && [[ "${got}" == "${b}${n}merge" ]] &&
    [[ "$("${x}" grants s 2> /dev/null)" == "${b}${n}merge" ]] &&
    [[ "$("${x}" _reader pr-hld "${u}" "$4" main 2> /dev/null)" == "${b}" ]] || exit 1
    out="$("${x}" _reader pr-hld "${u}" "$5" main 2> /dev/null)"; rc=$?
    [[ ${rc} -eq 3 && "${out}" == "$4 main" ]] || exit 1
    printf "%s\n" "${got}"' _ "$(grants_tree_bin)" "${ROOT}/bin" "${p}/docs" "${GRANTS_HEAD}" "${GRANTS_MOVED}" $'\n')
}
