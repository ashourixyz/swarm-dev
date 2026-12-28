# shellcheck shell=bash
# diff_fixtures_restack.sh — tests/diff_run.sh's fixtures for what swarm.sh reconcile sends the stories
# stacked on a story whose PR merged (internal/restack). Each runs reconcile on diff_fixtures_reconcile.sh's
# project (rcn_project), where p is in review with PR 1, which merged, and compares its lines, the nudges, the
# records under .swarm/restack and .swarm/stack, and the gh and herdr calls. A child is a story that waits
# on p (rst_child), its open PR gh's answer. The builder of a child named in ROOT/h/agents is open, under
# diff_fixtures_tell.sh's herdr and claude stubs: the one in pane w:9 has session sb, which takes a prompt.
# The epoch a record's line ends on is masked here (RST_MASK), as diff_run.sh masks none.
# A write that fails says why on stderr in the store's words, where bash gave its own, with the line of
# the script, and mkdir's, which each system words its own way. So the two fixtures with such a write drop
# stderr, and internal/restack's tests hold it. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RST_MASK: each restack record's epochs written as <epoch>. Builtins only, as fx_restack_body runs it with
# sed barred.
# shellcheck disable=SC2016 # the inner bash expands its own variables
RST_MASK='for f in .swarm/restack/*; do case "$f" in *.nudge.md) continue ;; esac; [ -f "$f" ] || continue
  t=""; while IFS= read -r l; do [[ ! "${l##* }" =~ ^[0-9]{10}$ ]] || l="${l% *} <epoch>"; t+="$l"$'"'\\n'"'; done < "$f"; printf %s "$t" > "$f"; done'
# rst_cmd <run> [after] — the command: the bash <run>, then the bash [after], then RST_MASK, exiting as <run>
# did. Its $1 is swarm.sh, its $2 the gh shim's folder and its $3 the tree's binary.
rst_cmd() {
  FX_CMD=(bash -c "rc=0; $1 || rc=\$?; ${2:-:}; ${RST_MASK}; exit \"\$rc\"" _ "${TREE}/bin/swarm.sh" "${TREE}/bin/gh-shim" "$(moved_bin)")
}

# rst_project — the project, with no child yet, and the stubs.
rst_project() {
  local p="${ROOT}/proj" h="${ROOT}/h"
  rcn_project p
  rcn_review stories p "${RCN_URL}/1"
  rcn_answer view.o.r.pull.1 '{"state":"MERGED"}'
  mkdir -p "${h}" "${ROOT}/bin" "${ROOT}/claude-config/projects/proj" "${p}/.swarm/state"
  cp "${TELL_CLAUDE}" "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  cp "${TELL_PANES}/empty-box.txt" "${h}/screen"
  : > "${h}/agents"; : > "${ROOT}/claude-config/projects/proj/sb.jsonl"
  echo '[{"sessionId": "sb", "status": "idle"}]' > "${h}/claude.json"
  tell_herdr_stub; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 "CLAUDE_STUB_AGENTS=${h}/claude.json"
    "CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" SWARM_PROMPT_TIMEOUT_MS=5000 SWARM_SLEEP_SCALE=0.01)
  # shellcheck disable=SC2016 # the inner bash expands it
  rst_cmd 'bash "$1" reconcile'
}

# rst_child <slug> <n> <body> — story <slug>, blocked and waiting on p, and gh's answer for its open PR <n>,
# whose body is <body>.
rst_child() {
  bw_item "${ROOT}/proj/docs/stories" "$1" "status: blocked" "kind: code" "depends_on: [p]"
  rst_pr "$1" "$(rst_json "$2" "$3" false)"
}
# rst_json <n> <body> <fork> — gh's list of the one open PR <n>, a fork's with <fork> true.
rst_json() { printf '[{"url":"%s/%s","headRefOid":"head%s","body":"%s","isCrossRepository":%s}]' "${RCN_URL}" "$1" "$1" "$2" "$3"; }
# rst_pr <slug> <answer> [exit code] [origin] — gh's answer to the list of the open PRs on story/<slug> in
# the repo whose origin is ROOT/<origin>, the project's with none.
rst_pr() {
  rcn_answer "$(tr '/ ' '..' <<< "pr list -R ${ROOT}/${4:-origin.git} --head story/$1 --state open --json url,body,headRefOid,isCrossRepository")" "$2" "${3:-}"
}
# rst_builder <slug> <pane> <status> — the child's builder, open in <pane>, as herdr and its tab record say;
# the one in w:9 has session sb.
rst_builder() {
  echo "$1 $2 $3" >> "${ROOT}/h/agents"; echo "$2 $1" > "${ROOT}/proj/.swarm/state/$1"
  [[ "$2" != w:9 ]] || printf '2026-12-17\tcode\t%s\tclaude\topus\thigh\tsb\n' "$1" > "${ROOT}/proj/.swarm/agents.tsv"
}
# rst_push — commit the children's stories and push them, so the pull has nothing to do.
rst_push() { git -C "${ROOT}/proj" add -A; git -C "${ROOT}/proj" commit -q -m children; git -C "${ROOT}/proj" push -q origin main; }

# Every kind of child in one run. a is told, and p's branch joins its .swarm/stack record; b has no
# builder; c's builder has exited, so its tell is refused; d's repo has an origin that is gone, so its base
# cannot be read; and gh cannot list e's PR. Nothing is said of the rest: f's PR names p's PR with no Merge
# after, g's is stacked on PR 10, h's is a fork's, i is done, and j does not wait on p.
fx_restack_children() {
  local after="Merge after ${RCN_URL}/1"
  rst_project
  rst_child a 11 "Does a.\r\n\r\nMerge after \`${RCN_URL}/1\`."; rst_builder a w:9 idle
  rst_child b 12 "Does b. Merge after ${RCN_URL}/7, ${RCN_URL}/1"
  rst_child c 13 "${after}"; rst_builder c w:3 exited
  rst_child d 14 "${after}"; rst_builder d w:4 idle
  bw_item "${ROOT}/proj/docs/stories" d "status: blocked" "kind: code" "depends_on: [p]" "repo: broken"
  rst_pr d "$(rst_json 14 "${after}" false)" '' gone.git
  echo "repos_dir = ${ROOT}/repos" > "${ROOT}/proj/.claude/swarm/config"
  git init -q "${ROOT}/repos/broken"; git -C "${ROOT}/repos/broken" remote add origin "${ROOT}/gone.git"
  rst_child e 15 "${after}"; rst_pr e '' 1
  rst_child f 16 "Builds on ${RCN_URL}/1"; rst_child g 17 "${after}0"; rst_child h 18 "${after}"
  rst_pr h "$(rst_json 18 "${after}" true)"
  rst_child i 19 "${after}"; bw_item "${ROOT}/proj/docs/stories" i "status: done" "kind: code" "depends_on: [p]"
  rst_child j 20 "${after}"; bw_item "${ROOT}/proj/docs/stories" j "status: ready" "kind: code"
  mkdir -p "${ROOT}/proj/.swarm/stack"; : > "${ROOT}/proj/.swarm/stack/a"
  rst_push
  FX_CALLS=("gh pr list" "herdr agent list" "herdr agent prompt w:9")
}

# a was told of this merge by a run that died before the pull, so it is passed over; b was told of another
# parent's, and its builder is busy, so its tell is queued, which counts as told. The tell's check, at its
# first look, finds the queue's token taken and ends.
fx_restack_again() {
  rst_project
  rst_child a 11 "Merge after ${RCN_URL}/1"; rst_builder a w:3 idle
  rst_child b 12 "Merge after ${RCN_URL}/1"; rst_builder b w:9 working
  echo '[{"sessionId": "sb", "status": "busy"}]' > "${ROOT}/h/claude.json"
  mkdir -p "${ROOT}/proj/.swarm/restack"
  echo "p ${RCN_URL}/1 ${RCN_URL}/11 head10 told 1700000000" > "${ROOT}/proj/.swarm/restack/a"
  echo "q ${RCN_URL}/5 ${RCN_URL}/12 head12 lead 1700000000" > "${ROOT}/proj/.swarm/restack/b"
  rst_push
  FX_ENV+=(SWARM_NOTE_WAKE_SECS=4)
  # shellcheck disable=SC2016 # the inner bash expands it
  rst_cmd 'bash "$1" reconcile' "q=.swarm/tells; ${TELL_CHECK_GONE//b1/b}"
  FX_CALLS=("gh pr list" "herdr agent list")
}

# A newer nudge has gone to a, so this one is replaced: the tell exits 0, and a counts as not told.
fx_restack_replaced() {
  rst_project
  rst_child a 11 "Merge after ${RCN_URL}/1"; rst_builder a w:9 idle
  mkdir -p "${ROOT}/proj/.swarm/tells"; echo 1999999999999999999 > "${ROOT}/proj/.swarm/tells/a.nudge.sent"
  rst_push
  FX_CALLS=("gh pr list" "herdr agent list")
}

# Files that cannot be written, each a folder: a's nudge, b's .swarm/stack record, which the guard reads,
# and c's restack record. a counts as not told, b is told all the same, and c is said to be told again.
fx_restack_unwritable() {
  local s="${ROOT}/proj/.swarm"
  rst_project
  rst_child a 11 "Merge after ${RCN_URL}/1"; rst_builder a w:3 idle
  rst_child b 12 "Merge after ${RCN_URL}/1"; rst_builder b w:9 idle
  rst_child c 13 "Merge after ${RCN_URL}/1"
  mkdir -p "${s}/restack/a.nudge.md" "${s}/stack/b" "${s}/restack/c"
  rst_push
  # shellcheck disable=SC2016 # the inner bash expands it
  rst_cmd 'bash "$1" reconcile 2> /dev/null'
  FX_CALLS=("gh pr list" "herdr agent list" "herdr agent prompt w:9")
}

# .swarm/restack is a file, so no child's record can be made, and none is told.
fx_restack_no_dir() {
  rst_project
  rst_child a 11 "Merge after ${RCN_URL}/1"; rst_builder a w:9 idle
  : > "${ROOT}/proj/.swarm/restack"
  rst_push
  # shellcheck disable=SC2016 # the inner bash expands it
  rst_cmd 'bash "$1" reconcile 2> /dev/null'
  FX_CALLS=("gh pr list")
}

# fx_restack_body — the binary's own run, for tests/nopy_list.txt: a, with no builder open, and p's branch
# beside it. A tree with bin/ported/reconcile runs its binary, not swarm.sh, whose start runs awk.
fx_restack_body() {
  local line
  rst_project
  rst_child a 11 "Merge after ${RCN_URL}/1"
  rst_push
  FX_EXPECT="restack: a ${RCN_URL}/11 (parent p merged) has no builder to tell, so wait --lead lists it"
  FX_CALLS=("gh pr list" "herdr agent list")
  [[ -f "${TREE}/bin/ported/reconcile" ]] || return 0
  oc_frame "${ROOT}/restack-frame.env" reconcile
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/restack-frame.env"
  rm -f "${ROOT}/restack-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands it
  rst_cmd 'PATH="$2:${PATH}" "$3" reconcile'
}
