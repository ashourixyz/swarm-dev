# shellcheck shell=bash
# diff_fixtures_release_upgrade.sh — tests/diff_run.sh's fixtures for what merge --release does once v1.3.0
# is confirmed: release_upgrade's plugin update and its move of the running agents, the read of herdr's
# list and of the agents' resume wrappers, and the new copy's PATH. A tree with the binary's
# _release-upgrade runs them in Go (internal/release's Upgrade); an older one ran them in bash.
# Each is the same swarm.sh merge --release [--upgrade] <url> on both trees, built on
# diff_fixtures_release_confirm.sh's rc_project (the own repo, a release the stubs confirm at once) and
# run through its rc_cmd, which exits 1 before swarm.sh runs unless `command -v claude` names the
# fixture's claude stub, so a stub left off PATH never runs a real claude plugin update. The tree under
# test is a checkout, so the install is read from ${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json,
# where merge_fixture.sh records one user install. herdr is ru_herdr's stub (FX_HERDR), claude
# ru_claude's. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX and the rest

# ru_project — rc_project with ru_claude's and ru_herdr's stubs, and herdr listing no agent. RU_NEW is
# where the plugin update leaves v1.3.0's swarm.sh, which rc_project makes empty.
ru_project() {
  rc_project
  RU_NEW="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh"
  ru_claude; ru_herdr; echo '{"result":{"agents":[]}}' > "${ROOT}/agents.json"
  FX_CALLS=("herdr agent list")
}
# ru_claude — ${ROOT}/bin/claude, the one rc_cmd checks for: it logs each call to ${ROOT}/claude.log and
# fails the marketplace update while ${ROOT}/claude.fail.marketplace is there, the plugin update while
# ${ROOT}/claude.fail.update is.
ru_claude() {
  # shellcheck disable=SC2016 # expanded when the stub runs
  printf '#!/bin/sh\necho "$*" >> %q\n[ ! -e %q."$2" ]\n' "${ROOT}/claude.log" "${ROOT}/claude.fail" > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/bin/claude"
}
# ru_herdr — FX_HERDR, ${ROOT}/rherdr: agent list prints ${ROOT}/agents.json, or fails while
# ${ROOT}/agents.json.fail is there; every other call goes to merge_fixture.sh's herdr stub.
ru_herdr() {
  { printf '#!/bin/sh\nL=%q H=%q\n' "${ROOT}/agents.json" "${ROOT}/bin/herdr"
    cat <<'HERDR'
if [ "$1 $2" = "agent list" ]; then
  [ ! -e "$L.fail" ] || { echo "herdr: no server" >&2; exit 1; }
  exec cat "$L"
fi
exec "$H" "$@"
HERDR
  } > "${ROOT}/rherdr"
  chmod +x "${ROOT}/rherdr"; FX_HERDR="${ROOT}/rherdr"
}
# ru_dir <dir>... — each <dir> a swarm project: a .claude/swarm/config in it.
ru_dir() { local d; for d in "$@"; do mkdir -p "${d}/.claude/swarm"; : > "${d}/.claude/swarm/config"; done; }
# ru_agents <cwd>:<session>... — herdr's list: agent a<n> for the <n>th pair, in that cwd (none when
# empty) with that agent session.
ru_agents() {
  local a n=0 l=""
  for a in "$@"; do
    n=$((n + 1))
    l+="${l:+,}{\"name\":\"a${n}\",\"pane_id\":\"w:${n}\",\"agent_status\":\"idle\",\"cwd\":\"${a%:*}\",\"agent_session\":{\"value\":\"${a##*:}\"}}"
  done
  echo "{\"result\":{\"agents\":[${l}]}}" > "${ROOT}/agents.json"
}
# ru_resume <session> <value> — <session>'s resume wrapper, setting SWARM_PROJECT to <value>, a Python
# string literal as written.
ru_resume() {
  local d="${CLAUDE_CONFIG_DIR}/swarm-dev/resume"
  mkdir -p "${d}"; printf 'env.update(SWARM_PROJECT=%s, SHELL="/bin/sh")\n' "$2" > "${d}/$1.py"
}
# ru_upgrade — --upgrade on the command, after rc_cmd's url.
ru_upgrade() { unset 'FX_CMD[${#FX_CMD[@]}-1]'; FX_CMD+=(--upgrade "${DIFF_GATE_URL}"); }
# ru_copy — v1.3.0's swarm.sh a stub: it logs its arguments, SWARM_PROJECT and PATH to
# ${ROOT}/upgrade.log and prints a line, then does what ${SWARM_PROJECT}/upgrade.do says: fail (exit
# 3), slow (sleeps past SWARM_UPGRADE_START_WAIT, 5 here) or busy (says another upgrade already runs
# here); else it ends 0. PATH holds an older plugin root's bin/ and its gh-shim, which the new PATH
# drops, as it drops the tree's own gh-shim.
ru_copy() {
  { printf '#!/bin/sh\nLOG=%q\n' "${ROOT}/upgrade.log"
    cat <<'COPY'
printf 'args=%s SWARM_PROJECT=%s PATH=%s\n' "$*" "${SWARM_PROJECT}" "${PATH}" >> "${LOG}"
echo "swarm.sh upgrade in ${SWARM_PROJECT}"
case "$(cat "${SWARM_PROJECT}/upgrade.do" 2>/dev/null)" in
  fail) echo "upgrade: cannot stop the agents" >&2; exit 3 ;;
  slow) sleep 30 ;;
  busy) echo "swarm.sh upgrade already runs here" ;;
esac
COPY
  } > "${RU_NEW}"
  mkdir -p "${ROOT}/old/.claude-plugin" "${ROOT}/old/bin/gh-shim"
  echo '{"name":"swarm-dev","version":"1.2.0"}' > "${ROOT}/old/.claude-plugin/plugin.json"
  printf '#!/bin/sh\necho "the old swarm.sh ran" >&2; exit 1\n' > "${ROOT}/old/bin/swarm.sh"
  printf '#!/bin/sh\necho "the old gh-shim ran" >&2; exit 1\n' > "${ROOT}/old/bin/gh-shim/gh"
  chmod +x "${ROOT}/old/bin/swarm.sh" "${ROOT}/old/bin/gh-shim/gh"
  FX_ENV[0]="PATH=${ROOT}/bin:${ROOT}/old/bin:${ROOT}/old/bin/gh-shim:${PATH}"
  FX_ENV+=(SWARM_UPGRADE_START_WAIT=5)
}

# --- release_upgrade: the plugin update

# ru_no_list — for a fixture that stops before herdr's list: the call it must make is the merge, not the
# release read, which a tree with no scripts/build.sh (tests/diff_run_test.sh's copies) never makes.
ru_no_list() { FX_CALLS=("gh pr merge 7 --repo $(diff_gate_own)"); }

# installed_plugins.json records no install: the unnamed warning, and no claude call.
fx_release_upgrade_no_install() {
  ru_project; ru_no_list; rm "${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json"
}
# It records two user installs: the warning names both, and no claude call.
fx_release_upgrade_two_installs() {
  ru_project; ru_no_list
  echo '{"version":2,"plugins":{"swarm-dev@swarm-dev":[{"scope":"user"}],"swarm-dev@swarm-dev-pre":[{"scope":"user"}]}}' \
    > "${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json"
}
# claude's marketplace update fails: no plugin update, and no agent is moved.
fx_release_upgrade_market_fails() { ru_project; ru_no_list; : > "${ROOT}/claude.fail.marketplace"; }
# The plugin update leaves no new copy: no agent is moved.
fx_release_upgrade_no_copy() { ru_project; ru_no_list; rm "${RU_NEW}"; }

# --- release_upgrade's move, the projects with agents, and the new copy's PATH

# No --upgrade, and stdin is no terminal: `upgrade not run:` with each project's command, shell-quoted,
# and the restart line naming the others. herdr lists an agent whose resume wrapper sets SWARM_PROJECT
# in single quotes with an escaped quote; one in double quotes with a backslash, in a path with a space;
# one whose session id has a dot, so its wrapper (naming ${ROOT}/dotted) is not read and its cwd, the
# project, counts; one by cwd in a project's subdir; one by cwd in no project; and a duplicate of the
# first.
fx_release_upgrade_not_run() {
  ru_project; ru_copy
  ru_dir "${ROOT}/it's" "${ROOT}/a\\b c" "${ROOT}/dotted" "${ROOT}/sub"
  mkdir -p "${ROOT}/sub/deep/er" "${ROOT}/none"
  ru_resume s1 "'${ROOT}/it\\'s'"; ru_resume s2 "\"${ROOT}/a\\\\b c\""
  ru_resume s.3 "'${ROOT}/dotted'"; ru_resume s6 "'${ROOT}/it\\'s'"
  ru_agents ":s1" ":s2" "${P}:s.3" "${ROOT}/sub/deep/er:s4" "${ROOT}/none:s5" ":s6"
}
# A wrapper whose value holds an \x escape cut short, between two good agents: the read stops there,
# so the first agent's project counts and the last agent's does not.
fx_release_upgrade_cut_short() {
  ru_project; ru_copy; ru_dir "${ROOT}/one" "${ROOT}/two" "${ROOT}/three"
  ru_resume s1 "'${ROOT}/one'"; ru_resume s2 "'${ROOT}/two\\x4'"; ru_resume s3 "'${ROOT}/three'"
  ru_agents ":s1" ":s2" ":s3"
}
# herdr's list fails: the warning, and this project alone.
fx_release_upgrade_list_fails() { ru_project; ru_copy; : > "${ROOT}/agents.json.fail"; }
# --upgrade over four projects, by cwd: this one, whose upgrade ends 0; one whose upgrade exits 3; one
# whose upgrade sleeps past SWARM_UPGRADE_START_WAIT (the 142 line); and one where another upgrade
# already runs. The copy's log shows each SWARM_PROJECT and the PATH it was given.
fx_release_upgrade_moves() {
  ru_project; ru_copy; ru_upgrade
  ru_dir "${ROOT}/p fail" "${ROOT}/p-slow" "${ROOT}/p-busy"
  echo fail > "${ROOT}/p fail/upgrade.do"; echo slow > "${ROOT}/p-slow/upgrade.do"; echo busy > "${ROOT}/p-busy/upgrade.do"
  ru_agents "${P}:s1" "${ROOT}/p fail:s2" "${ROOT}/p-slow:s3" "${ROOT}/p-busy:s4"
}

# --- The entry alone: _release-upgrade.

# The body: _release-upgrade on the tree's binary, with the SWARMDEV_ frame set here and never through
# swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl, curl and tr
# for it. Its gh, claude and herdr stubs, of sh's printf and case alone, go first on the command's own
# PATH, past diff_run.sh's shims: a tree with no cmd/swarm/release_upgrade.go runs true, so the calls
# would be the only difference. gh confirms v1.3.0 of the own repo on the merge commit, with the files
# the tree's own scripts/build.sh --list names, or with RU_LATER set puts its tag on a later commit;
# claude prints its arguments; herdr lists no agent, so the move is this project's alone; the new
# copy's upgrade prints one line. First --upgrade on the direct path: the two claude calls, the upgrade
# and the restart line. Then, with the tag on the later commit, the same through a merge queue (<exact>
# the merge commit): the other warning alone, and no claude call. The command checks each answer
# itself, prints nothing and writes no file, so the trees match; a wrong answer exits 1, which differs.
fx_release_upgrade_body() {
  local p own m=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa l=2222222222222222222222222222222222222222 a rel=""
  diff_empty_project
  FX_GH=""; FX_CALLS=(); FX_ENV=()
  if [[ ! -f "${TREE}/cmd/swarm/release_upgrade.go" ]]; then FX_CMD=(true); return 0; fi
  own="$(diff_gate_own)"
  for a in ${RC_FILES}; do rel+="${rel:+,}{\"name\":\"${a}\",\"state\":\"uploaded\"}"; done
  mkdir -p "${ROOT}/ru-bin" "${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin"
  { printf '#!/bin/sh\nOWN=%q M=%q L=%q REL=%q\n' "${own}" "{\"object\":{\"sha\":\"${m}\"}}" "{\"object\":{\"sha\":\"${l}\"}}" "{\"draft\":false,\"assets\":[${rel}]}"
    cat <<'GH'
case "$*" in
  "api repos/${OWN}/git/ref/tags/v1.3.0") if [ -n "${RU_LATER:-}" ]; then printf '%s\n' "${L}"; else printf '%s\n' "${M}"; fi ;;
  "api repos/${OWN}/git/ref/heads/prerelease") printf '%s\n' "${M}" ;;
  "api repos/${OWN}/releases/tags/v1.3.0") printf '%s\n' "${REL}" ;;
  *) exit 1 ;;
esac
GH
  } > "${ROOT}/ru-bin/gh"
  # shellcheck disable=SC2016 # expanded when the stub runs
  printf '#!/bin/sh\nprintf "claude %%s\\n" "$*"\n' > "${ROOT}/ru-bin/claude"
  printf '#!/bin/sh\nprintf "%%s\\n" %q\n' '{"result":{"agents":[]}}' > "${ROOT}/ru-bin/herdr"
  chmod +x "${ROOT}/ru-bin/gh" "${ROOT}/ru-bin/claude" "${ROOT}/ru-bin/herdr"
  # shellcheck disable=SC2016 # expanded when the copy runs
  echo 'echo "upgrade ${SWARM_PROJECT} $*"' > "${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" own="$3" m="$4" p="$5" resume="$6"; PATH="$2:${PATH}"
    ru() { "${x}" _release-upgrade "${own}" "${m}" 1.3.0 0 main 1 1 "$1" 0 "" 0 swarm-dev@swarm-dev swarm-dev 1 "${resume}" /old/bin "" "" 2> /dev/null; }
    nl=$'\''\n'\''
    out="$(ru "")" || exit 1
    [[ "${out}" == "claude plugin marketplace update swarm-dev${nl}claude plugin update swarm-dev@swarm-dev${nl}upgrade ${p} upgrade${nl}Restart the lead session in ${p} (/exit, then claude --continue): Claude Code loads 1.3.0'\''s hooks only at startup" ]] || exit 1
    out="$(RU_LATER=1 ru "${m}")" || exit 1
    [[ "${out}" == "warning: v1.3.0'\''s tag is on 2222222, not on aaaaaaa, the release'\''s own merge commit through the merge queue, "* && "${out}" != *"${nl}"* ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/ru-bin" "${own}" "${m}" "${p}" "${ROOT}/resume")
}
