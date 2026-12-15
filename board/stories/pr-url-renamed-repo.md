---
kind: code
status: ready
fix: true
epic: reliability
touches: [internal/storyprs/storyprs.go:canon, internal/storyprs/storyprs_test.go, bin/lib/merge.sh:pr_fetch]
estimate_lines: 120
---

# Treat a PR URL under a renamed repo's old name as origin's repo

The repo moved from redscaresu/swarm-dev to ashourixyz/swarm-dev, and GitHub redirects the old name. On 2026-12-15, story review-wait-evidence's `prs:` held https://github.com/redscaresu/swarm-dev/pull/2116, written by a review agent started with the old URL. `swarm.sh merge` then held the PR: `dropped base lines unchecked: ... origin is https://github.com/ashourixyz/swarm-dev.git (ashourixyz/swarm-dev), not redscaresu/swarm-dev`, from bin/lib/merge.sh `pr_fetch` (:1361). With the canonical URL, merge refused instead: `no story or epic lists https://github.com/ashourixyz/swarm-dev/pull/2116`, as internal/storyprs `Match` compares canon spellings, owner included. The lead had to re-record the URL with `swarm.sh review --head`.

Fix it where both callers meet. When a PR URL's owner/repo differs from origin's, ask GitHub once (`gh api repos/<owner>/<repo> --jq .full_name`, under the call deadline the other gh reads use) whether it names origin's repo. If it does, use origin's owner/repo for the compare in pr_fetch and in Match's canon. A URL that names another repo still refuses, as today.

**Done when:**
- A storyprs_test.go case: a `prs:` row with the old owner matches the canonical URL once the repo lookup says they are one repo, and does not match when the lookup names another repo or fails.
- A merge test, with gh stubbed to answer the redirect: pr_fetch accepts the old-name URL on a clone whose origin is the new name, and still refuses a URL of a different repo.
