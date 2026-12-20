#!/usr/bin/env bash
# pull_bounds_test.sh — reconcile's pull bounds each git call it makes: the fetch with PULL_WAIT, every
# local call with PULL_LOCAL_WAIT (here SWARM_PULL_WAIT=1 and SWARM_PULL_LOCAL_WAIT=1). A git that hangs
# on the pull's fetch, and one that hangs on its merge --ff-only, each a stub that starts a sleeping
# child, end reconcile within 10 s with the line a failing call prints: cannot fetch, and git refused
# the pull. The hung merge puts back every change made for it: the key edit moved to state, that state,
# and an untracked copy the pull would bring. A git that hangs on the key check's read of a story at
# the upstream stops reconcile, naming it, with nothing moved, as a cut read must not pass the check.
# Each leaves no process of the hung call's group.
# gh is a stub that fails; origin is a local bare repo.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${ROOT}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
LIMIT=10   # seconds reconcile may take with one call hung
fails=0
REAL_GIT="$(command -v git)"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
same() { if cmp -s "$1" "$2"; then echo same; else echo differs; fi; }

# gh fails every call, so no read reaches GitHub.
mkdir -p "${ROOT}/gh-bin"
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/gh-bin/gh"
chmod +x "${ROOT}/gh-bin/gh"

# stub <dir> <test> — <dir>/git, which, when the shell test <test> on its arguments holds, writes its
# process group to ROOT/git.group and to the EXIT trap's record, and waits on a sleeping child; else
# runs the real git.
stub() {
  mkdir -p "$1"
  cat > "$1/git" <<EOF
#!/usr/bin/env bash
if ${2}; then
  g="\$(ps -o pgid= -p \$\$ | tr -d ' ')"
  echo "\${g}" > "${ROOT}/git.group"
  echo "\${g}" >> "${ROOT}/groups"
  sleep 600 &
  wait
fi
exec "${REAL_GIT}" "\$@"
EOF
  chmod +x "$1/git"
}

# bounded <dir> <stub dir> <setting>... — swarm.sh reconcile in <dir> with each <setting> (NAME=value)
# set, <stub dir> first on PATH, in a group of its own; BOUNDED is ended when it ends within LIMIT s,
# else hung, its group stopped. Its output is in ROOT/out.
bounded() {
  local dir="$1" bin="$2" pid end; shift 2
  (cd "${dir}" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${bin}:${ROOT}/gh-bin:${PATH}" "$@" \
    bash "${SWARM}" reconcile > "${ROOT}/out" 2>&1) &
  pid=$!
  group_record "${pid}" "${ROOT}/groups"
  end=$((SECONDS + LIMIT))
  while (( SECONDS < end )); do
    if ! kill -0 "${pid}" 2>/dev/null; then
      wait "${pid}" || true
      stop_group "${pid}" "${ROOT}/groups" || true   # what reconcile's group left, and its record line
      BOUNDED=ended; return
    fi
    sleep 0.1
  done
  stop_group "${pid}" "${ROOT}/groups" || true
  BOUNDED=hung
}

# left — the processes left in the group the hung git stub ran in, after up to 5 s for the KILLed ones
# to be reaped, or none; then that group is stopped, and its record line and ROOT/git.group dropped,
# so a later case whose stub never runs cannot read this one's.
left() {
  local g i now=""
  g="$(cat "${ROOT}/git.group" 2>/dev/null)" || { echo "no stub ran"; return; }
  for ((i = 0; i < 50; i++)); do
    now="$(pgrep -g "${g}" | tr '\n' ' ' || true)"
    [[ -n "${now}" ]] || break
    sleep 0.1
  done
  stop_group "${g}" "${ROOT}/groups" || true
  rm -f "${ROOT}/git.group"
  echo "${now:-none}"
}

item() { # <file> <front-matter line>...
  local path="$1" title; shift
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

# setup <name> — a bare origin whose board has story e, with .swarm/ ignored; its main checkout
# <name>; and a clone <name>-up, which pushes a body line to e and a new story g, so the main checkout
# is behind and the pull changes e.
setup() {
  local d="${ROOT}/$1"
  "${GIT[@]}" init -q --bare "${d}.git"
  "${GIT[@]}" clone -q "${d}.git" "${d}" 2>/dev/null
  item "${d}/docs/stories/e.md" "status: ready" "kind: code"
  echo ".swarm/" > "${d}/.gitignore"   # as init writes it
  "${GIT[@]}" -C "${d}" add .gitignore docs && "${GIT[@]}" -C "${d}" commit -q -m board && "${GIT[@]}" -C "${d}" push -q origin main
  "${GIT[@]}" clone -q "${d}.git" "${d}-up"
  echo "the base's line" >> "${d}-up/docs/stories/e.md"
  item "${d}-up/docs/stories/g.md" "status: ready" "kind: code"
  "${GIT[@]}" -C "${d}-up" add docs && "${GIT[@]}" -C "${d}-up" commit -q -m "edit e, add g" && "${GIT[@]}" -C "${d}-up" push -q origin main
}

# --- A git that hangs on the pull's fetch: reconcile ends with the pull's cannot-fetch line.
# BehindUpstream's fetch (internal/reconcile), made first to see whether a pull is due, goes through
# (its mkdir makes ROOT/fetched); the next fetch, the pull's, finds it there and hangs.
setup fe
stub "${ROOT}/fe-bin" '[[ " $* " == *" fetch "* ]] && ! mkdir "'"${ROOT}"'/fetched" 2>/dev/null'
before="$(git -C "${ROOT}/fe" rev-parse HEAD)"
bounded "${ROOT}/fe" "${ROOT}/fe-bin" SWARM_PULL_WAIT=1
check "a git fetch that hangs in the pull ends reconcile within ${LIMIT} s" ended "${BOUNDED}"
check "reconcile prints the pull's cannot-fetch line, and HEAD stays" "yes|${before}" \
  "$(grep -qF "reconcile: cannot pull ${ROOT}/fe: cannot fetch; pull it by hand, then run reconcile again" "${ROOT}/out" && echo yes || echo no)|$(git -C "${ROOT}/fe" rev-parse HEAD)"
check "no process of the hung fetch's group is left" none "$(left)"

# --- A git that hangs on the pull's merge --ff-only: reconcile ends with the refused-pull line, and
# every change made for the pull is put back: e's key edit (kind: lead, which the pull moves to its
# state), e's state, and g's untracked copy, byte for byte the incoming one's, which the pull removes.
setup mg
mkdir -p "${ROOT}/mg/.swarm/board-state/stories"
printf '%s\n' "attempts: 1" "attempts@base:" > "${ROOT}/mg/.swarm/board-state/stories/e"
cp "${ROOT}/mg/.swarm/board-state/stories/e" "${ROOT}/mg-se"
perl -pi -e 's|^kind: code$|kind: lead|' "${ROOT}/mg/docs/stories/e.md"; cp "${ROOT}/mg/docs/stories/e.md" "${ROOT}/mg-e"
cp "${ROOT}/mg-up/docs/stories/g.md" "${ROOT}/mg/docs/stories/g.md"; cp "${ROOT}/mg/docs/stories/g.md" "${ROOT}/mg-g"
stub "${ROOT}/mg-bin" '[[ " $* " == *" merge -q --ff-only "* ]]'
before="$(git -C "${ROOT}/mg" rev-parse HEAD)"
bounded "${ROOT}/mg" "${ROOT}/mg-bin" SWARM_PULL_LOCAL_WAIT=1
check "a git merge --ff-only that hangs in the pull ends reconcile within ${LIMIT} s" ended "${BOUNDED}"
check "reconcile moves e's keys, then prints the refused-pull line" "yes|yes" \
  "$(grep -qF "reconcile: docs/stories/e.md changed only swarm.sh's own keys" "${ROOT}/out" && echo yes || echo no)|$(grep -qF "reconcile: cannot pull ${ROOT}/mg: git refused the pull (" "${ROOT}/out" && echo yes || echo no)"
check "and every change made for it is put back: HEAD, e's edit, e's state, g's copy" "${before}|same|same|same" \
  "$(git -C "${ROOT}/mg" rev-parse HEAD)|$(same "${ROOT}/mg-e" "${ROOT}/mg/docs/stories/e.md")|$(same "${ROOT}/mg-se" "${ROOT}/mg/.swarm/board-state/stories/e")|$(same "${ROOT}/mg-g" "${ROOT}/mg/docs/stories/g.md")"
check "no process of the hung merge's group is left" none "$(left)"

# --- A git that hangs on keys_meet_base's read of e at the upstream: the check on e's keys cannot
# tell, so reconcile stops, naming e, and moves nothing; a cut read never passes the check.
setup kb
perl -pi -e 's|^kind: code$|kind: lead|' "${ROOT}/kb/docs/stories/e.md"; cp "${ROOT}/kb/docs/stories/e.md" "${ROOT}/kb-e"
stub "${ROOT}/kb-bin" '[[ " $* " == *" show @{upstream}:docs/stories/e.md "* ]]'
before="$(git -C "${ROOT}/kb" rev-parse HEAD)"
bounded "${ROOT}/kb" "${ROOT}/kb-bin" SWARM_PULL_LOCAL_WAIT=1
check "a git show of e at the upstream that hangs ends reconcile within ${LIMIT} s" ended "${BOUNDED}"
check "reconcile stops, naming e, and HEAD, e's edit and its state stay" "yes|${before}|same|gone" \
  "$(grep -qF "reconcile: cannot pull ${ROOT}/kb: cannot read docs/stories/e.md at HEAD and upstream to check its keys, so every edit stays; pull it by hand, then run reconcile again" "${ROOT}/out" && echo yes || echo no)|$(git -C "${ROOT}/kb" rev-parse HEAD)|$(same "${ROOT}/kb-e" "${ROOT}/kb/docs/stories/e.md")|$([[ -e "${ROOT}/kb/.swarm/board-state/stories/e" ]] && echo there || echo gone)"
check "no process of the hung show's group is left" none "$(left)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; cat "${ROOT}/out"; exit 1; }
echo "all passed"
