---
kind: code
status: ready
fix: true
touches: [tests/diff_run.sh:fixture build env, tests/diff_run_test.sh:build env case]
estimate_lines: 60
---

# A diff-run fixture's build runs in the command's scrubbed environment

From the v0.45.0 retro (memory note swarm-dev-diff-run-local-gotchas; PR 1921). tests/diff_run.sh runs a fixture's build (`fx_<name>`) in the caller's environment and only the command under `env -i`. A build that captures state for the command then reads the real ~/.claude/projects or SWARM_GH_CACHE. Two codex rounds missed it.

Change: the build runs with the command's CLAUDE_CONFIG_DIR and HOME and with every SWARM_* of the caller unset.

**Done when:**
- (1) A tests/diff_run_test.sh case: a fixture whose build writes $CLAUDE_CONFIG_DIR and $SWARM_GH_CACHE to a file gets `<root>/claude-config` and an empty value, on both trees.
- (2) Breaking the scrub turns the case red; the PR quotes the FAIL line.
- (3) The diff-run job passes, and scripts/select-tests.sh --run passes.
