// Package ghrate holds the rules for GitHub's rate budgets: how much of each the swarm has left, and
// when a command must not spend more.
package ghrate

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// budgetReadTimeout bounds Read's one gh call.
const budgetReadTimeout = 30 * time.Second

// budgetArgs is Read's one gh call.
var budgetArgs = []string{"api", "rate_limit"}

// The two budgets Read reads: each is its name in a person's line and its key under resources.
const (
	budgetGraphQL = "GraphQL"
	budgetREST    = "REST"
	budgetKeyGQL  = "graphql"
	budgetKeyREST = "core"
)

// budgetKey is the key under resources that holds each budget.
var budgetKey = map[string]string{budgetGraphQL: budgetKeyGQL, budgetREST: budgetKeyREST}

// The three numbers of a budget, as GitHub names them.
const (
	budgetFieldRemaining = "remaining"
	budgetFieldLimit     = "limit"
	budgetFieldReset     = "reset"
)

// The layouts a reset is written in.
const (
	budgetClockLayout = "15:04"
	budgetClockZone   = " UTC"
)

// Budget is one of GitHub's budgets as `gh api rate_limit` gave it.
type Budget struct {
	Remaining int64 // what is left
	Limit     int64 // the budget's size, above 0
	Reset     int64 // the Unix time at which it refills
}

// BudgetRead is what one Read gave: each budget, or why it could not be read.
type BudgetRead struct {
	GraphQL, REST Budget
	// GraphQLWhy and RESTWhy say why that budget could not be read, such as "no resources.graphql
	// field"; each is "" when its budget read.
	GraphQLWhy, RESTWhy string
}

// Read runs `gh api rate_limit` once through host, bounded by budgetReadTimeout, and parses
// resources.graphql and resources.core from its answer. Each budget's remaining, limit and reset must
// be a whole number, and its limit above 0, or that budget's Why says which field is missing or bad.
// The error is for a read that gave no answer to parse: gh exited non-zero, a signal killed it, it
// could not start, the bound cut it short, or its output is not UTF-8 or not a JSON object. Its text
// says why, in a few words a person can read.
func Read(host iface.CodeHost) (BudgetRead, error) {
	ctx, cancel := context.WithTimeout(context.Background(), budgetReadTimeout)
	defer cancel()
	return budgetRead(ctx, host)
}

// budgetRead is Read under ctx's bound, for Reset, whose caller gives the bound.
func budgetRead(ctx context.Context, host iface.CodeHost) (BudgetRead, error) {
	run := host.Run(ctx, budgetArgs...)
	if err := budgetRunError(run); err != nil {
		return BudgetRead{}, err
	}
	if !utf8.Valid(run.Stdout) {
		return BudgetRead{}, fmt.Errorf("gh's answer is not UTF-8")
	}
	var top struct {
		Resources map[string]json.RawMessage `json:"resources"`
	}
	if err := json.Unmarshal(run.Stdout, &top); err != nil {
		return BudgetRead{}, fmt.Errorf("gh's answer is not a JSON object")
	}
	var got BudgetRead
	got.GraphQL, got.GraphQLWhy = budgetParse(top.Resources, budgetGraphQL)
	got.REST, got.RESTWhy = budgetParse(top.Resources, budgetREST)
	return got, nil
}

// budgetRunError is why run gave no answer, or nil when gh exited 0.
func budgetRunError(run iface.GhResult) error {
	switch {
	case run.NoStart != nil:
		return fmt.Errorf("gh could not start: %v", run.NoStart)
	case run.CutShort:
		return fmt.Errorf("gh api rate_limit was cut short after %s", budgetReadTimeout)
	case run.Exit == 0:
		return nil
	}
	if line := budgetLastLine(run.Stderr); line != "" {
		return fmt.Errorf("gh: %s", line)
	}
	if run.Signal != 0 {
		return fmt.Errorf("gh was killed by signal %d", run.Signal)
	}
	return fmt.Errorf("gh exited %d", run.Exit)
}

// budgetLastLine is the last line of stderr that holds more than white space, trimmed, or "" when
// there is none. Bytes that are not UTF-8 are replaced, so the line is safe to print.
func budgetLastLine(stderr []byte) string {
	lines := bytes.Split(bytes.ToValidUTF8(stderr, []byte("?")), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(string(lines[i])); line != "" {
			return line
		}
	}
	return ""
}

// budgetParse reads the budget name names from resources, or gives why it cannot.
func budgetParse(resources map[string]json.RawMessage, name string) (Budget, string) {
	key := budgetKey[name]
	path := "resources." + key
	raw, ok := resources[key]
	if !ok {
		return Budget{}, "no " + path + " field"
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return Budget{}, path + " is not a JSON object"
	}
	var b Budget
	for _, f := range []struct {
		field string
		to    *int64
	}{{budgetFieldRemaining, &b.Remaining}, {budgetFieldLimit, &b.Limit}, {budgetFieldReset, &b.Reset}} {
		n, why := budgetNumber(fields, path, f.field)
		if why != "" {
			return Budget{}, why
		}
		*f.to = n
	}
	if b.Limit == 0 {
		return Budget{}, path + "." + budgetFieldLimit + " is 0"
	}
	return b, ""
}

// budgetNumber reads fields[field] as a whole number, written in base 10 with no sign, point or
// exponent, or gives why it cannot, naming path.field.
func budgetNumber(fields map[string]json.RawMessage, path, field string) (int64, string) {
	name := path + "." + field
	raw, ok := fields[field]
	if !ok {
		return 0, "no " + name + " field"
	}
	text := string(bytes.TrimSpace(raw))
	if text == "" || strings.ContainsAny(text, "+-") {
		return 0, name + " is not a whole number"
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, name + " is not a whole number"
	}
	return n, ""
}

// budgetPart is one budget Check refuses on: one under half its limit, or one it could not read.
type budgetPart struct {
	name string
	b    Budget
	why  string // why it could not be read, or "" for a budget under half
}

// Check reads GitHub's budgets once, through Read, and says whether cmd must not run. It returns
// false, and writes nothing, only when both budgets read and each has at least half its limit left
// (2 x remaining >= limit). Otherwise it writes one line to out, naming cmd and why, and returns
// true: it fails closed, so a budget it could not read refuses as a low one does. A low budget's line
// gives its remaining, its limit and its reset, as HH:MM UTC and in RFC 3339; with both low, the
// sooner reset comes first. Nothing is kept between calls, and the reset is formatted from its epoch,
// so Check reads no clock.
func Check(host iface.CodeHost, out io.Writer, cmd string) bool {
	got, err := Read(host)
	if err != nil {
		budgetWrite(out, fmt.Sprintf("%s: GitHub's budget could not be read (%s). %s", cmd, err, budgetAgain(cmd, "")))
		return true
	}
	var lows, unread []budgetPart
	for _, one := range []budgetPart{{budgetGraphQL, got.GraphQL, got.GraphQLWhy}, {budgetREST, got.REST, got.RESTWhy}} {
		switch {
		case one.why != "":
			unread = append(unread, one)
		case 2*one.b.Remaining < one.b.Limit:
			lows = append(lows, one)
		}
	}
	if len(lows) == 0 && len(unread) == 0 {
		return false
	}
	budgetWrite(out, budgetRefusal(cmd, lows, unread))
	return true
}

// budgetRefusal is Check's line for the low budgets, the sooner reset first, then the ones it could
// not read. At least one of the two is non-empty.
func budgetRefusal(cmd string, lows, unread []budgetPart) string {
	slices.SortStableFunc(lows, func(a, b budgetPart) int { return cmp.Compare(a.b.Reset, b.b.Reset) })
	var parts []string
	for _, l := range lows {
		parts = append(parts, fmt.Sprintf("%s budget is under half, %d of %d left, and resets at %s (%s)",
			l.name, l.b.Remaining, l.b.Limit, budgetClock(l.b.Reset), budgetRFC3339(l.b.Reset)))
	}
	for _, u := range unread {
		parts = append(parts, fmt.Sprintf("%s budget could not be read (%s)", u.name, u.why))
	}
	after := ""
	if len(lows) > 0 {
		after = budgetClock(lows[len(lows)-1].b.Reset)
	}
	return fmt.Sprintf("%s: GitHub's %s. %s", cmd, strings.Join(parts, "; GitHub's "), budgetAgain(cmd, after))
}

// budgetAgain is the sentence that ends a refusal: cmd did not run, and when to run it again, after
// the clock time after, or once the budget can be read when after is "".
func budgetAgain(cmd, after string) string {
	if after == "" {
		return cmd + " did not run; run it again once `gh api rate_limit` answers."
	}
	return cmd + " did not run; run it again after " + after + "."
}

// budgetClock is the Unix time t as HH:MM UTC.
func budgetClock(t int64) string {
	return time.Unix(t, 0).UTC().Format(budgetClockLayout) + budgetClockZone
}

// budgetRFC3339 is the Unix time t in RFC 3339, in UTC.
func budgetRFC3339(t int64) string {
	return time.Unix(t, 0).UTC().Format(time.RFC3339)
}

// budgetWrite writes line and a newline to out. A write that fails changes nothing: Check's answer
// stands either way.
func budgetWrite(out io.Writer, line string) {
	_, _ = fmt.Fprintln(out, line)
}
