package ghrate

// A GitHub refusal for a rate limit, and .swarm/gh-graphql-spent, the mark of a spent GraphQL budget:
// one line, the epoch second its budget resets at. merge, _review-threads, _pr-ready and review leave it
// (cmd/swarm/wait_github.go), and swarm.sh wait-github waits for it.
// wait --lead's reads of review threads leave it too (cmd/swarm/lead_heads.go).
//
// The time never comes from `gh api rate_limit`: GitHub keeps more than one GraphQL counter for a login,
// each with its own reset, and that read can show room while GraphQL refuses every call.

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// What gh's stderr holds, in lower case, when a rate limit refused it, and when GitHub's secondary limit
// did, which asks for a pause and spends no budget.
const (
	limitedWords          = "rate limit"
	limitedSecondaryWords = "secondary rate limit"
)

// How gh's stderr, in lower case, names the API that refused a command other than gh api: a GraphQL
// error starts with limitedGraphQLWord, and a REST one names its HTTP status.
const (
	limitedGraphQLWord = "graphql:"
	limitedHTTPWord    = "http 4"
)

const (
	// SpentHold is how long a mark lasts when no answer says when the budget resets.
	SpentHold = 5 * time.Minute
	// SpentMax is the furthest ahead a mark may be: GraphQL's window of an hour, and a minute for clocks
	// that differ. One further ahead is no mark.
	SpentMax = time.Hour + time.Minute
	// limitedAsks is how many times Find asks for the budget, as each answer may come from another counter.
	limitedAsks = 3
	// limitedAskBound bounds each ask.
	limitedAskBound = 10 * time.Second
)

// limitedAsk is gh's read of the GraphQL budget through GraphQL itself, which answers when it is spent. It names
// github.com, where every PR swarm.sh takes is, as GH_HOST may name another server.
var limitedAsk = []string{"api", KeyGraphQL, "--hostname", "github.com", "-f", "query=query{rateLimit{remaining resetAt}}"}

// Refusal is whether GitHub's rate limit refused a gh run, and which limit did.
type Refusal int

const (
	NotRefused       Refusal = iota // it worked, or failed for another reason
	RefusedBudget                   // the hourly budget is spent
	RefusedSecondary                // the secondary limit asks for a pause
)

// Refused sorts a gh run: one that ended on its own, failed and says rate limit on stderr was refused.
func Refused(res iface.GhResult) Refusal {
	said := bytes.ToLower(res.Stderr)
	switch {
	case res.NoStart != nil || res.CutShort || res.Signal != 0 || res.Exit == 0 || !bytes.Contains(said, []byte(limitedWords)):
		return NotRefused
	case bytes.Contains(said, []byte(limitedSecondaryWords)):
		return RefusedSecondary
	}
	return RefusedBudget
}

// RefusedGraphQL is whether the gh run of args was refused for a spent GraphQL budget, not REST's: gh api
// says which by its endpoint, and any other command by its error, GraphQL's where it does not say.
func RefusedGraphQL(args []string, res iface.GhResult) bool {
	if Refused(res) != RefusedBudget {
		return false
	}
	if len(args) > 0 && args[0] == limitedAsk[0] {
		return slices.Contains(args, KeyGraphQL)
	}
	said := strings.ToLower(string(res.Stderr))
	return strings.Contains(said, limitedGraphQLWord) || !strings.Contains(said, limitedHTTPWord)
}

// SpentMark is the mark at Path, read and written through Store. Now is the clock, clock.Real when nil.
type SpentMark struct {
	Store iface.Store
	Path  string
	Now   func() time.Time
}

func (m SpentMark) now() int64 {
	if m.Now != nil {
		return m.Now().Unix()
	}
	return clock.Real().Unix()
}

// Until is the epoch second the mark names, or 0 for no mark: none there, one that does not parse, one
// that has passed or one over SpentMax ahead.
func (m SpentMark) Until() int64 {
	data, err := m.Store.ReadFile(m.Path)
	if err != nil {
		return 0
	}
	text := strings.TrimSpace(string(data))
	if text == "" || len(text) > ghrateDigitsMax || strings.Trim(text, "0123456789") != "" {
		return 0
	}
	until, err := strconv.ParseInt(text, 10, 64)
	if err != nil || !m.ahead(until) {
		return 0
	}
	return until
}

// ahead is whether until is still to come, and no further than SpentMax.
func (m SpentMark) ahead(until int64) bool {
	now := m.now()
	return until > now && until <= now+int64(SpentMax/time.Second)
}

// Hold marks GraphQL spent for SpentHold from now, with no gh call, and gives the time the mark then
// stands at: a mark already further ahead stays.
func (m SpentMark) Hold() int64 { return m.raise(m.now() + int64(SpentHold/time.Second)) }

// Find asks GraphQL, up to limitedAsks times through host, when its budget resets, takes the first answer
// with none left and gives the time the mark then stands at, 0 for no mark. A reset that is past, or over
// SpentMax ahead, leaves the mark as it was, and so do answers with room alone.
func (m SpentMark) Find(ctx context.Context, host iface.CodeHost) int64 {
	for range limitedAsks {
		if reset, ok := limitedReset(ctx, host); ok {
			if !m.ahead(reset) {
				break
			}
			return m.raise(reset)
		}
	}
	return m.Until()
}

// raise moves the mark on to until and gives the later of the two. It never moves a mark back.
// Best effort: a mark that cannot be written only leaves the next reader without one.
// ponytail: two runs at once may each write, the last one standing; a lock if a lost later mark ever matters.
func (m SpentMark) raise(until int64) int64 {
	if at := m.Until(); at >= until {
		return at
	}
	_ = m.Store.MkdirAll(filepath.Dir(m.Path)) // a fresh checkout has no .swarm/ yet
	_ = m.Store.WriteAtomic(m.Path, []byte(strconv.FormatInt(until, 10)+"\n"))
	return until
}

// limitedReset is one ask: the budget's reset, and true when the answer says none is left. What gh
// printed counts whatever its exit.
func limitedReset(ctx context.Context, host iface.CodeHost) (int64, bool) {
	ctx, cancel := context.WithTimeout(ctx, limitedAskBound)
	defer cancel()
	var got struct {
		Data struct {
			RateLimit *struct {
				Remaining *int64    `json:"remaining"`
				ResetAt   time.Time `json:"resetAt"`
			} `json:"rateLimit"`
		} `json:"data"`
	}
	if json.Unmarshal(host.Run(ctx, limitedAsk...).Stdout, &got) != nil {
		return 0, false
	}
	r := got.Data.RateLimit
	if r == nil || r.Remaining == nil || *r.Remaining != 0 {
		return 0, false
	}
	return r.ResetAt.Unix(), true
}
