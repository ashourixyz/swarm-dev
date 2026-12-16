# shellcheck shell=bash
# diff_fixtures_retro_cmd.sh — tests/diff_run.sh's fixtures for swarm.sh retro's own rules, in
# internal/retro (retro_report in bin/lib/reports.sh on an older tree), which the list fixtures skip as
# they pass --since and --memory: the default tag, the stops, the writer line and the default memory
# folder, then fx_retro_body, the whole command with nothing masked. Each builds on
# diff_fixtures_retro_lists.sh's rl_project or retro_scene, and none makes a gh or herdr call, so
# FX_CALLS names none. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The commit only a side branch holds, after the merge, for its own tag.
RC_SIDE_DATE="2026-11-23T12:00:00Z"
# fx_retro_local_day's tag commit: 2026-11-18 in its committer's +13:00, and 2026-11-17 in UTC.
RC_LOCAL_DATE="2026-11-18T01:00:00+13:00"
# The locale the memory folder's name is made in: bash turns each character outside A-Za-z0-9 into one
# -, and under C a two-byte letter is two characters. C.UTF-8 is on macOS and on Linux both.
RC_LOCALE=C.UTF-8
# The plugin copy's version, written by the fixture, so a release that bumps the tree's own version
# leaves the writer line as it was.
RC_COPY_VERSION=9.8.7

# The default tag: no --since. main holds v0.1.0 and v0.10.0 at the first commit (2026-11-19), and
# v0.9.0 and v1.0.0-rc1 at the merge (2026-11-22); v0.11.0 is on a side branch only. So the newest
# v<x.y.z> tag on origin/HEAD's branch, compared by number, is v0.10.0: compared as text it would be
# v0.9.0, the pre-release is no v<x.y.z>, and v0.11.0 is not on the branch.
fx_retro_default_tag() {
  retro_scene
  local P="${ROOT}/proj"
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.10.0 v0.1.0
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.9.0 main
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v1.0.0-rc1 main
  rl_git "${RC_SIDE_DATE}" -C "${P}" switch -q -c side
  rl_git "${RC_SIDE_DATE}" -C "${P}" commit -q --allow-empty -m side
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.11.0
  rl_git "${RL_TAG_DATE}" -C "${P}" switch -q main
  rl_run
  FX_EXPECT="## recurring"
}

# The window's first day is the tag commit's local day: v0.1.0's commit is dated RC_LOCAL_DATE, and
# retro runs with TZ=UTC, where it is 2026-11-17. findings.tsv holds an out-of-scope decline logged on
# 2026-11-17. A tree that reads the committer's day starts the window on 2026-11-18 and leaves the
# decline out. One that reads the local day starts it on 2026-11-17 and lists the decline.
fx_retro_local_day() {
  diff_empty_project
  local P="${ROOT}/proj"
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  rl_git "${RC_LOCAL_DATE}" -C "${P}" commit -q --allow-empty -m one
  rl_git "${RC_LOCAL_DATE}" -C "${P}" tag v0.1.0
  rl_origin
  printf '2026-11-17\tdocs\to/r#1\tlogged on the local day of the tag\tdeclined\tcodex\tout-of-scope\n' > "${P}/.swarm/findings.tsv"
  mkdir -p "${ROOT}/memory"
  rl_run
  FX_EXPECT="## recurring"
}

# Each stop, one retro call after another, each with its stderr on stdout and then its exit: origin/HEAD
# unset with no --since; origin/HEAD naming a branch whose only tag is a pre-release; --since naming a
# tag the repo does not have; --since with a name that is not a ref's; --memory with no value; and a
# flag retro does not take. Each exits 1 with its die. The second project, notag, is its own.
fx_retro_dies() {
  diff_empty_project
  local P="${ROOT}/proj" N="${ROOT}/notag"
  rl_git "${RL_TAG_DATE}" -C "${P}" symbolic-ref HEAD refs/heads/main
  rl_git "${RL_TAG_DATE}" -C "${P}" commit -q --allow-empty -m one
  rl_git "${RL_TAG_DATE}" -C "${P}" tag v0.1.0
  mkdir -p "${N}/.claude/swarm" "${N}/.swarm"
  : > "${N}/.claude/swarm/config"
  git -C "${N}" init -q
  rl_git "${RL_TAG_DATE}" -C "${N}" symbolic-ref HEAD refs/heads/main
  rl_git "${RL_TAG_DATE}" -C "${N}" commit -q --allow-empty -m one
  rl_git "${RL_TAG_DATE}" -C "${N}" tag v1.0.0-rc1
  git -C "${N}" update-ref refs/remotes/origin/main refs/heads/main
  git -C "${N}" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
  # shellcheck disable=SC2016 # the inner bash expands its own variables
  FX_CMD=(bash -c 'T="$1" P="$2" N="$3"
    r() { local p="$1"; shift; echo "== retro $* (in ${p##*/})"; SWARM_PROJECT="${p}" bash "${T}" retro "$@" 2>&1; echo "exit $?"; }
    r "${P}"; r "${N}"; r "${P}" --since v9.9.9; r "${P}" --since "v1;x"; r "${P}" --memory; r "${P}" --until v0.1.0' \
    _ "${TREE}/bin/swarm.sh" "${P}" "${N}")
}

# rc_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path builds
# from the tree. A plugin copy holds no binary, so the fixture hands it this one.
# A tree with no bin/lib/binary.sh (v0.31.2, the stage run's) has no binary: it prints nothing.
rc_bin() {
  local drop=()
  [[ -f "${TREE}/bin/lib/binary.sh" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}"
}

# rc_copy <dir> [<plugin.json text>] — a plugin copy of the tree at <dir>, as the plugin cache holds one:
# its bin/, with no .git, and a .claude-plugin/plugin.json holding <plugin.json text>, or none when no
# text is given.
rc_copy() {
  mkdir -p "$1/.claude-plugin"
  cp -R "${TREE}/bin" "$1/"
  # bin/lib/agents.sh reads the agents' environment lists from beside bin/; an older tree keeps them in agents.sh.
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || { mkdir -p "$1/internal/agentenv"; cp "${TREE}/internal/agentenv/lists.txt" "$1/internal/agentenv/"; }
  [[ $# -lt 2 ]] || printf '%s\n' "$2" > "$1/.claude-plugin/plugin.json"
}

# The writer line, from three plugin copies, none a git checkout: one whose plugin.json names version
# RC_COPY_VERSION, one whose plugin.json holds no version, and one with no plugin.json to open. Each
# prints its whole report, its stderr on stdout, then its exit. With no file to open, an older tree's
# bash prints its own message, which names the line of reports.sh that reads the file, so a sed masks
# that number as <n>: a change above that line would otherwise show as a difference. The Go prints none.
fx_retro_writer() {
  rl_project
  rc_copy "${ROOT}/plugin" "{\"name\": \"swarm-dev\", \"version\": \"${RC_COPY_VERSION}\"}"
  rc_copy "${ROOT}/plugin-noversion" '{"name": "swarm-dev"}'
  rc_copy "${ROOT}/plugin-nofile"
  mkdir -p "${ROOT}/memory"
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${RL_NOW}" "SWARMDEV_BIN=$(rc_bin)")
  # shellcheck disable=SC2016 # the inner bash expands $1 to $4
  FX_CMD=(bash -c 'for p in "$1" "$2" "$3"; do bash "${p}/bin/swarm.sh" retro --memory "$4" 2>&1; echo "exit $?"; done \
    | sed "s/\(reports\.sh: line \)[0-9][0-9]*:/\1<n>:/"' \
    _ "${ROOT}/plugin" "${ROOT}/plugin-noversion" "${ROOT}/plugin-nofile" "${ROOT}/memory")
}

# The default memory folder, with no --memory and SWARM_PROJECT naming a worktree of the project: retro
# names it from the main checkout's path, here one with a space and a non-ASCII letter, so the notes
# retro_scene wrote are listed. The folder's name is written out by hand from that path: the root's
# path with each character outside A-Za-z0-9 turned into -, then "-main-checkout--" for
# "/main checkout é". The worktree has a plain path, and a folder named from it holds nothing.
fx_retro_memory_worktree() {
  retro_scene
  local P="${ROOT}/main checkout é" W="${ROOT}/wt" real projects
  mv "${ROOT}/proj" "${P}"
  rl_git "${RL_MERGE_DATE}" -C "${P}" worktree add -q -b wt "${W}"
  mkdir -p "${W}/.claude/swarm" "${W}/.swarm"
  : > "${W}/.claude/swarm/config"
  real="$(cd "${ROOT}" && pwd -P)"
  projects="${ROOT}/claude-config/projects"
  mkdir -p "${projects}/${real//[^A-Za-z0-9]/-}-main-checkout--"
  mv "${ROOT}/memory" "${projects}/${real//[^A-Za-z0-9]/-}-main-checkout--/memory"
  FX_CWD="${ROOT}"
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${RL_NOW}" "LC_ALL=${RC_LOCALE}" "SWARM_PROJECT=${W}")
  # shellcheck disable=SC2016 # the inner bash expands $1
  FX_CMD=(bash -c 'set -o pipefail; bash "$1" retro | sed "2s/^\(written by swarm.sh at \).*/\1<writer>/"' \
    _ "${TREE}/bin/swarm.sh")
  FX_EXPECT="## recurring"
}

# rc_frame <swarm.sh> <command> [<args>...] — the environment <swarm.sh> hands binary_run for that
# command, run in FX_CWD with the environment diff_run.sh gives a command (TMPDIR and CLAUDE_CONFIG_DIR
# under ROOT) and FX_ENV: a stand-in binary hands every other entry (load_settings' _settings-load) to
# rc_bin's, and for <command> appends each SWARMDEV_ and SWARM_ name of its environment but
# SWARMDEV_BIN to FX_ENV, so a run of the binary alone gets the same frame. It leaves no file behind.
rc_frame() {
  local stub="${ROOT}/rc-frame-bin" file="${ROOT}/rc-frame.env" kv
  # shellcheck disable=SC2016 # the stand-in expands its own variables
  printf '%s\n' '#!/usr/bin/env bash' '[[ "$1" == "${RC_FRAME_CMD}" ]] || exec "${RC_FRAME_REAL}" "$@"' \
    'for n in $(compgen -e); do' \
    '  case "${n}" in SWARMDEV_BIN|RC_FRAME_*) ;; SWARMDEV_*|SWARM_*) printf "%s=%s\0" "${n}" "${!n}" ;; esac' \
    'done > "${RC_FRAME_FILE}"' > "${stub}"
  chmod +x "${stub}"
  mkdir -p "${ROOT}/tmp"
  (cd "${FX_CWD}" && env -i PATH="${PATH}" HOME="${HOME}" TMPDIR="${ROOT}/tmp" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    ${FX_ENV[@]+"${FX_ENV[@]}"} SWARMDEV_BIN="${stub}" RC_FRAME_CMD="$2" RC_FRAME_REAL="$(rc_bin)" RC_FRAME_FILE="${file}" \
    bash "$@" > /dev/null)
  while IFS= read -r -d '' kv; do FX_ENV+=("${kv}"); done < "${file}"
  rm -f "${stub}" "${file}"
}

# fx_retro_body — swarm.sh retro --since v0.1.0 --memory <dir> over retro_scene, with nothing masked:
# a plugin copy whose plugin.json names RC_COPY_VERSION runs it, so both trees print the same writer
# line. A tree with bin/ported/retro runs its binary directly as retro, with the frame the copy's
# swarm.sh hands binary_run (rc_frame) and the copy's gh shim first on PATH, as swarm.sh puts it; it is
# never run through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk,
# sed and perl for it. An older tree runs the copy's swarm.sh retro, the bash. So stdout, stderr, the
# exit, the files and the calls are all compared. It makes no gh or herdr call.
fx_retro_body() {
  retro_scene
  rc_copy "${ROOT}/plugin" "{\"name\": \"swarm-dev\", \"version\": \"${RC_COPY_VERSION}\"}"
  local args=(retro --since v0.1.0 --memory "${ROOT}/memory")
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${RL_NOW}" "SWARMDEV_BIN=$(rc_bin)")
  FX_CALLS=()
  FX_EXPECT="retro since v0.1.0: from ${RL_TAG_DATE%%T*}, the day of its commit"
  if [[ -f "${TREE}/bin/ported/retro" ]]; then
    rc_frame "${ROOT}/plugin/bin/swarm.sh" "${args[@]}"
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c 'PATH="$1${PATH:+:${PATH}}" exec "${@:2}"' _ "${ROOT}/plugin/bin/gh-shim" "$(rc_bin)" "${args[@]}")
  else
    FX_CMD=(bash "${ROOT}/plugin/bin/swarm.sh" "${args[@]}")
  fi
}
