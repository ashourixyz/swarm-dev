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
