---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [retired-doctor-no-python, commands-entry, nopy-expect, frame-go-wire, pg-switch, hook-state-switch, hook-stop-switch, hook-reminder-switch, ghshim-switch, frame-fixtures, loop-exit, port-frame]
needs: retired-doctor-no-python: doctor starts no python3. commands-entry: `_commands`. nopy-expect: FX_EXPECT. frame-go-wire: the frame fixtures' lines. pg-switch, hook-state-switch, hook-stop-switch, hook-reminder-switch: the hooks' lines. ghshim-switch: the shim's lines. frame-fixtures: tests/diff_fixtures_frame.sh.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/nopy_list.txt, tests/diff_fixtures_retired.sh, tests/diff_fixtures_frame.sh:FX_EXPECT lines, tests/diff_fixtures_hook_stop.sh:FX_EXPECT lines]
estimate_lines: 250
easy: false
---

# Tests-only: every command, hook line and the gh shim has a listed nopy fixture with FX_EXPECT that names all five programs

Needs retired-doctor-no-python (doctor starts no python3, so its line can name it); also commands-entry (port-frame: `_commands`), nopy-expect (helpers-reports: FX_EXPECT), frame-go-wire (port-frame: the frame fixtures' lines), pg-switch, hook-state-switch, hook-stop-switch and hook-reminder-switch (port-guard, port-hooks: the hooks' lines) ghshim-switch (port-hooks: the shim's lines), frame-fixtures (port-frame: tests/diff_fixtures_frame.sh), whose fixture file this edits after it. Tests only. On the base, take each name `_commands` prints that does not start with `_`, each command line hooks/hooks.json runs (merge-guard.sh; agent-state.sh working, idle, blocked and release; user-caught-reminder.sh; lead-stop.sh) and bin/gh-shim/gh, and find a listed fixture that runs its body. Each such fixture that has no FX_EXPECT gets one, a line only its body prints. Each line short of a program gets it, so every line names python3, awk, sed, perl and curl. A name with no fixture gets one in new tests/diff_fixtures_retired.sh, run on a stand-in project as its usage line shows, with FX_EXPECT. More than five new fixtures stops the story for the lead. The PR lists each name with its fixture, and adds to touches each fixture file it changes.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): lead-stop's fixtures are tests/diff_fixtures_hook_stop.sh. reread-port-hooks dropped hook-stop-fixtures, whose tests/diff_fixtures_lead_stop.sh was never made: lead-stop-switch (#1601) wrote the hook_stop fixtures, and they already set FX_EXPECT (:80). So that edge is gone, and the file's name is fixed in touches. port-hooks' stories that edit that file stay upstream through loop-exit. hooks/hooks.json runs the eight command lines the story names (merge-guard.sh on Bash|Monitor, #2495). tests/nopy_list.txt has 273 lines on main, 105 of them naming all five programs.

**Done when:**
- (1) make test TESTS=tests/nopy_test.sh passes. (2) Every line of tests/nopy_list.txt names python3, awk, sed, perl and curl, and the PR's list gives each command `_commands` prints, each hooks.json command line and bin/gh-shim/gh a listed fixture that sets FX_EXPECT. (3) On a worktree copy without .git, a command's Go made to exit 0 before its body turns nopy_test.sh red naming that fixture; the PR quotes the FAIL line for one command, one hook line and the shim. (4) CI's diff-run job is clean on tests/diff_fixtures_retired.sh if the story adds it, and scripts/select-tests.sh --run passes.
