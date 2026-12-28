# The port lists

*Created: 2026-11-20*

This folder holds the lists that the v0.32 Go port is checked against.
Each list is a tab-separated file with `#` comment lines at its top.
The comment lines say how to read the columns.
Each list has a test under `tests/`, except exit-codes.tsv, which has none yet.
Each test's failure line names the file and the row.
This is the one folder under `docs/` for contributors. The rest of `docs/` is for users.

## What each list holds

- [tests.tsv](tests.tsv) lists the tests that reach inside the code, and what the port does with each.
  Its test is [tests/port_tests_list_test.sh](../../tests/port_tests_list_test.sh).
  The test applies the reach rule in the file's header to every `tests/*_test.sh` and fails on a test with no row.
  A PR that adds a test which reaches inside adds its row in the same PR.
  A row stays when its test stops reaching, because the list is the record.
  A text row's `go_check` says what the Go check asserts once the bash it reads is gone.
- [sites.tsv](sites.tsv) lists the inline Python sites that import a `bin/lib` helper, and the epic that rewrites each.
  Its test is [tests/port_sites_test.sh](../../tests/port_sites_test.sh).
  The test fails on a site with no row.
  A PR that adds an inline site adds its row.
- [copies.tsv](copies.tsv) lists what still imports each of the five Python modules that keep a copy beside their Go: clock, events_outcome, report, touches_rows and gh_cache.
  Its test is [tests/port_copies_test.sh](../../tests/port_copies_test.sh).
  The test finds every importer by the rule in its header: a `bin/lib` Python file, an inline site in `bin/` or `hooks/`, bash that runs the module's file, or a test that imports it or runs its file.
  It fails on an importer with no row, and on a row whose importer no longer imports.
  It also fails on a row whose module's file is gone, and on a module file with no row left.
  A module that only Go compare tests still run has one row of kind `kept`, which names the story that deletes its file.
  A port that removes an importer deletes its row in the same PR.
  The PR that deletes a module's last row deletes its file too.
- [swarm-names.tsv](swarm-names.tsv) lists every `SWARM_` name that a file under `bin/`, `hooks/`, `cmd/` or `internal/` names.
  Its test is [tests/port_swarm_names_test.sh](../../tests/port_swarm_names_test.sh).
  The test fails on a name with no row, on a row no file names, and on a row whose files differ from the files that name it.
  A PR that adds a name adds its row.
  A PR that removes a name deletes its row, so the reviewer sees the name go.
- [locks.tsv](locks.tsv) lists every place the code takes a lock.
  Its test is [tests/port_locks_test.sh](../../tests/port_locks_test.sh).
  The test fails on a take site with no row, and on a function that takes a lock more often than its row's `n`.
  A PR that adds a take site adds its row.
  A PR that removes one deletes the row.
- [names.tsv](names.tsv) freezes the commands, settings, removed settings and hook paths of v0.31.3.
  Its test is [tests/port_names_test.sh](../../tests/port_names_test.sh).
  The test fails on each name that is gone, and says which row.
  Rows stay as the record.
- [fields.tsv](fields.tsv) lists the board front-matter fields the code reads, and the functions that read each.
  Its test is [tests/port_fields_test.sh](../../tests/port_fields_test.sh).
  The test fails on a row when none of its `read_by` functions still names the field.
  A port that moves a reader points `read_by` at the new function.
  Rows stay as the record.
- [exit-codes.tsv](exit-codes.tsv) lists the exit codes of each command, hook script and the gh shim, as of v0.31.3.
  No test reads it yet.
  Its `pinned by` column names the tests that assert each code, or `none`.

## What a PR does

A PR adds a row for a new `SWARM_` name, lock take site, inline site or inside-reaching test.
A PR deletes a row where the reviewer sees it when a name goes.
The rows of tests.tsv, names.tsv and fields.tsv stay as the record.

## How a port and its reviewer use them

A port PR keeps each test above green, or edits the row it breaks in the same PR.
A port epic's plan reads the tests.tsv rows whose `epic` column names it.
A row whose `go_check` states an assertion is a check the epic must add.
A row whose `go_check` is empty or says `retired-with:` adds no Go check.
Every row still carries the work its `mark` sets, whatever its `go_check` says.
A `becomes-a-Go-test` row moves its cases into a Go test.
A `rewrite-from-outside` row is rewritten to drive the command from outside.
The reviewer reads the deleted bash against the Go, rule by rule, with these lists as the checklist.
That is step 6 of the port's method (`board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:262`).
A name, lock, field or code that is in a list and not in the Go is a finding.

## The SWARM_ set is open

Every `SWARM_*` variable in a session's environment reaches an agent (`bin/lib/agents.sh:430-502`).
So the set of names is open at runtime.
swarm-names.tsv lists only the names the code mentions.

## The markers

A ported command has a marker: an empty file `bin/ported/<name>`, named for its dispatch name.
Names that start with `_` get markers too.
Each name has a file of its own, so two port PRs never edit the same line.
`bin/swarm.sh`'s dispatch checks for a marker before its case statement, after the frame is set up.
It sends a marked name to the binary through `binary_exec` in `bin/lib/binary.sh`, which execs the binary in place of `swarm.sh`'s own process, so a signal to its pid or group reaches the binary and the binary's exit code is final.
It runs the binary with argv[0] `swarm.sh`, so ps shows `swarm.sh <command> [args]` as it showed the bash run, and the readers that find a running `swarm.sh wait` or `wait-pr` by its ps line (resend_busy, no_agent_busy, the lead's `wait --lead` checks) find it too.
Only a name that matches `^[a-z_][a-z0-9_-]*$` can reach a marker, so `/`, `..` and dotfiles never do.
`binary_exec` hands the binary the frame `cmd/swarm/frame.go` reads, in `SWARMDEV_` variables, and so does `binary_run`, which bash's own calls of an entry use.
Both set each of them on every run, empty ones included, so a `swarm.sh` the binary runs never inherits its parent's.
`SWARMDEV_DISPATCHED` is `1` from `binary_exec` and empty from `binary_run`: the binary logs only a command `swarm.sh` was asked for, never an entry bash calls on its way.
Run with no `SWARMDEV_PROJECT`, the binary builds the same frame itself for an entry with `needsFrame` (`mainFrame` in `cmd/swarm/main.go`, over `internal/frame` and `internal/framefields`), and needs only `SWARMDEV_HOME`.
A frame handed over is still held to two of bash's checks: the sleep scale, and the checkout `SWARM_FORBID_PROJECT` names.
Either stop prints bash's line and exits 1, or 2 for `wait-pr` and `dropped-lines`.
Both take the binary from `binary_path`.
With `SWARMDEV_BIN` set, or in a copy with no `.git`, that is the file `binary_find` gives.
When there is no such file, the command stops with `binary_find`'s line.
In a git checkout with `SWARMDEV_BIN` unset, `binary_path` builds `./cmd/swarm` into `swarm` at the root when there is none there, or when a `.go` or `.txt` file under `cmd/` or `internal/`, or `go.mod` or `go.sum`, is newer than it.
It builds into a file of its own beside `swarm` and renames it, so two calls at once never run half a file.
With no go on PATH it stops in one line, and a failed build stops with Go's error and leaves the old binary unrun.
`binary_find` itself never builds, so a hook that sources `bin/lib/binary.sh` and calls it starts no build.
`hooks/agent-state.sh` is sh, so it cannot source that bash file: it carries `binary_find`'s rule written in sh, and a change to the rule changes both.
With no binary there, or one that prints no `end` line, the hook reports nothing.
tests/binary_build_test.sh drives the build in a git checkout of a copy of the tree.
The binary logs each dispatched command in `.swarm/events.tsv` unless it is read-only (`mainLogged` in `cmd/swarm/main.go`).
Each bash arm left is read-only, so nothing logs one.
A name with no marker runs its bash arm, and the check for its marker starts no process.
A name with neither, and no name, goes to the binary, which has no entry for it and prints the usage (`cmd/swarm/usage.txt`) with exit 2.
The binary's `_commands` entry prints every name in its table but the fixtures'.
tests/swarm_commands.sh reads the command names from it for doc_check, skill_test, port_names, events_test and the differential run, and adds the arms still in bash, which it lists in `COMMANDS_STILL_BASH`.
A PR that drops one of those arms drops its name there.
For a tree with no `bin/ported/_commands`, such as an older release tag, it reads dispatch's arms, the early case and the markers.
A differential run fixture that picks what it runs by whether the tree's binary has a name asks `tree_runs <tree> <name>` in tests/swarm_commands.sh, never the marker itself: it reads `_commands`, and the marker for a tree from before that entry.
A Go report section has a marker too: an empty file `bin/sections/<runner>/<name>`, such as `bin/sections/flow/<name>` for a flow section.
flow's runner is `sections.RunFlow`, which the binary's `flow` entry runs in its own process over each section that has a marker under `bin/sections/flow/`.
The binary's `_flow-sections` entry runs the same runner alone, for the differential run's fixtures.
retro's runner is the binary's `_retro-sections` entry, which runs each section that has a marker under `bin/sections/retro/` inside its own process, with no `_section` call.
The `_section` entry, with its marker `bin/ported/_section`, runs one section alone as `<binary> _section <runner> <name> <context arguments>`, which the differential run's body fixtures use.
`internal/sections` holds the Go sections by runner, each registering from its own file.
`TestSectionsMatchMarkers` in `cmd/swarm` fails a section with no marker, and a marker with no section.
`cmd/swarm`'s `TestTableMatchesMarkers` fails when the Go table and the markers name different commands.
A fixture entry, such as `wrapper-fixture`, has no marker in the tree.
tests/binary_dispatch_test.sh adds that marker in a copy of the tree to drive the wrapper.

## Two forms

No marker routes by flag.
When a command's first port leaves one of its forms in bash, that form moves to a dispatch arm named `_<name>`.
The Go runs it through `bridge` in `cmd/swarm/bridge.go`, as `bash <SWARMDEV_HOME>/bin/swarm.sh _<name> <args>`.
It sets `SWARM_PROJECT` to the frame's project, so the nested `swarm.sh` finds the same project from any cwd.
It passes on the `SWARM_GH_VIA` that `cmd/swarm/main_gh_env.go` set before the entry ran, so the nested call logs its gh calls under the same via.
stdin, stdout, stderr and the exit code pass through unchanged.
`bridge.go` is the one file outside the four adapters that may import `os/exec`, and `internal/layers` names it.
`signals.go` is the one file outside them that may import `os/signal` and `syscall`, which ci_gate's queued and stop need, and `internal/layers` names it too.
`_board-lock` (`board_lock.go`) takes and lets go of a board lock under its `ignoreStops`.
`_state-set` (`state.go`) takes an item's lock, writes its state and lets go under it too, and `_state-write` writes under it.
The bridge's bounded form (`bridgeWithin`) starts bash in a process group of its own through `signals.go`, and kills that group when its deadline passes.
`signals.go` also holds upgrade's group end (`signalsEndGroup`, which `bridgeWithin` uses too) and the group join and TERM catch of its guard, `_upgrade-guard` (`upgrade_guard.go`).
The bridge's detached start (`bridgeStart`) can start bash in a session of its own through `signals.go`, with its output in a file the store opens.
`bridgeOrphan` starts the waiter that closes a finished pane, through an `sh` that exits at once, so that the waiter is no child of the command that started it.
wait --lead's loop gets USR1, TERM, INT and HUP from `signals.go`'s `leadSignals`, which leaves INT or HUP ignored when the run started with it ignored, and `leadQuiet` ignores all four once the run has said why it ends.
upgrade's stops come from `signals.go`'s `upgradeSignals`, which sends every TERM, INT and HUP the run did not start with ignored, and its worker starts under `workerStartSignals`, with INT at its default and HUP and QUIT ignored, as the python3 start left them.
`mainLogged` runs each logged command under `signals.go`'s `frameStop`, which writes the `interrupted` line on a TERM, HUP or INT: an entry whose catch goes through `frameStopCatch` gets each signal from it and stops itself, and any other ends with the processes under it, after any write that `ignoreStops` or `holdStops` covers.
The processes that were under an entry with its own stop get a TERM once it has the first signal, unless its stop ends them itself (`frameStopOwnTree`: `codex-review`, `upgrade` and `conduct`).
`internal/sections` is the one package that may import `runtime/debug`, which its section runner needs to print a recovered panic's stack, and `internal/layers` names it too.
The reverse needs no bridge.
Bash calls a `_` entry of the binary with `binary_run _<name> <args>`, from inside the same `swarm.sh`.
`binary_run` is a subshell that execs the binary with the frame handed over, and it starts no nested `swarm.sh`.
In an installed copy, or with `SWARMDEV_BIN` set, that is one process start, as python3's was.
For an entry that `BINARY_BACKLOG_ENTRIES` in `bin/lib/binary.sh` names, `binary_run` also works out the backlog conductor's name, which starts four more: basename, two tr and the binary's `_path-hash`.
A git checkout also runs one `find`, once a call, to see whether the binary is older than its Go source.
`require_trusted` in `bin/lib/agents.sh` runs `_require-trusted` that way.
`release_reader` in `bin/lib/board.sh` runs the release gates' `_reader` forms that way too, inside a command substitution.
With no binary, `binary_run` dies, which ends only that subshell.
For `release_check`, `release_moved` and `release_confirmed`, which pass `--failed-line`, `release_reader` then adds the last line `failed: the swarm binary exited <code>`, so `merge --release` says why it could not answer.
`release_queue_empty` passes `--failed-line` too, and refuses the enqueue with that line.
`release_parent` passes none: for a binary that died, it warns `the swarm binary exited <code>, so whether it ships commits the release check never read is unknown`.
For `release-due` and `release-stage` it adds nothing, so `next` names no release.
`load_settings` in `bin/lib/config.sh` runs `_settings-load` before the frame exists, so it runs `binary_exe`'s file itself, in place of `binary_run`.
Every `swarm.sh` call but `version` and `update` starts the binary that once, and with no binary each command stops there, with no events line.
It keeps that path in `BINARY_EXE_PATH` when it is absolute, so a later `binary_run` in the same call checks and builds nothing again while the file is there.
A site that runs under `within`, which execs what it is given, passes the binary's path instead: `gate_bin` in `bin/lib/merge.sh` prints it, and ci_gate's sites run `"$(gate_bin)" _ci-gate <args>`.
`queue_merge` runs `_ci-gate queued` from that path in the background too, so its PID is the binary's and a signal its trap passes on reaches it.
The `ci_gate` wrapper uses `gate_bin` as well: with no binary it prints `error <why>` and exits 3, as a failed read does, where `binary_run`'s die would exit 1, which head and main read as red.
`usage_line` in `bin/lib/lifecycle.sh` runs `"$(binary_exe)" _usage-estimate <args>` under `within` the same way.
`binary_exe` in `bin/lib/binary.sh` prints the path, and `binary_run` takes its path from it too.
Unlike `binary_run`, `within` hands over no frame, so `_usage-estimate` registers with `needsFrame` false and reads only its arguments.
A `_` entry has a marker, so `swarm.sh _<name>` run by hand reaches it through the dispatch too.
`wrapper-fixture`'s first argument `name` or `board-rel` is its bash form, which runs `_name` or `_board-rel`.
`_wrapper-fixture` is the `_` entry tests/binary_dispatch_test.sh runs through `swarm.sh`.

## Porting a helper

A helper is a `bin/lib` program, such as a Python file, that a command's bash starts.
`_require-trusted` set the pattern: it replaced the Python helper that `require_trusted` in `bin/lib/agents.sh` ran.
An inline Python site ports the same way: `_non-fix-cache` replaced the one in bash's `non_fix_cache`, before the patch gate itself moved to Go.
The entry's name is `_` and the helper's file name with each `_` as `-`, and its marker is `bin/ported/_<name>`.
A helper that writes nothing also gets a file `bin/readonly/_<name>`, whose one line says what it writes, and an empty file `tests/readonly/_<name>`.
Bash calls `binary_run _<name>` with the helper's arguments, and keeps the helper's exit codes and die texts.
The rule goes in a rules package under `internal/`, named for what it decides.
When the Go would take the port past the 300-line cap, that package lands first, in a PR of its own with no caller.
The entry goes in `cmd/swarm/<name>.go`, and it reads files through `iface.Store`.
An `init` in that file adds the entry to the table with `register`, so a port edits no shared line.
`register` panics on a name the table already holds.
The Go must pass `internal/layers`' checks, and `go test -v ./internal/layers/` prints their rules.
The story lists every `tests/` file the PR changes in its touches before the build, since the patch gate reads them at the PR's base.
tests/nopy_list.txt gains a line for each of the helper's fixtures.
The story's allow entry names any output the Go drops, such as a Python traceback.
The PR body carries the Python-to-Go map, the mutation table repeated on the Go, the diff-run result and the speed row.

## The closed plumbing list

Five bash functions keep a bash copy beside their Go counterpart until their last bash caller goes.
They are `die`, `within`, `scaled`, `nap` and `json`.
Nothing else may claim that leave.
Each count below is lines at command position in `bin/swarm.sh`, `bin/lib/*.sh` and `hooks/*.sh` (14 files), taken at main 923cc02e, with an argument after the name.
Comment lines are skipped.
A word in a message, such as "within 5 s" in an error text, is not counted.
A case arm's `)` counts as a command boundary only at the start of a line.
A `=` counts only as an assignment, not as part of `==` or `!=`.
Run this from the repo root, with the name in place of `within`:

```bash
perl -ne 'next if /^\s*#/; $n += () = /(?:^|\$\(|[|&;{(!]|^\s*(?:[^\s()"\x27]|"[^"]*")*\)|\b(?:then|do|else|if|while|until)\b|(?<![=!<>])=)\s*(?:\w+=(?:"[^"]*"|\S+)\s+)*within\s+\S/g; END { print "$n\n" }' bin/swarm.sh bin/lib/*.sh hooks/*.sh
```

- `die`: 535 call sites in 9 of 14 files.
  Defined in `bin/swarm.sh`.
- `within`: 90 call sites in 8 of 14 files.
  Defined twice: `bin/lib/merge.sh` and `hooks/lead-stop.sh`, which takes a deadline, not a number of seconds.
  A plain grep for `within` and an argument, skipping comment lines, gives 114 lines, because it also counts the word in messages.
  The epic's 155 and the survey's 112 come from other greps and do not match 90.
- `scaled`: 9 call sites in 4 of 14 files.
  Defined in `bin/lib/agents.sh`.
- `nap`: 12 call sites in 4 of 14 files.
  Defined in `bin/lib/agents.sh`, as `sleep "$(scaled …)"`.
- `json`: 80 call sites in 7 of 14 files.
  Defined in `bin/swarm.sh`.
  A call reads JSON on stdin and prints one Python expression of it.

A new bash function that is not on this list goes with the Go port of its callers, not beside it.
