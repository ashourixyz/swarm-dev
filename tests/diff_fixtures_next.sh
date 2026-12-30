# shellcheck shell=bash
# diff_fixtures_next.sh — tests/diff_run.sh's fixtures for every step next_step prints (bin/lib/board.sh):
# one board per arm, built with tests/next_fixture.sh's helpers (item, merged_as, retro_file, COMMIT and
# its REL_GH gh stub), never by sourcing bin/lib. Each fx_next_step_* command runs swarm.sh _step (the step
# alone, as the lead's Stop hook reads it) and then swarm.sh next on the same board, so a port of either
# must print the same lines, write the same files and make the same calls. The board's project is
# ${ROOT}/proj, its worktrees under ${ROOT}/proj-wt, and each commit has a fixed author, committer and
# date, so both trees' runs see the same SHAs. A fixture inside herdr (HERDR_ENV=1) answers herdr from
# ${ROOT}/bin/herdr, and the claude stub (tests/claude_stub.sh) goes first on PATH, so no run reaches the
# real claude. A release fixture's project has an origin at ${ROOT}/origin.git, tagged v1.2.0 at
# plugin.json's 1.2.0, and its gh is next_fixture.sh's REL_GH stub; it has no .swarm/, where next would
# keep a release memo stamped with the time, and the patch gate's cache goes to ${ROOT}/gh-cache.
# tests/speed_list.txt's next_board row times diff_fixtures_graph.sh's fx_next_board, a board with many
# stories, so no fixture here takes that name or adds a speed row.
# fx_next_body and fx_step_body, at the end, run next's and _step's binary alone, for tests/nopy_list.txt.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; next_fixture.sh sets REL_GH and the rest

NXF_TESTS="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# NXF_BOTH: the command's script, run as bash -c with swarm.sh as $1: _step, then next, each with its
# exit, under a heading line.
# shellcheck disable=SC2016 # the inner bash expands $1 and $?
NXF_BOTH='echo "== _step"; bash "$1" _step; echo "exit $?"; echo "== next"; bash "$1" next; echo "exit $?"'

# nxf_project — the project at ${ROOT}/proj, a git repo with an empty board under docs/ and the cwd from
# here on, with next_fixture.sh loaded (its stubs under ${ROOT}/nf) and the claude stub at
# ${ROOT}/bin/claude. Every commit from here on has a fixed author, committer and date, and none signs.
nxf_project() {
  export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t \
    GIT_AUTHOR_DATE='2026-11-01T00:00:00Z' GIT_COMMITTER_DATE='2026-11-01T00:00:00Z'
  export GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=tag.gpgSign GIT_CONFIG_VALUE_0=false \
    GIT_CONFIG_KEY_1=commit.gpgSign GIT_CONFIG_VALUE_1=false
  STUB_BIN="${ROOT}/nf"; mkdir -p "${STUB_BIN}" "${ROOT}/bin"
  # shellcheck source=tests/next_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${NXF_TESTS}/next_fixture.sh"
  cp "${NXF_TESTS}/claude_stub.sh" "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  mkdir -p "${ROOT}/proj/docs/stories" "${ROOT}/proj/docs/epics" "${ROOT}/proj/docs/hld"
  git -C "${ROOT}/proj" init -q
  echo "# Stories" > "${ROOT}/proj/docs/stories/README.md"   # READMEs are never items
  cd "${ROOT}/proj" || return 1
}

# nxf_run [herdr] — the command: NXF_BOTH in the project, outside herdr, or inside it with
# ${ROOT}/bin/herdr answering herdr; FX_CALLS then names herdr's agent list, which every herdr arm reads.
nxf_run() {
  FX_CWD="${ROOT}/proj"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_REPORT_SECONDS=240 "SWARM_GH_CACHE=${ROOT}/gh-cache" ${FX_ENV[@]+"${FX_ENV[@]}"})
  if [[ "${1:-}" == herdr ]]; then
    FX_ENV+=(HERDR_ENV=1); FX_HERDR="${ROOT}/bin/herdr"; FX_CALLS=("herdr agent list")
  fi
  FX_CMD=(bash -c "${NXF_BOTH}" _ "${TREE}/bin/swarm.sh")
}

# nxf_release <setup>... — after nxf_project (which loads next_fixture.sh, whose COMMIT and FIX the
# setups name, so a fixture calls it before it builds the list), next_fixture.sh's release_repo board: plugin.json says 1.2.0,
# tagged v1.2.0 on the first commit, REL_GH's merged PRs starting with that commit as release/v1.2.0's
# merge; then each setup (eval'd in the project), then main and every tag pushed to the origin (next
# reads the release tag from there) and fetched, with origin/HEAD at main. The command is nxf_run's,
# with REL_GH's gh; FX_CALLS names its pr list, which next's read of the open PRs no story lists makes
# on every board with an origin.
nxf_release() {
  git init -q --bare "${ROOT}/origin.git"; git remote add origin "${ROOT}/origin.git"
  : > "${REL_PRS}"
  mkdir -p .claude-plugin bin
  echo '{"name":"x","version":"1.2.0"}' > .claude-plugin/plugin.json
  git add -A; git commit -q -m init; git tag v1.2.0
  echo "$(git rev-parse HEAD) release/v1.2.0" >> "${REL_PRS}"
  local step
  for step in "$@"; do eval "${step}"; done
  git push -q --tags origin HEAD:main; git fetch -q origin; git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  FX_GH="${REL_GH}/gh"
  nxf_run
  FX_CALLS=("gh pr list")
}

# nxf_conductor [report] — inside herdr: this project's conductor conduct-e1 in pane w:7, as next_pane
# records it, idle in herdr; its pane's text is ${ROOT}/screen when a fixture writes one. With report,
# its report is on disk, stamped 2026-11-02.
nxf_conductor() {
  mkdir -p .swarm/briefs .swarm/state
  touch .swarm/briefs/conduct-e1.md; echo "w:7 conduct-e1" > .swarm/state/tab
  # shellcheck disable=SC2016 # the stub's own shell expands $1 and $2
  printf '#!/bin/sh\n[ "$1 $2" = "agent read" ] && [ -f %s/screen ] && exec cat %s/screen\necho %s\n' "${ROOT}" "${ROOT}" \
    "'{\"result\":{\"agents\":[{\"name\":\"conduct-e1\",\"agent_status\":\"idle\",\"pane_id\":\"w:7\"}]}}'" > "${ROOT}/bin/herdr"
  chmod +x "${ROOT}/bin/herdr"
  if [[ "${1:-}" == report ]]; then echo report > .swarm/conduct-e1.report.md; touch -t 202611020000 .swarm/conduct-e1.report.md; fi
  return 0
}

# nxf_no_agent — inside herdr, next_test.sh's na_project: the active epic e1's story nxna-a started
# (its worktree, its story and close lines in events.tsv, its builder in agents.tsv), with no agent in
# its pane w:8, and the conductor conduct-e1 idle in w:7.
nxf_no_agent() {
  mkdir -p .swarm/state "${ROOT}/proj-wt/nxna-a"
  item epics/e1.md 'status: active'
  item stories/nxna-a.md 'status: ready' 'kind: code' 'epic: e1'
  printf 'w:7 conduct-e1\nw:8 nxna-a\n' > .swarm/state/tab
  printf '2026-10-26T10:00:00Z\tstory\tnxna-a\t-\tok\n2026-10-26T10:30:00Z\tclose\tnxna-a\t-\tok\n' > .swarm/events.tsv
  printf '2026-10-26\tcode\tnxna-a\tclaude\tsonnet\thigh\ts-nxna-a\n' > .swarm/agents.tsv
  cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:7"},{"pane_id":"w:8"}]}}' ;;
  *) echo '{"result":{"agents":[{"name":"conduct-e1","agent_status":"idle","pane_id":"w:7"}]}}' ;;
esac
STUB
  chmod +x "${ROOT}/bin/herdr"
}

# nxf_escalated <held_for> <reset?> <impossible?> — the escalated story b (ready, kind: lead,
# escalated_from: code), with held_for: <held_for> unless it is -, an ok reset line in events.tsv with
# reset, and an **Impossible.** block with impossible. Each escalated fixture sets every condition of
# the arms after its own, so an arm moved ahead of another names a fixture's story by the wrong why.
nxf_escalated() {
  local held=()
  [[ "$1" == - ]] || held=("held_for: $1")
  item stories/b.md 'status: ready' 'kind: lead' 'attempts: 3' 'escalated_from: code' ${held[@]+"${held[@]}"}
  mkdir -p .swarm/escalated
  [[ "$2" != reset ]] || printf '2026-10-15T01:00:00Z\treset\tb\tw:me\tok (re-scoped)\n' > .swarm/events.tsv
  [[ "$3" != impossible ]] || echo '**Impossible.** The builder replied' > .swarm/escalated/b
  nxf_run
}

# NXF_GIT, NXF_BUILT: next_test.sh's built epic e1, its only story s1 planned, then deleted by its merge
# on the board's history (committed 2026-01-01).
NXF_GIT=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
NXF_BUILT=("item epics/e1.md 'status: active'" "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"
  "\"\${NXF_GIT[@]}\" add -A && \"\${NXF_GIT[@]}\" commit -qm plan"
  "git rm -q docs/stories/s1.md && GIT_COMMITTER_DATE=2026-01-01T00:00:00Z \"\${NXF_GIT[@]}\" commit -qm 'Merge story/s1'")
# nxf_steps <setup>... — eval each setup in the project.
nxf_steps() { local step; for step in "$@"; do eval "${step}"; done; }
# NXF_GRANTED, nxf_staged: next_test.sh's staged drafts, under an agreed HLD h that grants epics.
NXF_GRANTED="item hld/h.md 'status: agreed' 'grants: [epics]'"
nxf_staged() { echo "item epics/$1.md 'status: draft' 'stage: $2' 'hld: h'"; } # <slug> <stage>
# NXF_STAGE, NXF_REVIEW: next_release_test.sh's active stage epic e1 with a story in review.
NXF_STAGE="item epics/e1.md 'status: active' 'stage: v1.3.0'"
NXF_REVIEW="item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"

# fix-main: a recorded red main whose fix-main story is ready and unstarted, ahead of an active epic.
fx_next_step_fix_main() {
  nxf_project
  mkdir -p .swarm
  printf '2026-10-18T10:00:00Z\tmain-red\taaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\t-\to/r main e2e (failure)\n' > .swarm/events.tsv
  item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: code'
  item epics/e1.md 'status: active'; item stories/s.md 'status: ready' 'kind: code' 'epic: e1'
  nxf_run
}
# The same red, its checks in the line holding control characters, on the older of two red bases: the newer
# one's fix-main is in review, so the step is the older's fix, its checks quoted as data.
fx_next_step_fix_main_older() {
  nxf_project
  mkdir -p .swarm
  printf '2026-10-18T10:0%s:00Z\tmain-red\t%s\t-\to/%s main %s (failure)\n' \
    0 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa r $'e2\033[31me' 1 bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb s lint > .swarm/events.tsv
  item stories/fix-main-aaaaaaa.md 'status: ready' 'kind: code'
  item stories/fix-main-bbbbbbb.md 'status: review' 'kind: code'
  nxf_run
}
# no-agent: a started story with no agent, ahead of the conductor's wait; next then adds its line to
# .swarm/lead/next-seen.
fx_next_step_no_agent() { nxf_project; nxf_no_agent; nxf_run herdr; }
# no-agent, named once already (its line in .swarm/lead/next-seen): both fall through to the wait.
fx_next_step_no_agent_seen() {
  nxf_project; nxf_no_agent
  mkdir -p .swarm/lead
  echo 'no-agent: nxna-a, exit: swarm.sh restart nxna-a, or swarm.sh hold nxna-a <reason>' > .swarm/lead/next-seen
  nxf_run herdr
}
# collect: the conductor has written its report.
fx_next_step_collect() { nxf_project; nxf_conductor report; nxf_run herdr; }
# wait, auth: the conductor's session is idle and its transcript ends on an expired login.
fx_next_step_wait_auth() {
  nxf_project; nxf_conductor
  printf '2026-10-13\tconduct\tconduct-e1\tclaude\topus\thigh\tsess-c1\n' > .swarm/agents.tsv
  echo '[{"sessionId":"sess-c1","status":"idle"}]' > "${ROOT}/claude.json"
  mkdir -p "${ROOT}/projects/p"; cp "${NXF_TESTS}/fixtures/login-expired.jsonl" "${ROOT}/projects/p/sess-c1.jsonl"
  FX_ENV=("CLAUDE_STUB_AGENTS=${ROOT}/claude.json" "CLAUDE_PROJECTS_DIR=${ROOT}/projects")
  nxf_run herdr
}
# wait, stuck: the conductor's pane ends on an API error.
fx_next_step_wait_stuck() {
  nxf_project; nxf_conductor
  printf '%s\n' '⏺ Waiting on the builders.' '⏺ API Error: Connection dropped (ECONNRESET)' > "${ROOT}/screen"
  nxf_run herdr
}
# wait, model: the conductor's pane ends on a model error.
fx_next_step_wait_model() {
  nxf_project; nxf_conductor
  printf '%s\n' '⏺ Waiting on the builders.' '⏺ API Error (eu.anthropic.claude-x-9): 400 The provided model identifier is invalid.' > "${ROOT}/screen"
  nxf_run herdr
}
# wait, plain: the conductor still works, and a ready lead story l blocks s, so an also: lead line follows.
fx_next_step_wait_also() {
  nxf_project; nxf_conductor
  item stories/l.md 'status: ready' 'kind: lead'; item stories/s.md 'status: blocked' 'kind: code' 'depends_on: [l]'
  nxf_run herdr
}
# wait, between turns: the conductor's session log ends on a turn it ended, with no background task
# live, so a note reaches it.
fx_next_step_wait_between() {
  nxf_project; nxf_conductor
  printf '2026-10-13\tconduct\tconduct-e1\tclaude\topus\thigh\tsess-c1\n' > .swarm/agents.tsv
  echo '[{"sessionId":"sess-c1","status":"idle"}]' > "${ROOT}/claude.json"
  mkdir -p "${ROOT}/projects/p"
  echo '{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"Waiting on the builders."}]}}' \
    > "${ROOT}/projects/p/sess-c1.jsonl"
  FX_ENV=("CLAUDE_STUB_AGENTS=${ROOT}/claude.json" "CLAUDE_PROJECTS_DIR=${ROOT}/projects")
  nxf_run herdr
}
# plan-epic while a conductor works: an active epic whose dependency is all in review.
fx_next_step_plan_epic_working() {
  nxf_project; nxf_conductor
  item epics/a.md 'status: active' 'depends_on: [e1]'; item epics/e1.md 'status: active'
  item stories/s1.md 'status: review' 'kind: code' 'epic: e1'
  nxf_run herdr
}
# plan-epic while a conductor works: a later epic whose dependencies are done (b is not on the board).
fx_next_step_plan_later_working() {
  nxf_project; nxf_conductor
  item epics/a.md 'status: later' 'depends_on: [b]'; item epics/e1.md 'status: active'
  item stories/s1.md 'status: ready' 'kind: code' 'epic: e1'
  nxf_run herdr
}
# conduct: an active epic with a ready story, ahead of a ready one-off.
fx_next_step_conduct() {
  nxf_project
  item epics/e1.md 'status: active'
  item stories/a-one-off.md 'status: ready' 'kind: code'; item stories/b.md 'status: ready' 'kind: code' 'epic: e1'
  nxf_run
}
# resume: a ready one-off whose worktree exists.
fx_next_step_resume() {
  nxf_project; item stories/a.md 'status: ready' 'kind: code'; mkdir -p "${ROOT}/proj-wt/a"; nxf_run
}
# story: a ready one-off.
fx_next_step_story() { nxf_project; item stories/a.md 'status: ready' 'kind: code'; nxf_run; }
# stage v<T>: staged drafts of v1.3.0 with v1.2.0 tagged on origin/main, ahead of an active epic's plan.
fx_next_step_stage() {
  nxf_project; nxf_release "${NXF_GRANTED}" "$(nxf_staged a v1.3.0)" "$(nxf_staged b v1.3.0)" "$(nxf_staged z v1.4.0)" \
    "item epics/e0.md 'status: active'" "${COMMIT}"
}
# conduct, a built epic whose report is older than its last story's merge.
fx_next_step_built_stale() {
  nxf_project; nxf_steps "${NXF_BUILT[@]}"
  mkdir -p .swarm; echo report > .swarm/conduct-e1.report.md; touch -t 202001010000 .swarm/conduct-e1.report.md
  nxf_run
}
# conduct, a built epic with no report.
fx_next_step_built_unreported() { nxf_project; nxf_steps "${NXF_BUILT[@]}"; nxf_run; }
# plan-epic: an active epic with no stories.
fx_next_step_plan_epic() { nxf_project; item epics/e1.md 'status: active'; nxf_run; }
# plan-hld: an agreed HLD with no planned: and no epic naming it.
fx_next_step_plan_hld() { nxf_project; item hld/h.md 'status: agreed'; nxf_run; }
# escalated, held top-rung (with a reset and an Impossible. block too).
fx_next_step_escalated_top_rung() { nxf_project; nxf_escalated top-rung reset impossible; }
# escalated, held paused (with a reset and an Impossible. block too).
fx_next_step_escalated_held() { nxf_project; nxf_escalated paused reset impossible; }
# escalated, called impossible after its one reset.
fx_next_step_escalated_impossible_reset() { nxf_project; nxf_escalated - reset impossible; }
# escalated, called impossible.
fx_next_step_escalated_impossible() { nxf_project; nxf_escalated - - impossible; }
# escalated, failed on Fable again after its one reset.
fx_next_step_escalated_failed_reset() { nxf_project; nxf_escalated - reset -; }
# escalated, failed on Fable.
fx_next_step_escalated_failed() { nxf_project; nxf_escalated - - -; }
# release, a bare patch: one change since the tag, from a fix: true story PR.
fx_next_step_release_patch() { nxf_project; nxf_release "echo x > bin/x" "${FIX}"; }
# release v<V>, a minor: a story PR with no fix: line and a done docs/retros/v1.3.0.md on origin/main.
fx_next_step_release_minor() { nxf_project; nxf_release "echo x > bin/x" "merged_as s1" "retro_file 1.3.0 1.2.0" "${COMMIT}"; }
# retro v<x.y.z>: a story PR with no fix: line and no retro file.
fx_next_step_release_retro() { nxf_project; nxf_release "echo x > bin/x" "merged_as s1"; }
# release v<S>, a stage's release: the stage epic's file deleted since the tag, and its retro done.
fx_next_step_release_stage() {
  nxf_project; nxf_release "${NXF_STAGE}" "${COMMIT}" "git rm -q docs/epics/e1.md" "retro_file 1.3.0 1.2.0" "echo x > bin/x" "${COMMIT}"
}
# release v<x.y.z+1> (patch): an open stage epic holds the stage, and every change is a fix; its
# release-held: line follows.
fx_next_step_release_held_patch() { nxf_project; nxf_release "${NXF_STAGE}" "${NXF_REVIEW}" "echo x > bin/x" "${FIX}"; }
# release, bare: plugin.json's version is 1.2.0-beta, tagged v1.2.0-beta, which is not x.y.z.
fx_next_step_release_beta() {
  nxf_project; nxf_release "echo '{\"name\":\"x\",\"version\":\"1.2.0-beta\"}' > .claude-plugin/plugin.json" "${COMMIT}" \
    "git tag v1.2.0-beta" "echo x > bin/x" "${COMMIT}"
}
# plan-epic, a later epic whose dependency is done, ahead of the gate's lead story.
fx_next_step_plan_later() {
  nxf_project
  item epics/a.md 'status: later' 'depends_on: [b]'; item epics/b.md 'status: done'; item stories/l.md 'status: ready' 'kind: lead'
  nxf_run
}
# hld: a planned HLD with no epics left.
fx_next_step_hld() { nxf_project; item hld/h.md 'status: agreed' 'planned: 2026-10-24'; nxf_run; }
# gate: a ready lead story and a draft epic.
fx_next_step_gate() {
  nxf_project; item epics/e1.md 'status: draft'; item stories/l.md 'status: ready' 'kind: lead'; nxf_run
}
# done: an empty board.
fx_next_step_done() { nxf_project; nxf_run; }

# --- next reads the release tag from origin, as merge --release's gate does. Each fixture's local
# twin (a tag only this clone has) prints the step on a tree that read local tags, and none here.

# nxf_untag <tag> — delete <tag> on the origin, so only this clone has it.
nxf_untag() { git push -q origin ":refs/tags/$1"; }
# nxf_stage13 — after nxf_project, which loads COMMIT: NXF_STAGED, the setups of the staged drafts a
# and b of v1.3.0 under the agreed HLD h that grants epics, committed.
nxf_stage13() { NXF_STAGED=("${NXF_GRANTED}" "$(nxf_staged a v1.3.0)" "$(nxf_staged b v1.3.0)" "${COMMIT}"); }

# stage v1.3.0 waits for a tag at or above v1.2.0 on origin/main: only this clone has v1.2.0.
fx_next_origin_stage_local() { nxf_project; nxf_stage13; nxf_release "${NXF_STAGED[@]}"; nxf_untag v1.2.0; }
# stage v1.3.0 opens once origin has v1.2.0 on origin/main.
fx_next_origin_stage_pushed() { nxf_project; nxf_stage13; nxf_release "${NXF_STAGED[@]}"; }
# A fix since v1.2.0 makes a patch due only once origin has v1.2.0: only this clone has it.
fx_next_origin_release_local() { nxf_project; nxf_release "echo x > bin/x" "${FIX}"; nxf_untag v1.2.0; }
# The patch is due with v1.2.0 on origin.
fx_next_origin_release_pushed() { nxf_project; nxf_release "echo x > bin/x" "${FIX}"; }
# origin's v1.2.0 is an annotated tag pushed from another clone, so this clone never fetched its tag
# object, and holds a lightweight v1.2.0 of its own on the same commit: the patch counts from the
# annotated tag's commit, as from the lightweight one.
fx_next_origin_annotated() {
  nxf_project; nxf_release "echo x > bin/x" "${FIX}"
  git clone -q "${ROOT}/origin.git" "${ROOT}/other" 2> /dev/null
  git -C "${ROOT}/other" tag -f -a -m v1.2.0 v1.2.0 'v1.2.0^{commit}' > /dev/null
  git -C "${ROOT}/other" push -q -f origin v1.2.0
}
# stage v1.4.0 waits for a tag at or above v1.3.0 on origin/main: origin has v1.5.0 on a commit off
# the base and v1.2.0 on it, so neither opens it.
fx_next_origin_off_base() {
  nxf_project
  nxf_release "${NXF_GRANTED}" "$(nxf_staged a v1.4.0)" "${COMMIT}" \
    "git tag v1.5.0 \"\$(git commit-tree -p HEAD -m side 'HEAD^{tree}')\""
}
# This clone's v1.2.0 is on the first commit and origin's on the commit after the first fix, before a
# second fix: the patch counts the commits since origin's.
fx_next_origin_moved() {
  nxf_project
  nxf_release "echo x > bin/x" "${FIX}" "NXF_MID=\"\$(git rev-parse HEAD)\"" "echo y > bin/y" "merged_as fy 'fix: true'"
  git push -q -f origin "${NXF_MID}:refs/tags/v1.2.0"
}
# origin cannot be read, with stage v1.3.0 and a patch both waiting on v1.2.0: _step and next name
# neither, and next's release-held: line names the read.
fx_next_origin_unread() {
  nxf_project; nxf_stage13; nxf_release "${NXF_STAGED[@]}" "echo x > bin/x" "${FIX}"
  git remote set-url origin "${ROOT}/no-origin.git"
}

# NXF_KEPT: the command's script, run as bash -c with swarm.sh as $1 and the fixture root as $2: next
# once per step, under a heading line, as origin's tags change. .swarm/origin-tags keeps the answer
# for 300 s, by its file's time, which old sets far back where the file is there.
# shellcheck disable=SC2016 # the inner bash expands $1, $2 and its own names
NXF_KEPT='s="$1" o="$2/origin.git" k=.swarm/origin-tags
old() { [ ! -f "${k}" ] || touch -t 202001010000 "${k}"; }
run() { echo "== $1"; bash "${s}" next; echo "exit $?"; }
run "origin has no tag"
git push -q origin v1.2.0; run "v1.2.0 pushed, the kept answer fresh"
old; run "the kept answer old"
git push -q origin :refs/tags/v1.2.0; run "v1.2.0 deleted, the kept answer fresh"
old; run "the kept answer old"
git push -q origin v1.2.0; old; mv "${o}" "${o}.gone"; run "origin cannot be read"
mv "${o}.gone" "${o}"; run "origin answers again"'

# The kept answer: stage v1.3.0's drafts, with no plugin.json, so no release arm reads the patch
# gate, and .swarm/ for the answer. A tag added on origin, or deleted, without moving the base shows
# once the kept answer is old, and a read that failed is read again on the next call.
fx_next_origin_kept() {
  nxf_project; nxf_stage13; mkdir -p .swarm; : > "${REL_PRS}"
  nxf_steps "${NXF_STAGED[@]}"
  git init -q --bare "${ROOT}/origin.git"; git remote add origin "${ROOT}/origin.git"; git tag v1.2.0
  git push -q origin HEAD:main; git fetch -q origin; git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  nxf_run
  FX_GH="${REL_GH}/gh"
  FX_CMD=(bash -c "${NXF_KEPT}" _ "${TREE}/bin/swarm.sh" "${ROOT}")
}

# wait, between turns not read: the log ends the turn, but holds a line the reader takes for no entry
# (a message that is a string), so the wait has no note line and the reader's error goes to stderr.
fx_next_step_wait_between_bad() {
  fx_next_step_wait_between
  echo '{"type":"user","message":"taskId"}' | cat - "${ROOT}/projects/p/sess-c1.jsonl" > "${ROOT}/bad.jsonl"
  mv "${ROOT}/bad.jsonl" "${ROOT}/projects/p/sess-c1.jsonl"
}
# wait, between turns by herdr's session: agents.tsv records none, and herdr's list names the pane's.
fx_next_step_wait_between_herdr() {
  fx_next_step_wait_between
  rm .swarm/agents.tsv
  sed 's/"pane_id":"w:7"/&,"agent_session":{"value":"sess-c1"}/' "${ROOT}/bin/herdr" > "${ROOT}/bin/herdr.new"
  chmod +x "${ROOT}/bin/herdr.new"; mv "${ROOT}/bin/herdr.new" "${ROOT}/bin/herdr"
}
# The bodies: next's and _step's Go, run as the tree's binary with the frame its swarm.sh hands it,
# never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl for them.
# SWARMDEV_HOME names a stub plugin root, whose swarm.sh answers the one read a base tree's binary asks
# for on this board with the lines its `_next-reads red` gives there (main green, no no-agent line with
# HERDR_ENV unset, the board's own folder excluded), starts no program, and fails every other call. The
# head makes that read in process and calls no swarm.sh. The real reads keep
# their own cover: their output in the fx_next_step_* fixtures above, and their deadline in
# cmd/swarm/moved_watch_next_test.go. The board is fx_next_step_story's: a ready one-off a.

# nxf_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the
# tree. A tree with no binary.sh (v0.31.2, the stage run's) has no binary: it prints nothing.
# Run in the fixture's build, which keeps the real programs.
nxf_bin() {
  local drop=()
  [[ -f "$(tree_binary_sh "${TREE}")" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# nxf_body <entry> — the body's command: the board of fx_next_step_story, then <entry> (next or
# _step) as the tree's binary. Its frame is the one the tree's swarm.sh hands the binary for _step
# on this board, read in the build through a stand-in binary: it passes every other call (such as
# _settings-load) to the real one, and for _step writes its environment and exits. So the run gets
# every setting and log path swarm.sh would give it. SWARMDEV_BIN is left out, and SWARMDEV_HOME is
# the stub plugin root. FX_EXPECT is the step line.
# That swarm.sh runs in the build, whose environment is the caller's but for what diff_run.sh's build
# sets and unsets, so it gets the command's CLAUDE_CONFIG_DIR (${ROOT}/claude-config) and none of the
# caller's names that move a frame path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE). The frame then names
# the fixture's own Claude projects folder and gh cache, as a run through swarm.sh does, never the caller's session logs.
nxf_body() {
  local bin line home="${ROOT}/stub-home"
  nxf_project; item stories/a.md 'status: ready' 'kind: code'
  bin="$(nxf_bin)"
  mkdir -p "${home}/bin"
  # shellcheck disable=SC2016 # the stub's own bash expands $1, $2, $# and $*
  printf '%s\n' 'if [ "$# $1 $2" = "2 _next-reads red" ]; then printf "no-agent-exit\t2\nexclude\t:(exclude)docs/\n"; exit 0; fi' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${home}/bin/swarm.sh"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _step ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${ROOT}/proj" bash "${TREE}/bin/swarm.sh" _step > /dev/null
  FX_ENV=(SWARM_REPORT_SECONDS=240 "SWARMDEV_HOME=${home}")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  FX_CWD="${ROOT}/proj"
  FX_CMD=("${bin}" "$1")
  FX_EXPECT="story a"
}
# next's body.
fx_next_body() { nxf_body next; }
# _step's body.
fx_step_body() { nxf_body _step; }
