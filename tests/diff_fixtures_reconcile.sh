# shellcheck shell=bash
# diff_fixtures_reconcile.sh — tests/diff_run.sh's fixtures for swarm.sh reconcile (bin/lib/board.sh).
# Each runs the command on a project with an upstream, ${ROOT}/origin.git, so the run compares its
# output, its exit, its gh and herdr calls, and what it left of the board, .swarm/ (the items' state and
# events.tsv), the story worktrees under ${ROOT}/proj-wt/ and the origin's branches.
# gh is a stub that prints the answers a fixture wrote (rcn_answer) and fails any other call, so a PR with
# no answer is one gh cannot read. Only fx_reconcile_closed runs inside herdr.
# The items' review state is written as swarm.sh review leaves it, so no build step runs swarm.sh.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. bw_item is diff_fixtures_board_writers.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# rcn_merged_branch <slug> — the batched read's fields for story/<slug>, whose newest merged PR is #1 at
# its worktree's head, with no open one.
rcn_merged_branch() {
  printf '"h_%s":{"nodes":[{"url":"%s/1","headRefOid":"%s"}]},"o_%s":{"totalCount":0}' \
    "$1" "${RCN_URL}" "$(git -C "${ROOT}/proj-wt/$1" rev-parse HEAD)" "$1"
}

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

# Two stories whose PRs closed unmerged, with no marker of their closer's, go back to ready: c's build is
# cleared, as no builder is open, and k's stays, as herdr lists its builder in the pane k's tab records.
fx_reconcile_closed() {
  rcn_project c k
  rcn_build c; rcn_build k
  rcn_review stories c "${RCN_URL}/1"; rcn_review stories k "${RCN_URL}/2"
  rcn_graphql r '"p1":{"state":"CLOSED"},"p2":{"state":"CLOSED"}'
  local n
  for n in 1 2; do
    rcn_answer "repos.o.r.issues.${n}" '{"closed_by":{"login":"lead"}}'
    rcn_answer "repos.o.r.issues.${n}.comments" '[{"user":{"login":"someone"},"body":"combined into #9"}]'
  done
  mkdir -p "${ROOT}/proj/.swarm/state"; echo "w:k k" > "${ROOT}/proj/.swarm/state/k"
  cat > "${ROOT}/herdr" <<'STUB'
#!/bin/sh
[ "$1 $2" = "agent list" ] || exit 1
echo '{"result":{"agents":[{"name":"k","pane_id":"w:k","agent_status":"idle"}]}}'
STUB
  chmod +x "${ROOT}/herdr"; FX_HERDR="${ROOT}/herdr"
  FX_ENV=(HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CALLS=("gh api repos/o/r/issues/1" 'gh api --paginate repos/o/r/issues/2/comments\\?per_page=100' "herdr agent list")
}

# Story f, ready with its build in place, whose branch's PR merged before its review: found:, then
# finished and pulled.
fx_reconcile_found() {
  rcn_project f
  rcn_build f; rcn_land f
  rcn_graphql r "$(rcn_merged_branch f)"
  FX_CALLS=("gh api graphql")
}

# gh cannot read the PR of story u, which merged and took u off the board on origin: u stays in review,
# and the pull, which would take its file, is held.
fx_reconcile_unread() {
  rcn_project u
  rcn_build u; rcn_land u
  rcn_review stories u "${RCN_URL}/1"
  FX_CALLS=("gh pr view ${RCN_URL}/1")
}

# Story k, ready, whose branch's PR merged while its worktree holds an uncommitted file: kept:, its build
# stays and the pull is held.
fx_reconcile_kept() {
  rcn_project k
  rcn_build k; rcn_land k
  echo "work in progress" > "${ROOT}/proj-wt/k/wip.txt"
  rcn_graphql r "$(rcn_merged_branch k)"
  FX_CALLS=("gh api graphql")
}

# Two stories in review that a commit pulled by hand took off the board: g's PR merged, so its build is
# cleared and its state, lock and escalated block go (merged:); q's PR cannot be read, so q keeps its state.
fx_reconcile_gone() {
  rcn_project g q
  rcn_build g
  git -C "${ROOT}/proj" rm -q docs/stories/g.md docs/stories/q.md
  git -C "${ROOT}/proj" commit -q -m "g and q merged"; git -C "${ROOT}/proj" push -q origin main
  sd_state "${ROOT}/proj" g
  rcn_review stories g "${RCN_URL}/1"; rcn_review stories q "${RCN_URL}/2"
  rcn_answer view.o.r.pull.1 '{"state":"MERGED"}'
  FX_CALLS=("gh pr view ${RCN_URL}/1" "gh pr view ${RCN_URL}/2")
}

# The batched read, over three repos. o/three's three PRs are one graphql call. o/one's one PR is read
# with gh pr view. o/part's graphql answer comes with exit 1 and PR 2 null: PR 1 is taken from it, and
# PR 2 alone is read with gh pr view. gh has no other answer, so a PR read another way cannot be read.
fx_reconcile_batch() {
  local u="https://github.com/o"
  rcn_project a b n p s
  rcn_review stories a "${u}/three/pull/1"; rcn_review stories b "${u}/three/pull/2" "${u}/three/pull/3"
  rcn_review stories s "${u}/one/pull/7"
  rcn_review stories p "${u}/part/pull/1"; rcn_review stories n "${u}/part/pull/2"
  rcn_graphql three '"p1":{"state":"MERGED"},"p2":{"state":"MERGED"},"p3":{"state":"OPEN"}'
  rcn_answer view.o.one.pull.7 '{"state":"MERGED"}'
  rcn_graphql part '"p1":{"state":"MERGED"},"p2":null' 1
  rcn_answer view.o.part.pull.2 '{"state":"MERGED"}'
  FX_CALLS=("gh api graphql" "gh pr view ${u}/one/pull/7" "gh pr view ${u}/part/pull/2")
}

# Two closed PRs. Their closer combined story c's into #2: c stays in review, its prs: moved to #2. The
# read of the comments on story u's fails: u stays as it is (skipped), and the pull, which would take u's
# file, is held.
fx_reconcile_combined() {
  rcn_project c u
  rcn_build u; rcn_land u
  rcn_review stories c "${RCN_URL}/1"; rcn_review stories u "${RCN_URL}/4"
  rcn_graphql r '"p1":{"state":"CLOSED"},"p4":{"state":"CLOSED"}'
  rcn_answer repos.o.r.issues.1 '{"closed_by":{"login":"lead"}}'
  rcn_answer repos.o.r.issues.1.comments '[{"user":{"login":"lead"},"body":"Closing: combined into #2, which carries both."}]'
  rcn_answer repos.o.r.issues.4 '{"closed_by":{"login":"lead"}}'
  FX_CALLS=('gh api --paginate repos/o/r/issues/1/comments\\?per_page=100' 'gh api --paginate repos/o/r/issues/4/comments\\?per_page=100')
}

# Another reconcile holds the lock, its holder file naming a live pid (the run's own), so it is not
# broken as stale: this one waits a second, then dies naming it, with no read of a PR.
fx_reconcile_lock() {
  rcn_project s
  rcn_review stories s "${RCN_URL}/1"
  mkdir "${ROOT}/proj/.swarm/reconcile.lock"
  echo "$$ 2026-12-08T09:08:00Z" > "${ROOT}/proj/.swarm/reconcile.lock/holder"
  FX_ENV=(SWARM_RECONCILE_WAIT=1)
}
