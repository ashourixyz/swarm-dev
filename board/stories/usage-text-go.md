---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [cmd/swarm/usage.go, cmd/swarm/usage.txt, cmd/swarm/usage_test.go, cmd/swarm/main.go:no-entry line, cmd/swarm/frame_test.go:TestUnknownNameExits2, bin/swarm.sh:usage header, bin/swarm.sh:dispatch fallback arm, tests/diff_fixtures_cmds.sh:unknown command fixtures, tests/binary_build_test.sh:usage.txt rebuild case, tests/binary_dispatch_test.sh:names with no entry, tests/diff_fixtures_unknown.sh]
estimate_lines: 130
easy: true
---

# The usage text lives in the binary, which prints it for an unknown or empty command

Needs no story. The usage is bin/swarm.sh's header, the lines awk prints (bin/swarm.sh:2-69, :664), on stdout, exit 2, never logged. Move those lines byte for byte to cmd/swarm/usage.txt, embedded with go:embed. In run() (cmd/swarm/main.go), a name with no entry and the empty name print it and exit 2, in place of `the binary has no command` (cmd/swarm/main.go:38-40); update TestUnknownNameExits2 (cmd/swarm/frame_test.go:161), which expects that stderr line, to the stdout usage. Dispatch's fallback arm runs `binary_run "${cmd}"`, so the bash frame still runs first and an unknown command outside a project still says it is not in one. main still logs nothing for it (is_command is false). bin/swarm.sh's header keeps a short note on what the file is. frame-go-wire rewrites AGENTS.md's bin/swarm.sh tree line.

**Done when:**
- (1) bin/swarm.sh has no usage text and no awk on $0. (2) tests/diff_run.sh --base <base> HEAD is clean on fx_usage and on new fixtures for `swarm.sh bogus` and `swarm.sh --help`. (3) go test ./cmd/swarm/ checks that a name with no entry prints the text on stdout, exits 2 and logs nothing. On a worktree copy without .git it goes red with the text on stderr, and fx_usage differs with one line of usage.txt changed; the PR quotes the FAIL lines. (4) tests/events_test.sh's unknown-command and --help cases pass, and the speed job is within bounds.
