---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:READ_ONLY_COMMANDS, bin/readonly/, tests/readonly/, tests/events_test.sh:RO_EXPECTED, docs/port/README.md:read-only helper sentence, docs/reference-logs.md:read-only commands sentence]
estimate_lines: 90
easy: false
---

# A read-only command registers as one file in a folder, so stories that add one never touch a shared line

READ_ONLY_COMMANDS (bin/swarm.sh:973) and RO_EXPECTED (tests/events_test.sh:181) are one line each, and seven stories of this epic (close-pane-gone, close-cut-go, planner-slug-go, codex-web-go, next-front-of-board, stack-parent-rule, go-siblings) would each extend both. AGENTS.md says a registry many stories add to is a folder of one file per entry. New folder bin/readonly/: one file per read-only command, named after the command. The file holds one line saying what the command writes, if anything (the comment block above READ_ONLY_COMMANDS today). bin/swarm.sh appends each file's name to READ_ONLY_COMMANDS once, as it loads, with a bash glob, so no process starts. The line stays as it is for the commands it names now, so the other epics' stories that extend it (bg-running-binary, watch-prs-binary) still work. New folder tests/readonly/: one empty file per name in bin/readonly/, the test's own copy, so a command cannot be declared read-only without a test file changing too. tests/events_test.sh checks that READ_ONLY_COMMANDS's line plus bin/readonly/ equals RO_EXPECTED plus tests/readonly/, and its arm loop treats both as read-only. Move no existing entry. docs/port/README.md:140 and docs/reference-logs.md:8 name the folders. bin/swarm.sh is still bash and unported; the PR names frame-go-wire (port-frame) as the story that carries the folder read into Go.

**Done when:**
- (1) tests/events_test.sh passes, with a case that adds a file to bin/readonly/ alone (no tests/readonly/ file) on a worktree copy and goes red, and one where a command named only in bin/readonly/ logs no line when run. (2) tests/speed_run.sh on the PR shows no extra process start for `usage` (the glob starts none). (3) shellcheck passes on bin/swarm.sh. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
