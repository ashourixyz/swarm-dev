---
kind: code
status: ready
fix: true
depends_on: []
touches: ["cmd/swarm/stacked.go:prList", "internal/ghrest/ghrest.go:ghrestList", "docs/reference-models.md:The swarm's GitHub reads"]
estimate_lines: 160
---

# status checks a stacked story's parents when GraphQL is spent

With GitHub's GraphQL budget spent, `swarm.sh status` prints `<story>: could not check <parent>` under Stacked for every parent, though REST calls are left.
`cmd/swarm/stacked.go`'s `prList` runs `gh pr list --head story/<p> --state all --json state`, and `internal/ghrest` gives that call no REST form: it matches a head on the open list alone.

Give this read a REST answer when `gh_api` or the spent budget calls for one, and when GraphQL refuses it for the hourly limit, as `OpenPRs.ListOr` does for the open list.
REST's `pulls?state=all&head=<owner>:<branch>` finds the PRs whose branch is in the repo itself, which a `story/<slug>` branch is.
REST says `closed` for a merged PR too, so the state must come from `merged_at`.
`internal/stacked` takes the same JSON as today and does not change.
Keep the read inside status's time window, and name a cut one in the skip file as now.

**Done when:**

1. With GraphQL refused for its hourly limit, tests show an open, a merged and a closed parent each giving the line they give by GraphQL today. They fail on today's code, and the PR shows that.
2. A merged parent never reads as `lost story/<p>`, which a test covers.
3. When REST fails too, the line is still `could not check <p>`.
4. With GraphQL available and `gh_api` not set to REST, the call made is the one made today.
5. The docs section on the swarm's GitHub reads lists this read.
