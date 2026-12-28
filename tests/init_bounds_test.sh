#!/usr/bin/env bash
# init_bounds_test.sh — swarm.sh init bounds its local git reads and its make -n check (SWARM_INIT_WAIT,
# here 1). A make that hangs, and a git that hangs on rev-parse --show-toplevel, each a stub that starts
# a sleeping child, end init within 10 s with the line a failing call prints: the no-check-target line,
# and 'not in a git repo'. Each leaves no process of the hung call's group. A git that hangs on config
# core.hooksPath ends init too, with no hook written, since the setting is unknown. The binary runs each
# git as git -C <dir> <args>, the form the git stubs match: init's check runs it as -C . (swarm.sh itself runs
# rev-parse --show-toplevel on the project as it starts, under no bound, so that one is let through).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${ROOT}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
LIMIT=10   # seconds init may take with one call hung
fails=0
REAL_GIT="$(command -v git)"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# stub <dir> <name> <test> — <dir>/<name>, which, when the shell test <test> on its arguments holds,
# writes its process group to ROOT/<name>.group and to the EXIT trap's record, and waits on a sleeping
# child; else runs the real git.
stub() {
  mkdir -p "$1"
  cat > "$1/$2" <<EOF
#!/usr/bin/env bash
if ${3}; then
  g="\$(ps -o pgid= -p \$\$ | tr -d ' ')"
  echo "\${g}" > "${ROOT}/$2.group"
  echo "\${g}" >> "${ROOT}/groups"
  sleep 600 &
  wait
fi
exec "${REAL_GIT}" "\$@"
EOF
  chmod +x "$1/$2"
}

# bounded <dir> <stub dir> — swarm.sh init in <dir>, <stub dir> first on PATH, in a group of its own;
# BOUNDED is ended when it ends within LIMIT s, else hung, its group stopped. Its output is in ROOT/out.
bounded() {
  local pid end
  (cd "$1" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="$2:${PATH}" SWARM_INIT_WAIT=1 \
    bash "${SWARM}" init > "${ROOT}/out" 2>&1) &
  pid=$!
  group_record "${pid}" "${ROOT}/groups"
  end=$((SECONDS + LIMIT))
  while (( SECONDS < end )); do
    if ! kill -0 "${pid}" 2>/dev/null; then
      wait "${pid}" || true
      stop_group "${pid}" "${ROOT}/groups" || true   # what init's group left, and its record line
      BOUNDED=ended; return
    fi
    sleep 0.1
  done
  stop_group "${pid}" "${ROOT}/groups" || true
  BOUNDED=hung
}

# left <name> — the processes left in the group the hung <name> stub ran in, after up to 5 s for the
# KILLed ones to be reaped, or none; then that group is stopped, and its record line and
# ROOT/<name>.group dropped, so a later case whose stub never runs cannot read this one's.
left() {
  local g i now=""
  g="$(cat "${ROOT}/$1.group" 2>/dev/null)" || { echo "no stub ran"; return; }
  for ((i = 0; i < 50; i++)); do
    now="$(pgrep -g "${g}" | tr '\n' ' ' || true)"
    [[ -n "${now}" ]] || break
    sleep 0.1
  done
  stop_group "${g}" "${ROOT}/groups" || true
  rm -f "${ROOT}/$1.group"
  echo "${now:-none}"
}

# --- A make that hangs: init ends with the no-check-target line.
p="${ROOT}/make"; git init -q "${p}"
stub "${ROOT}/make-bin" make true
bounded "${p}" "${ROOT}/make-bin"
check "a make -n check that hangs ends init within ${LIMIT} s" ended "${BOUNDED}"
check "init prints the no-check-target line for the hung make" yes \
  "$(grep -qxF "make has no check target: add one to the Makefile; until then CI fails every change that is not board-only, and the hook checks nothing" "${ROOT}/out" && echo yes || echo no)"
check "no process of the hung make's group is left" none "$(left make)"

# --- A git that hangs on rev-parse --show-toplevel: init ends with 'not in a git repo'.
p="${ROOT}/git"; git init -q "${p}"
stub "${ROOT}/git-bin" git '[[ "$*" == "-C . rev-parse --show-toplevel" ]]'
bounded "${p}" "${ROOT}/git-bin"
check "a git rev-parse --show-toplevel that hangs ends init within ${LIMIT} s" ended "${BOUNDED}"
check "init says it is not in a git repo" yes "$(grep -qF 'not in a git repo' "${ROOT}/out" && echo yes || echo no)"
check "no process of the hung git's group is left" none "$(left git)"

# --- A git that hangs on config core.hooksPath: init ends and writes no hook.
p="${ROOT}/hooks"; git init -q "${p}"
stub "${ROOT}/hooks-bin" git '[[ "$*" == "-C "*" config core.hooksPath" ]]'
bounded "${p}" "${ROOT}/hooks-bin"
check "a git config core.hooksPath that hangs ends init within ${LIMIT} s" ended "${BOUNDED}"
check "init writes no hook when it cannot read core.hooksPath, and says so" "yes|no" \
  "$(grep -qF 'wrote no hook: cannot read core.hooksPath (git config exited 142); run init again' "${ROOT}/out" && echo yes || echo no)|$([[ -e "${p}/.git/hooks/pre-commit" ]] && echo yes || echo no)"
check "no process of the hung git config's group is left" none "$(left git)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
