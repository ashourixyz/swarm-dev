# shellcheck shell=bash
# diff_fixtures_stall_reads.sh — tests/diff_run.sh's fixtures for stall_reads (bin/lib/agents.sh), the three
# reads `swarm.sh step-up <slug> stalled` by hand takes fresh before it closes the builder: bg (its session
# waits on a background task), test (a test suite runs under its pane's shell) and sign (its worktree holds
# work its signer cannot sign). A base tree runs stall_reads' bash; a head tree with bin/ported/_stall-reads
# runs the binary's _stall-reads entry (cmd/swarm/stall_reads.go). Each fixture is
# tests/diff_fixtures_step_up.sh's su_project (story s's code build on sonnet, escalate_ladder =
# sonnet,opus,fable) with some of the three on, and `swarm.sh step-up s stalled`, whose marker and escalate
# line end with the reads. herdr lists no builder, so the pane read is `--pane ""` on both trees.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SR_BODY_LINE: what fx_stall_reads_body prints on both trees, and nopy_test.sh's FX_EXPECT.
SR_BODY_LINE="bg=0 test=1 sign=0"

# sr_project <read>... — su_project with each <read> on, its herdr ROOT/herdr-reads:
#   bg    s's session sess-s (under ROOT/projects) holds a background shell launched an hour ago with no
#         output file, so it counts: under 3 x stall_minutes
#   test  herdr's process info names shell 100 for the pane, and ROOT/bin/ps runs make test under it
#   sign  s's worktree holds work.txt, uncommitted, with gpgsign on, and the signer stubs of
#         tests/diff_fixtures_sign.sh (under ROOT/sign, first on PATH) do not cache the signing subkey's
#         passphrase
sr_project() {
  local r session=- ago
  for r in "$@"; do [[ "${r}" != bg ]] || session=sess-s; done
  callers_project ready code "${SU_LADDER}"
  callers_builder sonnet "${session}"
  # herdr: process info from ROOT/pi when it is there, every other call the start stub's.
  # shellcheck disable=SC2016 # the stub expands its own arguments
  printf '#!/bin/sh\ncase "$1 $2" in "pane process-info") [ -f %q ] && cat %q ;; *) exec %q "$@" ;; esac\n' \
    "${ROOT}/pi" "${ROOT}/pi" "${ROOT}/herdr-stub" > "${ROOT}/herdr-reads"
  chmod +x "${ROOT}/herdr-reads"
  FX_HERDR="${ROOT}/herdr-reads"
  FX_ENV+=("CLAUDE_PROJECTS_DIR=${ROOT}/projects")
  for r in "$@"; do
    case "${r}" in
      bg) ago=$(($(date +%s) - 3600)); mkdir -p "${ROOT}/projects/p"
        printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"Command running in background with ID: b2"}]},"toolUseResult":{"backgroundTaskId":"b2"}}\n' \
          "$(TZ=UTC date -r "${ago}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || TZ=UTC date -d "@${ago}" +%Y-%m-%dT%H:%M:%SZ)" \
          > "${ROOT}/projects/p/sess-s.jsonl" ;;
      test) echo '{"result":{"process_info":{"shell_pid":100}}}' > "${ROOT}/pi"
        printf '%s\n' '#!/bin/sh' "printf '%s\\n' '100 1 20:00 -zsh' '200 100 20:00 claude' '300 200 10:00 /bin/zsh -c make test' '310 300 10:00 make test'" \
          > "${ROOT}/bin/ps"
        chmod +x "${ROOT}/bin/ps" ;;
      sign) SG="${ROOT}/sign"; sg_stubs; sg_gpg stub - P
        callers_git -C "${ROOT}/proj-wt/s" config commit.gpgsign true
        callers_git -C "${ROOT}/proj-wt/s" config user.name Builder
        callers_git -C "${ROOT}/proj-wt/s" config user.email builder@example.test
        echo edit > "${ROOT}/proj-wt/s/work.txt"
        FX_ENV+=("PATH=${SG}/bin:${ROOT}/bin:${PATH}" "GNUPGHOME=${SG}/home/.gnupg" "SSH_AUTH_SOCK=${SG}/no-agent.sock") ;;
    esac
  done
  # The step-up archives a session it closes as a gzip, whose bytes no mask reads: the launch's time in it
  # is the build's, and a tag's bash gzip writes other bytes than the Go's. So it is unzipped after the run
  # and compared as text, the time masked.
  # shellcheck disable=SC2016 # the inner bash expands $1
  FX_CMD=(bash -c 'rc=0; bash "$1" step-up s stalled || rc=$?
for f in .swarm/sessions/*.gz; do [ ! -f "${f}" ] || gunzip "${f}"; done; exit "${rc}"' _ "${TREE}/bin/swarm.sh")
  FX_CALLS=("herdr pane process-info" "${SU_START}")
}

# All three on: the escalate line reads bg=1 test=1 sign=1.
fx_stall_reads() { sr_project bg test sign; }

# A background task in the builder's session alone: bg=1 test=0 sign=0.
fx_stall_reads_bg() { sr_project bg; }

# A test suite under the pane's shell alone: bg=0 test=1 sign=0.
fx_stall_reads_test() { sr_project test; }

# Work the signer cannot sign alone: bg=0 test=0 sign=1, and a sign-blocked incident for s.
fx_stall_reads_sign() { sr_project sign; }

# The body, for tests/nopy_list.txt: on a tree with bin/ported/_stall-reads, fx_stall_reads_test's reads
# through the tree's binary straight, as `_stall-reads s ""`, with the frame that tree's swarm.sh hands
# it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh) and swarm.sh's gh shim first on its PATH, never
# through swarm.sh, whose own start runs awk. Its stderr and exit are dropped and its stdout kept, which
# nopy_test.sh reads for FX_EXPECT. A tree without the marker makes the one herdr call the entry makes and
# prints SR_BODY_LINE, so the two trees match; the step-up fixtures above compare the reads themselves.
fx_stall_reads_body() {
  local line
  FX_EXPECT="${SR_BODY_LINE}"
  sr_project test
  FX_CALLS=("herdr pane process-info --pane ''")
  if [[ ! -f "${TREE}/bin/ported/_stall-reads" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'herdr pane process-info --pane "" > /dev/null 2>&1; echo "$1"' _ "${SR_BODY_LINE}")
    return 0
  fi
  oc_frame "${ROOT}/sr-frame.env" _stall-reads
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/sr-frame.env"
  rm -f "${ROOT}/sr-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'PATH="$1/bin/gh-shim:${PATH}"; shift; (exec -a swarm.sh "$@") 2> /dev/null; exit 0' _
    "${TREE}" "$(moved_bin)" _stall-reads s "")
}
