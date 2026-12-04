---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing open from helpers-shared: Store.Glob is on main, since go-store-files has merged (f2b2a06f, https://github.com/redscaresu/swarm-dev/pull/1209).; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sessions/sessions.go, internal/sessions/sessions_test.go, internal/sessions/compare_test.go]
estimate_lines: 290
easy: false
---

# panes.py's session readers run as Go: session id, session state, prompt, expired login and turn since

Uses Store.Glob, on main since go-store-files merged (f2b2a06f). New rules package internal/sessions, over iface.Store. SessionID reads agents.tsv's last 7-field line for the name, claude only. SessionState comes with WHY_MAX (panes.py:47-56,496-516). IsPrompt, LoginExpired and TurnSince follow panes.py:57-81,455-486. Each takes the session id, where the Python looked it up from agents.tsv and a name, so the wiring calls SessionID first. Store.Glob takes its dir literally, as turn_since's glob.escape does. login_expired does not escape the projects folder (panes.py:65), and the port keeps that, so no output changes. LoginExpired passes Glob the folder's leading levels with no [, * or ? as the dir, and the rest of the folder as the pattern's first levels, so it matches what glob.glob(os.path.join(projects, "*", sid + ".jsonl")) matches. That is a bug: a projects folder named with [, * or ? can hide the log from login_expired. A follow-up for the lead to file after this epic: a fix: true story that escapes it, with its allow entry. A comparison test runs panes.py and the Go over the same agents.tsv files, listings and logs (exception 3). It skips, with a line saying so, once bin/lib/panes.py is gone, so panes-py-delete and panes-compare-delete can merge in either order; panes-compare-delete deletes it. Nothing calls it yet.

**Done when:**
- (1) The comparison test passes over: an agents.tsv with two lines for one name (the last wins), a codex line, a listing with a waiting session whose waitingFor is longer than WHY_MAX, a listing that is not JSON, a log whose last turn is an authentication_failed reply under a later automated prompt, a sidechain entry, a prompt typed just inside since less slack, a since of -, and a projects folder named with [ and *, for LoginExpired and TurnSince alike. (2) It goes red when IsPrompt alone counts a <task-notification>, when TurnSince alone drops the slack, when LoginExpired alone escapes the folder, and when panes.py's session_state alone stops cutting at WHY_MAX, each shown on a worktree copy without.git.
