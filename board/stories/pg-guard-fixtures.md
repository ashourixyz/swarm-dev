---
kind: code
status: blocked
epic: port-guard
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_guard.sh, tests/diff_fixtures_hooks.sh:fx_hook_guard_merge and fx_hook_guard_ls]
estimate_lines: 210
easy: false
---

# Tests-only: differential fixtures for each kind of guard verdict, its fail-closed inputs, and the hook with no python3, no binary or a fresh one

Needs no story. Tests only, passing on the Python guard (P2 step 1). New tests/diff_fixtures_guard.sh, built on diff_fixtures_hooks.sh's hook_project, hook_run and hook_bash (P3). Its guard_built step runs merge_rule_bin (tests/diff_fixtures_merge_rule.sh), which drops make test's SWARMDEV_BIN for a git tree, so each tree builds and runs its own binary and the diff-run job never compares one binary with itself (critic); a hook never builds. Fixtures: a raw merge through `bash -c`; one in an unquoted heredoc fed to sh; `swarm.sh merge <url> && echo x`; an echo that mentions a merge (passes); `cd sub; ls` (the rewrite line); an agent's `git stash` in the main checkout (slug= and role= on the line); an agent's `pkill x`; an agent's `gh pr checks --watch`; an agent's bare `make test` where scripts/select-tests.sh exists; a raw merge from a worktree (logged to the main checkout); one outside a project (passes). The fail-closed inputs, each saying merge, each compared on its whole stderr and its want of no event line: bad JSON (JSONDecodeError), a non-empty list as tool_input (AttributeError), and `gh pr merge 1` inside 1000 nested `$(` (RecursionError); and 20 nested `$(` around it, which every tree parses and refuses as a merge (codex). The no-python3 trio, FX_ENV's PATH holding only what the hook runs: a `git reset --hard` in a dirty main checkout, an agent's `pkill x`, an ls. The no-binary trio and a raw merge, with SWARMDEV_BIN naming no file. The fresh binary: the tree's binary copied to a new path in the build and named by SWARMDEV_BIN, the first run after an update. Until pg-nopy-refusals and pg-switch every fixture runs the Python, so both trees agree; those stories add the allow entries for the lines they change. fx_hook_guard_merge and fx_hook_guard_ls in diff_fixtures_hooks.sh gain guard_built too.

**Done when:**
- (1) tests/diff_run_hooks_test.sh, tests/diff_run_test.sh and tests/select_tests_test.sh pass through make test TESTS=. (2) tests/diff_run.sh --base <the PR's base> HEAD is clean on every fixture in tests/diff_fixtures_guard.sh and on fx_hook_guard_merge and fx_hook_guard_ls, and its output names each. (3) On a worktree copy without .git, one byte of the hook's `the check failed` line changed turns the bad-JSON fixture red, and RecursionError's name changed turns the 1000-deep one red; the PR quotes the DIFF lines. (4) hooks/merge-guard.sh is unchanged.
