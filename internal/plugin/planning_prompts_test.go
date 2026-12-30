package plugin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// planningRoot is the repo root, from this package's folder.
const planningRoot = "../.."

// planningRunTimeout bounds each git and sh the carried-epic loop's test runs.
const planningRunTimeout = time.Minute

// planningPin is one rule a planning prompt or its docs must state, or, with want false, must not.
type planningPin struct {
	name    string // the name its bash check had
	file    string // from the repo root; a glob's files are read as one text
	section string // the part of the file it holds in: "raw", "folded", "unquoted" or one of planningCuts
	pattern string // ^ and $ match at each line of the section
	want    bool
}

// planningPins is every rule, grouped by the command whose rules they are.
var planningPins = []planningPin{
	// /hld
	{"description", "commands/hld.md", "unquoted", `^--- description: Use when asked to write, start or resume an HLD or a design\.`, true},
	{"argument-hint", "commands/hld.md", "unquoted", `argument-hint: "`, true},
	{"dated-file", "commands/hld.md", "unquoted", "`<file>` is `YYYY-MM-DD-<slug>`, dated today: create `docs/hld/<file>\\.md` from the skeleton", true},
	{"fills-title-date", "commands/hld.md", "unquoted", "fill in `title:` and `date:`", true},
	{"exact-slug", "commands/hld.md", "unquoted", "without its leading `YYYY-MM-DD-`, is exactly that slug", true},
	{"resume-by-file-name", "commands/hld.md", "unquoted", "with its file name without `\\.md` as the argument, never its `title:`", true},
	{"argument-not-readme", "commands/hld.md", "unquoted", "exists and is not the README", true},
	{"bare-headings", "commands/hld.md", "unquoted", "write the ten section headings bare \\(`## Problem`", true},
	{"no-slash", "commands/hld.md", "unquoted", "If the argument contains `/`, stop", true},
	{"slug-from-file", "commands/hld.md", "unquoted", "by name or by title, `<file>` is its name without `\\.md` and `<slug>` is `<file>` without its leading `YYYY-MM-DD-`", true},
	{"reviewer-path", "commands/hld.md", "unquoted", "attack the draft in `docs/hld/<file>\\.md`", true},
	{"d-dir", "commands/hld.md", "unquoted", "`D` below is `\\.swarm/hld-<slug>`", true},
	{"resume-draft-grep", "commands/hld.md", "unquoted", "grep -l '\\^status: draft\\$' docs/hld/\\*\\.md`, never the README", true},
	{"several-ask", "commands/hld.md", "unquoted", "Several: list them with their titles and ask which", true},
	{"hld-tab", "commands/hld.md", "unquoted", "swarm\\.sh agent _hld hld-<slug> \"\\$PWD\" hld \\.swarm/briefs/hld-<slug>\\.md` \\(the tab `_hld`", true},
	{"review-tab", "commands/hld.md", "unquoted", `swarm\.sh agent _hld hld-review-<slug> "\$PWD" hld-review <brief>`, true},
	{"grants-asked", "commands/hld.md", "unquoted", "Ask the user which `grants:` the HLD carries .* never fill `grants:` in by yourself", true},
	{"grants-attacked", "commands/hld.md", "unquoted", "its `grants:` as a risk", true},
	{"agreed-only-on-file", "commands/hld.md", "unquoted", "Once `D/agreed` exists, and only then, on the user.s agreement, set `status: agreed`", true},
	{"resume-clears", "commands/hld.md", "unquoted", "remove any old `D/ready` and `D/agreed`, on a resume too", true},
	{"agreed-watched-from-step-3", "commands/hld.md", "unquoted", "watch for `D/agreed` from step 3 on", true},
	{"close-by-name", "commands/hld.md", "unquoted", "`swarm\\.sh close hld-<slug>`, then `swarm\\.sh close hld-review-<slug>`", true},
	{"codex-pass", "commands/hld.md", "unquoted", "board PR named `agree-<name>`\\. .*run one `swarm\\.sh codex-review` pass in the worktree and fix what it finds, then run `swarm\\.sh board-pr open agree-<name>", true},
	{"no-tab-close", "commands/hld.md", "unquoted less never-close", "swarm\\.sh close hld`", false},
	{"no-active", "commands/hld.md", "unquoted", "status: active", false},
	// /plan-epic, and /epic with it
	{"small-epic", "commands/plan-epic.md", "folded", "at most 3 stories with no `risk: high` is planned by the lead alone", true},
	{"small-epic-codex", "commands/plan-epic.md", "folded", "one `swarm.sh codex-review` pass over them", true},
	{"chain-depth", "commands/plan-epic.md", "folded", "at most 3 stories deep", true},
	{"depends-on-names", "commands/plan-epic.md", "folded", "what it needs from each `depends_on`: the file, the function, or a `kind: lead` story.s \\*\\*You:\\*\\* step;", true},
	{"needs-lead-step", "commands/plan-epic.md", "folded", "with what the story uses from it \\(the file, the function, or a `kind: lead` story.s \\*\\*You:\\*\\* step\\), empty when it has none", true},
	{"report-chain", "commands/plan-epic.md", "raw", "longest chain", true},
	{"touches-file-part", "commands/plan-epic.md", "step 2", "touches. entries are `file:part`, the part starting with the function or section name", true},
	{"touches-bare-clash", "commands/plan-epic.md", "step 2", "a bare file clashes only with the same bare file", true},
	{"critic-bare-file", "commands/plan-epic.md", "step 3", "a bare-file `touches` entry in a story that changes only part of the file \\(the finding names the `file:part` entries to write instead\\)", true},
	{"small-path-bare-file", "commands/plan-epic.md", "step 0", "Check every story.s `touches` yourself.*a bare file where the story changes only part of the file gets one `file:part` entry per part instead", true},
	{"large-epic-arm", "commands/plan-epic.md", "step 0", `A large epic, one you judge at more than 8 stories \(too big for one full run\) whose \*\*Done when\*\* holds goals that can ship apart, becomes child epics instead of stories`, true},
	{"large-epic-outside-board", "commands/plan-epic.md", "step 0", "for a board outside the project.s repo, where it is, with no worktree and no commit", true},
	{"child-epic-shape", "commands/plan-epic.md", "step 0", "`docs/epics/<child>\\.md` per goal, with front matter `status: active` \\(`status: later` when \\$1 is `later`[^)]*\\), `parent: \\$1`.* its own \\*\\*Done when\\*\\*", true},
	{"child-not-on-parent", "commands/plan-epic.md", "step 0", "plus any sibling it builds on, never the parent itself", true},
	{"parent-split", "commands/plan-epic.md", "step 0", "Set the parent.s `status: split`: nothing plans a split epic, and it counts as done once none of its children is left", true},
	{"critic-in-step-3", "commands/plan-epic.md", "step 3", "role `critic`", true},
	{"split-critic-step", "commands/plan-epic.md", "large", "start one `split-critic` agent, role `critic` \\(read-only\\), on the parent and the drafted children", true},
	{"child-areas-line", "commands/plan-epic.md", "large", "and an \\*\\*Areas:\\*\\* line naming the `file:part` areas it will change", true},
	{"split-critic-asks", "commands/plan-epic.md", "large", "every parent \\*\\*Done when\\*\\* item maps to exactly one child.*`depends_on` order.*too big for one full plan", true},
	{"split-critic-output", "commands/plan-epic.md", "large", "`\\.swarm/\\$1/split-critic\\.json` `\\{findings:\\[\\{kind, why, fix\\}\\]\\}`", true},
	{"split-critic-then-pr", "commands/plan-epic.md", "large", "start one `split-critic` agent.*open the board PR", true},
	{"split-critic-before-pr", "commands/plan-epic.md", "large before critic", "[Oo]pen the board PR", false},
	{"log-split-critic", "commands/plan-epic.md", "large", "log-finding --reviewer split-critic <kind> <board PR URL>.*log-finding --declined <reason> --reviewer split-critic <kind> <board PR URL>", true},
	{"split-critic-resume", "commands/plan-epic.md", "large", "reuse its answer only when it is newer than the board PR.s worktree", true},
	{"log-split-gap", "commands/plan-epic.md", "large", "log-finding --reviewer escaped split-gap <split.s board PR URL>", true},
	{"medium-no-split-critic", "commands/plan-epic.md", "after step 0", "split-critic", false},
	{"risk-clause", "commands/plan-epic.md", "risk", "real-cloud, teardown, credentials and safety", true},
	{"risk-hygiene", "commands/plan-epic.md", "risk", "hygiene", false},
	{"one-survey", "commands/plan-epic.md", "folded", `one agent \(lands, constraints and overlaps together\) unless the epic.s text names another repo`, true},
	{"survey-name", "commands/plan-epic.md", "folded", "named `survey`", true},
	{"small-worktree", "commands/plan-epic.md", "folded", "board-pr start scope-.*commit them there", true},
	{"small-open", "commands/plan-epic.md", "folded", "board-pr open scope-.*board-pr done scope-", true},
	{"skeptic-chain", "commands/plan-epic.md", "folded", "depends_on` chain through it more than 3 stories deep", true},
	{"skeptic-high", "commands/plan-epic.md", "folded", "one `skeptic-<slug>` per `risk: high` story", true},
	{"critic-risk", "commands/plan-epic.md", "critic", "should carry `risk: high`", true},
	{"critic-clash", "commands/plan-epic.md", "critic", "a `touches` clash inside a wave", true},
	{"critic-disjoint", "commands/plan-epic.md", "critic", "that its `needs` does not name", true},
	{"critic-kind", "commands/plan-epic.md", "critic", "a wrong `kind`", true},
	{"critic-graph", "commands/plan-epic.md", "critic", "given the `depends_on` graph and the waves", true},
	{"critic-needs-adds", "commands/plan-epic.md", "critic", "names nothing the dependency.s own scope adds", true},
	{"critic-shape", "commands/plan-epic.md", "critic", "Output `\\{findings:\\[...\\], stories:\\[\\{slug, why\\}\\]\\}`", true},
	{"resume-skeptic", "commands/plan-epic.md", "folded", "A resume also starts a skeptic for each story the critic.s file moves to `risk: high`", true},
	{"needs-schema", "commands/plan-epic.md", "folded", "done_when, needs, touches", true},
	{"declined-reasons", "commands/plan-epic.md", "folded", "`out-of-scope`, `nit` or `wrong`", true},
	{"folded", "commands/plan-epic.md", "raw", "folded into", true},
	{"log-skeptic", "commands/plan-epic.md", "folded", "log-finding --reviewer skeptic[|]codex[|]critic <kind> <board PR URL>", true},
	{"log-declined", "commands/plan-epic.md", "raw", "log-finding --declined <reason>", true},
	{"cap-step-2", "commands/plan-epic.md", "step 2", "capped at one new command or one changed behaviour and about 300 lines", true},
	{"cap-step-3", "commands/plan-epic.md", "step 3", "over the cap of one new command or one changed behaviour and about 300 lines", true},
	{"output-shape", "commands/plan-epic.md", "folded", `depends_on, estimate_lines, easy, fix, port\}\]`, true},
	{"front-matter", "commands/plan-epic.md", "approval", "front matter .*`estimate_lines`, `easy`", true},
	{"report-estimate", "commands/plan-epic.md", "folded", "with `kind`, `estimate_lines`, `touches`", true},
	{"readme-keys", "templates/docs/stories/README.md", "folded", "estimate_lines.*easy: true", true},
	{"detect-split-step-2", "commands/plan-epic.md", "step 2", `adds detection logic \(a new alert, check or classifier\) and runs over about 200 lines is split before the board PR`, true},
	{"detect-split-skeptic", "commands/plan-epic.md", "step 3", "a story that adds detection logic \\(a new alert, check or classifier\\) and runs over about 200 lines by its `estimate_lines`, an unstated dependency", true},
	{"depends-on-need-only", "commands/plan-epic.md", "step 2", "give a story `depends_on` only when it uses something the other adds \\(named in `needs`\\) or shares a `touches` part, never for ordering alone \\(waiting on a `lead` story.s \\*\\*You:\\*\\* step is a real need\\): maximise concurrency by default", true},
	{"write-early", "commands/plan-epic.md", "folded", "Every brief begins with the ground rules: \\*You are scoping[^*]*Write your findings early to `<output>\\.partial` and update it as you go, so a timed-out turn loses one item, not all, then rename it to the output file as your last step: only the output file means you finished", true},
	{"cd-form", "commands/plan-epic.md", "folded", "Every brief begins with the ground rules: \\*You are scoping[^*]*Write `cd <dir> \\|\\| exit 1 && <command>`, never `cd <dir>; <command>`\\.", true},
	{"resume-partial", "commands/plan-epic.md", "folded", "A `\\.partial` file is an unfinished run, not a result: start the agent, which carries on from it\\.", true},
	{"stale-partial", "commands/plan-epic.md", "folded", "Delete a `\\.partial` that is not newer than `docs/epics/\\$1\\.md` \\(for the split critic.s, than the board PR.s worktree\\) first: it belongs to a previous plan", true},
	{"start-from-partial", "commands/plan-epic.md", "folded", "If `<output>\\.partial` exists, a run was cut off: start from it and carry on, do not redo it\\. Write your findings early", true},
	{"partial-is-writable", "commands/plan-epic.md", "folded", "write nothing (except|but) your output file and its `\\.partial`, never commit", true},
	{"only-files-epic", "commands/plan-epic.md", "folded", "with its `\\.json\\.partial`, the only files it may write", true},
	{"critic-lead-need", "commands/plan-epic.md", "critic", "a `kind: lead` dependency.s \\*\\*You:\\*\\* step counts as the need when `needs` names it\\)", true},
	{"critic-needs-lead", "commands/plan-epic.md", "critic", "or a `kind: lead` dependency.s \\*\\*You:\\*\\* step\\)", true},
	{"depends-on-lead-need", "commands/plan-epic.md", "step 2", "waiting on a `lead` story.s \\*\\*You:\\*\\* step is a real need", true},
	{"critic-part-test", "commands/plan-epic.md", "critic", "a `depends_on` story that shares no `touches` part with it", true},
	{"front-matter-part-test", "commands/plan-epic.md", "folded", "`needs` when a dependency shares no `touches` part", true},
	{"no-blocked-by", "commands/plan-epic.md", "raw", "blocked_by", false},
	{"no-verify", "commands/plan-epic.md", "raw", "verify", false},
	{"no-version-bump", "commands/plan-epic.md", "raw", "needs no version bump", false},
	{"method-three-surveys", "docs/reference*.md", "scoping", "three surveys", false},
	{"method-then-critic", "docs/reference*.md", "scoping", "then a critic", false},
	{"close-once-read", "commands/plan-epic.md", "folded", "Once you have read an agent.s `\\.swarm/\\$1/<name>\\.json`, run `swarm\\.sh close <name>-\\$1` for it", true},
	{"close-never-partial", "commands/plan-epic.md", "folded", "Never close an agent while only its `\\.partial` exists: that run is unfinished, and the agent may be started again from it", true},
	{"close-working-named", "commands/plan-epic.md", "folded", "A pane still working is left open, and your report names it", true},
	{"close-error-exception", "commands/plan-epic.md", "folded", "The one exception is an agent stuck on an error, which you restart as /swarm-dev:swarm says: `swarm\\.sh close <name>-\\$1`, then start it again", true},
	{"close-idle-waiting", "commands/plan-epic.md", "folded", "Once every pane is closed and before the board PR opens, `swarm\\.sh next` offers `plan-epic \\$1`, either as its step or as the line `idle: epic \\$1 has no plan running, exit: /swarm-dev:plan-epic \\$1`, and `swarm\\.sh wait --lead` can print that line\\. Either one is this run waiting for the user.s approval, not a plan to start again", true},
	{"method-close-once-read", "docs/reference*.md", "scoping", "Each agent.s pane closes \\(`swarm\\.sh close <name>-<epic>`\\) once its answer has been read, never while only its `\\.partial` exists, except to restart one stuck on an error; a pane still working is left open, and the report names it", true},
	{"epic-path", "commands/epic.md", "raw", `docs/epics/<slug>\.md`, true},
	{"epic-draft", "commands/epic.md", "raw", "^ *status: draft$", true},
	{"epic-section-Problem", "commands/epic.md", "raw", "^ *## Problem$", true},
	{"epic-section-Goals", "commands/epic.md", "raw", "^ *## Goals$", true},
	{"epic-section-Non-goals", "commands/epic.md", "raw", "^ *## Non-goals$", true},
	{"epic-section-Constraints", "commands/epic.md", "raw", "^ *## Constraints$", true},
	{"epic-active-on-agreement", "commands/epic.md", "folded", "[Oo]nly then, on the user.s agreement, set `status: active`; nothing plans a draft epic", true},
	{"epic-resume-draft-only", "commands/epic.md", "folded", "is `status: draft`, resume it\\. If the epic exists with any other status, it is live .* stop", true},
	{"epic-slug-chars", "commands/epic.md", "folded", "every run of characters other than `a-z` and `0-9` into one `-`", true},
	{"epic-slug-backlog", "commands/epic.md", "folded", "If the slug is empty or `backlog`.* stop", true},
	{"epic-file-name-first", "commands/epic.md", "folded", "If `docs/epics/<argument>.md` exists, that file is the epic and its name is the slug", true},
	{"epic-resume-clears", "commands/epic.md", "folded", "remove any old `D/ready` and `D/agreed`, on a resume too", true},
	{"epic-writes-agreed", "commands/epic.md", "folded", "set `status: active`; nothing plans a draft epic\\. The same edit writes `agreed: <YYYY-MM-DD>`", true},
	{"epic-resume-deletes-agreed", "commands/epic.md", "folded", "delete any `agreed:` line from the epic.s front matter", true},
	{"epic-format-agreed-templates/docs/epics/README.md", "templates/docs/epics/README.md", "raw", "^agreed: <YYYY-MM-DD>", true},
	{"epic-format-active-templates/docs/epics/README.md", "templates/docs/epics/README.md", "folded", "epic that is not `active` yet \\(new, draft, `later`, `split`, `review` or `done`\\) goes `active` only with `agreed:`[^.]*`parent:`[^.]*`epics`[^.]*`lead_epics = on`", true},
	{"epic-format-agreed-board/epics/README.md", "board/epics/README.md", "raw", "^agreed: <YYYY-MM-DD>", true},
	{"epic-format-active-board/epics/README.md", "board/epics/README.md", "folded", "epic that is not `active` yet \\(new, draft, `later`, `split`, `review` or `done`\\) goes `active` only with `agreed:`[^.]*`parent:`[^.]*`epics`[^.]*`lead_epics = on`", true},
	{"user-agrees-commands/swarm.md", "commands/swarm.md", "folded", "nly the user agrees [^.]*through /epic, which writes `agreed:` as it sets `status: active`", true},
	{"never-activate-commands/swarm.md", "commands/swarm.md", "folded", "sets a new or draft epic `active` itself only when no agreement is needed: it has a `parent:`[^.]*`epics`[^.]*`lead_epics", true},
	{"stale-agreed-commands/swarm.md", "commands/swarm.md", "folded", "An `agreed:` already on a draft is stale[^.]*does not count", true},
	{"user-agrees-skills/swarm-dev/SKILL.md", "skills/swarm-dev/SKILL.md", "folded", "nly the user agrees [^.]*through /epic, which writes `agreed:` as it sets `status: active`", true},
	{"never-activate-skills/swarm-dev/SKILL.md", "skills/swarm-dev/SKILL.md", "folded", "sets a new or draft epic `active` itself only when no agreement is needed: it has a `parent:`[^.]*`epics`[^.]*`lead_epics", true},
	{"stale-agreed-skills/swarm-dev/SKILL.md", "skills/swarm-dev/SKILL.md", "folded", "An `agreed:` already on a draft is stale[^.]*does not count", true},
	{"epic-resume-stale-review", "commands/epic.md", "folded", "on a resume, move it to `D/review-stale.md`", true},
	{"epic-agreed-watched-from-step-3", "commands/epic.md", "folded", "watch for `D/agreed` from step 3 on, whatever has or has not happened in this step", true},
	{"epic-close-by-name", "commands/epic.md", "folded", "`swarm.sh close epic-<slug>`, then `swarm.sh close epic-review-<slug>`", true},
	{"epic-no-tab-close", "commands/epic.md", "unquoted less never-close", "swarm\\.sh close epic`", false},
	// /plan-hld, and what /swarm-dev:swarm and /hld say of it
	{"description", "commands/plan-hld.md", "folded", `^--- description: Use when asked to plan an agreed HLD into epics\.`, true},
	{"agreed-only", "commands/plan-hld.md", "folded", "Read origin.s HLD, `git show origin/<base>:<board>/hld/\\$1\\.md`, .* never `<wt>`.s copy, which on a resume carries the earlier run.s `planned:`\\. Stop, saying why, when it is not `status: agreed`", true},
	{"planned-refused", "commands/plan-hld.md", "folded", "when its `planned:` has a value \\(it was planned already; an empty one, `\"\"` or a bare `# comment` is none", true},
	{"empty-arg", "commands/plan-hld.md", "folded", "If `\\$1` is empty, list the agreed HLDs .* and ask which", true},
	{"fetch-first", "commands/plan-hld.md", "folded", "Run `git fetch origin` first: the checks below read origin.s board, and `board-pr start` makes `<wt>` from it", true},
	{"reads-origin", "commands/plan-hld.md", "folded", "Without `<wt>`, run `swarm\\.sh board-pr start plan-\\$1`, which makes `<wt>` from origin.s base", true},
	{"refuses-carried", "commands/plan-hld.md", "folded", "or when an epic on origin already names it: .* An epic names it when its front matter.s `hld:` is `\\$1` itself, read as `next` reads it \\(the lines between the file.s first two `---`; .* a body line is not read, and `parent:` is not followed\\)", true},
	{"carried-origin", "commands/plan-hld.md", "folded", `git ls-tree -r --name-only origin/<base> -- .<board>/epics/. \| while read -r f; do git show "origin/<base>:\$f" \| awk`, true},
	{"carried-front-matter", "commands/plan-hld.md", "folded", regexp.QuoteMeta("awk '/^---$/ && ++n == 2 { exit } n == 1' | grep -qE \"^hld: *\\[?[\\\"']?<name>[\\\"']?\\]?[[:space:]]*(#.*)?\\$\" && echo \"$f\" done where `<name>` is `$1` with each `.` written `\\.`"), true},
	{"resume-hld-changed", "commands/plan-hld.md", "folded", "On a resume, stop too when origin.s HLD changed since `<wt>` was started, which `git -C <wt> diff --quiet \"\\$\\(git -C <wt> merge-base HEAD origin/<base>\\)\" origin/<base> -- <board>/hld/\\$1\\.md` reports by failing: that run.s agents and its `grants` read the old HLD", true},
	{"resumed-wt-kept", "commands/plan-hld.md", "folded", "On a stop, remove a `<wt>` you just started with `swarm\\.sh board-pr done plan-\\$1`; a resumed one holds the earlier run.s work, so leave it and say so", true},
	{"three-surveys", "commands/plan-hld.md", "folded", "role `survey`, three in parallel", true},
	{"one-hld-lead", "commands/plan-hld.md", "folded", "one `hld-lead`, role `hld-lead`", true},
	{"skeptic-cap", "commands/plan-hld.md", "folded", "role `skeptic` \\(capped at five", true},
	{"codex", "commands/plan-hld.md", "folded", "one `codex`, role `codex`", true},
	{"close-once-read", "commands/plan-hld.md", "folded", "Once you have read an agent.s `<project>/\\.swarm/\\$1/<name>\\.json`, run `swarm\\.sh close <name>-\\$1` for it", true},
	{"close-never-partial", "commands/plan-hld.md", "folded", "Never close an agent while only its `\\.partial` exists: that run is unfinished, and the agent may be started again from it", true},
	{"close-working-named", "commands/plan-hld.md", "folded", "A pane still working is left open, and your report names it", true},
	{"close-error-exception", "commands/plan-hld.md", "folded", "The one exception is an agent stuck on an error, which you restart as /swarm-dev:swarm says: `swarm\\.sh close <name>-\\$1`, then start it again", true},
	{"method-close-once-read", "docs/reference*.md", "decomposing", "Each agent.s pane closes \\(`swarm\\.sh close <name>-<hld>`\\) once its JSON has been read, never while only its `\\.partial` exists, except to restart one stuck on an error\\. A pane still working is left open, and the report names it", true},
	{"critic", "commands/plan-hld.md", "folded", "one `critic`, role `critic`", true},
	{"agent-tab", "commands/plan-hld.md", "folded", `swarm\.sh agent plan-\$1 <name>-\$1 "<project>" <role>`, true},
	{"agents-in-project", "commands/plan-hld.md", "folded", "start each agent in `<project>`, as `/plan-epic` does, so its one write lands inside its working directory", true},
	{"output-dir", "commands/plan-hld.md", "folded", "`<project>/\\.swarm/\\$1/<name>\\.json`", true},
	{"grants-before-ask", "commands/plan-hld.md", "folded", "Before the ask, run `SWARM_PROJECT=<wt> swarm\\.sh grants \\$1`, which reads `<wt>`.s HLD.*ask before `board-pr open`", true},
	{"active-under-epics", "commands/plan-hld.md", "folded", "lists `epics`, the HLD lets you write the epics `status: active`", true},
	{"draft-otherwise", "commands/plan-hld.md", "folded", "Without it, write each epic `status: draft`", true},
	{"own-epics", "commands/plan-hld.md", "folded", "An epic file there that already carries `hld: \\$1` is this plan.s own, from the run you resume: overwrite it", true},
	{"slug-clash", "commands/plan-hld.md", "folded", "Any other file of that slug in `docs/epics/` or `docs/stories/` would overwrite an unrelated epic or story, and a PR that changes an epic the board already has is no plan: rename that epic first", true},
	{"hld-on-epic", "commands/plan-hld.md", "folded", "[Ff]ront matter `status:` as above, `hld: \\$1`", true},
	{"planned", "commands/plan-hld.md", "folded", "set the HLD.s front matter to one `planned: YYYY-MM-DD` line, today.s date and nothing after it", true},
	{"epics-link", "commands/plan-hld.md", "folded", "the lines under its last `## Epics` to one `- \\[<slug>\\]\\(\\.\\./epics/<slug>\\.md\\)` per epic, the same slug in the text and the path and nothing else on the line, replacing what a run you resume wrote rather than adding to it", true},
	{"hld-top-unchanged", "commands/plan-hld.md", "folded", "Change no line of the HLD above `## Epics`, write nothing after the links, and change nothing else on the board: the PR adds its epics, each carrying `hld: \\$1`, and touches no other file", true},
	{"board-pr-start", "commands/plan-hld.md", "folded", `swarm\.sh board-pr start plan-\$1`, true},
	{"board-pr-open", "commands/plan-hld.md", "folded", `swarm\.sh board-pr open plan-\$1`, true},
	{"codex-review", "commands/plan-hld.md", "folded", "one `swarm\\.sh codex-review` pass", true},
	{"log-finding", "commands/plan-hld.md", "folded", `swarm\.sh log-finding --reviewer skeptic\|codex\|critic`, true},
	{"board-pr-done", "commands/plan-hld.md", "folded", `swarm\.sh board-pr done plan-\$1`, true},
	{"done-on-close", "commands/plan-hld.md", "folded", "Once it has merged, or been closed unmerged, run `swarm\\.sh board-pr done plan-\\$1`", true},
	{"close", "commands/plan-hld.md", "folded", `swarm\.sh close plan-\$1`, true},
	{"whole-plan-in-wt", "commands/plan-hld.md", "folded", "The whole plan runs on origin.s copy of the board in the plan worktree", true},
	{"write-early", "commands/plan-hld.md", "folded", "Every brief begins: \\*You are decomposing[^*]*Write your findings early to `<output>\\.partial` and update it as you go, so a timed-out turn loses one item, not all, then rename it to the output file as your last step: only the output file means you finished", true},
	{"cd-form", "commands/plan-hld.md", "folded", "Every brief begins: \\*You are decomposing[^*]*Write `cd <dir> \\|\\| exit 1 && <command>`, never `cd <dir>; <command>`\\.", true},
	{"resume-partial", "commands/plan-hld.md", "folded", "A `\\.partial` file is an unfinished run, not a result: start the agent, which carries on from it\\.", true},
	{"stale-partial", "commands/plan-hld.md", "folded", "Delete a `\\.partial` that is not newer than that same reference first: it belongs to a previous plan", true},
	{"start-from-partial", "commands/plan-hld.md", "folded", "If `<output>\\.partial` exists, a run was cut off: start from it and carry on, do not redo it\\. Write your findings early", true},
	{"partial-is-writable", "commands/plan-hld.md", "folded", "write nothing (except|but) your output file and its `\\.partial`, never commit", true},
	{"only-files-hld", "commands/plan-hld.md", "folded", "with its `\\.json\\.partial` the only files it may write", true},
	{"brief-reads-wt", "commands/plan-hld.md", "folded", "You are decomposing the agreed HLD `<wt>/docs/hld/\\$1\\.md`; read it first\\. `<wt>` is origin.s copy of the project: read the code, epics and stories there, not in `<project>`, where you run", true},
	{"resume-mtime", "commands/plan-hld.md", "folded", "newer than `\\.swarm/\\$1/base-rev` \\(the reference; on a board outside the repo, `docs/hld/\\$1\\.md`, with no `base-rev`\\)", true},
	{"resume-closed-attempt", "commands/plan-hld.md", "folded", "A PR created after `\\.swarm/\\$1/base-rev` was written belongs to the attempt that wrote it, which is over: delete `\\.swarm/\\$1/`", true},
	{"resume-gh-failure-stops", "commands/plan-hld.md", "folded", "If it fails, stop and report it: an error prints no date, and reads as no PR", true},
	{"resume-base-rev-is-wt-tree", "commands/plan-hld.md", "folded", "`\\.swarm/\\$1/base-rev` holds `git -C <wt> merge-base HEAD origin/<base>`, the commit `<wt>` was made from", true},
	{"resume-checks-repo-board-only", "commands/plan-hld.md", "folded", "The two checks below apply only to a board in the project.s repo; a board outside it has no board PR and no `base-rev`, so skip them there\\.", true},
	{"resume-tree-mismatch", "commands/plan-hld.md", "folded", "When the file is missing or holds another commit, delete `\\.swarm/\\$1/`.s outputs and `\\.partial` files and write the file again", true},
	{"stop-when-open", "commands/plan-hld.md", "folded", "If the board PR `plan-\\$1` is already open \\(`gh pr list --head board/plan-\\$1 --state open --json url --jq .\\.\\[\\]\\.url.` prints a URL\\), report its URL and stop", true},
	{"resume-no-committer-time", "commands/plan-hld.md", "folded", "%ct", false},
	{"resume-worktree", "commands/plan-hld.md", "folded", "If `<wt>` exists, run `swarm\\.sh board-pr done plan-\\$1` first\\. .* `<wt> has uncommitted changes`, and `no PR on board/plan-\\$1 has its tip \\.\\.\\., and it has commits past origin/<base>`\\. On either, resume in `<wt>`, and still run the checks below: origin can have moved since that run", true},
	{"other-refusal-stops", "commands/plan-hld.md", "folded", `On any other refusal \(a gh error, a tip that differs from origin.s, a locked worktree, the branch checked out elsewhere\), stop and report it`, true},
	{"swarm-plan-hld-step", "commands/swarm.md", "folded", "- `plan-hld <hld>`: follow `/plan-hld <hld>`", true},
	{"swarm-hld-step", "commands/swarm.md", "folded", "- `hld <hld>`: .{0,120}`swarm\\.sh finish <hld>`", true},
	{"swarm-finish-agent-merge", "commands/swarm.md", "folded", "Under `merge = agent`, merge the PR it opens with `swarm\\.sh merge --board <url>`, as any board PR; under `merge = human`, hand it to the user: the finish PR is then the user.s, grant or not", true},
	{"swarm-plan-done", "commands/swarm.md", "folded", "Once that PR has merged or been closed, run `swarm\\.sh board-pr done plan-<hld>` and `swarm\\.sh close plan-<hld>`", true},
	{"hld-plans-next", "commands/hld.md", "folded", "`/swarm-dev:swarm` plans it into epics next: once its board PR has merged, or at once on a board outside the project.s repo", true},
	{"swarm-gate-rerun", "commands/swarm.md", "folded", "run `/plan-hld <hld>` again: it clears the worktree of a plan PR that merged or closed, and resumes in one that stopped before `board-pr open`", true},
	{"swarm-finish-gate", "commands/swarm.md", "folded", "When the gate lists `finish PR awaiting merge: <hld>`, read the PR .* once it has merged or closed, run `swarm\\.sh board-pr done finish-<hld>`", true},
	{"swarm-finish-done", "commands/swarm.md", "folded", `swarm\.sh board-pr done finish-<hld>`, true},
	{"skeleton-no-planned", "templates/docs/hld/README.md", "skeleton", "^planned:", false},
	{"skeleton-found", "templates/docs/hld/README.md", "skeleton", `^status: draft \| agreed \| superseded$`, true},
}

// planningCut takes a section out of another: re's first group, or nothing when re does not match.
type planningCut struct {
	from string
	re   *regexp.Regexp
	fold bool // fold what it took, so a phrase wrapped over two lines still matches
}

// planningCuts are the sections a pin can name besides the whole file.
var planningCuts = map[string]planningCut{
	// commands/plan-epic.md's steps, each from its heading to the next.
	"step 0":       {"raw", regexp.MustCompile(`(?ms)^(\*\*0\. .*?)^\*\*1\. `), true},
	"step 2":       {"raw", regexp.MustCompile(`(?ms)^(\*\*2\. .*?)^\*\*3\. `), true},
	"step 3":       {"raw", regexp.MustCompile(`(?ms)^(\*\*3\. .*?)^\*\*(?:4\. |Then report)`), true},
	"after step 0": {"raw", regexp.MustCompile(`(?ms)^(\*\*1\. .*)`), true},
	// The large epic's path, and what it says before it starts the split critic.
	"large":               {"step 0", regexp.MustCompile(`(A large epic.*)A medium epic`), false},
	"large before critic": {"large", regexp.MustCompile("^(.*?)start one `split-critic` agent"), false},
	"critic":              {"step 3", regexp.MustCompile("(one `critic`.*)"), false},
	"risk":                {"folded", regexp.MustCompile("(risk: high` only[^;]*;)"), false},
	"approval":            {"folded", regexp.MustCompile("(On approval write one.*open the board PR `scope-\\$1` with)"), false},
	// docs/reference*.md's sections, each to the next heading or the end of the file that holds it.
	"scoping":     {"raw", regexp.MustCompile(`(?ms)^## Scoping an epic[^\n]*\n(.*?)(?:^##? |\z)`), true},
	"decomposing": {"raw", regexp.MustCompile(`(?ms)^## Decomposing an HLD[^\n]*\n(.*?)(?:^##? |\z)`), true},
	// The template's first fenced block: the skeleton /hld step 1 copies into every new HLD.
	"skeleton": {"raw", regexp.MustCompile("(?ms)^```[^\n]*\n(.*?)^```"), false},
}

var (
	planningQuoteMark  = regexp.MustCompile(`(?m)^ *> *`)
	planningNeverClose = regexp.MustCompile("never `swarm\\.sh close (?:hld|epic)`")
)

// planningFold is text with each run of whitespace, line breaks included, made one space.
func planningFold(text string) string { return strings.Join(strings.Fields(text), " ") }

// planningRead is the files the glob names, from the repo root, as one text.
func planningRead(t *testing.T, glob string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(planningRoot, glob))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no file is named %s (%v)", glob, err)
	}
	var text strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text.Write(data)
	}
	return text.String()
}

// planningSection is one section of a file, or "" when the file no longer has it.
func planningSection(t *testing.T, file, section string) string {
	t.Helper()
	switch section {
	case "raw":
		return planningRead(t, file)
	case "folded":
		return planningFold(planningRead(t, file))
	case "unquoted": // a brief's "> " marks dropped, so a phrase wrapped inside it matches too
		return planningFold(planningQuoteMark.ReplaceAllString(planningRead(t, file), ""))
	case "unquoted less never-close": // the sentence that forbids closing by tab name quotes that close
		return planningNeverClose.ReplaceAllString(planningSection(t, file, "unquoted"), "")
	}
	cut, ok := planningCuts[section]
	if !ok {
		t.Fatalf("no section is named %q", section)
	}
	m := cut.re.FindStringSubmatch(planningSection(t, file, cut.from))
	if m == nil {
		return ""
	}
	if cut.fold {
		return planningFold(m[1])
	}
	return m[1]
}

// TestPlanningPrompts holds each rule the planning commands (/hld, /epic, /plan-hld, /plan-epic), the
// swarm command and their docs must state. If someone drops or rewords one, its row goes red. A row whose
// section is empty or gone fails whatever it wants, so no rule passes for want of a text to look in.
func TestPlanningPrompts(t *testing.T) {
	for _, pin := range planningPins {
		t.Run(pin.file+"/"+pin.section+"/"+pin.name, func(t *testing.T) {
			text := planningSection(t, pin.file, pin.section)
			if strings.TrimSpace(text) == "" {
				t.Fatalf("%s: the section %q is empty or gone", pin.file, pin.section)
			}
			if regexp.MustCompile("(?m)"+pin.pattern).MatchString(text) == pin.want {
				return
			}
			if pin.want {
				t.Errorf("%s: the section %q does not say %s", pin.file, pin.section, pin.pattern)
			} else {
				t.Errorf("%s: the section %q says %s, which it must not", pin.file, pin.section, pin.pattern)
			}
		})
	}
}

// TestPlanningStepFiveOrder holds the order of step 5's parts in hld.md and epic.md: board-pr start, the
// commit, codex-review in the worktree, board-pr open. If someone drops the commit, or runs the review
// after open or outside the worktree, it goes red.
func TestPlanningStepFiveOrder(t *testing.T) {
	parts := []string{
		"5. Once `D/agreed` exists",
		"board-pr start agree-<name>`",
		"commit it there (`git add -A`, then `git commit` with the trailers the brief names and `swarm.sh config commit_trailers` prints, and `-S` when `sign_commits` is `true`",
		"`swarm.sh codex-review` pass in the worktree",
		"`swarm.sh board-pr open agree-<name>",
	}
	for name, file := range map[string]string{
		"hld-step5-start-commit-review-open":  "commands/hld.md",
		"epic-step5-start-commit-review-open": "commands/epic.md",
	} {
		t.Run(name, func(t *testing.T) {
			rest := planningSection(t, file, "unquoted")
			for i, part := range parts {
				at := strings.Index(rest, part)
				if at < 0 {
					t.Fatalf("%s step 5 does not say %q after %q", file, part, parts[max(i-1, 0)])
				}
				rest = rest[at+len(part):]
			}
		})
	}
}

// planningRun is what a program prints on stdout, run in dir with none of the user's git config and no GIT_
// variable of the shell's, so no fixture commit is signed or lands in another repo.
func planningRun(t *testing.T, dir, program string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), planningRunTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	env := slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GIT_") })
	cmd.Env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
	return string(out), err
}

// TestCarriedEpicLoop runs the loop /plan-hld gives for finding the epics that name an HLD, as the file
// holds it with its placeholders filled, over a clone whose origin/main has four epics. It prints the two
// whose front matter hld: is the HLD (bare, and quoted with a comment), and neither the one that names it
// in its body nor the one with no front matter.
func TestCarriedEpicLoop(t *testing.T) {
	loop := regexp.MustCompile(`(?ms)^      git ls-tree.*?^      done$`).FindString(planningRead(t, "commands/plan-hld.md"))
	if loop == "" {
		t.Fatal("commands/plan-hld.md has no block from git ls-tree to done")
	}
	loop = strings.NewReplacer("<base>", "main", "<board>", "docs", "<name>", "h").Replace(loop)

	root := t.TempDir()
	origin, clone := filepath.Join(root, "origin"), filepath.Join(root, "clone")
	epics := filepath.Join(origin, "docs", "epics")
	if err := os.MkdirAll(epics, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a.md": "---\nstatus: active\nhld: h\n---\n\n# a\n",
		"b.md": "---\nstatus: active\nhld: other\n---\n\n# b\nhld: h\n",
		"c.md": "hld: h\n\n# c\n",
		"d.md": "---\nstatus: active\nhld: \"h\" # note\n---\n\n# d\n",
	} {
		if err := os.WriteFile(filepath.Join(epics, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "epics"},
		{"clone", "-q", origin, clone},
	} {
		if _, err := planningRun(t, origin, "git", args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}

	// The loop's exit status is its last epic's grep, so only what it prints counts.
	got, err := planningRun(t, clone, "sh", "-c", loop)
	if want := "docs/epics/a.md\ndocs/epics/d.md\n"; got != want {
		t.Errorf("the loop printed %q (%v), want %q", got, err, want)
	}
}
