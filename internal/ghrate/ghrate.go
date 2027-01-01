package ghrate

// GitHub's budgets as the poll loops' reads last left them, in .swarm/gh-rate, and the back-off each
// loop takes from them: bin/lib/merge.sh's rate_lines, rate_parse, rate_spent, rate_utc, rate_backoff,
// rate_keep_graphql, poll_graphql_due and rate_reset, rule for rule. The form a poll reads by, which bash
// had no choice of, is form.go's.
//
// The file's first line is REST's, as the gh shim (bin/gh-shim/gh, still bash) last read it from a
// reply's headers: `<remaining> <limit> <reset epoch>`. A line `graphql <remaining> <limit> <reset
// epoch>` follows it, or stands alone, with GraphQL's points as a GraphQL poll's reply gave them
// (KeepGraphQL). Each writer keeps the other's line, and writes through a temp file renamed over the
// old one, so a reader never sees half a file.

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The back-off's thresholds, as bash's rate_backoff had them:
// under ghrateSlowPercent of the limit left a loop pauses ghrateSlowTimes its interval, under
// ghrateSlowerPercent ghrateSlowerTimes, and under ghrateStopPercent it waits for the reset,
// ghrateResetSlack seconds past it, so the next read meets the new budget. A budget under
// ghrateStopPercent is nearly spent, and reads go by the other form (form.go).
const (
	ghrateSlowPercent   = 20
	ghrateSlowTimes     = 2
	ghrateSlowerPercent = 10
	ghrateSlowerTimes   = 4
	ghrateStopPercent   = 2
	ghrateResetSlack    = 5
)

// ghrateGraphQLWord starts the file's GraphQL line.
const ghrateGraphQLWord = "graphql "

// ghrateUTCLayout is a reset as the loops say it, as rate_utc's `date -u +%Y-%m-%dT%H:%M:%SZ` and jq's
// todate write it.
const ghrateUTCLayout = "2006-01-02T15:04:05Z"

// ghrateDigitsMax is the most digits a reading's number may have.
const ghrateDigitsMax = 12

// ghrateResetFloor is the shortest bound Reset gives its read, as bin/binary.sh's within gives a
// bound under a second one second.
const ghrateResetFloor = time.Second

// The budgets Reset reads, by their key under resources, as rate_reset's second word names them.
const (
	KeyREST    = budgetKeyREST
	KeyGraphQL = budgetKeyGQL
)

// Via is the budget a poll loop's last poll spent, which Backoff judges by.
type Via string

const (
	ViaLead    Via = ""        // wait --lead's plain reads: REST's, or GraphQL's once REST's is nearly spent
	ViaGraphQL Via = "graphql" // a poll that read by GraphQL
	ViaREST    Via = "rest"    // a poll that read by REST, or fell back to it
	ViaBoth    Via = "both"    // a poll that read each way: the longer pause of the two
)

// File is the budget file, .swarm/gh-rate, read and written through Store.
type File struct {
	Store iface.Store
	Path  string
}

// ghrateReading is one line's budget: what is left, the limit and the reset's epoch.
type ghrateReading struct {
	left, limit, reset int64
}

// lines is rate_lines: the file's REST and GraphQL lines, graphql's word cut off, each "" when the
// file has none or cannot be read. A file that starts with its GraphQL line has no REST line.
func (f File) lines() (rest, gql string) {
	data, err := f.Store.ReadFile(f.Path)
	if err != nil {
		return "", ""
	}
	first, after, _ := strings.Cut(string(data), "\n")
	second, _, _ := strings.Cut(after, "\n")
	if g, ok := strings.CutPrefix(first, ghrateGraphQLWord); ok {
		return "", g
	}
	if g, ok := strings.CutPrefix(second, ghrateGraphQLWord); ok {
		return first, g
	}
	return first, ""
}

// KeepGraphQL is rate_keep_graphql: it writes GraphQL's budget as the file's graphql line, after the
// REST line the file holds, through a temp file renamed over the old one. A reading that is not three
// whole numbers, or one the file already holds as written, writes nothing. Best effort: a write that
// fails only leaves the loops at their last reading.
func (f File) KeepGraphQL(left, limit, reset string) {
	reading := left + " " + limit + " " + reset
	if _, ok := ghrateParse(reading); !ok {
		return
	}
	rest, gql := f.lines()
	if gql == reading {
		return
	}
	data := ghrateGraphQLWord + reading + "\n"
	if rest != "" {
		data = rest + "\n" + data
	}
	_ = f.Store.WriteAtomic(f.Path, []byte(data))
}

// ghrateParse is rate_parse: line's first line as `<remaining> <limit> <reset epoch>`, split on
// spaces and tabs, each a base-10 whole number of 1 to ghrateDigitsMax digits; false when it is not.
func ghrateParse(line string) (ghrateReading, bool) {
	line, _, _ = strings.Cut(line, "\n")
	fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(fields) != 3 {
		return ghrateReading{}, false
	}
	var n [3]int64
	for i, field := range fields {
		if len(field) > ghrateDigitsMax || strings.Trim(field, "0123456789") != "" {
			return ghrateReading{}, false
		}
		v, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return ghrateReading{}, false
		}
		n[i] = v
	}
	return ghrateReading{left: n[0], limit: n[1], reset: n[2]}, true
}

// UTC is rate_utc: the epoch as the loops say it, in UTC.
func UTC(epoch int64) string {
	return time.Unix(epoch, 0).UTC().Format(ghrateUTCLayout)
}

// Loop is one poll loop's reads of the file (watch, wait-pr, wait --lead), with what it has said:
// state the caller holds from one poll to the next.
type Loop struct {
	Name   string    // the loop, as its stderr lines name it
	File   File      // the budget file
	Stderr io.Writer // where it says a wait, once
	// Now is the clock, clock.Real when nil.
	Now func() time.Time
	// Said is the reset Backoff last said a wait for, 0 before it said one (RATE_SAID), so the loop
	// says each wait once.
	Said int64
	// Mode is the gh_api setting, which picks each poll's form; "" is ModeGraphQL.
	Mode Mode
	// SpentSaid is whether GraphQLDue has said the preferred budget is nearly spent, since a poll last
	// found it not (POLL_SAID's budget word).
	SpentSaid bool
	// last is the form GraphQLDue last gave, "" before it gave one.
	last Form
}

// now is the loop's clock.
func (l *Loop) now() int64 {
	if l.Now != nil {
		return l.Now().Unix()
	}
	return clock.Real().Unix()
}

// Backoff is rate_backoff: the loop's read of the file before its pause. times is how many of its
// intervals the pause lasts, and wait 0 or the seconds until ghrateResetSlack past a reset. It pauses by
// the budget the loop's next poll spends (judged), or the longer of two when it may spend both.
//
// Under ghrateStopPercent left it waits for the reset, said once a reset on Stderr. judged gives a spent
// budget only when the next poll cannot read by the other, so when GraphQL's is spent too the wait ends at
// whichever resets first. Under ghrateSlowerPercent the pause is ghrateSlowerTimes intervals, under
// ghrateSlowPercent ghrateSlowTimes. A reading that is missing or does not parse, or whose reset has
// passed, is one interval.
func (l *Loop) Backoff(via Via) (times int, wait int64) {
	b := l.File.budgets(l.now())
	for _, form := range l.judged(via, b) {
		t, w := l.pause(b, form)
		times, wait = max(times, t), max(wait, w)
	}
	return times, wait
}

// judged is the forms whose budgets Backoff pauses by, after a poll that spent via's: the form the rule
// gives the next poll, and REST's beside it when the last poll chose GraphQL and read by REST too, as the
// next one may. That REST budget never stops a loop that GraphQL has room for, but under ModeGraphQL,
// where a poll that read by REST waits for REST's as it always did. ViaLead's reads choose no form: REST's
// decides until it is nearly spent.
func (l *Loop) judged(via Via, b formBudgets) []Form {
	next := b.next(l.Mode, l.last)
	graphQLMode := l.Mode != ModeREST && l.Mode != ModeAuto
	switch {
	case via == ViaLead && !b.rest.spent():
		return []Form{FormREST}
	case via == ViaLead || via == ViaGraphQL:
		return []Form{next}
	case graphQLMode && via == ViaREST:
		return []Form{FormREST}
	case graphQLMode || (l.last == FormGraphQL && !b.rest.spent()):
		return []Form{next, FormREST}
	}
	return []Form{next}
}

// pause is the pause form's budget asks for, and its wait said when it is nearly spent. A nearly spent
// budget here is REST's: the rule never gives GraphQL's.
func (l *Loop) pause(b formBudgets, form Form) (times int, wait int64) {
	r := b.of(form)
	switch {
	case !r.under(ghrateSlowPercent):
		return 1, 0
	case !r.under(ghrateSlowerPercent):
		return ghrateSlowTimes, 0
	case !r.spent():
		return ghrateSlowerTimes, 0
	}
	reset, why, gqlSaid := r.reset, "when it resets", ""
	if b.gql.spent() {
		gqlSaid = fmt.Sprintf(" and %d of %d GraphQL points", b.gql.left, b.gql.limit)
		if b.gql.reset < reset {
			reset, why = b.gql.reset, "when GraphQL's resets"
		}
	}
	wait = reset - b.now + ghrateResetSlack
	if l.Said == reset {
		return 1, wait
	}
	l.Said = reset
	_, _ = fmt.Fprintf(l.Stderr, "swarm: %s: waiting for GitHub's API budget until %s, %s (%d of %d REST calls%s left)\n",
		l.Name, UTC(reset), why, r.left, r.limit, gqlSaid)
	return 1, wait
}

// GraphQLDue is poll_graphql_due: whether the next poll reads by GraphQL, by the rule for the loop's Mode
// (form.go), and false for REST. It keeps the form for the next call. When the poll leaves the form the
// loop prefers because that budget is nearly spent, it says so once, until a later call finds the
// preferred budget no longer spent. ModeAuto's change to the budget with more room is not said.
func (l *Loop) GraphQLDue() bool {
	b := l.File.budgets(l.now())
	preferred := formPreferred(l.Mode, l.last)
	l.last = b.next(l.Mode, l.last)
	r := b.of(preferred)
	switch {
	case !r.spent():
		l.SpentSaid = false
	case l.last != preferred && !l.SpentSaid:
		l.SpentSaid = true
		budget, unit, other := "GraphQL", "points", "REST"
		if preferred == FormREST {
			budget, unit, other = "REST", "calls", "GraphQL"
		}
		_, _ = fmt.Fprintf(l.Stderr, "swarm: %s: GitHub's %s budget is nearly spent (%d of %d %s left), so polls read by %s until it resets at %s\n",
			l.Name, budget, r.left, r.limit, unit, other, UTC(r.reset))
	}
	return l.last == FormGraphQL
}

// LeavesREST reports whether the last poll read by REST and the next reads by GraphQL, so a spent REST
// budget is no reason to wait.
func (l *Loop) LeavesREST() bool {
	return l.last == FormREST && l.File.Form(l.Mode, l.last, l.now()) == FormGraphQL
}

// ghrateResetJQ is rate_reset's filter after the budget's key: the reset of a budget with none left,
// as `<epoch> <UTC time>`, and nothing for one with some left.
const ghrateResetJQ = ` | select(.remaining == 0) | "\(.reset) \(.reset | todate)"`

// Reset is rate_reset: when the budget key names (KeyREST or KeyGraphQL) is spent, with none left, its
// reset's epoch and that time in UTC, as `gh api rate_limit --jq` gives them. ok is false, with nothing
// else, when it has some left, when key names neither (with no read), and when the read gives no
// epoch or is cut: by ctx, or by bound, which is at least ghrateResetFloor. As rate_reset's `|| true`,
// what gh printed counts whatever its exit. `gh api rate_limit` costs neither budget.
func Reset(ctx context.Context, host iface.CodeHost, bound time.Duration, key string) (reset int64, at string, ok bool) {
	if key != KeyREST && key != KeyGraphQL {
		return 0, "", false
	}
	ctx, cancel := context.WithTimeout(ctx, max(bound, ghrateResetFloor))
	defer cancel()
	run := host.Run(ctx, "api", "rate_limit", "--jq", ".resources."+key+ghrateResetJQ)
	if run.NoStart != nil || run.CutShort {
		return 0, "", false
	}
	// read -r spent at: the first line's first word, and the rest of it.
	line, _, _ := strings.Cut(string(run.Stdout), "\n")
	line = strings.Trim(line, " \t")
	spent, at := line, ""
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		spent, at = line[:i], strings.TrimLeft(line[i:], " \t")
	}
	if spent == "" || strings.Trim(spent, "0123456789") != "" {
		return 0, "", false
	}
	reset, err := strconv.ParseInt(spent, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return reset, at, true
}
