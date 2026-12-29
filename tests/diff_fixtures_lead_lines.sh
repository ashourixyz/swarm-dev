# shellcheck shell=bash
# diff_fixtures_lead_lines.sh — tests/diff_run.sh's body fixtures for the binary's three entries behind
# wait --lead's PR lines (cmd/swarm/lead_lines.go): _pr-lines (the conflict: and unmerged: lines),
# _story-pr-rows (the rows the stuck: lines read) and _main-red-lines (the
# main-red: lines). They are for tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for them.
# Each runs the tree's binary straight, with the frame the tree's swarm.sh hands that entry, never through
# swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub
# plugin root whose swarm.sh starts no program and fails every call, but for the two an older tree's binary
# asks, _lead-reads review-pass (every pair a pass) and ci-data (each line as it is): this tree's reads both
# in process, off the project's own files. ps on PATH prints no process. Each fixture runs its
# entry on non-empty work, checks its exit and that its output is the lines it must print there, then prints
# LL_DONE, which its FX_EXPECT names. A tree with no marker for the entry (bin/ported/<entry>) prints LL_DONE
# alone, so a --base run against a tree from before the switch matches; tests/diff_fixtures_lead_prs.sh
# compares the real lines through wait --lead on both trees. No fixture makes a gh or herdr call.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LL_DONE: the line each body prints once its entry did its work.
LL_DONE="lead lines body: done"
# LL_H*: four PR heads. LL_URL*: their PRs, of o/r. LL_OPENED: when each was opened, long before any
# queue_minutes, as the heads pass writes it (epoch seconds).
LL_H1=1111111111111111111111111111111111111111
LL_H2=2222222222222222222222222222222222222222
LL_H3=3333333333333333333333333333333333333333
LL_H4=4444444444444444444444444444444444444444
LL_URL1=https://github.com/o/r/pull/7
LL_URL2=https://github.com/o/r/pull/8
LL_URL3=https://github.com/o/r/pull/9
LL_URL4=https://github.com/o/r/pull/10
LL_OPENED=1790000000
# LL_RED*: three red base heads.
LL_RED1=aaaaaaa000000000000000000000000000000000
LL_RED2=bbbbbbb000000000000000000000000000000000
LL_RED3=ccccccc000000000000000000000000000000000

# LL_CHECK: the body's command, as bash -c's program: run <binary> <entry> [arg...] and print LL_DONE when it
# exits 0 and prints <want>, else say what it did on stderr and exit 1. Its words: <binary> <entry> <want>
# <done line> [arg...]. stdin goes to the entry.
# shellcheck disable=SC2016 # the program's own $1 to $4 and names
LL_CHECK='bin="$1" entry="$2" want="$3" done="$4"; shift 4
out="$("${bin}" "${entry}" "$@")" && rc=0 || rc=$?
if [[ ${rc} -ne 0 || "${out}" != "${want}" ]]; then
  printf "%s exited %s and printed:\n%s\nnot:\n%s\n" "${entry}" "${rc}" "${out}" "${want}" >&2; exit 1
fi
printf "%s\n" "${done}"'

# ll_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
ll_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# ll_item <slug> <front-matter line>... — a story file.
ll_item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; }

# ll_project — the project the bodies read: queue_minutes 30 and an empty seen file. Stories ll-a, ll-c
# and ll-s are ready; ll-k is in review, kept. LEAD_PRS names o/r as the project's repo and one open PR
# for each: ll-a's MERGEABLE and green, with a review that passed on its head long ago, so it is due an
# unmerged: line, with its review threads read clear there; ll-c's and ll-s's CONFLICTING; and ll-k's
# MERGEABLE and green. Then the stub plugin
# root and the ps stub.
ll_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/lead" "${P}/.swarm/reviews" \
    "${ROOT}/bin" "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects"
  git -C "${P}" init -q
  echo "queue_minutes = 30" > "${P}/.claude/swarm/config"
  : > "${P}/.swarm/lead/seen"
  ll_item ll-a "kind: code" "status: ready"
  ll_item ll-c "kind: code" "status: ready"
  ll_item ll-s "kind: code" "status: ready"
  ll_item ll-k "kind: code" "status: review" "prs: ${LL_URL4}" "kept: 2026-12-01 close stalled (not reviewed)"
  { echo "= . o/r"
    printf '+ o/r ll-a %s %s MERGEABLE green %s\n' "${LL_URL1}" "${LL_H1}" "${LL_OPENED}"
    printf '+ o/r ll-c %s %s CONFLICTING green %s\n' "${LL_URL2}" "${LL_H2}" "${LL_OPENED}"
    printf '+ o/r ll-s %s %s CONFLICTING green %s\n' "${LL_URL3}" "${LL_H3}" "${LL_OPENED}"
    printf '+ o/r ll-k %s %s MERGEABLE green %s\n' "${LL_URL4}" "${LL_H4}" "${LL_OPENED}"; } > "${P}/.swarm/lead/prs"
  # The last heads pass read ll-a's review threads at its head, and found none open.
  printf '%s %s none\n' "${LL_URL1}" "${LL_H1}" > "${P}/.swarm/lead/pr-threads"
  printf 'head: %s\n\n## Findings\n\nnone\n' "${LL_H1}" > "${P}/.swarm/reviews/ll-a.md"
  touch -t 202001010000 "${P}/.swarm/reviews/ll-a.md"
  # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads review-pass") shift 2; while [ $# -ge 2 ]; do printf "review-pass\t%s\t%s\t0\n" "$1" "$2"; shift 2; done; exit 0 ;;' \
    '  "_lead-reads ci-data") while IFS= read -r l; do printf "ci-data\t%s\n" "${l}"; done; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
  # A read of every process prints none, never the machine's own, where another test's swarm.sh merge may run.
  printf '#!/bin/sh\nexit 0\n' > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
}

# ll_body <entry> <want> [arg...] — the body's command: <entry> as the tree's binary, with [arg...], whose
# output must be <want>. Its frame is the one the tree's swarm.sh hands the binary for <entry> in the
# project, read in the build through a stand-in binary: it passes every other call (such as _settings-load)
# to the real one, and for <entry> writes its SWARMDEV_ names alone and exits; the file goes once read.
# So the run gets every setting and log path swarm.sh would give it, and no other name of the build's.
# SWARMDEV_BIN is left out, and SWARMDEV_HOME is the stub plugin root.
# That swarm.sh runs in the build with diff_run.sh's CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none
# of the caller's names that move a frame path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names
# the fixture's own Claude projects folder and gh cache, never the caller's session logs. A tree with no
# marker for <entry> prints LL_DONE alone.
ll_body() {
  local entry="$1" want="$2" bin line
  shift 2
  FX_CALLS=(); FX_EXPECT="${LL_DONE}"
  if ! tree_runs "${TREE}" "${entry}"; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${LL_DONE}")
    return 0
  fi
  bin="$(ll_bin)"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = %q ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${entry}" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" "${entry}" < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home" "PATH=${ROOT}/bin:${PATH}")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${LL_CHECK}" _ "${bin}" "${entry}" "${want}" "${LL_DONE}" "$@")
}

# _pr-lines with ll-s's PR named stuck: ll-a's unmerged: line, its exit the merge, and ll-c's conflict:
# line. ll-s's conflict is the stuck: lines' to report, and ll-k is kept.
fx_pr_lines_body() {
  ll_project
  ll_body _pr-lines "unmerged: ll-a ${LL_URL1}, exit: swarm.sh merge --head ${LL_H1} ${LL_URL1}
conflict: ll-c ${LL_URL2}, exit: tell its builder to merge the base in" "${LL_URL3}"
}

# _story-pr-rows: a row for each of the four PRs, ll-k's kept.
fx_story_pr_rows_body() {
  ll_project
  ll_body _story-pr-rows "ll-a ${LL_URL1} ${LL_H1} MERGEABLE green ${LL_OPENED} 0
ll-c ${LL_URL2} ${LL_H2} CONFLICTING green ${LL_OPENED} 0
ll-s ${LL_URL3} ${LL_H3} CONFLICTING green ${LL_OPENED} 0
ll-k ${LL_URL4} ${LL_H4} MERGEABLE green ${LL_OPENED} 1"
}

# _main-red-lines: two logged reds (main_red's pick the second), and a third red head only in LEAD_BASES.
# The first and third have no fix-main story; the second's story is buildable and the pick, so next names
# it first. Each line's checks come through the stub's ci-data read.
fx_main_red_lines_body() {
  ll_project
  ll_item fix-main-bbbbbbb "kind: code" "status: ready"
  printf 'o/r rel %s red %s e2e\n' "${LL_RED3}" "${LL_OPENED}" > "${P}/.swarm/lead/bases"
  printf '%s o/r dev lint\n%s o/r main test\n%s o/r dev lint\n' "${LL_RED2}" "${LL_RED1}" "${LL_RED2}" > "${ROOT}/stdin"
  FX_STDIN="${ROOT}/stdin"
  ll_body _main-red-lines "main-red: aaaaaaa o/r main (test), exit: fix main by hand, as no fix-main story covers it yet
main-red: bbbbbbb o/r dev (lint), exit: build fix-main-bbbbbbb, which next names first
main-red: ccccccc o/r rel (e2e), exit: fix rel by hand, as no fix-main story covers it yet"
}
