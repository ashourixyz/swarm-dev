# shellcheck shell=bash
# diff_fixtures_prompt_lines.sh — tests/speed_run.sh's fixtures for prompt_lines (bin/lib/lifecycle.sh),
# wait --lead's prompt: lines. Each runs one `swarm.sh wait --lead 0` poll with a herdr stub that
# answers the agent list and each pane read with a pane screen, the project's claude-projects folder
# holding each agent's empty session log, and a ps stub whose process list is fixed. So the kind each
# pane is read as, the lines printed, the .swarm/lead/stuck record and the manual marks kept or dropped
# are compared between two trees: a base whose prompt_lines classifies the reads with its inline Python
# kinds program, and a head that runs the binary's _stuck-kinds entry. The project, agent and stub
# helpers are diff_fixtures_resend.sh's, which speed_run.sh sources by the same glob as this file; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# PL_PROMPT: a permission prompt, the selected option under a reply.
PL_PROMPT='⏺ Running the tests.\n────\n Bash command\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n Esc to cancel · Tab to amend\n'
# PL_MANUAL_PROMPT: a permission prompt between two rules, over the manual-mode footer.
PL_MANUAL_PROMPT='⏺ Done.\n────\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n────\n  ⏸ manual mode on · ? for shortcuts\n'
# PL_LOGIN: a turn that ended on Claude Code's login stop.
PL_LOGIN='⏺ Login expired · Please run /login\n────\n❯ \n────\n'
# PL_API_ERROR: a turn that ended on an API error.
PL_API_ERROR='⏺ API Error: 500 Internal server error\n────\n❯ \n────\n'
# PL_MID_MANUAL: a command running, the manual-mode footer under the box.
PL_MID_MANUAL='⏺ Bash(make test)\n  ⎿  Running…\n\n✻ Running…\n\n────\n❯ \n────\n  ⏸ manual mode on · esc to interrupt\n'
# PL_CLEAR: an empty input box under a reply.
PL_CLEAR='⏺ Done.\n────\n❯ \n────\n'

# pl_project — resend_project's project and poll, with a ps stub on PATH that prints PL_PS (one
# process a line) for poll_ps' list and runs the real ps for anything else, so no process of the
# machine's skips or hides an agent in one tree's run alone.
pl_project() {
  resend_project
  # A prompt's record ends in two epoch seconds, its read time and when the stop was first found, and
  # resend_poll_script masks only the last: mask both.
  # perl, not a bash ${x/a/b}: bash 3.2 keeps the quotes of a quoted replacement.
  local old='s/\t\d+$/\t<epoch>/' new='s/\t\d+(?=(\t\d+)?$)/\t<epoch>/g'
  grep -qF -- "${old}" "${ROOT}/poll.sh" || { echo "pl_project: resend_poll_script's epoch mask moved" >&2; return 1; }
  OLD="${old}" NEW="${new}" perl -pi -e 's/\Q$ENV{OLD}\E/$ENV{NEW}/' "${ROOT}/poll.sh"
  grep -qF -- "${new}" "${ROOT}/poll.sh"
  mkdir -p "${ROOT}/bin"
  { printf '#!/usr/bin/env bash\nPS=%q; LIST=%q\n' "$(command -v ps)" "${PL_PS:-}"
    # shellcheck disable=SC2016 # the stub expands its own variables
    printf '%s\n' '[ "$*" = "-A -ww -o command=" ] || exec "${PS}" "$@"' 'printf "%s\n" "${LIST}"'
  } > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
  FX_ENV+=("PATH=${ROOT}/bin:${PATH}")
}

# A builder blocked on a permission prompt: one prompt line, the user answers it in its pane, and the
# record's sixth field says when the stop was first found.
fx_prompt_lines() {
  pl_project
  resend_agent plp w:p1 blocked "${PL_PROMPT}"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}
