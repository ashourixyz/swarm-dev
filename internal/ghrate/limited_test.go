package ghrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gh's own words for each refusal, as gh 2.x prints them.
const (
	limitedTestGraphQL   = "GraphQL: API rate limit already exceeded for user ID 1."
	limitedTestAPI       = "gh: API rate limit already exceeded for user ID 1."
	limitedTestREST      = "gh: API rate limit exceeded for user ID 1. (HTTP 403)"
	limitedTestCommand   = "HTTP 403: API rate limit exceeded for user ID 1. (https://api.github.com/repos/o/r/pulls/7)"
	limitedTestSecondary = "HTTP 403: You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
)

// If the one test of a refusal takes REST's or the secondary limit for GraphQL's, a command names a reset
// that is not its own; if it misses one of gh's forms, the review stops as on any failed read.
func TestLimitedRefusals(t *testing.T) {
	api, view := []string{"api", "graphql", "-f", "query=q"}, []string{"pr", "view", "7"}
	for _, c := range []struct {
		name    string
		args    []string
		res     iface.GhResult
		want    Refusal
		graphql bool
	}{
		{"gh api graphql", api, iface.GhResult{Exit: 1, Stderr: []byte(limitedTestAPI)}, RefusedBudget, true},
		{"a command over GraphQL", view, iface.GhResult{Exit: 1, Stderr: []byte(limitedTestGraphQL)}, RefusedBudget, true},
		{"gh api on REST", []string{"api", "repos/o/r/pulls/7"}, iface.GhResult{Exit: 1, Stderr: []byte(limitedTestREST)}, RefusedBudget, false},
		{"a command over REST", view, iface.GhResult{Exit: 1, Stderr: []byte(limitedTestCommand)}, RefusedBudget, false},
		{"the secondary limit", api, iface.GhResult{Exit: 1, Stderr: []byte(limitedTestSecondary)}, RefusedSecondary, false},
		{"another failure", api, iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad gateway (HTTP 502)")}, NotRefused, false},
		{"a run that worked", api, iface.GhResult{Stderr: []byte(limitedTestAPI)}, NotRefused, false},
		{"a run cut short", api, iface.GhResult{Exit: 1, CutShort: true, Stderr: []byte(limitedTestAPI)}, NotRefused, false},
	} {
		if got := Refused(c.res); got != c.want {
			t.Errorf("%s: Refused = %d, want %d", c.name, got, c.want)
		}
		if got := RefusedGraphQL(c.args, c.res); got != c.graphql {
			t.Errorf("%s: RefusedGraphQL = %t, want %t", c.name, got, c.graphql)
		}
	}
}

// limitedTestGh answers the budget's asks in turn, and keeps what the mark held as each came.
type limitedTestGh struct {
	t       *testing.T
	path    string
	answers []iface.GhResult
	held    []string
}

func (h *limitedTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	if got := strings.Join(args, " "); got != "api graphql --hostname github.com -f query=query{rateLimit{remaining resetAt}}" {
		h.t.Errorf("gh was run: %q", got)
	}
	held, _ := os.ReadFile(h.path)
	h.held = append(h.held, strings.TrimSpace(string(held)))
	if len(h.held) > len(h.answers) {
		h.t.Errorf("ask %d, want at most %d", len(h.held), len(h.answers))
		return iface.GhResult{Exit: 1}
	}
	return h.answers[len(h.held)-1]
}

// limitedTestLeft is GraphQL's answer with left points, its budget's reset in after ghrateTestNow.
func limitedTestLeft(left int, in time.Duration) iface.GhResult {
	return iface.GhResult{Stdout: fmt.Appendf(nil, `{"data":{"rateLimit":{"remaining":%d,"resetAt":%q}}}`, left, UTC(ghrateTestNow+int64(in/time.Second)))}
}

// The mark's two steps. If the hold is not on disk before the first ask, a command stopped while it asks
// leaves no mark; if an answer with room counted, or the time came from `gh api rate_limit`, the mark would
// name another counter's reset; if a far or a past reset counted, every reader would take it for no mark.
func TestSpentMark(t *testing.T) {
	const now = int64(ghrateTestNow)
	hold, room, spent := now+300, limitedTestLeft(4000, 50*time.Minute), limitedTestLeft(0, 20*time.Minute)
	failed := iface.GhResult{Exit: 1, Stderr: []byte(limitedTestAPI)}
	for _, c := range []struct {
		name    string
		was     int64 // the mark before, 0 for none
		answers []iface.GhResult
		asks    int
		want    int64
	}{
		{"room twice, then none left", 0, []iface.GhResult{room, room, spent}, 3, now + 1200},
		{"none left at once", 0, []iface.GhResult{spent}, 1, now + 1200},
		{"room three times", 0, []iface.GhResult{room, room, room}, 3, hold},
		{"no answer", 0, []iface.GhResult{failed, {Stdout: []byte("{}")}, {CutShort: true}}, 3, hold},
		{"a reset 2 hours ahead", 0, []iface.GhResult{limitedTestLeft(0, 2*time.Hour)}, 1, hold},
		{"a reset that is past", 0, []iface.GhResult{limitedTestLeft(0, -time.Minute)}, 1, hold},
		{"a mark further ahead", now + 1800, []iface.GhResult{spent}, 1, now + 1800},
		{"a mark over an hour ahead", now + 7200, []iface.GhResult{spent}, 1, now + 1200},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".swarm", "gh-graphql-spent") // no folder yet, as in a fresh checkout
			if c.was != 0 {
				if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(strconv.FormatInt(c.was, 10)+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			m := SpentMark{Store: store.Files{}, Path: path, Now: func() time.Time { return time.Unix(now, 0) }}
			h := &limitedTestGh{t: t, path: path, answers: c.answers}
			held := m.Hold()
			if len(h.held) != 0 {
				t.Errorf("Hold asked gh %d times", len(h.held))
			}
			got := m.Find(context.Background(), h)
			if got != c.want || m.Until() != c.want || len(h.held) != c.asks {
				t.Errorf("Find = %d, the mark %d, after %d asks; want %d after %d", got, m.Until(), len(h.held), c.want, c.asks)
			}
			if first := strconv.FormatInt(held, 10); len(h.held) == 0 || h.held[0] != first || held < hold {
				t.Errorf("the first ask found the mark at %q, want %s, 5 minutes ahead or more", h.held, first)
			}
		})
	}
}

// If a reader took a past, a far or a broken mark, wait-github would wait for nothing, or for good.
func TestSpentMarkUntil(t *testing.T) {
	const now = int64(ghrateTestNow)
	for text, want := range map[string]int64{
		strconv.FormatInt(now+1, 10) + "\n": now + 1,
		strconv.FormatInt(now+3660, 10):     now + 3660,
		strconv.FormatInt(now+3661, 10):     0,
		strconv.FormatInt(now, 10):          0,
		"":                                  0,
		"soon":                              0,
		"-5":                                0,
		strings.Repeat("9", 40):             0,
	} {
		path := filepath.Join(t.TempDir(), "gh-graphql-spent")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		m := SpentMark{Store: store.Files{}, Path: path, Now: func() time.Time { return time.Unix(now, 0) }}
		if got := m.Until(); got != want {
			t.Errorf("a mark of %q: Until = %d, want %d", text, got, want)
		}
	}
}
