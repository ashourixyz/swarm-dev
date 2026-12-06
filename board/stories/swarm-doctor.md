---
kind: code
status: ready
touches: [cmd/swarm/doctor.go, cmd/swarm/doctor_test.go, internal/doctor/, bin/ported/doctor, bin/swarm.sh:dispatch, README.md:Getting started, docs/running.md:doctor, tests/doctor_test.sh]
estimate_lines: 260
easy: false
---

# swarm.sh doctor checks everything a new starter needs, and says how to install each missing piece

A new starter has to find swarm-dev's dependencies one stop at a time. README.md § Getting started installs the plugin, then says "inside herdr" without saying how to install herdr. AGENTS.md's four checks (`HERDR_ENV`, `swarm.sh` on PATH, `gh auth status`, a GitHub origin) only appear once an agent reads them. Other needs show up as errors later: `gh is not on PATH`, `could not take the SHA-256`, a folder Claude Code does not trust yet, a merge allow rule. The user asked on 2026-12-06 for an easier start for new users.

Add `swarm.sh doctor`. It runs every check a first `/swarm-dev:swarm` needs, read-only, and prints one line per check: `ok`, or `missing:` with what it is for and the command that installs or fixes it on this OS (macOS with Homebrew, or Debian and Ubuntu with apt; anything else gets the project's own install link). Checks, each in its own function:
- `claude`, and that this folder is trusted (reuse the trust check `swarm.sh` already has).
- `herdr` on PATH, its version against the one swarm-dev needs, and whether this shell is inside herdr.
- `gh` on PATH and `gh auth status`.
- `git` and a GitHub `origin`.
- `python3` at the version bin/lib needs, `sha256sum` or `shasum`, and bash.
- `codex`, only when the project's `codex` setting is `on`.
- The swarm binary fetch (`swarm.sh version`'s check), and the Claude Code allow rule for `swarm.sh merge` under `merge = agent`.

It exits 0 when every required check is `ok`, and 1 otherwise. An optional check (codex with `codex = off`) never fails it. It installs nothing itself, and never changes Claude Code's settings or trust.

Find herdr's real install command from herdr's own docs; do not guess one.

README.md § Getting started gets one short step before the plugin install: install herdr, gh and codex, then run `swarm.sh doctor` once the plugin is in. `/swarm-dev:swarm` runs doctor before `init` and stops on its first `missing:` line.

The user set it ready on 2026-12-06, for the next release.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). `swarm.sh doctor` is a binary entry: cmd/swarm/doctor.go, with a marker in bin/ported/. The checks' rules (what is required, which install line fits the OS) live in internal/doctor, a rules package that is given what each probe found. The probes (a program on PATH, a version, `gh auth status`) run in cmd/swarm through the adapters, each start under a deadline as AGENTS.md's layer checks require. The trust check reuses internal/trust.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- In a stand-in machine where a check's program is missing (stubs on PATH), doctor prints that check's `missing:` line with its install command and exits 1. With all present, every line is `ok` and it exits 0. This is in tests/doctor_test.sh, one case per check.
- With `codex = off` and no codex on PATH, doctor exits 0 and prints codex as not needed.
- doctor writes nothing: the stand-in home and project are unchanged after a run.
- README.md tells a new starter to install herdr, gh and codex, and to run `swarm.sh doctor`, in that order.
- Each case fails when its check is removed (proved on a worktree copy, as AGENTS.md says).
