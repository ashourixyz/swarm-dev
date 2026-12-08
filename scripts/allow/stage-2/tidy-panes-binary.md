---
story: tidy-panes-binary
pr: 1552
kind: stage
---

# tidy picks its panes in Go, and loses Python's tracebacks

tidy_panes (bin/lib/lifecycle.sh) runs the binary's `_tidy-panes` entry in place of bin/lib/tidy_panes.py.
The panes it lists and closes stay the same, and so do the exit codes and tidy's die line.
Four fixtures give tidy an agent list it cannot read, so the Python raised an error it did not catch and exited 1 with a traceback on stderr.
The Go exits 1 there too, with one line that says what was wrong with the list, before tidy's die line (P14).
The fixtures are in tests/diff_fixtures_tidy.sh.
The tracebacks are those of the diff-run job's python3, Ubuntu's 3.14, whose json module is under `/usr/lib/python3.14/`.

An agent list that is not JSON: the JSONDecodeError's traceback goes.

## tidy_agents_not_json stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/tidy_panes.py", line 4, in <module>
-    agents = {a.get("pane_id"): a for a in json.loads(agents_json)["result"]["agents"]}
-                                           ~~~~~~~~~~^^^^^^^^^^^^^
-  File "/usr/lib/python3.14/json/__init__.py", line 352, in loads
-    return _default_decoder.decode(s)
-           ~~~~~~~~~~~~~~~~~~~~~~~^^^
-  File "/usr/lib/python3.14/json/decoder.py", line 345, in decode
-    obj, end = self.raw_decode(s, idx=_w(s, 0).end())
-               ~~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^
-  File "/usr/lib/python3.14/json/decoder.py", line 363, in raw_decode
-    raise JSONDecodeError("Expecting value", s, err.value) from None
-json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)
+swarm: _tidy-panes: herdr's agent list: pyjson: not JSON as json.loads reads it: no value at byte 0
```

An agent list with no `result.agents`: the KeyError's traceback goes.

## tidy_agents_no_result stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/tidy_panes.py", line 4, in <module>
-    agents = {a.get("pane_id"): a for a in json.loads(agents_json)["result"]["agents"]}
-                                           ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~^^^^^^^^^^
-KeyError: 'agents'
+swarm: _tidy-panes: herdr's agent list has no result.agents
```

An agent list whose `agents` is null: the TypeError's traceback goes.

## tidy_agents_null stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/tidy_panes.py", line 4, in <module>
-    agents = {a.get("pane_id"): a for a in json.loads(agents_json)["result"]["agents"]}
-                                           ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~^^^^^^^^^^
-TypeError: 'NoneType' object is not iterable
+swarm: _tidy-panes: herdr's agent list has no list under result.agents
```

A plain-named agent whose status is an object: the TypeError's traceback from tidy_panes.py's dict lookup goes.

## tidy_status_object stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/tidy_panes.py", line 9, in <module>
-    reason = {"EMPTY": "empty: no agent started", "retired": "retired"}.get(agent_state(a, name)[0])
-TypeError: cannot use 'dict' as a dict key (unhashable type: 'dict')
+swarm: _tidy-panes: herdr's agent in pane w:2 has a status that is a list or an object
```
