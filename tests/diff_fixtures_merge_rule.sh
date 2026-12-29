# shellcheck shell=bash
# diff_fixtures_merge_rule.sh — tests/diff_run.sh's fixtures for the merge-rule check: whether Claude
# Code's settings let an agent run swarm.sh merge, which internal/allowrule decides for init and for the
# binary's _merge-rule entry (merge_rule_stop). The user's settings are ${ROOT}/claude-config/settings.json (the
# CLAUDE_CONFIG_DIR diff_run.sh sets). Each runs on diff_fixtures_cmds.sh's empty project and makes no
# gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# MERGE_RULE_TOKEN stands for a token a settings file holds under env, which no run may print.
MERGE_RULE_TOKEN=ghp_mergeRuleFixtureToken0123456789

# merge_rule_settings <file> <allow items> — a settings file holding MERGE_RULE_TOKEN under env and
# permissions.allow as given, a JSON list's items.
merge_rule_settings() {
  mkdir -p "$(dirname "$1")"
  printf '{"env": {"GITHUB_TOKEN": "%s"}, "permissions": {"allow": [%s]}}\n' "${MERGE_RULE_TOKEN}" "$2" > "$1"
}

# merge_rule_init <allow items> — the empty project under merge = agent, with .swarm/auto-mode-done,
# so init's only Claude Code step is the merge rule's; the user's settings allow as given; and the
# command the tree's swarm.sh init.
merge_rule_init() {
  diff_empty_project
  echo "merge = agent" > "${ROOT}/proj/.claude/swarm/config"
  : > "${ROOT}/proj/.swarm/auto-mode-done"
  merge_rule_settings "${ROOT}/claude-config/settings.json" "$1"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" init)
}

# init with no rule: it names the rule, the user's file and the three files it read.
fx_merge_rule_init_none() { merge_rule_init '"Bash(git status)", "Bash(swarm.sh merge --head *)"'; }
# init with the rule: no merge-rule step.
fx_merge_rule_init_rule() { merge_rule_init '"Bash(git status)", "Bash(swarm.sh merge *)"'; }
# init with rules scoped to the project's ssh origin, acme/widgets: no merge-rule step.
fx_merge_rule_init_origin() {
  merge_rule_init '"Bash(swarm.sh merge --* https://github.com/acme/widgets/pull/*)", "Bash(swarm.sh merge https://github.com/acme/widgets/pull/*)"'
  git -C "${ROOT}/proj" remote add origin git@github.com:acme/widgets.git
}

# merge_rule_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path
# builds from the tree. A tree with no binary.sh (v0.31.2, the stage run's) has no binary: it
# prints nothing. Run in the fixture's build, which keeps the real programs.
merge_rule_bin() {
  local drop=()
  [[ -f "$(tree_binary_sh "${TREE}")" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# The body: _merge-rule stop under merge = agent with no rule, run as the tree's binary with the frame
# set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check),
# so tests/nopy_list.txt can bar awk for the body. The config dir is in the project, so the line names
# it by its path there and holds no fixture root. A tree with no _merge-rule entry says the binary has
# no such command and exits 2: scripts/allow/stage-2/merge-rule-go.md names that difference.
fx_merge_rule_body() {
  local p bin
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  merge_rule_settings "${p}/cc/settings.json" '"Bash(git status)"'
  bin="$(merge_rule_bin)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_CFG_merge=agent" "SWARMDEV_SRC_merge=config")
  FX_CMD=("${bin}" _merge-rule stop "${p}/cc")
  FX_EXPECT='no conductor started: merge = agent and no allow rule for swarm.sh merge in cc/settings.json, .claude/settings.json, .claude/settings.local.json; add "Bash(swarm.sh merge *)" to permissions.allow in one of them (swarm.sh init checks it)'
}
