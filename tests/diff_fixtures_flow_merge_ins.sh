# shellcheck shell=bash
# diff_fixtures_flow_merge_ins.sh — tests/diff_run.sh's fixtures for flow's merge_ins section:
# fx_flow_merge_ins runs it through swarm.sh flow over flow_rows_scene, fx_flow_merge_ins_body runs it
# alone through flow_body over the same repos and gh answers, and fx_flow_merge_ins_fails makes it
# raise under flow's runner. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# mi_git <dir> <date> <git args>... — git in <dir>, with no user config, a fixed author and both dates
# pinned to <date>, so each commit, and so each sha, is the same on each tree.
mi_git() {
  local dir="$1" when="$2"; shift 2
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t \
    GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_AUTHOR_DATE="${when}" GIT_COMMITTER_DATE="${when}" \
    git -C "${dir}" -c commit.gpgsign=false "$@"
}

# mi_write <dir> <text> <path>... — write <text> to each path under <dir>, making its folders.
mi_write() {
  local dir="$1" text="$2" p; shift 2
  for p in "$@"; do mkdir -p "$(dirname "${dir}/${p}")"; echo "${text}" > "${dir}/${p}"; done
}

# mi_commits <n> <merge-in> [<sha> <headline>]... — PR n's commits as gh api's slurped pages: the
# merge-in's first parent, the merge-in with its headline and a body, then each sha given with its
# headline, from ${ROOT}/mi-src.
mi_commits() {
  local n="$1" m="$2" S="${ROOT}/mi-src" out; shift 2
  out="$(mi_commit "$(git -C "${S}" rev-parse "${m}^1")" c),"
  out+="$(mi_commit "$(git -C "${S}" rev-parse "${m}")" "$(git -C "${S}" log -1 --format=%s "${m}")\\n\\nbody")"
  while [[ $# -gt 0 ]]; do out+=",$(mi_commit "$1" "$2")"; shift 2; done
  printf '[[%s]]\n' "${out}" > "${ROOT}/mi/commits-${n}"
}

# mi_commit <sha> <message> — one commit as gh api lists it, its message as JSON text.
mi_commit() {
  printf '{"sha":"%s","commit":{"message":"%s"}}' "$1" "$2"
}

# mi_pull <n> <slug> <merged at> — PR n's REST answer: merged into main from story/<slug>, so the
# cache keeps it and its commits.
mi_pull() {
  printf '{"state":"closed","merged_at":"%s","updated_at":"%s","head":{"ref":"story/%s"},"base":{"ref":"main"}}\n' \
    "$3" "$3" "$2" > "${ROOT}/mi/pull-$1"
}

# mi_scene — flow_rows_scene's project, whose origin is github.com/o/r, read from the bare
# ${ROOT}/r.git, and the fork ${ROOT}/s2, whose origin is github.com/fork/r. ${ROOT}/bin/gh-mi answers
# merge_ins' own gh calls from files under ${ROOT}/mi. Each window PR merged main in:
#   #1 alpha   changed f, as main did: its merge-in conflicts on f
#   #2 beta    changed b alone: its merge-in merged clean while behind; outcomes counts 2 merge-ins
#              where gh lists 1
#   #3 gamma   branched from main's tip: its merge-in (made by hand) brought nothing
#   #4 delta   gh cannot read its PR
#   #5 long    behind, its merge-in only in origin's refs/pull/5/head, so it is fetched
#   #11 omega  a story of s2: its merge-in is not there, and s2's origin is not the PR's repo, so it
#              is not fetched; gh gives an option as its second merge-in's sha
#   #12 psi    changed docs/reference-logs.md, as main did: a conflict on a reference doc
# mi_merges gives the main_merges each PR's row counts.
mi_scene() {
  local P="${ROOT}/proj" S="${ROOT}/mi-src" F="${ROOT}/s2" L="${OUTCOMES_LONG}" b
  mkdir -p "${ROOT}/mi" "${S}" "${F}"
  flow_rows_scene "${ROOT}/bin/gh-mi"
  mi_git "${S}" 2026-10-20T08:00:00Z init -q -b main
  mi_write "${S}" a f docs/reference-logs.md
  mi_git "${S}" 2026-10-20T08:00:00Z add -A
  mi_git "${S}" 2026-10-20T08:00:00Z commit -qm base
  for b in alpha beta "${L}" psi; do mi_git "${S}" 2026-10-20T09:00:00Z branch "story/${b}"; done
  mi_git "${S}" 2026-10-21T08:00:00Z checkout -q story/alpha
  mi_write "${S}" c f; mi_git "${S}" 2026-10-21T08:00:00Z commit -qam c
  mi_git "${S}" 2026-10-21T09:00:00Z checkout -q story/beta
  mi_write "${S}" b b; mi_git "${S}" 2026-10-21T09:00:00Z add b; mi_git "${S}" 2026-10-21T09:00:00Z commit -qm b
  mi_git "${S}" 2026-10-21T10:00:00Z checkout -q "story/${L}"
  mi_write "${S}" l l; mi_git "${S}" 2026-10-21T10:00:00Z add l; mi_git "${S}" 2026-10-21T10:00:00Z commit -qm l
  mi_git "${S}" 2026-10-21T11:00:00Z checkout -q story/psi
  mi_write "${S}" p docs/reference-logs.md; mi_git "${S}" 2026-10-21T11:00:00Z commit -qam p
  mi_git "${S}" 2026-10-22T08:00:00Z checkout -q main
  mi_write "${S}" m f docs/reference-logs.md; mi_git "${S}" 2026-10-22T08:00:00Z commit -qam "main moves"
  mi_git "${S}" 2026-10-22T09:00:00Z checkout -qb story/gamma
  mi_write "${S}" g g; mi_git "${S}" 2026-10-22T09:00:00Z add g; mi_git "${S}" 2026-10-22T09:00:00Z commit -qm g
  mi_git "${S}" 2026-10-22T10:00:00Z update-ref refs/heads/story/gamma \
    "$(mi_git "${S}" 2026-10-22T10:00:00Z commit-tree 'story/gamma^{tree}' -p story/gamma -p main -m 'Merge origin/main into story/gamma')"
  mi_git "${S}" 2026-10-23T08:00:00Z checkout -q story/alpha
  mi_git "${S}" 2026-10-23T08:00:00Z merge -q main > /dev/null 2>&1 || true
  mi_write "${S}" cm f; mi_git "${S}" 2026-10-23T08:00:00Z commit -qam "Merge branch 'main' into story/alpha"
  mi_git "${S}" 2026-10-23T09:00:00Z checkout -q story/beta
  mi_git "${S}" 2026-10-23T09:00:00Z merge -q -m "Merge remote-tracking branch 'origin/main' into story/beta" main
  mi_git "${S}" 2026-10-23T10:00:00Z checkout -q "story/${L}"
  mi_git "${S}" 2026-10-23T10:00:00Z merge -q -m "Merge branch 'main' into story/${L}" main
  mi_git "${S}" 2026-10-23T11:00:00Z checkout -q story/psi
  mi_git "${S}" 2026-10-23T11:00:00Z merge -q main > /dev/null 2>&1 || true
  mi_write "${S}" pm docs/reference-logs.md; mi_git "${S}" 2026-10-23T11:00:00Z commit -qam "Merge branch 'main' into story/psi"
  mi_git "${S}" 2026-10-23T12:00:00Z checkout -q main

  # origin: the source, with long's merge-in under refs/pull/5/head alone; the project fetches the
  # branches, so it lacks that one.
  git clone -q --bare "${S}" "${ROOT}/r.git"
  git -C "${ROOT}/r.git" update-ref refs/pull/5/head "story/${L}"
  git -C "${ROOT}/r.git" update-ref -d "refs/heads/story/${L}"
  mi_git "${P}" 2026-11-01T08:00:00Z remote add origin https://github.com/o/r.git
  mi_git "${P}" 2026-11-01T08:00:00Z config "url.${ROOT}/r.git.insteadOf" https://github.com/o/r.git
  mi_git "${P}" 2026-11-01T08:00:00Z fetch -q origin
  mi_git "${F}" 2026-10-20T08:00:00Z init -q -b main
  mi_git "${F}" 2026-10-20T08:00:00Z commit -q --allow-empty -m fork
  mi_git "${F}" 2026-10-20T08:00:00Z remote add origin https://github.com/fork/r.git
  outcomes_story omega ready "kind: code" "epic: all" "repo: s2"
  outcomes_git 2026-11-11T09:00:00Z commit -qam "Move omega to s2"

  mi_pull 1 alpha 2026-11-02T15:00:00Z; mi_commits 1 story/alpha
  mi_pull 2 beta 2026-11-05T10:00:00Z; mi_commits 2 story/beta
  mi_pull 3 gamma 2026-11-07T12:00:00Z; mi_commits 3 story/gamma
  mi_pull 5 "${L}" 2026-11-17T10:00:00Z; mi_commits 5 "story/${L}"
  mi_pull 11 omega 2026-11-12T11:00:00Z
  mi_commits 11 story/alpha --output=x "Merge origin/main into story/omega"
  mi_pull 12 psi 2026-11-13T11:00:00Z; mi_commits 12 story/psi

  # merge_ins' calls; gh-rows hands each one here.
  { echo '#!/bin/sh'; echo "G='${ROOT}/mi'"; cat <<'MI_STUB'; } > "${ROOT}/bin/gh-mi"
case "$*" in
"api repos/o/r/pulls/4") echo 'HTTP 404: Not Found' >&2; exit 1 ;;
"api repos/o/r/pulls/"*) cat "$G/pull-${2##*/}" ;;
"api --paginate --slurp repos/o/r/pulls/"*"/commits?per_page=100") cat "$G/commits-$(echo "$4" | cut -d/ -f5)" ;;
*) echo 'error connecting to api.github.com' >&2; exit 1 ;;
esac
MI_STUB
  chmod +x "${ROOT}/bin/gh-mi"
}

# mi_merges <slug> — the main_merges mi_scene's rows count for its PR.
mi_merges() {
  case "$1" in beta|omega) echo 2 ;; *) echo 1 ;; esac
}

# mi_calls — FX_CALLS's merge_ins calls, after what the fixture already names: a PR's read, the read
# gh cannot answer, and a PR's commits.
mi_calls() {
  FX_CALLS+=("gh api repos/o/r/pulls/1" "gh api repos/o/r/pulls/4"
    "gh api --paginate --slurp repos/o/r/pulls/12/commits\\\\?per_page=100")
}

# flow's merge_ins over mi_scene, its rows from outcomes. FX_GH sets each story PR's main_merges to
# mi_merges' count, as outcomes' stub counts none past alpha's, and hands the rest to gh-rows.
fx_flow_merge_ins() {
  local slug
  mi_scene
  mi_calls
  # shellcheck disable=SC2016 # the stub's own shell and awk expand these
  { echo '#!/bin/sh'; echo "ROWS='${ROOT}/bin/gh-rows'"
    printf '%s\n' 'case "$1 $2 $3 $4" in' "'pr list --head story/'*)" '  case "${4#story/}" in'
    for slug in alpha beta gamma delta "${OUTCOMES_LONG}" omega psi; do
      printf "    '%s') m=%s ;;\n" "${slug}" "$(mi_merges "${slug}")"
    done
    printf '%s\n' '    *) exec "$ROWS" "$@" ;;' '  esac' \
      '  "$ROWS" "$@" | awk -F "\t" -v OFS="\t" -v m="$m" '"'"'{ $5 = m; print }'"'"'' \
      '  exit 0 ;;' 'esac' 'exec "$ROWS" "$@"'
  } > "${ROOT}/bin/gh-mi-rows"
  chmod +x "${ROOT}/bin/gh-mi-rows"
  FX_GH="${ROOT}/bin/gh-mi-rows"
  FX_ENV+=(SWARM_FLOW_SECTIONS=merge_ins)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# merge_ins alone, over the same repos and gh answers, with the rows flow builds for it in SWARM_ROWS
# and each slug's repo in SWARM_REPO_DIRS: every PR in the project but omega's, in s2, and sigma's
# (#13), whose repo flow could not resolve. It runs no outcomes, so it makes no pr list call.
fx_flow_merge_ins_body() {
  local t=$'\t' u="${OUTCOMES_PR}" P="${ROOT}/proj" L="${OUTCOMES_LONG}"
  mi_scene
  FX_CALLS=()
  mi_calls
  FX_ENV+=("SWARM_ROWS=date${t}epic${t}pr${t}pr_state${t}merged_at${t}main_merges${t}slug
2026-11-02${t}e1${t}${u}/1${t}MERGED${t}2026-11-02T15:00:00Z${t}1${t}alpha
2026-11-04${t}e1${t}${u}/2${t}MERGED${t}2026-11-05T10:00:00Z${t}2${t}beta
2026-11-07${t}e2${t}${u}/3${t}MERGED${t}2026-11-07T12:00:00Z${t}1${t}gamma
2026-11-16${t}e2${t}${u}/4${t}MERGED${t}2026-11-08T15:00:00Z${t}1${t}delta
2026-11-16${t}e2${t}${u}/5${t}MERGED${t}2026-11-17T10:00:00Z${t}1${t}${L}
2026-11-12${t}all${t}${u}/11${t}MERGED${t}2026-11-12T11:00:00Z${t}2${t}omega
2026-11-13${t}all${t}${u}/12${t}MERGED${t}2026-11-13T11:00:00Z${t}1${t}psi
2026-11-14${t}all${t}${u}/13${t}MERGED${t}2026-11-14T11:00:00Z${t}1${t}sigma"
    "SWARM_REPO_DIRS=alpha${t}${P}
beta${t}${P}
gamma${t}${P}
delta${t}${P}
${L}${t}${P}
omega${t}${ROOT}/s2
psi${t}${P}
sigma${t}!no repo at ${ROOT}/sigma")
  flow_body merge_ins "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}

# A failing section through flow's runner: the window's one merged row has main_merges ², which
# str.isdigit takes and int() refuses. Both trees print `## merge_ins` and `error: merge_ins: invalid
# literal for int() with base 10: '²'` on stdout and exit 1; the Python base also prints a traceback on
# stderr.
fx_flow_merge_ins_fails() {
  diff_empty_project
  local t=$'\t'
  FX_ENV=(TZ=UTC "SWARM_ROWS=date${t}epic${t}pr${t}pr_state${t}merged_at${t}main_merges${t}slug
2026-11-12${t}alpha${t}https://github.com/o/r/pull/1${t}MERGED${t}2026-11-12T11:00:00Z${t}²${t}alpha
2026-11-13${t}beta${t}https://github.com/o/r/pull/2${t}OPEN${t}${t}0${t}beta")
  flow_runner merge_ins -- 2026-11-01 2026-11-19
}
