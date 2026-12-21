package main

// review_threads.go is the wiring of a PR's review-bot reads, whose rules are internal/review's
// (threads.go, botreview.go and gates.go):
//
//	_review-threads <PR URL>                          the PR's open review-bot threads, one line each
//	_review-threads --resolve <PR URL> <id> <file>    reply with the file on one of them, and resolve it
//	_bot-review <PR URL> <head>                       wait for a bot's review of <head>, codex_minutes at most
//	_review-gate bot <PR URL> <head> <swarm.sh> <codex off for> <codex off>
//	_review-gate threads <PR URL> <swarm.sh>          the review brief's text for its last gates
//
// A review agent runs the first three, as its brief (internal/brief's ReviewBrief, which prints the
// gates' text in process) says; the lead may run the first. Each reads bot_logins from the frame. Nothing
// runs _review-gate since the brief moved to Go; it stays for the lead, to print a gate's text by hand.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// The entries' names, and the flag and forms they take.
const (
	reviewThreadsName    = "_review-threads"
	reviewThreadsBotName = "_bot-review"
	reviewThreadsGate    = "_review-gate"
	reviewThreadsResolve = "--resolve"
	reviewThreadsGateBot = "bot"
	reviewThreadsGateOne = "threads"
)

// The settings the entries read.
const (
	reviewThreadsBotsKey    = "bot_logins"
	reviewThreadsMinutesKey = "codex_minutes"
)

// The exits beside 0 and exitUsage: a thread is open, or no bot reviewed in time (reviewThreadsOpen),
// and a read or a write of GitHub failed (reviewThreadsFailed).
const (
	reviewThreadsOpen   = 1
	reviewThreadsFailed = 3
)

// How many arguments each form takes.
const (
	reviewThreadsReadArgs    = 1
	reviewThreadsResolveArgs = 4
	reviewThreadsBotArgs     = 2
	reviewThreadsGateBotArgs = 6
	reviewThreadsGateOneArgs = 3
)

func init() {
	register(reviewThreadsName, entry{needsFrame: true, run: func(c *call) int { return reviewThreads(c, gh.Host{}) }})
	register(reviewThreadsBotName, entry{needsFrame: true, run: func(c *call) int { return reviewThreadsBot(c, gh.Host{}) }})
	register(reviewThreadsGate, entry{needsFrame: true, run: reviewThreadsGates})
}

// reviewThreadsReader is the threads reader for c: gh on host, the bot_logins setting's logins.
func reviewThreadsReader(c *call, host iface.CodeHost) review.ThreadsReader {
	return review.ThreadsReader{Host: host, Bots: review.ParseBots(c.frame.setting(reviewThreadsBotsKey))}
}

// reviewThreadsURL is url, and true when it is a GitHub PR's URL.
func reviewThreadsURL(url string) bool {
	_, _, ok := review.PRRepo(url)
	return ok
}

// reviewThreads is the _review-threads entry. `<PR URL>` prints `no open review-bot thread on <PR
// URL>` and exits 0 when the PR has no unresolved review thread a bot opened, or one `open review-bot
// thread: <path>:<line>: <first line> (<bot>, thread <id>)` line for each and exits reviewThreadsOpen.
// `--resolve <PR URL> <id> <file>` posts the file's text on that thread and resolves it, printing
// `resolved: <PR URL> thread <id>, <path>:<line>: <first line>`; one that is not an open review-bot
// thread of the PR, or an empty file, is refused with exitUsage and nothing written. A read of the
// file that fails exits 1; a read or write of GitHub that fails exits reviewThreadsFailed, with why.
func reviewThreads(c *call, host iface.CodeHost) int {
	r := reviewThreadsReader(c, host)
	if len(c.args) == reviewThreadsResolveArgs && c.args[0] == reviewThreadsResolve {
		return reviewThreadsResolveRun(c, r)
	}
	if len(c.args) != reviewThreadsReadArgs || !reviewThreadsURL(c.args[0]) {
		return c.die(exitUsage, reviewThreadsName+" takes <PR URL>, or --resolve <PR URL> <thread id> <reply file>, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	url := c.args[0]
	got, err := r.Open(url)
	if err != nil {
		reviewThreadsSay(c, "could not read the review threads of "+url+": "+err.Error())
		return reviewThreadsFailed
	}
	if len(got.Open) == 0 {
		reviewThreadsSay(c, "no open review-bot thread on "+url)
		return 0
	}
	for _, t := range got.Open {
		reviewThreadsSay(c, "open review-bot thread: "+t.Name()+" ("+t.Opener+", thread "+t.ID+")")
	}
	return reviewThreadsOpen
}

// reviewThreadsResolveRun is _review-threads --resolve <PR URL> <id> <file>.
func reviewThreadsResolveRun(c *call, r review.ThreadsReader) int {
	url, id, file := c.args[1], c.args[2], c.args[3]
	if !reviewThreadsURL(url) {
		return c.die(exitUsage, reviewThreadsName+" "+reviewThreadsResolve+": not a GitHub PR URL: "+url)
	}
	reply, err := c.store.ReadFile(file)
	if err != nil {
		return c.die(1, reviewThreadsName+" "+reviewThreadsResolve+": reading the reply: "+err.Error())
	}
	if strings.TrimSpace(string(reply)) == "" {
		return c.die(exitUsage, reviewThreadsName+" "+reviewThreadsResolve+": "+file+" is empty: a resolved thread says why")
	}
	t, err := r.Resolve(url, id, string(reply))
	var refused review.ThreadsRefused
	switch {
	case err == nil:
		reviewThreadsSay(c, "resolved: "+url+" thread "+id+", "+t.Name())
		return 0
	case errors.As(err, &refused):
		return c.die(exitUsage, reviewThreadsName+" "+reviewThreadsResolve+": "+err.Error())
	}
	reviewThreadsSay(c, "could not resolve "+url+" thread "+id+": "+err.Error())
	return reviewThreadsFailed
}

// reviewThreadsBot is the _bot-review entry, `<PR URL> <head>`: review.BotWait for codex_minutes, which
// prints its line and exits 0 when a bot reviewed <head> or none did in time, and reviewThreadsOpen
// when every read failed.
func reviewThreadsBot(c *call, host iface.CodeHost) int {
	if len(c.args) != reviewThreadsBotArgs || !reviewThreadsURL(c.args[0]) || !review.ReadyHead(c.args[1]) {
		return c.die(exitUsage, reviewThreadsBotName+" takes <PR URL> <head>, a full 40-character SHA, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	mins, err := strconv.Atoi(c.frame.setting(reviewThreadsMinutesKey))
	if err != nil || mins <= 0 {
		return c.die(exitUsage, reviewThreadsBotName+": codex_minutes is not a positive whole number: "+strconv.Quote(c.frame.setting(reviewThreadsMinutesKey)))
	}
	w := review.BotWait{Host: host, Now: clock.Real, Sleep: clock.Sleep, Limit: time.Duration(mins) * time.Minute,
		Bots: review.ParseBots(c.frame.setting(reviewThreadsBotsKey))}
	done, line := w.Wait(c.args[0], c.args[1])
	reviewThreadsSay(c, line)
	if done == review.BotUnread {
		return reviewThreadsOpen
	}
	return 0
}

// reviewThreadsGates is the _review-gate entry: `bot <PR URL> <head> <swarm.sh> <codex off for> <codex
// off>` prints review.BotGate's text for codex_minutes, and `threads <PR URL> <swarm.sh>`
// review.ThreadsGate's, each then a newline, and exits 0.
func reviewThreadsGates(c *call) int {
	usage := reviewThreadsGate + " takes bot <PR URL> <head> <swarm.sh> <codex off for> <codex off>, or threads <PR URL> <swarm.sh>, and was given " +
		strconv.Quote(strings.Join(c.args, " "))
	switch {
	case len(c.args) == reviewThreadsGateBotArgs && c.args[0] == reviewThreadsGateBot && reviewThreadsURL(c.args[1]):
		mins, err := strconv.Atoi(c.frame.setting(reviewThreadsMinutesKey))
		if err != nil {
			return c.die(exitUsage, reviewThreadsGate+": codex_minutes is not a whole number: "+strconv.Quote(c.frame.setting(reviewThreadsMinutesKey)))
		}
		g := review.BotGate{URL: c.args[1], Head: c.args[2], Swarm: c.args[3], OffFor: c.args[4], Off: c.args[5], Minutes: mins} // outcome-scan: ok the entry's own arguments, not events.tsv's
		reviewThreadsSay(c, g.Text())
	case len(c.args) == reviewThreadsGateOneArgs && c.args[0] == reviewThreadsGateOne && reviewThreadsURL(c.args[1]):
		reviewThreadsSay(c, review.ThreadsGate(c.args[1], c.args[2]))
	default:
		return c.die(exitUsage, usage)
	}
	return 0
}

// reviewThreadsSay prints line on stdout; a stream that fails to take it changes nothing the run did.
func reviewThreadsSay(c *call, line string) {
	_, _ = fmt.Fprintln(c.stdout, line)
}
