# shellcheck shell=bash
# diff_fixtures_codex_review.sh — tests/speed_run.sh's fixtures for every way `swarm.sh codex-review main`
# ends: codex reviewed (with findings and with none), failed, was off, asked for approval, hit its usage
# or rate limit (with the retry), looked unreachable, timed out, was refused its SWARM_PR or SWARM_STORY,
# and the fallback reviewer's skips and its findings. Each runs on diff_fixtures_cmds.sh's empty project
# with a stub codex on PATH, which logs its argv and prints the output the fixture scripts for each
# call, and compares stdout, stderr, exit, the files written (.swarm/codex/<story or base>.tail, its time
# masked, events.tsv's lines, the codex-review line's codex= and findings= among them, and the stub's
# call log ROOT/codex/calls) and the gh and herdr calls. The stub uses only bash builtins, so a nopy line
# can bar tail, cut and the rest. fx_codex_review_body runs the binary's entry alone, for
# tests/nopy_list.txt. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# CR_PR: the PR the declines fixture's SWARM_PR names.
CR_PR=https://github.com/o/r/pull/31

# A stub: write <bin>/codex, a bash stub that counts its calls in <dir>/n and, on call N,
# appends "call N:" and each argument as [<arg>] to <dir>/calls, blocks on the fifo <dir>/.git/hang.N
# (read -t 30, or -t the whole seconds in <dir>/t.N when there is one) when there is one, prints <dir>/out.N's lines when there is one, and exits <dir>/rc.N (0
# when absent). Bash builtins only. The fifo is under a .git directory, which speed_run.sh's scans of the
# fixture root (its UUID grep, the files stream) leave out, as either would block opening it.

# CR_BODY_LINE: what fx_codex_review_body prints on both trees, and nopy_test.sh's FX_EXPECT: the reviewed
# run's line, with codex= and findings= as the entry kept them. CR_BODY_FINDING: the one finding the
# body's codex prints.
CR_BODY_LINE="codex_review_body: codex=reviewed findings=1"
CR_BODY_FINDING="- [P2] the body's one finding — bin/a.sh:1"

# fx_codex_review_body — the binary's codex-review entry, run straight with the SWARMDEV_ frame set here and
# never through swarm.sh, whose frame starts awk, on base main with no story: its codex, a stub of the
# body's own that prints a review with CR_BODY_FINDING and exits 0, reviews, so the entry prints codex's
# output and keeps codex=reviewed and findings=1: in its events.tsv line, as it is run as swarm.sh runs a
# dispatched command, or, on a tree whose binary logs none, in its fields file. The command checks both,
# removes the file (so a tree without the entry, which prints the line alone, writes the same files) and
# prints CR_BODY_LINE. It starts no program but the stub: no tee, mktemp, sleep, ps or pgrep, as bash's did.
# shellcheck disable=SC2016 # the inner bash expands its arguments
fx_codex_review_body() {
  local p bin
  mkdir -p "${ROOT}/body/docs" "${ROOT}/body/.swarm" "${ROOT}/body-bin"
  p="$(cd "${ROOT}/body" && pwd -P)"
  { echo '#!/bin/bash'; printf 'printf "%%s\\n" "Review comment:" %q\n' "${CR_BODY_FINDING}"; } > "${ROOT}/body-bin/codex"
  chmod +x "${ROOT}/body-bin/codex"
  FX_CWD="${p}"; FX_CALLS=(); FX_EXPECT="${CR_BODY_LINE}"
  if ! tree_runs "${TREE}" codex-review; then
    FX_CMD=(echo "${CR_BODY_LINE}")
    return 0
  fi
  bin="$(moved_bin)"
  FX_CMD=(bash -c 'export PATH="$1:${PATH}" SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3" SWARMDEV_BOARD="$3/docs" \
      SWARMDEV_FIELDS_FILE="$3/fields" SWARMDEV_DISPATCHED=1 SWARMDEV_EVENTS_LOG="$3/.swarm/events.tsv" \
      SWARMDEV_AGENT_NAME_MAX=32 SWARMDEV_CFG_codex_minutes=10
    out="$("${@:6}")" || exit 1
    f=""; for kept in "$3/fields" "$3/.swarm/events.tsv"; do
      [[ ! -e "${kept}" ]] || while IFS= read -r l; do f+="${l} "; done < "${kept}"; rm -f "${kept}"
    done
    [[ "${out}" == *"$5"* && "${f}" == *"codex=reviewed findings=1 "* ]] || exit 1
    echo "$4"' _ "${ROOT}/body-bin" "${TREE}" "${p}" "${CR_BODY_LINE}" "${CR_BODY_FINDING}" "${bin}" codex-review main)
}
