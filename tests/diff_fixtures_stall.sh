# shellcheck shell=bash
# diff_fixtures_stall.sh — tests/diff_run.sh's fixtures for the stall rule, which stall_py
# (bin/lib/agents.sh) runs: bin/lib/stall_py.py on a base before the port, the binary's _stall entry
# (internal/stall) on a head after it. Each wait fixture builds stall_scene's builder
# (tests/diff_fixtures_stall_scene.sh), STALL_FX_SCENE minutes quiet, adds events.tsv lines about it,
# and runs `swarm.sh wait --stall <agent> 1`. The 1 ms timeout has run out by the first stall check, so
# the wait makes that one check and ends: exit 3 with its stalled line, whose minutes count from the
# newest sign of life the rule took, or exit 1 when the builder is busy. Each line is logged a whole
# number of minutes ago, so its minutes hold while the run starts. Each makes herdr's agent list call,
# so FX_CALLS names it. HOME and git's global config are an empty folder and file of the fixture's own,
# so no signer of the machine's is asked. fx_stall_body runs the entry alone, for tests/nopy_test.sh.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STALL_FX_SCENE: how many minutes quiet stall_scene's builder is, past stall_minutes (30), so a wait
# with no newer sign reports it.
STALL_FX_SCENE=46
# STALL_FX_SKIPPED: the events.tsv kinds the stall rule never takes as a sign of life, whatever the outcome.
STALL_FX_SKIPPED="nudge resume resend incident pane-closed usage-limit pr-opened first-green tell:nudge tell:note board-pr board-pr:merge"

# stall_fx_ago <minutes> — the UTC time that many minutes before now, as events.tsv writes it.
stall_fx_ago() {
  local t=$(( $(date +%s) - $1 * 60 ))
  date -u -d "@${t}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "${t}" +%Y-%m-%dT%H:%M:%SZ
}

# stall_fx_scene <slug> — stall_scene's builder <slug> under ROOT, and the command: the wait script on
# agent <slug>, in its project, with the scene's environment. The tree's binary is built here, where a
# git checkout builds it, so the wait does not. diff_run.sh has loaded stall_scene with this file.
stall_fx_scene() {
  stall_scene "${ROOT}/scene" "$1" "${STALL_FX_SCENE}"
  mkdir -p "${ROOT}/home"; : > "${ROOT}/home/.gitconfig"
  # shellcheck disable=SC2016 # the inner bash expands $1
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${SCENE_PROJ}"; FX_HERDR="${SCENE_BIN}/herdr"
  FX_ENV=("${SCENE_ENV[@]}" "PATH=${SCENE_BIN}:${PATH}" "HOME=${ROOT}/home" "GIT_CONFIG_GLOBAL=${ROOT}/home/.gitconfig" GIT_CONFIG_NOSYSTEM=1)
  stall_fx_wait_script
  FX_CMD=(bash "${ROOT}/wait.sh" "${TREE}/bin/swarm.sh" "$1")
  FX_CALLS=("herdr agent list")
}

# stall_fx_wait_script — write ${ROOT}/wait.sh <swarm.sh> <agent>: run `<swarm.sh> wait --stall <agent> 1`
# in the cwd and exit as it did, its stdout and stderr passed through. The epoch second pane_check
# writes after a pane's checksum in .swarm/panes/, which differs between two runs, becomes <epoch>, and
# so does an events.tsv line's time in epoch seconds (fx_stall_epoch's).
stall_fx_wait_script() {
  cat > "${ROOT}/wait.sh" <<'WAIT'
#!/usr/bin/env bash
rc=0
bash "$1" wait --stall "$2" 1 || rc=$?
[[ ! -f .swarm/events.tsv ]] || perl -pi -e 's/^\d+\t/<epoch>\t/' .swarm/events.tsv
for f in .swarm/panes/*; do [[ ! -f "${f}" ]] || perl -pi -e 's/\t\d+(\t|$)/\t<epoch>$1/' "${f}"; done
exit "${rc}"
WAIT
}

# stall_fx_skipped <target> <minutes> — events.tsv lines on <target>, each <minutes> ago, that the rule
# skips: each skipped kind with an ok outcome, a tell and a tell:findings it refused, a tell whose ok
# is not the whole outcome, a line of four columns, a line of six and a story line whose time no
# reader takes.
stall_fx_skipped() {
  local at k
  at="$(stall_fx_ago "$2")"
  for k in ${STALL_FX_SKIPPED}; do printf '%s\t%s\t%s\tw:me\tok\n' "${at}" "${k}" "$1"; done
  printf '%s\ttell\t%s\tw:me\t%s is still working\n' "${at}" "$1" "$1"
  printf '%s\ttell:findings\t%s\tw:me\tdie: no pane\n' "${at}" "$1"
  printf '%s\ttell\t%s\tw:me\tok, then failed ~~ n=1\n' "${at}" "$1"
  printf '%s\tstory\t%s\tw:me\n' "${at}" "$1"
  printf '%s\tstory\t%s\tw:me\tok\textra\n' "${at}" "$1"
  printf 'soon\tstory\t%s\tw:me\tok\n' "$1"
}

# Every line the rule skips, 35 minutes ago, after the scene's 46: the stalled line says 46.
fx_stall_skipped() {
  stall_fx_scene s-a
  stall_fx_skipped s-a 35 >> "${SCENE_PROJ}/.swarm/events.tsv"
}

# An ok tell 40 minutes ago, its ISO time read and its tail dropped, with the skipped lines newer: 40.
fx_stall_iso() {
  stall_fx_scene s-a
  { printf '%s\ttell\ts-a\tw:me\tok ~~ n=2\n' "$(stall_fx_ago 40)"; stall_fx_skipped s-a 33; } >> "${SCENE_PROJ}/.swarm/events.tsv"
}

# A story line 38 minutes ago in epoch seconds, after an older ISO one: 38.
fx_stall_epoch() {
  stall_fx_scene s-a
  printf '%s\tstory\ts-a\tw:me\tok\n%s\tstory\ts-a\tw:me\tok\n' "$(stall_fx_ago 44)" "$(( $(date +%s) - 38 * 60 ))" \
    >> "${SCENE_PROJ}/.swarm/events.tsv"
}

# A sign 5 minutes ago: no stall, and the wait ends busy, exit 1.
fx_stall_busy() {
  stall_fx_scene s-a
  printf '%s\tstart\ts-a\tw:me\tok\n' "$(stall_fx_ago 5)" >> "${SCENE_PROJ}/.swarm/events.tsv"
}

# Story s-b's second builder, s-b-done2: herdr and agents.tsv name it so, and its story is s-b's, by the
# -done2 the rule drops. A line on s-b 37 minutes ago and one on s-b-done2 39 minutes ago: 37, the
# newest of the slug's and the name's.
fx_stall_done2() {
  stall_fx_scene s-b
  perl -pi -e 's/"name":"s-b"/"name":"s-b-done2"/' "${SCENE_BIN}/herdr"
  perl -pi -e 's/\ts-b\t/\ts-b-done2\t/' "${SCENE_PROJ}/.swarm/agents.tsv"
  mv "${SCENE_PROJ}/.swarm/panes/s-b" "${SCENE_PROJ}/.swarm/panes/s-b-done2"
  printf '%s\ttell\ts-b\tw:me\tok\n%s\tstory\ts-b-done2\tw:me\tok\n' "$(stall_fx_ago 37)" "$(stall_fx_ago 39)" \
    >> "${SCENE_PROJ}/.swarm/events.tsv"
  FX_CMD=(bash "${ROOT}/wait.sh" "${TREE}/bin/swarm.sh" s-b-done2)
}

# For tests/nopy_test.sh: `swarm.sh _stall` alone, on age over an events.tsv holding each line the rule
# skips. Its stdout, stderr and exit are dropped, and a tree with no bin/ported/_stall runs nothing, so
# both trees match; nopy_test.sh checks it starts no python3.
fx_stall_body() {
  diff_empty_project
  stall_fx_skipped s-a 35 > "${ROOT}/proj/.swarm/events.tsv"
  if tree_runs "${TREE}" _stall; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
    # shellcheck disable=SC2016 # the inner bash expands $1 and $2
    FX_CMD=(bash -c 'bash "$1/bin/swarm.sh" _stall "$2" age s-a s-a "$(date +%s)" > /dev/null 2>&1; exit 0' _ "${TREE}" \
      "${ROOT}/proj/.swarm/events.tsv")
  else
    FX_CMD=(true)
  fi
}
