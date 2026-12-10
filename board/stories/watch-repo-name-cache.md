---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/merge.sh:repo_slug, bin/lib/merge.sh:origin_repo]
estimate_lines: 60
easy: true
---

# watch and merge keep each repo's GitHub name between runs, as origin_nwo does

`.swarm/gh-calls.tsv` on this board logged 50,307 gh calls between 2026-12-08 22:46 and 2026-12-10 11:32. Of those, 4,659 were `gh repo view` from `swarm.sh watch`, about 9% of all gh calls, and 282 more came from `swarm.sh merge`. They come from `repo_slug` (bin/lib/merge.sh:4261) and `origin_repo` (bin/lib/merge.sh:527), which ask gh for a repo's owner/name on every call. `origin_nwo` (bin/lib/board.sh:747) already keeps the same answer in `.swarm/origin-repo` while the origin URL is unchanged.

Keep `repo_slug`'s and `origin_repo`'s answers the same way: one line per origin URL in a file under `.swarm/`, read while that repo's origin URL is unchanged, and asked again when it changes. A cut or failed read writes nothing. This is a small bash fix while the port runs; the PR names `watch-reads-go` as the port story that picks it up.

**Done when:**
- With a gh stub that counts calls, two `watch` polls over the same repos make one `gh repo view` per repo, not one per poll.
- A changed origin URL makes the next read ask gh again.
- A read cut at the deadline leaves no line in the cache.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
