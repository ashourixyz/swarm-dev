---
kind: code
status: blocked
epic: after-ports-gh-api
risk: high
depends_on: [gh-api-decide]
needs: "gh-api-decide: the user's agreed `gh_api: kept`, and gh-api-weigh's rule for `auto` with its margin, in docs/reference-models.md § The swarm's GitHub reads"
touches: ["bin/settings/345-gh_api", "internal/ghrate/ghrate.go:Loop", "internal/ghrate/ghrate.go:GraphQLDue", "internal/ghrate/ghrate.go:REST", "internal/ghrate/ghrate_test.go:gh_api cases", "cmd/swarm/merge_checks.go:head read loop", "cmd/swarm/watch.go:poll loop", "cmd/swarm/wait_pr.go:poll loop", "tests/config_test.sh:gh_api", "docs/reference-models.md:settings: the gh_api entry", "docs/method.md:configuring a project: the gh_api line", "AGENTS.md:Levers: gh_api", "README.md:Levers: gh_api", "scripts/allow/stage-<n>/gh-api-setting.md"]
estimate_lines: 260
easy: false
---

# Add the gh_api setting, off (graphql), and let the three poll loops follow it

Needs gh-api-decide: the user agreed `gh_api: kept`, and gh-api-weigh wrote `auto`'s rule, its margin included, in docs/reference-models.md § The swarm's GitHub reads.

It is `risk: high`, and it is on the carve-out list (HLD:474). GraphQLDue is the switch in every poll loop and in merge's head-read Due (cmd/swarm/merge_checks.go:98), so a slip in its `""` branch changes the loop and merge decisions. The user's go of 2026-12-13 covers it (the epic's Your part), and the plan's board PR lists it.

The setting:
- Add bin/settings/345-gh_api: `default: graphql`, and `check: one of graphql rest auto` in bin/settings/050-merge's form, with its row.

In internal/ghrate:
- Give Loop a field API (the setting's value, with "" meaning graphql) and a method REST.
- GraphQLDue honours `graphql` and `""` exactly as today.
- Under `rest`, GraphQLDue is false with no stderr line, and REST is true.
- Under `auto`, it uses GraphQL while GraphQL's share of its limit left in .swarm/gh-rate is at least REST's by the weighing's margin, and GraphQL is not nearly spent (ghrate.go:229-246). Otherwise it uses REST. A tie, or a missing or reset line, counts by the weighing's rule.
- `auto` reads only .swarm/gh-rate, so no gh call is added to any calls stream.

cmd/swarm reads the key through a named constant, as watch_poll's `watchPollKey` does, never a bare string.

Wire the three loops that already have both forms to read the setting into Loop.API: merge's head read (cmd/swarm/merge_checks.go:95), watch (watch.go:384) and wait-pr (wait_pr.go:115). With the default `graphql`, every loop reads as today.

Docs:
- the `gh_api` entry in docs/reference-models.md § Settings, after `patch_batch`. It says what each value does, that only those three loops follow it, and that a read with no REST form stays GraphQL.
- a line in docs/method.md § Configuring a project, after `patch_batch`'s
- a Levers line in AGENTS.md and in README.md (Speed, after `watch_poll`)

The diff run's config fixtures print one more key, so add scripts/allow/stage-<n>/gh-api-setting.md naming those lines, with n read from scripts/stage-from.txt at build time. watch_poll's PR #1822 did the same.

**Done when:**
- tests/config_test.sh: `gh_api` ships at `graphql`, `gh_api = rest` and `gh_api = auto` are read, and `gh_api = both` is refused, naming the file and line.
- internal/ghrate Go tests cover GraphQLDue and REST for each of "", graphql, rest and auto, over these cases:
  - no file
  - both budgets full
  - REST's share lower
  - GraphQL's share lower by less than the margin, and by more
  - GraphQL nearly spent
  - a line whose reset has passed

  "" and graphql give today's answers and stderr lines in every case. The PR's test table gives the expected (GraphQLDue, REST) pair for each case, quoting the weighing's rule for a tie, a missing line and a reset that has passed. REST never writes to stderr, and never sets the loop's said-once flag.
- A Go test for each of the three loops shows that, with the setting at `rest`, the loop takes its REST form, and with it unset, the loop is unchanged.
- Each new test goes red with its rule broken, proved in a worktree copy without .git. The PR quotes the FAIL lines.
- tests/port_swarm_names_test.sh and tests/doc_check_test.sh pass, and the PR says whether docs/port needs a row for the key.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass, and the diff run passes with the allow entry.
