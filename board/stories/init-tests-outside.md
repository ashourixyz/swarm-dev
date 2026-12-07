---
kind: code
status: blocked
epic: port-board-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_init.sh, tests/init_test.sh:settings home cases]
estimate_lines: 230
easy: false
---

# Tests-only: init gets differential fixtures that compare its hook, and init_test.sh covers the default settings path

Needs no story. P2 step 1 for init, on the bash. New tests/diff_fixtures_init.sh: public fixtures that run swarm.sh init on both trees, each in a fresh repo with a local bare origin and HOME and CLAUDE_CONFIG_DIR pinned to the fixture's own folders. fx_init_fresh: every file, then a second run. fx_init_board_dirs: board_dir = board, = . and outside the repo, and a board folder not made yet under a symlinked parent, which init makes and then resolves (mkdir -p and pwd -P; the frame resolves BOARD only when it exists, bin/swarm.sh:556). fx_init_existing: a workflow init wrote, with and without its gate; another workflow; a hook; an equal hook; core.hooksPath set locally and husky's; an edited and a past Board.base; a CRLF .gitignore. fx_init_auto_mode: --auto-mode-done, then init, over settings with autoMode.environment set, empty, autoMode a string, and a list at the top level. fx_init_settings_home: CLAUDE_CONFIG_DIR unset, then set to '', each with HOME pinned, so the merge-rule step and the auto-mode step name HOME/.claude/settings.json. fx_init_refused: a subdirectory, outside git, and another project. The snapshot prunes every .git (tests/diff_run.sh:290), so each fixture prints .git/hooks/pre-commit's bytes (cat, then an end marker, so a missing last newline shows), its mode as ls -l gives it, and git config core.hooksPath. tests/init_test.sh gains public cases with CLAUDE_CONFIG_DIR unset and HOME pinned: the merge-rule step's settings path and the auto-mode decision read HOME/.claude/settings.json (its existing cases always set the override, :17).

**Done when:**
- (1) tests/init_test.sh passes on the bash with the new cases. (2) tests/diff_run.sh --base origin/main HEAD is clean on the six new fixtures, and so is a head-against-head run with --times 3. (3) On a worktree copy without .git: fx_init_fresh differs on a head tree whose init_hook writes one extra newline, and on one whose hook is written without chmod +x; fx_init_board_dirs differs on a head tree whose init_project skips the pwd -P; init_test.sh goes red with claude_settings' fallback changed to HOME. The PR quotes the diffs and the FAIL lines. (4) scripts/select-tests.sh --run passes.
