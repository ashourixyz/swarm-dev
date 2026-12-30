# The events pairing's recorded cases

`steps_test.go` reads each folder here as one case:

- `agents.tsv`: builder lines only, so each line is one row.
- `events.tsv`: the events the pairing reads.
- `projects/p/<session>.jsonl`: session logs that set only `cwd` and `timestamp`. A case with no `projects/` has no logs, so every build starts at midnight on its day.
- `want.<zone>.tsv`: the columns `bin/lib/outcomes_rows.py` printed for the case with `TZ` set to that zone. A `/` in the zone's name is a `-` in the file's.

The cases:

- `tells`: tests/outcomes_test.sh's first scene. It has a bare tell, a refused tell, an interrupted tell, and a close to the cut name.
- `escalation`: tests/outcomes_test.sh's third scene. It has two escalation cycles, a retry whose brief was never taken, a dialog accepted and one dismissed, a lost log known by its cut name, and times that do not parse.
- `step-ups`: the step-up chains of the bash ladder test that cmd/swarm/moved_agents_test.go replaced, plus two step-ups of one target with only one pair of builds.
- `edges`: days strptime reads and days it does not, midnights a DST change skips or repeats, CRLF and lone CR lines, a byte that is not UTF-8, an outcome's key=value tail, times with no offset, and a step-up to a rung below the escalate model.

Each `want.<zone>.tsv` was recorded once, on 2026-12-07, with Python 3.14.7, from the repository root. The run set `TZ` to the zone and the escalate model to `fable`, then ran `python3 bin/lib/outcomes_rows.py <case>/agents.tsv <case>/events.tsv 0000-00-00 <case>/projects "code code-sonnet code-risky docs escalate" ""`. The PR that added these files gives the exact command.

The run kept the slug, the four counts, attempts, started, close_cause, the six escalation steps and the tell:findings times (`cut -f2,8-12,14,19-25,29`). Python 3.9.6 printed the same bytes for every case.
