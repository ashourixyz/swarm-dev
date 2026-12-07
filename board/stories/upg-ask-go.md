---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [conduct-names-go, note-path-go, story-env-go, conduct-env-go, upgrade-gaps, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: conduct-names-go: conductor.Name. note-path-go: the inbox path. story-env-go and conduct-env-go: StoryEnv and EpicEnv. upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/upgradehand/ask.go, internal/upgradehand/ask_test.go, internal/upgradehand/testdata/ask.json, scripts/test-map.tsv:internal/upgradehand ask row]
estimate_lines: 240
easy: false
---

# Go that nothing runs yet: upgrade asks conductors for their handovers, in internal/upgradehand

Needs conduct-names-go (conductor.Name), note-path-go (internal/notes' inbox path, beside which a pause marker sits), story-env-go and conduct-env-go (StoryEnv and EpicEnv, for Env) and upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today. The agent's state, the prompt, the note and the last list's names come in as funcs in its Deps, so it builds beside upg-hold-go, upg-record-go and upg-state-go. New rules package internal/upgradehand, ask.go, rule for rule from bin/lib/lifecycle.sh, its texts word for word. A Handovers value holds, per conductor, its handover file, how it was asked (prompt or note) and whether it is ready this round (bash's hand-, asked- and ready- files); it gives Asked, Ready and Kept, the reads upg-hold-go declares in an interface of its own. Ask (upgrade_ask): on the first ask, Env's refusal leaves the conductor `asked for no handover: <names>`; the file is the first free .swarm/handover-<epic>-<date>[-<n>].md; then Request. Each round the pause marker is kept fresh; gone goes to ConductorGone; idle with its file non-empty is ready; idle and asked by note with no file is asked again by prompt. Request (upgrade_request): the inbox folder and pause marker made, then Say with the request text. ConductorGone (upgrade_conductor_gone). Say (upgrade_say): a prompt when idle, else a note; which one went is kept. Env (upgrade_env). Cases and texts recorded from the bash into internal/upgradehand/testdata/ask.json.

**Done when:**
- (1) Go tests over fakes, each text equal to the recorded bash's: a refused env: name leaves the conductor with that why and asks nothing; the handover file takes -2 when the first exists; a conductor asked by note that is idle with no handover is asked again by prompt; one idle with its file written is ready, and is not ready once busy; a gone one is closed with its handover in and left without it; Say sends a note to a busy conductor. (2) On a worktree copy without .git, the re-ask case goes red with the note test removed, and the -2 case with the free-name loop removed; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.
