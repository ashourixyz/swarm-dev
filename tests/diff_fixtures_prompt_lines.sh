# shellcheck shell=bash
# diff_fixtures_prompt_lines.sh — tests/diff_run.sh's fixtures for prompt_lines (bin/lib/lifecycle.sh),
# wait --lead's prompt: lines. Each runs one `swarm.sh wait --lead 0` poll with a herdr stub that
# answers the agent list and each pane read with a pane screen, the project's claude-projects folder
# holding each agent's empty session log, and a ps stub whose process list is fixed. So the kind each
# pane is read as, the lines printed, the .swarm/lead/stuck record and the manual marks kept or dropped
# are compared between two trees: a base whose prompt_lines classifies the reads with its inline Python
# kinds program, and a head that runs the binary's _stuck-kinds entry. The project, agent and stub
# helpers are diff_fixtures_resend.sh's, which diff_run.sh sources by the same glob as this file; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# pl_seen <line> — a line in .swarm/lead/seen, as an earlier poll left it.
pl_seen() { printf '%s\n' "$1" >> "${P}/.swarm/lead/seen"; }

# A builder blocked on a permission prompt: one prompt line, the user answers it in its pane, and the
# record's sixth field says when the stop was first found.
fx_prompt_lines() {
  pl_project
  resend_agent plp w:p1 blocked "${PL_PROMPT}"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# A builder whose story is not on the board, on a prompt over the manual-mode footer (manual-prompt):
# a prompt line whose exit also turns manual mode off, as no restart applies.
fx_prompt_lines_manual_prompt() {
  pl_project
  resend_agent plm w:p1 blocked "${PL_MANUAL_PROMPT}"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# An idle builder whose turn ended on the login stop: the line names /login and a resume tell.
fx_prompt_lines_login() {
  pl_project
  resend_agent pll w:p1 idle "${PL_LOGIN}"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# An idle builder on an API error stop while a swarm.sh wait names it, and one with none: the first
# stop is hidden, its seen line kept and its record left with the key it had; the second gets its line.
fx_prompt_lines_api_wait() {
  PL_PS="$(printf 'bash /x/bin/swarm.sh wait --lead 0\nbash /x/bin/swarm.sh wait plw')"
  pl_project
  resend_agent plw w:p1 idle "${PL_API_ERROR}"
  resend_agent pla w:p2 idle "${PL_API_ERROR}"
  pl_seen "prompt: plw (api-error), exit: herdr agent read plw, then tell the user what it shows"
  printf 'plw\tw:p1\tidle:old\tapi-error\t1\n' > "${P}/.swarm/lead/stuck"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1" "herdr agent read w:p2")
}

# Two builders, each with a manual mark, their panes read this poll: one runs a command with the
# manual-mode footer below (:m), so its mark stays; one is at a clear box, so its mark goes. Neither
# gets a line.
fx_prompt_lines_mid_manual() {
  pl_project
  resend_agent plr w:p1 idle "${PL_MID_MANUAL}"
  resend_agent plc w:p2 idle "${PL_CLEAR}"
  mkdir -p "${P}/.swarm/lead/manual"
  printf '%s\n' "${RESEND_SESSION}" > "${P}/.swarm/lead/manual/plr"
  printf '%s\n' "${RESEND_SESSION}" > "${P}/.swarm/lead/manual/plc"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1" "herdr agent read w:p2")
}

# An idle builder at a clear box, last found on a prompt: its seen line goes with no new line, and its
# record says - (clear).
fx_prompt_lines_clear() {
  pl_project
  resend_agent plx w:p1 idle "${PL_CLEAR}"
  pl_seen "prompt: plx (prompt), exit: the user answers it in pane w:p1"
  printf 'plx\tw:p1\tidle:-\tprompt\t1\t1\n' > "${P}/.swarm/lead/stuck"
  resend_stub
  FX_CALLS+=("herdr agent read w:p1")
}

# herdr's agent list fails: the poll reads no pane, keeps every prompt: line in seen and prints them.
fx_prompt_lines_list_fails() {
  pl_project
  resend_agent plf w:p1 blocked "${PL_PROMPT}"
  pl_seen "prompt: plf (prompt), exit: the user answers it in pane w:p1"
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# The body: swarm.sh _stuck-kinds on two pane read files, a permission prompt and one over the
# manual-mode footer, which a head tree runs in the binary, with its stdout, stderr and exit status
# dropped, so tests/nopy_list.txt can bar python3 for it. A tree with no bin/ported/_stuck-kinds runs
# nothing, so both trees match.
fx_stuck_kinds_body() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/reads"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  # shellcheck disable=SC2059 # the screens are printf text
  printf "${PL_PROMPT}" > "${P}/reads/@1"
  # shellcheck disable=SC2059
  printf "${PL_MANUAL_PROMPT}" > "${P}/reads/@2"
  FX_CWD="${P}"; FX_CALLS=()
  if [[ -f "${TREE}/bin/ported/_stuck-kinds" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _stuck-kinds "${P}/reads/@1" "${P}/reads/@2")
  else
    FX_CMD=(true)
  fi
}
