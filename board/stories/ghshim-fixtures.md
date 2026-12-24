---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_gh_shim.sh]
estimate_lines: 220
easy: false
---

# Body fixtures cover the gh shim: pass-through, its log line and trim, and conditional reads

Needs nothing from this epic or another. Tests only, on the bash (P2 step 1). No differential fixture runs bin/gh-shim/gh today. New tests/diff_fixtures_gh_shim.sh runs the tree's bin/gh-shim/gh directly. tests/diff_run.sh's own gh shim, first on PATH, is the real gh it finds, and FX_GH answers. Fixtures print with builtins only, or leave a file to the files stream, so no wc, find, tail or cat runs in a fixture's command and the nopy lines ghshim-switch adds can hold. Each prints SWARM_GH_LOG's lines after the call (diff_run masks the time): args, stdin and exit code 3 passed through; `api repos/o/r/pulls/12` logged as `api repos/o/r/pulls/:id`; `api graphql` (budget graphql); `auth token` (none); `-R o/r pr view 5` (the -R value skipped); `run watch` (many watch); a SWARM_GH_LOG in a missing folder (the call still exits as gh); a trim with SWARM_GH_TRIM_EVERY=1 and SWARM_GH_LOG_KEEP=2 over a 3-line log. Then conditional reads, with SWARM_GH_ETAG and SWARM_GH_RATE set and an FX_GH that answers gh -i: a 200 with an ETag, then the same call answered 304 from the kept file (exit 0, the kept output, logged 304); a paged answer with a next Link (run again plainly, the file marked); X-RateLimit headers writing the rate file's first line beside a kept graphql line; a jq filter naming now (left plain). The etag folder and the rate file reach the files stream.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): the shim gained two rules since the plan. It runs gh with CLAUDECODE, CLAUDE_CODE_ENTRYPOINT and AI_AGENT unset (#1836, bin/gh-shim/gh:43-47), and it refuses a chain of shims 4 deep, raising SWARM_GH_SHIM_DEPTH by one for the gh it runs (#1721, :73-78). Two more fixtures: a call with the three agent variables set, whose FX_GH prints each one's value or unset and SWARM_GH_SHIM_DEPTH's; and a call with SWARM_GH_SHIM_DEPTH=4, which exits 1 with its line on stderr, makes no gh call and logs no line. The shim's refusal of itself needs a copy of it first on PATH, which tests/diff_run.sh's own shims always precede, so tests/gh_calls_test.sh's case (:107-113) keeps it.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on every fixture in tests/diff_fixtures_gh_shim.sh. (2) On a worktree copy without .git, a shim copy that logs no segment as :id, one that serves a kept answer on a 200, and one that never trims, each make a fixture differ in a diff run against the unbroken tree; the PR quotes the lines. (3) scripts/select-tests.sh --run passes.
- On a worktree copy without .git, a shim copy that leaves CLAUDECODE set makes the agent-variable fixture differ, and one that never refuses makes the depth fixture differ; the PR quotes the lines.
