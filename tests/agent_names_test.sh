#!/usr/bin/env bash
# agent_names_test.sh — herdr holds an agent's name cut at 32 characters (agent_name), so a long epic's
# conductor runs as the first 32 characters of conduct-<epic>. With no brief of it in .swarm/briefs,
# next and status map that cut name back to its epic on the board (conduct_epic, through name_to_slug
# and the binary's _name-slug): they find its report, watch its epic and start no second conductor.
# A short name maps as before, with its epic on the board or gone from it.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
fails=0
ROOT="$(mktemp -d)"; trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
# The claude stub goes first on PATH, so no run here reaches the real claude.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
mkdir -p "${ROOT}/stub"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/stub/claude"
export PATH="${ROOT}/stub:${PATH}"

LONG=claude-security-everywhere
CUT="conduct-${LONG}"; CUT="${CUT:0:32}"   # conduct-claude-security-everywhe

ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; fails=$((fails + 1)); }

# project <dir> <epic> <conductor name> <report: yes|no> [epic file: yes|no] — a git project whose
# active <epic> has a ready story, with no conductor brief, and a herdr stub that lists <conductor
# name> working in a pane the project recorded. With report yes, the conductor has written its report
# under the whole epic slug, as the conduct entry's Start (internal/conduct) names it.
project() {
  local d="$1" epic="$2" name="$3"
  mkdir -p "${d}/docs/stories" "${d}/docs/epics" "${d}/bin" "${d}/.swarm/state"
  echo "# Stories" > "${d}/docs/stories/README.md"
  if [[ "${5:-yes}" == yes ]]; then
    printf -- '---\nstatus: active\n---\n\n# %s\n' "${epic}" > "${d}/docs/epics/${epic}.md"
    printf -- '---\nstatus: ready\nkind: code\nepic: %s\n---\n\n# s1\n' "${epic}" > "${d}/docs/stories/s1.md"
  fi
  echo "w:7 ${name}" > "${d}/.swarm/state/${epic}"
  [[ "$4" != yes ]] || echo report > "${d}/.swarm/conduct-${epic}.report.md"
  cat > "${d}/bin/herdr" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") echo '{"result":{"agents":[{"name":"${name}","agent_status":"working","pane_id":"w:7"}]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${d}/bin/herdr"
  (cd "${d}" || exit 1 && git init -q && git add -A && git -c user.email=t@t -c user.name=t commit -qm init)
}

# run_in <dir> <command> — swarm.sh <command> inside herdr in <dir>; stdout in out, stderr in err.
run_in() {
  out="$(cd "$1" || exit 1 && HERDR_ENV=1 PATH="$1/bin:${PATH}" bash "${SWARM}" "$2" 2> "$1.err")" || true
  err="$(cat "$1.err")"
}

# reported_then <name> — true when next's output in out is the front line for <name>'s report, which
# no close collected, then the step collect <name>: both name the conductor by the same name, and the
# front line's exit closes it by that name too.
reported_then() {
  [[ "${out%%$'\n'*}" == "idle: conductor $1 has reported ("*"), exit: read "*".report.md and relay it, then swarm.sh close $1" && "$(sed -n 2p <<< "${out}")" == "collect $1" ]]
}

# If conduct_epic stops mapping a cut name back to its epic on the board, next looks for the report
# under the cut (conduct-claude-security-everywhe.report.md), never finds it, and waits forever.
P="${ROOT}/long-reported"; project "${P}" "${LONG}" "${CUT}" yes
run_in "${P}" next
if reported_then "${CUT}"; then ok "next collects a long epic's conductor by its cut name, with no brief"
else bad "next collects a long epic's conductor by its cut name, with no brief" "first lines '$(sed -n 1,2p <<< "${out}")'"; fi
run_in "${P}" status
if grep -qxF -- "  collect ${CUT}" <<< "${out}"; then ok "status names the collect of a long epic's conductor"
else bad "status names the collect of a long epic's conductor" "no '  collect ${CUT}' line in: ${out}"; fi

# If it stops, next watches an epic named for the cut, which is not on the board, and says so on
# stderr. If next stops seeing the running conductor as the long epic's (conduct_ready compares the
# epic's conductor name with herdr's), it tries to start a second one, and says so.
P="${ROOT}/long-working"; project "${P}" "${LONG}" "${CUT}" no
run_in "${P}" next
if grep -qF -- "no epic " <<< "${err}"; then bad "next watches the long epic itself" "stderr: ${err}"
else ok "next watches the long epic itself, not one named for the cut"; fi
if [[ "${out%%$'\n'*}" == "wait ${CUT}" ]] && ! grep -qE -- "started:|conduct ${LONG} failed" <<< "${out}"; then
  ok "next waits on the long epic's running conductor and starts no second one"
else bad "next waits on the long epic's running conductor and starts no second one" "out: ${out}"; fi

# If a short name stops mapping as it did, its report is not found either.
P="${ROOT}/short"; project "${P}" e1 conduct-e1 yes
run_in "${P}" next
if reported_then conduct-e1; then ok "next collects a short epic's conductor, with no brief"
else bad "next collects a short epic's conductor, with no brief" "first lines '$(sed -n 1,2p <<< "${out}")'"; fi

# A short name whose epic file is gone, and no brief: the name without conduct- is its epic, as before.
# The board still has e1-two, whose conductor name starts with conduct-e1: if a short name is read as a
# prefix, as a cut one is, next takes e1-two's report path and waits on.
P="${ROOT}/short-gone"; project "${P}" e1 conduct-e1 yes no
printf -- '---\nstatus: active\n---\n\n# e1-two\n' > "${P}/docs/epics/e1-two.md"
run_in "${P}" next
if reported_then conduct-e1; then ok "next collects a short conductor whose epic left the board"
else bad "next collects a short conductor whose epic left the board" "first lines '$(sed -n 1,2p <<< "${out}")'"; fi

[[ ${fails} -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all passed"
