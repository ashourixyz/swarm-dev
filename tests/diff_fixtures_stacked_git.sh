# shellcheck shell=bash
# diff_fixtures_stacked_git.sh — tests/diff_run.sh's fixtures for the git reads of status's Stacked
# section (stacked_lines and stacked_child in bin/lib/merge.sh). stacked_lines runs each fetch and
# ls-remote with GIT_TERMINAL_PROMPT=0 and ssh in BatchMode, so a fetch that wants a password or a
# passphrase fails at once in place of waiting on the terminal. status_reads' git runs both reads within
# the report's one deadline. A local bare origin never starts ssh, so these fixtures give the project an
# ssh-form origin, fakehost:<a local bare repo>, and a fake ssh that logs each call and then serves it from
# that repo, so nothing reaches the network. The command prints that log after status's own output.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SKG_DEADLINE: fx_stacked_git_late_ls_remote's report deadline (SWARM_REPORT_SECONDS), SKG_FETCH_SLEEP how
# long its child's fetch runs before it fails, and SKG_SLACK the time it allows status past the deadline.
# The fetch fails inside the deadline, and a fresh deadline for the ls-remote after it would end status
# SKG_FETCH_SLEEP seconds late, past SKG_SLACK.
SKG_DEADLINE=10
SKG_FETCH_SLEEP=6
SKG_SLACK=3
# SKG_CUT_DEADLINE: fx_stacked_git_cut's report deadline. Status reaches its Stacked section about 0.7 s
# after the report starts on a machine with a load of 100, so 1 s could leave the section skipped on one
# tree and run on the other; this leaves room for that.
SKG_CUT_DEADLINE=3
# SKG_HANG: how long a hung read sleeps, far past any deadline here; the report's cut kills it.
SKG_HANG=60

# skg_git <args>... — git with a fixed author and no signing, whatever the machine's config says.
skg_git() { git -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }

# skg_ssh <file> <label> — write a fake ssh to <file>. It logs one line to ROOT/ssh.log: <label>, the git
# read that started it (fetch or ls-remote, from its parent processes), GIT_TERMINAL_PROMPT as it got it
# and its arguments. Then it does what ROOT/ssh.<read> says: `sleep <s> fail` fails after <s> seconds, and
# `hang` sleeps SKG_HANG seconds, till the report's cut kills it. With no file it runs the git-upload-pack
# command it was given against the local repo that command names.
skg_ssh() {
  { printf '#!/bin/sh\nR=%q\nL=%q\nH=%q\n' "${ROOT}" "$2" "${SKG_HANG}"
    cat <<'STUB'
read=unknown; pid=$PPID; n=0
while [ "${n}" -lt 6 ] && [ "${pid}" -gt 1 ]; do
  args="$(ps -o args= -p "${pid}" 2>/dev/null)" || break
  case "${args}" in
    git*" ls-remote "*|*/git*" ls-remote "*) read=ls-remote; break ;;
    git*" fetch "*|*/git*" fetch "*) read=fetch; break ;;
  esac
  pid="$(ps -o ppid= -p "${pid}" 2>/dev/null | tr -d ' ')" || break
  n=$((n + 1))
done
printf '%s %s prompt=%s args:' "${L}" "${read}" "${GIT_TERMINAL_PROMPT-unset}" >> "${R}/ssh.log"
for a in "$@"; do printf ' [%s]' "${a}" >> "${R}/ssh.log"; done
echo >> "${R}/ssh.log"
mode=""; [ ! -f "${R}/ssh.${read}" ] || mode="$(cat "${R}/ssh.${read}")"
case "${mode}" in
  "sleep "*) set -- ${mode}; sleep "$2"; echo "fake ssh: ${read} refused" >&2; exit 128 ;;
  hang) exec sleep "${H}" ;;
esac
for last in "$@"; do :; done
eval "set -- ${last}"
[ "$1" = git-upload-pack ] || { echo "fake ssh: not an upload-pack: $1" >&2; exit 128; }
exec git upload-pack "$2"
STUB
  } > "$1"
  chmod +x "$1"
}

# skg_run <file> — write the command to <file>: `<file> <swarm.sh> <root> log|count|timed [<deadline>
# <slack>]` runs status, then prints what the fake ssh logged, and removes the log, so the files stream
# holds none of its timing. log prints the log under a `--- ssh` line, and count only how many ls-remote
# calls it holds. timed runs status with SWARM_REPORT_TIMES=1 and prints whether its total, which status
# times from inside its report, so swarm.sh's own start and exit count for nothing, came within
# <deadline> + <slack> seconds, then the log; the time lines are left out of stderr.
skg_run() {
  cat > "$1" <<'RUN'
: >> "$2/ssh.log"
if [ "$3" = timed ]; then
  SWARM_REPORT_TIMES=1 bash "$1" status 2> "$2/status.err"; rc=$?
  grep -v '^time: ' "$2/status.err" >&2
  in="$(awk -v b="$(($4 + $5))" '$1 == "time:" && $2 == "total" { print ($3 <= b ? "yes" : "no"); f = 1 }
    END { if (!f) print "no total" }' "$2/status.err")"
  echo "--- status ended within the deadline and $5 s: ${in}"
else
  bash "$1" status; rc=$?
fi
case "$3" in
  count) echo "--- ssh ls-remote calls: $(grep -c " ls-remote " "$2/ssh.log")" ;;
  *) echo "--- ssh"; cat "$2/ssh.log" ;;
esac
rm -f "$2/ssh.log" "$2/status.err"
exit "${rc}"
RUN
}

# skg_project — a project whose story child is a stacked build on parent p, both on the board: child is
# ready with its worktree beside the project, and events.tsv logs its build stacked on p. p's PR is open
# (the gh stub answers every pr list with one open PR, and every other call with []), and p has moved on
# origin since the child's branch was made, so a full check prints `child: merge origin/story/p`.
# origin is fakehost:ROOT/origin.git, and the fake ssh is first on PATH as ssh, labelled path. The
# command runs status from the project, outside herdr, with a deadline of an hour, then prints the log.
skg_project() {
  local up="${ROOT}/up"
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/sshbin"
  : > "${P}/.claude/swarm/config"
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  git -C "${P}" init -q; git -C "${P}" remote add origin "fakehost:${ROOT}/origin.git"
  skg_git -C "${P}" commit -q --allow-empty -m init; git -C "${P}" push -q "${ROOT}/origin.git" HEAD:refs/heads/main
  git clone -q "${ROOT}/origin.git" "${up}"
  skg_git -C "${up}" checkout -q -b story/p; skg_git -C "${up}" commit -q --allow-empty -m p1
  git -C "${up}" push -q origin story/p
  git -C "${P}" fetch -q "${ROOT}/origin.git" '+refs/heads/*:refs/remotes/origin/*'
  git -C "${P}" worktree add -q -b story/child "${ROOT}/proj-wt/child" origin/story/p
  git -C "${ROOT}/proj-wt/child" push -q "${ROOT}/origin.git" story/child
  skg_git -C "${up}" commit -q --allow-empty -m p2; git -C "${up}" push -q origin story/p
  printf -- '---\nstatus: review\nkind: code\n---\n\n# p\n' > "${P}/docs/stories/p.md"
  printf -- '---\nstatus: ready\nkind: code\ndepends_on: [p]\n---\n\n# child\n' > "${P}/docs/stories/child.md"
  printf '2026-10-01T00:00:00Z\tstacked\tchild\tw:9\tok (on p)\n' > "${P}/.swarm/events.tsv"
  skg_ssh "${ROOT}/sshbin/ssh" path
  skg_run "${ROOT}/run.sh"
  cat > "${ROOT}/gh-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in "pr list") echo '[{"state":"OPEN"}]' ;; *) echo '[]' ;; esac
STUB
  chmod +x "${ROOT}/gh-stub"
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${ROOT}/sshbin:${PATH}" SWARM_REPORT_SECONDS=3600)
  FX_CMD=(bash "${ROOT}/run.sh" "${TREE}/bin/swarm.sh" "${ROOT}" log)
  FX_CALLS=("gh pr list")
}

# Both fetches go over the fake ssh on PATH: the log shows each with -o BatchMode=yes and
# GIT_TERMINAL_PROMPT=0, and the Stacked line says the child must merge p.
fx_stacked_git_ssh() { skg_project; }

# The user's own GIT_SSH_COMMAND names a second fake ssh by its path, labelled named, while the one on
# PATH is still there: stacked_lines keeps the user's command and adds BatchMode to it, so every call in
# the log is named's.
fx_stacked_git_ssh_command() {
  skg_project
  mkdir -p "${ROOT}/named"; skg_ssh "${ROOT}/named/ssh" named
  FX_ENV+=("GIT_SSH_COMMAND=${ROOT}/named/ssh")
}

# Under a deadline of SKG_CUT_DEADLINE seconds the child's fetch hangs: the deadline cuts it, the child
# could not be checked, the skipped line names git fetch and git ls-remote, and the ls-remote that would
# follow is never started. The command prints only how many ls-remote calls the log holds, as a loaded
# machine can reach the deadline before the fetch starts too.
fx_stacked_git_cut() {
  skg_project
  echo hang > "${ROOT}/ssh.fetch"
  FX_ENV=("PATH=${ROOT}/sshbin:${PATH}" "SWARM_REPORT_SECONDS=${SKG_CUT_DEADLINE}")
  FX_CMD=(bash "${ROOT}/run.sh" "${TREE}/bin/swarm.sh" "${ROOT}" count)
  FX_CALLS=()
}

# The child's fetch fails after SKG_FETCH_SLEEP seconds and its ls-remote hangs: the ls-remote runs within
# the time the report has left, so status ends within SKG_DEADLINE + SKG_SLACK seconds. A fresh SKG_DEADLINE
# for the ls-remote would end status SKG_FETCH_SLEEP seconds later. The fetch fails after a wait, not at
# once, so that time is spent before the ls-remote starts.
fx_stacked_git_late_ls_remote() {
  skg_project
  echo "sleep ${SKG_FETCH_SLEEP} fail" > "${ROOT}/ssh.fetch"
  echo hang > "${ROOT}/ssh.ls-remote"
  FX_ENV=("PATH=${ROOT}/sshbin:${PATH}" "SWARM_REPORT_SECONDS=${SKG_DEADLINE}")
  FX_CMD=(bash "${ROOT}/run.sh" "${TREE}/bin/swarm.sh" "${ROOT}" timed "${SKG_DEADLINE}" "${SKG_SLACK}")
  FX_CALLS=()
}
