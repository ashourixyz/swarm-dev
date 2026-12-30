# shellcheck shell=bash
# diff_fixtures_reconcile.sh — tests/speed_run.sh's fixtures for swarm.sh reconcile (bin/lib/board.sh).
# Each runs the command on a project with an upstream, ${ROOT}/origin.git, so the run compares its
# output, its exit, its gh and herdr calls, and what it left of the board, .swarm/ (the items' state and
# events.tsv), the story worktrees under ${ROOT}/proj-wt/ and the origin's branches.
# gh is a stub that prints the answers a fixture wrote (rcn_answer) and fails any other call, so a PR with
# no answer is one gh cannot read.
# The items' review state is written as swarm.sh review leaves it, so no build step runs swarm.sh.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. bw_item is diff_fixtures_board_writers.sh's.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

RCN_URL="https://github.com/o/r/pull"

# rcn_project <story>... — ${ROOT}/proj, its docs/ board committed with these ready stories and pushed to
# ${ROOT}/origin.git's main, with the gh stub, and swarm.sh reconcile as the command.
rcn_project() {
  local p="${ROOT}/proj" s
  diff_gate_git_env
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/docs/epics" "${p}/.swarm/board-state/stories" \
    "${p}/.swarm/board-state/epics" "${ROOT}/answers"
  : > "${p}/.claude/swarm/config"; echo .swarm/ > "${p}/.gitignore"; echo '# Stories' > "${p}/docs/stories/README.md"
  for s in "$@"; do bw_item "${p}/docs/stories" "${s}" "status: ready" "kind: code"; done
  git init -q --bare -b main "${ROOT}/origin.git"
  git -C "${p}" init -q -b main; git -C "${p}" remote add origin "${ROOT}/origin.git"
  git -C "${p}" add -A; git -C "${p}" commit -q -m board; git -C "${p}" push -q -u origin main
  rcn_gh
  FX_CWD="${p}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" reconcile)
}

# rcn_gh — the gh stub: each read prints its file under ${ROOT}/answers and exits with <file>.rc's code
# (0 with none); one with no file fails.
rcn_gh() {
  printf '#!/bin/sh\nA="%s/answers"\n' "${ROOT}" > "${ROOT}/gh"
  cat >> "${ROOT}/gh" <<'STUB'
case "$1 $2" in
  "pr view") f="view ${3#https://github.com/}" ;;
  "repo view") echo o/r; exit 0 ;;
  "api graphql") f="graphql $(printf '%s\n' "$4" | sed -n 's/.*, name: "\([^"]*\)").*/\1/p')" ;;
  "api --paginate") f="${3%%\?*}" ;;
  "api "*) f="$2" ;;
  *) f="$*" ;;
esac
f="$A/$(printf '%s' "$f" | tr '/ ' '..')"
[ -f "$f" ] || { echo "gh stub: no answer for $*" >&2; exit 1; }
cat "$f"
[ ! -f "$f.rc" ] || exit "$(cat "$f.rc")"
STUB
  chmod +x "${ROOT}/gh"; FX_GH="${ROOT}/gh"
}

# rcn_answer <name> <answer> [exit code] — the stub's answer to one read, by its file's name.
rcn_answer() {
  printf '%s\n' "$2" > "${ROOT}/answers/$1"
  [[ -z "${3:-}" ]] || echo "$3" > "${ROOT}/answers/$1.rc"
}
# rcn_graphql <repo> <fields> [exit code] — its answer to the batched read of o/<repo>.
rcn_graphql() { rcn_answer "graphql.$1" "{\"data\":{\"repository\":{$2}}}" "${3:-}"; }

# rcn_review <stories|epics> <slug> <pr-url>... — the item's board state, in review with those PRs.
rcn_review() {
  local f="${ROOT}/proj/.swarm/board-state/$1/$2" was=ready
  [[ "$1" != epics ]] || was=active
  shift 2
  printf '%s\n' "status: review" "status@base: ${was}" "prs: $*" "prs@base:" > "${f}"
}

# rcn_build <slug> — the story's build: its worktree on story/<slug>, pushed, whose one commit takes the
# story off the board, as a story's PR does.
rcn_build() {
  local w="${ROOT}/proj-wt/$1"
  git -C "${ROOT}/proj" worktree add -q -b "story/$1" "${w}"
  git -C "${w}" rm -q "docs/stories/$1.md"; git -C "${w}" commit -q -m "build $1"; git -C "${w}" push -q origin "story/$1"
}
# rcn_land <slug> — its PR merges on origin: main moves to story/<slug>, which the project has not fetched.
rcn_land() { git -C "${ROOT}/origin.git" update-ref refs/heads/main "refs/heads/story/$1"; }

# Merged items in review: m, whose two PRs merged and whose PR took it off the board, so its build is
# cleared and the pull takes its file; d, which its PR left on the board, marked done in its state, as
# epic e is; and x, whose file git does not track, deleted.
fx_reconcile_merged() {
  rcn_project d m
  bw_item "${ROOT}/proj/docs/epics" e "status: active"
  git -C "${ROOT}/proj" add docs; git -C "${ROOT}/proj" commit -q -m "epic e"; git -C "${ROOT}/proj" push -q origin main
  bw_item "${ROOT}/proj/docs/stories" x "status: ready" "kind: code"
  rcn_build m; rcn_land m
  rcn_review stories m "${RCN_URL}/1" "${RCN_URL}/2"; rcn_review stories d "${RCN_URL}/3"; rcn_review stories x "${RCN_URL}/4"
  rcn_review epics e "${RCN_URL}/5"
  rcn_graphql r '"p1":{"state":"MERGED"},"p2":{"state":"MERGED"},"p3":{"state":"MERGED"},"p4":{"state":"MERGED"},"p5":{"state":"MERGED"}'
  FX_CALLS=("gh api graphql")
}
