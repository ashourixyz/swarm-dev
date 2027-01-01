package review

// The review brief's last gates, which internal/brief's Gate prints in process: with codex = off or builder_codex = off, the
// review bot's triage in codex's place (BotGate), and then, whatever the codex setting, the PR's open
// review-bot threads (ThreadsGate).

import (
	"strconv"
	"strings"
)

// BotGate is the brief's review bot triage, with codex = off or builder_codex = off: no codex
// reviewed the story, so the review agent triages the repo's review bot in its place. It waits in the
// background, never in a loop of its own, for a bot's review of Head (BotWait, through Swarm's
// _bot-review), for at most Minutes; with none by then it goes on without one, and its review file
// and reply say `no review bot review on <head>`. A wait whose every read failed is no answer: a
// second such wait, or a comment store whose read fails twice, stops the review with no pass. Then it
// reads both comment stores and the bot reviews' bodies: each bot comment that raises a point about
// the code is a finding from ci, fixed or declined as any finding and logged --reviewer ci.
type BotGate struct {
	URL, Head string
	// Swarm is the brief's swarm.sh, with the project named in front, as each call in the brief has it.
	Swarm string
	// OffFor and Off name the setting that turned codex off: who it is off for, and its line.
	OffFor, Off string
	// Minutes is codex_minutes.
	Minutes int
}

// Text is the gate's brief text.
func (g BotGate) Text() string {
	repo, n, _ := PRRepo(g.URL)
	num := strconv.Itoa(n)
	mins := strconv.Itoa(g.Minutes)
	poll := strconv.Itoa(int(BotPoll.Seconds()))
	return strings.Join([]string{
		"Then triage the review bot, the round's last gate. codex is off for " + g.OffFor + " (`" + g.Off + "`):",
		"the builder ran no codex, and you run none. The repo's review bot reviews the PR in codex's place, and",
		"you triage what it says. First wait for a bot's review of " + g.Head + ", for at most " + mins + " minutes",
		"(`codex_minutes`), with this one command in the background (Bash run_in_background), waiting for it",
		"to exit, never a loop of your own:",
		"`" + g.Swarm + " _bot-review " + g.URL + " " + g.Head + "`",
		"It reads the PR's reviews every " + poll + " seconds until " + mins + " minutes have passed, and ends",
		"sooner once a review by a bot (a GitHub bot account, a login ending `[bot]`, or one `bot_logins`",
		"names) is on " + g.Head + ". It never sleeps past that time: only a read of GitHub still running then can",
		"take it past. It prints `bot review on " + g.Head + ": <the bot>`, or",
		"`no review bot review on " + g.Head + "` when none came in time. On that line, go on without a review, and",
		"pass the line on, as your review's second line and in your reply, so whoever merges sees that no bot",
		"reviewed " + g.Head + ". It prints `could not read the reviews of " + g.Head + "` and exits 1 when every read of GitHub failed, which",
		"is no answer: run it once more, and on a second such line stop with that line as the why, as above.",
		"Then, with a review or without, read what the bots said, from both of GitHub's comment stores:",
		"`gh api --paginate repos/" + repo + "/issues/" + num + "/comments` (the PR's conversation) and",
		"`gh api --paginate repos/" + repo + "/pulls/" + num + "/comments` (the inline comments, each on a file:line),",
		"and the body of each bot review of " + g.Head + " (`gh api --paginate repos/" + repo + "/pulls/" + num + "/reviews`).",
		"When one of these reads fails, run it once more: a second failure leaves the bots' findings unread, so",
		"stop with `stopped: could not read the bots' comments: <gh's last line>`, as above.",
		"Each comment there by a bot that raises a point about the PR's code is a finding from ci: read the",
		"code it names to judge it, then fix or decline it as any finding below, logged with `--reviewer ci`.",
		"One you logged as fixed or declined in an earlier round of this session is done: skip it. One you",
		"sent the builder that is still open is a finding again. One that raises no point about the code (a",
		"summary, a walkthrough, a status or usage notice) is no finding: never nudge, rebut or log it.",
	}, "\n")
}

// ThreadsGate is the brief's last step of the round's last gate, whatever the codex setting: the PR's
// unresolved review threads a bot opened (ThreadsReader), read with Swarm's _review-threads. Each is
// a finding from ci. The round passes only once none is open, and the review agent resolves each
// thread it logs as fixed or declined, with a reply (_review-threads --resolve). A read that fails
// twice stops the review with no pass, but one GitHub's limit refused is waited out first (LimitedStep).
// swarm is the brief's swarm.sh, with the project named in front.
func ThreadsGate(url, swarm string) string {
	read := "`" + swarm + " _review-threads " + url + "`"
	return strings.Join([]string{
		"Then read the PR's review-bot threads, the last step of that gate, whatever the codex setting:",
		"run " + read + ". It reads the PR's unresolved inline review threads and",
		"keeps each one a bot opened (a GitHub bot account, a login ending `[bot]`, or one the `bot_logins`",
		"setting names); a thread a person opened never holds the pass. It prints",
		"`no open review-bot thread on " + url + "` and exits 0 when none is open, as in a repo with no review bot.",
		"Otherwise it exits 1 and prints one line for each, `open review-bot thread: <path>:<line>: <its first",
		"line> (<the bot>, thread <id>)`. Each is a finding from ci: read the code it names to judge it, then fix",
		"or decline it as any finding below, logged with `--reviewer ci`. A bot comment the triage above raised",
		"already is that same finding. The round passes only once this command prints no open thread: run it",
		"again just before you write a pass. Resolve each thread yourself once you log it, as fixed (the code it",
		"names, read at the head the builder pushed, no longer has what it raised) or as declined: write your",
		"reply (the fix's commit, or why not) to a file with the Write tool, then run",
		"`" + swarm + " _review-threads --resolve " + url + " <id> <that file>`, which posts the file on the",
		"thread and resolves it. It resolves only an open review-bot thread of this PR. When either form exits 3",
		"(a read of GitHub that failed), run it once more: a second failure stops the review with",
		"`stopped: could not read the review threads: <what it printed>`, as above.",
		LimitedStep(swarm),
	}, "\n")
}

// LimitedStep is the brief's step for a command that GitHub's spent GraphQL budget stopped, which its last
// line says: wait for the reset with wait-github, then run the command again from its start, three times at
// most. swarm is the brief's swarm.sh, with the project named in front.
func LimitedStep(swarm string) string {
	return strings.Join([]string{
		"When the last line of a `_review-threads`, `_pr-ready`, `review` or `merge` run starts `rate limited:`,",
		"GitHub's GraphQL budget is spent. That is no failure to read, no `held:` and no stop note, whatever the",
		"lines above it say. Run `" + swarm + " wait-github` in the background (Bash run_in_background) and wait",
		"for it to exit, then run the same command once more, from the start. After a fourth such line for one",
		"command, wait no more: it has failed as its other lines say, so stop as this brief has it for them.",
	}, "\n")
}
