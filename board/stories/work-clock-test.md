---
kind: code
status: blocked
epic: work-list
depends_on: [work-command]
needs: "work-command: the `swarm.sh work` entry in cmd/swarm/work.go and its printed last movement."
touches: ["cmd/swarm/moved_work_clock_test.go", "cmd/swarm/testdata/work_clock"]
estimate_lines: 450
---

# Test that no swarm.sh command an agent runs moves a story's last movement

Needs from work-command:
`swarm.sh work`, whose printed last movement this test reads before and after each command.
Test only.
Add cmd/swarm/moved_work_clock_test.go: a fixture project with story s (a worktree, an open PR, a builder and a review agent, all stubs) and a folder, cmd/swarm/testdata/work_clock/, with one small file for every entry in the binary's table that is no fixture, since no list of what an agent may run exists.
A folder keeps two stories that add a command from editing one list.
A row gives the arguments that make the command act on s, and either 'unchanged' or the counted event it makes: a merge, a finished review, or a board commit.
A row may say that an agent is refused instead, and the test then checks the refusal.
Run each through the built binary with an agent's environment, in a fresh copy of the fixture.
Compare the printed UTC time and event, never the relative age, which changes by itself.
If a command turns out to move the clock and is not on the list, fix nothing here: report it to the conductor, as the rule is work-last-movement's.
This is test code and its rows alone, so it may run past 300 lines: split into two PRs, the second would only add rows.

**Done when:**

1. TestMovedWorkClock passes, with a row for every non-fixture entry; an entry with no row fails it by name, so a new command cannot be missed.
2. Each row proves that its command ran: a logged command must add its events.tsv line for s or its own target, a read-only one must exit with the code its row gives, and a row that ends in the usage exit fails.
3. Every row marked with an event does move the clock to that event, so the test cannot pass because the clock is stuck.
4. Three mutations each turn it red, and the PR quotes the FAIL lines: counting events.tsv lines by stall.SignTime, reading a PR's updatedAt (the gh stub moves it on each comment), and reading a new branch's tip without leaving out the base.
5. It uses at most 4 CPUs and the PR gives its run time.
