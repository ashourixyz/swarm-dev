---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [gh-api-setting, gh-rest-forms, wait-github]
needs: gh-api-setting (gh_api and the form rule), gh-rest-forms (internal/ghrest), wait-github (the refusal test and .swarm/gh-graphql-spent)
touches: ["cmd/ghshim/shim/shim.go:ghShim and ghShimCall", cmd/ghshim/shim/shim_test.go, "internal/ghrate/form.go:the mark", internal/ghenv/ghenv.go, "cmd/swarm/main_gh_env.go:the gh_api value", "cmd/swarm/main.go:the end of a run", docs/port/swarm-names.tsv, "internal/handover/copy.go:the top-level records", "docs/reference-logs.md:gh_calls"]
estimate_lines: 300
easy: false
risk: high
---

# The gh shim runs a read by REST when gh_api says so, or when GraphQL refuses it

Needs from gh-api-setting: the `gh_api` setting and ghrate's rule for which form to use. Needs from gh-rest-forms: internal/ghrest, which gives a read's REST arguments or "not known". Needs from wait-github: ghrate's test of a rate-limit refusal, and `.swarm/gh-graphql-spent`.

Every gh call of swarm.sh and of its agents goes through cmd/ghshim/shim/shim.go, so one change there covers the single-call sites (about 68 by the survey) and what an agent types itself. The 150 test files that stub gh by its arguments do not go through it.

- internal/ghenv sets `SWARM_GH_API` to the project's `gh_api`. Agents get it by the SWARM_ prefix when they start. Unset is `graphql`. The budget file is SWARM_GH_RATE's, else gh-rate beside SWARM_GH_LOG's file.
- A read ghrest knows, when the rule says REST: run the REST form with its output held back. Exit 0 prints it. Any other exit drops it and runs the original call, so a caller sees gh's own words for an error.
- The same read by GraphQL, refused by the rate limit: write the mark as wait-github does, and run the REST form. If that fails too, print the first refusal and its exit code. This holds in all three modes.
- A signal is final. When INT, TERM or HUP ends the REST try, the GraphQL try or the fallback, the shim ends with that status, as it does today (shim.go:242), and starts no other gh.
- ghrate's rule reads the mark first: until its time, GraphQL counts as spent, whatever .swarm/gh-rate says, since `gh api rate_limit` can show room while GraphQL refuses. There is no timed refresh of the budgets: a refused read costs one call and falls back at once.
- A call ghrest does not know runs exactly as today: writes, `gh api`, `--web` and the rest.
- Each gh run logs its own line under the arguments that ran, so a REST read counts as `api repos/...` and `rest` in `flow`'s gh_calls.
- The shim prints nothing itself: callers read stdout and stderr together (shim.go:80). swarm.sh says once per reset on stderr, as a command ends, `swarm: GitHub's GraphQL budget is spent until <time>, so reads go by REST until then`. It reads the mark, and keeps the reset last said in .swarm/gh-switched.
- Docs: docs/reference-logs.md's gh_calls paragraphs. Add the new SWARM_ name's row to docs/port/swarm-names.tsv, and the new .swarm files to internal/handover/copy.go.

**Done when:**

- Shim tests with a stub gh: `rest` turns `pr view 7 --json state` into one `api repos/...` call and prints the same bytes as GraphQL's; a failed REST call runs the original and gives its stderr and exit code. Ignore the mode and it goes red.
- A stub that refuses GraphQL with gh's rate-limit error: `pr view` exits 0 with the REST answer and the mark holds the reset, and a second `pr view` goes straight to REST. Remove the retry, or have the rule ignore the mark, and it goes red.
- `gh pr merge`, `gh pr ready`, `gh api graphql` and a read with an unknown field each reach the stub with their arguments unchanged in all three modes. Rewrite one and it goes red.
- A rewritten read's log line names `api repos/<owner>/<repo>/pulls/:id` and the budget `rest`. Log the caller's arguments and it goes red.
- A test sends TERM during the REST try, and during the GraphQL try: the shim ends with the signal's status, and the stub sees no later call. Let a signal count as a failed try and it goes red.
- Two swarm.sh commands in one spent hour print the `swarm:` line once between them, and the shim itself prints nothing.
