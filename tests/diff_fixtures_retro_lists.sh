# shellcheck shell=bash
# diff_fixtures_retro_lists.sh — tests/diff_run.sh's fixtures for the five lists swarm.sh retro prints
# (findings, incidents, memories, reaped and recurring, each now a Go section with its marker under
# bin/sections/retro/), the oracle each list's port was judged on. retro_scene reaches every rule of the
# five lists; fx_retro_lists_empty gives each list nothing to read; fx_retro_lists_fail makes two lists
# fail. None makes a gh or herdr call, so FX_CALLS names none. fx_retro_lists and fx_retro_lists_empty
# expect the last list's heading, `## recurring` (FX_EXPECT), so tests/nopy_test.sh sees retro run every
# list and exit 0. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The v0.1.0 commit's date, so the window starts on 2026-11-19 in each run and on each tree.
RL_TAG_DATE="2026-11-19T12:00:00Z"
# The board's commits after the tag: a story added, then deleted by a merge.
RL_BOARD_DATE="2026-11-21T12:00:00Z"
RL_MERGE_DATE="2026-11-22T12:00:00Z"
# SWARM_DASH_NOW: 2026-11-25T12:00:00Z, the recurring list's today. TZ=UTC makes every local day the
# day its UTC stamp names.
RL_NOW=1795608000

# rl_git <date> <git args...> — git with its names and dates pinned and no user config, so no signer
# is asked and each commit is the same on each tree.
rl_git() {
  local at="$1"; shift
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${at}" GIT_COMMITTER_DATE="${at}" \
    git -c user.name=t -c user.email=t@t "$@"
}

# rl_project — diff_fixtures_cmds.sh's empty project on branch main, with a tagged commit v0.1.0 and
# origin/HEAD naming origin/main at it, so retro finds the tag itself (no --since).
rl_project() {
  diff_empty_project
  local P="${ROOT}/proj"
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  rl_git "${RL_TAG_DATE}" -C "${P}" commit -q --allow-empty -m one
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.1.0
  rl_origin
}

# rl_origin — point origin/main at main's head, and origin/HEAD at origin/main.
rl_origin() {
  git -C "${ROOT}/proj" update-ref refs/remotes/origin/main refs/heads/main
  git -C "${ROOT}/proj" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
}

# rl_run — retro over the project, with the memory folder ROOT/memory. Its second line names the
# tree's commit, which differs between two trees, so a loop in builtins masks it as <writer>;
# pipefail keeps retro's exit. stderr is retro's own.
rl_run() {
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${RL_NOW}")
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'set -o pipefail; w="written by swarm.sh at " n=0
    bash "$1" retro --memory "$2" | while IFS= read -r l || [[ -n "${l}" ]]; do
      n=$((n + 1)); [[ ${n} -ne 2 || "${l}" != "${w}"* ]] || l="${w}<writer>"; printf "%s\n" "${l}"; done' \
    _ "${TREE}/bin/swarm.sh" "${ROOT}/memory")
}

# retro_scene — rl_project with a board, an events.tsv, a findings.tsv and a memory folder that reach
# every rule of the five lists. Each line below says which list shows it, or which rule leaves it out.
retro_scene() {
  rl_project
  local P="${ROOT}/proj" M="${ROOT}/memory" S="${ROOT}/proj/docs/stories"
  # The board: a story still on it carries one finding, and a checks: test-gap story that a merge
  # deleted carries another and gives test-gap its check.
  mkdir -p "${S}"
  printf -- '---\nstatus: ready\n---\n\nFix it: a story on the board carries this.\n' > "${S}/open-story.md"
  printf -- '---\nstatus: ready\nchecks: test-gap\n---\n\nFix it: a merged story carried this.\n' > "${S}/check-test-gap.md"
  rl_git "${RL_BOARD_DATE}" -C "${P}" add docs
  rl_git "${RL_BOARD_DATE}" -C "${P}" commit -q -m "add two stories"
  rl_git "${RL_BOARD_DATE}" -C "${P}" switch -q -c story/check-test-gap
  rl_git "${RL_BOARD_DATE}" -C "${P}" rm -q docs/stories/check-test-gap.md
  rl_git "${RL_BOARD_DATE}" -C "${P}" commit -q -m "finish check-test-gap"
  rl_git "${RL_MERGE_DATE}" -C "${P}" switch -q main
  rl_git "${RL_MERGE_DATE}" -C "${P}" merge -q --no-ff -m "merge check-test-gap" story/check-test-gap
  rl_origin

  # events.tsv: time, kind, target, -, outcome (then " ~~ " and its fields).
  local T=$'\t'
  {
    # reaped: three for tests/a_test.sh (with slug= and role=, with role= alone, with neither), one each
    # for codex-s2 and codex-s3 (counted most first, then by name).
    echo "2026-11-20T09:00:00Z${T}reap${T}tests/a_test.sh${T}-${T}TIMEOUT after 600s ~~ slug=s1 role=builder"
    echo "2026-11-21T10:00:00Z${T}reap${T}codex-s3${T}-${T}timed out after 10 min ~~ slug=s3"
    echo "2026-11-20T10:00:00Z${T}reap${T}tests/a_test.sh${T}-${T}TIMEOUT after 600s"
    echo "2026-11-21T09:00:00Z${T}reap${T}codex-s2${T}-${T}timed out after 10 min ~~ slug=s2 attempt=2"
    echo "2026-11-22T10:00:00Z${T}reap${T}tests/a_test.sh${T}-${T}TIMEOUT after 1800s ~~ role=review"
    # reaped leaves out: a bad time, a time with no offset, a line before the tag, a short line.
    echo "not-a-time${T}reap${T}codex-bad${T}-${T}timed out after 10 min"
    echo "2026-11-22T10:00:00${T}reap${T}codex-naive${T}-${T}timed out after 10 min"
    echo "2026-11-18T10:00:00Z${T}reap${T}codex-old${T}-${T}timed out after 10 min"
    echo "2026-11-20T10:00:00Z${T}reap${T}codex-short"
    # incidents, stepped in: listed oldest first, cause - for a line with none.
    echo "2026-11-22T08:00:00Z${T}incident${T}-${T}-${T}user-caught: the README named a gone flag ~~ cause=docs"
    echo "2026-11-20T08:00:00Z${T}incident${T}-${T}-${T}lead-hand: restarted a stuck builder ~~ cause=stall"
    echo "2026-11-21T08:00:00Z${T}incident${T}-${T}-${T}lead-hand: merged by hand"
    # incidents, the others: stalled with cause=load twice (first and last day), stalled with no cause,
    # an outcome with no colon, and a stalled step-up.
    echo "2026-11-23T09:30:00Z${T}incident${T}conduct-f${T}-${T}stalled: no output for 30m ~~ cause=load"
    echo "2026-11-20T09:30:00Z${T}incident${T}conduct-e${T}-${T}stalled: no output for 30m ~~ cause=load"
    echo "2026-11-21T09:30:00Z${T}incident${T}conduct-e${T}-${T}stalled: no output for 45m"
    echo "2026-11-21T10:30:00Z${T}incident${T}conduct-g${T}-${T}pane gone"
    echo "2026-11-21T11:00:00Z${T}escalate${T}s4${T}-${T}ok (stalled: sonnet -> opus)"
    # incidents leaves out: another step-up, a retry, a bad time, a line before the tag (an incident
    # and a stalled step-up), and a line of six fields.
    echo "2026-11-21T12:00:00Z${T}escalate${T}s5${T}-${T}ok (review-rounds: sonnet -> opus)"
    echo "2026-11-21T12:30:00Z${T}escalate${T}s6${T}-${T}ok (attempt 2)"
    echo "yesterday${T}incident${T}-${T}-${T}lead-hand: a bad time ~~ cause=other"
    echo "2026-11-18T08:00:00Z${T}incident${T}-${T}-${T}lead-hand: before the tag ~~ cause=other"
    echo "2026-11-18T11:00:00Z${T}escalate${T}s7${T}-${T}ok (stalled: sonnet -> opus)"
    echo "2026-11-21T13:00:00Z${T}incident${T}-${T}-${T}lead-hand: six fields${T}extra"
  } > "${P}/.swarm/events.tsv"

  # findings.tsv: date, kind, pr, text, outcome, reviewer, then a decline's reason.
  {
    # findings shows the open out-of-scope and deferred declines, newest first.
    echo "2026-11-20${T}docs${T}o/r#1${T}the README names a gone flag${T}declined${T}codex${T}out-of-scope"
    echo "2026-11-21${T}test-gap${T}o/r#2${T}no test for the empty folder${T}declined${T}code-review${T}deferred"
    # findings leaves out: a decline a later fixed row closes, one before the tag, one for another
    # reason, one a story on the board carries and one a merged story carried.
    echo "2026-11-20${T}style${T}o/r#3${T}a later fix closes this${T}declined${T}codex${T}out-of-scope"
    echo "2026-11-22${T}style${T}o/r#3${T}a later fix closes this${T}fixed${T}codex"
    echo "2026-11-18${T}docs${T}o/r#4${T}declined before the tag${T}declined${T}codex${T}out-of-scope"
    echo "2026-11-20${T}nit${T}o/r#5${T}a wrong decline${T}declined${T}codex${T}wrong"
    echo "2026-11-20${T}docs${T}o/r#6${T}a story on the board carries this${T}declined${T}codex${T}out-of-scope"
    echo "2026-11-20${T}docs${T}o/r#7${T}a merged story carried this${T}declined${T}codex${T}deferred"
    # recurring: ci on 4 PRs (one a row from before the outcome column), then docs on 3 PRs under its
    # folded names (docs-stale and an escaped stale-docs; o/r#10 twice, as a URL once), and no check.
    echo "2026-11-20${T}ci${T}o/r#50${T}a red check${T}fixed${T}ci"
    echo "2026-11-20${T}ci${T}o/r#51${T}a red check${T}fixed${T}ci"
    echo "2026-11-21${T}ci${T}o/r#52${T}a red check${T}fixed${T}ci"
    echo "2026-11-21${T}ci${T}o/r#53${T}a row from before the outcome column"
    echo "2026-11-20${T}docs-stale${T}o/r#10${T}a stale line${T}fixed${T}codex"
    echo "2026-11-21${T}docs-stale${T}https://github.com/o/r/pull/10/files${T}a stale line${T}fixed${T}codex"
    echo "2026-11-21${T}docs-stale${T}o/r#11${T}a stale line${T}fixed${T}codex"
    echo "2026-11-22${T}stale-docs${T}o/r#12${T}a stale line${T}escaped${T}escaped"
    # recurring leaves out: test-gap on 3 PRs, whose checks: story a merge deleted; lint on 2 PRs;
    # flaky on 2 PRs in the window, with one before the tag and one after today; and a row whose
    # reviewer is no reviewer.
    echo "2026-11-20${T}test-gap${T}o/r#20${T}no test${T}fixed${T}codex"
    echo "2026-11-21${T}missing-case${T}o/r#21${T}no test${T}fixed${T}codex"
    echo "2026-11-22${T}test-gap${T}o/r#22${T}no test${T}fixed${T}codex"
    echo "2026-11-20${T}lint${T}o/r#30${T}a lint error${T}fixed${T}codex"
    echo "2026-11-21${T}lint${T}o/r#31${T}a lint error${T}fixed${T}codex"
    echo "2026-11-10${T}flaky${T}o/r#40${T}a flaky test${T}fixed${T}codex"
    echo "2026-11-20${T}flaky${T}o/r#41${T}a flaky test${T}fixed${T}codex"
    echo "2026-11-21${T}flaky${T}o/r#42${T}a flaky test${T}fixed${T}codex"
    echo "2026-11-30${T}flaky${T}o/r#43${T}a flaky test${T}fixed${T}codex"
    echo "2026-11-21${T}lint${T}o/r#32${T}a lint error${T}fixed${T}nobody"
  } > "${P}/.swarm/findings.tsv"

  # memories lists a note tagged at the top level, one tagged under metadata: (with a quoted value and
  # a trailing comment), one with "swarm" in its name, and a tagged one with no name: or description:.
  # It skips, and counts: an untagged note, one tagged under another block, and one with no front
  # matter. It never reads MEMORY.md, a subfolder (named like a note, with a tagged note in it) or a .jsonl.
  mkdir -p "${M}/h-folder.md"
  printf -- '---\nname: wait-on-ci\ndescription: wait on CI with wait-pr\nproject: swarm-dev\n---\nbody\n' > "${M}/a-tagged.md"
  printf -- '---\nname: board-links\ndescription: "keep board links as markdown"\nmetadata:\n  type: feedback\n\n  # a comment\n  project: "swarm-dev" # the tag\n---\n' > "${M}/b-metadata.md"
  printf -- '---\nname: lunch\ndescription: a note of my own\nproject: other\n---\n' > "${M}/c-untagged.md"
  printf -- '---\nname: Swarm load\ndescription: keep the machine cool\n---\n' > "${M}/d-word.md"
  printf -- '---\nproject: swarm-dev\n---\nname: not front matter\n' > "${M}/e-nodesc.md"
  printf -- '---\nname: elsewhere\ndescription: tagged under another block\nother:\n  project: swarm-dev\n---\n' > "${M}/f-elsewhere.md"
  printf -- 'name: swarm with no front matter\n' > "${M}/g-nofm.md"
  printf -- '---\nproject: swarm-dev\n---\n- [a](a-tagged.md)\n' > "${M}/MEMORY.md"
  printf -- '---\nname: nested\ndescription: in a subfolder\nproject: swarm-dev\n---\n' > "${M}/h-folder.md/nested.md"
  printf '{"project": "swarm-dev"}\n' > "${M}/session.jsonl"
}

# Every list with rows: the reap lines and their counts per target, the stepped-in lines and the other
# incidents, the open declines, the recurring kinds, and the memory notes with the count skipped.
fx_retro_lists() { retro_scene; rl_run; FX_EXPECT="## recurring"; }

# No events.tsv, no memory folder and no findings.tsv: each list's line saying it has nothing.
fx_retro_lists_empty() { rl_project; rl_run; FX_EXPECT="## recurring"; }

# Two lists fail: events.tsv is a folder, which incidents opens, and a memory note has mode 000, which
# memories opens. Each prints `error: <name>: ...` under its heading and its cause on stderr (a .py
# section its message and a traceback, a Go section `exit <code>` and one line), and retro exits 1. The note is a link to the mode 000 file, which sits under a .git folder: diff_run's
# snapshot skips a .git folder, and its cksum would fail on a file it cannot read. Under root a mode
# 000 file still opens, so there the file is left readable and memories lists the note.
fx_retro_lists_fail() {
  rl_project
  local L="${ROOT}/memory/.git/locked.md"
  mkdir -p "${ROOT}/proj/.swarm/events.tsv" "${ROOT}/memory/.git"
  printf -- '---\nname: wait-on-ci\ndescription: wait on CI with wait-pr\nproject: swarm-dev\n---\n' > "${L}"
  [[ "$(id -u)" == 0 ]] || chmod 000 "${L}"
  ln -s "${L}" "${ROOT}/memory/locked.md"
  rl_run
}
