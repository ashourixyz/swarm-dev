---
story: findings-port
kind: stage
---

# swarm.sh findings runs in Go

swarm.sh findings now runs in the binary (cmd/swarm/findings.go, its rules in internal/findings and internal/faillines), where bash's findings and fail_lines in bin/lib/reports.sh ran.
It prints the same lines, writes the same gh-calls.tsv rows and exits the same way on fx_findings, fx_findings_no_scan, fx_findings_diff_refused, fx_findings_bad and fx_findings_body.
The fixtures are in tests/diff_fixtures_findings.sh.
Three things differ, and none is a lost line of findings' own output.

bash read the head's check runs through a process substitution, `< <(gh api ... | python3 ...)`, which the run places as a background step of its own.
The Go makes the same call, with the same arguments and in the same place, in the foreground.
So it moves from its own step to calls:fg, after the PR's pulls/<n> read, on every fixture that gets that far.

On fx_findings_bad, a gh that failed left swarm.sh's json helper nothing to read, and Python printed a traceback before findings died.
The fixture folds each traceback into one `<python traceback>` line.
The Go reads gh's JSON itself, so it prints no traceback (P14); gh's own line and the die line after it are the same, and so is the exit.

Also on fx_findings_bad, `findings proj` with no <pr> died in bash's `${2:?pr}`, whose line names a line of bin/swarm.sh: `<tree>/bin/swarm.sh: line <n>: 2: pr`.
The Go dies with `swarm: usage: swarm.sh findings <repo> <pr>`, and still exits 1.

## findings calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs?per_page=100] gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100

```diff
-gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings calls:fg

```diff
 gh api repos/o/r/pulls/7
+gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_no_scan calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs?per_page=100] gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100

```diff
-gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_no_scan calls:fg

```diff
 gh api repos/o/r/pulls/7
+gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_diff_refused calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs?per_page=100] gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100

```diff
-gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_diff_refused calls:fg

```diff
 gh api repos/o/r/pulls/7
+gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_body calls:[bash <tree>/bin/gh-shim/gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs?per_page=100] gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100

```diff
-gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_body calls:fg

```diff
 gh api repos/o/r/pulls/7
+gh api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs\?per_page=100
```

## findings_bad stdout

```diff
 none of the git remotes configured for this repository point to a known GitHub host
-<python traceback> json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)
 swarm: no GitHub origin for <root>/noorigin
```

```diff
 gh: Not Found (HTTP 404)
-<python traceback> json.decoder.JSONDecodeError: Expecting value: line 1 column 1 (char 0)
 swarm: cannot read o/r#8
```

```diff
-<tree>/bin/swarm.sh: line <n>: 2: pr
+swarm: usage: swarm.sh findings <repo> <pr>
```
