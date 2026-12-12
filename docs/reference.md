# Reference

The detail behind [the guide](method.md): how each step works, every rule and every log. Read the guide first.

The reference has a file per topic. A `§ <name>` in the docs, a brief or a comment names a section
listed below, or a part of one (a ### heading or a bold paragraph) in one of these files.

- [`reference-lead.md`](reference-lead.md): [§ The lead](reference-lead.md#the-lead)
- [`reference-planning.md`](reference-planning.md): [§ Writing an HLD](reference-planning.md#writing-an-hld), [§ Decomposing an HLD](reference-planning.md#decomposing-an-hld), [§ Writing an epic](reference-planning.md#writing-an-epic), [§ Scoping an epic](reference-planning.md#scoping-an-epic)
- [`reference-models.md`](reference-models.md): [§ Model and effort](reference-models.md#model-and-effort), [§ Settings](reference-models.md#settings), [§ Cleanup, escalation and session logs](reference-models.md#cleanup-escalation-and-session-logs)
- [`reference-building.md`](reference-building.md): [§ Building](reference-building.md#building)
- [`reference-review-before-closing.md`](reference-review-before-closing.md): [§ Review before closing](reference-review-before-closing.md)
- [`reference-logs.md`](reference-logs.md): [§ Logs and outcomes](reference-logs.md#logs-and-outcomes), [§ Flow and features](reference-logs.md#flow-and-features), [§ The outer loop](reference-logs.md#the-outer-loop)
- [`reference-merging.md`](reference-merging.md): [§ Merging](reference-merging.md#merging), [§ Releases](reference-merging.md#releases)

## Commands

Each group file ends with a `## Commands` section for the commands its sections document, one block per command (a bold command line, then one sentence per line), not a table:

- [`reference-lead.md`](reference-lead.md#commands): the lead's commands: waiting, restarts, board PRs, finish and drop, hold
- [`reference-planning.md`](reference-planning.md#commands): `/epic` and the HLD grants
- [`reference-models.md`](reference-models.md#commands): the escalation ladder's step-up
- [`reference-building.md`](reference-building.md#commands): conductors, builders, review agents and status
- [`reference-logs.md`](reference-logs.md#commands): the logs, findings and flow numbers, the retro report, the handover, and where an agent is
- [`reference-merging.md`](reference-merging.md#commands): init, upgrade, CI waits, review and merge

`swarm.sh fail-lines <body-file>`, a builder's check of its PR body's FAIL lines before the PR opens, is in [`reference-building.md`](reference-building.md#commands).
