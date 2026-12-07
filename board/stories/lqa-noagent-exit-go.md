---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [next-story-reads-go, foundation-exit, port-lead-queue-prs]
needs: next-story-reads-go: boardstate.StoryPRs, the one Go copy of story_prs; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/noagent/exit.go, internal/noagent/exit_test.go, internal/noagent/procs.go, internal/noagent/procs_test.go, internal/noagent/testdata/exit/]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: the no-agent exit, the user's-to-merge and merge-grant checks, the busy matchers and the step-up marker readers

Needs next-story-reads-go: boardstate.StoryPRs, the one Go copy of story_prs. exit.go and procs.go in internal/noagent, rule for rule from bin/lib/lifecycle.sh: no_agent_exit (:5117-5141, every exit text), no_agent_theirs (:5100-5115), no_agent_granted (:5143-5148), review_brief_url (:4914-4920), no_review_pr (:4922-4935), no_agent_busy (:4839-4866), resend_busy (:5340-5361, its wait mode too), step_up_running and step_up_closed (:5282-5320). Story fields through internal/frontmatter's Reader. builder_model, the worktree check, review_pass, the repo's origin, money_walk and the HLD's grants come in as funcs. pr_held is one func over a story's PR URLs that gives each one's reason or none; lqa-noagent-switch fills it from lqa-arms' pr-held kind, so a story that cannot be read still holds the PR. NO_AGENT_ASKS is a value: bin/lib/lifecycle.sh:4778 stays its one copy, which tell-switch extends. A ps list is bytes the caller passes; no command line is ever printed. The pid check is Store.Alive. These files build without doc.go. Unexported names start with exit or procs. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: a ready story with a builder and worktree, with held_by:, with no worktree; a review story with one passing PR, two PRs and none; a costs money story; a PR held through another story's costs: money and through a story that cannot be read (pr_held's fail-closed reason), both the user's; a grant and none; a tell pending, a wait-pr on a PR, a merge on a PR; resend_busy for a builder, review-<x>, conduct-<x>, --backlog, a conductor during next, and its wait mode; a marker with a live step-up pid, a dead one, none, and a closed line. (2) On a worktree copy without .git it goes red when the merge --head exit takes a 39-hex head, when resend_busy's name cut ignores AGENT_NAME_MAX, when a gone marker counts as not running, and when a pr_held reason is ignored; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
