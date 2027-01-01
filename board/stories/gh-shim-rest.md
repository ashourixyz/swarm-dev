---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [gh-api-setting, gh-rest-forms, wait-github]
needs: gh-api-setting (gh_api and the form rule), gh-rest-forms (internal/ghrest), wait-github (the refusal test and .swarm/gh-graphql-spent)
touches: ["cmd/ghshim/shim/shim.go:ghShim and ghShimCall", cmd/ghshim/shim/shim_test.go, "internal/ghrate/form.go:the mark", internal/ghenv/ghenv.go, "cmd/swarm/main_gh_env.go:the gh_api value", docs/port/swarm-names.tsv, "internal/handover/copy.go:the GraphQL mark", "docs/reference-logs.md:gh_calls"]
estimate_lines: 300
easy: false
risk: high
---

# The gh shim runs a read by REST when gh_api says so, or when GraphQL refuses it

Needs from gh-api-setting: the `gh_api` setting and ghrate's rule for which form to use. Needs from gh-rest-forms: internal/ghrest, which gives a read's REST arguments or "not known". Needs from wait-github: ghrate's test of a spent budget, and `.swarm/gh-graphql-spent`.

Every gh call of swarm.sh and of its agents goes through cmd/ghshim/shim/shim.go, so one change there covers the single-call sites (about 68 by the survey) and what an agent types itself. Most tests stub gh without the shim. Those that put the shim in front of their stub do see this change: cmd/swarm tests that set SWARMDEV_HOME to the checkout (moved_wait_pr_test.go:260, moved_agents_test.go:138, moved_merge_base_merge_test.go:450). Run them, and name in the PR each one that changed.

- internal/ghenv sets `SWARM_GH_API` to the project's `gh_api`. Agents get it by the SWARM_ prefix when they start. Unset is `graphql`. The budget file and the mark sit in the folder of SWARM_GH_LOG's file. With SWARM_GH_LOG unset, the shim runs exactly as today and reads and writes neither.
- One order, and each form runs at most once for a read. The rule picks the first form. If it exits non-zero, a REST try goes on to the original call, and a GraphQL try goes on to REST only when the budget is spent. Exit 0 prints that form's answer. When both fail, print the original call's stderr and exit code.
- When GraphQL refuses a read for a spent budget, write wait-github's 5-minute mark, with no extra gh call, since callers bound the whole read (20 s in internal/leadwait/poll.go:27). This holds in all three modes. A secondary limit is no spent budget: give gh's error as today.
- A signal is final. When INT, TERM or HUP ends the REST try, the GraphQL try or the fallback, the shim ends with that status, as it does today (shim.go:242), and starts no other gh.
- ghrate's rule reads the mark first: until its time, GraphQL counts as spent, whatever .swarm/gh-rate says, since `gh api rate_limit` can show room while GraphQL refuses. A mark over 61 minutes ahead is no mark. There is no timed refresh of the budgets.
- A read that names no repo gets it from the folder: pass ghrest the one github.com repo that every git remote names. With no remote, a remote on another host, an ssh alias, or two repos among the remotes, pass none, so the call runs as today.
- A REST answer's rate headers update .swarm/gh-rate's REST line, as a conditional read's do (shim.go:158-160), so `auto` sees what these reads spend. With SWARM_GH_ETAG set, the REST form goes through the shim's own conditional path.
- A call ghrest does not know runs exactly as today: writes, `gh api`, `--web` and the rest.
- Each gh run logs its own line under the arguments that ran, so a REST read counts as `api repos/...` and `rest` in `flow`'s gh_calls.
- The shim prints nothing itself. Hold back stdout and stderr of both tries, in memory, and print only the chosen form's: a read that fell back leaves stderr empty, since callers read the two streams together (shim.go:80). Write no answer to a file, since a PR's body can be private.
- Docs: docs/reference-logs.md's gh_calls paragraphs. Add the new SWARM_ name's row to docs/port/swarm-names.tsv, and the mark to internal/handover/copy.go.

**Done when:**

- Shim tests with a stub gh: `rest` turns `pr view 7 --json state` into one `api repos/...` call and prints the same bytes as GraphQL's; a failed REST call runs the original and gives its stderr and exit code. Ignore the mode and it goes red.
- A stub that refuses GraphQL with gh's rate-limit error: `pr view` exits 0 with the REST answer, an empty stderr and two gh calls in all, the mark is 5 minutes ahead, and a second `pr view` makes one call, by REST. Remove the retry, let the refusal through to stderr, or have the rule ignore the mark, and it goes red.
- `gh pr merge`, `gh pr ready`, `gh api graphql` and a read with an unknown field each reach the stub with their arguments unchanged in all three modes. Rewrite one and it goes red.
- A rewritten read's log line names `api repos/<owner>/<repo>/pulls/:id` and the budget `rest`. Log the caller's arguments and it goes red.
- A test sends TERM during the REST try, and during the GraphQL try: the shim ends with the signal's status, and the stub sees no later call. Let a signal count as a failed try and it goes red.
- A test with both forms failing, once with each picked first: two gh calls, and the original call's stderr and exit code. Let the fallbacks call each other and it goes red.
- A test in a folder whose origin is on another host, in one with two repos among its remotes, and in one with none: `pr view 7` and `repo view` reach the stub unchanged. Use gh's placeholder and it goes red.
- A secondary-limit error reaches the caller as today, with no mark and no second call.
- After a REST read, gh-rate's REST line holds that answer's numbers. In `auto` with REST under 2% and GraphQL with room, the next read is GraphQL's.
- With SWARM_GH_LOG unset, `pr view` makes one unchanged call and writes no file in the working folder.
