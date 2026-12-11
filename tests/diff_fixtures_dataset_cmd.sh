# shellcheck shell=bash
# diff_fixtures_dataset_cmd.sh — tests/diff_run.sh's fixtures for swarm.sh dataset's own rules, the ones
# it keeps before it hands the writer its rows (internal/dataset/report.go, bash's dataset_report before
# it): its usage and agents.tsv stops, the stop when outcomes fails or gh is down, and the stories it
# skips and counts. Each but fx_dataset_args runs over dataset_scene (tests/diff_fixtures_dataset.sh),
# whose fixtures cover the writer. fx_dataset_cmd_body runs the command alone, on the binary where the tree has ported it.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# dataset_cmd_stub <sh line>... — put each <sh line> in front of dataset_scene's gh stub, so it can
# answer a call itself; every other call goes on to the scene's stub, as before.
dataset_cmd_stub() {
  mv "${ROOT}/bin/gh" "${ROOT}/bin/gh-dataset"
  printf '%s\n' '#!/bin/sh' "$@" "exec \"${ROOT}/bin/gh-dataset\" \"\$@\"" > "${ROOT}/bin/gh"
  chmod +x "${ROOT}/bin/gh"
}

# dataset_cmd_last <slug>... — a last run's .swarm/dataset.jsonl: one line for each <slug>, which a
# run that skips the slug keeps, and a run that reads it replaces.
dataset_cmd_last() {
  local slug
  for slug in "$@"; do
    printf '{"slug": "%s", "results": {"merged_at": "2026-10-01T00:00:00Z", "cost_usd": 1.5}}\n' "${slug}"
  done > "${ROOT}/proj/.swarm/dataset.jsonl"
}

# dataset_cmd_drop <call>... — take each <call> out of FX_CALLS, as dataset_scene set them, for a run
# that rightly does not make it.
dataset_cmd_drop() {
  local keep=() c d
  for c in "${FX_CALLS[@]}"; do
    for d in "$@"; do [[ "${c}" != "${d}" ]] || continue 2; done
    keep+=("${c}")
  done
  FX_CALLS=("${keep[@]}")
}

# The two stops before any read: an extra argument, in a project with agents.tsv, and no agents.tsv,
# in a project with none. Each prints its line and the exit it gave; the run exits as the last did.
# Neither reads gh.
fx_dataset_args() {
  local d
  for d in proj bare; do
    mkdir -p "${ROOT}/${d}/.claude/swarm" "${ROOT}/${d}/.swarm"
    git -C "${ROOT}/${d}" init -q
    : > "${ROOT}/${d}/.claude/swarm/config"
  done
  printf '2026-11-02\tcode\talpha\tclaude\topus\thigh\tsa\n' > "${ROOT}/proj/.swarm/agents.tsv"
  FX_CWD="${ROOT}/proj"
  # shellcheck disable=SC2016 # the inner bash expands $1, $2 and rc
  FX_CMD=(bash -c 'bash "$1" dataset extra; echo "exit $?"; cd "$2" || exit 9; bash "$1" dataset; rc=$?; echo "exit ${rc}"; exit "${rc}"' \
    _ "${TREE}/bin/swarm.sh" "${ROOT}/bare")
}

# gh is down: outcomes reads every story's PRs, then dataset's own list of alpha's merged PRs fails and
# so does gh auth status, so dataset stops at alpha, the first slug, and dataset.jsonl is left as the
# last run wrote it (the files stream does not list it).
fx_dataset_gh_down() {
  dataset_scene
  # shellcheck disable=SC2016 # the stub expands its arguments
  dataset_cmd_stub '[ "$1 $2" = "auth status" ] && exit 1' \
    '[ "$1 $2 $3 $5 $6" = "pr list --head --state merged" ] && exit 1'
  dataset_cmd_last alpha beta
  dataset_cmd_drop "gh pr list --head story/beta --state merged" "gh pr list --head story/gamma --state merged" \
    "gh pr list --head story/delta --state merged" "gh pr list --head story/${OUTCOMES_LONG} --state merged"
  FX_CALLS+=("gh auth status")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset)
}

# The stories dataset skips, while gh auth status passes, each counted in one line on stderr and each
# keeping its line from the last run:
#   beta     outcomes reads its PRs, then dataset's list of its merged PRs fails (gh auth status is
#            asked here, once for the run)
#   delta    its repo: names no repo under repos_dir, so neither outcomes nor dataset asks gh
#   gamma    every gh call for it fails, so outcomes cannot say whether it merged
#   the cut name  no story on the board or in its history
# alpha and OUTCOMES_LONG are written as fx_dataset writes them.
fx_dataset_skips() {
  dataset_scene
  outcomes_story delta ready "kind: code" "risk: high" "epic: e2" "repo: gone"
  # shellcheck disable=SC2016 # the stub expands its arguments
  dataset_cmd_stub '[ "$1 $2" = "auth status" ] && exit 0' \
    '[ "$1 $2 $3 $4" = "pr list --head story/gamma" ] && exit 1' \
    '[ "$1 $2 $3 $4 $5 $6" = "pr list --head story/beta --state merged" ] && exit 1'
  dataset_cmd_last beta delta gamma "${OUTCOMES_CUT}"
  dataset_cmd_drop "gh pr list --head story/delta" "gh pr list --head story/delta --state merged" \
    "gh pr list --head story/gamma --state merged"
  FX_CALLS+=("gh auth status")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset)
}

# outcomes fails: agents.tsv is there but no one can read it, so dataset stops before any gh call and
# dataset.jsonl is left as it was. The command is ${ROOT}/unreadable.sh, which takes the file's read
# mode away, runs dataset, and gives it back before it exits as dataset did, so diff_run.sh can read
# every file the run left. Run as root, the file reads anyway, and both trees write the file.
fx_dataset_outcomes_fail() {
  dataset_scene
  dataset_cmd_last alpha
  # shellcheck disable=SC2016 # the script expands $1 and $2 when it runs
  printf '%s\n' 'chmod 000 "$1"; bash "$2" dataset; rc=$?; chmod 644 "$1"; exit "${rc}"' > "${ROOT}/unreadable.sh"
  FX_CALLS=()
  FX_CMD=(bash "${ROOT}/unreadable.sh" "${ROOT}/proj/.swarm/agents.tsv" "${TREE}/bin/swarm.sh")
}

# Two merged stories whose text is empty once $(...) cuts its trailing newlines: gamma's file on the
# board has no bytes, and delta's last version, before a later commit deleted it, was two newlines.
# Each is skipped and counted as a story with no text, with the cut name, and keeps its line from the
# last run; dataset asks gh for neither.
fx_dataset_empty_text() {
  dataset_scene
  : > "${ROOT}/proj/docs/stories/gamma.md"
  printf '\n\n' > "${ROOT}/proj/docs/stories/delta.md"
  outcomes_git 2026-11-18T10:00:00Z commit -qm "Empty delta" -- docs/stories/delta.md
  outcomes_git 2026-11-18T11:00:00Z rm -q docs/stories/delta.md
  outcomes_git 2026-11-18T11:00:00Z commit -qm "Finish delta"
  dataset_cmd_last gamma delta
  dataset_cmd_drop "gh pr list --head story/gamma --state merged" "gh pr list --head story/delta --state merged"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset)
}

# fx_dataset_cmd_body — swarm.sh dataset alone over dataset_scene, both trees running the same
# command. A tree with bin/ported/dataset runs its binary directly as `dataset`, with the environment
# bash's binary_run hands `dataset` there (oc_frame, tests/diff_fixtures_outcomes_cmd.sh) and the
# tree's bin/gh-shim first on PATH, as swarm.sh puts it, so the gh call log is written as before. It
# never runs through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar awk, sed and
# perl for it. An older tree runs `swarm.sh dataset`, the bash. So stdout, stderr, exit, files and
# calls are all compared. Its FX_EXPECT is the writer's `wrote` line.
fx_dataset_cmd_body() {
  local line
  dataset_scene
  # As nopy_test.sh reads the kept stdout, where diff_run.sh writes the fixture root as <root>.
  FX_EXPECT="wrote 5 stories to <root>/proj/.swarm/dataset.jsonl"
  if [[ -f "${TREE}/bin/ported/dataset" ]]; then
    oc_frame "${ROOT}/dataset-frame.env" dataset
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/dataset-frame.env"
    rm -f "${ROOT}/dataset-frame.env"
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "$2" dataset' _ "${TREE}/bin/gh-shim" "$(moved_bin)")
  else
    FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset)
  fi
}
