# shellcheck shell=bash
# diff_fixtures_dataset.sh — tests/diff_run.sh's fixtures for swarm.sh dataset, and for the writer
# behind it: the binary's _dataset entry against bin/lib/dataset.py, the helper it replaces. Each runs
# over dataset_scene: outcomes_scene's project (tests/diff_fixtures_outcomes.sh) with each story's
# merge on its default branch and origin, and gh answering outcomes' list of each story's PRs with
# each merged PR's merge commit and headlines, and dataset's own list of its merged PRs alike.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# dataset_slugs — the stories dataset reads over the scene, each merged with its story readable; the
# cut name outcomes keeps has no story, so dataset skips it. A function, as diff_run.sh sources this
# file before diff_fixtures_outcomes.sh, which sets OUTCOMES_LONG.
dataset_slugs() { echo "alpha beta gamma delta ${OUTCOMES_LONG}"; }
# DATASET_DELTA_LONG: delta's second commit subject, with a backslash, long enough that gh cuts its
# headline; DATASET_DELTA_CUT is the headline gh gives for it.
DATASET_DELTA_LONG='Delta: part \ two, a subject long enough that gh cuts its headline short'
DATASET_DELTA_CUT='Delta: part \\ two, a subject long enough that gh cuts its h…'

# dataset_lines <file> <n> — <n> numbered lines in <file> under the project, its folder made.
dataset_lines() {
  mkdir -p "$(dirname "${ROOT}/proj/$1")"
  seq "$2" | sed 's/^/line /' > "${ROOT}/proj/$1"
}

# dataset_commit <date> <subject> — commit what changed under the project's src/ and docs/ at <date>,
# and print its sha. The scene's .swarm/ logs stay untracked, as a project's .gitignore keeps them.
dataset_commit() {
  outcomes_git "$1" add -A src docs
  outcomes_git "$1" commit -qm "$2"
  outcomes_git "$1" rev-parse HEAD
}

# dataset_scene — outcomes_scene, then each story's PR merged on the project's default branch, in
# each way dataset tells apart:
#   alpha    a squash, gh's merge commit on the branch
#   beta     a squash whose PR deletes beta's story, which is not counted; gh's merge commit is not on
#            the branch, so its `(#2)` subject finds it. An earlier PR of beta's merged too.
#   gamma    a merge commit, `Merge pull request #3 ...`, and no merge commit from gh
#   delta    a rebase of two commits, which gh's headlines match, the second cut short
#   OUTCOMES_LONG  a squash that also changes its epic's file, which is not counted
# The branch is then cloned to a bare origin, so dataset's fetch finds it. FX_GH answers dataset's
# merged lists from ${ROOT}/merged-<slug>.tsv, as its --jq writes them, and outcomes' list of each
# story's PRs from ${ROOT}/all-<slug>.tsv: outcomes_scene's answer with each PR's merge commit and
# headlines from merged-<slug>.tsv after it, and a line for each merged PR it lacks (beta's #7). So
# a tree whose dataset reads its own merged lists and one that takes them from outcomes write the
# same dataset.jsonl. Every other call goes through outcomes_scene's stub.
dataset_scene() {
  local P="${ROOT}/proj" alpha delta long side merge branch slug
  outcomes_scene
  dataset_lines src/alpha.txt 3
  alpha="$(dataset_commit 2026-11-10T13:00:00Z "Alpha (#1)")"
  dataset_lines src/beta.txt 5
  rm "${P}/docs/stories/beta.md"
  dataset_commit 2026-11-10T14:00:00Z "Beta, the rung (#2)" > /dev/null
  dataset_lines src/gamma.txt 4
  outcomes_git 2026-11-10T15:00:00Z add -A src
  side="$(outcomes_git 2026-11-10T15:00:00Z commit-tree "$(outcomes_git 2026-11-10T15:00:00Z write-tree)" -p HEAD -m "Gamma")"
  merge="$(outcomes_git 2026-11-10T15:00:00Z commit-tree "${side}^{tree}" -p HEAD -p "${side}" -m "Merge pull request #3 from o/story/gamma")"
  outcomes_git 2026-11-10T15:00:00Z update-ref HEAD "${merge}"
  dataset_lines src/delta.txt 6
  dataset_commit 2026-11-10T16:00:00Z $'Delta: part one\nand a second line' > /dev/null
  dataset_lines src/delta.txt 9
  delta="$(dataset_commit 2026-11-10T16:00:00Z "${DATASET_DELTA_LONG}")"
  dataset_lines src/long.txt 2
  dataset_lines docs/epics/e2.md 40
  long="$(dataset_commit 2026-11-17T10:00:00Z "Long story (#5)")"
  branch="$(outcomes_git 2026-11-17T10:00:00Z symbolic-ref --short HEAD)"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git clone -q --bare "${P}" "${ROOT}/origin.git"
  outcomes_git 2026-11-17T10:00:00Z remote add origin "${ROOT}/origin.git"
  outcomes_git 2026-11-17T10:00:00Z fetch -q origin
  outcomes_git 2026-11-17T10:00:00Z remote set-head origin "${branch}"

  # gh's merged PRs per story: url, mergedAt, merge commit and headlines joined by \001, as
  # dataset's --jq writes them (@tsv doubling a backslash).
  printf '%s\t%s\t%s\t%s\n' "${OUTCOMES_PR}/1" 2026-11-02T15:00:00Z "${alpha}" 'Alpha' > "${ROOT}/merged-alpha.tsv"
  printf '%s\t%s\t%s\t%s\n' "${OUTCOMES_PR}/2" 2026-11-05T10:00:00Z deadbeefdeadbeefdeadbeefdeadbeefdeadbeef $'Beta\001the rung' \
    "${OUTCOMES_PR}/7" 2026-11-03T10:00:00Z 0123456789012345678901234567890123456789 'Beta, first try' > "${ROOT}/merged-beta.tsv"
  printf '%s\t%s\t\t%s\n' "${OUTCOMES_PR}/3" 2026-11-07T12:00:00Z 'Gamma' > "${ROOT}/merged-gamma.tsv"
  printf '%s\t%s\t%s\t%s\n' "${OUTCOMES_PR}/4" 2026-11-08T15:00:00Z "${delta}" $'Delta: part one\001'"${DATASET_DELTA_CUT}" > "${ROOT}/merged-delta.tsv"
  printf '%s\t%s\t%s\t%s\n' "${OUTCOMES_PR}/5" 2026-11-17T10:00:00Z "${long}" 'Long story' > "${ROOT}/merged-${OUTCOMES_LONG}.tsv"
  mv "${ROOT}/bin/gh" "${ROOT}/bin/gh-outcomes"
  for slug in $(dataset_slugs); do
    "${ROOT}/bin/gh-outcomes" pr list --head "story/${slug}" | dataset_all "${ROOT}/merged-${slug}.tsv" > "${ROOT}/all-${slug}.tsv"
  done
  # shellcheck disable=SC2016 # the stub's own shell expands its arguments
  printf '%s\n' '#!/bin/sh' \
    'if [ "$1 $2 $3 $5 $6" = "pr list --head --state merged" ]; then' \
    "  cat \"${ROOT}/merged-\${4#story/}.tsv\" 2>/dev/null; exit 0" \
    'fi' \
    "if [ \"\$1 \$2 \$3 \$5 \$6\" = \"pr list --head --state all\" ] && [ -f \"${ROOT}/all-\${4#story/}.tsv\" ]; then" \
    "  cat \"${ROOT}/all-\${4#story/}.tsv\"; exit 0" \
    'fi' \
    "exec \"${ROOT}/bin/gh-outcomes\" \"\$@\"" > "${ROOT}/bin/gh"
  chmod +x "${ROOT}/bin/gh"
}

# dataset_all <merged file> — outcomes' answer for a story on stdin, each PR's line with the merge
# commit and headlines its line in <merged file> gives after it, then a MERGED line for each PR of
# <merged file> the answer lacks, created and closed when it merged, with no check.
dataset_all() {
  awk -F'\t' -v OFS='\t' -v merged="$1" '
    BEGIN { while ((getline l < merged) > 0) { split(l, f, "\t"); n++; url[n] = f[1]; at[f[1]] = f[2]; oid[f[1]] = f[3]; heads[f[1]] = f[4] } }
    { seen[$1] = 1; print $0, oid[$1], heads[$1] }
    END { for (i = 1; i <= n; i++) if (!(url[i] in seen)) print url[i], "MERGED", at[url[i]], at[url[i]], 0, "", "", at[url[i]], 0, oid[url[i]], heads[url[i]] }'
}

# Every story's line, cost_usd a fraction (alpha's build and its subagent, beta's two builds), and
# the skipped cut name on stderr.
fx_dataset() { dataset_scene; FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset); }

# A last run's file: a line for a story no longer readable, with fractional values nested in its
# results, which stays as json.loads read it; a line for alpha, which this run's record replaces;
# and a line that is no JSON, which is dropped.
fx_dataset_kept() {
  dataset_scene
  printf '%s\n' \
    '{"slug": "retired", "was_easy": null, "results": {"merged_at": "2026-10-01T00:00:00Z", "cost_usd": 1.5, "nested": {"ratios": [0.25, 1e-07, 12345.678, -0.0], "deep": {"z": 2.5e+300, "a": [{"b": 0.1}]}}}}' \
    '{"slug": "alpha", "results": {"merged_at": "2026-01-01T00:00:00Z", "cost_usd": 99.99}}' \
    'not json' > "${ROOT}/proj/.swarm/dataset.jsonl"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dataset)
}

# dataset_build_env — the environment the build's swarm.sh outcomes runs with, as diff_run.sh gives
# a command: no SWARM_ setting of the caller's, the scene's gh first on PATH, today pinned, and make
# test's binary only for a tree with no .git, which its swarm.sh would otherwise build. The reports'
# budget check is off, as diff_run.sh turns it off for a command.
dataset_build_env() {
  local bin=()
  [[ -e "${TREE}/.git" || -z "${SWARMDEV_BIN:-}" ]] || bin=("SWARMDEV_BIN=${SWARMDEV_BIN}")
  env -i PATH="${ROOT}/bin:${PATH}" HOME="${HOME}" TMPDIR="${ROOT}" TZ=UTC SWARM_DASH_NOW="${OUTCOMES_NOW}" \
    CLAUDE_CONFIG_DIR="${ROOT}/claude-config" ${bin[@]+"${bin[@]}"} \
    SWARMDEV_REPORT_BUDGET=off "$@"
}

# fx_dataset_body — the writer alone over dataset_scene, with the arguments and environment bash's
# dataset_report handed it there: SWARM_ROWS is swarm.sh outcomes' rows over the scene, run in the
# build, and SWARM_PRS each merged story's lines from gh, after its slug and repo. A tree with
# bin/ported/_dataset runs `swarm.sh _dataset`; an older tree runs the Python. No gh call is made.
fx_dataset_body() {
  local P rows prs="" slug line
  dataset_scene
  P="$(cd "${ROOT}/proj" && pwd -P)"
  rows="$(cd "${P}" && dataset_build_env bash "${TREE}/bin/swarm.sh" outcomes)"
  rows="$(sed '/^$/,$d' <<< "${rows}")"
  for slug in $(dataset_slugs); do
    while IFS= read -r line; do prs+="${slug}"$'\t'"${P}"$'\t'"${line}"$'\n'; done < "${ROOT}/merged-${slug}.tsv"
  done
  FX_CALLS=()
  FX_ENV+=("SWARM_ROWS=${rows}" "SWARM_PRS=${prs}"
    "SWARM_FINDING_REVIEWERS=codex fallback code-review ci conductor lead skeptic critic split-critic escaped")
  # As nopy_test.sh reads the kept stdout, where diff_run.sh writes the fixture root as <root>.
  FX_EXPECT="wrote 5 stories to <root>/proj/.swarm/dataset.jsonl"
  local args=("${P}/docs" "${P}/.swarm/agents.tsv" "${P}/.swarm/events.tsv" "${P}/.swarm/findings.tsv"
    "${ROOT}/claude-config/projects" "${P}/.swarm/sessions" "${P}/.swarm/dataset.jsonl")
  if [[ -f "${TREE}/bin/ported/_dataset" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _dataset "${args[@]}")
  else
    FX_CMD=(python3 "${TREE}/bin/lib/dataset.py" "${args[@]}")
  fi
}
