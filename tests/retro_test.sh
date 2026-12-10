#!/usr/bin/env bash
# retro_test.sh — `swarm.sh retro [--since <tag>] [--memory <dir>]` over a fixture project tagged
# v0.1.0 and v0.2.0, its origin out of reach, with a gh first on PATH that records each call and exits 1: with no --since it
# names v0.2.0 and its commit's day (from the local origin/HEAD, which unset asks for --since), --since v0.1.0 names that tag's day, and an unknown tag exits
# non-zero naming it. Its first lines name the short commit of the git checkout swarm.sh runs from, or,
# run from a copy of bin/ and .claude-plugin/ outside any, plugin.json's version and that it is not one. The
# memories section prints each swarm-dev note's name and description but not MEMORY.md (tagged
# project: swarm-dev, under metadata: or at the top, or with swarm in its name: or description:),
# skips a note about something else, with swarm only in its body, and counts it after the list, says so for an empty
# or missing folder, and with no --memory reads the folder named for the project's main checkout
# under CLAUDE_PROJECTS_DIR, from a worktree too. In the copy, the Go fixture section with a 3 in <memory>/fixture-exit
# prints its error and fails the run while every section still runs, in name order, and a .py section imports
# bin/lib's report.py, not the project's. A full run makes no gh call. In the copy,
# a binary gone after load_settings (SWARMDEV_BIN naming no file by then) changes only the sections with a marker in bin/sections/retro/
# (findings, incidents, memories and reaped), each printing the binary's line as its error; given the fixture's
# marker bin/sections/retro/fixture, the Go fixture section runs through the binary (SWARMDEV_BIN,
# which make test sets) in name order and prints the context, the findings_open lines and
# SWARM_FINDING_REVIEWERS a .py section gets; a 3 in <memory>/fixture-exit is its error, and with a
# missing binary it prints the binary's line as its error while the .py sections still run.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <got> <want>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# gh records each call and fails; herdr fails. git reads no user config, so no signer is asked.
STUB_BIN="${ROOT}/bin"; GH_CALLS="${ROOT}/gh-calls"; mkdir -p "${STUB_BIN}" "${ROOT}/tmp"
printf '#!/bin/sh\nprintf "%%s\\n" "$*" >> "%s"\nexit 1\n' "${GH_CALLS}" > "${STUB_BIN}/gh"
printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/herdr"
chmod +x "${STUB_BIN}/gh" "${STUB_BIN}/herdr"
: > "${ROOT}/gitconfig"
export PATH="${STUB_BIN}:${PATH}" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp" TZ=UTC \
  GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com \
  GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS

# The project: v0.1.0 committed on 2026-01-05, v0.2.0 on 2026-02-10, both on origin's main.
O="${ROOT}/origin.git"; P="${ROOT}/p"
git init -q --bare -b main "${O}"
git init -q -b main "${P}"
mkdir -p "${P}/.swarm" "${P}/docs/stories"; touch "${P}/docs/stories/README.md"
git -C "${P}" add -A
GIT_COMMITTER_DATE="2026-01-05T10:00:00Z" git -C "${P}" commit -q -m one
git -C "${P}" tag v0.1.0
GIT_COMMITTER_DATE="2026-02-10T10:00:00Z" git -C "${P}" commit -q --allow-empty -m two
git -C "${P}" tag v0.2.0
git -C "${P}" remote add origin "${O}"
git -C "${P}" push -q origin main --tags
git -C "${P}" remote set-head origin main
# origin cannot be reached from here on: retro finds the default tag offline, from the local origin/HEAD.
mv "${O}" "${O}.gone"

# The logs every later section reads: findings declined and fixed, intervene, other incident and reap lines.
printf '%s\n' $'2026-02-11\tdocs\tredscaresu/x#1\tthe README names a gone flag\tdeclined\tcodex\tout-of-scope' \
  $'2026-02-12\ttest-gap\tredscaresu/x#2\tno case for an empty file\tfixed\tcodex\t\t1' > "${P}/.swarm/findings.tsv"
sw() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" "$@"); }
sw intervene user-caught flaky-test "a test failed twice before anyone looked" >/dev/null
sw intervene lead-hand flaky-test "typed into a stalled conductor's pane" >/dev/null
printf '%s\n' $'2026-02-13T09:00:00Z\tincident\tconduct-e\t-\tstalled: no output for 30m' \
  $'2026-02-13T10:00:00Z\treap\ttests/slow_test.sh\t-\tTIMEOUT after 600s' >> "${P}/.swarm/events.tsv"

# The memory folders: three swarm-dev notes (tagged under metadata:, past a blank and a comment line, named swarm-lead-decides, Swarm in
# the description) and one about something else with swarm only in its body, the index, a session
# log and a subfolder with a tagged note beside them; an empty one; the default one, its note tagged at the top level with a trailing comment.
M="${ROOT}/memory"; E="${ROOT}/empty"; mkdir -p "${M}" "${E}"
printf -- '---\nname: wait-on-ci\ndescription: wait on CI with wait-pr, never a loop\nmetadata:\n  type: feedback\n\n# tags\n  project: swarm-dev\n---\n\nbody\n' > "${M}/wait-on-ci.md"
printf -- '---\nname: swarm-lead-decides\ndescription: make routine calls without asking\n---\n' > "${M}/swarm-lead-decides.md"
printf -- '---\nname: board-dir\ndescription: the Swarm board lives in board/\n---\n' > "${M}/board-dir.md"
printf -- '---\nname: co-kanban-board\ndescription: where the work backlog lives\nmetadata:\n  type: reference\n---\n\nits pipeline is the swarm-dev plugin\n' > "${M}/co-kanban-board.md"
printf -- '- [Wait on CI](wait-on-ci.md) — index line\n' > "${M}/MEMORY.md"
echo '{"secret":"session text"}' > "${M}/s1.jsonl"
mkdir -p "${M}/old"; printf -- '---\nname: old-note\ndescription: in a subfolder\nproject: swarm-dev\n---\n' > "${M}/old/old-note.md"
D="${CLAUDE_PROJECTS_DIR}/${P//[^A-Za-z0-9]/-}/memory"; mkdir -p "${D}"
printf -- '---\nname: default-note\ndescription: read from the default folder\nproject: swarm-dev # tagged by hand\n---\n' > "${D}/default-note.md"

: > "${GH_CALLS}"
rc=0; out="$(sw retro --memory "${M}")" || rc=$?
check "a full retro over the fixture's findings, events and memory exits 0" "${rc}" 0
check "with no --since retro names v0.2.0 and its day" "$(sed -n 1p <<< "${out}")" "retro since v0.2.0: from 2026-02-10, the day of its commit"
check "--memory prints the swarm-dev notes' names and descriptions, not MEMORY.md, and counts the note it skipped" \
  "$(sed -n '/^## memories$/,/^$/p' <<< "${out}")" \
  "## memories"$'\n'"board-dir.md: board-dir — the Swarm board lives in board/"$'\n'"swarm-lead-decides.md: swarm-lead-decides — make routine calls without asking"$'\n'"wait-on-ci.md: wait-on-ci — wait on CI with wait-pr, never a loop"$'\n'"1 other notes skipped (not tagged project: swarm-dev)"

git -C "${P}" remote set-head origin -d
rc=0; err="$(sw retro --memory "${M}" 2>&1)" || rc=$?
check "with origin/HEAD unset and no --since, retro exits non-zero and asks for --since" \
  "${rc} $([[ "${err}" == *"origin/HEAD is not set"*"--since <tag>"* ]] && echo asks)" "1 asks"
git -C "${P}" remote set-head origin main

check "--since v0.1.0 names v0.1.0's day" "$(sw retro --since v0.1.0 --memory "${M}" | sed -n 1p)" \
  "retro since v0.1.0: from 2026-01-05, the day of its commit"
rc=0; err="$(sw retro --since v9.9.9 --memory "${M}" 2>&1)" || rc=$?
check "--since v9.9.9 exits non-zero" "$([[ ${rc} -ne 0 ]] && echo nonzero)" nonzero
check "and names v9.9.9" "$([[ "${err}" == *"no tag v9.9.9 in "* ]] && echo named)" named

check "an empty folder prints the line saying it holds none" "$(sw retro --memory "${E}" | sed -n '/^## memories$/{n;p;}')" \
  "no memory notes: ${E} holds none"
check "a missing folder says it does not exist" "$(sw retro --memory "${ROOT}/gone" | sed -n '/^## memories$/{n;p;}')" \
  "no memory notes: ${ROOT}/gone does not exist"
check "with no --memory the project's folder under CLAUDE_PROJECTS_DIR is read" "$(sw retro | sed -n '/^## memories$/{n;p;}')" \
  "default-note.md: default-note — read from the default folder"
git -C "${P}" worktree add -q -b wt "${ROOT}/p-wt"
check "with SWARM_PROJECT naming a worktree, the main checkout's folder is read" \
  "$(cd "${ROOT}" && env -u HERDR_ENV SWARM_PROJECT="${ROOT}/p-wt" bash "${REPO}/bin/swarm.sh" retro --since v0.2.0 | sed -n '/^## memories$/{n;p;}')" \
  "default-note.md: default-note — read from the default folder"

check "no retro run above made a gh call" "$(cat "${GH_CALLS}")" ""

# A copy of bin/ and .claude-plugin/ at the top of a git checkout of its own names that checkout's commit.
G="${ROOT}/plugin-git"; mkdir -p "${G}"
cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${G}/"
git init -q "${G}"; git -C "${G}" add -A; git -C "${G}" commit -q -m plugin
check "run from a checkout it names the checkout's short commit" \
  "$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${G}/bin/swarm.sh" retro --memory "${M}" | sed -n 2p)" \
  "written by swarm.sh at commit $(git -C "${G}" rev-parse --short HEAD)"

# A copy of bin/ and .claude-plugin/ outside any git checkout, with the Go fixture section's marker and a 3 in
# <memory>/fixture-exit, so that section fails, and a .py section after memories that imports report, beside a
# project-root report.py and json.py that must not load. The fixture section runs through the binary make test sets.
[[ -n "${SWARMDEV_BIN:-}" && -x "${SWARMDEV_BIN}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this under make test"; exit 1; }
C="${ROOT}/plugin"; mkdir -p "${C}"
cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${C}/"
mkdir -p "${C}/bin/sections/retro"
: > "${C}/bin/sections/retro/fixture"
echo 3 > "${M}/fixture-exit"
printf 'import report\nprint(report.__file__)\n' > "${C}/bin/lib/retro_zz_lib.py"
echo 'print("project report.py")' > "${P}/report.py"
printf 'open("%s/json-imported", "w")\n' "${ROOT}" > "${P}/json.py"
version="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${C}/.claude-plugin/plugin.json")"
rc=0; out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${C}/bin/swarm.sh" retro --memory "${M}" 2>/dev/null)" || rc=$?
rm -f "${M}/fixture-exit" "${C}/bin/sections/retro/fixture"
check "outside a git checkout it names plugin.json's version and says it is not one" "$(sed -n 2p <<< "${out}")" \
  "written by swarm.sh at version ${version}, not a git checkout"
check "reading that version imports no json.py from the project" "$([[ -e "${ROOT}/json-imported" ]] && echo imported || echo none)" none
check "a section that fails prints its error and fails the run" "$(grep '^error:' <<< "${out}") rc=${rc}" "error: fixture: exit 3 rc=1"
check "every section still runs, in name order" "$(grep '^## ' <<< "${out}" | tr '\n' ' ')" "## findings ## fixture ## incidents ## memories ## reaped ## recurring ## zz_lib "
check "a section imports bin/lib's report.py" "$(sed -n '/^## zz_lib$/{n;p;}' <<< "${out}")" "${C}/bin/lib/report.py"

# Go sections, in the copy. zz_ctx prints the context as the fixture does, so the two blocks must match.
retro_c() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT "$@" bash "${C}/bin/swarm.sh" retro --since v0.1.0 --memory "${M}" 2>&1); }
block() { sed -n "/^## $1\$/,/^\$/p" <<< "$2" | sed '1d;/^$/d'; }   # <name> <output>: the section's lines
missing="${ROOT}/no-such-binary"
withbin="$(retro_c)" && rc=0 || rc=$?
check "with no fixture marker and every section passing, retro exits 0" "${rc}" 0
# load_only_bin's stand-in answers load_settings, which every call runs first, then is gone for the sections.
load_only_bin "${missing}"
nobin="$(retro_c SWARMDEV_BIN="${missing}")" && rc=0 || rc=$?
# withbin with each marked section's lines replaced by the binary's line, as the missing binary should leave it.
# A marked section's lines run to the next heading, blank ones inside it too (incidents and reaped print one).
want="$(awk -v dir="${C}/bin/sections/retro" -v err="binary: SWARMDEV_BIN names '${missing}', which is not a file" '
  /^## / { if (held) print ""; held = 0; name = substr($0, 4); go = (system("test -e \"" dir "/" name "\"") == 0); print; if (go) print "error: " name ": " err; next }
  go { held = ($0 == ""); next }
  { print }' <<< "${withbin}")"
check "a missing binary changes only the marked sections, each printing the binary's line as its error" "${nobin}" "${want}"
check "and findings is one of them" "$(grep -c "^error: findings: binary: " <<< "${nobin}")" 1
check "a missing binary fails the run" "${rc}" 1

cat > "${C}/bin/lib/retro_zz_ctx.py" <<'SECTION'
import os
for k in "tag day project board events findings memory findings_open".split():
    print(f"{k} = {globals()[k]}")
with open(findings_open, encoding="utf-8", errors="replace") as f:
    for l in f.read().splitlines():
        print(f"open = {l}")
print(f"reviewers = {os.environ.get('SWARM_FINDING_REVIEWERS', '')}")
SECTION
mkdir -p "${C}/bin/sections/retro"
: > "${C}/bin/sections/retro/fixture"
out="$(retro_c)" && rc=0 || rc=$?
check "retro exits 0 with a Go section" "${rc}" 0
check "the Go section runs in name order" "$(grep '^## ' <<< "${out}" | tr '\n' ' ')" "## findings ## fixture ## incidents ## memories ## reaped ## recurring ## zz_ctx ## zz_lib "
check "the Go section prints the context, findings_open lines and reviewers a .py section gets" "$(block fixture "${out}")" "$(block zz_ctx "${out}")"
check "the Go section's context names the window and the open finding" \
  "$(block fixture "${out}" | grep -E '^(tag|day|memory|open) = ')" \
  "$(printf '%s\n' "tag = v0.1.0" "day = 2026-01-05" "memory = ${M}" $'open = out-of-scope\t2026-02-11 docs redscaresu/x#1: the README names a gone flag')"
check "the Go section is handed the reviewer list" "$(block fixture "${out}" | grep -c '^reviewers = .*codex')" 1

echo 3 > "${M}/fixture-exit"
rc=0; out="$(retro_c)" || rc=$?
rm -f "${M}/fixture-exit"
check "a Go section's exit 3 is its error, under its heading" "$(block fixture "${out}" | tail -1)" "error: fixture: exit 3"
check "the sections after a failing Go section still run" "$(block zz_ctx "${out}" | sed -n 1p)" "tag = v0.1.0"
check "retro exits 1 when a Go section failed" "${rc}" 1

load_only_bin "${missing}"
out="$(retro_c SWARMDEV_BIN="${missing}")" && rc=0 || rc=$?
check "with no binary, the Go section prints the binary's line as its error" "$(block fixture "${out}")" \
  "error: fixture: binary: SWARMDEV_BIN names '${missing}', which is not a file"
check "with no binary, the .py sections still run" "$(block zz_ctx "${out}" | sed -n 1p)" "tag = v0.1.0"
check "retro exits 1 with no binary for its Go section" "${rc}" 1

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
