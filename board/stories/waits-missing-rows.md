---
kind: code
status: ready
epic: waits-list
depends_on: []
touches: [internal/statusagents/logins.go, internal/statusagents/logins_test.go, internal/statusagents/statusagents.go:shownState, internal/sessions/sessions.go:LoginExpired, internal/next/waitboardpr.go, internal/next/waitboardpr_test.go, cmd/swarm/status.go:waiting, cmd/swarm/status.go:rows, cmd/swarm/status_waits_test.go, "docs/reference-building.md:swarm.sh status"]
estimate_lines: 300
easy: false
---

# status lists an expired login and an open board PR under Waiting on you

Waiting on you leaves out two kinds of wait. An agent stopped on an expired login shows only in the Agents section (internal/statusagents/statusagents.go:57,234). Under `merge = human` a board PR (an epic's scope or Finish PR, a drop) or a release PR shows nowhere, though commands/swarm.md:822, :830 and :945 send the user to this section for it.

- statusagents.Logins gives the agents the Agents section calls auth, as data: agent, pane, and the time of the log entry that failed. It reads no pane. sessions.LoginExpired keeps its answer, and a form beside it gives the time too.
- Row: `login: <agent>, its login expired, exit: <exit>`. The exit is the one `wait --lead` gives its `prompt: <agent> (login)` line for that provider, from the same code: `/login` in the agent's pane, or on Bedrock and Foundry a fresh session, since `/login` renews nothing there and a resumed one keeps the dead token. It names the login that is needed, never a value from it. login-check adds its own item to the same rows later.
- When `claude agents` could not be read, say `login: not checked: <why>`, not nothing. Outside herdr status already says agents are not checked.
- Board and release PRs under `merge = human`: a worktree of this repo on a board/* or release/v* branch whose origin ref is there, so its PR was pushed. Two local git reads and no gh. Leave out board/plan-<hld>, board/finish-<hld> and board/stage-v* that WaitingOnUser already lists.
- Row: `board PR open: <branch>, <link>`, the link GitHub's own search for that branch (`/pulls?q=is:open+head:<branch>`), built from origin. waits-ready finds the PR's URL.
- Add both in cmd/swarm/status.go's waiting, never in WaitingOnUser: next's gate and the lead queue read that.
- Docs: one line for each row under `swarm.sh status` in docs/reference-building.md.
- Who merges decides the row, not the setting alone. Leave out a PR whose HLD grants its merge or release (`swarm.sh grants` lists it), since it is the swarm's. Under `merge = agent` list a board or release PR whose last `merge` line in events.tsv is `held:`, as one that costs money is; that line has its URL.

**Done when:**

- A test in cmd/swarm: an idle agent whose log ends on a failed login has a login: row under Waiting on you, and none once its log goes on. Drop the Logins call and it goes red.
- A test: the same agent on Bedrock has a row that names a fresh session and never `/login`. Give every provider one exit and it goes red.
- A test: Logins and the Agents section agree over a busy, an idle, an expired and a retired agent, and Logins makes no pane read.
- A test: a claude read that fails gives `login: not checked`, and the section does not say `nothing`.
- A test on a real temp repo: under `merge = human` a pushed board branch in a worktree has a row, and an unpushed one, one with no worktree and one WaitingOnUser lists have none. Skip the origin-ref check and it goes red.
- A test: under `merge = agent` a board PR has no row until its `merge` line says `held:`, and under `merge = human` one with a grant has none. Judge by the setting alone and it goes red. next and the lead queue print what they did before.
