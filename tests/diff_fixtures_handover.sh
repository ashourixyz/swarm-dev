# shellcheck shell=bash
# diff_fixtures_handover.sh — tests/diff_run.sh's fixtures for swarm.sh handover <dir> --memory <dir>, and
# the project tests/handover_test.sh's keep-list checks run it over (handover_keep_project, which that test
# sources this file for). The project's .swarm/ holds one file of each Keep kind (internal/handover/copy.go),
# an unknown file at the top and one in each kept folder, and one of each thing handover leaves out: a
# session log at the top and one under sessions/, an agent session id in agents.tsv and in events.tsv's
# free text, a file and a folder named like a credential, a credential file type, credential names in
# kept folders, state/ (with a token-named pane record), launch/, locks/, a lock and a pid file at depth,
# the lead's workspace records, auto-mode-done, and a symlink to a file and to a folder. The memory folder
# holds two notes and a file that is not .md. The board has an uncommitted edit, so board.patch has a hunk.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The board's epic, its HLD (a dated file name, as /hld writes it) and that HLD's slug, which names its
# co-author folder; an HLD the board held and finished (deleted), known only from git; the commits'
# date and the run's clock (SWARM_DASH_NOW), so both trees agree.
HANDOVER_EPIC=e1
HANDOVER_HLD=2026-01-02-big
HANDOVER_HLD_SLUG=big
HANDOVER_OLD_HLD=2025-12-01-old
HANDOVER_GIT_DATE="2026-01-02T03:04:05Z"
HANDOVER_NOW=1767323045
HANDOVER_SID="0c2d6b3b-5b21-4cde-9237-f3b84d4ed5ca"
HANDOVER_SID2="61062605-d9ac-48c9-9931-b28d3036c897"

# One file of each KEEP kind, and of each name each kind's pattern lists, as a path under .swarm/.
HANDOVER_KEEP_FILES=(
  agents.tsv events.tsv findings.tsv gh-calls.tsv run-times.tsv test-runs.tsv outcomes-prs.tsv red-heads.tsv retired.tsv
  gh-rate usage-reading release-memo origin-repo pull-failed
  conduct-e1.report.md handover-e1-2026-01-02.md handover-e1-2026-01-02-2.md upgrade-0.39.0.log
  board-state/stories/s1 board-state/epics/e1
  briefs/s1.md briefs/s1.goal.md briefs/s1.findings.md briefs/s1.held-findings.md briefs/s1.step-up briefs/s1.unsent
  briefs/fallback/s1.md briefs/e1/lead.md briefs/e1/skeptic-s1.md
  reviews/s1.md reviews/s1.md.prev reviews/s1.head reviews/s1.round.md reviews/s1.stop.md reviews/s1.stop.md.prev
  reviews/s1.stop.told reviews/s1.nudge.md reviews/fallback/s1.md
  lead/seen lead/next-seen lead/green lead/heads lead/events-at lead/merges lead/held lead/prs lead/bases lead/fixes
  lead/pr-heads lead/stuck lead/resend lead/usage-pending lead/usage-warned lead/stop-step lead/fix-main-abc1234.log
  lead/review-s1.restart lead/manual/s1 lead/resume/s1.md lead/resume/s1.out
  panes/review-s1 tells/s1.findings tells/s1.nudge.sent tells/s1.resume.undelivered tells/s1.findings.undelivered.md
  inbox/conduct-e1.md inbox/conduct-e1.reading.md inbox/conduct-e1.woke inbox/conduct-e1.upgrade
  closing/review-s1.log codex/s1.tail codex/release-1.2.tail escalated/s1 restack/s1 restack/s1.nudge.md restack/s1.tell.out
  versions/review-s1 optimise/board-optimise.md
  gh-cache/o--r/merged.json gh-cache/o--r/runs.json gh-cache/o--r/attempts/5-1.json gh-cache/o--r/commits/7-2026-01-01T00:00:00Z.json
  gh-cache/o--r/created/7.json gh-cache/o--r/head/7.json gh-cache/o--r/jobs/5-1.json gh-cache/o--r/logs/5-1.json
  gh-cache/o--r/non-fix/rule2-docs%2F-a1-b2.json gh-cache/o--r/pulls/7.json gh-cache/o--r/runs/7-2026-01-01T00:00:00Z.json
  gh-cache/o--r/runs/8.json gh-cache/o--r/runs/9-.json
  poll-cache/0a1b.json gh-etag/12-34.etag
  e1/survey.json e1/survey-lands.json e1/survey-constraints.json e1/survey-overlaps.json e1/lead.json e1/lead.json.partial
  e1/skeptic-s1.json e1/codex.json e1/critic.json e1/split-critic.json e1/split-pr e1/started/lead-e1
  2026-01-02-big/survey-code.json 2026-01-02-big/hld-lead.json 2026-01-02-big/base-rev 2026-01-02-big/writing-epics
  2025-12-01-old/hld-lead.json briefs/2025-12-01-old/hld-lead.md hld-old/review.md
  hld-big/ready hld-big/agreed hld-big/review.md hld-big/review-stale.md
  epic-e1/ready epic-e1/agreed epic-e1/review.md epic-e1/review-stale.md
)

# handover_unknown_files — the files no KEEP entry names, one line each, sorted: aws-export at the top,
# x.cfg in each folder HANDOVER_KEEP_FILES uses, aws-export.json beside the JSON records of a plan's
# folder and of gh-cache, and aws-export.md beside a plan's briefs, in inbox/ and (as .log) in closing/:
# names a pattern looser than its writer's would let through.
handover_unknown_files() {
  local f
  { echo aws-export; echo "${HANDOVER_EPIC}/aws-export.json"; echo gh-cache/o--r/pulls/aws-export.json
    echo "briefs/${HANDOVER_EPIC}/aws-export.md"; echo inbox/aws-export.md; echo closing/aws-export.log
    for f in "${HANDOVER_KEEP_FILES[@]}"; do [[ "${f}" != */* ]] || echo "${f%/*}/x.cfg"; done; } | LC_ALL=C sort -u
}

# handover_keep_project <project> <memory> — the project (a git repo whose first commit adds its board
# under docs/, a story, the epic, the HLD and the old HLD, and whose second deletes the old HLD, with the
# story's status changed since) and its .swarm/ as the header says, and the memory folder. Its git reads
# no user config, so no signer is asked.
handover_keep_project() {
  local p="$1" m="$2" s="$1/.swarm" f
  local g=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false -C "${p}")
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/docs/epics" "${p}/docs/hld"
  : > "${p}/.claude/swarm/config"
  echo '.swarm/' > "${p}/.gitignore"
  printf -- '---\nkind: code\nstatus: ready\nepic: %s\n---\n\n# s1\n' "${HANDOVER_EPIC}" > "${p}/docs/stories/s1.md"
  printf -- '---\nstatus: active\n---\n\n# %s\n' "${HANDOVER_EPIC}" > "${p}/docs/epics/${HANDOVER_EPIC}.md"
  printf -- '---\nstatus: agreed\n---\n\n# big\n' > "${p}/docs/hld/${HANDOVER_HLD}.md"
  printf -- '---\nstatus: agreed\n---\n\n# old\n' > "${p}/docs/hld/${HANDOVER_OLD_HLD}.md"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 "${g[@]}" init -q
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 "${g[@]}" add -A
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${HANDOVER_GIT_DATE}" GIT_COMMITTER_DATE="${HANDOVER_GIT_DATE}" \
    "${g[@]}" commit -q -m one
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 "${g[@]}" rm -q "docs/hld/${HANDOVER_OLD_HLD}.md"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${HANDOVER_GIT_DATE}" GIT_COMMITTER_DATE="${HANDOVER_GIT_DATE}" \
    "${g[@]}" commit -q -m "finish ${HANDOVER_OLD_HLD}"
  sed 's/^status: ready$/status: building/' "${p}/docs/stories/s1.md" > "${p}/s1.tmp" && mv "${p}/s1.tmp" "${p}/docs/stories/s1.md"
  # One of each KEEP kind, each holding its own path, so a copy is checked byte for byte.
  for f in "${HANDOVER_KEEP_FILES[@]}"; do mkdir -p "$(dirname "${s}/${f}")"; printf '%s\n' "${f}" > "${s}/${f}"; done
  printf '2026-01-01\tcode\ts1\tclaude\topus\thigh\t%s\n' "${HANDOVER_SID}" > "${s}/agents.tsv"
  printf '2026-01-01T10:00:00Z\trestart\ts1\tw1:p1\tok (resumed session %s)\n' "${HANDOVER_SID2}" > "${s}/events.tsv"
  while IFS= read -r f; do mkdir -p "$(dirname "${s}/${f}")"; printf 'unknown %s\n' "${f}" > "${s}/${f}"; done < <(handover_unknown_files)
  # Session logs: one at the top, one under sessions/ (never read, so its text need not be gzip's).
  mkdir -p "${s}/sessions"
  echo '{"session":"log"}' > "${s}/run.jsonl"
  echo '{"session":"log"}' > "${s}/sessions/2026-01-01-s1-${HANDOVER_SID}.jsonl.gz"
  # Named like a credential: a file, a folder, a credential file type, and two in kept folders whose
  # shape a KEEP entry matches.
  echo 'not-a-real-token' > "${s}/gh-token.txt"
  mkdir -p "${s}/secrets"; echo 'not-a-real-secret' > "${s}/secrets/x"
  echo 'not-a-real-key' > "${s}/deploy.pem"
  echo 'not-a-real-token' > "${s}/briefs/x-token.md"
  echo 'not-a-real-key' > "${s}/${HANDOVER_EPIC}/aws-key.json"
  # This machine's own: pane records (one in a token-named file), a launch wrapper, a lock folder, a
  # lock and a pid file at depth, the lead's pid and workspace records, auto-mode-done.
  mkdir -p "${s}/state" "${s}/launch" "${s}/locks" "${s}/merge-o-r-main.lock"
  echo 'w1:p1 s1' > "${s}/state/build"
  echo 'w7:p7 hidden' > "${s}/state/token-pane"
  echo 'export ANTHROPIC_API_KEY=launch-env-value' > "${s}/launch/s1.1"
  echo 'held' > "${s}/locks/merge"
  echo '12347' > "${s}/merge-o-r-main.lock/pid"
  echo 'held' > "${s}/panes/review-s1.lock"; echo '12348' > "${s}/closing/review-s1.pid"
  echo '12345' > "${s}/lead/pid"; echo 'w3' > "${s}/lead/workspace"; echo 'w4' > "${s}/lead/agents-workspace"
  echo '2026-01-01' > "${s}/auto-mode-done"
  # Symlinks, to a file and to a folder.
  ln -s agents.tsv "${s}/link-file"; ln -s briefs "${s}/link-dir"
  # The memory folder: two notes, one at depth, and a file that is not .md.
  mkdir -p "${m}/sub"
  echo 'a note' > "${m}/lead.md"; echo 'a deeper note' > "${m}/sub/deep.md"; echo '{"x": 1}' > "${m}/settings.json"
}

# handover_fx <gh pr list's answer: up|down> — the fixture's project and memory under ROOT, gh and herdr
# stubs, and the command: handover into ROOT/h, a folder outside the project, with --memory. herdr
# lists an agent in this project's panes, one in another's, and one only the token-named record names.
# The board's folder holds an untracked file on none of its paths (docs/notes.md), which board.patch
# leaves out: a patch that took the board's whole folder would take it.
handover_fx() {
  local P="${ROOT}/proj"
  handover_keep_project "${P}" "${ROOT}/mem"
  echo 'not the board' > "${P}/docs/notes.md"
  # shellcheck disable=SC2016 # each stub's own sh expands $1 and $2
  if [[ "$1" == up ]]; then
    printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "pr list" ] || exit 1' \
      "echo '[{\"number\":7,\"title\":\"Add s1\",\"headRefName\":\"story/s1\",\"isDraft\":false,\"url\":\"https://github.com/o/r/pull/7\"}]'" \
      > "${ROOT}/gh-stub"
  else
    printf '%s\n' '#!/bin/sh' 'echo "gh: could not reach api.github.com" >&2' 'exit 1' > "${ROOT}/gh-stub"
  fi
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "agent list" ] || exit 1' \
    "echo '{\"result\":{\"agents\":[{\"name\":\"s1\",\"pane_id\":\"w1:p1\"},{\"name\":\"other\",\"pane_id\":\"w9:p9\"},{\"name\":\"hidden\",\"pane_id\":\"w7:p7\"}]}}'" \
    > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/gh-stub" "${ROOT}/herdr-stub"
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-stub"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=(HERDR_ENV=1 "SWARM_DASH_NOW=${HANDOVER_NOW}")
  FX_CALLS=("gh pr list" "herdr agent list")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" handover "${ROOT}/h" --memory "${ROOT}/mem")
}

# Its FX_EXPECT is the line the copy prints once it has written every part, so tests/nopy_test.sh
# knows the command did its work under its stubs.
fx_handover() {
  handover_fx up
  FX_EXPECT="handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 63 paths skipped"
}
# gh's PR list fails: snapshot.md says so, and the copy is the same.
fx_handover_gh_down() { handover_fx down; }

# herdr's agent list fails inside a pane, and no --memory: snapshot.md says herdr gave no list, and the
# handover has no memory/.
fx_handover_herdr() {
  handover_fx up
  printf '%s\n' '#!/bin/sh' 'exit 1' > "${ROOT}/herdr-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" handover "${ROOT}/h")
}

# swarm.sh run from another repository's folder, SWARM_PROJECT naming the project, outside a herdr pane:
# gh runs in the project, so its PR list is the project's. The gh stub logs the folder it ran in to
# ROOT/gh-dirs and titles its PR with that folder's name, so both land in the files compared.
fx_handover_elsewhere() {
  local o="${ROOT}/other"
  handover_fx up
  mkdir -p "${o}"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -c init.defaultBranch=main -C "${o}" init -q
  # shellcheck disable=SC2016 # the stub's own sh expands $1, $2 and PWD
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "pr list" ] || exit 1' "pwd -P >> '${ROOT}/gh-dirs'" \
    'echo "[{\"number\":7,\"title\":\"Add s1 in ${PWD##*/}\",\"headRefName\":\"story/s1\",\"isDraft\":false,\"url\":\"https://github.com/o/r/pull/7\"}]"' \
    > "${ROOT}/gh-stub"
  FX_CWD="${o}"
  FX_ENV=("SWARM_PROJECT=${ROOT}/proj" "SWARM_DASH_NOW=${HANDOVER_NOW}")
  FX_CALLS=("gh pr list")
}

# HANDOVER_REFUSALS: fx_handover_refusals' runs, each swarm.sh handover ($1) with its exit after it, $2 the
# fixture root: the usage refusals (no folder, a flag, two folders, --memory with no folder), --memory
# that is no folder, an out folder that is a file or holds one, one inside the project (made, then
# removed), an empty one there already (kept), one in a worktree of the project's repo (made, then
# removed), one in .swarm/'s real folder and one in the memory folder, and a project in no git repo.
# shellcheck disable=SC2016 # the inner bash expands its own variables
HANDOVER_REFUSALS='sw="$1"; r="$2"
run() { bash "${sw}" handover "$@"; echo "exit $?"; }
run
run --bogus
run "${r}/a" "${r}/b"
run "${r}/h" --memory
run "${r}/h" --memory "${r}/nomem"
run "${r}/afile"
run "${r}/full"
run "${r}/proj/inside"
run "${r}/proj/keep"
run "${r}/wt/h"
run "${r}/sw/h"
run "${r}/mem/h" --memory "${r}/mem"
SWARM_PROJECT="${r}/nogit" bash "${sw}" handover "${r}/h"; echo "exit $?"'

# Each refusal before the copy, in one run: what each says and exits, which out folders it left, and the
# events.tsv lines. The project's .swarm/ is a link to ROOT/sw, so a folder in .swarm/'s real folder is
# outside the project; ROOT/wt is a worktree of the project's repo; ROOT/nogit is a project with no git.
fx_handover_refusals() {
  local P="${ROOT}/proj" n="${ROOT}/nogit"
  handover_keep_project "${P}" "${ROOT}/mem"
  mv "${P}/.swarm" "${ROOT}/sw"; ln -s "${ROOT}/sw" "${P}/.swarm"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "${P}" worktree add -q --detach "${ROOT}/wt"
  mkdir -p "${P}/keep" "${ROOT}/full" "${n}/.claude/swarm" "${n}/docs/stories"
  : > "${ROOT}/afile"; : > "${ROOT}/full/x"; : > "${n}/.claude/swarm/config"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${HANDOVER_REFUSALS}" _ "${TREE}/bin/swarm.sh" "${ROOT}")
}

# The body: fx_handover's run without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every program the bash handover started. A
# tree with bin/ported/handover runs its binary's handover entry directly, with the frame binary_run
# hands it (the board's paths as board_paths gives them for docs/); an older tree runs bash's
# handover_report, sourced with merge.sh's within and board_paths, binary.sh's binary_run and swarm.sh's
# main_checkout and board_rel. Neither logs an events.tsv line, as swarm.sh's main would. Its FX_EXPECT
# is fx_handover's.
fx_handover_body() {
  local p
  handover_fx up
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 63 paths skipped"
  if [[ ! -f "${TREE}/bin/ported/handover" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; BOARD="$2/docs"; BOARD_IN_REPO=1
      die() { echo "swarm: $*" >&2; exit 1; }
      eval "$(sed -n -e "/^main_checkout()/,/^}/p" -e "/^board_rel()/p" "$1/bin/swarm.sh")"
      . "$1/bin/lib/binary.sh" && . "$1/bin/lib/merge.sh" && . "$1/bin/lib/handover.sh" &&
      handover_report "$3" --memory "$4"' _ "${TREE}" "${p}" "${ROOT}/h" "${ROOT}/mem")
    return 0
  fi
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_BOARD_PATHS=$(printf '%s\n' docs/stories/ docs/epics/ docs/hld/ docs/Board.base docs/.obsidian/ 'docs/retros/*.md')")
  FX_CMD=("$(reader_plugin_bin)" handover "${ROOT}/h" --memory "${ROOT}/mem")
}
