# The session log readers' recorded case

`logs_test.go` reads this folder as one case:

- `agents.tsv`: builder lines only, so each line is one row. Its session column names a log under `projects/` or `archive/`, `-`, or a session with no log.
- `projects/<project>/<session>.jsonl`: the live logs, with a `<session>/subagents/` folder beside some.
- `archive/<day>-<slug>-<session>.jsonl.gz`: close's copies.
- `want.tsv`: the columns `bin/lib/outcomes_rows.py` printed for each line: slug, cost_usd, tokens, pulls, started, the four token counts, subagent_cost_usd, subagent_cost_by_model and subagent_tokens.

The logs:

- tests/outcomes_test.sh's sessions: its first scene's three, the retry, the shared PR named 2000 times and the build with no PR. Its two damaged copies are here too: one is not gzip at all, and one is cut to its first 20 bytes.
- tests/subagent_cost_test.sh's fixtures: subagent turns in the builder's own log, a `subagents/` folder beside it, and close's copy.
- Pulls named 1, 2, then 1 again, so the order of last mention differs from the first's.
- cwds: one under a -wt folder further up only, first ones that are skipped, trailing and doubled slashes, none at all and `/`.
- Timestamps in other forms, a fraction, and digits that are not ASCII.
- URLs cut by a space that is not ASCII, and a PR number in full-width digits.
- A `subagents/` folder beside a `.gz` copy.
- A project folder with `[` in its name. Its `subagents/` repeats a message id, sorts a before b, and holds a dot file and a `.json` file that are not read.
- Models no price matches, and counts that are floats or `true`.
- A log damaged midway: a cut line, bytes that are not UTF-8 and a CR line end.
- A `.gz` copy cut midway through its deflate data.
- Token counts of Infinity and -Infinity, so the costs and the subagent tokens are inf, -inf and nan.

`want.tsv` was recorded on 2026-12-08, with Python 3.14.7, from `internal/outcomesrows`. The run set `TZ` to `UTC` and the escalate model to `fable`, then ran `python3 ../../bin/lib/outcomes_rows.py testdata/logs/agents.tsv testdata/logs/events.tsv 0000-00-00 testdata/logs/projects "code code-sonnet code-risky docs escalate" testdata/logs/archive`. It kept the columns above (`cut -f2,6,7,13,14,15-18,26-28`). The PR that added these files gives the exact command.

There is no `events.tsv`, so the run read no events. Python 3.9.6 printed the same bytes.
