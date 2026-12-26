package brief

import (
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// This file is the builder brief's rules, once bin/lib/build.sh's guard_rule, sign_rule, merge_rule,
// wait_pr_rule, base_merge_rule, codex_review_cmd, codex_rule, mutation_rule, load_rule,
// review_tests_rule, stop_run_rule and reply_sentence, each printing what the bash printed, byte for
// byte. testdata/rules/record.sh recorded the bash's output that rules_test.go compares them with.
// StoryBrief (story.go) prints them, and shared.go's rows of _rule's table the ones other briefs share.

// Rules is what the builder brief's rules read, each as bash holds it: Home is SWARM_HOME, Project
// PROJECT_DIR and Board BOARD; the rest are the CFG_ settings of the same names. Store reads the
// worktree (review_tests_rule, stop_run_rule) and the story (codex_rule's security pass).
type Rules struct {
	Store        iface.Store
	Home         string
	Project      string
	Board        string
	Merge        string
	Codex        string
	BuilderCodex string
	CodexMinutes string
	StallMinutes string
	SignCommits  string
}

// rulesOff is the setting value that turns codex, or builders' codex, off.
const rulesOff = "off"

// rulesSelectTests is the runner a worktree has when it is swarm-dev's own.
const rulesSelectTests = "scripts/select-tests.sh"

// CleanRound is build.sh's CLEAN_ROUND: when a codex round counts as clean, in the builder's codex
// loop (CodexRule) and the review agent's PR body check (CodexLoopGate), the same words in each.
const CleanRound = "A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on this story with the reason the PR body names, or low value (a P3, or a case the builder shows cannot happen). A new P1 or P2 finding is never cleared this way, even when the body declines it."

// rulesSwarm is swarm.sh under the plugin's home, as the briefs name it.
func (r Rules) rulesSwarm() string { return r.Home + "/bin/swarm.sh" }

// MergeRule is merge_rule: never merge, with who does under r.Merge, then GuardRule with the wait-pr
// form, and a newline.
func (r Rules) MergeRule() string {
	guard := GuardRule("`" + r.rulesSwarm() + " wait-pr --head <sha> <PR URL>`")
	if r.Merge == "human" {
		return "Never merge, by any route (a human merges). " + guard + "\n"
	}
	return "Never merge, by any route (the story's review agent or the lead merges, with swarm.sh merge). " + guard + "\n"
}

// GuardRule is guard_rule <waits>: the command forms hooks/merge-guard.sh passes, with waits, the
// brief's own wait commands, and the delete auto mode ran with no permission prompt. No newline.
func GuardRule(waits string) string {
	return strings.Join([]string{
		"The plugin's guard hook checks each Bash call, and these forms pass it.",
		"Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`.",
		"Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc, `--body \"$(cat <<'EOF' ... EOF)\"`.",
		"A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee, since that file could be run.",
		"The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing: no &&, ;, | or & around it.",
		"Wait with " + waits + ", in the background, never a loop of your own.",
		"Never run pkill or killall, which can hit another session's process; kill by PID, the one you started ($!).",
		"Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt, where `rm -rf \"$SP/$m\"`, a path built from variables, stopped one on a prompt.",
	}, " ")
}

// WaitPRRule is wait_pr_rule <then> <report> <head>: how every agent waits on a PR's CI, on head,
// then what it does on red, a conflict or a head the PR never got, and on wait-pr's other exit 2s,
// the last of which is report. It ends with a newline.
func (r Rules) WaitPRRule(then, report, head string) string {
	return "Wait on a PR's CI only with `" + r.rulesSwarm() + " wait-pr --head " + head + " <PR URL>` (in the background), never a loop of your own: " + then +
		" Its other exit 2s print why: on a timeout or no check runs, read the checks once (`gh pr checks <PR URL>`), fix a workflow that never started, else run wait-pr again; on a gh error, run it again." +
		" If it ends the same way twice, stop and " + report + ".\n"
}

// SignRule is sign_rule: with sign_commits = true, the rule with a newline; else nothing.
func (r Rules) SignRule() string {
	if r.SignCommits != "true" {
		return ""
	}
	return "Sign every commit and merge with -S. If signing fails, stop and report that you are blocked; never commit unsigned.\n"
}

// BaseMergeRule is base_merge_rule <base>: merge origin/<base> in only on a conflict or a swarm.sh line.
func BaseMergeRule(base string) string {
	return "Merge origin/" + base + " into your branch only when the PR is CONFLICTING or a swarm.sh line tells you to (a Stacked line, a merge refusal, a nudge); never because the base moved: `swarm.sh merge` brings the base in at merge time, and each merge-in reruns CI."
}

// CodexReviewCmd is codex_review_cmd <base> [slug]: the codex-review command, with SWARM_STORY when
// slug is not empty, and the project and swarm.sh quoted as printf %q quotes them (agentenv.Quote).
func (r Rules) CodexReviewCmd(base, slug string) string {
	cmd := "SWARM_PROJECT=" + agentenv.Quote(r.Project) + " " + agentenv.Quote(r.rulesSwarm()) + " codex-review " + base
	if slug == "" {
		return cmd
	}
	return "SWARM_STORY=" + agentenv.Quote(slug) + " " + cmd
}

// rulesCodexOff is builder_codex_off: the setting that keeps builders from running codex, as the
// briefs name it, and whom it keeps codex from; both empty when builders run codex. An empty
// BuilderCodex is on, as bash's ${CFG_builder_codex:-on}.
func (r Rules) rulesCodexOff() (off, offFor string) {
	switch {
	case r.Codex == rulesOff:
		return "codex = off", "this project"
	case r.BuilderCodex == rulesOff:
		return "builder_codex = off", "this project's builders"
	}
	return "", ""
}

// CodexRule is codex_rule <base> <slug>: the builder's codex loop, or with codex off for builders the
// sentence that says to run none. A story <Board>/stories/<slug>.md that SecurityStory picks gets the
// security pass's sentence too. A story that is there but cannot be read gets no such sentence, and
// its error comes back beside the rest, as bash printed the rest after _security-story's error line.
func (r Rules) CodexRule(base, slug string) (string, error) {
	if off, offFor := r.rulesCodexOff(); off != "" {
		return "codex is off for " + offFor + " (`" + off + "`): run no codex review of your own. The repo's review bot reviews the PR, and its review agent triages what the bot says. Write `codex: off (review bot)` in the PR body, where the record of a codex loop would go.", nil
	}
	text := "Run `" + r.CodexReviewCmd(base, slug) + "` before\ncommitting; fix real findings, decline nits with a reason, converge on one clean pass, and record the\nloop in the PR body. " +
		CleanRound + " Stop the loop at a clean round, and name each finding it cleared and why in the PR body's codex section. Fix a new P1 or P2, or decline it with a reason, and run codex-review again. " +
		"Run codex-review in the background (Bash run_in_background) and wait for it to finish: it can run for " + r.CodexMinutes + " minutes (twice that when codex times out and a fallback reviews in its place), longer than a foreground Bash call may last. " +
		`Wait for codex-review to exit, and act on what it prints last: a usage or rate limit it prints early may be followed by a fallback's review. If it ends on codex's usage or rate limit or on "codex skipped: ...", do not run it again: a builder carries on without it, and the PR (or a reply, where there is none) says "codex skipped: usage limit", "codex skipped: rate limit" or "codex skipped: timed out", or "codex skipped: unreachable" when codex could not reach its provider. That skip line stands in for the clean round: commit, then push and open the PR.` +
		` When it ends on "codex did not review: <why>" (codex asked for approval or input, or failed), codex reviewed nothing: do not run it again, and the PR says "codex skipped: <why>". That line stands in for the clean round too: commit, then push and open the PR.` +
		` When codex-review prints "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", "codex unreachable" or "codex timeout"), a fallback agent reviewed in codex's place: its findings are codex's to act on, logged with --reviewer fallback, and the PR says "reviewed by fallback <model>: codex usage limit" (or "codex rate limit", as printed) in place of codex skipped. A fallback's review is codex's: once one of its rounds is clean, commit, then push and open the PR.`
	picked, err := r.rulesSecurity(r.Board + "/stories/" + slug + ".md")
	if picked {
		text += " This story gets the security pass: codex's review brief carries a security checklist, and each finding it raises starts its title with its kind. Log that finding under that kind (" + SecurityKinds + ")."
	}
	return text, err
}

// SecurityKinds is the security pass's finding kinds, one per item of its checklist (build.sh's
// SECURITY_CHECKLIST), as bash's SECURITY_KINDS held them.
const SecurityKinds = "security-secrets, security-auth, security-injection, security-privilege and security-fails-open"

// rulesSecurity is codex_rule's security_story check: whether story is a regular file that
// SecurityStory picks, over its risk: and touches: as fm reads them and its text. A story that is not
// there is not picked; one that is there but cannot be read is not picked and gives the read's error.
func (r Rules) rulesSecurity(story string) (bool, error) {
	if !rulesIsFile(r.Store, story) {
		return false, nil
	}
	text, err := r.Store.ReadFile(story)
	if err != nil {
		return false, err
	}
	fm := frontmatter.Reader{Store: r.Store, Board: r.Board, ProjectDir: r.Project}
	risk, _, err := fm.FM(story, "risk")
	if err != nil {
		return false, err
	}
	touches, _, err := fm.FM(story, "touches")
	if err != nil {
		return false, err
	}
	return SecurityStory(risk, touches, text), nil
}

// rulesIsFile is bash's [[ -f <path> ]]: path, its links followed, is a regular file.
func rulesIsFile(store iface.Store, path string) bool {
	info, err := store.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// MutationRule is mutation_rule: prove each new or changed test can fail, in place before the PR
// opens and on a copy without .git after, paste each FAIL line, and run fail-lines before the PR opens.
func (r Rules) MutationRule() string {
	return "For a code change, prove each new or changed test can fail. Before the PR opens, do it in place: back up the file you fixed with cp, break the fix, see the test fail, then restore it with cp (never git checkout, which drops uncommitted work). After the PR opens, prove it on a copy of the worktree without .git, never in place. Make the copy in a new directory outside the worktree (`rsync -a --exclude .git <worktree>/ <copy>/`), as a copy inside it leaves the worktree dirty too; break the fix in the copy, run the test there and delete the copy, so the worktree stays clean for its review. Either way, paste each test's FAIL line (the line the run printed, with FAIL and the test's name) into the PR body. Before `gh pr create`, and before each push that adds a test, write the PR body to a file, run `" + r.rulesSwarm() + " fail-lines <body-file>` in the worktree and fix every line it prints: each names a new test whose FAIL line the body lacks. Push what is ready, and put further points in the PR body rather than in more pushes."
}

// LoadRule is load_rule <slug>: a builder's cap on load it starts on purpose, 4 CPUs, gone when the
// check ends, with slug's marker, labels and pgrep pattern, its first character bracketed.
func LoadRule(slug string) string {
	first, rest := "", slug
	if slug != "" {
		first, rest = slug[:1], slug[1:]
	}
	bracketed := "[" + first + "]" + rest
	return "If you load the machine on purpose (stress loops, parallel test repeats, containers), use at most 4 CPUs in all, across everything you run at once (`docker run --cpus 4`, or that many loops). Cap your test runner's parallelism at 4 (its jobs or workers setting) too; it counts toward the same 4. Start each load process itself, with no wrapper that forks, record each `$!`, and give it a marker in its command line (an argument `" + slug + "-load`), or wrap each in `timeout <seconds>`. Never start load with run_in_background, which outlives the step so its trap never fires, unless it is wrapped in `timeout <seconds>` no longer than the check and you kill it when the check ends. Remove leftovers from an earlier step first (`docker rm -f $(docker ps -aq --filter label=swarm=" + slug + ")`). Name and label every container (`--name " + slug + "-load-<n> --label swarm=" + slug + "`), and remove them by that label in the trap, or use `--rm` and still remove them by name: killing the `docker run` client leaves the container running. Stop and remove what you started as soon as the check ends, with a trap that kills each recorded PID on EXIT, INT and TERM, and never leave it running between steps. Before you end any turn, check that none of it is still running, orphaned children too, which a load script that forks and exits leaves behind (`ps -p <pids>`, `pgrep -f '" + bracketed + "-load'`, killing what it finds by PID, `docker ps --filter label=swarm=" + slug + "`). Say in the PR how you loaded the machine. Never poll with a `pgrep -f` pattern that matches the poll's own command line or another poll's: such a loop finds itself or its twin and never ends. Poll the PIDs you recorded with `ps -p <pids>` (a later step's shell cannot `wait` on them), and find load by its `" + slug + "-load` marker with the bracketed pattern above, keeping the bare marker out of the poll's own command."
}

// ReviewTestsRule is review_tests_rule <dir>: when a builder tests, commits and pushes, in one order.
// With codex on it pushes straight after a clean round, its proofs done before the round and its tests
// started after the push, so no local run holds the PR's CI and review. With codex off for builders the
// change's own test files passing, or stall_minutes, stand in for a clean round, so the tests start first.
// It names scripts/select-tests.sh only when dir, the tree the builder works in, has it.
func (r Rules) ReviewTestsRule(dir string) string {
	tests := "the project's own tests for the change"
	if rulesIsFile(r.Store, filepath.Join(dir, rulesSelectTests)) {
		tests = "the tests mapped to the change (`scripts/select-tests.sh --run`)"
	}
	files := "the test files for what you changed (those you edited, and those that test the code you changed) have passed, or the run has gone on for `stall_minutes` (" + r.StallMinutes + " minutes)"
	order := "Do the mutation proofs, and any check this brief asks for before the PR opens, before you start a codex round, and let CI run the full suite. Then go in this order: run the codex loop above on the uncommitted change until a round is clean (or a skip line stands in for it, as above), commit, then push and open the PR at once: run no test, build or check between that round and the push. After the push, start " + tests + " in the background (Bash run_in_background)."
	said := "that the run starts after the push"
	if off, _ := r.rulesCodexOff(); off != "" {
		order = "Start " + tests + " in the background, and let CI run the full suite. With `" + off + "` no codex round comes, so the change's own tests stand in for it. Go in this order: wait until " + files + ", commit, then push and open the PR without waiting for the rest of the run."
		said = "which files had passed and that the run was still going"
	}
	return order + " Leave that run going: it is the one run the stop before a push below does not cover. Say in the PR body " + said + ". If a file fails later, fix it, commit and push. After review fixes, start " + tests + " again in the background, and commit and push once " + files + ", leaving the rest of the run going."
}

// StopRunRule is stop_run_rule <worktree>: stop every other test run before a push. With
// scripts/select-tests.sh in the worktree it names that kill; elsewhere only the PID and the task.
func (r Rules) StopRunRule(worktree string) string {
	if rulesIsFile(r.Store, filepath.Join(worktree, rulesSelectTests)) {
		return "Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: stop its background task, or kill the select-tests.sh or make you started by its PID (`kill <pid>`, never `-9`): make passes the TERM to scripts/test.sh, which then stops every job and test of the run (the guard refuses pkill and killall)."
	}
	return "Before you push, stop every other test run of yours still going, all but the one the test rule above leaves going: kill it by the PID you started (`kill <pid>`), or stop its background task (the guard refuses pkill and killall)."
}

// ReplySentence is reply_sentence: what a builder replies, and when, the brief's rule on finishing and
// what its goal condition waits for. One sentence, so the two cannot drift.
func ReplySentence() string {
	return "When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."
}
