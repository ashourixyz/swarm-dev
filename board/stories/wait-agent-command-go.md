---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/doc.go, internal/waitagent/command.go, internal/waitagent/command_test.go, internal/waitagent/conductor.go, internal/waitagent/conductor_test.go, scripts/test-map.tsv:internal/waitagent row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: wait's forms, its herdr refusal and wait_conductor

Needs nothing: the forms' waits and reads come in as funcs, which wait-agent-switch fills (agent-field-go's Field for own_target, close-fields-go's Cut, next-epic-reads-go's ConductorReport over tell-arms' `_conduct-epic` arm). internal/waitagent/command.go and conductor.go, with the package comment in doc.go. Command, rule for rule (bin/lib/lifecycle.sh wait_command), in the bash's order: --past with --until-report refused; then HERDR_ENV not 1 refused with require_herdr's text and exit, before any agent is looked up (the value comes in, and the entry reuses start-agent-go's refusal in cmd/swarm so the text has one copy); then the flags (--until-report, then --stall, --idle and --past <sha> in any order); the name cut by agentnames.Cut, or the missing-name usage error with bash's exit code; --until-report only on a live conductor; a conductor (conduct-*, not -done<n>) waited on with its report; a review agent by its agents.tsv role with .swarm/reviews/<slug>.md from the full slug and the line `idle with no findings file (<f>) at the timeout`; any other agent through wait_agent; --idle mapping a 0 on anything but idle or done to WAIT_NOT_IDLE (5); the default timeout 3600000. An argv with --lead never reaches it as the lead form: dispatch sends it to the bash (wait-agent-lead-arm), and only that form's fall-through hands the rest back, --lead read as a name as the bash reads it. Conductor (wait_conductor): idle is not settled until the report exists, waiting, gone or auth; the whole timeout as its deadline in seconds; 0 means no deadline, with SWARM_CONDUCTOR_SLICE_MS slices that wait again on busy, unknown or usage-limit at the slice's end; SWARM_CONDUCTOR_POLL (30 s) between, cut to the deadline, through clock.Sleep. Files prefix their test doubles with command and conductor.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: each flag order; each refusal's text and exit; HERDR_ENV unset and 0, each refused with no runner call (the fake records calls); --past with --until-report refused before HERDR_ENV is read; a conductor with its report; idle without it, then the report; the deadline; --until-report's slices (one ran out busy: again; one cut short: ends); a review agent idle without findings (1 and its line); a builder whose slug starts review- (no findings form); --idle on waiting (5) and on idle (0). (2) On a worktree copy without .git, a test goes red with the HERDR_ENV check moved after the name lookup, with the role check dropped for a review- slug, with --idle passing waiting, and with a short slice taken as one that ran out; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
