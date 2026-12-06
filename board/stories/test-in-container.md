---
kind: code
status: later
touches: [Makefile:test-docker, scripts/test-docker.sh, scripts/select-tests.sh:docker, docs/reference-building.md:running tests, tests/test_docker_test.sh]
estimate_lines: 220
easy: false
---

# make test-docker runs the test suite in a Linux container, at CI's speed on a slow Mac

On the lead's Mac, local test runs are many times slower than CI. On 2026-12-06 the load average was 22 to 24 on 14 cores, with Microsoft Defender's processes at about 2.8 cores. Earlier measurements (2026-11-16 to 2026-11-21) put a process start at up to 2 s while Defender scans, and the Xcode `git` shim at 0.36 s a call under the fresh TMPDIR each test file gets, against 0.02 s in a plain shell. Files that take 6 to 145 s in CI took 600 to 5,400 s locally, so builders wait on local runs that CI would finish in minutes. Docker is installed on that Mac.

Add `make test-docker`, which runs `make test` with the same arguments (`TESTS=`, `JOBS=`, `SHARD=`) inside a Linux container: the same Ubuntu, Go and tools CI's test-shard job uses, read from .github/workflows/ci.yml so the two cannot drift. The worktree is mounted read-only and copied inside, so the run writes nothing back but its per-file logs and the summary, which land where `make test` puts them. `scripts/select-tests.sh --run --docker` does the same for the mapped run. With no Docker, both say so in one line and exit non-zero, never falling back to a host run.

`later` until the user starts it: they asked to file it on 2026-12-06 and hold it until v0.37.0 is out.

**Done when:**
- `make test-docker TESTS=tests/<a fast file>` passes in the container, and the PR body gives that file's time in the container beside a host run on the same Mac, from the same commit.
- A run writes nothing into the worktree but its logs, so `git status` is clean afterwards.
- With docker missing from PATH, `make test-docker` prints one line naming it and exits non-zero. This is in tests/test_docker_test.sh, with docker replaced by a stub.
- The container's tool versions come from ci.yml: a test changes the Go version there and sees the container's change with it.
- docs/reference-building.md says when a builder uses it.
