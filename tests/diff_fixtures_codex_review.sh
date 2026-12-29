# shellcheck shell=bash
# diff_fixtures_codex_review.sh — tests/diff_run.sh's fixtures for every way `swarm.sh codex-review main`
# ends: codex reviewed (with findings and with none), failed, was off, asked for approval, hit its usage
# or rate limit (with the retry), looked unreachable, timed out, was refused its SWARM_PR or SWARM_STORY,
# and the fallback reviewer's skips and its findings. Each runs on diff_fixtures_cmds.sh's empty project
# with cr_stub's codex on PATH, which logs its argv and prints the output the fixture scripts for each
# call, and compares stdout, stderr, exit, the files written (.swarm/codex/<story or base>.tail, its time
# masked, events.tsv's lines, the codex-review line's codex= and findings= among them, and the stub's
# call log ROOT/codex/calls) and the gh and herdr calls. The stub uses only bash builtins, so a nopy line
# can bar tail, cut and the rest. fx_codex_review_body runs the binary's entry alone, for
# tests/nopy_list.txt. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CR_PR: the PR the declines fixture's SWARM_PR names.
CR_PR=https://github.com/o/r/pull/31

# cr_stub <bin> <dir> — write <bin>/codex, a bash stub that counts its calls in <dir>/n and, on call N,
# appends "call N:" and each argument as [<arg>] to <dir>/calls, blocks on the fifo <dir>/.git/hang.N
# (read -t 30, or -t the whole seconds in <dir>/t.N when there is one) when there is one, prints <dir>/out.N's lines when there is one, and exits <dir>/rc.N (0
# when absent). Bash builtins only. The fifo is under a .git directory, which diff_run.sh's scans of the
# fixture root (its UUID grep, the files stream) leave out, as either would block opening it.
cr_stub() {
  mkdir -p "$1" "$2"
  { printf '#!/bin/bash\nD=%q\n' "$2"
    cat <<'STUB'
n=0; [[ ! -f "$D/n" ]] || read -r n < "$D/n"
n=$((n + 1)); echo "$n" > "$D/n"
{ echo "call $n:"; printf '[%s]\n' "$@"; } >> "$D/calls"
t=30; [[ ! -f "$D/t.$n" ]] || read -r t < "$D/t.$n"
[[ ! -p "$D/.git/hang.$n" ]] || read -r -t "$t" _ <> "$D/.git/hang.$n"
if [[ -f "$D/out.$n" ]]; then
  while IFS= read -r l || [[ -n "$l" ]]; do printf '%s\n' "$l"; done < "$D/out.$n"
fi
rc=0; [[ ! -f "$D/rc.$n" ]] || read -r rc < "$D/rc.$n"
exit "$rc"
STUB
  } > "$1/codex"
  chmod +x "$1/codex"
}

# cr_run <n> <exit> [line]... — script the stub's call <n>: print each [line], then exit <exit>.
cr_run() {
  local n="$1" rc="$2"; shift 2
  printf '%s\n' "$@" > "${ROOT}/codex/out.${n}"
  echo "${rc}" > "${ROOT}/codex/rc.${n}"
}

# cr_story <slug> [line]... — story <slug> on the project's board, its text the [line]s.
cr_story() {
  local s="$1"; shift
  mkdir -p "${ROOT}/proj/docs/stories"
  printf '%s\n' "$@" > "${ROOT}/proj/docs/stories/${s}.md"
}

# cr_project [config line]... — the empty project with the [config line]s, the codex stub first on PATH
# and the tree's binary built, and codex-review main run from it with codex_minutes cut to 60 s.
cr_project() {
  diff_empty_project
  printf '%s\n' "$@" > "${ROOT}/proj/.claude/swarm/config"
  cr_stub "${ROOT}/bin" "${ROOT}/codex"
  start_bin
  FX_ENV=(PATH="${ROOT}/bin:${PATH}" SWARM_CODEX_SECONDS=60)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" codex-review main)
}

# Codex reviews, printing two findings: findings=2.
fx_codex_review_findings() {
  cr_project
  cr_run 1 0 "Review comment:" "- [P1] the retry never runs — bin/a.sh:12" "  why it matters" \
    "- [P2] a stale comment — bin/a.sh:3"
}
# Codex reviews and finds nothing: findings=0, a clean round.
fx_codex_review_clean() { cr_project; cr_run 1 0 "Review comment:" "No findings."; }
# Codex exits 3 for no limit: codex did not review, its last lines kept in .swarm/codex/main.tail.
fx_codex_review_exit3() { cr_project; cr_run 1 3 "something broke" "and codex gave up"; }
# codex = off: no codex starts, codex=off.
fx_codex_review_off() { cr_project "codex = off"; }
# Codex asks for approval (codexreview's ask line) and exits 0: codex=prompted, and its tail kept. The line is
# put together from two parts, so this file holds no line that pattern matches: codex-review matches it
# anywhere in codex's output, and a codex that reads this file to review it would quote it.
fx_codex_review_prompted() {
  local mode="exec mode"
  cr_project
  cr_run 1 0 "exec command approval is not supported in ${mode} for thread t1"
}
# Codex's usage limit with fallback_reviewer empty: a codex-limit incident, no retry, codex=skipped.
fx_codex_review_usage_limit() { cr_project; cr_run 1 1 "ERROR: You've hit your usage limit. Upgrade to Pro."; }
# A rate limit, then a review on the retry: one incident, a codex-retry line, and the second call's
# findings=1.
fx_codex_review_rate_retry() {
  cr_project
  cr_run 1 1 "ERROR: rate limit exceeded: Your requests have exceeded token rate limit."
  cr_run 2 0 "- [P2] the retry is untested — bin/a.sh:7"
  FX_ENV+=(SWARM_CODEX_RETRY_SECONDS=1 SWARM_FALLBACK_MIN_SECONDS=1)
}
# The 429 form of the rate limit on both calls: one incident (the retry's limit is not counted
# again), then codex=skipped.
fx_codex_review_rate_retry_again() {
  cr_project
  cr_run 1 1 "ERROR: exceeded retry limit, last status: 429 Too Many Requests"
  cr_run 2 1 "■ exceeded retry limit, last status: 429 Too Many Requests"
  FX_ENV+=(SWARM_CODEX_RETRY_SECONDS=1 SWARM_FALLBACK_MIN_SECONDS=1)
}
# A rate limit, then a retry that would review 6 s into its run: SWARM_CODEX_SECONDS is one deadline for
# both runs, so the retry, started after the 5 s wait, is stopped at the deadline (7 s, at most 9 under
# bash's whole-second count and poll) and the run times out, codex=skipped. A retry given a fresh budget
# would run to 12 s and review.
fx_codex_review_rate_retry_budget() {
  cr_project
  cr_run 1 1 "ERROR: rate limit exceeded: Your requests have exceeded token rate limit."
  cr_run 2 0 "- [P2] reviewed past the budget — bin/a.sh:9"
  mkdir -p "${ROOT}/codex/.git"
  mkfifo "${ROOT}/codex/.git/hang.2"
  echo 6 > "${ROOT}/codex/t.2"
  FX_ENV+=(SWARM_CODEX_SECONDS=7 SWARM_CODEX_RETRY_SECONDS=5 SWARM_FALLBACK_MIN_SECONDS=1 SWARM_CODEX_GRACE=1)
}
# Output ending in three reconnect lines: unreachable, a codex-unreachable incident, codex skipped.
fx_codex_review_reconnects() {
  cr_project
  cr_run 1 1 "starting" "ERROR: Reconnecting... 1/5" "ERROR: Reconnecting... 2/5" "" "ERROR: Reconnecting... 3/5"
}
# Output ending in a stream-disconnected line: unreachable too.
fx_codex_review_stream() {
  cr_project
  cr_run 1 1 "starting" "stream disconnected before completion: connection reset"
}
# A codex that never ends, stopped after SWARM_CODEX_SECONDS: a reap line and codex skipped: timed out.
fx_codex_review_timeout() {
  cr_project
  mkdir -p "${ROOT}/codex/.git"
  mkfifo "${ROOT}/codex/.git/hang.1"
  FX_ENV+=(SWARM_CODEX_SECONDS=1 SWARM_CODEX_GRACE=1)
}

# A risk: high story with Done when and From review items, on a PR with a declined row: the prompt
# (in the stub's calls) holds the items, the security checklist and the decline; the tail and lines
# are the story's.
fx_codex_review_story_prompt() {
  cr_project
  cr_story s1 --- "kind: code" "risk: high" "touches: [bin/a.sh:fn_one]" --- "" "# S1" "" \
    "**Done when:**" "- the item holds" "" "**From review:**" "- the earlier finding is fixed"
  printf '2026-10-01\tk\t%s\tthe retry is untested\tdeclined\tcodex\tnit\t1\tcovered by the retry test\n' \
    "${CR_PR}" > "${ROOT}/proj/.swarm/findings.tsv"
  cr_run 1 0 "No findings."
  FX_ENV+=(SWARM_STORY=s1 SWARM_PR="${CR_PR}")
}
# SWARM_PR that is no PR URL: refused before codex starts.
fx_codex_review_bad_pr() { cr_project; FX_ENV+=(SWARM_PR=o/r#31); }
# SWARM_STORY that is no slug: refused.
fx_codex_review_bad_story() { cr_project; FX_ENV+=(SWARM_STORY=Bad_Slug); }
# SWARM_STORY with no story file: refused.
fx_codex_review_no_story() { cr_project; FX_ENV+=(SWARM_STORY=gone); }
# A story whose Done when has no item: refused.
fx_codex_review_no_done_when() {
  cr_project
  cr_story s1 --- "kind: code" "touches: [a.sh]" --- "" "# S1" "" "**Done when:**" "" "**Notes:**" "- a note"
  FX_ENV+=(SWARM_STORY=s1)
}

# The fallback's skips, each after codex's usage limit with fallback_reviewer = sonnet.
# Not in a herdr pane (no HERDR_ENV).
fx_codex_review_fallback_no_herdr() {
  cr_project "fallback_reviewer = sonnet"
  cr_run 1 1 "ERROR: You've hit your usage limit."
}
# In herdr, with under SWARM_FALLBACK_MIN_SECONDS of codex_minutes left.
fx_codex_review_fallback_no_time() {
  cr_project "fallback_reviewer = sonnet"
  cr_run 1 1 "ERROR: You've hit your usage limit."
  FX_ENV+=(HERDR_ENV=1 SWARM_FALLBACK_MIN_SECONDS=600)
}
# The fallback's 32-character name, fallback-long-story-name-for-the, held by the fallback of another
# story whose slug shares those characters (its pane recorded in .swarm/state): refused, naming it.
fx_codex_review_fallback_held() {
  local mine=long-story-name-for-the-fb-one other=fallback-long-story-name-for-the-fb-two
  cr_project "fallback_reviewer = sonnet"
  cr_story "${mine}" --- "kind: code" "touches: [a.sh]" --- "" "# S" "" "**Done when:**" "- it holds"
  cr_run 1 1 "ERROR: You've hit your usage limit."
  mkdir -p "${ROOT}/h" "${ROOT}/proj/.swarm/state"
  start_herdr_stub "${ROOT}/herdr-stub" "${ROOT}/h"
  echo "fallback-long-story-name-for-the w:5 working" > "${ROOT}/h/agents"
  echo "w:5 ${other}" > "${ROOT}/proj/.swarm/state/${other}"
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV+=(HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead SWARM_STORY="${mine}" SWARM_FALLBACK_MIN_SECONDS=1)
  FX_CALLS=("herdr agent list")
}
# The fallback reviews in codex's place and its findings file holds one finding: findings=1 on the
# codex-review line. diff_fixtures_start_callers.sh's fx_start_fallback, its herdr writing a finding.
# shellcheck disable=SC2016 # the stub's own $1 and $@
fx_codex_review_fallback_findings() {
  fx_start_fallback
  { printf '#!/bin/sh\n'
    printf 'case "$1 $2" in "agent prompt") mkdir -p %q && echo "- [P2] the retry is untested — a.sh:3" > %q ;; esac\n' \
      "${P}/.swarm/reviews/fallback" "${P}/.swarm/reviews/fallback/s.md"
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-fallback"
}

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
