---
kind: code
status: later
depends_on: [codex-pane-no-prompt]
touches: [bin/settings/codex_web, bin/lib/agents.sh:codex pane start, AGENTS.md:Levers, docs/method.md:codex_web, tests/codex_test.sh:pane web search]
estimate_lines: 120
easy: false
---

# A codex_web setting turns web search on for the codex agents the swarm starts in panes

The user asked on 2026-12-06 to let codex look things up on the web without a grant each time, and chose web search over shell network access. codex-web-search found it cannot work for `codex exec review` (codex turns search off inside a review) and was dropped (https://github.com/ashourixyz/swarm-dev/pull/1435). The pane codex that plans use is not a review, so search may work there, except where codex runs on Bedrock, which fails the whole turn with `web search is not supported for this request`. codex-pane-no-prompt starts the pane codex with web search off. The user chose on 2026-12-07 to ship that first and add this setting after.

Add `codex_web = off | live`, default `off`. With `live`, the pane codex starts with `web_search="live"` in place of `"disabled"`; `codex exec review` is unchanged. The shell's network stays off in every mode. Check the codex CLI's own docs for the flag; do not guess it. The setting goes in AGENTS.md's Levers under Cost, one line: better-informed plan reviews, for more tokens and an outside call, and it fails every codex turn on Bedrock.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule).

**Done when:**
- With `codex_web = live`, tests/codex_test.sh's pane start shows `web_search="live"`; with `off` or no setting it shows `"disabled"`.
- One real pane codex run with `live`, on a machine whose codex is not on Bedrock, looks something up, quoted in the PR; or the PR says no such machine was at hand.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
