# shellcheck shell=bash
# diff_fixtures_guard.sh — tests/diff_run.sh's fixtures for hooks/merge-guard.sh, one per kind of verdict:
# the raw merges it refuses (through bash -c, an unquoted heredoc fed to sh, swarm.sh merge joined to
# another command, from a worktree), a mention it passes, the cd before ; with its rewrite line, an
# agent's git stash in the main checkout, pkill, gh pr checks loops, bare make test and merge of another
# story's branch (inside a project and from a repo outside every project), the lead's stop signal, and a
# raw merge outside a project, which passes. Then the inputs it fails closed on when the call says merge
# (bad JSON, a list as tool_input, 1000 nested $( ), beside 20, which parses), the hook with no python3
# on PATH, with SWARMDEV_BIN naming no file, and with a fresh copy of the binary, the first run after an
# update. Each is built on diff_fixtures_hooks.sh's hook_project and hook_run and makes no gh or herdr
# call, so FX_CALLS names none. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# guard_built — the tree's binary, as merge_rule_bin finds it (tests/diff_fixtures_merge_rule.sh): built
# from a git tree into <tree>/swarm, where the hook looks, so each tree runs its own binary; in a tree with
# no .git, the SWARMDEV_BIN diff_run.sh passes on. The hook itself never builds.
guard_built() { merge_rule_bin > /dev/null; }

# guard_git <args>... — git with no global or system config (so no commit signs with the caller's key) and
# a fixed author, for the build's commits.
guard_git() { GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -c user.name=t -c user.email=t@t -c init.defaultBranch=main "$@"; }

# guard_bash <cwd> <command> — a PreToolUse hook's JSON for a Bash call of <command> from <cwd>.
guard_bash() {
  python3 -I -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": "Bash",
    "session_id": "sess-1", "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "$1" "$2"
}

# guard_run <command> [cwd] — the hook on a Bash call of <command> from <cwd> (default the project), in
# hook_project's project with the binary built.
guard_run() { hook_project; guard_built; hook_run merge-guard.sh "$(guard_bash "${2:-${ROOT}/proj}" "$1")"; }

# guard_agent — the call is agent x's, a builder (code) by its agents.tsv line, so its event line says
# slug=x role=code.
guard_agent() {
  printf '2026-11-19T12:00:00Z\tcode\tx\n' > "${ROOT}/proj/.swarm/agents.tsv"
  FX_ENV+=(SWARM_AGENT=x)
}

# guard_story_wt <repo> — <repo> with one commit and its worktree ${ROOT}/wt on story/x.
guard_story_wt() {
  guard_git -C "$1" commit -q --allow-empty -m init
  guard_git -C "$1" worktree add -q -b story/x "${ROOT}/wt"
}

# Raw merges, each refused with its form and event line.
fx_guard_bash_c() { guard_run 'bash -c "gh pr merge 1"'; }
fx_guard_heredoc_sh() { guard_run "$(printf '%s\n' 'sh <<EOF' 'gh pr merge 1' EOF)"; }
fx_guard_merge_joined() { guard_run 'swarm.sh merge https://github.com/o/r/pull/7 && echo x'; }
# A mention passes.
fx_guard_echo() { guard_run 'echo "gh pr merge 1"'; }
# A cd before ; is refused, its message ending with the command rewritten. The command puts that message on
# stdout and passes the refusal's exit 2 on as 0, any other as 1: nopy_test.sh wants FX_EXPECT on stdout, with a 0.
fx_guard_cd_semicolon() {
  guard_run 'cd sub; ls'
  # shellcheck disable=SC2016 # the command's sh expands rc
  FX_CMD[2]+=' 2>&1; rc=$?; echo "exit ${rc}"; [ "${rc}" -eq 2 ]'
  # shellcheck disable=SC2016 # the backticks are the message's own
  FX_EXPECT='merge-guard: blocked (cd before ;). If the cd fails, the rest runs where you were: use `cd <dir> || exit 1 &&`.'
}
# An agent's git stash in the main checkout, its line with slug= and role=.
fx_guard_agent_stash() { guard_run 'git stash'; guard_agent; }
# An agent's pkill, which the binary's _kill-check refuses.
fx_guard_agent_pkill() { guard_run 'pkill x'; guard_agent; }
# The lead's stop signal, which _kill-check refuses in every session.
fx_guard_lead_stop() { guard_run 'kill -STOP 1234'; }
# An agent's gh pr checks loops, the second behind timeout.
fx_guard_agent_checks_watch() { guard_run 'gh pr checks --watch'; guard_agent; }
fx_guard_agent_checks_timeout() { guard_run 'timeout 1200 gh pr checks 1 --watch'; guard_agent; }
# An agent's bare make test where scripts/select-tests.sh exists.
fx_guard_agent_make_test() {
  guard_run 'make test'; guard_agent
  mkdir -p "${ROOT}/proj/scripts"; : > "${ROOT}/proj/scripts/select-tests.sh"
}
# An agent's git merge of story/p from its story/x worktree, whose .swarm/stack/x names no branch: the
# binary's _stack-allow check refuses it.
fx_guard_story_merge() {
  guard_run 'git merge origin/story/p' "${ROOT}/wt"; guard_agent
  guard_story_wt "${ROOT}/proj"
  mkdir -p "${ROOT}/proj/.swarm/stack"; : > "${ROOT}/proj/.swarm/stack/x"
  FX_CWD="${ROOT}/wt"
}
# The same from a story/x worktree of a repo outside every swarm project, through the board SWARM_PROJECT
# names: refused, and logged to that project.
fx_guard_story_merge_outside() {
  guard_run 'git merge origin/story/p' "${ROOT}/wt"; guard_agent
  mkdir -p "${ROOT}/sep"; guard_git -C "${ROOT}/sep" init -q; guard_story_wt "${ROOT}/sep"
  mkdir -p "${ROOT}/proj/.swarm/stack"; : > "${ROOT}/proj/.swarm/stack/x"
  FX_CWD="${ROOT}/wt"; FX_ENV+=("SWARM_PROJECT=${ROOT}/proj")
}
# A raw merge from a worktree of the project, logged to its main checkout.
fx_guard_worktree_merge() {
  guard_run 'gh pr merge 7' "${ROOT}/wt"; guard_story_wt "${ROOT}/proj"; FX_CWD="${ROOT}/wt"
}
# A raw merge outside every swarm project passes.
fx_guard_outside() { guard_run 'gh pr merge 7' "${ROOT}/out"; mkdir -p "${ROOT}/out"; FX_CWD="${ROOT}/out"; }

# The fail-closed inputs, each saying merge: refused with the check's failure named on stderr, and no
# event line.
# guard_input <text> — the hook fed <text>, as it is, from the project.
guard_input() { hook_project; guard_built; hook_run merge-guard.sh "$1"; }
fx_guard_bad_json() { guard_input '{"tool_name": "Bash", "tool_input": {"command": "gh pr merge 1"}'; }   # vacuous-test: ok, the bad JSON is the fixture
fx_guard_list_input() { guard_input '{"tool_name": "Bash", "tool_input": ["gh pr merge 1"]}'; }
# guard_nested <n> — gh pr merge 1 inside <n> nested $( ).
guard_nested() {
  local open="" close="" i
  # shellcheck disable=SC2016 # the $( is the command's text
  for ((i = 0; i < $1; i++)); do open+='$('; close+=')'; done
  guard_run "echo ${open}gh pr merge 1${close}"
}
fx_guard_nested_1000() { guard_nested 1000; }   # RecursionError
fx_guard_nested_20() { guard_nested 20; }       # parsed, and refused as a merge

# guard_nopy — the command's PATH has no python3: it holds what a hook that runs python3 runs before it
# looks for one (sh, bash, cat, sed, tr, dirname), the git the guard's binary runs, and the perl diff_run.sh
# starts the command with.
guard_nopy() {
  local p
  mkdir -p "${ROOT}/nopy"
  for p in perl sh bash cat sed tr dirname git; do ln -s "$(command -v "${p}")" "${ROOT}/nopy/${p}"; done
  FX_ENV+=("PATH=${ROOT}/nopy")
}
# guard_dirty — the project's main checkout with a committed file f changed, which git reset --hard drops.
guard_dirty() {
  echo f > "${ROOT}/proj/f"; guard_git -C "${ROOT}/proj" add f; guard_git -C "${ROOT}/proj" commit -q -m init
  echo changed >> "${ROOT}/proj/f"
}
# With no python3 on PATH the binary's guard judges the call in full: git reset --hard in the project and an
# agent's pkill there are refused with their forms and event lines, and ls passes. A tree whose hook runs
# python3 refuses the first two by word instead, in one line, with no event line.
fx_guard_nopy_reset() { guard_run 'git reset --hard'; guard_dirty; guard_nopy; }
fx_guard_nopy_pkill() { guard_run 'pkill x'; guard_agent; guard_nopy; }
fx_guard_nopy_ls() { guard_run ls; guard_nopy; }

# With SWARMDEV_BIN naming no file the guard cannot run, and the hook refuses by word: git reset --hard in the
# project, an agent's pkill there and a raw merge, each in one line that names binary_find's cause and the
# fix, with no event line; ls passes. A tree whose hook runs python3 judges each as with a binary, but
# passes the pkill, a rule that binary decides.
guard_nobin() { FX_ENV+=("SWARMDEV_BIN=${ROOT}/no-binary"); }
fx_guard_nobin_reset() { guard_run 'git reset --hard'; guard_dirty; guard_nobin; }
fx_guard_nobin_pkill() { guard_run 'pkill x'; guard_agent; guard_nobin; }
fx_guard_nobin_ls() { guard_run ls; guard_nobin; }
fx_guard_nobin_merge() { guard_run 'gh pr merge 7'; guard_nobin; }

# The first run after an update: the tree's binary copied to a new path and named by SWARMDEV_BIN, on the
# lead's stop signal, which that binary refuses. A tree with no binary (v0.31.2) copies none, so the hook
# finds none there.
fx_guard_fresh_bin() {
  local b
  guard_run 'kill -STOP 1234'
  b="$(merge_rule_bin)"; mkdir -p "${ROOT}/fresh"; [[ -z "${b}" ]] || cp "${b}" "${ROOT}/fresh/swarm"
  FX_ENV+=("SWARMDEV_BIN=${ROOT}/fresh/swarm")
}
