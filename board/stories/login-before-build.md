---
kind: code
status: ready
epic: login-check
depends_on: []
touches: [internal/logins/logins.go, internal/logins/logins_test.go, "internal/story/build.go:the login step", "internal/story/build_test.go:the login step", "cmd/swarm/story.go:the build's steps", cmd/swarm/story_logins.go, cmd/swarm/story_logins_test.go, internal/iface/iface.go:AgentRunner, "internal/adapter/herdr/versions.go:the login read", "internal/brief/conduct.go:a login refusal", "docs/reference-building.md:the login check", "docs/running.md:an expired login"]
estimate_lines: 290
easy: false
---

# swarm.sh story starts no build while a login its agent needs has expired

Nothing checks a login before a build starts today: an agent starts, stops on it, and only then is it found.

- New step in story.Build, after `load` and before anything is made, in both the plain and the `--strict` form. It checks gh, and the Claude login of a session that runs on a Claude login. On Bedrock, Foundry or Vertex it checks gh alone.
- gh: `gh api --hostname github.com --include rate_limit`, in the environment an agent gets (internal/agentenv), since a token in the lead's shell alone does not reach an agent. GitHub charges nothing for that read. Read its exit and the status on its first line alone: 200 is fine; 401, or exit 4 (gh has no login), is bad; anything else, such as offline, a 403 or a 5xx, was not checked. Tried on 2027-01-01 with a good login, a made-up token, no login and no network: 200, 401, exit 4, and exit 1 with no status. Do not use `gh auth status`: it exits 1 for all of these, and for another host's login.
- Claude: `claude auth status --json`, and read `loggedIn` alone. Only a `false` there is bad. Its exit code for a logged-out session is not known, so do not go by it. It asks no network, so a login the server has ended still passes: then the agent stops and the list's row names it, as now.
- Each read has a 10 s deadline. One that is cut, does not start or gives words the check cannot read is not checked. A login that was not checked never stops a build: say it on stderr in one line and go on.
- A bad login refuses the start: `<slug> was not started: the <gh|Claude> login has expired or is missing, exit: <gh auth login|/login>, then start it again`. It counts no attempt and makes no worktree, branch or pane.
- The refusal writes `.swarm/logins`, one line for each bad login: its name and since when. A second refusal keeps the first time. A start whose check passes takes that login's line out, and a check that could not run leaves it. Whole-file write by temp name and rename, under a lock taken as the project's other small files are.
- A conductor's brief gets a rule beside max_load's: on such a refusal start no other story, wait 5 minutes (`sleep 300`, in the background) and try the same story again, for as long as it takes. So the builds go on by themselves once the user has logged in.
- Print and keep no account name, no error text and no path that either command gives: only the login's name, and fine, bad or not checked. Read no token, no settings file and no expiry.
- Every test stubs gh and claude. Neither is run for real in a test, in this story or by you: their output names the user's account.
- Docs: docs/reference-building.md, and the expired login's place in docs/running.md.

**Done when:**

- A table test of the rules: fine, bad and not checked for each of gh giving 200, 401, 403, 500, exit 4 and exit 1 with no status, a cut read, and a claude that answers `loggedIn` true, false, nothing and no JSON. Take any failed read as an expired login and it goes red.
- A test through `swarm.sh story`: with a gh stub that gives 401, no worktree, branch, pane or attempt is made, the line names the login, and `.swarm/logins` has one row. Move the step after the worktree and it goes red.
- A test: a refusal, a second one 5 minutes later and then a pass give one row with the first time and then none. A read that is cut between them keeps the row. Drop the keep of the first time and it goes red.
- A test: GH_TOKEN set in the lead's environment is not in the gh stub's. Pass the environment whole and it goes red.
- A test: on Bedrock claude is never started. Drop the provider's check and it goes red.
- A test: a stub that prints a made-up account name leaves that name in no output and no file. Print the stub's words and it goes red.
- A brief test holds the conductor's rule.
