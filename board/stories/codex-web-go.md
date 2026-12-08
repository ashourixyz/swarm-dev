---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _codex-web registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexstart/web.go, internal/codexstart/web_test.go, internal/codexstart/args.go, internal/codexstart/args_test.go, cmd/swarm/codex_web.go, bin/ported/_codex-web, bin/lib/agents.sh:codex_web_search, bin/lib/agents.sh:codex_provider, bin/lib/agents.sh:codex_args, bin/readonly/_codex-web, tests/readonly/_codex-web, tests/diff_fixtures_codex_web.sh, tests/nopy_list.txt:codex_web line, scripts/test-map.tsv:internal/codexstart web row]
estimate_lines: 220
easy: false
---

# codex_provider, codex_web_search and codex_args' fixed flags run in Go, called from the bash

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _codex-web registers. The Go follow-up of codex-pane-no-prompt (https://github.com/ashourixyz/swarm-dev/pull/1509, merged in bash). codex_provider (bin/lib/agents.sh:900-915) reads the top-level model_provider key of codex's config.toml. codex_web_search (:883-899) turns codex_web (bin/settings/185-codex_web) and that provider into the web_search value a pane codex starts with: off is disabled, live is live unless the provider is Bedrock (`bedrock` or `amazon-bedrock`). #1509 also set codex_args' fixed flags (approval never, no update check, hooks off); they move too, so none of #1509's logic stays in bash. New files in internal/codexstart (codex-start-go, port-agent-starts, adds the rest of the package): web.go has Provider(config text), which reads only top-level keys before any [table], and WebSearch(setting, provider); args.go has Args(web), the flags in codex_args' order. Entry `_codex-web` in cmd/swarm/codex_web.go reads config.toml through the store at the path the bash reads, and prints the web value then the flags, one a line; marker bin/ported/_codex-web. codex_web_search and codex_args run it, and codex_provider goes. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_codex-web and tests/readonly/_codex-web. No behaviour changes. The PR names start-agent-go as the story that moves agent_cmd's caller to Go. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/codexstart/ passes with cases: no config file; a top-level model_provider of bedrock, amazon-bedrock and openai; a model_provider only inside a [profiles] table; codex_web off; codex_web live; and Args' flags in order for each web value. (2) tests/diff_fixtures_codex_web.sh starts a pane codex through a herdr stub on each of those configs and records its command line; tests/diff_run.sh --base <base> is clean on them. (3) tests/nopy_list.txt gains a codex_web line naming each program codex_provider and codex_args started on main (the PR lists them), and tests/nopy_test.sh passes. (4) tests/events_test.sh passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
