---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [base-port, flowq-py-time-text, foundation-exit, port-next]
needs: base-port: internal/base.RepoDir. flowq-py-time-text: internal/pyfmt FromISO and Timestamp.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/run.go, internal/prqueue/run_test.go, internal/prqueue/repos.go, internal/prqueue/repos_test.go, internal/prqueue/testdata/repos/]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the run's memory handed back to bash, a repo's owner/name and the open story PRs

Needs base-port (internal/base.RepoDir) and flowq-py-time-text (internal/pyfmt FromISO and Timestamp). The run's memory stays in bash's variables: LEAD_REPOS, LEAD_PRS_FAILS, LEAD_BASE_OF and LEAD_BASE_FAILS. run.go reads the four from stdin, in the line formats bash keeps them, split by one separator byte, and prints them back the same way after the entry's own output. No file is added under the project, so the differential's files stream does not change, and a _fix-main run, whose bash starts with empty variables (bin/lib/lifecycle.sh:4190), starts with an empty memory as today. repos.go, rule for rule from bin/lib/lifecycle.sh:3254-3321: Nwo (the memory's entry, else origin through iface.Repo and gh repo view within LEAD_PRS_WAIT; 0, 1 when gh fails or answers no owner/repo, 2 for no clone or origin), OpenStoryPRs (the stories' repo: names as the awk cleans and sorts them, one gh pr list --limit 1000 per owner/repo within the wait, the `=`, `+` and `-` rows, the story/ prefix, no fork, the rollup's green rule, createdAt to epoch seconds through pyfmt.FromISO and Timestamp, the one copy), and the warning after LEAD_PRS_WARN_AFTER failed passes on stderr. Both numbers are parameters: bash keeps their defaults. Every gh call has the same arguments, in the same order, as the bash makes it, since the differential run compares the calls (tests/diff_run.sh:126-129). Go testdata records the bash's rows.

**Done when:**
- (1) Go tests with fakes: a cached name, rc 1 and 2, a second story of a failed repo, a fork PR, a rollup with only a StatusContext (not green), a pending check run, UNKNOWN mergeable, the third failed pass's warning once, a createdAt with a +05:30 offset and a fraction giving the integer epoch Python gives, a malformed createdAt failing the repo as Python's exception does, and the memory read and printed back byte for byte, an empty memory included. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
