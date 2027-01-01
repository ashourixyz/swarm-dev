---
kind: code
status: ready
epic: waits-notified
depends_on: []
touches: [internal/iface/desktop.go, "internal/iface/iface.go:the package comment", "internal/iface/plugin.go:the adapter comment", "internal/iface/restore.go:the adapter comment", internal/adapter/desktop/desktop.go, internal/adapter/desktop/desktop_test.go, internal/layers/doc.go, internal/layers/classes_test.go, "internal/layers/deadline_test.go:deadlinePrograms and TestDeadlineFixtures", internal/layers/testdata/deadline/bad/internal/rules/desktop.go, "internal/layers/names_test.go:the adapter comments", "internal/layers/imports_test.go:the adapter comments", cmd/swarm/main_test.go:TestMain, cmd/swarm/desktop_off_test.go, "cmd/swarm/signals.go:the package comment", docs/port/swarm-names.tsv, "docs/port/README.md:the adapters", "AGENTS.md:Working on this repository, the adapters and SWARM_NOTIFY"]
estimate_lines: 190
easy: false
---

# One adapter shows a desktop notification, and says why when this machine cannot

Needs nothing. Nothing calls it yet, so a user sees no change.

- New internal/iface/desktop.go: Desktop has Notify(title, text) error and Hidden() string, why nothing can be shown here, empty when it can. The name covers the scheduler methods outside-check adds later. Add none of them now.
- New internal/adapter/desktop: its one implementation, a fifth adapter. iface/plugin.go:10 and iface/restore.go:7 avoid a fifth one. The epic chose it on purpose, so correct those two comments and say why in the PR body.
- On macOS run osascript from PATH with a fixed script, `on run argv` ... `display notification (item 1 of argv) with title (item 2 of argv)`, then `--` and the two texts. On Linux run notify-send with `--` before them, and escape &, < and > in the body, which some desktops read as markup. The text is always an argument and never part of a script.
- Each start has a 5 s deadline made in the function that starts it. A non-zero exit, a cut and a program that could not start are each an error with a reason.
- Hidden reads the environment and PATH and starts nothing. In this order: SWARM_NOTIFY=off; an agent's session (SWARM_AGENT or SWARM_GH_CALLER) or codex's sandbox (CODEX_SANDBOX); over SSH (SSH_CONNECTION or SSH_TTY); no osascript or no notify-send; on macOS, /dev/console owned by another user than this one, which means no desktop session of theirs (a stat, no program); on Linux neither DISPLAY nor WAYLAND_DISPLAY. Notify refuses with that reason, so every caller, later ones too, is held in one place.
- Do not use `launchctl managername` or com.apple.ncprefs: the first says Background in a herdr pane on a logged-in Mac, and the second is private.
- Tests send nothing: TestMain sets SWARM_NOTIFY=off in a step of its own after mainKeepOff (main_test.go:41), which waits-projects is editing. A test that builds its child's environment from nothing passes it too. Add its row to docs/port/swarm-names.tsv and bring SWARM_AGENT's and SWARM_GH_CALLER's rows in line.
- Layer checks: adapterOf, classify's message, TestClassify, TestAdapterTableMatchesTree, TestRealTreeClasses and doc.go. Add osascript and notify-send to deadlinePrograms (outside-check adds the scheduler programs it starts), with a fixture start.
- Say five adapters and five interfaces where the code and docs say four: AGENTS.md:270 and :346, iface.go:1, docs/port/README.md:95, signals.go:23, and the comments in names_test.go and imports_test.go. Add AGENTS.md's line on SWARM_NOTIFY. No other story of this epic edits AGENTS.md.
- The adapter takes its OS, its environment and the console's owner as fields, so one machine tests both systems.

**Done when:**

- An adapter test with a stub osascript and a stub notify-send on PATH: a text with quotes, a backslash, $( ) and a backtick reaches the stub as one argument, byte for byte but for notify-send's escapes. Splice the text into the script and it goes red.
- A table test of Hidden, for macOS and for Linux on either machine: each of its reasons, a local Mac with no desktop session among them, and none of them. In each hidden case Notify starts no stub. Drop the SSH case, or let Notify skip Hidden, and it goes red.
- A test: a stub that exits 1 and one that outlives a shortened deadline each give an error in time. Drop the deadline and it goes red, and so does TestRealTreeDeadline.
- TestDeadlineFixtures has a start of osascript with no deadline. Take the name off deadlinePrograms and it goes red.
- TestClassify gives internal/adapter/desktop as Desktop's adapter, and internal/adapter/other still fails. TestAdapterTableMatchesTree passes with five. Drop the adapterOf entry and both go red.
- A cmd/swarm test: under TestMain's environment Hidden names SWARM_NOTIFY. Drop TestMain's step and it goes red.
