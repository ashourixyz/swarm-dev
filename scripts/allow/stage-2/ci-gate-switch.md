---
story: ci-gate-switch
pr: 1600
kind: stage
---

# ci_gate's poll mode moves to the binary, and its case file runs in the differential run

The story moves every bash call of ci_gate and the poll cache to the binary, ports ci_gate's poll mode to Go, and deletes the two Python files.
swarm.sh's own output does not change: the wait-pr, review-agent, review, next and merge fixtures are clean.
The six ci_gate_cases body fixtures in tests/diff_fixtures_ci_gate.sh run this tree's case runner and case files on each tree's binary, never through swarm.sh.
Part 5 holds poll.cases, and the base tree's binary has no poll mode: it runs `_ci-gate poll` as its main mode, which refuses the arguments, so each of the 22 poll cases fails there and passes here.
The other five parts are the same on both trees.

Every fixture that reads CI through ci_gate places that read's gh calls in a new place.
On the base tree a python3 runs ci_gate, and only a bash parent counts as waiting on the gh shim it starts, so each call is a background step of its own, `[bash <tree>/bin/gh-shim/gh ...]`.
Here the binary runs it, and Linux's /proc shows it waiting on each gh it starts, so the same calls, in the same order, are on calls:fg.
So each such step stream loses its call, and calls:fg gains it: the merge, dropped-lines, go_paths and gate_release fixtures, and ci_gate_recheck and ci_gate_review_head.
The stderr of the two dropped_merge fixtures names a GraphQL answer with no budget in the Go's words, `'rateLimit'`, where the Python printed `KeyError('rateLimit')`.
The hunks are diff-run's own diffs from the PR's CI, on Linux: a run on macOS places these calls on calls:fg for both trees.

## ci_gate_cases_5_body stdout

```diff
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < test (success); ci/build (success)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 0
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a head judged green: the budget, the head fields, then the passes: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < test (failure) https://github.com/o/r/runs/11; deploy (error) https://ci.example/3; lint (in_progress)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 1
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a red check run and a red status come first, then what waits; EXPECTED is no status: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < test (queued); docs (pending)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 2
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a pending head prints what it waits on: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < no check runs
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 2
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: no rollup is no check runs, which waits: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < new (skipped); mid (neutral); old (success)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 0
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: check runs are judged newest first, by id, as REST lists them: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < test (success); ci/build (success)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 0
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits(last:\ 1)\ {\ nodes\ {\ commit\ {\ ...C\ }\ }\ }\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a first read (no head) judges the PR's last commit when it is the head and starts with want: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < abc1234def5678 CONFLICTING main OPEN 3 story/s
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 4
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits(last:\ 1)\ {\ nodes\ {\ commit\ {\ ...C\ }\ }\ }\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a first read of a conflicting PR judges nothing: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 4
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits(last:\ 1)\ {\ nodes\ {\ commit\ {\ ...C\ }\ }\ }\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a first read whose head does not start with want judges nothing: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 4
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ commits(last:\ 1)\ {\ nodes\ {\ commit\ {\ ...C\ }\ }\ }\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a first read whose last commit is not the head judges nothing: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < error 101 checks or check suites on abc1234, past one page
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: more checks than one page: the budget, then an error, and REST reads: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < error 101 checks or check suites on abc1234, past one page
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: more check suites than one page is read by REST too: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error GraphQL: API rate limit already exceeded for user ID 1.
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a rate limit: gh's last line, with no budget line: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error GraphQL: Could not resolve to a PullRequest with the number of 7. (repository.pullRequest)
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a GraphQL error names gh's last stderr line: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error gh exit 4
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a gh that fails and says nothing names its exit: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error unreadable GraphQL answer for #7
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a changed file count that is not an int is an answer poll cannot read: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error unreadable GraphQL answer for #7
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a head field with a space in it is an answer poll cannot read: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error unreadable GraphQL answer: 'rateLimit'
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: an answer with no budget is one poll cannot read: stdout, exit code, gh calls not as wanted (< want, > got)
-     1c1
-     < error unreadable GraphQL answer: not JSON as python3's json.loads reads it: expecting value at byte 0
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: an answer that is not JSON is one poll cannot read: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,4c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < .github/workflows/ci.yml (failure) https://github.com/o/r/actions/runs/31
-     < not waited on: docs.yml (its triggers could not be read)
-     ---
-     > error invalid literal for int() with base 10: '<root>/tmp/tmp.<tmp>/case.38/run/dir/memo'
-     1c1
-     < 1
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: with the memo, the expected workflows are judged by their newest pull_request run: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,4c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < .github/workflows/ci.yml (no run on abc1234); .github/workflows/lint.yml (in_progress)
-     < not waited on: docs.yml (its triggers could not be read)
-     ---
-     > error invalid literal for int() with base 10: '<root>/tmp/tmp.<tmp>/case.39/run/dir/memo'
-     1c1
-     < 2
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: with the memo, an expected workflow with no run waits: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,3c1
-     < 4990 5000 1796698800
-     < abc1234def5678 MERGEABLE main OPEN 3 story/s
-     < test (failure) https://github.com/o/r/runs/11
-     ---
-     > error invalid literal for int() with base 10: '<root>/tmp/tmp.<tmp>/case.40/run/dir/memo'
-     1c1
-     < 1
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a red check is red without the expected workflows: stdout, exit code, gh calls not as wanted (< want, > got)
-     1,2c1
-     < 4990 5000 1796698800
-     < error unreadable GraphQL checks: 'NoneType' object is not subscriptable
-     ---
-     > error invalid literal for int() with base 10: '-'
-     1c1
-     < 5
-     ---
-     > 3
-     1d0
-     < api graphql -f o=o -f r=r -F n=7 -f h=abc1234def5678 -f query=query($o:\ String!,\ $r:\ String!,\ $n:\ Int!,\ $h:\ GitObjectID!)\ {\ rateLimit\ {\ remaining\ limit\ resetAt\ }\ repository(owner:\ $o,\ name:\ $r)\ {\ pullRequest(number:\ $n)\ {\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ }\ object(oid:\ $h)\ {\ ...C\ }\ }\ }\ fragment\ C\ on\ Commit\ {\ oid\ statusCheckRollup\ {\ contexts(first:\ 100)\ {\ totalCount\ nodes\ {\ __typename\ ...\ on\ CheckRun\ {\ databaseId\ name\ status\ conclusion\ permalink\ }\ ...\ on\ StatusContext\ {\ context\ state\ targetUrl\ }\ }\ }\ }\ checkSuites(first:\ 100)\ {\ totalCount\ nodes\ {\ status\ conclusion\ workflowRun\ {\ databaseId\ event\ url\ file\ {\ path\ }\ }\ }\ }\ }
-FAIL binary tests/ci_gate_cases/poll.cases: a workflow run with no file is a check poll cannot read: stdout, exit code, gh calls not as wanted (< want, > got)
-39 case(s) on the binary, 22 failure(s)
+ok   binary tests/ci_gate_cases/poll.cases: a head judged green: the budget, the head fields, then the passes
+ok   binary tests/ci_gate_cases/poll.cases: a red check run and a red status come first, then what waits; EXPECTED is no status
+ok   binary tests/ci_gate_cases/poll.cases: a pending head prints what it waits on
+ok   binary tests/ci_gate_cases/poll.cases: no rollup is no check runs, which waits
+ok   binary tests/ci_gate_cases/poll.cases: check runs are judged newest first, by id, as REST lists them
+ok   binary tests/ci_gate_cases/poll.cases: a first read (no head) judges the PR's last commit when it is the head and starts with want
+ok   binary tests/ci_gate_cases/poll.cases: a first read of a conflicting PR judges nothing
+ok   binary tests/ci_gate_cases/poll.cases: a first read whose head does not start with want judges nothing
+ok   binary tests/ci_gate_cases/poll.cases: a first read whose last commit is not the head judges nothing
+ok   binary tests/ci_gate_cases/poll.cases: more checks than one page: the budget, then an error, and REST reads
+ok   binary tests/ci_gate_cases/poll.cases: more check suites than one page is read by REST too
+ok   binary tests/ci_gate_cases/poll.cases: a rate limit: gh's last line, with no budget line
+ok   binary tests/ci_gate_cases/poll.cases: a GraphQL error names gh's last stderr line
+ok   binary tests/ci_gate_cases/poll.cases: a gh that fails and says nothing names its exit
+ok   binary tests/ci_gate_cases/poll.cases: a changed file count that is not an int is an answer poll cannot read
+ok   binary tests/ci_gate_cases/poll.cases: a head field with a space in it is an answer poll cannot read
+ok   binary tests/ci_gate_cases/poll.cases: an answer with no budget is one poll cannot read
+ok   binary tests/ci_gate_cases/poll.cases: an answer that is not JSON is one poll cannot read
+ok   binary tests/ci_gate_cases/poll.cases: with the memo, the expected workflows are judged by their newest pull_request run
+ok   binary tests/ci_gate_cases/poll.cases: with the memo, an expected workflow with no run waits
+ok   binary tests/ci_gate_cases/poll.cases: a red check is red without the expected workflows
+ok   binary tests/ci_gate_cases/poll.cases: a workflow run with no file is a check poll cannot read
+39 case(s) on the binary, 0 failure(s)
+every case passed on the binary
```

## ci_gate_cases_5_body exit

```diff
-1
+0
```

## gate_release_port_listed calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
```

## gate_release_port_listed calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=833649a5d23def4a870eace63d3aded860a4c5e5
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge] gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge

```diff
-gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_guard calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## go_paths_guard calls:fg

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
+gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100] gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100

```diff
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100 #2

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/rules/branches/main?per_page=100] gh api --paginate repos/o/r/rules/branches/main\?per_page=100

```diff
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main/protection] gh api repos/o/r/branches/main/protection

```diff
-gh api repos/o/r/branches/main/protection
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_board calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
 gh pr diff 7 --repo o/r --color never
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
+gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100] gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100

```diff
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/rules/branches/main?per_page=100] gh api --paginate repos/o/r/rules/branches/main\?per_page=100

```diff
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main/protection] gh api repos/o/r/branches/main/protection

```diff
-gh api repos/o/r/branches/main/protection
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main] gh api repos/o/r/branches/main

```diff
-gh api repos/o/r/branches/main
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main] gh api repos/o/r/branches/main #2

```diff
-gh api repos/o/r/branches/main
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main] gh api repos/o/r/branches/main #3

```diff
-gh api repos/o/r/branches/main
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...1111111111111111111111111111111111111111] gh api repos/o/r/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_queue calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
 gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
 gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
 gh api graphql -f o=o -f r=r -F n=7 -f $'query=query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {\n  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeQueueEntry { state headCommit { oid } }\n  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }'
+gh api repos/o/r/branches/main
+gh api repos/o/r/branches/main
+gh api repos/o/r/branches/main
 gh api --paginate repos/o/r/rules/branches/main\?per_page=100
 gh api repos/o/r/branches/main/protection
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
+gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 herdr agent list
```

## ci_gate_recheck calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/check-runs\?per_page=100
```

## ci_gate_recheck calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/status?per_page=100] gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/status\?per_page=100
```

## ci_gate_recheck calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## ci_gate_recheck calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1d0c2fd9b5d67f7b8d8588374de4f20576733cb4] gh api repos/o/r/contents/.github/workflows\?ref=1d0c2fd9b5d67f7b8d8588374de4f20576733cb4

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1d0c2fd9b5d67f7b8d8588374de4f20576733cb4
```

## ci_gate_recheck calls:fg

```diff
 herdr agent list
 gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
 gh pr view https://github.com/o/r/pull/7 --json baseRefName\,changedFiles --jq .baseRefName\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
+gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1d0c2fd9b5d67f7b8d8588374de4f20576733cb4/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1d0c2fd9b5d67f7b8d8588374de4f20576733cb4
```

## gate_release_port_unlisted calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
```

## gate_release_port_unlisted calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge] gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge

```diff
-gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_merge calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## go_paths_merge calls:fg

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
+gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100] gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100

```diff
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/rules/branches/main?per_page=100] gh api --paginate repos/o/r/rules/branches/main\?per_page=100

```diff
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main/protection] gh api repos/o/r/branches/main/protection

```diff
-gh api repos/o/r/branches/main/protection
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/1111111111111111111111111111111111111111...main] gh api repos/o/r/compare/1111111111111111111111111111111111111111...main

```diff
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...1111111111111111111111111111111111111111] gh api repos/o/r/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_direct calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
+gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
+gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 herdr agent list
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100] gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100

```diff
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/rules/branches/main?per_page=100] gh api --paginate repos/o/r/rules/branches/main\?per_page=100

```diff
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main/protection] gh api repos/o/r/branches/main/protection

```diff
-gh api repos/o/r/branches/main/protection
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/1111111111111111111111111111111111111111...main] gh api repos/o/r/compare/1111111111111111111111111111111111111111...main

```diff
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...1111111111111111111111111111111111111111] gh api repos/o/r/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## merge_red_main calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
+gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh pr merge 7 --repo o/r --squash --match-head-commit 1111111111111111111111111111111111111111
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
+gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 gh api --jq .sha repos/o/r/commits/main
 herdr agent list
```

## ci_gate_review_head calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/check-runs?per_page=100] gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/check-runs\?per_page=100
```

## ci_gate_review_head calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/status?per_page=100] gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/status\?per_page=100
```

## ci_gate_review_head calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## ci_gate_review_head calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772] gh api repos/o/r/contents/.github/workflows\?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772
```

## ci_gate_review_head calls:fg

```diff
^
+gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/3ca465c2b1b594823a4cb53f1b1c8e858c77b772/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=3ca465c2b1b594823a4cb53f1b1c8e858c77b772
```

## dropped_merge_own_story stderr

```diff
-swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: KeyError('rateLimit')), so polls read it by REST until one succeeds
+swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: 'rateLimit'), so polls read it by REST until one succeeds
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/runs?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&per_page=100] gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100

```diff
-gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/workflows?per_page=100] gh api --paginate repos/o/r/actions/workflows\?per_page=100

```diff
-gh api --paginate repos/o/r/actions/workflows\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status?per_page=100] gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs?per_page=100] gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status?per_page=100] gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/pulls/7/files?per_page=100] gh api --paginate repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/o/r/pulls/7/files\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/rules/branches/main?per_page=100] gh api --paginate repos/o/r/rules/branches/main\?per_page=100

```diff
-gh api --paginate repos/o/r/rules/branches/main\?per_page=100
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/branches/main/protection] gh api repos/o/r/branches/main/protection

```diff
-gh api repos/o/r/branches/main/protection
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/ef3318880c33c1f48f7474ecd2479bed419ad0ec...main] gh api repos/o/r/compare/ef3318880c33c1f48f7474ecd2479bed419ad0ec...main

```diff
-gh api repos/o/r/compare/ef3318880c33c1f48f7474ecd2479bed419ad0ec...main
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec] gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec

```diff
-gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec] gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec #2

```diff
-gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec] gh api repos/o/r/contents/.github/workflows\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec
```

## dropped_merge_own_story calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=ef3318880c33c1f48f7474ecd2479bed419ad0ec -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/ef3318880c33c1f48f7474ecd2479bed419ad0ec/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh api --paginate repos/o/r/actions/workflows\?per_page=100
+gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh api repos/o/r/compare/main...ef3318880c33c1f48f7474ecd2479bed419ad0ec
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
 gh api --paginate repos/o/r/pulls/7/commits\?per_page=100 --jq .\[\].sha
 gh repo view <root>/origin.git --json nameWithOwner
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
+gh api repos/o/r/compare/ef3318880c33c1f48f7474ecd2479bed419ad0ec...main
 gh pr merge 7 --repo o/r --squash --match-head-commit ef3318880c33c1f48f7474ecd2479bed419ad0ec
+gh api --paginate repos/o/r/rules/branches/main\?per_page=100
+gh api repos/o/r/branches/main/protection
+gh api repos/o/r/contents/.github/workflows\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
+gh api --paginate repos/o/r/pulls/7/files\?per_page=100
+gh api --paginate repos/o/r/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
 herdr agent list
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge] gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge

```diff
-gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_agentenv calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## go_paths_agentenv calls:fg

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
+gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge] gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge

```diff
-gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_plugin calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## go_paths_plugin calls:fg

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
+gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }] gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333] gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333

```diff
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb] gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb

```diff
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/1111111111111111111111111111111111111111...main] gh api repos/o/r/compare/1111111111111111111111111111111111111111...main

```diff
-gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111] gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...1111111111111111111111111111111111111111] gh api repos/o/r/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## merge_elsewhere calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/o/r/compare/main...1111111111111111111111111111111111111111
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
+gh api repos/o/r/compare/1111111111111111111111111111111111111111...main
 gh api -X PUT -f expected_head_sha=1111111111111111111111111111111111111111 repos/o/r/pulls/7/update-branch
+gh api repos/o/r/compare/1111111111111111111111111111111111111111...3333333333333333333333333333333333333333
+gh api repos/o/r/compare/1111111111111111111111111111111111111111...bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
+gh api repos/o/r/compare/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb...1111111111111111111111111111111111111111
 herdr agent list
```

## dropped_merge_unchecked stderr

```diff
-swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: KeyError('rateLimit')), so polls read it by REST until one succeeds
+swarm: merge: the GraphQL read of o/r failed (unreadable GraphQL answer: 'rateLimit'), so polls read it by REST until one succeeds
 swarm: merge: held: s (dropped base lines unchecked: merge dfc3e11 has 3 parents: an octopus merge is not remerged, so it is not checked); the user checks the merge by hand and merges it, or runs swarm.sh merge again
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/actions/workflows?per_page=100] gh api --paginate repos/o/r/actions/workflows\?per_page=100

```diff
-gh api --paginate repos/o/r/actions/workflows\?per_page=100
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/check-runs?per_page=100] gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/check-runs\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/check-runs\?per_page=100
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/status?per_page=100] gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/status\?per_page=100

```diff
-gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/status\?per_page=100
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e] gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e

```diff
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/refs/pull/7/merge] gh api repos/o/r/commits/refs/pull/7/merge

```diff
-gh api repos/o/r/commits/refs/pull/7/merge
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e] gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e

```diff
-gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e] gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e #2

```diff
-gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e
```

## dropped_merge_unchecked calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/contents/.github/workflows?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e] gh api repos/o/r/contents/.github/workflows\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e

```diff
-gh api repos/o/r/contents/.github/workflows\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e
```

## dropped_merge_unchecked calls:fg

```diff
+gh api graphql -f o=o -f r=r -F n=7 -f h=dfc3e110a3c1be91cdc5225f471cd48332ae967e -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/dfc3e110a3c1be91cdc5225f471cd48332ae967e/status\?per_page=100
+gh api repos/o/r/commits/refs/pull/7/merge
+gh api repos/o/r/contents/.github/workflows\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=dfc3e110a3c1be91cdc5225f471cd48332ae967e
+gh api --paginate repos/o/r/actions/workflows\?per_page=100
+gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e
+gh api repos/o/r/compare/main...dfc3e110a3c1be91cdc5225f471cd48332ae967e
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
 gh api --paginate repos/o/r/pulls/7/commits\?per_page=100 --jq .\[\].sha
 gh repo view <root>/origin.git --json nameWithOwner
```

## gate_release_go_docs calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
```

## gate_release_go_docs calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh api --paginate repos/ashourixyz/swarm-dev/pulls/7/files\?per_page=100
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=87b29a11766dba7ba7c6050a5ba47b9586224851
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status?per_page=100] gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100

```diff
-gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query($o: String!, $r: String!, $n: Int!, $h: GitObjectID!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) { pullRequest(number: $n) { headRefOid mergeable baseRefName state changedFiles headRefName } object(oid: $h) { ...C } } } fragment C on Commit { oid statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion permalink } ... on StatusContext { context state targetUrl } } } } checkSuites(first: 100) { totalCount nodes { status conclusion workflowRun { databaseId event url file { path } } } } }] gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}

```diff
-gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge] gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge

```diff
-gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```

## go_paths_release calls:[bash <tree>/bin/gh-shim/gh api repos/ashourixyz/swarm-dev/contents/.github/workflows?ref=1111111111111111111111111111111111111111] gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111

```diff
-gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
```

## go_paths_release calls:fg

```diff
^
+gh api graphql -f o=ashourixyz -f r=swarm-dev -F n=7 -f h=1111111111111111111111111111111111111111 -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$n:\ Int\!\,\ \$h:\ GitObjectID\!\)\ \{\ rateLimit\ \{\ remaining\ limit\ resetAt\ \}\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ pullRequest\(number:\ \$n\)\ \{\ headRefOid\ mergeable\ baseRefName\ state\ changedFiles\ headRefName\ \}\ object\(oid:\ \$h\)\ \{\ ...C\ \}\ \}\ \}\ fragment\ C\ on\ Commit\ \{\ oid\ statusCheckRollup\ \{\ contexts\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ __typename\ ...\ on\ CheckRun\ \{\ databaseId\ name\ status\ conclusion\ permalink\ \}\ ...\ on\ StatusContext\ \{\ context\ state\ targetUrl\ \}\ \}\ \}\ \}\ checkSuites\(first:\ 100\)\ \{\ totalCount\ nodes\ \{\ status\ conclusion\ workflowRun\ \{\ databaseId\ event\ url\ file\ \{\ path\ \}\ \}\ \}\ \}\ \}
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/ashourixyz/swarm-dev/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/refs/pull/7/merge
+gh api repos/ashourixyz/swarm-dev/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api repos/ashourixyz/swarm-dev/compare/main...1111111111111111111111111111111111111111
```
