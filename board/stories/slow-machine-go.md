---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/slowmachine/slow.go, internal/slowmachine/slow_test.go, cmd/swarm/slow_machine.go, cmd/swarm/slow_machine_test.go, bin/ported/_slow-machine, internal/iface/iface.go:Repo version method, internal/adapter/git/git.go:version run, scripts/test-map.tsv:internal/slowmachine row]
estimate_lines: 220
easy: false
---

# Go times a few process starts and says whether this machine is too slow for a local test run, and what to do instead

Retires, with slow-machine-tests, the memory note swarm-dev-local-tests-slow-on-this-mac. On this Mac every process start can be slow: the git shim takes 0.36 s a call, and up to 2 s while Defender scans. A long local run then times out or dies with the lid. New rules package internal/slowmachine: Slow(times) is true when the median is over SLOW_START, a named constant of 0.5 s (0.11 s was measured at load 36 on 2026-12-08, and 1.4 s on the note's bad day). Advice(slow, docker, timeout, files) gives a verdict line, `fast`, `docker` or `timeout <3x>`, then the lines to print: `slow machine: a process start takes <t> s`, then `make test-docker` when docker is usable, else TEST_FILE_TIMEOUT raised to three times its value and the files CI must gate. Entry `_slow-machine [--timeout <s>] [files...]` in cmd/swarm/slow_machine.go times three `git --version` starts through the git adapter (a Repo method that runs it, added to internal/iface and internal/adapter/git), with the time from internal/clock. It checks `docker info` through the same adapter path only when slow, and prints the verdict then the lines. Marker bin/ported/_slow-machine. No caller yet: slow-machine-tests wires it. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/slowmachine/ passes with cases: fast times (fast); slow times with docker (docker and its line); slow without docker (timeout at three times, and the file list). (2) go test ./cmd/swarm/ passes with the entry over a git stub that sleeps 0.6 s (slow) and one that does not (fast), the stub logging three calls. (3) go test -v ./internal/layers/ passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
