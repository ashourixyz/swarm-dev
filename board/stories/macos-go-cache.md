---
kind: chore
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [.github/workflows/macos.yml:macos job setup-go cache, AGENTS.md:macos-tests cache sentence]
estimate_lines: 40
easy: true
---

# macos-tests runs in under 3 minutes

macos-tests (.github/workflows/macos.yml) takes 5.1 minutes on the merge queue and main. Read its step times from the last 10 runs first and cut the largest, for example by turning on setup-go's cache (`cache: false` today, :60): read why every workflow set it false (git log -S'cache: false') and keep that reason true. A CI workflow, not swarm code. macos-tests runs on macOS only in the merge queue and on main, so to measure on the PR, make the job run on this PR's pull_request for two pushes (a cold cache, then a warm one), quote both, and take that change out before review. The PR quotes the median of the last 10 runs (before) and the warm run (after).

**Done when:**
- (1) The PR body quotes the step times before, and the cold and warm macOS runs on the PR, the warm one under 3 minutes. (2) The PR's final head runs macOS only in the merge queue and on main, as before. (3) zizmor passes, and AGENTS.md's macos-tests paragraph says what is cached, its own sentence.
