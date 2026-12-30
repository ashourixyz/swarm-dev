# shellcheck shell=bash
# diff_fixtures_merge_rule.sh — tests/speed_run.sh's fixtures for the merge-rule check: whether Claude
# Code's settings let an agent run swarm.sh merge, which internal/allowrule decides for init and for the
# binary's _merge-rule entry (merge_rule_stop). The user's settings are ${ROOT}/claude-config/settings.json (the
# CLAUDE_CONFIG_DIR speed_run.sh sets). Each runs on diff_fixtures_cmds.sh's empty project and makes no
# gh or herdr call, so FX_CALLS names none. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# MERGE_RULE_TOKEN stands for a token a settings file holds under env, which no run may print.
MERGE_RULE_TOKEN=ghp_mergeRuleFixtureToken0123456789

# merge_rule_settings <file> <allow items> — a settings file holding MERGE_RULE_TOKEN under env and
# permissions.allow as given, a JSON list's items.
merge_rule_settings() {
  mkdir -p "$(dirname "$1")"
  printf '{"env": {"GITHUB_TOKEN": "%s"}, "permissions": {"allow": [%s]}}\n' "${MERGE_RULE_TOKEN}" "$2" > "$1"
}

# merge_rule_bin — the tree's binary, as its swarm.sh finds it under speed_run.sh, which passes make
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
