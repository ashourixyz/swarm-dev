package review

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// botTestGh answers each read of the reviews with the next of answers (the last again when they run
// out): its text, or a failed gh when it is "fail". Each read moves the clock by took.
type botTestGh struct {
	answers []string
	reads   *int
	clock   *time.Time
	took    time.Duration
	calls   *[]string
}

func (h botTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	a := h.answers[min(*h.reads, len(h.answers)-1)]
	*h.reads++
	*h.clock = h.clock.Add(h.took)
	if a == "fail" {
		return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502")}
	}
	return iface.GhResult{Stdout: []byte(a)}
}

// botTestWait runs a BotWait of 10 minutes for threadsTestHead with answers, each read taking took,
// and gives how it ended, its line, the reads it made, the sleeps it took and the calls.
func botTestWait(took time.Duration, answers ...string) (BotDone, string, int, []time.Duration, []string) {
	start := time.Unix(1_000_000, 0)
	now, reads := start, 0
	var sleeps []time.Duration
	var calls []string
	w := BotWait{
		Host:  botTestGh{answers: answers, reads: &reads, clock: &now, took: took, calls: &calls},
		Now:   func() time.Time { return now },
		Sleep: func(d time.Duration) { sleeps = append(sleeps, d); now = now.Add(d) },
		Limit: 10 * time.Minute, Bots: []string{"reviewer"},
	}
	done, line := w.Wait(threadsTestURL, threadsTestHead)
	return done, line, reads, sleeps, calls
}

// The read bot_review_gate's shell loop made, now in Go. If it took a person's review, another head's
// or none for a bot's, slept past its limit or polled at another pace, read a failed read as no review,
// or read the wrong reviews or another host's (GH_HOST), a row goes red.
func TestBotWaitEndsOnABotReviewOfTheHead(t *testing.T) {
	bot := "coderabbitai[bot]\tBot\t" + threadsTestHead + "\n"
	other := "coderabbitai[bot]\tBot\t" + threadsTestNew + "\nalice\tUser\t" + threadsTestHead + "\n"
	for _, c := range []struct {
		name    string
		took    time.Duration
		answers []string
		done    BotDone
		line    string
		reads   int
	}{
		{"a bot's review ends it at once", 0, []string{bot}, BotReviewed, "bot review on " + threadsTestHead + ": coderabbitai[bot]", 1},
		{"a login bot_logins names counts", 0, []string{"reviewer\tUser\t" + threadsTestHead + "\n"}, BotReviewed, "bot review on " + threadsTestHead + ": reviewer", 1},
		{"another head's and a person's do not", 0, []string{other}, BotNone, "no review bot review on " + threadsTestHead, 20},
		{"one that comes later ends it then", 0, []string{other, other, bot}, BotReviewed, "bot review on " + threadsTestHead + ": coderabbitai[bot]", 3},
		{"every read failing is no answer", 0, []string{"fail"}, BotUnread, "could not read the reviews of " + threadsTestHead, 20},
		{"one read that worked is an answer", 0, []string{"fail", "", "fail"}, BotNone, "no review bot review on " + threadsTestHead, 20},
		{"slow reads count against the limit", 4 * time.Minute, []string{""}, BotNone, "no review bot review on " + threadsTestHead, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			done, line, reads, sleeps, calls := botTestWait(c.took, c.answers...)
			if done != c.done || line != c.line || reads != c.reads {
				t.Errorf("Wait gave %d, %q after %d reads; want %d, %q after %d", done, line, reads, c.done, c.line, c.reads)
			}
			var slept time.Duration
			for _, s := range sleeps {
				if s > BotPoll {
					t.Errorf("slept %s, past the %s poll", s, BotPoll)
				}
				slept += s
			}
			if total := slept + time.Duration(reads)*c.took; total > 10*time.Minute+c.took {
				t.Errorf("the wait took %s, past its 10 minutes and one read", total)
			}
			if want := "api --hostname github.com --paginate repos/o/svc/pulls/10/reviews --jq " + botReviewsJq; calls[0] != want {
				t.Errorf("read %q; want %q", calls[0], want)
			}
		})
	}
}

// If the gates' text stopped naming the command each runs, with its PR and head, the review agent
// would run nothing or the old shell loop, and this goes red.
func TestGatesNameTheirCommands(t *testing.T) {
	sw := "SWARM_PROJECT=/p /h/bin/swarm.sh"
	bot := BotGate{URL: threadsTestURL, Head: threadsTestHead, Swarm: sw, OffFor: "every story", Off: "codex = off", Minutes: 7}.Text()
	for _, want := range []string{
		"`" + sw + " _bot-review " + threadsTestURL + " " + threadsTestHead + "`",
		"for at most 7 minutes", "codex is off for every story (`codex = off`)",
		"`gh api --paginate repos/o/svc/pulls/10/comments`",
	} {
		if !strings.Contains(bot, want) {
			t.Errorf("BotGate's text lacks %q:\n%s", want, bot)
		}
	}
	threads := ThreadsGate(threadsTestURL, sw)
	for _, want := range []string{
		"`" + sw + " _review-threads " + threadsTestURL + "`",
		"`" + sw + " _review-threads --resolve " + threadsTestURL + " <id> <that file>`",
		"whatever the codex setting", "a thread a person opened never holds the pass",
	} {
		if !strings.Contains(threads, want) {
			t.Errorf("ThreadsGate's text lacks %q:\n%s", want, threads)
		}
	}
}
