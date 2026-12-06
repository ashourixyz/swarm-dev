#!/usr/bin/env bash
# swarm_lead_rules_test.sh — commands/swarm.md keeps the lead's three rules from the v0.28.0 retro:
# plan independent epics at the same time, restart an agent at its first API-error stop, and judge
# an agent alive from events.tsv, its PR and the stall check, not a pane read. It also keeps the two
# from the v0.31.0 retro: make routine calls without asking and log each, and force-push a story
# branch only with --force-with-lease after the same-diff and signed checks. Each check fails when its rule is removed.
# shellcheck disable=SC2016  # the backticks in the patterns are literal text in the doc
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DOC="${REPO}/commands/swarm.md"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# has <doc> <regex> — yes when the doc, its lines joined, matches the regex.
has() {
  if tr '\n' ' ' < "$1" | tr -s ' ' | grep -E "$2" > /dev/null; then echo yes; else echo no; fi
}

check "plan independent epics at the same time, the next whenever fewer plans run than plan_parallel allows" yes \
  "$(has "${DOC}" 'Plan epics whose plans do not depend on each other at the same time, not one after another.*whenever fewer plans run than `swarm.sh config plan_parallel` prints, start the next independent epic.s `/plan-epic <epic>`')"
# The cap on plans at once (plan_parallel) is pinned in tests/plan_names_test.sh.
check "the plan-epic arm starts the next independent plan before it stops" yes \
  "$(has "${DOC}" 'approve the stories, that is the user.s decision: wait for it. Before you stop, start the next independent epic.s plan, as the planning rule under "More rules for the lead" says')"
check "a conductor is restarted by its agent name, the backlog's included" yes \
  "$(has "${DOC}" '`swarm.sh close <conductor>`, then the same `swarm.sh conduct <epic>` or `swarm.sh conduct --backlog` that started it.*`<conductor>` is its agent name as `next` or `status` prints it: `conduct-<epic>`, or `conduct-backlog-<dir>-<hash>`')"
check "a stuck planner is closed before its command runs again" yes \
  "$(has "${DOC}" 'A planner or co-author: `swarm.sh close <agent>`, since its name stays taken.*then run its command again')"
check "a restarted conductor gets its unread notes back" yes \
  "$(has "${DOC}" 'copy whichever of `\.swarm/inbox/<conductor>\.reading\.md` and `\.swarm/inbox/<conductor>\.md` exist into one file aside, since a new conductor deletes both.*If you saved any notes, send the copy again with `swarm.sh tell <conductor> note <copy>`')"
check "with goal on, a builder is held, not restarted" yes \
  "$(has "${DOC}" 'With `goal` on, a builder is never restarted: its conductor closes it `cleared-on-error`, which holds the story for you')"
check "only epics next would offer are planned early" yes \
  "$(has "${DOC}" 'for an `active` epic whose `depends_on` are done .a `later` one only after `swarm.sh plan-unasked <epic>`, as the `plan-epic` arm says., never a `draft` one')"
check "a restarted planner gets the line in its brief" yes \
  "$(has "${DOC}" 'A planner or co-author gets the line in the brief you write for its rerun, before it starts')"
check "each agent's stall signs are named" yes \
  "$(has "${DOC}" 'a story.s builder shows life through worktree commits, edits and PR updates, an agent with no story .a planner or conductor. through its own `events.tsv` lines, and any agent through its session log, a test suite running in its pane and a background task its session waits on')"
check "cross-epic order goes in depends_on through board-pr" yes \
  "$(has "${DOC}" 'put that order in a story.s `depends_on` once the other epic.s plan exists.*`swarm.sh board-pr`')"
check "restart at the first API-error stop, naming each route" yes \
  "$(has "${DOC}" 'Restart an agent at its first .Request timed out. or API-error stop that its own retries did not clear.*`swarm.sh restart <slug>`.*`swarm.sh review-agent <slug> <PR URL>`.*`swarm.sh conduct --backlog`')"
check "the restart is followed by a tell, since restart and conduct take no brief" yes \
  "$(has "${DOC}" 'take no brief.*to write its output as it goes.*A builder comes back working, so run `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background: the tell goes once its turn ends. A wait that times out or prints anything but `idle` or `done`.*sends nothing: deal with what it printed, then send the file again the same way.*`swarm.sh tell <conductor> note <file>` goes in busy or not')"
check "the stuck: api error arm follows the restart rule by name" yes \
  "$(has "${DOC}" 'prints .stuck: api error. .exit 4.*restart the agent as the restart rule under "More rules for the lead" says')"
check "a conductor is closed only when the restart rule says so" yes \
  "$(has "${DOC}" 'Never close a conductor that has not reported, unless the restart rule under "More rules for the lead" says to')"
check "alive from events.tsv, its PR and status, never a pane read alone" yes \
  "$(has "${DOC}" 'whether an agent is alive from .\.swarm/events\.tsv., its PR where it has one, and `swarm.sh status`, never from a pane read alone')"
check "status shows the state and acts on nothing" yes \
  "$(has "${DOC}" '`status` shows the agent.s state and acts on nothing')"
check "wait --stall is not a liveness check" yes \
  "$(has "${DOC}" 'Do not use `swarm.sh wait --stall` as a check')"

check "routine calls are the lead's, each logged with intervene" yes \
  "$(has "${DOC}" 'Make the routine calls yourself, without asking the user first.*restart a dead or stuck agent.*start review agents and conductors.*throttle or restore load.*Log each one as it happens, as a `lead-hand` line in the form above')"
check "the user still decides held merges, You: steps, money, credentials and their settings" yes \
  "$(has "${DOC}" 'Ask the user only for what is theirs: a merge `swarm.sh merge` holds for a protected path or dropped lines, a `kind: lead` story.s \*\*You:\*\* steps, anything that spends money or touches credentials, and a change to their own settings files')"
check "a lead force-push is story/* only, with its lease pinned to the checked head" yes \
  "$(has "${DOC}" 'A force-push to a `story/\*` branch the swarm owns .a story.s PR branch. is a routine call too, in one form only: `git push --force-with-lease=<branch>:<old-head> origin <new-head>:<branch>`, naming the branch and both SHAs. Never `--force`, never a bare `--force-with-lease`, and never any other branch.')"
check "the force-push waits on the same-diff and signed checks, and is logged" yes \
  "$(has "${DOC}" 'The PR.s diff is unchanged: `git diff-tree -r --ignore-submodules=none "\$\(git merge-base origin/<base> <old-head>\)" <old-head>` and the same for `<new-head>` print the same.* Every commit you push is signed: .*shows `G` or `U` .a good signature. on each line. If either check fails, do not push.*Log the push the same way, with the PR URL, both SHAs and why')"

if (( fails > 0 )); then echo "${fails} failed"; exit 1; fi
echo "all passed"
