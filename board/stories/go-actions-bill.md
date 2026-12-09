---
kind: lead
status: ready
depends_on: [go-checks-ci, go-macos-job]
needs: go-checks-ci (a week of go-checks runs); go-macos-job (a week of macos-tests runs)
touches: []
estimate_lines: 0
easy: true
---

# You: check the Actions bill a week after go-checks and macos-tests start

Uses a week of runs from go-checks-ci's and go-macos-job's jobs.
- **You:** a week after the later of the two merges, open the repo's Actions usage and billing page. Note the minutes each new job used and any charge. The HLD says standard runners are free for a public repo, but nobody has checked that against this repo's bill (HLD:460-461). The repo is public (gh api, 2026-11-20).
- If macOS minutes are charged, decide what to do: trim the subset, run macos-tests on fewer events, or keep it as it is. Any change is a story of its own.
- Record the week's minutes per job and the charge in this story file.

**Done when:**
- This story records the minutes go-checks and macos-tests used in their first week, and the charge (0 or the amount), as read from the bill.

## Result (read 2026-12-09 by the lead, on the user's go)

Read from the org's billing usage report (`gh api /organizations/ashourixyz/settings/billing/usage`) and the repo's workflow runs; the repo is public.

- Charge: **$0.00**. December to 2026-12-09: Actions Linux 121,864 minutes (gross $731.18, discount $731.78, net $0.00); Actions macOS 3-core 5,179 minutes (gross $321.10, discount $321.10, net $0.00); storage $0.00. The public-repo discount covers both runner types, macOS included.
- macos-tests: the only macOS job, so its minutes are the 5,179 macOS minutes above. The runs API listed at least 1,000 macos.yml runs since 2026-12-02, about 3,239 wall-clock minutes (the API stops at 1,000 results, so this is a lower bound).
- go-checks: at least 1,000 go.yml runs since 2026-12-02, about 3,391 wall-clock minutes, on Linux runners inside the 121,864 above.
- Decision: nothing to change while the net charge is 0. Revisit only if the repo turns private or GitHub ends the public-repo discount.
