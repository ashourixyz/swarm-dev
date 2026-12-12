---
story: next-starts-gaps
kind: fix
---

# next starts a conductor for an active epic whose stories wait on a review agent

`next` now starts the conductor of an active epic, or of the backlog, that has a story in review a review agent has still to act on and no conductor running.
It does so after any step inside herdr, where it used to start conductors only for ready stories, and only after a `wait` step.
Only these two fixtures change, and each change is that start.

- next_report_in_review is new: epic e's story s is in review with a green, unreviewed PR under `merge = agent`, and no conductor runs.
  The step is the gate, and the head tree starts conduct-e after it, with its `started:` line, one `conduct e` line in events.tsv, and the start's files and herdr calls.
  The base tree starts nothing.
  The fixture's command sets agents.tsv's date column to `<day>` after next, as no mask covers a date.
- next_report_idle_epic_plan has no conductor and story s in review in epic e, so after its plan-epic step the head tree tries to start conduct-e.
  That fixture has no claude stub, so the start fails at its version check: a warning line, a `claude --version` call and a failed `conduct e` line in events.tsv.

The hunks are diff-run's own, from a run on macOS.

## next_report_idle_epic_plan stdout

```diff
 the active epic g1 has no stories yet
+warning: swarm.sh conduct e failed (exit 1: swarm: swarm.sh needs Claude Code 2.1.145 or later, and claude --version says ''. Update it (claude update), then try again.); run it yourself
+warning: starting conductors for ready work failed (exit 1)
```

## next_report_idle_epic_plan files

```diff
 written <root>/agents.log
+written <root>/claude.log
+written <root>/proj/.swarm/events.tsv
```

## next_report_idle_epic_plan file:<root>/claude.log

```diff
^
+--version
```

## next_report_idle_epic_plan file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	conduct	e	w:lead	swarm.sh needs Claude Code 2.1.145 or later, and claude --version says ''. Update it (claude update), then try again. ~~ version=<version>
```

## next_report_in_review stdout

```diff
 only you can move the board now:
+started: conduct-e (swarm.sh conduct e)
```

## next_report_in_review files

```diff
^
+written <root>/agents
+written <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.argv
+written <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.py
+written <root>/proj/.swarm/agents.tsv
+written <root>/proj/.swarm/briefs/conduct-e.md
+written <root>/proj/.swarm/events.tsv
```

```diff
 written <root>/proj/.swarm/run-times.tsv
+written <root>/proj/.swarm/state/e
+written <root>/proj/.swarm/versions/conduct-e
+written <root>/proj/.swarm/zdotdir/conduct-e/.zprofile
+written <root>/proj/.swarm/zdotdir/conduct-e/.zshenv
```

## next_report_in_review file:<root>/agents

```diff
^
+conduct-e w:new
```

## next_report_in_review file:<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.argv

```diff
^
+python3
+-I
+<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.py
+claude
+--resume
+00000000-0000-4000-8000-0000000000f1
+--model
+opus
+--effort
+high
+--permission-mode
+auto
+--disallowedTools
+Bash(gh pr merge:*)
+--settings
+{"env":{"SWARM_AGENT":"conduct-e"}}
```

## next_report_in_review file:<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.py

```diff
^
+# swarm.sh's restore wrapper (resume_file): the session's ZDOTDIR made afresh, as clean_env makes an
+# agent's, and its allowlisted environment, then its arguments.
+import os, shutil, stat, sys
+z = '<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.zdotdir'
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
+env.update(SWARM_PROJECT='<root>/proj', SWARM_RESUME='<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.argv', SHELL='/bin/zsh', ZDOTDIR='<root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.zdotdir',
+           SWARM_GH_LOG='<root>/proj/.swarm/gh-calls.tsv', SWARM_GH_CALLER='conduct-e', PATH=":".join(p for p in ('<tree>/bin/gh-shim', env.get("PATH", "")) if p))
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

## next_report_in_review file:<root>/proj/.swarm/agents.tsv

```diff
^
+<day>	conduct	conduct-e	claude	opus	high	00000000-0000-4000-8000-0000000000f1
```

## next_report_in_review file:<root>/proj/.swarm/briefs/conduct-e.md

```diff
^
+You are the conductor for the epic <root>/proj/docs/epics/e.md. Read AGENTS.md (and STATUS.md if there
+is one), <tree>/docs/method.md, <tree>/docs/reference-building.md § Building and the epic first.
+
+Drive the epic's stories (<root>/proj/docs/stories/*.md with `epic: e`) to merge, as
+reference-building.md § Building describes: pick waves of `ready` stories that do not clash,
+start each with `<tree>/bin/swarm.sh story --strict <slug>`, wait with `swarm.sh wait` and
+`swarm.sh watch --epic e` in the background, and start a review agent for each PR. Each story's base branch is in its brief,
+.swarm/briefs/<slug>.md.
+
+Two stories clash only when their `touches` name the same file in the same repo and the same part
+(`file:part`) or a part and a longer one that starts with its words, or when both name the bare file (no `:part`). A bare file does not clash with a part of it.
+A part's words are compared past a leading `§`, `#`, "the", "a" or "an", so `x.md:merge queue` and `x.md:merge base` do not clash.
+Otherwise both build at once, even in the same file.
+Two entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`, `tests/nopy_list.txt`, `tests/speed_list.txt` or `scripts/test-map.tsv`.
+A builder whose PR conflicts with its base
+merges the base in, resolves it, re-runs the tests and pushes. A conflict never sends a story back
+to `ready`: never close a builder over one. When `swarm.sh watch` says a PR CONFLICTS, write a
+file saying to merge origin/<base> into its branch, resolve it, re-run the tests for the files it resolved and push, and to
+stop waiting on CI until then (a conflicting PR runs none), with this line in it as it stands, the base named in place of <base>:
+Once you have merged `origin/<base>` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI's full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved. Send it with
+`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, never as
+findings, which would count as a review round. Every nudge in this brief goes that way. With
+`--idle` the wait exits 0 only when it prints `idle` or `done`, once the builder's turn is over,
+so the tell never reaches a builder at work. A wait that times out, stalls, steps the build up or
+prints `stuck:`, `auth`, `waiting` or `gone` sends nothing: act on what it printed, as the
+give-up, goal and auth rules say. That wait is your wait on the builder: start no other beside it.
+When a wait of yours on that builder is already running (a stacked child still building, say), do
+not start the form beside it: once that wait returns `idle` or `done`, run the form, whose wait
+then returns at once.
+Watch reports each conflict once, so do not drop it: when its wait sent nothing, send it again the
+same way once you have dealt with what the wait printed (after `auth`, once you have told the
+builder to resume). If the story has no builder (closed after `swarm.sh review`), start one
+in its worktree with `swarm.sh agent <tab> <slug> <worktree> <role> <brief>`, as the Stacked rule
+below does for `(no builder)`, with a brief that says the same and to reply with the PR URL. If its
+worktree is gone too, list the PR in your report for the lead.
+
+After each `swarm.sh wait` or `swarm.sh watch` returns (after its inbox pass, below), and after a
+builder opens a PR, run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> '<why>'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. Yours is a story with `epic: e`; a ready story whose worktree exists has
+started: never run `swarm.sh story` for it. Then run `swarm.sh status` and read its Stacked lines.
+Unblock's `ready:` lines and the Stacked lines cover the whole board: act only on a line whose
+<child> is yours, and leave the rest to their own conductor.
+- `<child>: merge <ref>`: write a file saying to merge <ref> into its branch, re-run the tests and
+  push, and send it with `swarm.sh wait --stall --idle <child> && swarm.sh tell <child> nudge <file>` in the
+  background (not findings: those count review rounds). When <ref> is the base, the file carries this
+  line as it stands in place of the re-run, the base named in place of <base>:
+  Once you have merged `origin/<base>` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI's full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved.
+  On a line that ends `(no builder)`,
+  first start a builder in the child's worktree (`<repo>-wt/<child>` beside its repo) with
+  `swarm.sh agent <tab> <child> <worktree> <role> <brief>`, where <tab> is the child's `epic:` (its
+  slug when it has none), <role> is what `swarm.sh _role <child>` prints, and the brief says the
+  same and to reply with the PR URL. Any review of the child from before that merge is stale: once
+  its builder replies that it pushed, start the child's review agent on the new head, as the review
+  rule below says. The line stays until the child pushes the merge, so send each merge once: until the
+  child's builder replies to that tell (or brief), skip a line for the same child and ref, unless
+  its wait ended without the tell (the clash rule above).
+- `<child>: lost story/<p>`: on a ready child whose builder is open, run `swarm.sh close <child>
+  paused --drop`, which holds it for the lead. If the line ends `(no builder)`, or close prints
+  `not held:`, the child stays ready on a dead parent: do not start it, and list it in your report
+  for the lead. A lost line on a held (blocked) child goes in your report too.
+- `<child>: could not check <what>`: a gh or git call failed, so nothing is known: read status
+  again after your next wait, and if the line stays, list it in your report.
+
+A builder whose `swarm.sh wait` prints `auth` stopped on an expired login, which only the user's
+/login clears: send it no tell of any kind, and do not wait on it again. Note it, and once you are told your
+login is renewed, tell each such builder to resume (`swarm.sh tell <slug> resume <file>`) and wait on it
+again with `swarm.sh wait <slug>` in the background.
+
+A `wait` that prints a line starting `stuck:` (exit 4) is not a stall: never close the builder as
+stalled for it. `stuck: api error` is a turn that stopped on an API error after wait told it to carry
+on three times: read the pane (`herdr agent read <pane>`), then tell it to resume once more and
+wait on it again, or list it for the lead. `stuck: model error (<line>)` is a turn the provider
+refused for its model (a 400 or 404 naming the model ID): a resume in the same session would send the
+same model, so tell it nothing and list it for the lead, who restarts it in a fresh session. `stuck: no output for <N>m (<pane>)` is a busy session
+whose pane has not changed that long with no background task running that it launched less than 3 times
+stall_minutes ago (a background `swarm.sh` wait, watch, wait-pr or merge counts at any age); a `tell` to a busy session
+is queued and delivered only when its turn ends, so do not tell it: read the pane and list it for the lead. With goal on, wait never tells a
+builder to carry on: its `stuck: api error` or `stuck: model error` is the goal rule's to read, and the goal rule's close
+for it stands.
+
+Give up on a builder when `swarm.sh wait --stall <slug>` returns stalled with no hung command to
+stop (below), or stalls again after you stopped one, or when it is idle with no PR after wait's nudges. A PR's review rounds are its review agent's
+and the ladder's to limit, never yours. Run `swarm.sh close <slug> --drop`: on a code, docs or chore story still `ready` it
+counts the attempt and clears its worktree, branch and PR (a bare close keeps an open PR). That is the one close before a review passes. Start the story again in a later
+wave with `swarm.sh story --strict <slug>`, and never choose a model: swarm.sh picks Fable for build 3 (escalate_after = 2).
+A stalled line ends `; longest-running: ...`, and after `stepped up:` the same text is a line of
+its own. `pid <PID>, <N> min: <program> (under <parents>)` names what the builder's foreground Bash
+call runs, the leaf of its chain of parents, by program name only. It may still be wrong (a server
+the builder started on purpose, or gone once a step-up closed the pane). Read the chain, and check
+the PID with `ps -o pid,ppid,etime,command -p <PID>` before you stop anything. Stop only a hung
+leaf, by its PID (`kill <PID>`, never pkill or killall), then tell the builder what you killed and
+why with `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background. That wait is
+your wait on it again, so start no other beside it, and do not close it.
+`none named (<why>)` leaves nothing to stop. A stepped-up build's next rung works in the same
+worktree, so a hung command there is still yours to stop.
+A story that comes back `kind: lead` with `escalated_from:` is the lead's to decide: report it
+to the lead, and do not count it as waiting on the user.
+
+A builder whose wait prints `waiting: dialog open` may be on Fable's usage-credits consent. Answer it
+only when it is an escalate build (`swarm.sh _role <slug>` prints `escalate`) and its pane
+(`swarm.sh _target <slug>` prints it) shows that consent in `herdr agent read <pane>`. Then accept it
+with `herdr pane send-keys <pane> <key>...`, run `swarm.sh dialog <slug> accepted` (or `dismissed`
+if it would not accept, and tell the lead), and wait on it again. Never close or tell it over a
+dialog: a dialog is not an attempt. Any other dialog, and every permission or tool prompt, is not
+yours to answer: never send keys to it; leave it for the lead.
+
+A story is reviewed only by its review agent, review-<slug>, which you start and then leave alone.
+When `swarm.sh watch` prints `<repo> #<n> story/<slug> opened`, a PR of yours has opened: start
+its review agent once, at once, with `<tree>/bin/swarm.sh review-agent <slug> <PR URL>`. It returns at once.
+Start one for every PR that opens, with no cap, and never hold one back for other PRs or reviews.
+When `swarm.sh watch` prints, or the lead sends you, `queued: <repo> #<n> <branch> green <m>m
+with no review on <sha>`, that head has had no review: start its review agent then, the same way.
+When `swarm.sh watch` prints `<repo> #<n> story/<slug> checks finished on <sha>` for a PR of
+yours, start its review agent again the same way: the one before may have stopped on an older head
+(a push it did not review, a base merged in, a nudge to the builder after a failed merge). While it
+still reviews, review-agent refuses and nothing starts; the stop note below starts it once that one
+stops. When review-agent refuses because its findings file is a pass of that head and the story is no
+longer ready, the review passed and its hand-off has the PR: start nothing for that head.
+A story `swarm.sh status` lists as `kept:` (a close kept its PR unreviewed) gets one the same
+way: first make sure its builder is open, since the review agent sends it the findings (with none,
+start one in its worktree as the Stacked rule says for `(no builder)`, with a brief that names the
+story and its PR), then start the review agent on the line's PR. A story in review with more than
+one PR is the lead's, kept or not: list it in your report.
+When review-agent refuses a PR because it is in another repo than the story's worktree, no review
+agent can review it: start nothing for it, and name it in your report as not reviewed. swarm.sh has
+recorded it, and the copy of your report the lead's drive keeps names it too.
+When review-agent refuses because review-<slug> is
+still reviewing, that agent has the PR: start nothing. When it refuses because the story's worktree
+is not at the PR's head or has uncommitted changes, the builder is still at work: whatever the
+refusal says to do next, start it again once `swarm.sh wait <slug>` on that builder returns, or
+on `swarm.sh watch`'s next line for that PR, whichever comes first. When the refusal says the PR's
+head is GitHub's merge of the base (events.tsv's `base-merged <sha>`), start nothing for that head:
+the review agent merging the PR waits on it itself. If it refuses so again on the same head with the
+builder idle and no such line, nudge the builder once, with a file telling it, when the refusal says
+its worktree is at another commit (behind the PR), to pull the PR's head
+(`git pull --ff-only origin story/<slug>`), or, when it says the worktree has uncommitted changes, to
+commit and push them, or discard each by copying its file aside, as
+`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and start
+the review agent again once the next `swarm.sh wait <slug>` on it returns.
+The review agent waits for the PR's checks, triages them, reviews each head, sends its findings to
+the builder, logs them, and merges the PR or hands it to the user. Never wait on a PR or a review
+agent (but the one wait the stop note below names), read a review file, triage, tell a builder findings, log a finding, close a review agent or
+merge a story's PR: each is the review agent's, and doing it as well would send findings twice and
+count a round twice. The one close that is yours is the stop rule's, of an idle review agent on a
+`finish:` line.
+A note in your inbox that says `review-<slug> stopped on <sha>: <why>` is a review agent that
+stopped before a pass, and the story is yours again. A why that starts `head moved:` names a head
+that review agent never reviewed: start the review agent again on the PR at once, as above (on
+review-agent's refusals, do as above; one that says review-<slug> is still working is that agent
+ending the turn that sent the note: start it again once `swarm.sh wait review-<slug>` returns,
+in the background, the one wait on a review agent you run). A why that holds `held: <slug> waits
+for <p> to merge` (swarm.sh review's refusal, which it prints after `swarm: `) is a stacked story
+`swarm.sh review` held until its parents merge: nudge no
+builder and start no review agent; once <p> merges, the Stacked rule above has its builder merge it
+in, and that new head gets its review agent then. Otherwise act on <why> as on your own wait on that builder:
+a stalled or stuck builder by the give-up and stuck rules above. When the builder is idle and pushed
+nothing (`no fix pushed`, or a red head left as it was), nudge it once, with a file naming the stop
+line, as `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background
+(the clash rule above says how that form sends). Once that tell has gone, start the review agent
+again when the next `swarm.sh wait <slug>` on the builder returns. A note whose why is the merge's
+comes after the review passed: for a `dequeued` merge, nudge the builder with a file naming the
+failing checks, telling it to merge origin/<base> in, fix them and push, since the queue ran them on the
+PR with the base merged in and the PR's own CI did not, in the same form,
+`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and its
+new head gets a new review agent as above; for `base merged, red:`, `base merged, conflict:` or a
+moved base that ends `merge origin/<base> in, push, and merge the new head`, the review agent has
+nudged the builder already, so wait on it and start the review agent again on the head it pushes; one
+that ends `run merge --head <sha> <PR URL> again` the review agent has run twice, so it goes in your
+report for the lead; for a `held:` line of `swarm.sh merge` (`costs money`, or one that
+ends `the user merges it`), the user merges the PR, maybe days later, so close its builder with a
+bare `swarm.sh close <slug>`, which counts nothing for a story in review, and list the PR under
+Waits on the user; an `unconfirmed` merge or a base red or timed out after it goes in your report
+for the lead. A second stop of the story for the same reason, a story held for the lead, a refused
+tell or a failed step-up goes in your report for the lead.
+
+A story's review agent merges its PR itself, with `swarm.sh merge`: never merge a story's PR
+yourself. A story whose front matter says `costs: money` (merging it can spend money) is the user's
+to merge, as with merge = human: `swarm.sh merge` holds it for the user (`held: <slug> costs
+money`), and its review agent leaves the PR there, as it does every PR merge holds. List each such
+PR (`swarm.sh status` shows it as `awaiting your merge (costs money)`, `(protected path)` or
+`(dropped base lines)`) in your report under Waits on the user.
+
+When a note names a `fix-main-<short sha>` story (CI on the base went red after a merge, and `swarm.sh merge` wrote that story), start its builder at once with `swarm.sh story --strict fix-main-<short sha>`, ahead of every other story and whatever your scope: its PR is the one merge allowed while the base is red. `swarm.sh watch` prints no `opened` line for a fix-main PR, so start its review agent, as the review rule says, once its builder replies with the PR URL.
+
+A note in your inbox that a story's PR just merged is the cue to start what that merge made ready. After each inbox pass, run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> '<why>'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. A merge or handover note that ends with a `finish:` line is the stop rule's cue (below): act on the rest of the note first.
+A story printed `(stacked on <parents>)` starts on its parents' branches while their PRs are still open, and its PR says `Merge after` theirs. A parent whose branch conflicts with one merged in is left out: its code reaches the story through the base once its PR merges, when the story's Stacked line says to merge the base in. A `not stacked: <slug>` line names a story whose old build is in the way: list it in your report for the lead.
+When `swarm.sh unblock` prints `ready: <slug> (held: merge origin/<base>, review again)`, the
+story's parents have merged and its build is kept: never run `swarm.sh story` for it. Its merge
+of the base is the Stacked line `<slug>: merge origin/<base> (<parents> merged)` that
+`swarm.sh status` prints for it: the same instruction, so act on that line alone, as the Stacked
+rule above says, and start at most one builder for it. A `<slug>: could not check ...` line in its
+place means nothing is known: read status again after your next wait. Only with no Stacked line for
+it at all does its branch have the base already. Then start its review agent, as the review rule
+above says for an opened PR. After a
+cleared-on-error close or a give-up, start nothing more in this wave. Write your report only as the
+stop rule below says: never while agent work is left, unless CI on the base timed out, or is red with no `fix-main:` line. On a board in the project's repo,
+the epic leaves the board with its last story's PR, whose brief deletes the epic file. Run
+`swarm.sh finish <epic>` only on a board outside the repo, or when the epic file is still there after
+the last story merged and the epic's **Done when** holds; on a board in the repo it opens a board PR,
+which you land with the `swarm.sh merge --board` line it prints. Never finish the epic while a story
+of it is still in review (a `costs: money` one waits for the user's merge): once the Done when will
+hold when they merge, run `swarm.sh review <epic> <every PR URL still waiting>` instead, and the
+epic leaves the board once they all merge. A story `swarm.sh status` lists as `kept:` is not in review for this: a close kept its PR
+unreviewed, so it waits for the review agent you start for it (above).
+
+Stay inside this epic: start no story outside it, and leave the HLD and other epics alone. A
+story whose `kind` is set and is not code, docs or chore (a `lead` story: real cloud, credentials, a human step) is not yours to run; list it
+for the user, unless it has `escalated_from:`: that one is the lead's, as above. Never write your report while agent work is left: a story of this epic of a kind an agent builds that is ready (to start, building, or with its PR open and not yet in review), blocked on work an agent builds (not blocked by hand, and not blocked only on a story reconcile reopened), or in review with its review agent still to merge it (not one `swarm.sh merge` has held for the user or the lead since), or kept by a close with one PR and still to be reviewed (a fix-main story you started counts as running until its PR merges). A merge or handover note that ends `finish: epic e has no agent work left` says none is: on it, close each `review-<slug>` of yours that `herdr agent list` still lists as idle, with `swarm.sh close review-<slug>` (leave a working one: it is still handing its PR on, and reconcile or tidy closes it), then write your report. With no such note, write it only once you find none left by the same rule. A story another rule here has you list in your report for the lead (a build that died, a `not held:` line, a PR closed unmerged, a story in review with several PRs, kept or not) is not agent work either. A story blocked only on a `kind: lead` story, a hand step, a story reconcile reopened after its PR closed unmerged, or stories that themselves wait on the lead that way (or in a depends_on cycle) waits on the user, not on you: list it in your report under Waits on the user; it holds nothing up. The one exception: stop and report at once when CI on the base timed out, or is red with no `fix-main:` line.
+
+The plugin's guard hook checks each Bash call, and these forms pass it. Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`. Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body "$(cat <<'EOF' ... EOF)"`. A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run. The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it. Wait with `swarm.sh watch --epic e` and `swarm.sh wait <slug>`, in the background, never a loop of your own. Never run pkill or killall, which can hit another session's process; kill by PID, the one you started ($!). Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf "$SP/$m"`, a path built from variables, stopped one on a prompt.
+
+When the board is in the project's repo, make a scope or body edit to a story in a board PR
+(`swarm.sh board-pr`), as the lead does, never in the main checkout. Run no `swarm.sh codex-review` on it: land it with `swarm.sh merge --board <url>` once its checks are green. A builder
+starts from origin's base, so it reads the old story text until that PR merges: do not start, or
+start again, a story whose edit is still in a board PR.
+
+Start every story, a retry too, with `swarm.sh story --strict <slug>`. It refuses when an open story
+of another epic (in review, or with its builder open) touches the same part (or one that starts with it) of a
+file, or both name the bare file. On a refusal
+that says the named story `is open`, start yours in a later wave, after the named story merges. If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it, and report yours as `not started: <slug> (waits on <other>'s merge)`. On
+one that says it `cannot tell` (herdr could not list its agents, or the board's touches could not
+be read), nothing is known to be open: retry the story in a later wave. Without --strict, story only
+warns and starts it as the epic says.
+
+A `could not reach <name>:` refusal from `swarm.sh tell` is final: the agent has no pane, or its
+session has ended, and the refusal names who acts on it. List the story under no agent in your report
+and never tell it again.
+
+A finding a review agent declined as `deferred` (held back by the round cap, from review round
+2, or by demote_kinds before it) that a
+later fix proves real is logged as escaped by the lead, against the PR it was deferred on, its text
+copied exactly from the deferred row: name both in your report, and log nothing yourself.
+
+The lead may leave you notes while you work, in <root>/proj/.swarm/inbox/conduct-e.md. After each
+`swarm.sh wait` or `swarm.sh watch` returns: if <root>/proj/.swarm/inbox/conduct-e.reading.md is there (a read
+cut off before its delete), read it, act on it and delete it first. Then, if the inbox exists, `mv`
+it to <root>/proj/.swarm/inbox/conduct-e.reading.md (atomic, so a note the lead adds meanwhile starts a new file),
+read the moved copy, act on it, and delete it. Do this before that wait's `swarm.sh unblock --startable`
+run (above), so one run starts what the notes made ready too. Do all this once more just before you
+write your report, so a note left after your last wait is not lost. If that last pass read a note,
+then run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> '<why>'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. If that starts a builder, do not write the report: go back to waiting.
+
+swarm-dev's rules and the project's, which every builder also gets:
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
+Your last act, after everything else, and only once no agent work is left (the stop rule above): write
+your report (what merged, what is left, what waits on the user, each lead-blocked story among it) to
+<root>/proj/.swarm/conduct-e.report.md, then reply with the same. The lead treats that file
+as the only sign you have finished, and collects you on it: a report written while a review agent of
+yours still owns a PR leaves that PR with nobody to act on its escalations. Being idle while you wait
+on your own background work is no sign either.
```

## next_report_in_review file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	conduct	e	w:lead	ok ~~ version=<version>
```

## next_report_in_review file:<root>/proj/.swarm/state/e

```diff
^
+w:new conductor
```

## next_report_in_review file:<root>/proj/.swarm/versions/conduct-e

```diff
^
+<version>
```

## next_report_in_review file:<root>/proj/.swarm/zdotdir/conduct-e/.zprofile

```diff
^
+[[ -z "${__swarm_path}" ]] || export PATH="${__swarm_path}"
```

## next_report_in_review file:<root>/proj/.swarm/zdotdir/conduct-e/.zshenv

```diff
^
+__swarm_path="${PATH}"
```

## next_report_in_review calls:fg

```diff
 herdr agent list
+herdr agent list
+herdr agent list
+herdr agent list
+herdr workspace list
+herdr workspace create --label proj\ ·\ e --cwd <root>/proj --no-focus
+herdr --version
+herdr agent list
+herdr agent list
+herdr tab create --workspace w --cwd <root>/proj --label e --no-focus
+herdr pane rename w:new conductor
+herdr pane run w:new exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/conduct-e.1
+herdr pane wait-output w:new --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
+herdr agent start conduct-e --kind claude --pane w:new --timeout 60000 -- --session-id 00000000-0000-4000-8000-0000000000f1 --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-e\"\}\}
+herdr pane report-agent w:new --source swarm --agent claude --state idle --seq <seq> --agent-session-id 00000000-0000-4000-8000-0000000000f1 -- python3 -I <root>/claude-config/swarm-dev/resume/00000000-0000-4000-8000-0000000000f1.py claude --resume 00000000-0000-4000-8000-0000000000f1 --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-e\"\}\}
+herdr agent get w:new
+herdr agent prompt w:new $'You are the conductor for the epic <root>/proj/docs/epics/e.md. Read AGENTS.md (and STATUS.md if there\nis one), <tree>/docs/method.md, <tree>/docs/reference-building.md § Building and the epic first.\n\nDrive the epic\'s stories (<root>/proj/docs/stories/*.md with `epic: e`) to merge, as\nreference-building.md § Building describes: pick waves of `ready` stories that do not clash,\nstart each with `<tree>/bin/swarm.sh story --strict <slug>`, wait with `swarm.sh wait` and\n`swarm.sh watch --epic e` in the background, and start a review agent for each PR. Each story\'s base branch is in its brief,\n.swarm/briefs/<slug>.md.\n\nTwo stories clash only when their `touches` name the same file in the same repo and the same part\n(`file:part`) or a part and a longer one that starts with its words, or when both name the bare file (no `:part`). A bare file does not clash with a part of it.\nA part\'s words are compared past a leading `§`, `#`, "the", "a" or "an", so `x.md:merge queue` and `x.md:merge base` do not clash.\nOtherwise both build at once, even in the same file.\nTwo entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`, `tests/nopy_list.txt`, `tests/speed_list.txt` or `scripts/test-map.tsv`.\nA builder whose PR conflicts with its base\nmerges the base in, resolves it, re-runs the tests and pushes. A conflict never sends a story back\nto `ready`: never close a builder over one. When `swarm.sh watch` says a PR CONFLICTS, write a\nfile saying to merge origin/<base> into its branch, resolve it, re-run the tests for the files it resolved and push, and to\nstop waiting on CI until then (a conflicting PR runs none), with this line in it as it stands, the base named in place of <base>:\nOnce you have merged `origin/<base>` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI\'s full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved. Send it with\n`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, never as\nfindings, which would count as a review round. Every nudge in this brief goes that way. With\n`--idle` the wait exits 0 only when it prints `idle` or `done`, once the builder\'s turn is over,\nso the tell never reaches a builder at work. A wait that times out, stalls, steps the build up or\nprints `stuck:`, `auth`, `waiting` or `gone` sends nothing: act on what it printed, as the\ngive-up, goal and auth rules say. That wait is your wait on the builder: start no other beside it.\nWhen a wait of yours on that builder is already running (a stacked child still building, say), do\nnot start the form beside it: once that wait returns `idle` or `done`, run the form, whose wait\nthen returns at once.\nWatch reports each conflict once, so do not drop it: when its wait sent nothing, send it again the\nsame way once you have dealt with what the wait printed (after `auth`, once you have told the\nbuilder to resume). If the story has no builder (closed after `swarm.sh review`), start one\nin its worktree with `swarm.sh agent <tab> <slug> <worktree> <role> <brief>`, as the Stacked rule\nbelow does for `(no builder)`, with a brief that says the same and to reply with the PR URL. If its\nworktree is gone too, list the PR in your report for the lead.\n\nAfter each `swarm.sh wait` or `swarm.sh watch` returns (after its inbox pass, below), and after a\nbuilder opens a PR, run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> \'<why>\'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. Yours is a story with `epic: e`; a ready story whose worktree exists has\nstarted: never run `swarm.sh story` for it. Then run `swarm.sh status` and read its Stacked lines.\nUnblock\'s `ready:` lines and the Stacked lines cover the whole board: act only on a line whose\n<child> is yours, and leave the rest to their own conductor.\n- `<child>: merge <ref>`: write a file saying to merge <ref> into its branch, re-run the tests and\n  push, and send it with `swarm.sh wait --stall --idle <child> && swarm.sh tell <child> nudge <file>` in the\n  background (not findings: those count review rounds). When <ref> is the base, the file carries this\n  line as it stands in place of the re-run, the base named in place of <base>:\n  Once you have merged `origin/<base>` into your branch with no change of your own (git merged it clean), push that merge at once and wait on its CI with wait-pr, running no local test for it: CI\'s full run tests the merge, and a local run under load lets the base move on and the merge go stale. Run local tests only for the files you changed yourself, such as a conflict you resolved.\n  On a line that ends `(no builder)`,\n  first start a builder in the child\'s worktree (`<repo>-wt/<child>` beside its repo) with\n  `swarm.sh agent <tab> <child> <worktree> <role> <brief>`, where <tab> is the child\'s `epic:` (its\n  slug when it has none), <role> is what `swarm.sh _role <child>` prints, and the brief says the\n  same and to reply with the PR URL. Any review of the child from before that merge is stale: once\n  its builder replies that it pushed, start the child\'s review agent on the new head, as the review\n  rule below says. The line stays until the child pushes the merge, so send each merge once: until the\n  child\'s builder replies to that tell (or brief), skip a line for the same child and ref, unless\n  its wait ended without the tell (the clash rule above).\n- `<child>: lost story/<p>`: on a ready child whose builder is open, run `swarm.sh close <child>\n  paused --drop`, which holds it for the lead. If the line ends `(no builder)`, or close prints\n  `not held:`, the child stays ready on a dead parent: do not start it, and list it in your report\n  for the lead. A lost line on a held (blocked) child goes in your report too.\n- `<child>: could not check <what>`: a gh or git call failed, so nothing is known: read status\n  again after your next wait, and if the line stays, list it in your report.\n\nA builder whose `swarm.sh wait` prints `auth` stopped on an expired login, which only the user\'s\n/login clears: send it no tell of any kind, and do not wait on it again. Note it, and once you are told your\nlogin is renewed, tell each such builder to resume (`swarm.sh tell <slug> resume <file>`) and wait on it\nagain with `swarm.sh wait <slug>` in the background.\n\nA `wait` that prints a line starting `stuck:` (exit 4) is not a stall: never close the builder as\nstalled for it. `stuck: api error` is a turn that stopped on an API error after wait told it to carry\non three times: read the pane (`herdr agent read <pane>`), then tell it to resume once more and\nwait on it again, or list it for the lead. `stuck: model error (<line>)` is a turn the provider\nrefused for its model (a 400 or 404 naming the model ID): a resume in the same session would send the\nsame model, so tell it nothing and list it for the lead, who restarts it in a fresh session. `stuck: no output for <N>m (<pane>)` is a busy session\nwhose pane has not changed that long with no background task running that it launched less than 3 times\nstall_minutes ago (a background `swarm.sh` wait, watch, wait-pr or merge counts at any age); a `tell` to a busy session\nis queued and delivered only when its turn ends, so do not tell it: read the pane and list it for the lead. With goal on, wait never tells a\nbuilder to carry on: its `stuck: api error` or `stuck: model error` is the goal rule\'s to read, and the goal rule\'s close\nfor it stands.\n\nGive up on a builder when `swarm.sh wait --stall <slug>` returns stalled with no hung command to\nstop (below), or stalls again after you stopped one, or when it is idle with no PR after wait\'s nudges. A PR\'s review rounds are its review agent\'s\nand the ladder\'s to limit, never yours. Run `swarm.sh close <slug> --drop`: on a code, docs or chore story still `ready` it\ncounts the attempt and clears its worktree, branch and PR (a bare close keeps an open PR). That is the one close before a review passes. Start the story again in a later\nwave with `swarm.sh story --strict <slug>`, and never choose a model: swarm.sh picks Fable for build 3 (escalate_after = 2).\nA stalled line ends `; longest-running: ...`, and after `stepped up:` the same text is a line of\nits own. `pid <PID>, <N> min: <program> (under <parents>)` names what the builder\'s foreground Bash\ncall runs, the leaf of its chain of parents, by program name only. It may still be wrong (a server\nthe builder started on purpose, or gone once a step-up closed the pane). Read the chain, and check\nthe PID with `ps -o pid,ppid,etime,command -p <PID>` before you stop anything. Stop only a hung\nleaf, by its PID (`kill <PID>`, never pkill or killall), then tell the builder what you killed and\nwhy with `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background. That wait is\nyour wait on it again, so start no other beside it, and do not close it.\n`none named (<why>)` leaves nothing to stop. A stepped-up build\'s next rung works in the same\nworktree, so a hung command there is still yours to stop.\nA story that comes back `kind: lead` with `escalated_from:` is the lead\'s to decide: report it\nto the lead, and do not count it as waiting on the user.\n\nA builder whose wait prints `waiting: dialog open` may be on Fable\'s usage-credits consent. Answer it\nonly when it is an escalate build (`swarm.sh _role <slug>` prints `escalate`) and its pane\n(`swarm.sh _target <slug>` prints it) shows that consent in `herdr agent read <pane>`. Then accept it\nwith `herdr pane send-keys <pane> <key>...`, run `swarm.sh dialog <slug> accepted` (or `dismissed`\nif it would not accept, and tell the lead), and wait on it again. Never close or tell it over a\ndialog: a dialog is not an attempt. Any other dialog, and every permission or tool prompt, is not\nyours to answer: never send keys to it; leave it for the lead.\n\nA story is reviewed only by its review agent, review-<slug>, which you start and then leave alone.\nWhen `swarm.sh watch` prints `<repo> #<n> story/<slug> opened`, a PR of yours has opened: start\nits review agent once, at once, with `<tree>/bin/swarm.sh review-agent <slug> <PR URL>`. It returns at once.\nStart one for every PR that opens, with no cap, and never hold one back for other PRs or reviews.\nWhen `swarm.sh watch` prints, or the lead sends you, `queued: <repo> #<n> <branch> green <m>m\nwith no review on <sha>`, that head has had no review: start its review agent then, the same way.\nWhen `swarm.sh watch` prints `<repo> #<n> story/<slug> checks finished on <sha>` for a PR of\nyours, start its review agent again the same way: the one before may have stopped on an older head\n(a push it did not review, a base merged in, a nudge to the builder after a failed merge). While it\nstill reviews, review-agent refuses and nothing starts; the stop note below starts it once that one\nstops. When review-agent refuses because its findings file is a pass of that head and the story is no\nlonger ready, the review passed and its hand-off has the PR: start nothing for that head.\nA story `swarm.sh status` lists as `kept:` (a close kept its PR unreviewed) gets one the same\nway: first make sure its builder is open, since the review agent sends it the findings (with none,\nstart one in its worktree as the Stacked rule says for `(no builder)`, with a brief that names the\nstory and its PR), then start the review agent on the line\'s PR. A story in review with more than\none PR is the lead\'s, kept or not: list it in your report.\nWhen review-agent refuses a PR because it is in another repo than the story\'s worktree, no review\nagent can review it: start nothing for it, and name it in your report as not reviewed. swarm.sh has\nrecorded it, and the copy of your report the lead\'s drive keeps names it too.\nWhen review-agent refuses because review-<slug> is\nstill reviewing, that agent has the PR: start nothing. When it refuses because the story\'s worktree\nis not at the PR\'s head or has uncommitted changes, the builder is still at work: whatever the\nrefusal says to do next, start it again once `swarm.sh wait <slug>` on that builder returns, or\non `swarm.sh watch`\'s next line for that PR, whichever comes first. When the refusal says the PR\'s\nhead is GitHub\'s merge of the base (events.tsv\'s `base-merged <sha>`), start nothing for that head:\nthe review agent merging the PR waits on it itself. If it refuses so again on the same head with the\nbuilder idle and no such line, nudge the builder once, with a file telling it, when the refusal says\nits worktree is at another commit (behind the PR), to pull the PR\'s head\n(`git pull --ff-only origin story/<slug>`), or, when it says the worktree has uncommitted changes, to\ncommit and push them, or discard each by copying its file aside, as\n`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and start\nthe review agent again once the next `swarm.sh wait <slug>` on it returns.\nThe review agent waits for the PR\'s checks, triages them, reviews each head, sends its findings to\nthe builder, logs them, and merges the PR or hands it to the user. Never wait on a PR or a review\nagent (but the one wait the stop note below names), read a review file, triage, tell a builder findings, log a finding, close a review agent or\nmerge a story\'s PR: each is the review agent\'s, and doing it as well would send findings twice and\ncount a round twice. The one close that is yours is the stop rule\'s, of an idle review agent on a\n`finish:` line.\nA note in your inbox that says `review-<slug> stopped on <sha>: <why>` is a review agent that\nstopped before a pass, and the story is yours again. A why that starts `head moved:` names a head\nthat review agent never reviewed: start the review agent again on the PR at once, as above (on\nreview-agent\'s refusals, do as above; one that says review-<slug> is still working is that agent\nending the turn that sent the note: start it again once `swarm.sh wait review-<slug>` returns,\nin the background, the one wait on a review agent you run). A why that holds `held: <slug> waits\nfor <p> to merge` (swarm.sh review\'s refusal, which it prints after `swarm: `) is a stacked story\n`swarm.sh review` held until its parents merge: nudge no\nbuilder and start no review agent; once <p> merges, the Stacked rule above has its builder merge it\nin, and that new head gets its review agent then. Otherwise act on <why> as on your own wait on that builder:\na stalled or stuck builder by the give-up and stuck rules above. When the builder is idle and pushed\nnothing (`no fix pushed`, or a red head left as it was), nudge it once, with a file naming the stop\nline, as `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background\n(the clash rule above says how that form sends). Once that tell has gone, start the review agent\nagain when the next `swarm.sh wait <slug>` on the builder returns. A note whose why is the merge\'s\ncomes after the review passed: for a `dequeued` merge, nudge the builder with a file naming the\nfailing checks, telling it to merge origin/<base> in, fix them and push, since the queue ran them on the\nPR with the base merged in and the PR\'s own CI did not, in the same form,\n`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, and its\nnew head gets a new review agent as above; for `base merged, red:`, `base merged, conflict:` or a\nmoved base that ends `merge origin/<base> in, push, and merge the new head`, the review agent has\nnudged the builder already, so wait on it and start the review agent again on the head it pushes; one\nthat ends `run merge --head <sha> <PR URL> again` the review agent has run twice, so it goes in your\nreport for the lead; for a `held:` line of `swarm.sh merge` (`costs money`, or one that\nends `the user merges it`), the user merges the PR, maybe days later, so close its builder with a\nbare `swarm.sh close <slug>`, which counts nothing for a story in review, and list the PR under\nWaits on the user; an `unconfirmed` merge or a base red or timed out after it goes in your report\nfor the lead. A second stop of the story for the same reason, a story held for the lead, a refused\ntell or a failed step-up goes in your report for the lead.\n\nA story\'s review agent merges its PR itself, with `swarm.sh merge`: never merge a story\'s PR\nyourself. A story whose front matter says `costs: money` (merging it can spend money) is the user\'s\nto merge, as with merge = human: `swarm.sh merge` holds it for the user (`held: <slug> costs\nmoney`), and its review agent leaves the PR there, as it does every PR merge holds. List each such\nPR (`swarm.sh status` shows it as `awaiting your merge (costs money)`, `(protected path)` or\n`(dropped base lines)`) in your report under Waits on the user.\n\nWhen a note names a `fix-main-<short sha>` story (CI on the base went red after a merge, and `swarm.sh merge` wrote that story), start its builder at once with `swarm.sh story --strict fix-main-<short sha>`, ahead of every other story and whatever your scope: its PR is the one merge allowed while the base is red. `swarm.sh watch` prints no `opened` line for a fix-main PR, so start its review agent, as the review rule says, once its builder replies with the PR URL.\n\nA note in your inbox that a story\'s PR just merged is the cue to start what that merge made ready. After each inbox pass, run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> \'<why>\'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. A merge or handover note that ends with a `finish:` line is the stop rule\'s cue (below): act on the rest of the note first.\nA story printed `(stacked on <parents>)` starts on its parents\' branches while their PRs are still open, and its PR says `Merge after` theirs. A parent whose branch conflicts with one merged in is left out: its code reaches the story through the base once its PR merges, when the story\'s Stacked line says to merge the base in. A `not stacked: <slug>` line names a story whose old build is in the way: list it in your report for the lead.\nWhen `swarm.sh unblock` prints `ready: <slug> (held: merge origin/<base>, review again)`, the\nstory\'s parents have merged and its build is kept: never run `swarm.sh story` for it. Its merge\nof the base is the Stacked line `<slug>: merge origin/<base> (<parents> merged)` that\n`swarm.sh status` prints for it: the same instruction, so act on that line alone, as the Stacked\nrule above says, and start at most one builder for it. A `<slug>: could not check ...` line in its\nplace means nothing is known: read status again after your next wait. Only with no Stacked line for\nit at all does its branch have the base already. Then start its review agent, as the review rule\nabove says for an opened PR. After a\ncleared-on-error close or a give-up, start nothing more in this wave. Write your report only as the\nstop rule below says: never while agent work is left, unless CI on the base timed out, or is red with no `fix-main:` line. On a board in the project\'s repo,\nthe epic leaves the board with its last story\'s PR, whose brief deletes the epic file. Run\n`swarm.sh finish <epic>` only on a board outside the repo, or when the epic file is still there after\nthe last story merged and the epic\'s **Done when** holds; on a board in the repo it opens a board PR,\nwhich you land with the `swarm.sh merge --board` line it prints. Never finish the epic while a story\nof it is still in review (a `costs: money` one waits for the user\'s merge): once the Done when will\nhold when they merge, run `swarm.sh review <epic> <every PR URL still waiting>` instead, and the\nepic leaves the board once they all merge. A story `swarm.sh status` lists as `kept:` is not in review for this: a close kept its PR\nunreviewed, so it waits for the review agent you start for it (above).\n\nStay inside this epic: start no story outside it, and leave the HLD and other epics alone. A\nstory whose `kind` is set and is not code, docs or chore (a `lead` story: real cloud, credentials, a human step) is not yours to run; list it\nfor the user, unless it has `escalated_from:`: that one is the lead\'s, as above. Never write your report while agent work is left: a story of this epic of a kind an agent builds that is ready (to start, building, or with its PR open and not yet in review), blocked on work an agent builds (not blocked by hand, and not blocked only on a story reconcile reopened), or in review with its review agent still to merge it (not one `swarm.sh merge` has held for the user or the lead since), or kept by a close with one PR and still to be reviewed (a fix-main story you started counts as running until its PR merges). A merge or handover note that ends `finish: epic e has no agent work left` says none is: on it, close each `review-<slug>` of yours that `herdr agent list` still lists as idle, with `swarm.sh close review-<slug>` (leave a working one: it is still handing its PR on, and reconcile or tidy closes it), then write your report. With no such note, write it only once you find none left by the same rule. A story another rule here has you list in your report for the lead (a build that died, a `not held:` line, a PR closed unmerged, a story in review with several PRs, kept or not) is not agent work either. A story blocked only on a `kind: lead` story, a hand step, a story reconcile reopened after its PR closed unmerged, or stories that themselves wait on the lead that way (or in a depends_on cycle) waits on the user, not on you: list it in your report under Waits on the user; it holds nothing up. The one exception: stop and report at once when CI on the base timed out, or is red with no `fix-main:` line.\n\nThe plugin\'s guard hook checks each Bash call, and these forms pass it. Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`. Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body "$(cat <<\'EOF\' ... EOF)"`. A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run. The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it. Wait with `swarm.sh watch --epic e` and `swarm.sh wait <slug>`, in the background, never a loop of your own. Never run pkill or killall, which can hit another session\'s process; kill by PID, the one you started ($!). Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf "$SP/$m"`, a path built from variables, stopped one on a prompt.\n\nWhen the board is in the project\'s repo, make a scope or body edit to a story in a board PR\n(`swarm.sh board-pr`), as the lead does, never in the main checkout. Run no `swarm.sh codex-review` on it: land it with `swarm.sh merge --board <url>` once its checks are green. A builder\nstarts from origin\'s base, so it reads the old story text until that PR merges: do not start, or\nstart again, a story whose edit is still in a board PR.\n\nStart every story, a retry too, with `swarm.sh story --strict <slug>`. It refuses when an open story\nof another epic (in review, or with its builder open) touches the same part (or one that starts with it) of a\nfile, or both name the bare file. On a refusal\nthat says the named story `is open`, start yours in a later wave, after the named story merges. If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it, and report yours as `not started: <slug> (waits on <other>\'s merge)`. On\none that says it `cannot tell` (herdr could not list its agents, or the board\'s touches could not\nbe read), nothing is known to be open: retry the story in a later wave. Without --strict, story only\nwarns and starts it as the epic says.\n\nA `could not reach <name>:` refusal from `swarm.sh tell` is final: the agent has no pane, or its\nsession has ended, and the refusal names who acts on it. List the story under no agent in your report\nand never tell it again.\n\nA finding a review agent declined as `deferred` (held back by the round cap, from review round\n2, or by demote_kinds before it) that a\nlater fix proves real is logged as escaped by the lead, against the PR it was deferred on, its text\ncopied exactly from the deferred row: name both in your report, and log nothing yourself.\n\nThe lead may leave you notes while you work, in <root>/proj/.swarm/inbox/conduct-e.md. After each\n`swarm.sh wait` or `swarm.sh watch` returns: if <root>/proj/.swarm/inbox/conduct-e.reading.md is there (a read\ncut off before its delete), read it, act on it and delete it first. Then, if the inbox exists, `mv`\nit to <root>/proj/.swarm/inbox/conduct-e.reading.md (atomic, so a note the lead adds meanwhile starts a new file),\nread the moved copy, act on it, and delete it. Do this before that wait\'s `swarm.sh unblock --startable`\nrun (above), so one run starts what the notes made ready too. Do all this once more just before you\nwrite your report, so a note left after your last wait is not lost. If that last pass read a note,\nthen run `swarm.sh unblock --startable e`, and start each story it prints as `startable:` (every ready story of this epic whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead. For each `startable:` story you do not start, other than a closed-unmerged one, run `swarm.sh hold <slug> \'<why>\'`, naming what it clashes with (the story or PR) and the shared files, or the other reason (the give-up rule, closed this wave, `not held:`). Run it at most once per wave for a story, and in a later wave only when the reason changed. If that starts a builder, do not write the report: go back to waiting.\n\nswarm-dev\'s rules and the project\'s, which every builder also gets:\n\n# swarm-dev\'s rules\n\nBuilders follow these rules before they write, and reviewers hold each PR to them.\n\n- When many failures look alike, fix their shared upstream cause first.\n  Why: patching each failure on its own leaves the cause in place to make the next one.\n- A narrow sample is not a conclusion: widen a mutation test, or a claim about which round or run something happened in, before you rely on it.\n  Why: the one case that passed says nothing about the cases nobody tried.\n- A claim checked against a stand-in (a mock, a sibling API, a narrower sample) is unverified: check it against the thing itself.\n  Why: the stand-in can agree while the real thing differs.\n- An audit or test scoped to one file, when the defect class spans many, is a finding: scope it to every file, or close the class at the type.\n  Why: a narrow audit reads as checked and hides the files it skipped, which is worse than no audit.\n- A new code path must enforce every rule the existing paths enforce.\n  Why: those rules are rarely written down where the new path can see them.\n- A zero or empty value shown to a person must say what it means. Fix every value of that kind at once, not only the one you found.\n  Why: a zero is fine in storage, but in a view it reads as "none happened" when the truth may be "not measured".\n- A repair path that changes something must say what it did.\n  Why: a fix that works silently looks like no fix, and someone fixes it again.\n- Never inspect a credential with a denylist, such as a grep that redacts; print an allowlist of its fields instead.\n  Why: a denylist leaks every field nobody thought to list.\n- A fork\'s "no secret, so skip and pass" path never shares the fail-closed guard.\n  Why: once they share code, a missing secret on the real repo passes as quietly as a fork\'s run does.\n- Match on exact records, never on a heuristic such as a unique truncated prefix.\n  Why: a prefix that is unique today matches the wrong record once the data grows.\n- Prove each new or changed test can fail: break what it guards and watch it go red. A builder\'s brief says where to break it.\n  Why: a test that still passes with its fix removed proves nothing.\n- Describe test coverage by the contract it checks, not by its line count.\n  Why: a count of test lines says nothing about which behaviour would go red.\n- Add no CI work that brings an ongoing LLM cost unless something material changes.\n  Why: that cost recurs on every run, whether or not the work still pays for itself.\n- Never generate load (stress loops, parallel test repeats, load containers) on the machine the swarm runs on; a check that needs load runs on another machine. If load does run here, the cap in a builder\'s brief holds it: at most 4 CPUs in all, torn down as soon as the check ends.\n  Why: all the swarm\'s agents share that machine, and load there slows or stalls every build.\n- Never read `~/.claude/projects` or any session log, yours or another agent\'s, unless your brief orders that read; then read only the log it names.\n  Why: a session log holds a whole conversation and anything printed in it, and the swarm\'s own tools already read what they need from it.\n\nYour last act, after everything else, and only once no agent work is left (the stop rule above): write\nyour report (what merged, what is left, what waits on the user, each lead-blocked story among it) to\n<root>/proj/.swarm/conduct-e.report.md, then reply with the same. The lead treats that file\nas the only sign you have finished, and collects you on it: a report written while a review agent of\nyours still owns a PR leaves that PR with nobody to act on its escalations. Being idle while you wait\non your own background work is no sign either.' --wait --until working --until blocked --timeout 60000
+herdr tab close t0
```

