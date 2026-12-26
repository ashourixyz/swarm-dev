#!/usr/bin/env bash
# swarm.sh — run agents in herdr panes so every one can be watched.
#
#   swarm.sh agent <tab> <name> <cwd> <role> <prompt-file>   start one agent in its own pane
#   swarm.sh story [--strict] <slug>                        build one <board>/stories/<slug>.md; warn when another epic's open story touches the same part (or one that starts with it) of a file or both name the bare file, and with --strict refuse
#   swarm.sh conduct <epic>|--backlog                       a fresh conductor for one epic, in the workspace <project> · <its parent: epic, else the epic>; --backlog: for the ready stories with no epic, in <project> · backlog
#   swarm.sh wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms]  block until the agent settles (a review agent: until its findings file exists too); exit 1 at the timeout; exit 4 with "stuck: api error" (an API-error stop wait's resumes did not clear), "stuck: model error (<line>)" (a 400 or 404 that names the model, never resumed) or "stuck: no output for <N>m (<pane>)"; on the usage limit it picks "continue automatically" and waits on; --stall: also exit 3 when a builder stalls, end with its turn-over done or idle, exit 6 with "ended: ..." once the agent is closed or retired or its story left the board, and exit 7 with "already waiting: ..." when another wait --stall on it runs from the same pane; --idle, on a builder's wait (not a conductor's or a review agent's): exit 5 when it ends on anything but idle or done (auth, waiting, gone, stepped up:, stepping up:); --idle on a conductor: also return idle or done, report or not, once its turn is over with no background task live; --past <sha>, on a builder (<name> its story's slug): also exit 0 with "pushed <new sha>" on the first poll its story worktree is clean at another commit that is the PR's head (gh is asked only once the worktree has moved); a short <sha>, a conductor, a review agent, --until-report, --lead or a name with no story or worktree is refused
#   swarm.sh wait --until-report conduct-<epic>             block, with no timeout, until the conductor reports, waits on a prompt, is gone or needs a login; exit 4 when stuck, as wait
#   swarm.sh wait --lead [timeout-ms]                       block until the lead's queue gains a held, escalated or kept story, a green PR in review that waits on the user (merge = human, or merge holds it), a started story with no live agent (no-agent: <slug>, exit: <exit>), a PR whose review agent never started or went (no-review: ...), a failed step-up (step-up failed: ...), a brief still unsent (unsent brief: ...), an agent stuck on a prompt, a dialog, an expired login, an API error or manual mode (prompt: <agent> (<kind>), exit: <exit>), a blocked story whose dependency shares no touches part with it (idle: <story> waits on <dep> ...), or a ready story with no build past queue_minutes (idle: <story> is ready with no build, exit: <exit>), as next prints them, a reviewed green story PR left unmerged past queue_minutes (unmerged: <slug> <PR URL>, ...), a story PR that conflicts with its base (conflict: <slug> <PR URL>, ...), or any other line § The lead in docs/reference-lead.md lists; print each new one
#   swarm.sh policy <role>                                  print the model and effort for a role
#   swarm.sh close <name> [cause] [--drop] [--all]          close a story's pane, a conductor's epic tab, or a tab and its overflow, keeping each tab that holds an agent working, waiting or with its story's PR open (named as kept; a conductor's own pane still closes) unless --all; closing a ready story's builder counts a failed build (attempts:) and clears its worktree and branch, but while its PR is open it keeps the PR, branch and worktree and counts nothing, unless --drop, which clears them too and prints each head SHA; cause: met, impossible, stalled, bound, paused or cleared-on-error (the last three count nothing; impossible makes the story the lead's, and paused and cleared-on-error hold it for the lead), required with goal on while the story is ready
#   swarm.sh step-up <slug> <trigger> [findings-file]       with escalate_ladder set, close a story's builder without counting an attempt and start the ladder's next model in the same worktree and branch, with a handover brief (and the file's findings); trigger: findings-<step_up_findings> (findings-3 by default), ci-red-2, stalled or no-pr. close, wait --stall, tell, watch and a review pane's wait-pr run it themselves
#   swarm.sh step-up --resume <slug>                        start the rung a step-up closed the old builder for but could not start, from the brief it wrote
#   swarm.sh restart <slug>                                start a started story's builder again once herdr no longer lists it, in its worktree, branch and tab: it reopens the builder's last Claude session when its resume command names one that took its brief, else starts a fresh builder on the last model with a handover brief; holds the story's step-up lock; refused while the builder is listed, with no worktree or one off story/<slug> or holding a git step left unfinished, for a story not ready, kind: lead, held or escalated, with a PR merged or set to auto-merge, or with a step-up waiting (step-up --resume)
#   swarm.sh tell <slug> <kind> <file>                      send an idle builder (or any agent) a file's contents, or queue it for a busy one's next idle; kind: findings, nudge or resume; or note: append it to a conductor's inbox, busy or not, and prompt one whose turn has ended to read it (once a minute at most, the rest a minute later); one with no pane, or whose session has ended, is refused once as could not reach, naming its exit
#   swarm.sh cost | features | review-yield                 moved: each prints which flow section holds its numbers (cost, features, reviewers)
#   swarm.sh outcomes [--since YYYY-MM-DD]                  one TSV row per builder: story, kind, model, cost, tells, findings, PR, attempt, minutes start → PR → merge, main merges
#   swarm.sh dataset                                        write .swarm/dataset.jsonl: one JSON line per finished story, its planned inputs (story text, kind, risk, touches, easy, estimate, planner model) and results (diff, attempts, findings rounds, rework, cost, minutes, models, escalations), and was_easy
#   swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]  one section per marker in bin/sections/flow/: cost (tokens and estimated cost per role), features (each docs/features.tsv feature's uses, metric, baseline, and delete? when unused or unmeasured), merges (stories finished per day, then merge's holds per day by kind), reviewers (findings raised, fixed and declined per reviewer and kind, the split critic's fixes beside its escaped split-gaps per split, and review rounds per PR), throughput (per epic: builders at once, stories per chain, review wait, stacked starts)
#   swarm.sh optimise [--file <n>[,<n>...]]                read-only: what in the repo slows the swarm down, one numbered line per finding, worst first, each with its evidence and the fix it suggests: CI (slowest jobs and test files, flaky checks, required checks the merge queue never runs or that never fail), clash holds by file, false merge holds by kind, local test times against CI, and settings that do not fit the repo's numbers; --file <n>,...: also write those findings as later stories in one board PR (swarm.sh board-pr)
#   swarm.sh retro [--since <tag>] [--memory <dir>]        the release retro's report, read-only, with no gh call: the tag (default the newest v<x.y.z> tag on origin's default branch, the local origin/HEAD, with no fetch) and its commit's day, the swarm.sh that wrote it (its commit, or its version when not a git checkout), then one section per marker in bin/sections/retro/: findings (the declined out-of-scope and deferred findings since the tag that no story carries), incidents (each lead-hand and user-caught line since the tag in full, and the other incident lines), memories (the lead's swarm-dev memory notes in --memory <dir>, by default Claude Code's memory folder for this project, each with its name and description, then a count of the other notes it skipped), reaped (each reap line in events.tsv since the window's day, a count per target, and that a fallback reviewer killed on its timeout writes none)
#   swarm.sh handover <dir> [--memory <dir>]             write into <dir> (new or empty, outside the repo) what another machine needs that git does not carry: swarm/ (only the records swarm.sh writes in .swarm/, less session logs, agent session ids, this machine's pane and workspace records, launch wrappers, locks, pid files and auto-mode-done, and files named like a token, key or secret), board.patch (the main checkout's uncommitted board edits), snapshot.md (open PRs and this project's agents) and RESTORE.md (how to restore each into a fresh clone, and what it skipped); the lead's memory folder only with --memory
#   swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <text>  log one review finding that was fixed (or, --declined, declined for <reason>: out-of-scope, nit, wrong or deferred, with --because the builder's own reason in one line; or, --filed, a declined out-of-scope or deferred one filed as a story, so next stops offering it; or, --stale, one the code had already fixed when it was raised, and <why> in one line), by its kind and the reviewer that raised it: codex, fallback, code-review, ci, conductor, lead, skeptic, critic, split-critic, or escaped for a defect found after its PR merged, and with --round the review round it came from, 0 for a plan or board PR (the outer loop)
#   swarm.sh intervene <kind> <cause> "<one line>"          log a time a person had to step in, as an incident line: lead-hand (the lead acted by hand where a command should have) or user-caught (the user found a problem first), and why, one of intervene.Causes (internal/intervene/intervene.go)
#   swarm.sh hold <slug> <why>                              log that a conductor held a ready story back this wave, and why (what it clashes with and the shared files, or the other reason), as a hold line with outcome ok (<why>); refused for a story whose PR was closed unmerged, which is the lead's
#   swarm.sh hold --lead <slug> <why>                       the lead's hold: keep a story on the board out of unblock --startable, story, restart and step-up until hold --release, logged as a hold line with outcome lead (<why>); a close of its builder counts no attempt and starts no step-up, and next and status list it as a lead-hold: line
#   swarm.sh hold --release <slug>                          lift the lead's hold on a story, logged as a hold line with outcome released; refused for a story under none
#   swarm.sh lessons [--all]                                moved: prints that recurring kinds are in outcomes' recurring block
#   swarm.sh next                                           the chain's next step, read from the board (resumable)
#   swarm.sh lead                                           this Claude session (CLAUDE_CODE_SESSION_ID, with CLAUDE_PID and its start) takes the board's lead file, .swarm/lead/leads.tsv, or prints that it leads already or was superseded; logs a lead line only when the lead moves (took, took-over <id>, rekeyed <id>); an agent's session exits 1; no board, no session id or a lead file it cannot read records no lead and exits 0
#   swarm.sh lead --take-back                               typed by the user, never run by /swarm-dev:swarm or a /loop tick: this session takes the lead back, even from a session that superseded it, and prints the took-back line (or took, already, or superseded when another claim landed after its own); logs took-back <id>; an agent's session, no board, no session id or a lead file it cannot read exits 1 with one line, writing nothing
#   swarm.sh status [--all]                                 agents that need a look, stacked builds whose parent moved or merged, what waits on you, and the next step
#   swarm.sh where <agent>                                  this project's agent (a slug, review-<slug>, conduct-<epic> or a herdr agent name): its pane id, its workspace's label and its tab's label; the workspace label is - when herdr gives none, the tab the name swarm-dev gave it with the tab's id, t1 (w1:t3) (no label, a gone tab, or a list it could not give); exit 1 when herdr lists no such agent in this project's panes
#   swarm.sh swarms                                         every swarm herdr runs on this machine: each `swarm-lead · <project>` workspace as a project, with its dir, then its workspaces (the lead's first) with their agents; a workspace is a project's by its label and its dir, never by a prefix of another project's label or a dir name two projects share
#   swarm.sh upgrade [<epic>|backlog] [--foreground]        after claude plugin update: runs detached (log .swarm/upgrade-<version>.log; one per project, a second names it), first printing a will move: line from herdr's list, in rounds: the epic's (backlog: the stories with no epic) conductor writes a handover (.swarm/handover-<epic>-<date>.md) and ends its turn, then each of its Claude agents (every one this project started, with no epic), once idle, is restarted in its pane with --resume on this version (its PATH's swarm.sh this one's; a builder with no session to resume starts fresh, as restart does), a builder not while its Claude review agent is busy on the old version; one still busy after SWARM_UPGRADE_WAIT_MS (2 hours) in all is named and left on its old version; worktrees are never touched; prints each agent's old and new version, exits 1 if any is left
#   swarm.sh tidy [--yes]                                   list, and with --yes close, empty panes and retired agents' panes; then list, and with --yes remove (git worktree remove, then prune), the worktrees under <repo>-wt/ whose story is off the board, with no herdr pane in them, no open PR on their branch, nothing uncommitted and HEAD on origin (origin/<branch> or the base), saying why it keeps each other one; local branches stay, but for an ended board or release PR's (.swarm/pr-ends.tsv)
#   swarm.sh tidy                                           without --yes, also list last, stopping none, what runs under each superseded lead's Claude process (.swarm/lead/leads.tsv, matched by pid and start): each wait --lead and watch with all under it as target, a running merge and any other process as keep, by pid and kind, never its command line; a process that may serve another session is shared, and nothing under it is listed
#   swarm.sh tidy --board                                   list, changing nothing and with no gh call, the stories and epics to go through with the user, one line each with its reasons and the day git last changed it: a later or blocked story unchanged for TIDY_BOARD_DAYS (30), a story whose epic: is off the board, a story whose depends_on is neither on the board nor in its git history, and an active epic whose stories have all left the board
#   swarm.sh tidy --stop-old-lead                           typed by the user or the lead, never run by the lead's drive, and with nothing before or after it: send TERM, and no other signal, to each target plain tidy lists under a superseded lead's Claude process, children first, each once a new ps read right before it shows the same process (pid, start and every process over it), still a target; print each one's pid, kind and what became of it (sent TERM, sent TERM, still running, or left: and why); a running merge, a shared process and the current lead's processes get nothing; an agent's session, a lead file or a first ps read that fails exits 1 with nothing stopped, and any other run exits 0
#   swarm.sh tidy --delete-origin                           typed by the user or the lead, never run by the lead's drive, and with nothing before or after it: delete on origin each board/* and release/v* branch whose PR merged or closed at the branch's tip, with no open PR of its own and none stacked on it, each under a lease on that tip, so one that moved since is kept; print each branch as deleted, or as kept with its reason, then the count; an agent's session, a failed git ls-remote or an origin that pushes to another repo exits 1 with nothing deleted, GitHub's rate limit stops it there, naming how many branches it left unread, and exits 1, and so does a branch whose read or delete failed, once the rest are done; any other run exits 0
#   swarm.sh unblock [--startable <epic>|--backlog]         mark ready every blocked story whose depends_on are all finished, or, while it has no worktree or story/<slug> branch, finished or stories in its repo with open PRs: it starts stacked on those (with a build already there it prints not stacked:); a child review held (held_by:) only once they all finish, to merge the base in and be reviewed again; --startable: then print startable: <slug> for each ready story of that epic (--backlog: with no epic) whose build has not started, readied now or before, as reconcile last left the board (it never pulls), with (stacked on <parents>) or (its PR <url> was closed unmerged) when that applies; nothing once the epic's file is gone
#   swarm.sh finish <slug | hld>                            take a merged story or epic off the board (delete its file), or a planned HLD with no epic left, in a board PR
#   swarm.sh reset <slug> <reason>                          put an escalated story back as it was: its kind, no attempts:, no lead's block; for a held story (held_for:), lift the hold and keep attempts:
#   swarm.sh drop <slug> <reason>                           take an escalated story off the board, which the lead commits in a board PR, or a fix-main story no build has started
#   swarm.sh dialog <slug> <accepted|dismissed>             log how a builder's Fable usage-credits consent dialog was answered
#   swarm.sh grants <story | epic | hld | PR URL>          the agreed HLD over it (a story's epic:, then parent: up to an epic with hld:; a PR's stories, or a board PR's touched epics and stories, all under one HLD) and its grants, one per line, or none; a PR under none prints held: <why>
#   swarm.sh plan-unasked [--declined] <epic>               record that a later epic next offered has had its unasked plan, so next offers it no more; --declined: that the user declined it
#   swarm.sh review <slug> [--head <sha>] <pr-url>...       a story or epic whose PRs are green and reviewed now waits on a human merge; --head: only while each PR's head is still <sha>, the head its review passed, and its prs: lists no other PR, else nothing changes (a moved head's refusal names review-agent --next)
#   swarm.sh reconcile                                      finish each review item whose PRs all merged; a closed one goes back to ready
#   swarm.sh merge [--board|--release [--upgrade]] [--head <sha>] <pr-url>  merge a green PR in review with its head pinned, wait for CI on the merge commit, then reconcile; with merge = agent, by any route, held for the user when a story listing it, or one it stacks on, has costs: money (or any value but none), and a story PR held for the user when it changes .claude/, .github/, hooks/ or a root Makefile, or in this plugin's own repo internal/guard/, internal/merge/, internal/release/, internal/agentenv/, internal/layers/ or .claude-plugin/ (the user merges it by hand); --board: a board-only PR; --release: a PR into the project's base that changes only the version in .claude-plugin/plugin.json, no reconcile; with merge = human, a story or board PR only under an agreed HLD that grants merge, and even then held for the user when it has costs: money; --release only when at least one story merged since the last tag and every one of them is under an HLD that grants release; a story or --board PR that sets an epic active with no ticket (agreed:, parent:, an HLD granting epics, or lead_epics = on), or above the stage origin's base allows (its newest v-tag below the minor before the stage, and no epic of that stage active there), is refused (a story PR's epics are read only with lead_epics = off); under either merge mode, a story or --board PR whose own merge of the base dropped a line of the base that its head has not put back (dropped-lines, on the pinned head) is held for the user, as is one whose merges cannot be checked, and one whose head moved on GitHub meanwhile is refused for a new review
#   swarm.sh merge --lead [--head <sha>] <pr-url>           merge a green PR the lead opened that no story or epic lists, under merge = agent alone, as the lead's own: held as a story PR is for a protected path and dropped base lines, and as a board PR is for a costs: line; refused when it is on a story/<slug> branch, or when its base has code its head lacks; it waits for CI on the merge commit, with no reconcile
#   swarm.sh merge --asked-file <file> [--head <sha>] <pr-url>  from the lead's own pane, never a conductor's or a review agent's: merge a PR the user asked for, their own words read from <file> (- for stdin) and logged in the asked= field of the run's merge lines; it goes with none of --board, --lead and --release
#   swarm.sh stable [--after] <tag>                         read-only: check a release tag before stable moves to it (its release files, their digests, checksums and attestations, prerelease on its commit, stable behind it, one locked ruleset) and print each miss and exit 1, or print the three commands that move stable (turn the locked ruleset off, push the commit to stable, turn it on) and exit 0, running none; --after: exit 0 only when stable and prerelease are on the tag and the locked ruleset is active; exit 2 for a bad tag (before any call) or a read that failed or was cut
#   swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <head> <base>  read-only: fetch PR <n>'s head (refs/pull/<n>/head) into the clone of <owner/repo>, check it is <head>, and print each base line a merge on its first-parent chain dropped (`<sha7> <file>: <text>`) that the base still has, at <base> and at the head's merge base with it, and that <head> has not put back, skipping only GitHub's merges of the base that merge recorded as base-merged, and with --story no line of <slug>'s own story file when <head> deletes it; exit 0 none, 1 lines dropped, 2 when it cannot check (a moved or stale head, another origin, git below 2.36)
#   swarm.sh wait-pr [--timeout <seconds>] --head <sha> <pr-url>  wait for a PR's checks on <sha>, read again each poll until the PR's head is <sha> (a prefix of 7 or more; still another after 5 minutes exits 2); with no --head, on the head of its first read, which right after a push can be the old one: print the head SHA and each check; exit 0 green, 1 red, 2 on a gh error (a transient one is retried 3 times; a spent API budget is waited out once, to its printed reset, unless that is past --timeout), a PR that conflicts with its base, no check runs (or no run of a workflow its pull_request triggers) within 5 minutes, or still pending after <seconds> (default 1800); from the story's review pane with escalate_ladder set, a red head counts toward the ladder's ci-red step-up, which it runs itself (stepped up: <slug>)
#   swarm.sh board-pr start <name>                          a worktree <repo>-wt/_board-<name> on a new board/<name> from origin/<base>, for a board edit; prints its path
#   swarm.sh board-pr open <name> "<title>" <body-file>     commit (only board files may change), push and open the board PR; prints its URL
#   swarm.sh board-pr done <name>                           remove board/<name> on origin and here, and the worktree, once its PR merged or closed (or with no PR, nothing past the base)
#   swarm.sh findings <repo> <pr>                           every check-run note on a PR's head, its open code-scanning alerts, and each new test with no FAIL line in its body
#   swarm.sh fail-lines <body-file>                         before the PR opens, in a builder's worktree: findings' line for each new test whose FAIL line the body file lacks; exit 1 when it prints one, 2 when it cannot check
#   swarm.sh watch [--epic <slug>|--backlog] [repo...]      wait until a story PR needs the lead (or waits queue_minutes, green, for a review), print why, and exit; with --epic or --backlog, also once when a story PR of theirs opens
#   swarm.sh config [key|--table]                           the project's settings and where each came from, or one value; --table: the table of every setting, its default and what it does, from bin/settings/
#   swarm.sh doctor                                         read-only: one line per thing a first /swarm-dev:swarm needs (claude and this folder's trust, herdr, its version and this shell inside it, gh and its login, git and a GitHub origin, python3 3.9+, sha256sum or shasum, bash, codex with codex = on, the swarm binary, the merge allow rule with merge = agent): ok, or missing: with what it is for and the command that installs or fixes it here (brew, apt, else a link); exit 1 when any is missing
#   swarm.sh stalls                                         read-only, with no time limit: one line per stall, with its age and exit, in next's idle: and wait --lead's unmerged: forms: a ready story with no build past queue_minutes, a blocked story whose depends_on have all merged, a ready story whose PR's head passed review and nobody merged or handed on, and a conductor herdr shows idle with such ready stories; no line when nothing stalls
#   swarm.sh stalls --ready                                 read-only: in place of the stalls, one line per open story PR whose review passed on its head and that waits only on a merge (ready or in review), with its head and who merges it: the swarm (merge = agent, or an HLD that grants merge) or the user and why
#   swarm.sh init [--auto-mode-done]                        from a git repo's root: add the board, .claude/swarm/ and the .gitignore lines, and print the Claude Code steps left to you; --auto-mode-done: record (in .swarm/auto-mode-done) that you ran /auto-mode-setup, writing nothing outside .swarm/
#   swarm.sh base <repo>                                    the base branch a repo's stories start from and its PRs go into
#   swarm.sh codex-review <base>                            codex's review of this directory against origin/<base>, stopped after codex_minutes; with SWARM_STORY=<slug>, against that story's touches and Done when, and with SWARM_PR=<its PR URL> also shown the findings declined on that PR before; with codex = off, prints codex skipped: off and starts no codex
#   swarm.sh review-agent <slug> <pr-url>                   start review-<slug>, an agent in the story's worktree that reviews its PR against the story's touches and Done when, writes .swarm/reviews/<slug>.md, and returns at once; it never edits the code, and on a pass it runs review --head on the head it reviewed, then merges the PR (merge = agent, or an HLD that grants merge) or leaves it for the user
#   swarm.sh review-agent --next <slug> <pr-url>            from review-<slug>'s own pane, its next round in the same session, or the same round again when the PR's head moved with no findings sent since that round started: once the worktree is at the PR's head, move the last findings aside, record the head, and print the round and what it runs; starts no agent
#   swarm.sh review-agent --recheck <slug> <pr-url> <old head> <file:line>...   from review-<slug>'s own pane, after a wording fix: pass when the PR's new head is green and its diff from <old head> rewrites each named line (as at <old head>) and nothing else, the lines the old head's .round.md names, writing the new head's findings file, a pass, and .head; else refuse, writing nothing, and name --next, which that refusal counts the round for, when the old head, its findings, the diff or a red head rule the recheck out
#   swarm.sh version                                        the installed version, and a warning when a newer one is out
#   swarm.sh update                                         update the plugin to the newest version, then run that version's swarm.sh version once, within 5 minutes
#
# The project is, first match wins: $SWARM_PROJECT; the nearest directory up from here with
# .claude/swarm/config (mapped to the main checkout when it is in a git worktree); the main checkout
# of the git repo you are in. With SWARM_FORBID_PROJECT naming a directory (the test runner and
# tests/test_helpers.sh name the checkout the tests run from), that project and its worktrees are refused.
# Settings live in .claude/swarm/config (see config below). Must run
# inside herdr (HERDR_ENV=1). An epic gets a tab named for it: the conductor's pane, then a pane per
# story, each named. A story outside any epic gets its own tab. Tabs hold at most four panes (a 2x2
# grid); a fifth agent opens "<tab>-2", and so on, so no pane gets too small to follow.
set -euo pipefail

# die <message> — stop. Inside a logged command (main), a die at the command's own level (not in a
# nested $(...), which may be tolerated) also records its first line as the command's outcome.
die() {
  echo "swarm: $*" >&2
  if [[ -n "${DIE_FILE}" && "${BASH_SUBSHELL}" == "${DIE_LEVEL}" ]]; then
    local m="$*"
    { printf '%s\n' "${m%%$'\n'*}" > "${DIE_FILE}"; } 2>/dev/null || true
  fi
  exit 1
}
# Set only by main, in the subshell a logged command runs in; never taken from the environment.
DIE_FILE=""
DIE_LEVEL=-1
# CALL_LINE: this swarm.sh's command and its arguments, as main was given them, which a board lock's
# holder file names (state_lock); set only by main.
CALL_LINE=""

# event_fields <key=value>... — fields for the logged command's line, which main appends after its
# outcome (append_event's tail). Like die's line, they are kept only at the command's own level, and
# only while DIE_FILE is main's own (EV_ERR): a nested $(...), or a subshell with a die file of its
# own, keeps none. Each value's whitespace becomes _ and an empty value is -,
# so append_event never leaves a pair out for its value. No bash command keeps fields now: the binary writes
# the fields file itself (cmd/swarm/frame.go's eventFields), and port-frame removes this one.
# shellcheck disable=SC2329 # no caller left; kept beside main's fields file until port-frame
event_fields() {
  local x v
  [[ -n "${EV_FIELDS_FILE}" && "${DIE_FILE}" == "${EV_ERR}" && "${BASH_SUBSHELL}" == "${DIE_LEVEL}" ]] || return 0
  for x in "$@"; do
    v="${x#*=}"; v="${v//[[:space:]]/_}"
    { printf '%s=%s\n' "${x%%=*}" "${v:--}" >> "${EV_FIELDS_FILE}"; } 2>/dev/null || true
  done
}
# Set only by main, in the subshell a logged command runs in, to a file main made with mktemp (EV_FLD),
# as it makes DIE_FILE's; never taken from the environment.
EV_FIELDS_FILE=""

# wait-pr's exit 1 means a check is red, and dropped-lines' that base lines were dropped, so a die before
# dispatch execs the binary (EXEC_PORTED), such as a bad config line, no binary or no swarm project,
# exits 2. The binary's own exit code is final: no trap runs after the exec.
if [[ "${1:-}" == wait-pr || "${1:-}" == dropped-lines ]]; then
  trap 'rc=$?; [[ ${rc} -eq 0 ]] || exit 2' EXIT
fi

# SWARM_SLEEP_SCALE multiplies the fixed sleeps (nap; default 1, make test sets 0.01). It is checked
# here, before anything runs: a bad one found at its first sleep would stop a command halfway, after a
# merge, a started agent or a started codex. At least 0.001, so the shortest of them (1 s) still
# sleeps a millisecond: 0, or a scale that rounds to it, would make a poll loop a busy one.
awk -v k="${SWARM_SLEEP_SCALE:-1}" 'BEGIN { exit !(k ~ /^[0-9]*\.?[0-9]+$/ && k + 0 >= 0.001) }' \
  || die "SWARM_SLEEP_SCALE: '${SWARM_SLEEP_SCALE}' is not a number of at least 0.001"

# The framework itself: this script's repo, whose docs/method.md the briefs point at.
SWARM_HOME="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# plugin_id <plugin root> — set PLUGIN, the plugin's ID in Claude Code (<plugin>@<marketplace>), and
# MARKETPLACE, the marketplace it was installed from, from <root>'s path. Claude Code installs a plugin
# at <dir>/plugins/cache/<marketplace>/<plugin>/<version>, so swarm-dev@swarm-dev-pre sits at
# plugins/cache/swarm-dev-pre/swarm-dev/<version>. Only whole path segments count: the two above
# <marketplace> must be exactly plugins, then cache, and PLUGIN_CACHED is then set. Any other path (a
# git checkout, a test's tree) leaves swarm-dev@swarm-dev and swarm-dev, and PLUGIN_CACHED empty: an
# update or a release's upgrade reads the install from Claude Code's record then (plugin.Installed in
# the update and _release-upgrade entries). It uses parameter expansion alone, as every call pays for it.
PLUGIN=swarm-dev@swarm-dev
MARKETPLACE=swarm-dev
PLUGIN_CACHED=""
plugin_id() {
  local up="${1%/*}" plugin market
  plugin="${up##*/}"; up="${up%/*}"
  market="${up##*/}"; up="${up%/*}"
  [[ -n "${plugin}" && -n "${market}" && "${up}" == */plugins/cache ]] || return 0
  PLUGIN="${plugin}@${market}"; MARKETPLACE="${market}"; PLUGIN_CACHED=1
}
plugin_id "${SWARM_HOME}"

# plugin_version — the top-level "version" string of the plugin.json on stdin, as python3's json.load
# reads it, in bash builtins alone: each process start counts in the speed job. It scans the text,
# keeping a stack of the open objects and arrays and reading each string to its closing quote, escapes
# included, so a "version" key in a nested object is never taken. With two top-level "version" keys the
# last wins, as in json.load. It exits 1 with nothing on stdout when the input is empty or not an
# object, the object never closes or has more than whitespace after it, it has no top-level "version",
# or that value is not a string. A \u escape in the value outside ASCII, or of NUL, also exits 1: bash
# 3.2's printf has no \u. It checks the brackets pair up and the escapes are JSON's, and no more of the
# grammar than that.
plugin_version() {
  local ws=$' \t\n\r' s rest c str chunk esc oct ch
  local stack="" key=0 want=0 found=0 bad ver="" closed=0
  local stop="[]\"{}[,:${ws}]"
  IFS= read -r -d '' s || true
  rest="${s#"${s%%[!"${ws}"]*}"}"
  [[ "${rest:0:1}" == "{" ]] || return 1
  while [[ -n "${rest}" ]]; do
    c="${rest:0:1}"
    case "${c}" in
      '"')
        rest="${rest:1}"; str=""; bad=0
        while :; do
          chunk="${rest%%[\"\\]*}"; str+="${chunk}"; rest="${rest:${#chunk}}"
          [[ -n "${rest}" ]] || return 1
          [[ "${rest:0:1}" == '"' ]] && { rest="${rest:1}"; break; }
          esc="${rest:1:1}"; rest="${rest:2}"
          case "${esc}" in
            '"'|"\\"|/) str+="${esc}" ;;
            b) str+=$'\b' ;;
            f) str+=$'\f' ;;
            n) str+=$'\n' ;;
            r) str+=$'\r' ;;
            t) str+=$'\t' ;;
            u)
              chunk="${rest:0:4}"; rest="${rest:4}"
              [[ "${chunk}" == [0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F] ]] || return 1
              if (( 16#${chunk} > 0 && 16#${chunk} < 128 )); then
                printf -v oct '%03o' "$((16#${chunk}))"; printf -v ch '%b' "\\0${oct}"; str+="${ch}"
              else
                bad=1
              fi ;;
            *) return 1 ;;
          esac
        done
        if [[ "${stack}" == "{" ]] && (( key )); then
          key=0; want=0
          if [[ "${str}" == version ]] && (( ! bad )); then want=1; fi
        elif (( want )); then
          want=0; ver="${str}"; found=$(( ! bad ))
        fi ;;
      '{'|'[')
        (( want )) && { want=0; found=0; }
        stack+="${c}"; key=0; [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      '}'|']')
        case "${stack:${#stack}-1}${c}" in '{}'|'[]') ;; *) return 1 ;; esac
        stack="${stack%?}"; key=0; rest="${rest:1}"
        [[ -n "${stack}" ]] || { closed=1; break; } ;;
      ,)
        [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      :|' '|$'\t'|$'\n'|$'\r')
        rest="${rest:1}" ;;
      *)
        (( want )) && { want=0; found=0; }
        # shellcheck disable=SC2295 # stop is a pattern: the characters a scalar ends at
        chunk="${rest%%${stop}*}"; rest="${rest:${#chunk}}" ;;
    esac
  done
  (( closed && found )) && [[ -z "${rest//["${ws}"]/}" ]] || return 1
  printf '%s\n' "${ver}"
}

# The binary's lib comes first: binary_ensure, below, in the version and update arms, runs before a
# project is looked for. It starts no process when sourced.
# shellcheck source=bin/lib/binary.sh
source "${SWARM_HOME}/bin/lib/binary.sh"

# Neither needs a project: they run before one is looked for. update runs in this copy's binary, as
# every other ported call does: with none, after binary_ensure's or binary_exe's line, it names the two
# claude commands to run, runs neither and exits 0. binary_ensure runs in a subshell, so the SWARMDEV_BIN
# it exports never reaches the new copy's swarm.sh version, which must fetch that copy's own binary.
case "${1:-}" in
  # version prints the installed version; then, in an installed copy with no binary, binary_ensure fetches
  # this version's binary or builds it from source; then the binary's version entry (cmd/swarm/version.go)
  # looks up the published version on the ref MARKETPLACE follows, or at SWARM_LATEST_URL, and warns when
  # it is newer. No failure is an error, so /swarm-dev:swarm still runs: with no binary, what binary_ensure
  # or binary_exe printed stays on stderr and version stops there, exit 0; a failed lookup prints nothing.
  # The binary gets no frame: there is no project yet.
  version)
    have="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"
    echo "swarm-dev ${have}"
    binary_ensure "${SWARM_HOME}" || exit 0
    version_bin="$(binary_exe)" || exit 0
    "${version_bin}" version "${SWARM_HOME}" "${MARKETPLACE}" "${SWARM_LATEST_URL:-}"; exit ;;
  # update execs the binary's update entry (cmd/swarm/update.go) with no frame, so a TERM, HUP or INT to
  # swarm.sh reaches the binary, which stops the claude or new copy it runs. It passes the plugin ID and
  # marketplace plugin_id set, whether the copy is in the plugin cache, and SWARM_UPDATE_WAIT's raw value.
  update)
    if ! (binary_ensure "${SWARM_HOME}") || ! update_bin="$(binary_exe)"; then
      echo "warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update ${MARKETPLACE}, then claude plugin update ${PLUGIN}"
      exit 0
    fi
    exec "${update_bin}" update "${PLUGIN}" "${MARKETPLACE}" "${PLUGIN_CACHED}" "${SWARM_UPDATE_WAIT:-}" ;;
esac

# Every other call, inside a project or not, first makes sure an installed copy has its checked binary
# (binary_ensure). When it cannot, its one line is the call's last: no command's bash runs.
binary_ensure "${SWARM_HOME}" || exit 1

# main_checkout <dir> — <dir> as it sits in its repo's main checkout, so a worktree resolves to the
# same project as the checkout it came from. Fails when <dir> is not in a git repo.
main_checkout() {
  local common top rel
  common="$(git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" || return 1
  top="$(git -C "$1" rev-parse --show-toplevel)"
  rel="${1#"${top}"}"
  echo "$(dirname "${common}")${rel}"
}

find_project() {
  local d
  if [[ -n "${SWARM_PROJECT:-}" ]]; then
    (cd "${SWARM_PROJECT}" 2>/dev/null && pwd -P) || die "SWARM_PROJECT ${SWARM_PROJECT} is not a directory"
    return
  fi
  d="$(pwd -P)"
  while [[ "${d}" != / ]]; do
    if [[ -f "${d}/.claude/swarm/config" ]]; then
      main_checkout "${d}" || echo "${d}"
      return
    fi
    d="$(dirname "${d}")"
  done
  main_checkout "$(pwd -P)" || die "not in a swarm project: no .claude/swarm/config above here and not in a git repo"
}

PROJECT_DIR="$(find_project)"
# A test names the checkout it runs from in SWARM_FORBID_PROJECT (scripts/test.sh and tests/test_helpers.sh
# set it to the main checkout): swarm.sh refuses to act on that project, named directly (a cd into it,
# SWARM_PROJECT) or through a worktree of it (SWARM_PROJECT naming the worktree, which find_project
# takes as given, so its main checkout is compared too). The hooks' own event lines (hooks/merge-guard.sh
# through the binary's _guard, hooks/lead-stop.sh through its _lead-stop) are not swarm.sh calls; each entry
# checks it itself and writes no line there.
if [[ -n "${SWARM_FORBID_PROJECT:-}" ]]; then
  forbid_dir="$(cd "${SWARM_FORBID_PROJECT}" 2>/dev/null && pwd -P)" || forbid_dir=""
  forbid_main="$(main_checkout "${PROJECT_DIR}" 2>/dev/null)" || forbid_main=""
  [[ -z "${forbid_main}" ]] || forbid_main="$(cd "${forbid_main}" 2>/dev/null && pwd -P)" || forbid_main=""
  if [[ -n "${forbid_dir}" ]] && [[ "$(cd "${PROJECT_DIR}" && pwd -P)" == "${forbid_dir}" || "${forbid_main}" == "${forbid_dir}" ]]; then
    die "SWARM_FORBID_PROJECT: ${PROJECT_DIR} is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in SWARM_PROJECT"
  fi
  unset forbid_dir forbid_main
fi
CONFIG_FILE="${PROJECT_DIR}/.claude/swarm/config"

# Every gh call this command makes, and every agent it starts (clean_env's wrapper passes PATH and SWARM_*
# on), goes through bin/gh-shim, which logs it to this project's .swarm/gh-calls.tsv for flow's
# gh_calls section, with the agent that ran it (SWARM_GH_CALLER, which clean_env's wrapper sets) and, for
# this command's own calls, `swarm.sh <command>` as its via: the outermost command's, so what a
# command runs through another swarm.sh (merge's wait) counts as the command
# that caused it. clean_env's wrapper drops the via, so an agent's own swarm.sh starts afresh.
GH_VIA="${1:-}"
# Set when another swarm.sh runs this one, which passes its SWARM_GH_VIA on (lead_rename reads it).
NESTED_CALL="${SWARM_GH_VIA:+1}"
export SWARM_GH_LOG="${PROJECT_DIR}/.swarm/gh-calls.tsv" SWARM_GH_VIA="${SWARM_GH_VIA:-swarm.sh ${GH_VIA//[^a-z-]/}}"
# The CI gate's workflow-file cache (internal/merge/wfcache.go) keeps each workflow listing and file it
# reads at a commit in this folder, for every later _ci-gate of this project. A value already set is
# kept, and set empty the cache is off, as every test sets it (tests/test_helpers.sh).
export SWARM_WORKFLOW_CACHE="${SWARM_WORKFLOW_CACHE-${PROJECT_DIR}/.swarm/workflow-cache}"
# First, not just present: a folder with a gh before it would take swarm.sh's calls past the shim.
GH_SHIM="${SWARM_HOME}/bin/gh-shim"
if [[ "${PATH}" != "${GH_SHIM}" && "${PATH}" != "${GH_SHIM}:"* ]]; then
  GH_PATH=":${PATH}:"; GH_PATH="${GH_PATH//:${GH_SHIM}:/:}"; GH_PATH="${GH_PATH#:}"; GH_PATH="${GH_PATH%:}"
  export PATH="${GH_SHIM}${GH_PATH:+:${GH_PATH}}"
fi

# Settings: one file per key in bin/settings/, named <NNN>-<key>, so two PRs that each add a setting
# touch only their own files. Each holds `default: <value>`, `check: <kind>` and `row: <its line in the
# settings table>`. The binary's _settings-load (cmd/swarm/settings_load.go, its rules in internal/config)
# reads them from disk in name order, which is CONFIG_KEYS' order, refuses a bad file with one line naming
# it, and prints four lines a setting: its key, default, check and row. load_settings sets CFG_<key> (the
# value), SRC_<key> (where it came from), CHECK_<key> (how load_config checks a value) and ROW_<key>
# (its table row; the binary's config entry, cmd/swarm/config.go, prints the table from the files) from them.
# A check is `positive`, `non-negative`, `one of <word>...`,
# or `code` for a key load_config's case has an arm for. A new setting needs no change here.
# It runs before the frame exists, so the call passes no die file a parent binary_run exported. It keeps
# the binary's path in BINARY_EXE_PATH (bin/lib/binary.sh), so the call checks the binary only here.
SETTINGS_DIR="${SWARM_HOME}/bin/settings"
load_settings() {
  local bin out key def chk row
  bin="$(binary_exe 2>&1)" || die "${bin}"
  [[ "${bin}" != /* ]] || BINARY_EXE_PATH="${bin}"
  out="$(SWARMDEV_DIE_FILE="" "${bin}" _settings-load "${SETTINGS_DIR}")" || exit 1
  CONFIG_KEYS=""
  # From a process substitution, not read <<<: bash 3.2 writes a here-string to a temp file, which a
  # read-only TMPDIR refuses, and splitting with expansions took 90 ms.
  while IFS= read -r key && IFS= read -r def && IFS= read -r chk && IFS= read -r row; do
    printf -v "CFG_${key}" '%s' "${def}"
    printf -v "SRC_${key}" default
    printf -v "CHECK_${key}" '%s' "${chk}"
    printf -v "ROW_${key}" '%s' "${row}"
    CONFIG_KEYS+="${CONFIG_KEYS:+ }${key}"
  done < <(printf '%s\n' "${out}")
  [[ -n "${CONFIG_KEYS}" ]] || die "${bin} _settings-load printed no settings: it is not this copy's swarm binary"
}
load_settings
# Keys an older swarm-dev read: a config that sets one still loads, with a warning, whatever its value.
REMOVED_KEYS="pr_per finished review_bot keep_panes"

# A finding kind, as log-finding takes it (internal/logfinding, through the frame) and demote_kinds lists them: short kebab-case.
FINDING_KIND_RE='^[a-z0-9]+(-[a-z0-9]+)*$'
FINDING_KIND_MAX=32

# load_config — read CONFIG_FILE as `key = value` lines. It is parsed, never sourced, so it cannot run
# code; a `$` or backtick is refused so nobody expects it to expand. Any bad line stops the script.
load_config() {
  local n=0 i line key value where words w check trailer='[A-Za-z][A-Za-z0-9-]*: [^;]*[^;[:space:]]'
  [[ -f "${CONFIG_FILE}" ]] || return 0
  while IFS= read -r line || [[ -n "${line}" ]]; do
    n=$((n + 1)); where="${CONFIG_FILE}:${n}"
    line="${line%%#*}"
    [[ "${line}" =~ ^[[:space:]]*$ ]] && continue
    [[ "${line}" =~ ^[[:space:]]*([a-z_]+)[[:space:]]*=[[:space:]]*(.*[^[:space:]])?[[:space:]]*$ ]] \
      || die "${where}: expected 'key = value'"
    key="${BASH_REMATCH[1]}"; value="${BASH_REMATCH[2]}"
    [[ "${key}" != lessons_file ]] || continue   # removed with lessons; an old config still loads, whatever its value
    if [[ " ${REMOVED_KEYS} " == *" ${key} "* ]]; then
      echo "swarm: warning: ${where}: ${key} was removed and is ignored; delete the line" >&2; continue
    fi
    [[ "${value}" != *'$'* && "${value}" != *'`'* ]] || die "${where}: ${key}: \$ and backticks are not expanded; write the value out"
    [[ " ${CONFIG_KEYS} " == *" ${key} "* ]] || die "${where}: unknown key '${key}' (known: ${CONFIG_KEYS})"
    check="CHECK_${key}"; check="${!check}"
    case "${check}" in
      positive)
        [[ "${value}" =~ ^[1-9][0-9]*$ ]] || die "${where}: ${key} must be a positive whole number, not '${value}'" ;;
      non-negative)
        [[ "${value}" =~ ^(0|[1-9][0-9]*)$ ]] || die "${where}: ${key} must be a non-negative whole number, not '${value}'" ;;
      "one of "*)
        read -r -a words <<< "${check#one of }"
        if [[ -z "${value}" || "${value}" == *" "* || " ${words[*]} " != *" ${value} "* ]]; then
          # The words as the message says them: "a or b", "a, b or c".
          w=""; for ((i = 0; i < ${#words[@]} - 1; i++)); do w+="${w:+, }${words[i]}"; done
          die "${where}: ${key} must be ${w:+${w} or }${words[${#words[@]} - 1]}, not '${value}'"
        fi ;;
    esac
    [[ "${check}" != code ]] || case "${key}" in
      board_dir|repos_dir)
        [[ -n "${value}" ]] || die "${where}: ${key} is empty"
        # init writes board_dir into quoted strings in CI's gate and the pre-commit hook.
        [[ "${key}" != board_dir || "${value}" != *[\"\\]* ]] || die "${where}: board_dir: \" and \\ are refused; name a plain path"
        # shellcheck disable=SC2088 # a literal ~ in the file, expanded here
        [[ "${value}" == "~" || "${value}" == "~/"* ]] && value="${HOME}${value:1}" ;;
      base_branches)
        [[ "${value}" =~ ^[A-Za-z0-9._/[:space:]-]*$ ]] || die "${where}: base_branches must be branch names separated by spaces, such as dev main, not '${value}'" ;;
      top_rung_rounds)
        # 1 would hold the first findings round after the lead's reset too, so no findings ever reach the builder.
        [[ "${value}" =~ ^[1-9][0-9]*$ && "${value}" -ge 2 ]] \
          || die "${where}: top_rung_rounds must be a whole number of 2 or more, not '${value}': at 1, every findings round after the lead lifts a top-rung hold would hold it again" ;;
      escalate_ladder)
        # Its models are checked once LADDER_MODELS is defined (model_rank).
        [[ "${value}" =~ ^([a-z0-9.-]+(,[a-z0-9.-]+)*)?$ ]] || die "${where}: escalate_ladder must be models separated by commas, such as sonnet,opus,fable, not '${value}'" ;;
      builder_subagent_model|fallback_reviewer)
        [[ "${value}" =~ ^[A-Za-z0-9._-]*(\[1m\])?$ ]] || die "${where}: ${key} must be a model name such as haiku, not '${value}'" ;;
      goal)
        [[ "${value}" == off || "${value}" =~ ^[1-9][0-9]*$ ]] || die "${where}: goal must be off or a positive whole number of turns, not '${value}'" ;;
      demote_kinds)
        # Each kind as log-finding takes it, so a kind the review agent logs can match the list.
        # read drops a trailing empty field, so a value ending in a comma gets one back to refuse.
        IFS=, read -r -a words <<< "${value}"
        [[ "${value}" != *, ]] || words+=("")
        for w in ${words[@]+"${words[@]}"}; do
          [[ "${w}" =~ ${FINDING_KIND_RE} && ${#w} -le ${FINDING_KIND_MAX} ]] \
            || die "${where}: demote_kinds: '${w}' is not a finding kind; name kinds separated by commas, each short kebab-case (${FINDING_KIND_MAX} characters at most), such as duplicate-code,efficiency, not '${value}'"   # loose-match: ok FINDING_KIND_RE is a fixed regex
        done ;;
      commit_trailers)
        [[ -z "${value}" || "${value}" =~ ^${trailer}([[:space:]]*\;[[:space:]]*${trailer})*$ ]] \
          || die "${where}: commit_trailers must be trailers such as Co-Authored-By: Name <email>, ; between several, not '${value}' (a # starts a comment, so no trailer can hold one)" ;;   # loose-match: ok trailer is a fixed regex
      usage_warn_percent)
        [[ -z "${value}" || ( "${value}" =~ ^[1-9][0-9]*$ && ${#value} -le 3 && "${value}" -le 100 ) ]] \
          || die "${where}: usage_warn_percent must be a whole number from 1 to 100, or empty for off, not '${value}'" ;;
      wake_action_floor)
        [[ "${value}" == off || ( "${value}" =~ ^[1-9][0-9]*$ && ${#value} -le 3 && "${value}" -le 100 ) ]] \
          || die "${where}: wake_action_floor must be off or a whole number from 1 to 100, not '${value}'" ;;
      max_load)
        # A load average per core: digits with an optional fraction, not zero. The binary's _load-hold compares it (load_hold).
        [[ "${value}" == off || ( "${value}" =~ ^[0-9]+(\.[0-9]+)?$ && "${value}" == *[1-9]* ) ]] \
          || die "${where}: max_load must be off or a positive number such as 1.5, a load average per core, not '${value}'" ;;
      bot_logins)
        # GitHub logins, a bot's with its [bot], separated by commas or blanks (review.ParseBots splits them).
        [[ "${value}" =~ ^[,[:space:]]*([A-Za-z0-9-]+(\[bot\])?([,[:space:]]+[A-Za-z0-9-]+(\[bot\])?)*)?[,[:space:]]*$ ]] \
          || die "${where}: bot_logins must be logins separated by commas, such as qa-reviewer,ci-bot, not '${value}'" ;;
      agent_env)
        # Reserved names are refused below, once binary_run's frame is set (the binary's _reserved-env).
        read -r -a words <<< "${value}"   # read, not a bare word list, so a * is never globbed
        for w in ${words[@]+"${words[@]}"}; do
          [[ "${w}" =~ ^[A-Z_][A-Z0-9_]*$ ]] || die "${where}: agent_env: '${w}' is not a variable name ([A-Z_][A-Z0-9_]*)"
        done ;;
    esac
    printf -v "CFG_${key}" '%s' "${value}"
    printf -v "SRC_${key}" '%s' "${where}"
  done < "${CONFIG_FILE}"
}
load_config

# abs_path <path> — <path>, relative to the project dir unless it is absolute.
abs_path() { if [[ "$1" == /* ]]; then echo "$1"; else echo "${PROJECT_DIR}/$1"; fi; }
# board_rel — the board's path from the project root with a trailing /, empty for a board at the root
# (a board outside the repo gives its full path, with the /).
board_rel() { [[ "${BOARD}" == "${PROJECT_DIR}" ]] || echo "${BOARD#"${PROJECT_DIR}"/}/"; }
# shellcheck disable=SC2154 # CFG_<key> is set from bin/settings/ by load_settings
BOARD="$(abs_path "${CFG_board_dir}")"
[[ -d "${BOARD}" ]] && BOARD="$(cd "${BOARD}" && pwd -P)"   # so a board_dir with .. is compared as the real path
# shellcheck disable=SC2034 # binary_run hands it to the binary as the repos_dir setting (bin/lib/binary.sh)
{ REPOS_DIR="$(dirname "${PROJECT_DIR}")"; [[ -z "${CFG_repos_dir}" ]] || REPOS_DIR="$(abs_path "${CFG_repos_dir}")"; }
PROJECT_IS_GIT=0; [[ -e "${PROJECT_DIR}/.git" ]] && PROJECT_IS_GIT=1
# A builder can change the board in its own PR only when the board is in the project's repo.
BOARD_IN_REPO=0; [[ ${PROJECT_IS_GIT} == 1 && "${BOARD}/" == "${PROJECT_DIR}/"* ]] && BOARD_IN_REPO=1

STATE_DIR="${PROJECT_DIR}/.swarm/state"
# Project rules every builder gets after the standard ones: commit trailers, secrets, ADR rules.
PROJECT_BRIEF="${PROJECT_DIR}/.claude/swarm/brief.md"
PANES_PER_TAB=4

# repo_dir <name> — where a story's repo is: the project itself when <name> is empty or the
# project's own name, else <repos_dir>/<name>. Fails, printing why on stdout, when there is no such
# repo. The rule is the binary's (internal/base's RepoDir, through cmd/swarm/reader_repodir.go).
repo_dir() { binary_run _reader repo-dir "$1"; }

# worktree_for <repo-dir> <slug> — where a story's worktree goes: beside its repo, in <repo>-wt/.
# shellcheck disable=SC2329 # hld_pr_open calls it
worktree_for() { echo "$(dirname "$1")/$(basename "$1")-wt/$2"; }

# base_for <repo-dir> — the branch a story starts from and merges into, fetched: the first
# base_branches entry origin has, or origin's default branch when the list is empty. Each is asked
# of origin itself, not the clone's cached refs, which a single-branch clone or a changed default
# would get wrong. A listed branch origin has but that will not fetch stops it, never falling back
# to the next. Never a guess. The rule is the binary's (internal/base's Pick, through cmd/swarm/base.go).
base_for() { binary_run _base "$1"; }

# ROLE_GROUPS: every role, by group, as internal/policy's table lists them; the binary's policy entry
# gives each role's model and effort (`binary_run policy <role>`). internal/policy's tests pin the two
# lists, and its ladder to LADDER_MODELS below, by running bash over this line.
ROLE_GROUPS="design:epic,epic-review,hld,hld-review,hld-lead planning:survey,lead,skeptic,critic,codex building:code,code-risky,code-sonnet,docs,chore,escalate conducting:conduct,review,review-fallback"
# BUILDER_ROLES: the building group, the roles that build a story (outcomes, builder_subagent_model),
# plus LEGACY_BUILDER_ROLES: roles nothing starts now, kept so agents.tsv's past builds still count.
# They are in neither policy nor the ladder.
LEGACY_BUILDER_ROLES="verify"
BUILDER_ROLES="${ROLE_GROUPS#*building:}"; BUILDER_ROLES="${BUILDER_ROLES%% *}"; BUILDER_ROLES="${BUILDER_ROLES//,/ } ${LEGACY_BUILDER_ROLES}"

# LADDER_MODELS: the models a building role runs on, low to high (the policy's). escalate_ladder names
# some of them, each once and rising, so a step-up never steps down or back; a build on a model below
# the ladder's first rung (a chore on haiku) steps to it.
LADDER_MODELS="haiku sonnet opus fable"
# model_rank <model> — how many of LADDER_MODELS come before <model>; fails for any other model.
model_rank() {
  local p=" ${LADDER_MODELS} " w
  [[ "${p}" == *" $1 "* ]] || return 1
  read -r -a w <<< "${p%%" $1 "*}"
  echo "${#w[@]}"
}
_rank=-1
# shellcheck disable=SC2154 # load_config assigns CFG_escalate_ladder and SRC_escalate_ladder with printf -v
for _m in ${CFG_escalate_ladder//,/ }; do
  _r="$(model_rank "${_m}")" \
    || die "${SRC_escalate_ladder}: escalate_ladder: '${_m}' is not one of the models building roles run on (${LADDER_MODELS})"
  (( _r > _rank )) \
    || die "${SRC_escalate_ladder}: escalate_ladder: '${_m}' comes after a model as high or higher; name each model once, from low to high, such as sonnet,opus,fable"
  _rank=${_r}
done

# agent_name <name> — the herdr agent name for anything started or waited on. start_agent and
# `wait` both map through here, so every caller agrees: lowercase, [a-z0-9_-], starting with a letter, at most AGENT_NAME_MAX characters.
AGENT_NAME_MAX=32
agent_name() {
  local n
  n=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')
  [[ "${n}" =~ ^[a-z] ]] || n="s${n}"
  printf '%s' "${n:0:${AGENT_NAME_MAX}}"
}

# cut_record <herdr-name> [names] — the one full name this project's records hold (cut_names; <names>
# is their lines read once, for a caller that asks about many) whose agent name is <herdr-name>. Fails,
# printing nothing: 1 when none does, 2 when more than one does, since names that share their first
# AGENT_NAME_MAX characters share herdr's name, which then never says whose it is.
cut_record() {
  local n c hit="" k=0
  while IFS= read -r n; do
    [[ -n "${n}" ]] || continue
    # A slug, the usual name, is its own agent name up to the cut; only another name pays agent_name's forks.
    if [[ "${n}" =~ ^[a-z][a-z0-9_-]*$ ]]; then c="${n:0:${AGENT_NAME_MAX}}"; else c="$(agent_name "${n}")"; fi
    [[ "${c}" == "$1" ]] || continue
    hit="${n}"; k=$((k + 1))
  done < <(printf '%s\n' "${2-$(cut_names)}" | sort -u)
  [[ ${k} -gt 0 ]] || return 1
  [[ ${k} -eq 1 ]] || return 2
  echo "${hit}"
}

# cut_names — the full names this project's records hold, one a line: the tab records' pane names
# (.swarm/state; a conductor's line names its role, and its brief its name), the briefs'
# (.swarm/briefs/<name>.md; <name>.held-findings.md and the like are a build's other files) and the
# board's stories'. Of .swarm/state it reads the tab records alone, whose names are labels with no
# dot: a file whose name has one is skipped, since codex's brief copies there (brief-<name>.md) hold
# prose that can be shaped like a tab record's line, and .tmp files and watch-seen's temporary
# files are no pane's. An epic named brief-<x> keeps its record brief-<x>,
# with no dot, so only the dot tells them apart. Like own_panes, it reads only lines shaped like a
# tab record, and always succeeds.
cut_names() {
  local f b files=()
  for f in "${STATE_DIR}"/*; do
    b="${f##*/}"
    [[ -f "${f}" && "${b}" != *.* ]] || continue
    files+=("${f}")
  done
  [[ ${#files[@]} -eq 0 ]] \
    || awk 'NF == 2 && $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/ && $2 != "conductor" { print $2 }' "${files[@]}" 2>/dev/null || true
  for f in "${PROJECT_DIR}/.swarm/briefs"/*.md "${BOARD}/stories"/*.md; do
    f="${f##*/}"; f="${f%.md}"
    [[ "${f}" == *[.*]* ]] || echo "${f}"
  done
}

json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }

# shellcheck source=bin/lib/agents.sh
source "${SWARM_HOME}/bin/lib/agents.sh"
# shellcheck source=bin/lib/reports.sh
source "${SWARM_HOME}/bin/lib/reports.sh"
# shellcheck source=bin/lib/build.sh
source "${SWARM_HOME}/bin/lib/build.sh"
# shellcheck source=bin/lib/board.sh
source "${SWARM_HOME}/bin/lib/board.sh"
# shellcheck source=bin/lib/merge.sh
source "${SWARM_HOME}/bin/lib/merge.sh"
# shellcheck source=bin/lib/lifecycle.sh
source "${SWARM_HOME}/bin/lib/lifecycle.sh"
# agent_env's names, each checked for its form by load_config: the binary's _reserved-env
# (cmd/swarm/story_env.go) names the first reserved one, in one call over them all, made only when
# agent_env is set, so a board without it starts no binary here.
# shellcheck disable=SC2154 # load_config assigns both with printf -v
if [[ -n "${CFG_agent_env}" ]]; then
  # shellcheck disable=SC2086 # split on purpose: load_config took each name as [A-Z_][A-Z0-9_]*, which globs nothing
  _key="$(binary_run _reserved-env ${CFG_agent_env})" \
    || die "${SRC_agent_env}: agent_env: ${_key} is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code"
fi

# EXEC_PORTED: the long-running read-only commands that, once marked, run in the binary in place of
# swarm.sh's own process (binary_exec), so a TERM, HUP or INT to swarm.sh's pid or group reaches the
# binary, and its exit code is final: wait-pr's and dropped-lines' EXIT trap does not run after the exec. main runs them
# with nothing after dispatch, so the exec skips nothing. merge runs so too, in main's logged subshell:
# main_signal waits for it while it frees its lock and stops a queued PR. wait --lead runs so too, every form of
# wait being the binary's (cmd/swarm/wait.go, lead_wait.go): it holds .swarm/lead/pid under swarm.sh's name
# (BINARY_EXEC_NAME), which internal/pidlock's LeadHolder and next's NoWaitCommand match.
# _upgrade-guard runs so too, so its parent is the upgrade worker that started it, which it watches
# (cmd/swarm/upgrade_guard.go): in a subshell its parent would be this swarm.sh.
# upgrade runs so too, in main's logged child, so the Go's parent is the swarm.sh whose pid it writes in
# .swarm/upgrade.pid, and a TERM to that child reaches the Go, which tells each conductor it paused to carry on.
EXEC_PORTED="wait-pr watch dropped-lines merge wait _upgrade-guard upgrade"

# Everything runs from main, called on the last line with `exit` beside it: bash reads a
# script as it executes, so a `git pull` that rewrites this file during a long `wait` would
# otherwise make it resume reading the new file mid-line.
# dispatch <command> [args] — run one command. A ported command, one with a marker bin/ported/<name>
# (is_ported), runs in the binary (binary_run), inside this frame: the project, the board and the
# settings are resolved above, and SWARM_FORBID_PROJECT and the gh shim already apply. A marked name in
# EXEC_PORTED replaces swarm.sh's process with the binary instead (binary_exec), and so does _step-up,
# ladder_step's read-only step-up: a TERM, HUP or INT to its group then ends the binary alone, which
# exits STEP_UP_PARTWAY once it closed the old builder. Every other name goes to its arm below.
dispatch() {
  cmd="${1:-}"; shift || true
  # The lead's first command labels its herdr workspace; the test hooks and lead-stop.sh's _step
  # (whose stderr the hook drops, which would hide a refusal) do not.
  [[ "${cmd}" == _* ]] || lead_rename
  # next and status keep their rows in .swarm/run-times.tsv (timed), as their bash arms did. status gets
  # its one argument, as its arm gave it, and NO_AGENT_ASKS and STARTS_PER_REVIEW (cmd/swarm/status_cmd.go).
  # tell's _findings-goal (cmd/swarm/tell.go) goes through findings_goal, which adds reply_sentence, bare under set -e;
  # with its marker, the _findings-goal arm below is never reached. merge gets what its release upgrade
  # takes from bash (merge_frame).
  if is_ported "${cmd}"; then
    [[ "${cmd}" != merge ]] || merge_frame
    case "${cmd}" in
      next) timed next binary_run next "$@" ;;
      _step-up) binary_exec "${cmd}" "$@" ;;
      # codex-review execs too, so main_signal's TERM to its child reaches the binary, which stops codex.
      codex-review) binary_exec "${cmd}" "$@" ;;
      status) timed status binary_run status "${1:-}" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" ;;
      _findings-goal) findings_goal "${1:?slug}" "${2:?since}" "${3:?goal file}" "${4:?from}" ;;
      *) if [[ " ${EXEC_PORTED} " == *" ${cmd} "* ]]; then binary_exec "${cmd}" "$@"
         else binary_run "${cmd}" "$@"; fi ;;
    esac
    return
  fi
  case "${cmd}" in
    # tell's reads and writes (cmd/swarm/tell.go): those its bash ran in $( ) or a condition run so here;
    # findings_goal and record_incident it ran bare, under set -e.
    _findings-goal) findings_goal "${1:?slug}" "${2:?since}" "${3:?goal file}" "${4:?from}" ;;
    _record-incident) record_incident "${1:?name}" "${2:?outcome}" "${3:-}" ;;
    _api-stopped) api_stopped "${1:?name}" "${2:?pane}" || exit $? ;;
    # reconcile's and review's (cmd/swarm/reconcile_arms.go): each runs bare or in a condition, as its bash
    # callers run it, and with no stdin where they give it none. With no pid, _close-idle-start waits on this swarm.sh.
    _restack-children) restack_children "${1:?slug}" "${@:2}" </dev/null ;;
    _close-idle-start) close_when_idle "${1:?name}" "${2:?pane}" "${3:-}" ;;
    _name)  agent_name "${1:?slug}"; echo ;;                      # test hook: the agent name for a slug
    _next-reads) next_bridge_reads "$@" ;;                       # the binary's batched reads of the rules next has not ported (next_bridge_reads)
    # The binary's _unblock-scan (cmd/swarm/unblock_scan.go): epic_planned's answer for one epic, which reads the board's history.
    _epic-planned) if epic_planned "${1:?epic}"; then echo yes; else echo no; fi ;;
    _board-rel) board_rel ;;                                      # test hook: the board's path from the project root
    _target) own_target "$(agent_name "${1:?name}")" ;;          # this project's pane for an agent name, to address herdr by
    _mtime) session_mtime "${1:?name}" ;;                         # test hook: the session-log mtime the stall rule reads
    _trusted) require_trusted "${1:?cwd}"; echo trusted ;;        # test hook: whether Claude Code trusts a folder
    _pane)  require_herdr; next_pane "${1:?tab}" "${2:?cwd}" "${3:-}" ;;   # layout test hook: a pane, no agent
    _lead-reads) lead_bridge_reads "$@" ;;                       # the binary's batched reads of the bash the lead's PR and agent lines need (lead_bridge_reads)
    _lead-starts) lead_bridge_starts "$@" ;;                     # the binary's detached starts the lead's poll leaves to bash (lead_bridge_starts)
    *) awk 'NR > 1 && /^#$/ && ++blank == 2 { exit } NR > 1' "$0"; exit 2 ;;   # the header up to the command list's end
  esac
}

# READ_ONLY_COMMANDS change nothing, so they are not logged: the readers, the waits conductors run
# all the time (wait, wait-pr, watch), and the test hooks (_name ...; _pane opens a pane for a layout test only).
# _require-trusted is the binary's helper entry that require_trusted runs: it reads .claude.json and writes nothing.
# _declines reads findings.tsv and writes nothing.
# _session-id and _session-state are the binary's helper entries that recorded_session and session_state run: each reads agents.tsv (and the session list on stdin) and writes nothing.
# _session-log is the binary's helper entry that finds a session's log, as close's archive of it does: it writes nothing.
# _finished is the one stories_finished runs: it reads the board's history through git and writes nothing.
# _tidy-panes is the binary's pick of the panes tidy closes, run alone: it reads the tab records and the herdr lists it is given, and writes nothing.
# _waiting-agents is the binary's helper entry with watch's waiting-agents lines (the watch entry reads them in process): it reads herdr's list on stdin and agents.tsv, and writes nothing.
# _session-mark and _session-took are the ones session_mark and session_took run: each reads a session's log and writes nothing.
# _session-mtime is the binary's helper entry that session_mtime runs: it reads a session's logs and writes nothing.
# _stuck-rows is the binary's helper entry that _prompt-lines runs in-process: it reads herdr's list, agents.tsv, .swarm/lead/stuck and session logs, and writes nothing.
# _goal-entry is the binary's helper entry that goal_entry runs: it reads a builder's session log and writes nothing.
# _restart-took reads a session's log and writes nothing: restart reads it in process (cmd/swarm/restart.go).
# _name-slug is the one name_to_slug runs: it reads its stdin and writes nothing.
# _usage-limit reads a pane's screen on its stdin and writes nothing: the wait reads it in Go (internal/screen's UsageLimit).
# _pane-clear reads a pane's screen on its stdin and writes nothing: tell reads it in Go (internal/tells' PaneClear).
# _clashes reads the board's stories and writes nothing.
# _dropped-lines is the dropped-lines check, which the dropped-lines command runs in-process: it reads the repo it is given through git, and gh for a merge of a parent's branch no merged PR lists, and changes nothing there.
# _fix-main writes a fix-main story, and logs its own main-red line, as merge's _fix-main-story does.
# _close-when-idle closes a retired review pane or a reported conductor, and logs its own close-when-idle line (the binary's, internal/idleclose).
# optimise writes nothing; with --file, the board-pr steps it runs log their own lines.
# doctor writes nothing: it reads files and runs version and login probes.
# stalls writes nothing: it reads the board, events.tsv, git, gh and herdr.
# _herdr-events reads herdr's event stream and writes nothing: the wait reads it in Go (internal/herdrwait's Wait).
# _test-running reads ps and writes nothing: the wait and the stall reads ask it in Go (internal/testrun's Running).
# _sign-blocked is the binary's signer probe, which the signer fixtures run alone (the stall reads ask it in process): it reads git and the signer programs and writes nothing.
# _outcomes-join writes nothing but the gh cache, as outcomes does: it is the join the binary's outcomes runs in-process.
# The lines a read-only command writes are wait's `nudge <name>` and `resume <name>`, one per nudge or API-error resume it sends,
# a conductor's watch's `pr-opened <slug>` when it says a story PR opened, and wait-pr's `first-green <slug>`, once per story PR.
# A conductor's watch also writes `wake-held <conductor>` when wake_action_floor held the line it found.
# outcomes (and flow and dataset, which run it) also appends to .swarm/outcomes-prs.tsv, its cache of finished stories' PRs.
# status and next each append one row to .swarm/run-times.tsv (timed), which flow's run_times section reads.
# _step (the binary's) keeps next's step in .swarm/step-cache, under the lock .swarm/step-cache.lock, for its next callers.
# Every other command is logged (fail closed: a new command is logged until it is named here or in bin/readonly/), and so
# is tidy --yes; tidy alone, and tidy --board, only list, and tidy --stop-old-lead writes no line, as nothing would
# read it, and nor does tidy --delete-origin. A command that is not one (a typo, --help) is not logged.
READ_ONLY_COMMANDS="status where swarms next config policy grants cost outcomes flow dataset retro review-yield features lessons findings wait wait-pr watch dropped-lines base _base _role _name _conductor _brief _board-rel _target _trusted _require-trusted _declines _name-slug _session-log _finished _goal-entry _login-expired _tidy-panes _session-id _session-state _session-mark _session-took _restart-took _agent-where _usage-limit _pane-clear _session-mtime _stuck-rows _dropped-lines _union-file _pane _mtime _step-up _review-red-scan _ci-red-scan _build-started _base-merged _step _tell-queue-check _fix-main optimise doctor _clashes _unblock-scan _epic-planned stalls _resend-box _test-running _sign-blocked _stuck-kinds _longest-child _outcomes-join _waiting-agents _close-when-idle _herdr-events"
# A new read-only command goes in bin/readonly/ instead, so stories that each add one never extend the
# line above: a file named after the command, whose one line says what it writes, if anything. Each
# file's name joins READ_ONLY_COMMANDS once, as swarm.sh loads, through a glob, so no process starts.
# A name holding a dot (the folder's README.md) is no command. tests/events_test.sh wants an empty file
# of the same name in tests/readonly/. This read stays in bash until the frame moves to Go.
for _ro in "${SWARM_HOME}"/bin/readonly/*; do
  if [[ -f "${_ro}" && "${_ro##*/}" != *.* ]]; then READ_ONLY_COMMANDS="${READ_ONLY_COMMANDS} ${_ro##*/}"; fi
done
unset _ro

# timed <command> <function> [args] — run the function, then log the run's row in RUN_TIMES_LOG (run_time_end).
# run_time_start <command> — note the run's start, its time and the 1-minute load average then.
# run_time_end — append the noted run's row, once: its start (UTC), command, seconds and load (- when
# uptime gives none). Only
# dispatch's status and next paths call these: _step and wait --lead read the board as next does, and log
# nothing. A run that fails before its end logs no row, nor does one with no .swarm/ to log in.
# A clock (now_ms) or a write that fails is skipped, and never fails the run. A run under
# a timed one is not
# timed: SWARM_RUN_TIMED, exported by the first, marks it. An agent never inherits it (clean_env's
# wrapper unsets it), though next starts conductors.
RUN_TIMES_LOG="${PROJECT_DIR}/.swarm/run-times.tsv"
RUN_TIME=""
timed() { run_time_start "$1"; shift; "$@"; run_time_end; }
run_time_start() {
  [[ -z "${SWARM_RUN_TIMED:-}" ]] || return 0
  export SWARM_RUN_TIMED=1
  local load at ms
  load="$(LC_ALL=C uptime 2>/dev/null | sed -nE 's/.*load averages?: *([0-9.]+).*/\1/p')" || load=""
  at="$(date -u +%Y-%m-%dT%H:%M:%SZ)" && ms="$(now_ms 2>/dev/null)" || return 0
  RUN_TIME="$1 ${at} ${ms} ${load:--}"
}
run_time_end() {
  [[ -n "${RUN_TIME}" ]] || return 0
  local cmd at ms load now
  read -r cmd at ms load <<< "${RUN_TIME}"
  RUN_TIME=""
  now="$(now_ms 2>/dev/null)" || return 0
  ms=$((now - ms))
  [[ -d "${RUN_TIMES_LOG%/*}" ]] || return 0
  { printf '%s\t%s\t%d.%03d\t%s\n' "${at}" "${cmd}" $((ms / 1000)) $((ms % 1000)) "${load}" >> "${RUN_TIMES_LOG}"; } 2>/dev/null || true
}

# is_command <name> — true when <name> is a ported command (is_ported) or one of dispatch's arms, read
# off its case statement.
is_command() {
  is_ported "$1" && return 0
  awk -v want="$1" '/^dispatch\(\) \{/ { d = 1; next } d && /^  esac/ { exit 1 }
    d && match($0, /^    [a-z_|-]+\)/) { n = split(substr($0, 5, RLENGTH - 5), a, "|"); for (i = 1; i <= n; i++) if (a[i] == want) exit 0 }' "$0"
}

# kill_tree <pid> — TERM a process and everything under it, children first, so nothing is orphaned.
# shellcheck disable=SC2317,SC2329 # called from main_signal
kill_tree() {
  local c
  for c in $(pgrep -P "$1" 2>/dev/null); do kill_tree "${c}"; done
  kill -TERM "$1" 2>/dev/null || true
}

# story_items <story file> <heading> — the items under a story's bold **<heading>** line: any text on
# that line, then the non-blank lines under it, up to the next bold line or markdown heading. The
# binary's _story-items entry (cmd/swarm/story_readers.go, internal/brief's Items) prints them.
# shellcheck disable=SC2329 # no bash caller left; tests/diff_fixtures_review_brief.sh reads it from this file
story_items() { binary_run _story-items "$1" "$2"; }

# main_signal <INT|TERM|HUP> — stop the logged command at once (it runs in the background, so this
# trap runs as soon as the signal lands; codex-review is waited for while it stops codex, upgrade while
# it stops its rounds, and merge while it takes a queued PR out of the queue), log it as
# interrupted, remove the temp file, and die of the same signal, so the exit status stays 128+N.
# shellcheck disable=SC2317,SC2329 # invoked by the signal traps
main_signal() {
  if [[ -n "${EV_CHILD:-}" && ( "${EV_CMD}" == codex-review || "${EV_CMD}" == upgrade ) ]]; then
    # Each stops its own tree: codex-review stops codex, and upgrade ends its rounds' calls once its stop
    # has cut the rounds (internal/upgraderun's stop), then tells each conductor it paused to carry on.
    # So it alone gets the TERM, and swarm.sh exits only once it is done. A TERM to the tree would end
    # an upgrade's herdr start before the stop, which then leaves its builder as failed, not stopped.
    # dispatch execs both, so the child is the binary. frame-stop-go's policy (a) carries this to Go.
    kill -TERM "${EV_CHILD}" 2>/dev/null || true; wait "${EV_CHILD}" || true
  elif [[ -n "${EV_CHILD:-}" ]]; then
    kill_tree "${EV_CHILD}"
    # A merge waiting on a merge queue stops the PR first (cmd/swarm/merge.go), so it is waited for.
    [[ "${EV_CMD}" != merge ]] || wait "${EV_CHILD}" || true
  fi
  record_event "${EV_CMD}" "${EV_TARGET#[+!]}" interrupted
  [[ "${EV_ERR}" == /dev/null ]] || rm -f "${EV_ERR}"
  [[ -z "${EV_FLD}" ]] || rm -f "${EV_FLD}"
  trap - "$1"
  kill -"$1" "$$"
}

# main <command> [args] — dispatch, and log each command that is not read-only to EVENTS_LOG with its
# outcome: ok, interrupted, the first line of a die at the command's own level, or failed (exit N).
# A die inside a nested $(...) gives only failed (exit N): a caller may have tolerated it, so its
# message could name the wrong failure; it was printed to stderr all the same. reconcile and unblock
# log one line per item themselves, and merge, intervene and hold (target !) every line they write, so main logs none
# for them but an interrupt. A tell's command is tell:<kind>, a close's close:<cause> and a
# board-pr's board-pr:<step>, a review-agent --next's review-agent:next with ok (round <n>) and a --recheck's
# review-agent:recheck, so the target
# stays the slug (a board-pr's name). A reset or drop
# that succeeds logs ok (<reason>), and a review ok (<PR URLs>), so outcomes can tell which PRs an
# epic's review handed over (the binary's review writes a review's decline-only and review-finished lines); a
# reset that lifts a hold (held_for:) logs as reset:held. A tell that sent
# nothing, queued for a busy agent or replaced by a newer one (on its way, or sent or queued since it
# read the agent's state), logs the queued: or replaced: line the binary's tell leaves in the die file, so
# it counts as no round. Its closing line carries key=value fields after the outcome (append_event's
# tail): first EV_FIELDS, space-separated, which an arm below may set before dispatch, then those the
# command kept with event_fields while it ran.
main() {
  local rc why a n f fields=()
  CALL_LINE="$*"
  [[ "${1:-}" != init ]] || init_check
  EV_CMD="${1:-}"; EV_TARGET=""; EV_OK=""; EV_ERR=/dev/null; EV_CHILD=""; EV_FIELDS=""; EV_FLD=""
  # upgrade's starter only detaches its worker (SWARM_UPGRADE_WORKER), which logs the run's one event.
  if [[ -z "${EV_CMD}" || " ${READ_ONLY_COMMANDS} " == *" ${EV_CMD} "* || ( "${EV_CMD}" == tidy && "${2:-}" != --yes ) ]] \
     || [[ "${EV_CMD}" == upgrade && "${SWARM_UPGRADE_WORKER:-}" != 1 && " $* " != *" --foreground "* ]] \
     || ! is_command "${EV_CMD}"; then
    dispatch "$@"; return
  fi
  case "${EV_CMD}" in
    agent) [[ -z "${3:-}" ]] || EV_TARGET="$(agent_name "$3")" ;;
    # A decline is logged as log-finding:declined (a filed one as log-finding:filed, a stale one as log-finding:stale), so its target stays <kind> <pr>, as for a fix; the
    # flags are skipped as the binary's log-finding skips them (its _finding-flags prints the outcome and the words they took).
    log-finding) read -r FINDING_OUTCOME FINDING_SKIP <<< "$(binary_run _finding-flags "${@:2}")"
                 [[ "${FINDING_OUTCOME}" == fixed ]] || EV_CMD="log-finding:${FINDING_OUTCOME}"
                 EV_TARGET="${*:$((FINDING_SKIP + 2)):2}" ;;
    reconcile|unblock) EV_TARGET=+ ;;
    merge|intervene|hold) EV_TARGET='!' ;;
    tidy) EV_TARGET=- ;;
    # The slug, which the stall rule reads; the kind goes with the command, and only a real one (the
    # old form, tell <slug> <file>, would put a path there).
    tell) EV_TARGET="${2:-}"; if is_tell_kind "${3:-}"; then EV_CMD="tell:$3"; fi ;;
    # Likewise a close's cause, and only a real one.
    # A cut herdr printed stands for the one full name under it (close_cut), here, so the close,
    # its line and stepped_up_since all take the full name.
    close) if [[ $# -ge 2 ]]; then close_cut "$2"; set -- "$1" "${CLOSE_NAME}" "${@:3}"; fi
           EV_TARGET="${2:-}"; if binary_run _close-cause "${3:-}"; then EV_CMD="close:$3"; fi ;;
    upgrade) EV_TARGET=""; for a in "${@:2}"; do [[ "${a}" == --* ]] || EV_TARGET="${a}"; done ;;   # its epic, not --foreground
    reset|drop) EV_TARGET="${2:-}"; EV_OK="ok (${*:3})"
                # Lifting a hold is not the story's one reset, so reset_at must not read it.
                if [[ "${EV_CMD}" == reset && "${2:-}" =~ ^[a-z0-9-]+$ && -f "${BOARD}/stories/$2.md" \
                      && -n "$(get_fm "${BOARD}/stories/$2.md" held_for)" ]]; then EV_CMD="reset:held"; fi ;;
    dialog) EV_TARGET="${2:-}"; EV_OK="ok (${3:-})" ;;
    # --head <sha> is no PR URL: the outcome lists the URLs alone, as without it.
    review) EV_TARGET="${2:-}"; if [[ "${3:-}" == --head ]]; then EV_OK="ok (${*:5})"; else EV_OK="ok (${*:3})"; fi ;;
    board-pr) EV_TARGET="${3:-}"; case "${2:-}" in start|open|done) EV_CMD="board-pr:$2" ;; esac ;;
    story) EV_TARGET="${2:-}"; [[ "${EV_TARGET}" != --strict ]] || EV_TARGET="${3:-}" ;;
    step-up) EV_TARGET="${2:-}"; if [[ "${EV_TARGET}" == --resume ]]; then EV_CMD="step-up:resume"; EV_TARGET="${3:-}"; fi ;;
    # A --next round or a --recheck is no review start, so flow's review-agent starts and review_wait never
    # read it; a recheck that passes counts no round, and one refused with a full round due counts the
    # round its wording nudge did not (review_rounds). A start's and a --next's line carry round=, the
    # round review_round gives before it runs: the round it starts.
    review-agent) EV_TARGET="${2:-}"
            case "${EV_TARGET}" in
              --next) EV_CMD="review-agent:next"; EV_TARGET="${3:-}"; n="$(review_round "${3:-}")"; EV_OK="ok (round ${n})"; EV_FIELDS="round=${n}" ;;
              --recheck) EV_CMD="review-agent:recheck"; EV_TARGET="${3:-}" ;;
              *) EV_FIELDS="round=$(review_round "${EV_TARGET}")" ;;
            esac ;;
    *) EV_TARGET="${2:-}" ;;
  esac
  EV_ERR="$(mktemp "${TMPDIR:-/tmp}/swarm-die.XXXXXX" 2>/dev/null)" || EV_ERR=/dev/null
  # event_fields' file, made before dispatch as the die file is, never a name built from it.
  [[ "${EV_ERR}" == /dev/null ]] || EV_FLD="$(mktemp "${TMPDIR:-/tmp}/swarm-fields.XXXXXX" 2>/dev/null)" || EV_FLD=""
  EV_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  trap 'main_signal INT' INT; trap 'main_signal TERM' TERM; trap 'main_signal HUP' HUP
  # In the background, with stdin kept, so `wait` returns the moment a signal lands.
  set +e
  (DIE_FILE="${EV_ERR}"; DIE_LEVEL="${BASH_SUBSHELL}"; EV_FIELDS_FILE="${EV_FLD}"; set -e; dispatch "$@") <&0 &
  EV_CHILD=$!
  wait "${EV_CHILD}"; rc=$?
  set -e
  trap - INT TERM HUP
  read -ra fields <<< "${EV_FIELDS}"
  if [[ -n "${EV_FLD}" && -f "${EV_FLD}" ]]; then while IFS= read -r f; do fields+=("${f}"); done < "${EV_FLD}"; fi
  if [[ "${EV_TARGET}" == '!' ]]; then
    :
  elif [[ ${rc} -ne 0 ]]; then
    why="$(head -1 "${EV_ERR}" 2>/dev/null || true)"
    record_event "${EV_CMD}" "${EV_TARGET#+}" "${why:-failed (exit ${rc})}" ${fields[@]+"${fields[@]}"}
  elif [[ "${EV_CMD}" == close* ]] && stepped_up_since "${EV_TARGET}" "${EV_START}"; then
    :   # a step-up took the close's place (internal/closeagent's Close): its escalate line ends that build
  elif [[ "${EV_CMD}" == restart ]]; then
    :   # restart (cmd/swarm/restart.go) logged its own ok line, naming how it started the builder
  elif [[ "${EV_CMD}" == tell:* ]] && why="$(head -1 "${EV_ERR}" 2>/dev/null)" && [[ "${why}" == queued:* || "${why}" == replaced:* ]]; then
    record_event "${EV_CMD}" "${EV_TARGET}" "${why}" ${fields[@]+"${fields[@]}"}   # the tell's outcome: nothing sent, so not ok
  elif [[ "${EV_TARGET}" != + ]]; then
    record_event "${EV_CMD}" "${EV_TARGET}" "${EV_OK}" ${fields[@]+"${fields[@]}"}
  fi
  [[ "${EV_ERR}" == /dev/null ]] || rm -f "${EV_ERR}"
  [[ -z "${EV_FLD}" ]] || rm -f "${EV_FLD}"
  return "${rc}"
}

main "$@"; exit
