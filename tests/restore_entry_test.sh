#!/usr/bin/env bash
# restore_entry_test.sh — the binary's `_restore <data file> claude <arg>...`, what herdr will run in a
# restored pane to bring a Claude agent back, driven over a data file this test writes, with a stub
# claude that prints its environment, arguments and stdin and exits 7. The stub gets exactly the kept
# names with the pane's values and the data file's own, its arguments and its stdin, and its code is
# _restore's. A TERM to _restore alone reaches the stub, and _restore exits 143. The ZDOTDIR is made
# afresh: a stray file, folder and link are gone, the link's target kept, and .zshenv and .zprofile
# are there at 0600 in a folder at 0700. A ZDOTDIR that is a link is refused in the wrapper's words with
# exit 1, a bad data file with exit 1, and a program other than claude or too few arguments with exit
# 2, and none of them starts anything. python3, awk, sed, perl and curl stand first on the pane's PATH
# as stubs that log and fail, and no run starts one. cmd/swarm/restore_run_test.go has the cases a
# test cannot make on disk without root, such as a ZDOTDIR another user owns.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[[ -d "${tmp}" ]] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# The programs the port removes, first on the pane's PATH, and the stub claude after them.
STUBS="${ROOT}/stubs"; mkdir -p "${STUBS}" "${ROOT}/bin" "${ROOT}/home" "${ROOT}/elsewhere"
for p in python3 awk sed perl curl; do
  printf '#!/bin/sh\necho "%s $*" >> "%s/programs"\nexit 1\n' "${p}" "${ROOT}" > "${STUBS}/${p}"; chmod +x "${STUBS}/${p}"
done
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/claude"
cat >> "${ROOT}/bin/claude" <<'STUB'
echo run >> "$R/runs"
/usr/bin/env > "$R/env"
printf '%s\n' "$@" > "$R/args"
if [ -n "$SWARM_STUB_WAITS" ]; then
  trap 'echo TERM >> "$R/signals"; trap - TERM; kill -TERM $$' TERM
  : > "$R/up"
  while :; do sleep 0.1; done
fi
cat > "$R/stdin"
exit 7
STUB
chmod +x "${ROOT}/bin/claude"

ZD="${ROOT}/s1.zdotdir"; DATA="${ROOT}/s1.restore"
data() { # <zdotdir> — the data file for a session whose ZDOTDIR that is
  cat <<JSON
{"keep": ["FAKE_SECRET", "HERDR_ENV", "HERDR_PANE_ID", "HERDR_TAB_ID", "HOME", "PATH"], "prefixes": ["LC_", "SWARM_"],
 "pane": ["HERDR_PANE_ID", "HERDR_TAB_ID"], "project": "/p/a b", "resume": "/r/s1.argv", "shell": "/bin/sh", "zdotdir": "$1",
 "zshenv": "__p=1", "zprofile": "export P=2", "gh_caller": "a1", "gh_log": "/l/gh.tsv", "gh_shim": "/shim"}
JSON
}
data "${ZD}" > "${DATA}"
# The restored pane's environment: names to keep, one herdr left empty, two an agent must not get.
PANE=(HOME="${ROOT}/home" PATH="${STUBS}:${ROOT}/bin:/usr/bin:/bin" FAKE_SECRET=pane-value HERDR_ENV=1 HERDR_PANE_ID=w:5
  HERDR_TAB_ID= SWARM_X=1 SWARM_GH_VIA=lead LEAK_TOKEN=leaked)
restore() { # <arg>... — _restore with those arguments in the pane; its exit code in rc, its stderr in the file err
  rm -f "${ROOT}/runs" "${ROOT}/env" "${ROOT}/args" "${ROOT}/stdin"
  rc=0; printf 'typed\nlines\n' | env -i "${PANE[@]}" "${SWARMDEV_BIN}" _restore "$@" > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
}
started() { if [[ -e "${ROOT}/runs" ]]; then echo started; else echo none; fi; }
names() { (cd "$1" && find . -mindepth 1 "${@:2}" | sort | tr '\n' ' '); }

# --- A restore over a ZDOTDIR left open to others, with a stray file, a folder and a link in it.
mkdir -p "${ZD}/cache/deep"; echo kept > "${ROOT}/elsewhere/f"
echo stray > "${ZD}/.zshrc"; echo stray > "${ZD}/cache/deep/f"; echo old > "${ZD}/.zshenv"; chmod 644 "${ZD}/.zshenv"
ln -s "${ROOT}/elsewhere" "${ZD}/link"; chmod 755 "${ZD}"
restore "${DATA}" claude --resume s1 "two words" ""
check "_restore exits with claude's own code, saying nothing" "7||" "${rc}|$(cat "${ROOT}/out")|$(cat "${ROOT}/err")"
# PWD, SHLVL, _ and OLDPWD are the stub's own shell's.
check "claude gets the kept names and the data file's, and no other" "FAKE_SECRET=pane-value
HERDR_ENV=1
HERDR_PANE_ID=w:5
HOME=${ROOT}/home
PATH=/shim:${STUBS}:${ROOT}/bin:/usr/bin:/bin
SHELL=/bin/sh
SWARM_GH_CALLER=a1
SWARM_GH_LOG=/l/gh.tsv
SWARM_PROJECT=/p/a b
SWARM_RESUME=/r/s1.argv
SWARM_X=1
ZDOTDIR=${ZD}" "$(grep -vE '^(PWD|SHLVL|_|OLDPWD)=' "${ROOT}/env" | LC_ALL=C sort)"
check "claude gets its arguments, a space and an empty one kept" "$(printf '%s\n' --resume s1 "two words" "")" "$(cat "${ROOT}/args")"
check "claude reads the pane's stdin" "$(printf 'typed\nlines')" "$(cat "${ROOT}/stdin")"
check "only .zshenv and .zprofile are left in the ZDOTDIR" "./.zprofile ./.zshenv " "$(names "${ZD}")"
check "both files are at 0600, in a folder at 0700" "./.zprofile ./.zshenv |${ZD}" \
  "$(names "${ZD}" -type f -perm 600)|$(find "${ZD}" -type d -perm 700)"
check "each file holds the data file's text" "__p=1|export P=2" "$(cat "${ZD}/.zshenv")|$(cat "${ZD}/.zprofile")"
check "a link in the ZDOTDIR goes, and what it names stays" "kept" "$(cat "${ROOT}/elsewhere/f")"

# --- No ZDOTDIR at all.
rm -rf "${ZD}"
restore "${DATA}" claude --resume s1
check "a missing ZDOTDIR is made at 0700 with its two files" "7|./.zprofile ./.zshenv |${ZD}" \
  "${rc}|$(names "${ZD}" -perm 600)|$(find "${ZD}" -type d -perm 700)"

# --- A TERM to _restore alone, not its group: claude gets it. env execs, so $! is _restore's own pid.
rm -f "${ROOT}/up" "${ROOT}/signals"
env -i "${PANE[@]}" SWARM_STUB_WAITS=1 "${SWARMDEV_BIN}" _restore "${DATA}" claude < /dev/null > "${ROOT}/out" 2> "${ROOT}/err" &
pid=$!
for ((i = 0; i < 300; i++)); do [[ ! -e "${ROOT}/up" ]] || break; sleep 0.1; done
check "claude is up before the TERM" yes "$([[ -e "${ROOT}/up" ]] && echo yes || echo no)"
kill -TERM "${pid}"; rc=0; wait "${pid}" || rc=$?
check "a TERM to _restore reaches claude, and _restore exits 143" "143|TERM" "${rc}|$(cat "${ROOT}/signals" 2>/dev/null)"

# --- The refusals: nothing starts.
echo stray > "${ZD}/.zshrc"
restore "${DATA}" sh -c "echo run >> '${ROOT}/runs'"
check "a program other than claude exits 2, saying so, and starts nothing" \
  "2|none|swarm: _restore takes <data file> claude <arg>...: the program \"sh\" is not claude" "${rc}|$(started)|$(cat "${ROOT}/err")"
check "and it leaves the ZDOTDIR as it was" "stray" "$(cat "${ZD}/.zshrc" 2>/dev/null)"
restore "${DATA}"
check "a data file alone exits 2, saying so, and starts nothing" \
  "2|none|swarm: _restore takes <data file> claude <arg>..., and was given 1 argument(s)" "${rc}|$(started)|$(cat "${ROOT}/err")"
restore "${ROOT}/no.restore" claude
check "a missing data file exits 1 and starts nothing" "1|none" "${rc}|$(started)"
echo '{"zdotdir": "/x"}' > "${ROOT}/bad.restore"
restore "${ROOT}/bad.restore" claude
check "a data file with a key missing exits 1, naming it, and starts nothing" \
  "1|none|swarm: ${ROOT}/bad.restore: restore data: gh_caller is missing" "${rc}|$(started)|$(cat "${ROOT}/err")"
rm -rf "${ZD}"; ln -s "${ROOT}/elsewhere" "${ZD}"
restore "${DATA}" claude
check "a ZDOTDIR that is a link exits 1 in the wrapper's words, and claude never starts" \
  "1|none|swarm: ${ZD} is not a folder of this user's, so the agent is not restored" "${rc}|$(started)|$(cat "${ROOT}/err")"
check "and the folder it names is as it was" "./f " "$(names "${ROOT}/elsewhere")"

check "no run started python3, awk, sed, perl or curl" "" "$(cat "${ROOT}/programs" 2>/dev/null || true)"

[[ ${fails} == 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all restore entry tests passed"
