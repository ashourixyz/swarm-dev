---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [go-report-logs, go-touches-files, helpers-shared-base, helpers-shared-sections]
needs: go-report-logs (no PR yet): report.SessionLog and LogLines, for the planner's model. go-touches-files (helpers-shared-events, https://github.com/redscaresu/swarm-dev/pull/1219): touchesrows.Entries. FrontText, Deps, PRKey, MergeTime, AgentName, ReworkDays, eventsoutcome.Outcome and Store.WriteAtomic are on main, and so are merge.Loads, merge.Dumps and merge.Str (internal/merge/pyvalues.go, https://github.com/redscaresu/swarm-dev/pull/1190).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/dataset/records.go, internal/dataset/records_test.go, internal/dataset/testdata/records]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: dataset.py's story record and its dataset.jsonl write, with costs that are not whole numbers

Needs SessionLog and LogLines from go-report-logs, and touchesrows.Entries from go-touches-files. Go that nothing runs yet (P10; dataset-switch switches it). internal/dataset gains the story record and the file, rule for rule:
- PlannerModel (:39-49), Escalations (:81-91), Started and Minutes (:93-106), WasEasy (:108-114, EASY_MAX_LINES 100), Num and Touch (:116-124);
- the record (:136-166), with the diff passed in as a value (dataset-go-git computes it). cost_usd is round(<sum>, 2) as Python's round gives it: correctly rounded on the float's exact value, as strconv.FormatFloat(x, 'f', 2, 64) gives it, never math.Round(x*100)/100;
- the last run's lines kept (:167-177): read with merge.Loads, as json.loads reads them; a line that is no JSON object with a string slug is dropped;
- the write (:178-183): sorted by merged_at as Python's str() gives it (merge.Str), each line json.dumps(s, sort_keys=True) through merge.Dumps, then Store.WriteAtomic, then the wrote line. A kept line whose results is not an object fails the write, as the Python's traceback does.
pyjson.Encode refuses a float that is not whole (internal/pyjson/json.go:162), and dataset writes rounded costs and keeps a last run's values as they were. merge.Dumps writes every float as json.dumps does (floatRepr and jsonFloat, internal/merge/pyvalues.go:494-535), so the record is written through it and no new float writer is added (P3). merge.Dumps keeps an Object's own key order, so the record sorts its keys itself, at every depth. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/dataset/testdata/records/ (tests/dataset_test.sh's project and the JSON lines dataset.py wrote over it, with diff_lines and diff_files taken from the Python's output), recorded once from a run of dataset.py, and the PR shows that python3 run. Add: a last-run file with a bad line, a non-ASCII story text, an estimate that is not a number, costs that sum to a whole number (Python writes 5.0), costs of 1.25 and 0.1 + 0.2, a sum such as 1.115 where Python's round and math.Round(x*100)/100 part ways, a cost under half a cent (0.0), and a kept line holding nested values 1.234567, 1e-05, 0.0001, 1e+16, 1.2345678901234568e+17 and NaN.


From its codex review: keep Python's falsey fallback. bin/lib/dataset.py:180 reads (s.get("results") or {}), so a retained record whose results is null, an empty list, an empty string, 0 or false is treated as empty, not an error. Only a truthy non-object results value fails the lookup.

**Done when:**
- (1) The Go test passes, byte for byte. (2) On a worktree copy without .git it goes red when a nested object's keys keep their own order, when WasEasy gives true with an unknown diff, when a kept line from the last run is dropped, when cost_usd is rounded as math.Round(x*100)/100, and when the record is written through pyjson.Encode, which refuses a float that is not whole. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
- A recorded case with results null (and one with results []) keeps the record and its update succeeds, as the Python does.
