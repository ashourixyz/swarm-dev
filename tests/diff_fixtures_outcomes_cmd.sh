# shellcheck shell=bash
# diff_fixtures_outcomes_cmd.sh — tests/diff_run.sh's fixtures for swarm.sh outcomes' own rules, past
# its rows and join: its usage stops, how it reads each story's kind and whether the story is finished,
# and the .swarm/outcomes-prs.tsv cache of a finished story's PRs (outcomes_report in
# bin/lib/reports.sh). Each runs on outcomes_scene's project (tests/diff_fixtures_outcomes.sh), whose
# only finished story is alpha, the one a merge deleted. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# OC_CACHE: the cache file under the scene's project.
OC_CACHE=.swarm/outcomes-prs.tsv

# oc_asked — set OC_ASKED to the scene's gh pr list calls for the slugs no cache fixture finishes, as
# outcomes_scene names them in FX_CALLS. It runs at fixture time, since the scene's file may be sourced
# after this one.
oc_asked() {
  OC_ASKED=("gh pr list --head story/delta" "gh pr list --head story/${OUTCOMES_LONG}" "gh pr list --head story/${OUTCOMES_CUT}")
}

# oc_prs <slug> — the slug's PRs as outcomes_report keeps them in the cache, from the scene's gh stub:
# each PR's first eight fields space-separated, the PRs joined by commas.
oc_prs() { "${ROOT}/bin/gh" pr list --head "story/$1" | cut -f1-8 | tr '\t' ' ' | paste -sd, -; }

# oc_finish <date> <slug>... — take each slug's story off the board in one commit, so outcomes reads it
# as finished: its last version in git is not empty.
oc_finish() {
  local when="$1" files=() s; shift
  for s in "$@"; do files+=("docs/stories/${s}.md"); done
  outcomes_git "${when}" rm -q "${files[@]}"
  outcomes_git "${when}" commit -qm "Finish $*"
}

# oc_runs <n> — FX_CMD: swarm.sh outcomes run <n> times in one fixture, each run's stdout after a
# "run <i>" line; a run that fails ends the command with its exit.
oc_runs() {
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'for ((i = 1; i <= $2; i++)); do echo "run ${i}"; bash "$1" outcomes || exit; done' _
    "${TREE}/bin/swarm.sh" "$1")
}

# fx_outcomes_cache — the cache read and written over three runs. alpha's line is seeded as an earlier
# run wrote it (its newest build's day and the builds that day, 2026-11-02/1), so no run asks gh for
# alpha. beta and gamma finish, with every PR merged and no check running, so the first run asks gh for
# them and caches them, and the second asks gh for neither. Then gamma is built again on its newest
# build's day: its key goes from 2026-11-07/1 to 2026-11-07/2, so the third run asks gh for gamma
# again and writes its new line, and still asks for neither alpha nor beta. The scene's other slugs
# are asked on every run.
fx_outcomes_cache() {
  local P="${ROOT}/proj"
  outcomes_scene
  oc_finish 2026-11-12T12:00:00Z beta gamma
  printf 'alpha\t2026-11-02/1\t%s\n' "$(oc_prs alpha)" > "${P}/${OC_CACHE}"
  oc_asked
  FX_CALLS=("gh pr list --head story/beta" "gh pr list --head story/gamma" "${OC_ASKED[@]}")
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'for i in 1 2 3; do
      [[ "${i}" != 3 ]] || printf "%s\n" "$2" >> "$3"
      echo "run ${i}"; bash "$1" outcomes || exit
    done' _ "${TREE}/bin/swarm.sh" $'2026-11-07\tcode\tgamma\tclaude\topus\thigh\t-' "${P}/.swarm/agents.tsv")
}

# fx_outcomes_cache_open — a finished story with an open PR (beta) and one whose PR has a check still
# running (gamma): over two runs neither is cached, so both runs ask gh for both. alpha, finished with
# everything done, is cached by the first run and not asked for by the second.
fx_outcomes_cache_open() {
  outcomes_scene
  oc_finish 2026-11-12T12:00:00Z beta gamma
  # shellcheck disable=SC2016 # the stub's own shell expands $4 and $@
  printf '%s\n' '#!/bin/sh' 'case "$4" in' \
    "  story/beta) printf '${OUTCOMES_PR}/2\\tOPEN\\t\\t2026-11-04T12:00:00Z\\t0\\t2026-11-04T12:05:00Z/2026-11-04T12:25:00Z/SUCCESS\\t2026-11-04T11:50:00Z\\t\\t0\\n'; exit 0 ;;" \
    "  story/gamma) printf '${OUTCOMES_PR}/3\\tMERGED\\t2026-11-07T12:00:00Z\\t2026-11-07T10:00:00Z\\t0\\t2026-11-07T10:05:00Z//\\t2026-11-07T09:50:00Z\\t2026-11-07T12:00:00Z\\t1\\n'; exit 0 ;;" \
    'esac' "exec '${ROOT}/bin/gh' \"\$@\"" > "${ROOT}/bin/gh-open"
  chmod +x "${ROOT}/bin/gh-open"
  FX_GH="${ROOT}/bin/gh-open"
  oc_asked
  FX_CALLS=("gh pr list --head story/alpha" "gh pr list --head story/beta" "gh pr list --head story/gamma" "${OC_ASKED[@]}")
  oc_runs 2
}

# fx_outcomes_cache_bad — the cache path is a folder: alpha, finished, is read from gh, the write fails
# with outcomes' warning line on stderr, and the run still exits 0. The second run reads alpha from gh
# again and warns again.
fx_outcomes_cache_bad() {
  outcomes_scene
  mkdir -p "${ROOT}/proj/${OC_CACHE}"
  oc_runs 2
}

# fx_outcomes_cache_off — SWARM_GH_CACHE set empty turns the cache off: both runs ask gh for alpha,
# and neither writes outcomes-prs.tsv or the gh-cache folder.
fx_outcomes_cache_off() {
  outcomes_scene
  FX_ENV+=(SWARM_GH_CACHE=)
  oc_runs 2
}

# fx_outcomes_usage — each stop before any read, with its exit printed: a --since that is no
# YYYY-MM-DD, --since with no value and a stray argument stop at the usage line, and with no agents.tsv
# outcomes stops naming it. No gh call is made.
fx_outcomes_usage() {
  outcomes_scene
  FX_CALLS=()
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'for a in "--since 11/20/2026" --since stray; do
      bash "$1" outcomes ${a}; echo "outcomes ${a}: exit $?"
    done
    rm "$2"; bash "$1" outcomes; echo "no agents.tsv: exit $?"' _ "${TREE}/bin/swarm.sh" "${ROOT}/proj/.swarm/agents.tsv")
}

# fx_outcomes_kinds — how a story's kind and its gh read come out. beta is kind: lead with
# escalated_from: code (default), so its kind is code, the " (default)" cut; gamma has no kind: line, and
# its state file's kind: docs is its kind; delta names a repo: that is not there, so gh is not asked
# for it and its PR state is unknown; ghost, a build in agents.tsv, has no story on the board or in its
# history, so it has no kind (no code default), is not finished, and gh's empty answer is not marked
# asked, so story_merged is empty, not false.
fx_outcomes_kinds() {
  local P="${ROOT}/proj"
  outcomes_scene
  outcomes_story beta ready "kind: lead" "escalated_from: code (default)" "epic: e1"
  outcomes_story gamma blocked "epic: e2"
  mkdir -p "${P}/.swarm/board-state/stories"
  printf 'kind: docs\n' > "${P}/.swarm/board-state/stories/gamma"
  outcomes_story delta ready "kind: code" "risk: high" "epic: e2" "repo: nosuch"
  printf '2026-11-18\tcode\tghost\tclaude\topus\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
  FX_CALLS=("gh pr list --head story/alpha" "gh pr list --head story/beta" "gh pr list --head story/gamma"
    "gh pr list --head story/${OUTCOMES_LONG}" "gh pr list --head story/${OUTCOMES_CUT}" "gh pr list --head story/ghost"
    "gh pr list -R o/r --state merged --limit 1000")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes)
}

# fx_outcomes_empty_text — stories whose text is empty once $(...) cuts its trailing newlines: beta a
# zero-byte file on the board, gamma a newline-only one, and delta and the long slug deleted by a merge
# whose last versions were a zero-byte and a newline-only file. outcomes tests the text, not the file,
# so none of the four takes the code default for kind, none is finished (so none is cached), and none
# is marked asked, though gh answers for each.
fx_outcomes_empty_text() {
  local P="${ROOT}/proj" kept side merge
  outcomes_scene
  : > "${P}/docs/stories/beta.md"
  printf '\n' > "${P}/docs/stories/gamma.md"
  : > "${P}/docs/stories/delta.md"
  printf '\n' > "${P}/docs/stories/${OUTCOMES_LONG}.md"
  outcomes_git 2026-11-12T08:00:00Z commit -qam "Empty the stories"
  # A merge commit whose second parent deletes delta and the long slug, as a PR merge does.
  outcomes_git 2026-11-12T12:00:00Z rm -q docs/stories/delta.md "docs/stories/${OUTCOMES_LONG}.md"
  kept="$(outcomes_git 2026-11-12T12:00:00Z write-tree)"
  side="$(outcomes_git 2026-11-12T11:00:00Z commit-tree "${kept}" -p HEAD -m "Finish delta and the long story")"
  merge="$(outcomes_git 2026-11-12T12:00:00Z commit-tree "${kept}" -p HEAD -p "${side}" -m "Merge pull request #10 from o/story/delta")"
  outcomes_git 2026-11-12T12:00:00Z update-ref HEAD "${merge}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes)
}

# oc_frame <out> [<command>] — write to <out> the environment bash's binary_run hands <command>
# (outcomes by default) on this tree, one NAME=value line each: the SWARMDEV_ frame (its die and fields
# files empty, as at a nested level, and less the word that says swarm.sh dispatched it) and the gh shim's SWARM_GH_ settings, which name the command. It
# runs the tree's swarm.sh <command> in the fixture's build, with SWARMDEV_BIN a wrapper that writes its
# environment for <command> and runs the tree's binary for
# every other entry (swarm.sh's own start runs a few), so the run reads and writes nothing of the
# scene's. dataset_build_env (tests/diff_fixtures_dataset.sh) gives the run the environment
# diff_run.sh gives a command.
oc_frame() {
  local wrap="${ROOT}/oc-frame" P cmd="${2:-outcomes}"
  P="$(cd "${ROOT}/proj" && pwd -P)"
  # shellcheck disable=SC2016 # the wrapper's own shell expands its variables
  printf '%s\n' '#!/bin/sh' '[ "$1" = "${OC_CMD}" ] || exec "${OC_REAL}" "$@"' 'env > "${OC_OUT}"' > "${wrap}"
  chmod +x "${wrap}"
  (cd "${P}" && dataset_build_env SWARMDEV_BIN="${wrap}" OC_REAL="$(moved_bin)" OC_OUT="${ROOT}/oc-env" OC_CMD="${cmd}" \
    bash "${TREE}/bin/swarm.sh" "${cmd}")
  rm -f "${wrap}"
  { grep -E '^(SWARMDEV_|SWARM_GH_)' "${ROOT}/oc-env" | grep -vE '^SWARMDEV_(BIN|DIE_FILE|FIELDS_FILE|DISPATCHED)='
    printf '%s\n' SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=; } > "$1"
  rm -f "${ROOT}/oc-env"
}

# fx_outcomes_body — outcomes alone over outcomes_scene, both trees running the same command. A tree
# with bin/ported/outcomes runs its binary directly as `outcomes`, with oc_frame's environment and the
# tree's bin/gh-shim first on PATH, before diff_run.sh's shims, as swarm.sh puts it, so the gh call
# log is written as before. It never runs through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar awk, sed and perl for it. An older tree runs `swarm.sh outcomes`, the
# bash. So stdout, stderr, exit, files and calls are all compared. Its FX_EXPECT is the rows' header.
fx_outcomes_body() {
  local line
  outcomes_scene
  FX_EXPECT="${OJ_HEADER}"
  if [[ -f "${TREE}/bin/ported/outcomes" ]]; then
    oc_frame "${ROOT}/oc-frame.env"
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/oc-frame.env"
    rm -f "${ROOT}/oc-frame.env"
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "$2" outcomes' _ "${TREE}/bin/gh-shim" "$(moved_bin)")
  else
    FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes)
  fi
}
