---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/settings/codex_web, bin/lib/agents.sh:codex pane start, AGENTS.md:Levers, docs/method.md:codex_web, docs/reference-models.md:codex_web, tests/codex_test.sh:pane start]
estimate_lines: 160
easy: false
---

# A codex agent started in a pane never stops on an approval prompt, and searches the web unless its provider cannot

https://github.com/ashourixyz/swarm-dev/issues/1388 (comment of 2026-12-07): on 0.39.0 with codex-cli 0.169.0, a planning swarm's `codex` reviewer stopped twice on an approval prompt for `git fetch`, and `swarm.sh wait` reported it `blocked` until the user closed it. https://github.com/ashourixyz/swarm-dev/pull/1379 gave `CODEX_SAFE_ARGS` (bin/swarm.sh:1293) to `codex exec review` only. The pane codex that `swarm.sh agent ... codex <brief>` starts (bin/lib/agents.sh:797) gets the sandbox and trust overrides but no approval policy, so its first command that needs the network asks.

The user asked on 2026-12-06 to let codex search the web without a grant each time, with the shell's network kept off, and on 2026-12-07 asked for search on in this fix. codex-web-search found that `codex exec review` cannot search (codex turns it off in a review) and was dropped (https://github.com/ashourixyz/swarm-dev/pull/1435); the pane codex is not a review, so it can. On a codex whose provider is Bedrock, a turn with search on fails outright (`web search is not supported for this request`), as on the lead's Mac.

The fix:
- The pane codex starts with `approval_policy="never"`, keeping its own `-s` sandbox (read-only, or workspace-write on its output folder) and the shell's network off. A command that needs approval then fails inside the sandbox and the reviewer carries on.
- A new setting `codex_web = live | off` (bin/settings/<NNN>-codex_web, default `live`) sets the pane codex's `web_search`. With `live`, search is on, except when codex's provider is Bedrock: then it starts with `web_search="disabled"` and the agent start prints one line saying search is off because the provider cannot run it. The provider is codex's own `model_provider` (a `-c` override, then `~/.codex/config.toml`'s top-level key); read only that key, never another line of the file. `off` turns search off everywhere. `codex exec review` is unchanged.
- The setting goes in AGENTS.md's Levers under Cost, one line: plan reviews can look things up, for more tokens and an outside call; off by itself where the provider cannot search.

This is a small fix to bash not yet ported; start-agent-go (port-agent-starts) carries it into Go, and the PR says so. Check the codex CLI's own docs for each flag; do not guess them.

**Done when:**
- tests/codex_test.sh's pane-start case, with a herdr stub that logs its arguments, shows `approval_policy="never"` with the `-s` sandbox kept, for both the read-only and the output-folder starts.
- With `codex_web` unset or `live` and a stub codex config whose `model_provider` is not bedrock, the start shows `web_search="live"`; with `model_provider = "bedrock"` it shows `web_search="disabled"` and the one line; with `off` it shows `"disabled"` and no line.
- One real pane codex start on the lead's Mac (Bedrock) runs a plan brief to the end with no prompt, quoted in the PR.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
