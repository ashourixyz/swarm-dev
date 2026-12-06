---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [agent-field-go, frame-report-fields, readers-exit, port-agent-starts]
needs: agent-field-go: Field; frame-report-fields: AGENT_KINDS; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closebuild/doc.go, internal/closebuild/decide.go, internal/closebuild/decide_test.go, scripts/test-map.tsv:internal/closebuild row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: failed_build and impossible_refused

Needs agent-field-go's Field and frame-report-fields' AGENT_KINDS accessor. close-fields-go's Cut comes in as a func, so this builds at once. These sit in port-step-up's range, but their callers are close's (contradictions). New rules package internal/closebuild, with doc.go: FailedBuild (failed_build, lifecycle.sh:1748: status, kind and builder checks, the drop forms, the need_open failure when drop finds every PR closed, one gh pr list --head story/<slug> --state all, BUILD_MERGING 3, every stderr line) and ImpossibleRefused (:1585). The agent kinds are an argument from the frame's AGENT_KINDS, an empty kind counting as an agent kind (build.sh:628-633); no second kind list. gh through iface.CodeHost.Run under context.WithTimeout of a named constant, FAILED_BUILD_GH_SECONDS, made in the function; bash gives this read no bound, so a cut reads as gh failing, with the same line and exit. JSON parsed in Go. Read only: nothing here writes, closes or deletes.

**Done when:**
- (1) go test ./internal/closebuild/ passes with cases from the bash's recorded outputs: each status and kind failed_build refuses, an empty kind read as an agent's, no builder with and without drop, drop with every PR closed (need_open), gh failing and cut at its bound, a merged PR and auto-merge (3), and ImpossibleRefused's refusals. (2) On a worktree copy without .git, an auto-merging PR read as not merging, and an empty kind read as no agent's, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
