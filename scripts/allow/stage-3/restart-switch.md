---
story: restart-switch
kind: stage
---

# restart runs in Go

swarm.sh restart now runs in the binary (cmd/swarm/restart.go, over internal/restart's Restart, Resume, Fresh and Settle), and restart_build's bash is gone but the one line upgrade_one's check runs (`_restart-check`).
Every restart fixture prints, exits and writes what it did, and makes the same gh and herdr calls in the same order, but for the two changes here.

- bash's read of herdr's agent list is on the foreground now.
  bash read it as `within ... | json ...`, a pipeline whose first stage is no child its shell waits on, so the read was a step of its own, labelled with that subshell's argv.
  The binary makes the call itself and waits on it, so the bash's `herdr agent list` step empties and calls:fg gains its line, first, where it ran.
  So it is for fx_restart_took, fx_restart_took_none, fx_restart_manual, fx_restart_manual_old, fx_restart_refused, fx_restart_reopen_fails, fx_restart_report_refused, fx_restart_late, fx_restart_goal and fx_restart_read_wait, and for the restarts in tests/diff_fixtures_clash.sh (fx_clash_restart, fx_clash_restart_apart) and tests/diff_fixtures_start_callers.sh (fx_start_restart_fresh).
  upg-diff-fixtures' upgrade_fresh restarts its no-session builder through upgrade, so its restart's read moves the same way, and its `_restart-check`, the binary's restart in check mode, now asks for herdr's version first, as restart's require_herdr does: calls:fg gains that `herdr --version` before the builder's first key.
  The calls restart_run made through its `( ... ) 2>&1 | tee` (the resumed builder's prompt to carry on, a fresh builder's start_agent) are on calls:fg on both trees on Linux, where CI runs, so they need no hunk.
  On macOS that pipeline shows as a step of its own too, so locally this entry leaves those calls red for the nine fixtures that run it.
- restart_body runs the binary's restart alone, and only on a tree with bin/ported/restart.
  On a tree without it, it runs nothing, as tests/diff_fixtures_restart.sh's fx_restart_body says, so against such a tree the whole run is new: the start's line and the restart line, the files a fresh start writes and the calls it makes.
  fx_restart_took_none's fresh restart through swarm.sh prints and writes the same on both trees, its calls moved only as the first point says.

## restart_took calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_took calls:fg

```diff
^
+herdr agent list
```

## restart_took_none calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_took_none calls:fg

```diff
^
+herdr agent list
```

## restart_manual calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_manual calls:fg

```diff
^
+herdr agent list
```

## restart_manual_old calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_manual_old calls:fg

```diff
^
+herdr agent list
```

## restart_refused calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_refused calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list #2

```diff
-herdr agent list
```

## restart_refused calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list #3

```diff
-herdr agent list
```

## restart_refused calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list #4

```diff
-herdr agent list
```

## restart_refused calls:fg

```diff
^
+herdr agent list
+herdr agent list
+herdr agent list
+herdr agent list
```

## restart_reopen_fails calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_reopen_fails calls:fg

```diff
^
+herdr agent list
```

## restart_report_refused calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_report_refused calls:fg

```diff
^
+herdr agent list
```

## restart_late calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_late calls:fg

```diff
^
+herdr agent list
```

## restart_goal calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_goal calls:fg

```diff
^
+herdr agent list
```

## restart_read_wait calls:[bash <tree>/bin/swarm.sh restart s1] herdr agent list

```diff
-herdr agent list
```

## restart_read_wait calls:fg

```diff
^
+herdr agent list
```

## restart_body stdout

```diff
^
+s1 w:11 claude:sonnet:high
+restarted: s1, a fresh code builder on sonnet in <root>/proj-wt/s1
```

## restart_body files

```diff
^
+written <root>/agents
+written <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.argv
+written <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.py
+written <root>/n
+written <root>/proj/.swarm/agents.tsv
+written <root>/proj/.swarm/briefs/s1.md
+written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/state/s1
+written <root>/proj/.swarm/versions/s1
+written <root>/proj/.swarm/zdotdir/s1/.zprofile
+written <root>/proj/.swarm/zdotdir/s1/.zshenv
```

## restart_body file:<root>/agents

```diff
^
+s1 w:11
```

## restart_body file:<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.argv

```diff
^
+python3
+-I
+<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.py
+claude
+--resume
+00000000-0000-4000-8000-000000000001
+--model
+sonnet
+--effort
+high
+--permission-mode
+auto
+--disallowedTools
+Bash(gh pr merge:*)
+--settings
+{"env":{"SWARM_AGENT":"s1"}}
```

## restart_body file:<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.py

```diff
^
+# swarm.sh's restore wrapper (resume_file): the session's ZDOTDIR made afresh, as clean_env makes an
+# agent's, and its allowlisted environment, then its arguments.
+import os, shutil, stat, sys
+z = '<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.zdotdir'
+old = os.umask(0o077)
+try:
+    os.mkdir(z, 0o700)
+except FileExistsError:
+    pass
+st = os.lstat(z)
+if not stat.S_ISDIR(st.st_mode) or st.st_uid != os.getuid():
+    sys.exit("swarm: " + z + " is not a folder of this user's, so the agent is not restored")
+os.chmod(z, 0o700)
+for e in os.listdir(z):
+    p = os.path.join(z, e)
+    if os.path.isdir(p) and not os.path.islink(p):
+        shutil.rmtree(p, ignore_errors=True)
+    else:
+        try:
+            os.unlink(p)
+        except FileNotFoundError:
+            pass
+for f, text in ((".zshenv", '__swarm_path="${PATH}"'), (".zprofile", '[[ -z "${__swarm_path}" ]] || export PATH="${__swarm_path}"')):
+    with os.fdopen(os.open(os.path.join(z, f), os.O_WRONLY | os.O_CREAT | os.O_TRUNC | os.O_NOFOLLOW, 0o600), "w") as out:
+        out.write(text + "\n")
+if set(os.listdir(z)) - {".zprofile", ".zshenv"}:
+    sys.exit("swarm: " + z + " holds more than its two files, so the agent is not restored")
+os.umask(old)
+keep = ['ANTHROPIC_MODEL', 'ANTHROPIC_SMALL_FAST_MODEL', 'ANTHROPIC_VERTEX_PROJECT_ID', 'AWS_PROFILE', 'AWS_REGION', 'CLAUDE_CODE_USE_BEDROCK', 'CLAUDE_CODE_USE_FOUNDRY', 'CLAUDE_CODE_USE_VERTEX', 'CLAUDE_CONFIG_DIR', 'CLAUDE_PROJECTS_DIR', 'CLOUD_ML_REGION', 'CODEX_HOME', 'DBUS_SESSION_BUS_ADDRESS', 'GH_CONFIG_DIR', 'GIT_CONFIG_GLOBAL', 'GIT_SSH_COMMAND', 'GNUPGHOME', 'HERDR_BIN_PATH', 'HERDR_ENV', 'HERDR_PANE_ID', 'HERDR_SOCKET_PATH', 'HERDR_TAB_ID', 'HERDR_WORKSPACE_ID', 'HOME', 'HTTPS_PROXY', 'HTTP_PROXY', 'LANG', 'LOGNAME', 'NODE_EXTRA_CA_CERTS', 'NO_PROXY', 'PATH', 'SSH_AUTH_SOCK', 'SSL_CERT_FILE', 'TERM', 'TMPDIR', 'USER', 'http_proxy', 'https_proxy', 'no_proxy']
+env = {k: v for k, v in os.environ.items() if k in keep or k.startswith(('LC_', 'SWARM_', 'XDG_'))}
+env.update(SWARM_PROJECT='<root>/proj', SWARM_RESUME='<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.argv', SHELL='/bin/zsh', ZDOTDIR='<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.zdotdir',
+           SWARM_GH_LOG='<root>/proj/.swarm/gh-calls.tsv', SWARM_GH_CALLER='s1', PATH=":".join(p for p in ('<tree>/bin/gh-shim', env.get("PATH", "")) if p))
+env.pop("SWARM_GH_VIA", None)
+env.pop("SWARM_RUN_TIMED", None)
+try:
+    env["GPG_TTY"] = os.ttyname(0)
+except OSError:
+    pass
+for n in ['HERDR_PANE_ID', 'HERDR_TAB_ID', 'HERDR_WORKSPACE_ID', 'HERDR_SOCKET_PATH', 'HERDR_BIN_PATH']:
+    if not env.get(n):
+        env.pop(n, None)
+os.execvpe(sys.argv[1], sys.argv[1:], env)
```

## restart_body file:<root>/n

```diff
^
+11
```

## restart_body file:<root>/proj/.swarm/agents.tsv

```diff
^
+2026-10-01	code	s1	claude	sonnet	high	sess-s1
+2026-12-23	code	s1	claude	sonnet	high	00000000-0000-4000-8000-000000000001
```

## restart_body file:<root>/proj/.swarm/briefs/s1.md

```diff
^
+Implement docs/stories/s1.md. Its **Done when** is the acceptance.
+
+Title your commit and PR with a plain description of the change.
+
+Rules: read AGENTS.md first. Delete docs/stories/s1.md in your PR, and nothing else under docs/stories/. Never merge, by any route (a human merges). The plugin's guard hook checks each Bash call, and these forms pass it. Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`. Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body "$(cat <<'EOF' ... EOF)"`. A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run. The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it. Wait with `<tree>/bin/swarm.sh wait-pr --head <sha> <PR URL>`, in the background, never a loop of your own. Never run pkill or killall, which can hit another session's process; kill by PID, the one you started ($!). Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf "$SP/$m"`, a path built from variables, stopped one on a prompt. Never touch real cloud or
+credentials. Open the PR against `main` as a draft (`gh pr create --draft`): its review's pass marks it ready for review, so nobody merges it before the review ends. If gh says the repo does not support draft PRs, open it without `--draft`. Before you push, for each function, command-line flag
+or error message the diff changes, re-read its header comment, error text and every README, doc, command
+or skill line that names it, and fix each one that no longer matches. Run `SWARM_STORY=s1 SWARM_PROJECT=<root>/proj <tree>/bin/swarm.sh codex-review main` before
+committing; fix real findings, decline nits with a reason, converge on one clean pass, and record the
+loop in the PR body. A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on this story with the reason the PR body names, or low value (a P3, or a case the builder shows cannot happen). A new P1 or P2 finding is never cleared this way, even when the body declines it. Stop the loop at a clean round, and name each finding it cleared and why in the PR body's codex section. Fix a new P1 or P2, or decline it with a reason, and run codex-review again. Run codex-review in the background (Bash run_in_background) and wait for it to finish: it can run for 10 minutes (twice that when codex times out and a fallback reviews in its place), longer than a foreground Bash call may last. Wait for codex-review to exit, and act on what it prints last: a usage or rate limit it prints early may be followed by a fallback's review. If it ends on codex's usage or rate limit or on "codex skipped: ...", do not run it again: a builder carries on without it, and the PR (or a reply, where there is none) says "codex skipped: usage limit", "codex skipped: rate limit" or "codex skipped: timed out", or "codex skipped: unreachable" when codex could not reach its provider. That skip line stands in for the clean round: commit, then push and open the PR. When it ends on "codex did not review: <why>" (codex asked for approval or input, or failed), codex reviewed nothing: do not run it again, and the PR says "codex skipped: <why>". That line stands in for the clean round too: commit, then push and open the PR. When codex-review prints "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", "codex unreachable" or "codex timeout"), a fallback agent reviewed in codex's place: its findings are codex's to act on, logged with --reviewer fallback, and the PR says "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", as printed) in place of codex skipped. A fallback's review is codex's: once one of its rounds is clean, commit, then push and open the PR. Start the project's own tests for the change in the background before you run codex-review, and let CI run the full suite. Then go in this order: run the codex loop above on the uncommitted change until a round is clean (or a skip line stands in for it, as above), commit, then push and open the PR without waiting for that test run to end. Leave that run going: it is the one run the stop before a push below does not cover. Say in the PR body which files had passed and that the run was still going. If a file fails later, fix it, commit and push. After review fixes, start the project's own tests for the change again in the background, and commit and push once the test files for what you changed (those you edited, and those that test the code you changed) have passed, or the run has gone on for `stall_minutes` (30 minutes), leaving the rest of the run going. Run a long test run in the background
+(Bash run_in_background), so its end wakes you, and act on its result when it ends. Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: kill it by the PID you started (`kill <pid>`), or stop its background task (the guard refuses pkill and killall). After the PR opens, push what is ready and put
+further points in the PR body, rather than a push for each: every push restarts CI. If `gh pr view --json mergeable` says
+CONFLICTING, merge origin/main into your branch, resolve it (keep both sides of any list), re-run
+the tests for the files you resolved and push: a conflicted PR runs no checks and waits forever. Merge origin/main into your branch only when the PR is CONFLICTING or a swarm.sh line tells you to (a Stacked line, a merge refusal, a nudge); never because the base moved: `swarm.sh merge` brings the base in at merge time, and each merge-in reruns CI. Once you have merged `origin/main` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI's full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved. Merge no other story's branch into yours, not even a parent's your branch starts on, unless a Stacked line in swarm.sh status or a restack nudge names it: a parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges. Wait on a PR's CI only with `<tree>/bin/swarm.sh wait-pr --head "$(git rev-parse HEAD)" <PR URL>` (in the background), never a loop of your own: on exit 1 fix the red check; on a conflict, do as above. When it exits 2 with `the PR's head is <X>, not <sha>`, the PR's branch is past your checkout (a merge GitHub made, or a push that did not land): pull it (`git pull --ff-only origin story/s1`), merge origin/main in if it asks, push, and wait again on the new HEAD. Its other exit 2s print why: on a timeout or no check runs, read the checks once (`gh pr checks <PR URL>`), fix a workflow that never started, else run wait-pr again; on a gh error, run it again. If it ends the same way twice, stop and say so in your reply. For a code change, prove each new or changed test can fail. Before the PR opens, do it in place: back up the file you fixed with cp, break the fix, see the test fail, then restore it with cp (never git checkout, which drops uncommitted work). After the PR opens, prove it on a copy of the worktree without .git, never in place. Make the copy in a new directory outside the worktree (`rsync -a --exclude .git <worktree>/ <copy>/`), as a copy inside it leaves the worktree dirty too; break the fix in the copy, run the test there and delete the copy, so the worktree stays clean for its review. Either way, paste each test's FAIL line (the line the run printed, with FAIL and the test's name) into the PR body. Before `gh pr create`, and before each push that adds a test, write the PR body to a file, run `<tree>/bin/swarm.sh fail-lines <body-file>` in the worktree and fix every line it prints: each names a new test whose FAIL line the body lacks. Push what is ready, and put further points in the PR body rather than in more pushes. Record it
+in the PR body. If you load the machine on purpose (stress loops, parallel test repeats, containers), use at most 4 CPUs in all, across everything you run at once (`docker run --cpus 4`, or that many loops). Cap your test runner's parallelism at 4 (its jobs or workers setting) too; it counts toward the same 4. Start each load process itself, with no wrapper that forks, record each `$!`, and give it a marker in its command line (an argument `s1-load`), or wrap each in `timeout <seconds>`. Never start load with run_in_background, which outlives the step so its trap never fires, unless it is wrapped in `timeout <seconds>` no longer than the check and you kill it when the check ends. Remove leftovers from an earlier step first (`docker rm -f $(docker ps -aq --filter label=swarm=s1)`). Name and label every container (`--name s1-load-<n> --label swarm=s1`), and remove them by that label in the trap, or use `--rm` and still remove them by name: killing the `docker run` client leaves the container running. Stop and remove what you started as soon as the check ends, with a trap that kills each recorded PID on EXIT, INT and TERM, and never leave it running between steps. Before you end any turn, check that none of it is still running, orphaned children too, which a load script that forks and exits leaves behind (`ps -p <pids>`, `pgrep -f '[s]1-load'`, killing what it finds by PID, `docker ps --filter label=swarm=s1`). Say in the PR how you loaded the machine. Never poll with a `pgrep -f` pattern that matches the poll's own command line or another poll's: such a loop finds itself or its twin and never ends. Poll the PIDs you recorded with `ps -p <pids>` (a later step's shell cannot `wait` on them), and find load by its `s1-load` marker with the bracketed pattern above, keeping the bare marker out of the poll's own command. When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR.
+
+# swarm-dev's rules
+
+Builders follow these rules before they write, and reviewers hold each PR to them.
+
+- When many failures look alike, fix their shared upstream cause first.
+  Why: patching each failure on its own leaves the cause in place to make the next one.
+- A narrow sample is not a conclusion: widen a mutation test, or a claim about which round or run something happened in, before you rely on it.
+  Why: the one case that passed says nothing about the cases nobody tried.
+- A claim checked against a stand-in (a mock, a sibling API, a narrower sample) is unverified: check it against the thing itself.
+  Why: the stand-in can agree while the real thing differs.
+- An audit or test scoped to one file, when the defect class spans many, is a finding: scope it to every file, or close the class at the type.
+  Why: a narrow audit reads as checked and hides the files it skipped, which is worse than no audit.
+- A new code path must enforce every rule the existing paths enforce.
+  Why: those rules are rarely written down where the new path can see them.
+- A zero or empty value shown to a person must say what it means. Fix every value of that kind at once, not only the one you found.
+  Why: a zero is fine in storage, but in a view it reads as "none happened" when the truth may be "not measured".
+- A repair path that changes something must say what it did.
+  Why: a fix that works silently looks like no fix, and someone fixes it again.
+- Never inspect a credential with a denylist, such as a grep that redacts; print an allowlist of its fields instead.
+  Why: a denylist leaks every field nobody thought to list.
+- A fork's "no secret, so skip and pass" path never shares the fail-closed guard.
+  Why: once they share code, a missing secret on the real repo passes as quietly as a fork's run does.
+- Match on exact records, never on a heuristic such as a unique truncated prefix.
+  Why: a prefix that is unique today matches the wrong record once the data grows.
+- Prove each new or changed test can fail: break what it guards and watch it go red. A builder's brief says where to break it.
+  Why: a test that still passes with its fix removed proves nothing.
+- Describe test coverage by the contract it checks, not by its line count.
+  Why: a count of test lines says nothing about which behaviour would go red.
+- Add no CI work that brings an ongoing LLM cost unless something material changes.
+  Why: that cost recurs on every run, whether or not the work still pays for itself.
+- Never generate load (stress loops, parallel test repeats, load containers) on the machine the swarm runs on; a check that needs load runs on another machine. If load does run here, the cap in a builder's brief holds it: at most 4 CPUs in all, torn down as soon as the check ends.
+  Why: all the swarm's agents share that machine, and load there slows or stalls every build.
+- Never read `~/.claude/projects` or any session log, yours or another agent's, unless your brief orders that read; then read only the log it names.
+  Why: a session log holds a whole conversation and anything printed in it, and the swarm's own tools already read what they need from it.
+
+## Handover
+
+You take this story over from a builder on sonnet, started again on sonnet by swarm.sh restart because its pane was gone and it left no session to resume.
+This worktree and its branch story/s1 are as that builder left them: carry on from them, and never
+start again from origin/main. The PR body lists every model that worked on this story on one line, the
+models line: `Models: sonnet`. If a PR is open, edit its body to add it (`gh pr edit --body-file`).
+
+### The story, as the board holds it
+
+---
+status: ready
+kind: code
+---
+
+# s1
+
+**Done when:**
+- it holds
+
+### The diff since 1f08f2ca39cd5984383f7e9e4bcaf7327c6e6b01, committed or not, untracked files too (its first 400 lines; `git diff 1f08f2ca39cd5984383f7e9e4bcaf7327c6e6b01` has the tracked files' all)
+
+```diff
+diff --git a/work.txt b/work.txt
+new file mode 100644
+index 0000000..59def1e
+--- /dev/null
++++ b/work.txt
+@@ -0,0 +1 @@
++s1-WORK
+```
+
+### Open findings
+
+No review findings on file.
+
+
+### Failing checks
+
+None failing on https://github.com/o/proj/pull/7.
```

## restart_body file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	restart	s1	w:lead	ok (fresh on sonnet: no session to resume) ~~ version=<version>
```

## restart_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh restart	pr list	graphql	-	0
+<time>	-	swarm.sh restart	pr checks	graphql	-	0
```

## restart_body file:<root>/proj/.swarm/state/s1

```diff
^
+w:11 s1
```

## restart_body file:<root>/proj/.swarm/versions/s1

```diff
^
+<version>
```

## restart_body file:<root>/proj/.swarm/zdotdir/s1/.zprofile

```diff
^
+[[ -z "${__swarm_path}" ]] || export PATH="${__swarm_path}"
```

## restart_body file:<root>/proj/.swarm/zdotdir/s1/.zshenv

```diff
^
+__swarm_path="${PATH}"
```

## restart_body calls:fg

```diff
^
+herdr agent list
+gh pr list -R <root>/origin.git --head story/s1 --state all --json state\,url\,autoMergeRequest
+herdr agent list
+herdr --version
+gh pr checks https://github.com/o/proj/pull/7 --json name\,bucket\,link --jq .\[\]\ \|\ select\(.bucket\ ==\ \"fail\"\)\ \|\ \"-\ \\\(.name\):\ \\\(.link\)\"
+herdr agent list
+herdr agent list
+herdr tab create --workspace w --cwd <root>/proj-wt/s1 --label s1 --no-focus
+herdr pane rename w:11 s1
+herdr pane run w:11 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/s1.1
+herdr pane wait-output w:11 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
+herdr agent start s1 --kind claude --pane w:11 --timeout 60000 -- --session-id 00000000-0000-4000-8000-000000000001 --model sonnet --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"s1\"\}\}
+herdr pane report-agent w:11 --source swarm --agent claude --state idle --seq <seq> --agent-session-id 00000000-0000-4000-8000-000000000001 -- python3 -I <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-000000000001.py claude --resume 00000000-0000-4000-8000-000000000001 --model sonnet --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"s1\"\}\}
+herdr agent get w:11
+herdr agent prompt w:11 $'Implement docs/stories/s1.md. Its **Done when** is the acceptance.\n\nTitle your commit and PR with a plain description of the change.\n\nRules: read AGENTS.md first. Delete docs/stories/s1.md in your PR, and nothing else under docs/stories/. Never merge, by any route (a human merges). The plugin\'s guard hook checks each Bash call, and these forms pass it. Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`. Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body "$(cat <<\'EOF\' ... EOF)"`. A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run. The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it. Wait with `<tree>/bin/swarm.sh wait-pr --head <sha> <PR URL>`, in the background, never a loop of your own. Never run pkill or killall, which can hit another session\'s process; kill by PID, the one you started ($!). Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf "$SP/$m"`, a path built from variables, stopped one on a prompt. Never touch real cloud or\ncredentials. Open the PR against `main` as a draft (`gh pr create --draft`): its review\'s pass marks it ready for review, so nobody merges it before the review ends. If gh says the repo does not support draft PRs, open it without `--draft`. Before you push, for each function, command-line flag\nor error message the diff changes, re-read its header comment, error text and every README, doc, command\nor skill line that names it, and fix each one that no longer matches. Run `SWARM_STORY=s1 SWARM_PROJECT=<root>/proj <tree>/bin/swarm.sh codex-review main` before\ncommitting; fix real findings, decline nits with a reason, converge on one clean pass, and record the\nloop in the PR body. A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on this story with the reason the PR body names, or low value (a P3, or a case the builder shows cannot happen). A new P1 or P2 finding is never cleared this way, even when the body declines it. Stop the loop at a clean round, and name each finding it cleared and why in the PR body\'s codex section. Fix a new P1 or P2, or decline it with a reason, and run codex-review again. Run codex-review in the background (Bash run_in_background) and wait for it to finish: it can run for 10 minutes (twice that when codex times out and a fallback reviews in its place), longer than a foreground Bash call may last. Wait for codex-review to exit, and act on what it prints last: a usage or rate limit it prints early may be followed by a fallback\'s review. If it ends on codex\'s usage or rate limit or on "codex skipped: ...", do not run it again: a builder carries on without it, and the PR (or a reply, where there is none) says "codex skipped: usage limit", "codex skipped: rate limit" or "codex skipped: timed out", or "codex skipped: unreachable" when codex could not reach its provider. That skip line stands in for the clean round: commit, then push and open the PR. When it ends on "codex did not review: <why>" (codex asked for approval or input, or failed), codex reviewed nothing: do not run it again, and the PR says "codex skipped: <why>". That line stands in for the clean round too: commit, then push and open the PR. When codex-review prints "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", "codex unreachable" or "codex timeout"), a fallback agent reviewed in codex\'s place: its findings are codex\'s to act on, logged with --reviewer fallback, and the PR says "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", as printed) in place of codex skipped. A fallback\'s review is codex\'s: once one of its rounds is clean, commit, then push and open the PR. Start the project\'s own tests for the change in the background before you run codex-review, and let CI run the full suite. Then go in this order: run the codex loop above on the uncommitted change until a round is clean (or a skip line stands in for it, as above), commit, then push and open the PR without waiting for that test run to end. Leave that run going: it is the one run the stop before a push below does not cover. Say in the PR body which files had passed and that the run was still going. If a file fails later, fix it, commit and push. After review fixes, start the project\'s own tests for the change again in the background, and commit and push once the test files for what you changed (those you edited, and those that test the code you changed) have passed, or the run has gone on for `stall_minutes` (30 minutes), leaving the rest of the run going. Run a long test run in the background\n(Bash run_in_background), so its end wakes you, and act on its result when it ends. Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: kill it by the PID you started (`kill <pid>`), or stop its background task (the guard refuses pkill and killall). After the PR opens, push what is ready and put\nfurther points in the PR body, rather than a push for each: every push restarts CI. If `gh pr view --json mergeable` says\nCONFLICTING, merge origin/main into your branch, resolve it (keep both sides of any list), re-run\nthe tests for the files you resolved and push: a conflicted PR runs no checks and waits forever. Merge origin/main into your branch only when the PR is CONFLICTING or a swarm.sh line tells you to (a Stacked line, a merge refusal, a nudge); never because the base moved: `swarm.sh merge` brings the base in at merge time, and each merge-in reruns CI. Once you have merged `origin/main` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI\'s full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved. Merge no other story\'s branch into yours, not even a parent\'s your branch starts on, unless a Stacked line in swarm.sh status or a restack nudge names it: a parent\'s code reaches your branch through its own PR, and an unmerged parent\'s branch merged in holds the dropped-lines check until that parent merges. Wait on a PR\'s CI only with `<tree>/bin/swarm.sh wait-pr --head "$(git rev-parse HEAD)" <PR URL>` (in the background), never a loop of your own: on exit 1 fix the red check; on a conflict, do as above. When it exits 2 with `the PR\'s head is <X>, not <sha>`, the PR\'s branch is past your checkout (a merge GitHub made, or a push that did not land): pull it (`git pull --ff-only origin story/s1`), merge origin/main in if it asks, push, and wait again on the new HEAD. Its other exit 2s print why: on a timeout or no check runs, read the checks once (`gh pr checks <PR URL>`), fix a workflow that never started, else run wait-pr again; on a gh error, run it again. If it ends the same way twice, stop and say so in your reply. For a code change, prove each new or changed test can fail. Before the PR opens, do it in place: back up the file you fixed with cp, break the fix, see the test fail, then restore it with cp (never git checkout, which drops uncommitted work). After the PR opens, prove it on a copy of the worktree without .git, never in place. Make the copy in a new directory outside the worktree (`rsync -a --exclude .git <worktree>/ <copy>/`), as a copy inside it leaves the worktree dirty too; break the fix in the copy, run the test there and delete the copy, so the worktree stays clean for its review. Either way, paste each test\'s FAIL line (the line the run printed, with FAIL and the test\'s name) into the PR body. Before `gh pr create`, and before each push that adds a test, write the PR body to a file, run `<tree>/bin/swarm.sh fail-lines <body-file>` in the worktree and fix every line it prints: each names a new test whose FAIL line the body lacks. Push what is ready, and put further points in the PR body rather than in more pushes. Record it\nin the PR body. If you load the machine on purpose (stress loops, parallel test repeats, containers), use at most 4 CPUs in all, across everything you run at once (`docker run --cpus 4`, or that many loops). Cap your test runner\'s parallelism at 4 (its jobs or workers setting) too; it counts toward the same 4. Start each load process itself, with no wrapper that forks, record each `$!`, and give it a marker in its command line (an argument `s1-load`), or wrap each in `timeout <seconds>`. Never start load with run_in_background, which outlives the step so its trap never fires, unless it is wrapped in `timeout <seconds>` no longer than the check and you kill it when the check ends. Remove leftovers from an earlier step first (`docker rm -f $(docker ps -aq --filter label=swarm=s1)`). Name and label every container (`--name s1-load-<n> --label swarm=s1`), and remove them by that label in the trap, or use `--rm` and still remove them by name: killing the `docker run` client leaves the container running. Stop and remove what you started as soon as the check ends, with a trap that kills each recorded PID on EXIT, INT and TERM, and never leave it running between steps. Before you end any turn, check that none of it is still running, orphaned children too, which a load script that forks and exits leaves behind (`ps -p <pids>`, `pgrep -f \'[s]1-load\'`, killing what it finds by PID, `docker ps --filter label=swarm=s1`). Say in the PR how you loaded the machine. Never poll with a `pgrep -f` pattern that matches the poll\'s own command line or another poll\'s: such a loop finds itself or its twin and never ends. Poll the PIDs you recorded with `ps -p <pids>` (a later step\'s shell cannot `wait` on them), and find load by its `s1-load` marker with the bracketed pattern above, keeping the bare marker out of the poll\'s own command. When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR.\n\n# swarm-dev\'s rules\n\nBuilders follow these rules before they write, and reviewers hold each PR to them.\n\n- When many failures look alike, fix their shared upstream cause first.\n  Why: patching each failure on its own leaves the cause in place to make the next one.\n- A narrow sample is not a conclusion: widen a mutation test, or a claim about which round or run something happened in, before you rely on it.\n  Why: the one case that passed says nothing about the cases nobody tried.\n- A claim checked against a stand-in (a mock, a sibling API, a narrower sample) is unverified: check it against the thing itself.\n  Why: the stand-in can agree while the real thing differs.\n- An audit or test scoped to one file, when the defect class spans many, is a finding: scope it to every file, or close the class at the type.\n  Why: a narrow audit reads as checked and hides the files it skipped, which is worse than no audit.\n- A new code path must enforce every rule the existing paths enforce.\n  Why: those rules are rarely written down where the new path can see them.\n- A zero or empty value shown to a person must say what it means. Fix every value of that kind at once, not only the one you found.\n  Why: a zero is fine in storage, but in a view it reads as "none happened" when the truth may be "not measured".\n- A repair path that changes something must say what it did.\n  Why: a fix that works silently looks like no fix, and someone fixes it again.\n- Never inspect a credential with a denylist, such as a grep that redacts; print an allowlist of its fields instead.\n  Why: a denylist leaks every field nobody thought to list.\n- A fork\'s "no secret, so skip and pass" path never shares the fail-closed guard.\n  Why: once they share code, a missing secret on the real repo passes as quietly as a fork\'s run does.\n- Match on exact records, never on a heuristic such as a unique truncated prefix.\n  Why: a prefix that is unique today matches the wrong record once the data grows.\n- Prove each new or changed test can fail: break what it guards and watch it go red. A builder\'s brief says where to break it.\n  Why: a test that still passes with its fix removed proves nothing.\n- Describe test coverage by the contract it checks, not by its line count.\n  Why: a count of test lines says nothing about which behaviour would go red.\n- Add no CI work that brings an ongoing LLM cost unless something material changes.\n  Why: that cost recurs on every run, whether or not the work still pays for itself.\n- Never generate load (stress loops, parallel test repeats, load containers) on the machine the swarm runs on; a check that needs load runs on another machine. If load does run here, the cap in a builder\'s brief holds it: at most 4 CPUs in all, torn down as soon as the check ends.\n  Why: all the swarm\'s agents share that machine, and load there slows or stalls every build.\n- Never read `~/.claude/projects` or any session log, yours or another agent\'s, unless your brief orders that read; then read only the log it names.\n  Why: a session log holds a whole conversation and anything printed in it, and the swarm\'s own tools already read what they need from it.\n\n## Handover\n\nYou take this story over from a builder on sonnet, started again on sonnet by swarm.sh restart because its pane was gone and it left no session to resume.\nThis worktree and its branch story/s1 are as that builder left them: carry on from them, and never\nstart again from origin/main. The PR body lists every model that worked on this story on one line, the\nmodels line: `Models: sonnet`. If a PR is open, edit its body to add it (`gh pr edit --body-file`).\n\n### The story, as the board holds it\n\n---\nstatus: ready\nkind: code\n---\n\n# s1\n\n**Done when:**\n- it holds\n\n### The diff since 1f08f2ca39cd5984383f7e9e4bcaf7327c6e6b01, committed or not, untracked files too (its first 400 lines; `git diff 1f08f2ca39cd5984383f7e9e4bcaf7327c6e6b01` has the tracked files\' all)\n\n```diff\ndiff --git a/work.txt b/work.txt\nnew file mode 100644\nindex 0000000..59def1e\n--- /dev/null\n+++ b/work.txt\n@@ -0,0 +1 @@\n+s1-WORK\n```\n\n### Open findings\n\nNo review findings on file.\n\n\n### Failing checks\n\nNone failing on https://github.com/o/proj/pull/7.' --wait --until working --until blocked --timeout 60000
```

## clash_restart calls:[bash <tree>/bin/swarm.sh restart clash-start-with-a-slug-past-the-cut-one] herdr agent list

```diff
-herdr agent list
```

## clash_restart calls:fg

```diff
^
+herdr agent list
```

## clash_restart_apart calls:[bash <tree>/bin/swarm.sh restart clash-start-with-a-slug-past-the-cut-one] herdr agent list

```diff
-herdr agent list
```

## clash_restart_apart calls:fg

```diff
^
+herdr agent list
```

## start_restart_fresh calls:[bash <tree>/bin/swarm.sh restart s] herdr agent list

```diff
-herdr agent list
```

## start_restart_fresh calls:fg

```diff
^
+herdr agent list
```

## upgrade_fresh calls:[/usr/bin/bash <tree>/bin/swarm.sh restart b1] herdr agent list

```diff
-herdr agent list
```

## upgrade_fresh calls:fg

```diff
 herdr agent list
 gh pr list -R <root>/h/origin.git --head story/b1 --state all --json state\,url\,autoMergeRequest
 herdr agent list
+herdr --version
 herdr pane process-info --pane w:b1
 herdr pane send-keys w:b1 ctrl+c ctrl+c
 herdr pane process-info --pane w:b1
 herdr pane close w:b1
+herdr agent list
 gh pr list -R <root>/h/origin.git --head story/b1 --state all --json state\,url\,autoMergeRequest
 herdr agent list
 herdr --version
```
