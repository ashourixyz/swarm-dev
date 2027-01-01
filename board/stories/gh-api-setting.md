---
kind: code
status: ready
epic: gh-api-switch
depends_on: []
touches: [bin/settings/355-gh_api, internal/ghrate/form.go, "internal/ghrate/ghrate.go:Loop, GraphQLDue and Backoff", "internal/config/testdata/golden/no-file:gh_api", "internal/config/testdata/edge-every-key:gh_api", "internal/config/testdata/golden/edge-every-key:gh_api", "cmd/swarm/watch.go:the budget loop", "cmd/swarm/wait_pr.go:the budget loop", "cmd/swarm/merge_checks.go:headCheck", "docs/reference-models.md:Settings gh_api", "docs/method.md:gh_api", "docs/reference-lead.md:The poll loops slow down"]
estimate_lines: 280
easy: false
---

# gh_api chooses GraphQL or REST for the three poll loops

Add the setting `gh_api`: `auto`, `graphql` or `rest`. The default here is `graphql`, which is what the loops do today: GraphQL, and REST once GraphQL is nearly spent. The epic's last story turns the default to `auto`.

- One rule in internal/ghrate/form.go: given the mode, the form used last and .swarm/gh-rate's two lines, it gives GraphQL or REST. `File` gets a method that reads the file and applies it. The shim and the open-PR reads call that method later, so it takes no Loop.
- `auto` is docs/reference-models.md § If the setting is kept: auto's rule. GraphQL under 2% reads by REST. Else REST is never chosen under 2%. Else the form changes only at a 10-point gap, and a tie keeps the form in use; with no last form that is GraphQL. A missing line, or one past its reset, counts as 100%.
- `graphql` and `rest` are preferences: with the chosen budget under 2% and its reset ahead, use the other one. When both are under 2%, read by REST, as today.
- `Loop` holds the mode and its last form. `GraphQLDue` (internal/ghrate/ghrate.go:232) asks the rule. It says once, with the reset time, that a preferred budget is spent, for `rest` as it does for GraphQL now. A change of form in `auto` because the other has more room says nothing. Only a loop keeps a last form: a single read (the shim's, the open-PR helper's) starts from GraphQL each time, since one read cannot flip.
- `Backoff` (ghrate.go:186) judges the budget the next poll will spend, so under `rest` with REST spent the loop polls by GraphQL and does not wait for REST's reset. `Backoff(ViaLead)`, which wait --lead calls (internal/leadwait/loop.go:150), judges REST alone today (ghrate.go:195-198): with a usable GraphQL budget it must not sleep until REST's reset.
- Pass the setting at the three loops: cmd/swarm/watch.go:416, cmd/swarm/wait_pr.go:115 and cmd/swarm/merge_checks.go:111. Both forms of each read are in use today, so no check changes. Leave wait --lead's loop alone: it chooses no form (cmd/swarm/lead_wait.go:250), and wait-lead-idle-timeout edits that file.
- Docs: `gh_api` in docs/reference-models.md § Settings and docs/method.md § Configuring a project, and the poll-loop lines at docs/reference-lead.md:590-613. README.md, AGENTS.md and § The swarm's GitHub reads are the last story's.

**Done when:**

- A table test over the rule: each mode, a 9-point and a 10-point gap in both directions, each budget under 2%, both under 2%, a passed reset and a missing line. Change the margin to 0, or put the margin before the 2% rule, and it goes red.
- A test runs one loop in `auto` over five polls with shares that swing by 5 points: one form throughout. Drop the kept last form and it goes red.
- A test for each of watch, wait-pr and merge's head check with `rest` and both budgets full: no `api graphql` call. Unwire the mode at any one of them and its case goes red.
- A test: `rest` with REST spent reads by GraphQL, says so once over three polls with the reset time, and does not sleep to REST's reset. Leave Backoff as it is and it goes red.
- With no `gh_api` line in the config, the existing watch, wait-pr and merge tests pass unchanged.
- A test for `Backoff(ViaLead)`: REST spent and GraphQL with room gives no sleep to REST's reset, and both spent gives the sooner reset. Restore the old rule and it goes red.
