#!/usr/bin/env bash
# reconcile_read_bounds_test.sh — reconcile bounds each gh read it makes of a repo, PR or branch with
# RECONCILE_READ_WAIT (here SWARM_RECONCILE_READ_WAIT=1): gh api graphql, gh pr view, the two gh pr list
# of a branch and gh repo view. A gh that hangs on one of them, a stub that starts a sleeping child,
# ends reconcile within 10 s with the cannot-read and not-pulling lines: the pull that is due is not
# made, and no process of the hung call's group is left. A gh repo view that fails at once still means
# the repo is not on GitHub, and the pull is made.
# gh is a stub; origin is a local bare repo, so gh is asked for its name.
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
PR="https://github.com/o/r/pull/1"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
said() { if grep -qF -- "$1" "${ROOT}/out"; then echo yes; else echo "no, got: $(cat "${ROOT}/out")"; fi; }

# gh hangs on the call whose arguments hold the words in ROOT/hang: it writes its process group to
# ROOT/gh.group and to the EXIT trap's record, prints ROOT/answer, and waits on a sleeping child. A call whose arguments
# hold the words in ROOT/refuse fails. Else repo view answers o/r, a branch has no open PR, and every
# other call fails.
mkdir -p "${ROOT}/bin"
cat > "${ROOT}/bin/gh" <<EOF
#!/usr/bin/env bash
if [[ " \$* " == *" \$(cat "${ROOT}/hang") "* ]]; then
  g="\$(ps -o pgid= -p \$\$ | tr -d ' ')"
  echo "\${g}" > "${ROOT}/gh.group"
  echo "\${g}" >> "${ROOT}/groups"
  cat "${ROOT}/answer"
  sleep 600 &
  wait
fi
[[ " \$* " != *" \$(cat "${ROOT}/refuse") "* ]] || exit 1
case " \$* " in
  " repo view "*) echo o/r ;;
  *" --state open "*) echo 0 ;;
  *) exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/gh"
: > "${ROOT}/answer"

# setup <name> <front-matter line>... — a bare origin whose board has story x with those lines; its
# main checkout <name>, with x's build in place; and a commit on the base that deletes x, as x's merged
# PR would, so a pull is due and would take x.
setup() {
  local d="${ROOT}/$1"; shift
  "${GIT[@]}" init -q --bare "${d}.git"
  "${GIT[@]}" clone -q "${d}.git" "${d}" 2>/dev/null
  mkdir -p "${d}/docs/stories"
  { echo ---; printf '%s\n' "$@" "kind: code"; echo ---; echo; echo "# x"; } > "${d}/docs/stories/x.md"
  echo ".swarm/" > "${d}/.gitignore"   # as init writes it
  "${GIT[@]}" -C "${d}" add .gitignore docs && "${GIT[@]}" -C "${d}" commit -q -m board && "${GIT[@]}" -C "${d}" push -q origin main
  "${GIT[@]}" -C "${d}" worktree add -q -b story/x "${d}-wt/x"
  "${GIT[@]}" clone -q "${d}.git" "${d}-up"
  "${GIT[@]}" -C "${d}-up" rm -q docs/stories/x.md && "${GIT[@]}" -C "${d}-up" commit -q -m "x's PR" && "${GIT[@]}" -C "${d}-up" push -q origin main
}

# bounded <name> <hang words> <refuse words> — swarm.sh reconcile in <name>, in a group of its own, with
# gh hanging and failing on the calls that hold them; BOUNDED is ended when it ends within LIMIT s, else
# hung, its group stopped. Its output is in ROOT/out.
bounded() {
  local pid end
  echo "$2" > "${ROOT}/hang"; echo "$3" > "${ROOT}/refuse"
  (cd "${ROOT}/$1" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_RECONCILE_READ_WAIT=1 \
    bash "${SWARM}" reconcile > "${ROOT}/out" 2>&1) &
  pid=$!
  group_record "${pid}" "${ROOT}/groups"
  BOUNDED=hung; end=$((SECONDS + LIMIT))
  while (( SECONDS < end )); do
    if ! kill -0 "${pid}" 2>/dev/null; then wait "${pid}" || true; BOUNDED=ended; break; fi
    sleep 0.1
  done
  stop_group "${pid}" "${ROOT}/groups" || true   # what reconcile's group left, and its record line
}

# left — the processes left in the group the hung gh ran in, after up to 5 s for the KILLed ones to be
# reaped, or none; then that group is stopped and its records dropped, so a later case whose stub never
# hangs cannot read this one's.
left() {
  local g i now=""
  g="$(cat "${ROOT}/gh.group" 2>/dev/null)" || { echo "gh never hung"; return; }
  for ((i = 0; i < 50; i++)); do
    now="$(pgrep -g "${g}" | tr '\n' ' ' || true)"
    [[ -n "${now}" ]] || break
    sleep 0.1
  done
  stop_group "${g}" "${ROOT}/groups" || true
  rm -f "${ROOT}/gh.group"
  echo "${now:-none}"
}

# unread <name> <hang words> <refuse words> <cannot-read line> <item> [note] — bounded, then what it must leave:
# the lines that say <item> is unread, and the checkout not pulled.
unread() {
  local d="${ROOT}/$1" head
  head="$(git -C "${d}" rev-parse HEAD)"
  bounded "$1" "$2" "$3"
  check "gh $2 hangs${6-}: reconcile ends within ${LIMIT} s, and no process of that call is left" "ended|none" "${BOUNDED}|$(left)"
  check "gh $2 hangs${6-}: reconcile says what it cannot read, and does not pull" "yes|yes|${head}" \
    "$(said "$4")|$(said "reconcile: not pulling ${d}: gh cannot read $5; fix that, then run reconcile again")|$(git -C "${d}" rev-parse HEAD)"
}

# x, ready with its build in place and no prs: line: reconcile reads its repo's name, then its branch in
# the batch, then, as the batch gave nothing, on its own with two lists. In the batch's case the list
# after it fails, as a list that answered would leave nothing unread.
NO_BRANCH="cannot read the PRs on story/x; x stays ready"
setup rv "status: ready"; unread rv "repo view" none "${NO_BRANCH}" "story/x (x)"
setup gq "status: ready"; unread gq "api graphql" "--state open" "${NO_BRANCH}" "story/x (x)"
# A batch that answers, x's branch with no PR, and then hangs is unread too.
echo '{"data":{"repository":{"h_x":{"nodes":[]},"o_x":{"totalCount":0}}}}' > "${ROOT}/answer"
setup ga "status: ready"; unread ga "api graphql" "--state open" "${NO_BRANCH}" "story/x (x)" " with its answer printed"
: > "${ROOT}/answer"
setup lo "status: ready"; unread lo "--state open" none "${NO_BRANCH}" "story/x (x)"
setup lm "status: ready"; unread lm "--state merged" none "${NO_BRANCH}" "story/x (x)"
# x in review: its one PR is read with gh pr view.
setup pv "status: review" "prs: ${PR}"; unread pv "pr view" none "cannot read ${PR}; x stays in review" "${PR} (x)"

# --- gh repo view fails at once, as for a repo that is not on GitHub: x's branch is not asked for, and
# the pull is made.
setup nr "status: ready"; bounded nr none "repo view"
check "gh repo view fails at once: the repo is not on GitHub, so nothing is unread and the pull is made" \
  "ended|no|$(git -C "${ROOT}/nr.git" rev-parse main)" \
  "${BOUNDED}|$(grep -q "cannot read" "${ROOT}/out" && echo yes || echo no)|$(git -C "${ROOT}/nr" rev-parse HEAD)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
