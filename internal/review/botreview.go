package review

// With codex = off or builder_codex = off, no codex reviews a story, and its review agent triages the
// repo's review bot in codex's place (BotGate's brief). First it waits for a bot's review of the head
// it reviews, with `swarm.sh _bot-review <PR URL> <head>` (cmd/swarm/review_threads.go), which runs
// BotWait.

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// BotPoll is how often BotWait reads the PR's reviews.
const BotPoll = 30 * time.Second

// botReviewsJq is the filter BotWait's read gives gh: each review's author, the author's type and the
// commit it reviewed, one review a line. A review whose author GitHub no longer has gives empty fields.
const botReviewsJq = `.[] | [.user.login, .user.type, .commit_id] | @tsv`

// botFields is how many tab-separated fields each line of the read has.
const botFields = 3

// BotDone is how a BotWait ended.
type BotDone int

const (
	// BotReviewed: a bot reviewed the head.
	BotReviewed BotDone = iota
	// BotNone: no bot reviewed the head before the wait's limit.
	BotNone
	// BotUnread: every read of the reviews failed, which is no answer.
	BotUnread
)

// BotWait waits for a review bot's review of a PR's head.
type BotWait struct {
	Host iface.CodeHost
	// Now and Sleep are the clock's, which the wiring passes.
	Now   func() time.Time
	Sleep func(time.Duration)
	// Limit is how long the wait lasts at most: codex_minutes.
	Limit time.Duration
	// Bots is the bot_logins setting's logins, which count as bots beside GitHub's (IsBot).
	Bots []string
}

// Wait reads url's reviews every BotPoll until a bot (IsBot) has reviewed head or Limit has passed by
// the clock, so slow reads count against it, and sleeps no further than that time: only a read still
// running then (each bounded by ThreadsBound) takes it past. It gives how it ended and its line:
// `bot review on <head>: <the bots>`, `no review bot review on <head>`, or, when every read failed,
// `could not read the reviews of <head>`.
func (w BotWait) Wait(url, head string) (BotDone, string) {
	repo, n, ok := PRRepo(url)
	if !ok {
		return BotUnread, "could not read the reviews of " + head + ": " + url + " is not a GitHub PR URL"
	}
	end := w.Now().Add(w.Limit)
	read := false
	for w.Now().Before(end) {
		bots, err := w.read(repo+"/pulls/"+strconv.Itoa(n)+"/reviews", head)
		if err == nil {
			read = true
			if len(bots) > 0 {
				return BotReviewed, "bot review on " + head + ": " + strings.Join(bots, " ")
			}
		}
		left := end.Sub(w.Now())
		if left <= 0 {
			break
		}
		w.Sleep(min(left, BotPoll))
	}
	if !read {
		return BotUnread, "could not read the reviews of " + head
	}
	return BotNone, "no review bot review on " + head
}

// read reads the reviews at path, repos/<path>, and gives the bots that reviewed head, each once, in
// the order they reviewed.
func (w BotWait) read(path, head string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ThreadsBound)
	defer cancel()
	got := w.Host.Run(ctx, "api", "--hostname", ThreadsHost, "--paginate", "repos/"+path, "--jq", botReviewsJq)
	if got.NoStart != nil || got.CutShort || got.Exit != 0 {
		return nil, errors.New("gh api failed")
	}
	var bots []string
	for _, l := range strings.Split(string(got.Stdout), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != botFields || f[2] != head || !IsBot(f[0], f[1], w.Bots) || slices.Contains(bots, f[0]) {
			continue
		}
		bots = append(bots, f[0])
	}
	return bots, nil
}
