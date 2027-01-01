---
status: active
agreed: 2026-12-31
depends_on: []
---

# GitHub is read by GraphQL or REST, whichever has room

## Problem

GitHub gives a login 5,000 GraphQL points and 5,000 REST calls an hour, shared by everything signed in with it. When GraphQL is spent, most of the swarm stops, though REST is almost unused.

- On 2026-12-31 GraphQL stood at 5,000 of 5,000 with REST at 270, and `next`'s PR reads failed on two checks an hour apart. This project's swarm had made three gh calls in the two hours before, so something else on the login spent it.
- https://github.com/ashourixyz/swarm-dev/issues/3319 reports the budget spent three times in one afternoon with over 4,900 REST calls left. Merges gave up after two hours, and review agents stopped on threads they could not read.
- docs/reference-models.md § The swarm's GitHub reads dropped the setting on 2026-12-26, since the poll loops spend 285 points an hour. It counted this swarm's own use, not what the login shares. The user has overruled it.
- Only three loops have a REST form today: watch, wait-pr and merge's poll. The other reads (`pr view`, `pr list`, `pr checks`, `repo view`) spend GraphQL inside gh.

## Goals

**Done when:**

1. A setting `gh_api` takes `auto` (the default), `graphql` or `rest`, for every GitHub read that has both forms.
   Reads that are rare and would cost up to 100 REST calls each stay on GraphQL, and the docs name each with its reason.
2. `auto` follows the rule in docs/reference-models.md § If the setting is kept: the bucket with more room, a 10-point margin so it does not flip each poll, and the 2% rule first.
3. `graphql` and `rest` are preferences: when the chosen budget is spent, the read uses the other one and says so once, naming the reset time.
4. With GraphQL spent (stubbed), `next`, `status`, `wait --lead` and `wait-pr` each finish by REST, and none reports that gh cannot read.
   Merging and marking a PR ready are GraphQL calls inside gh, so `merge` and a review agent stop at once with the reset time, wait for it, and run the same command again with every check fresh.
5. A read with no REST form (the merge queue, whether a review thread is resolved, `reviewDecision`) waits for the reset or prints that it was not checked, with the time. It never counts as passed, and it is not a review stop for the lead to handle.
6. A test for each converted read gives the same answer from both forms, for an open, a merged, a closed and a fork's PR.
   Looking up a PR by branch name stays on GraphQL unless the PR is open, since REST finds no fork's.
7. The settings docs and § The swarm's GitHub reads say what is true after the change. The PR that finishes the epic says `Fixes #3319`.

## Non-goals

- Writes stay as they are: merging, commenting and resolving threads.
- No second login, token or GitHub App (#2579 stays on hold).
- Finding what else spends the login's budget.

## Constraints

- No merge check gets weaker. A field REST cannot give is unread, never taken as passing.
- Prefer one place that turns a gh read into its REST form (internal/adapter/gh, or the shim each agent's gh already runs through) over changing each of the 92 sites the survey lists. The planner weighs it.
- docs/reference-models.md § The swarm's GitHub reads is the survey: its field map and sites hold, less what has moved since 2026-12-26.
- REST costs more calls for a list with checks. `auto` must not spend REST to under 2% while GraphQL has room.
- It ships in v0.54.0.

**Your part:** none.
