---
kind: code
status: ready
touches: [bin/settings/codex_web, bin/lib/build.sh:codex review, AGENTS.md:Levers, docs/method.md:codex_web, tests/codex_test.sh:web search]
estimate_lines: 140
easy: false
---

# A codex_web setting lets codex reviews search the web, with the shell's network kept off

Since v0.38.0 (https://github.com/ashourixyz/swarm-dev/pull/1379), codex reviews run with approvals, network and web search off, so they never stop on a prompt. They also cannot look anything up, such as a library's docs or an upstream file (https://github.com/ashourixyz/swarm-dev/issues/1388). The user asked on 2026-12-06 to let codex do this without a grant each time. They chose web search over shell network access, since open network access in the sandbox would let a planted command send a private repo's code out.

Add `codex_web = off | search`, default `off`. With `search`, every codex review the swarm starts (the builder's codex-review, plan reviews, the fallback) gets the codex CLI's web search, still with no approval prompts. The shell's network stays off in every mode. Check the codex CLI's own flags and docs for how web search and the network sandbox combine; do not guess them. If search cannot run with the shell network off, stop and say so in the PR, rather than turning the network on.

The setting goes in AGENTS.md's **Levers** under Cost, one line: better-informed reviews, for more tokens and a call to an outside service.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule).

**Done when:**
- With `codex_web = search`, the codex call carries web search on, approvals never and the network off; with `off` or no line, it is as v0.38.0 has it. This is in tests/codex_test.sh, with a stand-in codex that records its arguments.
- The PR body shows one real codex review with search on that looked something up and finished with no prompt.
- The setting is its own file under bin/settings/ and in docs/method.md's settings table, and AGENTS.md's Levers has its line.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
