---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [retired-nopy-fixtures, nopy-missing-program, commands-entry, nopy-expect, loop-exit, port-frame]
needs: retired-nopy-fixtures: the full credited fixture set. nopy-missing-program: nopy_wrap's start record. commands-entry: `_commands`. nopy-expect: FX_EXPECT's check.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/nopy_test.sh:coverage check, tests/nopy_test.sh:header, tests/nopy_list.txt:header comment, AGENTS.md:tests/nopy_list.txt paragraph]
estimate_lines: 180
easy: false
---

# Tests-only: nopy_test.sh fails unless every command, hook and the gh shim runs its body with all five programs failing

Needs retired-nopy-fixtures (every command, hook line and the shim has a listed fixture with FX_EXPECT naming all five programs) and nopy-missing-program (nopy_wrap records a start only once the program is found); also commands-entry (port-frame: `_commands`) and nopy-expect (helpers-reports: FX_EXPECT's check). Tests only. tests/nopy_test.sh already runs each listed fixture with its line's programs replaced by failing stubs (its header, :1-34). Add a coverage check after the run. Credit a name only from a listed fixture that set FX_EXPECT and passed it (exit 0, the line on stdout, the program found). From the command nopy_wrap recorded for it (:59-71), take the word after an argv word whose basename is swarm.sh, a hooks/<x>.sh script with its first argument, and bin/gh-shim/gh. Red, naming each: a name `_commands` prints that does not start with `_` and no credited fixture runs; a command line hooks/hooks.json runs that none runs; bin/gh-shim/gh run by none; a listed line that does not name python3, awk, sed, perl and curl. nopy_test.sh's header, tests/nopy_list.txt's header and AGENTS.md's nopy paragraph say every command, hook and the shim needs such a line. It runs with a binary present (SWARMDEV_BIN, as make test sets), so the wrapper's fetch path is out of its reach (contradictions).

**Done when:**
- (1) make test TESTS=tests/nopy_test.sh passes, and its output names each command `_commands` lists, each command line of hooks/hooks.json and bin/gh-shim/gh as covered. (2) On a worktree copy without .git, one command's Go made to start each of python3, awk, sed, perl and curl in turn (make test in the copy builds its Go) turns nopy_test.sh red naming the command and the program, five FAIL lines. (3) On that copy, each of these turns it red naming what is missing: that command's FX_EXPECT removed; that command made to exit 0 before its body; lead-stop.sh's lines removed; curl dropped from one line. The PR quotes the FAIL lines. (4) scripts/select-tests.sh --run passes.
