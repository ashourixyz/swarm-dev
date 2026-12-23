---
kind: lead
status: blocked
epic: after-ports-gh-api
depends_on: [gh-api-weigh]
needs: "gh-api-weigh: the decision line `gh_api: kept` or `gh_api: dropped: <reason>`, and its list of reads worth a REST form, in docs/reference-models.md § The swarm's GitHub reads"
touches: []
estimate_lines: 0
easy: true
---

# Lead: agree gh-api-weigh's decision with the user, and act on it

Needs gh-api-weigh's decision line and its list of reads worth a REST form.

The project runs `merge = agent`, so a review agent merges gh-api-weigh. Its decision closes HLD goal 22 and open question 5, and the user should agree it before anything builds on it. No builder runs this story. It ends with one board PR.

1. Lead: once gh-api-weigh merges, bring its decision line to the user, with the numbers behind it.
2. **You:** agree the decision (`gh_api: kept`, or `gh_api: dropped: <reason>`), or overrule it.
3. **You:** if kept, agree that this epic's Done when covers the three poll loops that already have both forms (merge's head read, watch and wait-pr). Also agree that the other reads gh-api-weigh lists go to a new child epic, gh-api-reads, as a later one: the PR-view and PR-list forms, and merge's and release's in-process hosts. The plan's skeptics found what such stories must handle:
   - a REST reply with a missing field, such as `head.repo` null on a deleted fork, falls back to the GraphQL call and never maps to a default
   - each number, repo and branch is checked or escaped before it goes into a REST path
   - REST's `head=<owner>:<branch>` matches no forks, where `--head` does
   - `state=closed&per_page=k` counts closed-unmerged PRs
   - the site list comes from a grep of every host in cmd/swarm that reaches internal/merge or internal/release, and a check fails on any plain host outside the wiring file
4. Lead: in one board PR that quotes the agreed line:
   - On `kept`: set gh-api-setting going (it then readies as unblock frees it), and, if the user agreed it, write board/epics/gh-api-reads.md (`status: later`, `parent: after-ports`, `depends_on: [after-ports-gh-api]`) with the reads gh-api-weigh lists and the skeptics' rules above in its Constraints.
   - On `dropped`: remove gh-api-setting, and set this epic done, as its Done when allows.

**Done when:**
- The board PR quotes gh-api-weigh's merged decision line word for word, and the user's answer on it.
- On `kept` with the child agreed, the same PR adds board/epics/gh-api-reads.md.
- After that PR merges, either gh-api-setting waits only on this story's merged file and stage3-exit, or gh-api-setting is gone and the epic is done.
