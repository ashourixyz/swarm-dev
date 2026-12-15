#!/usr/bin/env bash
# plan_epic_test.sh — pins the plan-epic rules with a grep each. Run on another copy with
# `bash tests/plan_epic_test.sh <plan-epic.md> <reference.md> <epic.md>`; with no <reference.md> it
# reads every docs/reference*.md.
# shellcheck disable=SC2016 # the patterns hold literal backticks
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
F="${1:-$ROOT/commands/plan-epic.md}"
if [ -n "${2:-}" ]; then M=("$2"); else M=("$ROOT"/docs/reference*.md); fi
EPIC="${3:-$ROOT/commands/epic.md}"
fails=0

has() { # <name> <pattern> [text]
  local text="${3-$(cat "$F")}"
  if grep -qE -- "$2" <<< "$text"; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails + 1)); fi
}
hasnt() { # <name> <pattern> [text]
  local text="${3-$(cat "$F")}"
  if grep -qE -- "$2" <<< "$text"; then echo "FAIL $1"; fails=$((fails + 1)); else echo "ok   $1"; fi
}

step3=$(awk '/^\*\*3\. /{on=1} /^\*\*4\. |^\*\*Then report/{on=0} on' "$F")
step2=$(awk '/^\*\*2\. /{on=1} /^\*\*3\. /{on=0} on' "$F" | tr '\n' ' ' | tr -s ' ')
approval=$(printf '%s' "$(tr '\n' ' ' < "$F" | tr -s ' ')" | grep -oE 'On approval write one.*open the board PR `scope-\$1` with' || true)
# The file with line breaks folded to spaces, so a phrase wrapped over two lines still matches.
flat=$(tr '\n' ' ' < "$F" | tr -s ' ')
risk=$(printf '%s' "$flat" | grep -oE 'risk: high` only[^;]*;' || true)

has small-epic 'at most 3 stories with no `risk: high` is planned by the lead alone' "$flat"
has small-epic-codex 'one `swarm.sh codex-review` pass over them' "$flat"
has chain-depth 'at most 3 stories deep' "$flat"
has depends-on-names 'what it needs from each `depends_on`: the file, the function, or a `kind: lead` story.s \*\*You:\*\* step;' "$flat"
has needs-lead-step 'with what the story uses from it \(the file, the function, or a `kind: lead` story.s \*\*You:\*\* step\), empty when it has none' "$flat"
has report-chain 'longest chain'
has touches-file-part 'touches. entries are `file:part`, the part starting with the function or section name' "$step2"
has touches-bare-clash 'a bare file clashes only with the same bare file' "$step2"
has critic-bare-file 'a bare-file `touches` entry in a story that changes only part of the file \(the finding names the `file:part` entries to write instead\)' "$(printf '%s' "$step3" | tr '\n' ' ' | tr -s ' ')"
step0=$(awk '/^\*\*0\. /{on=1} /^\*\*1\. /{on=0} on' "$F" | tr '\n' ' ' | tr -s ' ')
has small-path-bare-file 'Check every story.s `touches` yourself.*a bare file where the story changes only part of the file gets one `file:part` entry per part instead' "$step0"
has large-epic-arm 'A large epic, one you judge at more than 8 stories \(too big for one full run\) whose \*\*Done when\*\* holds goals that can ship apart, becomes child epics instead of stories' "$step0"
has large-epic-outside-board 'for a board outside the project.s repo, where it is, with no worktree and no commit' "$step0"
has child-epic-shape '`docs/epics/<child>\.md` per goal, with front matter `status: active` \(`status: later` when \$1 is `later`[^)]*\), `parent: \$1`.* its own \*\*Done when\*\*' "$step0"
has child-not-on-parent 'plus any sibling it builds on, never the parent itself' "$step0"
has parent-split 'Set the parent.s `status: split`: nothing plans a split epic, and it counts as done once none of its children is left' "$step0"
has critic-in-step-3 'role `critic`' "$step3"
# The large-epic path: one split critic before the board PR, its findings logged, and the gaps it missed
# logged as escaped split-gaps. The medium path's steps start no split critic.
large=$(printf '%s' "$step0" | grep -oE 'A large epic.*A medium epic' || true)
has split-critic-step 'start one `split-critic` agent, role `critic` \(read-only\), on the parent and the drafted children' "$large"
has child-areas-line 'and an \*\*Areas:\*\* line naming the `file:part` areas it will change' "$large"
has split-critic-asks 'every parent \*\*Done when\*\* item maps to exactly one child.*`depends_on` order.*too big for one full plan' "$large"
has split-critic-output '`\.swarm/\$1/split-critic\.json` `\{findings:\[\{kind, why, fix\}\]\}`' "$large"
# Before the board PR: the critic starts first, and nothing before it opens the PR.
has split-critic-then-pr 'start one `split-critic` agent.*open the board PR' "$large"
hasnt split-critic-before-pr '[Oo]pen the board PR' "${large%%start one \`split-critic\` agent*}"
has log-split-critic 'log-finding --reviewer split-critic <kind> <board PR URL>.*log-finding --declined <reason> --reviewer split-critic <kind> <board PR URL>' "$large"
has split-critic-resume 'reuse its answer only when it is newer than the board PR.s worktree' "$large"
has log-split-gap 'log-finding --reviewer escaped split-gap <split.s board PR URL>' "$large"
hasnt medium-no-split-critic 'split-critic' "$(awk '/^\*\*1\. /{on=1} on' "$F")"
has risk-clause 'real-cloud, teardown, credentials and safety' "$risk"
if [ -n "$risk" ]; then hasnt risk-hygiene 'hygiene' "$risk"; else echo "FAIL risk-hygiene"; fails=$((fails + 1)); fi
has one-survey 'one agent \(lands, constraints and overlaps together\) unless the epic.s text names another repo' "$flat"
has survey-name 'named `survey`' "$flat"
has small-worktree 'board-pr start scope-.*commit them there' "$flat"
has small-open 'board-pr open scope-.*board-pr done scope-' "$flat"
has skeptic-chain 'depends_on` chain through it more than 3 stories deep' "$flat"
crit=$(printf '%s' "$step3" | awk '/one `critic`/{on=1} on' | tr '\n' ' ' | tr -s ' ')
has skeptic-high 'one `skeptic-<slug>` per `risk: high` story' "$flat"
has critic-risk 'should carry `risk: high`' "$crit"
has critic-clash 'a `touches` clash inside a wave' "$crit"
has critic-disjoint 'that its `needs` does not name' "$crit"
has critic-kind 'a wrong `kind`' "$crit"
has critic-graph 'given the `depends_on` graph and the waves' "$crit"
has critic-needs-adds 'names nothing the dependency.s own scope adds' "$crit"
has critic-shape 'Output `\{findings:\[...\], stories:\[\{slug, why\}\]\}`' "$crit"
has resume-skeptic 'A resume also starts a skeptic for each story the critic.s file moves to `risk: high`' "$flat"
has needs-schema 'done_when, needs, touches' "$flat"
has declined-reasons '`out-of-scope`, `nit` or `wrong`' "$flat"
has folded 'folded into'
has log-skeptic 'log-finding --reviewer skeptic[|]codex[|]critic <kind> <board PR URL>' "$flat"
has log-declined 'log-finding --declined <reason>'
has cap-step-2 'capped at one new command or one changed behaviour and about 300 lines' "$step2"
has cap-step-3 'over the cap of one new command or one changed behaviour and about 300 lines' "$(printf '%s' "$step3" | tr '\n' ' ' | tr -s ' ')"
has output-shape 'depends_on, estimate_lines, easy, fix, port\}\]' "$flat"
has front-matter 'front matter .*`estimate_lines`, `easy`' "$approval"
has report-estimate 'with `kind`, `estimate_lines`, `touches`' "$flat"
has readme-keys 'estimate_lines.*easy: true' "$(tr '\n' ' ' < "$ROOT/templates/docs/stories/README.md")"
has detect-split-step-2 'adds detection logic \(a new alert, check or classifier\) and runs over about 200 lines is split before the board PR' "$step2"
has detect-split-skeptic 'a story that adds detection logic \(a new alert, check or classifier\) and runs over about 200 lines by its `estimate_lines`, an unstated dependency' "$(printf '%s' "$step3" | tr '\n' ' ' | tr -s ' ')"
has depends-on-need-only 'give a story `depends_on` only when it uses something the other adds \(named in `needs`\) or shares a `touches` part, never for ordering alone \(waiting on a `lead` story.s \*\*You:\*\* step is a real need\): maximise concurrency by default' "$step2"
has write-early 'Every brief begins with the ground rules: \*You are scoping[^*]*Write your findings early to `<output>\.partial` and update it as you go, so a timed-out turn loses one item, not all, then rename it to the output file as your last step: only the output file means you finished' "$flat"
# The guard refuses `cd <dir>; <command>`, the form most of its blocks were, so the ground rules every
# planning brief begins with show the form it passes. If that sentence leaves them, this goes red.
has cd-form 'Every brief begins with the ground rules: \*You are scoping[^*]*Write `cd <dir> \|\| exit 1 && <command>`, never `cd <dir>; <command>`\.' "$flat"
has resume-partial 'A `\.partial` file is an unfinished run, not a result: start the agent, which carries on from it\.' "$flat"
has stale-partial 'Delete a `\.partial` that is not newer than `docs/epics/\$1\.md` \(for the split critic.s, than the board PR.s worktree\) first: it belongs to a previous plan' "$flat"
has start-from-partial 'If `<output>\.partial` exists, a run was cut off: start from it and carry on, do not redo it\. Write your findings early' "$flat"
has partial-is-writable 'write nothing (except|but) your output file and its `\.partial`, never commit' "$flat"
has only-files-epic 'with its `\.json\.partial`, the only files it may write' "$flat"
has critic-lead-need 'a `kind: lead` dependency.s \*\*You:\*\* step counts as the need when `needs` names it\)' "$crit"
has critic-needs-lead 'or a `kind: lead` dependency.s \*\*You:\*\* step\)' "$crit"
has depends-on-lead-need 'waiting on a `lead` story.s \*\*You:\*\* step is a real need' "$step2"
has critic-part-test 'a `depends_on` story that shares no `touches` part with it' "$crit"
has front-matter-part-test '`needs` when a dependency shares no `touches` part' "$flat"
hasnt no-blocked-by 'blocked_by'
hasnt no-verify 'verify'
hasnt no-version-bump 'needs no version bump'

# The section runs to the next ## or the end of whichever file holds it.
m=$(awk 'FNR==1{on=0} /^## Scoping an epic/{on=1;next} /^## /{on=0} on' "${M[@]}")
if [ -z "$m" ]; then echo "FAIL method-section"; fails=$((fails + 1)); fi
hasnt method-three-surveys 'three surveys' "$m"
hasnt method-then-critic 'then a critic' "$m"
mflat=$(tr '\n' ' ' <<< "$m" | tr -s ' ')
# Each planning agent's pane closes once its answer is read, never on a lone .partial (that agent may
# be started again from it), and a pane still working stays open and is named in the report.
has close-once-read 'Once you have read an agent.s `\.swarm/\$1/<name>\.json`, run `swarm\.sh close <name>-\$1` for it' "$flat"
has close-never-partial 'Never close an agent while only its `\.partial` exists: that run is unfinished, and the agent may be started again from it' "$flat"
has close-working-named 'A pane still working is left open, and your report names it' "$flat"
# The restart route in /swarm-dev:swarm closes an agent stuck on an error, often with only a .partial.
has close-error-exception 'The one exception is an agent stuck on an error, which you restart as /swarm-dev:swarm says: `swarm\.sh close <name>-\$1`, then start it again' "$flat"
# With every pane closed and no board PR yet, next's idle line for this epic is the run waiting for approval.
has close-idle-waiting 'Once every pane is closed and before the board PR opens, `swarm\.sh next` offers `plan-epic \$1`, either as its step or as the line `idle: epic \$1 has no plan running, exit: /swarm-dev:plan-epic \$1`, and `swarm\.sh wait --lead` can print that line\. Either one is this run waiting for the user.s approval, not a plan to start again' "$flat"
has method-close-once-read 'Each agent.s pane closes \(`swarm\.sh close <name>-<epic>`\) once its answer has been read, never while only its `\.partial` exists, except to restart one stuck on an error; a pane still working is left open, and the report names it' "$mflat"

# /epic writes a draft epic on the board with its four sections, and only the user's agreement makes it active.
e=$(cat "$EPIC")
eflat=$(tr '\n' ' ' <<< "$e" | tr -s ' ')
has epic-path 'docs/epics/<slug>\.md' "$e"
has epic-draft '^ *status: draft$' "$e"
for h in Problem Goals Non-goals Constraints; do has "epic-section-$h" "^ *## $h$" "$e"; done
has epic-active-on-agreement '[Oo]nly then, on the user.s agreement, set `status: active`; nothing plans a draft epic' "$eflat"
has epic-resume-draft-only 'is `status: draft`, resume it\. If the epic exists with any other status, it is live .* stop' "$eflat"
has epic-slug-chars 'every run of characters other than `a-z` and `0-9` into one `-`' "$eflat"
has epic-slug-backlog 'If the slug is empty or `backlog`.* stop' "$eflat"
has epic-file-name-first 'If `docs/epics/<argument>.md` exists, that file is the epic and its name is the slug' "$eflat"
has epic-resume-clears 'remove any old `D/ready` and `D/agreed`, on a resume too' "$eflat"
has epic-writes-agreed 'set `status: active`; nothing plans a draft epic\. The same edit writes `agreed: <YYYY-MM-DD>`' "$eflat"
has epic-resume-deletes-agreed 'delete any `agreed:` line from the epic.s front matter' "$eflat"
for f in templates/docs/epics/README.md board/epics/README.md; do
  t=$(tr '\n' ' ' < "$ROOT/$f" | tr -s ' ')
  has "epic-format-agreed-$f" '^agreed: <YYYY-MM-DD>' "$(cat "$ROOT/$f")"
  has "epic-format-active-$f" 'epic that is not `active` yet \(new, draft, `later`, `split`, `review` or `done`\) goes `active` only with `agreed:`[^.]*`parent:`[^.]*`epics`[^.]*`lead_epics = on`' "$t"
done
for f in commands/swarm.md skills/swarm-dev/SKILL.md; do
  s=$(tr '\n' ' ' < "$ROOT/$f" | tr -s ' ')
  has "user-agrees-$f" 'nly the user agrees [^.]*through /epic, which writes `agreed:` as it sets `status: active`' "$s"
  has "never-activate-$f" 'sets a new or draft epic `active` itself only when no agreement is needed: it has a `parent:`[^.]*`epics`[^.]*`lead_epics' "$s"
  has "stale-agreed-$f" 'An `agreed:` already on a draft is stale[^.]*does not count' "$s"
done
has epic-resume-stale-review 'on a resume, move it to `D/review-stale.md`' "$eflat"
has epic-agreed-watched-from-step-3 'watch for `D/agreed` from step 3 on, whatever has or has not happened in this step' "$eflat"
has epic-close-by-name '`swarm.sh close epic-<slug>`, then `swarm.sh close epic-review-<slug>`' "$eflat"
hasnt epic-no-tab-close 'swarm\.sh close epic`' "${eflat//'never `swarm.sh close epic`'/}"

[ "$fails" -eq 0 ]
