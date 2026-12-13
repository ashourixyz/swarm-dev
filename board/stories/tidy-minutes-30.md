---
kind: code
status: ready
epic: lead-loop
touches: [bin/settings/325-tidy_minutes, internal/config/config_test.go:tidy_minutes default case, internal/config/config_test.go:defaults table, cmd/swarm/drive_test.go:tidy default due case, scripts/allow/stage-3/tidy-minutes-30.md, docs/reference-models.md:§ Settings - the tidy_minutes item]
estimate_lines: 50
easy: true
---

# tidy_minutes defaults to 30

HLD goal 12. The drive tidies every tidy_minutes, 60 by default (bin/settings/325-tidy_minutes, read through config.Defaults at cmd/swarm/drive.go:733-740). Change the default and its row to 30. The setting stays, and a project's own line still wins. swarm.sh config prints the default, so the config fixtures change: the allow entry names those lines. optimise's suggestion range (15 to 240, internal/optimise/settings.go:72-73) holds 30. Tests that set tidy_minutes = 60 themselves (cmd/swarm/drive_test.go:180, :973, optimise_test.go:69) keep it. Every project gets the change on upgrade: the PR body gives the line for the release PR's 'What every project gets on upgrade' section.

**Done when:**
- internal/config's test: with no tidy_minutes line the value is 30 from the default; a project's tidy_minutes = 60 still gives 60 from its line.
- A cmd/swarm drive test with no tidy_minutes in the frame: a tidy last run 31 min ago is due, and one 29 min ago is not (add it if missing).
- On a worktree copy without .git, with the default back at 60, both tests go red; the PR quotes the FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with scripts/allow/stage-3/tidy-minutes-30.md naming each changed config line.
- docs/reference-models.md and the setting's row say 30; tests/doc_check_test.sh passes. gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
