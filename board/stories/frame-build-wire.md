---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [frame-build-go, frame-fields-go, wait-pr-switch, dropped-switch, loop-exit]
needs: frame-build-go: internal/frame.Build and Refuse. frame-fields-go: internal/framefields.Fields. wait-pr-switch: wait-pr's exit-2 rule for a frame die. dropped-switch: dropped-lines' exit-2 rule.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/main.go:frame build before the entry, cmd/swarm/main_test.go:built frame cases, cmd/swarm/frame.go:readFrame and accessors, cmd/swarm/frame_test.go:TestFixtureRefusesWithoutTheFrame, docs/port/exit-codes.tsv:frame die rows]
estimate_lines: 260
easy: false
---

# The binary builds its own frame when none is handed, and a handed frame still passes the forbid and scale checks

Needs frame-build-go (internal/frame.Build and Refuse) and frame-fields-go (internal/framefields.Fields). From other epics: wait-pr-switch and dropped-switch (their EXIT traps' rule: a frame die exits 2, bin/swarm.sh:117-122). In cmd/swarm/main.go, before a needsFrame entry: with no SWARMDEV_PROJECT handed, build the frame with Build from the cwd, the environment and SWARMDEV_HOME (the plugin home, which binary_run sets today and the wrapper sets alone after frame-go-wire), then Fields; with one handed, still run Refuse, so a handed frame naming the forbidden checkout or a worktree of it, or a bad SWARM_SLEEP_SCALE, stops with bash's line. The gate is needsFrame (cmd/swarm/frame.go:391), never the `_` prefix: version and update need no frame and get none. A Build die prints as die prints and exits 2 for wait-pr and dropped-lines, 1 for the rest. frame.go's accessors read the one lookup Fields fills when nothing is handed; any accessor that reads os.Getenv itself moves to that lookup, listed in the PR. While bash still hands the frame, only a direct binary run reaches the build, which today exits 2 with `needs the frame bin/swarm.sh sets up` (cmd/swarm/main.go:42-43): that line goes, and its case in cmd/swarm/frame_test.go (TestFixtureRefusesWithoutTheFrame, :113-116) becomes the built-frame case.

**Done when:**
- (1) cmd/swarm tests: a direct run of wrapper-fixture with no frame prints the same frame `swarm.sh wrapper-fixture` prints on the same project; a handed frame naming a worktree of the forbidden checkout stops with bash's line; a Build die exits 2 for wait-pr and dropped-lines and 1 for config; version runs with no project. (2) tests/diff_run.sh --base <base> HEAD is clean on every fixture, tests/diff_fixtures_frame.sh's included. (3) On a worktree copy without .git, a Go test goes red with Refuse skipped on a handed frame, with the gate on the `_` prefix, and with wait-pr's die exiting 1; the PR quotes the FAIL lines. (4) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
