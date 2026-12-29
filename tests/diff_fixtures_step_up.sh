# shellcheck shell=bash
# diff_fixtures_step_up.sh — tests/diff_run.sh's fixtures for `swarm.sh step-up <slug> <trigger>
# [findings]` by hand, `_step-up` (ladder_step's form: SWARM_STALL_READS read, a failure partway exits
# STEP_UP_PARTWAY) and `step-up --resume <slug>` (bin/lib/lifecycle.sh's step_up, step_up_story,
# step_up_resume, start_rung and step_up_failed). A base and a head that port step-up must print the
# same lines, exit the same way, write the same files (events.tsv, agents.tsv, the .swarm/briefs/s.step-up
# marker and the rung's brief s.md) and make the same herdr and gh calls. Each fixture runs in
# tests/diff_fixtures_start_callers.sh's project (callers_project, callers_builder) with
# escalate_ladder = sonnet,opus,fable and story s's code build on sonnet, whose rung is code on opus.
# A fixture with more than one run (fx_step_up_refused, fx_step_up_resume_none) builds a project per
# case under ROOT/<case> and runs each in turn, so each case's refusal is its own.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SU_LADDER: the config line every fixture's project has but the empty ladder's case.
SU_LADDER="escalate_ladder = sonnet,opus,fable"
# SU_PR: the open PR on story/s in fx_step_up_ci_red.
SU_PR=https://github.com/o/proj/pull/7
# SU_START: the rung's start, on opus, as the herdr call log has it.
SU_START="herdr agent start s --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus"

# su_project [config line]... — callers_project's project with story s ready, kind: code, its config
# SU_LADDER (or the [config line]s given), and callers_builder's worktree and code build on sonnet with
# no session; gh lists no PR on story/s.
su_project() {
  [[ $# -gt 0 ]] || set -- "${SU_LADDER}"
  callers_project ready code "$@"
  callers_builder sonnet -
}

# su_edit <file> <sed program> — <file> rewritten by <sed program>, on GNU and BSD sed alike.
su_edit() { sed -e "$2" "$1" > "$1.tmp" && mv "$1.tmp" "$1"; }

# su_gh_first <call words>|<reply> — the gh stub's first answer, ahead of callers_builder's.
su_gh_first() { { printf '%s\n' "$1"; cat "${ROOT}/gh"; } > "${ROOT}/gh.tmp" && mv "${ROOT}/gh.tmp" "${ROOT}/gh"; }

# su_findings — ROOT/findings.md, the findings a tell was sending when the build stepped up.
su_findings() { printf '%s\n' "- a.sh: the loop never ends (su finding)" > "${ROOT}/findings.md"; }

# su_marker <first line> [closed] — the .step-up marker a step-up that closed the builder left.
su_marker() {
  mkdir -p "${P}/.swarm/briefs"
  { printf '%s\npid 1\n' "$1"; [[ -z "${2:-}" ]] || echo closed; } > "${P}/.swarm/briefs/s.step-up"
}

# su_lead_hold — s under the lead's hold: a hold line with outcome lead (<why>), as hold --lead logs it.
su_lead_hold() { printf '2026-11-01T00:00:00Z\thold\ts\t-\tlead (waits for the design)\n' > "${P}/.swarm/events.tsv"; }

# su_marker_empty — a .step-up marker with nothing in it, so no rung to start.
su_marker_empty() { mkdir -p "${P}/.swarm/briefs"; : > "${P}/.swarm/briefs/s.step-up"; }

# su_marker_locked — a closed step-up's marker, and its lock held by another step-up still writing its
# pid (step_lock's folder with no pid file), which step_lock never takes over.
su_marker_locked() { su_marker "no-pr sonnet opus code" closed; mkdir -p "${P}/.swarm/locks/step-up-s"; }

# su_kept_herdr — FX_HERDR a wrapper over the start stub whose pane close fails with a server error,
# with the old builder s listed idle in pane w:9 of tab w:t9, which its tab record e names, and no tab
# labelled e (as tests/diff_fixtures_close_pane.sh's fx_close_pane_open has it).
su_kept_herdr() {
  echo "s w:9 idle" > "${H}/agents"
  mkdir -p "${P}/.swarm/state"; echo "w:9 s" > "${P}/.swarm/state/e"
  cat > "${ROOT}/herdr-kept" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t9","label":"other"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:9","tab_id":"w:t9"}]}}' ;;
  "pane close") echo '{"error":{"code":"server_error","message":"pane close failed"}}' >&2; exit 1 ;;
  *) exec "${ROOT}/herdr-stub" "\$@" ;;
esac
STUB
  chmod +x "${ROOT}/herdr-kept"
  FX_HERDR="${ROOT}/herdr-kept"
}

# A findings step-up: the file's findings are pasted into the opus rung's brief, under Open findings.
fx_step_up_findings() {
  su_project; su_findings
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s findings-3 "${ROOT}/findings.md")
  FX_CALLS=("gh pr list" "${SU_START}")
  FX_EXPECT="stepped up: s from sonnet to opus (code), in <root>/proj-wt/s"
}

# A ci-red step-up with an open PR whose check failed: the brief lists the failing check.
fx_step_up_ci_red() {
  su_project
  su_gh_first "pr list|[{\"state\":\"OPEN\",\"url\":\"${SU_PR}\",\"autoMergeRequest\":null}]"
  echo "pr checks|- test: https://github.com/o/proj/actions/runs/1" >> "${ROOT}/gh"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s ci-red-2)
  FX_CALLS=("gh pr checks ${SU_PR}" "${SU_START}")
}

# A no-pr step-up: the brief says no PR is open on story/s.
fx_step_up_no_pr() {
  su_project
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s no-pr)
  FX_CALLS=("gh pr list" "${SU_START}")
}

# A stalled step-up run as ladder_step runs it, `_step-up`, with SWARM_STALL_READS from wait --stall: the
# marker and the escalate line end with its reads, bg=1 among them.
fx_step_up_stalled_auto() {
  su_project
  FX_ENV+=("SWARM_STALL_READS=bg=1 test=0 sign=0")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _step-up s stalled)
  FX_CALLS=("${SU_START}")
}

# A stalled step-up by hand with SWARM_STALL_READS set: it is ignored, and the reads are taken fresh
# through stall_reads before the close (all 0 here).
fx_step_up_stalled_hand() {
  su_project
  FX_ENV+=("SWARM_STALL_READS=bg=1 test=0 sign=0")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s stalled)
  FX_CALLS=("herdr pane process-info" "${SU_START}")
}

# su_case <case> <setup>... — su_project under ROOT/<case> (its own origin, worktree, gh answers and
# stubs), then <setup> run there, all in a subshell with ROOT, P and H that case's.
su_case() {
  local c="$1"; shift
  mkdir -p "${ROOT}/${c}"
  ( ROOT="${ROOT}/${c}" su_case_build "$@" ) > /dev/null
}
# su_case_build <setup>... — su_case's body, under the case's ROOT.
su_case_build() { su_project; "$@"; }

# su_cases <command words> -- <case> <args>... — the fixture's command over the cases su_case built:
# from each case's project, in turn, `swarm.sh <command words> <args>`, its stdout and stderr each
# headed by the case's name, then `<case>: exit <n>`. A herdr stub (state in ROOT/h) and the claude
# stub are shared, and gh's stub is the case's own, picked by the -R repo the call names (with none,
# gh fails).
su_cases() {
  local words=()
  while [[ "$1" != -- ]]; do words+=("$1"); shift; done; shift
  mkdir -p "${ROOT}/h"
  start_herdr_stub "${ROOT}/herdr-stub" "${ROOT}/h"
  start_claude_stub "${ROOT}/bin"
  # shellcheck disable=SC2016 # the stub expands its own variables
  printf '%s\n' '#!/bin/sh' 'r=; p=; for a in "$@"; do [ "$p" = -R ] && r="$a"; p="$a"; done' \
    '[ -n "$r" ] || exit 1' 'exec "${r%/*}/gh-stub" "$@"' > "${ROOT}/gh-by-repo"
  chmod +x "${ROOT}/gh-by-repo"
  FX_CWD="${ROOT}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-by-repo"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead FX_TOKEN=fx
    SWARM_SLEEP_SCALE=0.01 GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
  # shellcheck disable=SC2016 # the inner bash expands its own variables
  FX_CMD=(bash -c 'sh="$1" n="$2"; shift 2; w=("${@:1:n}"); shift "${n}"
while [ $# -gt 0 ]; do c="$1" a="$2"; shift 2; echo "== ${c}"; echo "== ${c}" >&2
  (cd "$c/proj" && exec bash "${sh}" "${w[@]}" ${a}); echo "${c}: exit $?"; done' _ \
    "${TREE}/bin/swarm.sh" "${#words[@]}" "${words[@]}" "$@")
}

# Each refusal step-up makes before it closes anything, one run each, every other check passing:
# a trigger that is none of STEP_UP_TRIGGERS, escalate_ladder empty, a build at the ladder's top rung,
# a newest agents.tsv line for s that is no build (a critic's), s not ready, s kind: lead, s held_by:,
# s under the lead's hold (a hold line with outcome lead), no worktree, a merged PR on story/s, and gh
# failing to list them. Each prints its own refusal and exits 1, and nothing is closed or written.
fx_step_up_refused() {
  su_case trigger true
  su_case ladder su_edit "${ROOT}/ladder/proj/.claude/swarm/config" '/escalate_ladder/d'
  su_case top su_edit "${ROOT}/top/proj/.swarm/agents.tsv" 's/sonnet/fable/'
  su_case nobuild su_edit "${ROOT}/nobuild/proj/.swarm/agents.tsv" 's/	code	/	critic	/'
  su_case notready su_edit "${ROOT}/notready/proj/docs/stories/s.md" 's/^status: ready$/status: building/'
  su_case lead su_edit "${ROOT}/lead/proj/docs/stories/s.md" 's/^kind: code$/kind: lead/'
  su_case heldby su_edit "${ROOT}/heldby/proj/docs/stories/s.md" 's/^epic: e$/epic: e\
held_by: [p]/'
  su_case hold su_lead_hold
  su_case nowt git -C "${ROOT}/nowt/proj" worktree remove --force "${ROOT}/nowt/proj-wt/s"
  su_case merged su_gh_first "pr list|[{\"state\":\"MERGED\",\"url\":\"${SU_PR}\",\"autoMergeRequest\":null}]"
  su_case ghfail su_edit "${ROOT}/ghfail/gh" '/^pr list/d'
  su_cases step-up s -- trigger "no-op" ladder no-pr top no-pr nobuild no-pr notready no-pr lead no-pr \
    heldby no-pr hold no-pr nowt no-pr merged no-pr ghfail no-pr
  FX_CALLS=("gh pr list -R <root>/top/origin.git" "gh pr list -R <root>/nobuild/origin.git"
    "gh pr list -R <root>/merged/origin.git" "gh pr list -R <root>/ghfail/origin.git")
}

# herdr cannot close the old builder's pane: refused as no step-up, the marker and findings copy gone,
# no step-up:failed line and no rung started.
fx_step_up_pane_kept() {
  su_project; su_findings; su_kept_herdr
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s findings-3 "${ROOT}/findings.md")
  FX_CALLS=("herdr pane close w:9")
}

# The old builder is closed, then herdr refuses every start of the rung: exit 1, a step-up:failed line,
# and the marker kept, ending `closed`, for step-up --resume.
fx_step_up_partway() {
  su_project
  printf 'start refused\n%.0s' 1 2 3 4 5 > "${H}/start-fail"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s no-pr)
  FX_CALLS=("herdr agent start s")
}

# fx_step_up_partway through `_step-up`: the step-up failed line, exit STEP_UP_PARTWAY (4), and the note
# to story s's conductor conduct-e, which herdr lists in a pane of this project, through tell.
fx_step_up_auto_partway() {
  su_project
  printf 'start refused\n%.0s' 1 2 3 4 5 > "${H}/start-fail"
  echo "conduct-e w:5 idle" > "${H}/agents"
  mkdir -p "${P}/.swarm/state"; echo "w:5 conduct-e" > "${P}/.swarm/state/conduct-e"
  FX_ENV+=(SWARM_NOTE_WAKE_SECS=1)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _step-up s no-pr)
  FX_CALLS=("herdr agent start s" "herdr agent prompt w:5")
}

# step-up --resume after a step-up that closed the builder: the marker's rung starts with the findings
# kept beside it, the marker and findings copy go, and escalate is logged.
fx_step_up_resume() {
  su_project
  su_marker "findings-3 sonnet opus code" closed
  printf '%s\n' "- a.sh: the loop never ends (su finding)" > "${P}/.swarm/briefs/s.findings.md"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up --resume s)
  FX_CALLS=("gh pr list" "${SU_START}")
}

# step-up --resume with nothing to start, one run each: no marker, an empty marker (the lock freed), and
# a marker whose lock another step-up holds (a lock folder still waiting for its pid). Each refuses with
# nothing started.
fx_step_up_resume_none() {
  su_case none true
  su_case empty su_marker_empty
  su_case locked su_marker_locked
  su_cases step-up --resume -- none s empty s locked s
}

# The body, for tests/nopy_list.txt: on a tree with bin/ported/_step-up, fx_step_up_findings's step-up
# through the tree's binary straight, as `_step-up s findings-3 <file>`, with the frame that tree's
# swarm.sh hands it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh) and swarm.sh's gh shim first on its
# PATH, never through swarm.sh, whose own start runs awk. Its stderr and exit are dropped and its stdout
# kept, which nopy_test.sh reads for FX_EXPECT. A tree without the marker runs the same step-up as
# `swarm.sh _step-up s findings-3 <file>`, the bash, its stderr and exit dropped too, so the two trees
# run one step-up and every stream is compared.
fx_step_up_body() {
  local line
  FX_EXPECT="stepped up: s from sonnet to opus (code), in <root>/proj-wt/s"
  su_project; su_findings
  FX_CALLS=("${SU_START}")
  if ! tree_runs "${TREE}" _step-up; then
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c '(bash "$@") 2> /dev/null; exit 0' _ "${TREE}/bin/swarm.sh" _step-up s findings-3 "${ROOT}/findings.md")
    return 0
  fi
  oc_frame "${ROOT}/su-frame.env" _step-up
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/su-frame.env"
  rm -f "${ROOT}/su-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'PATH="$1/bin/gh-shim:${PATH}"; shift; (exec -a swarm.sh "$@") 2> /dev/null; exit 0' _
    "${TREE}" "$(moved_bin)" _step-up s findings-3 "${ROOT}/findings.md")
}
