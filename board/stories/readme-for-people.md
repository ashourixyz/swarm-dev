---
kind: docs
status: ready
touches: [README.md]
estimate_lines: 200
easy: false
---

# Rewrite README.md for a person deciding whether to use swarm-dev, and getting it running

The user asked on 2026-12-05 for a README that reads well for people. Today it is accurate in most places but dense: some paragraphs run past 400 characters on one line (§ Cost and safety's provider paragraph), and a reader has to get through how it works before learning what they need and how to start. Two lines are now wrong:
- § How it works, step 5, and § Cost and safety say a PR that touches CI, hooks or the build always waits for the user. With `merge_protected = on` (docs/method.md's settings table) the swarm merges it.
- § When `/swarm-dev:swarm` stops for you says to run /login when an agent's login expired. On Bedrock or Foundry a fresh session is the fix, not /login (story bedrock-login-exit changes the line `wait --lead` prints).

Rewrite README.md so it reads in this order: what swarm-dev is and what you get (three or four sentences), who it is for, what you need, getting started (the steps as commands, one per code block), how it works (keep the picture and the five steps, shorter), when it stops for you, cost and safety, updating, and links to more. Plain words, short sentences, one idea each. Move detail a newcomer does not need to the docs page that already holds it, and link to it; delete nothing that is not stated in docs/. Correct the two wrong lines above. Keep every link working, every command and setting it names real (tests/doc_check_test.sh checks that), and the badges.

Run the humanizer skill over the new prose before the PR opens, and say so in the PR, as AGENTS.md asks.

**Done when:**
- README.md has the sections above in that order, and no line outside a code block is over 300 characters.
- It no longer says a CI, hooks or build PR always waits for the user; it says so only when `merge_protected` is off, and names the setting.
- Its login row says /login is for a Claude subscription, and that on Bedrock or Foundry the agent is restarted in a fresh session.
- tests/doc_check_test.sh passes, and every relative link in README.md resolves to a file in the repo.
- The PR body says the humanizer pass ran.
