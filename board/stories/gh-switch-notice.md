---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [gh-api-setting, wait-github]
needs: gh-api-setting (gh_api and the form rule), wait-github (.swarm/gh-graphql-spent and the function that finds its reset)
touches: ["cmd/swarm/main.go:the end of a run", internal/ghrate/notice.go, "internal/handover/copy.go:the notice file", "docs/reference-models.md:Settings gh_api, the notice"]
estimate_lines: 120
easy: false
---

# swarm.sh says once when reads have left the preferred GitHub budget, and until when

Needs from gh-api-setting: the `gh_api` setting and ghrate's rule. Needs from wait-github: `.swarm/gh-graphql-spent` and the function that finds its reset.

The gh shim prints nothing, since callers read its two streams together. So swarm.sh itself says that reads moved to the other budget.

- As a command ends, print on stderr, once per budget and reset: `GitHub's GraphQL budget is spent until <time>, so reads go by REST until then`, or the same for REST under `gh_api = rest`. In `auto`, say it for a spent budget only, never for a switch because the other has more room.
- GraphQL is spent when the mark is ahead, or when .swarm/gh-rate has it under 2% with its reset ahead. REST is spent by gh-rate alone.
- When the mark is still the shim's 5 minutes, find the real reset once with wait-github's function, and say that.
- Only the outermost swarm.sh says it, never a nested run (cmd/swarm/main.go:49), and never a run whose last line is `rate limited: ...`, which must stay last.
- The line does not start with `swarm: `, since a parent command takes a child's last such line as the reason it failed (cmd/swarm/bridge.go:223-234).
- Keep what was last said in .swarm/gh-switched, which a handover leaves behind. With no project, or when that file cannot be written, print nothing.

**Done when:**

- A test: two commands in one spent hour print the line once between them, and a third after a new reset prints it again. Drop the file and it goes red.
- A test for each of GraphQL spent by the mark, GraphQL spent by gh-rate, and REST spent under `rest`: each names its own reset.
- A test: a nested run prints nothing, and neither does a command that ends with `rate limited:`, whose line stays last. A parent whose child printed the notice still gives the child's own reason. Start the line with `swarm: ` and it goes red.
- With both budgets full, no command prints it or writes the file.
