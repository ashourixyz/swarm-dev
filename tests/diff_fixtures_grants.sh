# shellcheck shell=bash
# diff_fixtures_grants.sh — tests/speed_run.sh's fixtures for swarm.sh grants <PR URL>: the same command
# on both trees, against a gh stub, on a PR that touches one path. Each PR is listed by story s, under
# epic e, under agreed HLD a, which grants merge: the tree prints HLD a and merge when the PR is under
# it, and held: <why> when a protected path (protected_paths) or another rule puts it under no HLD.
# In the plugin's own repo (plugin_repo, read from the tree's own .claude-plugin/plugin.json): one PR
# per protected entry, one in another letter case, and paths that only look like one. In a foreign repo
# (o/r): an own-repo directory and .github/. With a plugin.json that names no repository, so
# plugin_repo cannot answer: an own-repo directory in o/r, held as protected_paths fails closed.
# Then the board PRs that plan an HLD (internal/merge's PlanHLD and PlanRides), the money holds (a
# costs: money story, and a board PR whose diff changes a costs: line) and the PRs no story lists.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034,SC2153 # speed_run.sh reads the FX_ settings, and sets ROOT and TREE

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

# The speed line's PR: a code file and story s's own file in the plugin's repo, so grants also reads
# the story at the head. Under HLD a.
fx_grants_paths() {
  local own; own="$(grants_own)"
  grants_listed "${own}" bin/x.sh
  grants_pr "${own}" 7 modified:bin/x.sh modified:docs/stories/s.md
  grants_item "$(grants_at "${own}" docs/stories/s.md)" "status: review" "epic: e" "prs: https://github.com/${own}/pull/7"
}

# GRANTS_MOVED: a head the body pins that is not the PR's, so _reader pr-hld finds the head moved.
GRANTS_MOVED=2222222222222222222222222222222222222222
