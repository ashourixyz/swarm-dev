# shellcheck shell=bash
# diff_fixtures_guard.sh — tests/speed_run.sh's fixtures for hooks/merge-guard.sh, one per kind of verdict:
# the raw merges it refuses (through bash -c, an unquoted heredoc fed to sh, swarm.sh merge joined to
# another command, from a worktree), a mention it passes, the cd before ; with its rewrite line, an
# agent's git stash in the main checkout, pkill, gh pr checks loops, bare make test and merge of another
# story's branch (inside a project and from a repo outside every project), the lead's stop signal, and a
# raw merge outside a project, which passes. Then the inputs it fails closed on when the call says merge
# (bad JSON, a list as tool_input, 1000 nested $( ), beside 20, which parses), the hook with no python3
# on PATH, with SWARMDEV_BIN naming no file, and with a fresh copy of the binary, the first run after an
# update. Each is built on diff_fixtures_hooks.sh's hook_project and hook_run and makes no gh or herdr
# call, so FX_CALLS names none. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# guard_built — the tree's binary, as merge_rule_bin finds it (tests/diff_fixtures_merge_rule.sh): built
# from a git tree into <tree>/swarm, where the hook looks, so each tree runs its own binary; in a tree with
# no .git, the SWARMDEV_BIN speed_run.sh passes on. The hook itself never builds.
guard_built() { merge_rule_bin > /dev/null; }
