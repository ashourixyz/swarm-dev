# shellcheck shell=bash
# diff_fixtures_resume_start.sh — tests/diff_run.sh's body fixture for the start and report that
# restart_resume and upgrade_one (bin/lib/lifecycle.sh) make, which the binary's _resume-start entry
# (cmd/swarm/resume_start.go, internal/resumestart) runs. It reopens session S five times, each in its
# own pane, and prints each run's exit status and output, its stderr merged in:
#   w:1  restart r-ok      herdr starts it and takes its report
#   w:2  restart r-retry   herdr refuses the first start, then starts it on the second try
#   w:3  restart r-twice   herdr refuses both starts: the pane is closed, and it dies
#   w:4  restart r-report  herdr refuses its report: the pane is closed, and it dies
#   w:5  upgrade u-report  herdr refuses its report: a warning, and it exits 0
# herdr is tests/diff_fixtures_start.sh's start_herdr_stub, behind a wrapper that refuses w:4's and
# w:5's reports. A tree with bin/ported/_resume-start runs its binary straight, never through swarm.sh,
# whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed and perl for it. An older
# tree runs its own restart_resume and upgrade_one, cut from bin/lib/lifecycle.sh, with stand-ins for
# everything they call before the start (the pane, the environment, upgrade's idle wait and ctrl+c)
# and after restart's report (its prompt to carry on). Once the entry is on main every base has the
# marker, so that side runs only on the PR that ported it. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RS_DONE: the line the body prints once every run has ended.
RS_DONE="resume start body: done"

# RS_LOOP: the body's program, after the tree's restart <name> <pane> and upgrade <name> <pane>, with H
# the stub's state folder. Builtins only between the runs.
# shellcheck disable=SC2016 # the program expands its own names
RS_LOOP='run() { out="$("$@" 2>&1)" && rc=0 || rc=$?; printf "%s exit=%s\n%s\n" "$*" "${rc}" "${out}"; }
run restart r-ok w:1
printf "%s\n" "herdr: pane not ready" > "${H}/start-fail"
run restart r-retry w:2
printf "%s\n" "herdr: pane not ready" "herdr: pane still not ready" > "${H}/start-fail"
run restart r-twice w:3
run restart r-report w:4
run upgrade u-report w:5
printf "%s\n" "${RS_DONE}"'

fx_resume_start_body() {
  local h r bin
  h="${ROOT}/h" r="${ROOT}/resume"
  diff_empty_project
  mkdir -p "${h}" "${r}"
  printf '%s\n' python3 -I "${r}/S.py" claude --resume S --model opus --effort high > "${r}/S.argv"
  start_herdr_stub "${ROOT}/start-stub" "${h}"
  { printf '#!/bin/sh\nS=%q\n' "${ROOT}/start-stub"
    cat <<'STUB'
case "$1 $2 $3" in
  "pane report-agent w:4"|"pane report-agent w:5") "$S" "$@" > /dev/null
    echo '{"error":{"code":"pane_not_found","message":"no such pane"}}' >&2; exit 1 ;;
esac
exec "$S" "$@"
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="${RS_DONE}"
  FX_CALLS=("herdr agent start r-ok" "herdr pane report-agent w:1" "herdr pane close w:3" "herdr pane report-agent w:5")
  FX_ENV=(SWARM_SLEEP_SCALE=0.01 "RS_DONE=${RS_DONE}" "H=${h}")
  if [[ -f "${TREE}/bin/ported/_resume-start" ]]; then
    bin="$(moved_bin)"
    FX_ENV+=("SWARMDEV_HOME=${TREE}")
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'b="$1" a="$2"
restart() { "${b}" _resume-start restart "$1" "$2" S 60000 "${a}"; }
upgrade() { "${b}" _resume-start upgrade "$1" "$2" S 60000 "${a}"; }
'"${RS_LOOP}" _ "${bin}" "${r}/S.argv")
    return 0
  fi
  # The tree's own nap, so its retry sleeps as long as the binary's does, and speed.yml compares like with like.
  { sed -n '/^restart_resume() {/,/^}/p; /^upgrade_one() {/,/^}/p' "${TREE}/bin/lib/lifecycle.sh"
    sed -n '/^scaled() {/p; /^nap() {/p' "${TREE}/bin/lib/agents.sh"; } > "${ROOT}/old.sh"
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'RESUME_DIR="$2" PANE_DIR="$3" UPGRADE_DIR="" UPGRADE_HALT="" UPGRADE_HINT=""; source "$1"
die() { echo "swarm: $*" >&2; exit 1; }
agent_name() { echo "$1"; }; require_trusted() { :; }; require_claude() { :; }; require_herdr_version() { :; }
next_pane() { echo "${PANE}"; }; agent_env_names() { :; }; clean_env() { :; }
mktemp() { echo /dev/null; }; restart_run() { exit 0; }
agent_version() { echo 0.48.0; }; upgrade_idle() { :; }; session_for_pane() { echo S; }; resume_refusal() { return 1; }
resume_file() { :; }; upgrade_path() { echo "${PATH}"; }; upgrade_start_ms() { echo 60000; }
upgrade_flags() { (( BASH_SUBSHELL > LEVEL )) || return 1; printf "%s\n" /cwd --model opus --effort high; }
herdr() { [[ "$1 $2" == "pane send-keys" ]] || command herdr "$@"; }
restart() { ( PANE="$2"; restart_resume "$1" t /wt "S S" "" ); }
upgrade() { ( LEVEL="${BASH_SUBSHELL}"; upgrade_one "$1" "$2" "" 0.48.1 0 ); }
'"${RS_LOOP}" _ "${ROOT}/old.sh" "${r}" "${ROOT}/panes")
}
