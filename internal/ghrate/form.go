package ghrate

// Which form a read takes, GraphQL or REST: the gh_api setting's rule over .swarm/gh-rate's two lines and
// the mark of a spent GraphQL budget beside it (docs/reference-models.md § Settings).

import (
	"fmt"
	"path/filepath"
	"time"
)

// Mode is the gh_api setting. Any other value, "" included, is ModeGraphQL.
type Mode string

const (
	ModeAuto    Mode = "auto"    // the budget with more room, by formMargin
	ModeGraphQL Mode = "graphql" // GraphQL, and REST once GraphQL is nearly spent
	ModeREST    Mode = "rest"    // REST, and GraphQL once REST is nearly spent
)

// Form is how a read is made: by GraphQL or by REST.
type Form string

const (
	FormGraphQL Form = "graphql"
	FormREST    Form = "rest"
)

// formMargin is how many points of its limit a budget must be above the other for ModeAuto to change to
// its form, so close shares do not flip a loop from one poll to the next.
const formMargin = 10

// formMarkName is the mark of a spent GraphQL budget (limited.go), in the budget file's folder.
const formMarkName = "gh-graphql-spent"

// formWhole is the limit of a budget the file has no line for, which counts as full whatever its size.
const formWhole = 1

// formBudgets is the file's two budgets at one time.
type formBudgets struct {
	rest, gql ghrateReading
	now       int64
}

// Form is the form the next read takes under mode at now, an epoch second, when the one before took
// last. A single read has no last: it passes "", which is FormGraphQL.
func (f File) Form(mode Mode, last Form, now int64) Form {
	return f.budgets(now).next(mode, last)
}

// Mark is the mark of a spent GraphQL budget beside the file, at now, an epoch second.
func (f File) Mark(now int64) SpentMark {
	return SpentMark{Store: f.Store, Path: filepath.Join(filepath.Dir(f.Path), formMarkName),
		Now: func() time.Time { return time.Unix(now, 0) }}
}

// budgets reads the file's budgets at now. Until the mark's time GraphQL's has none left, whatever its
// line says: GitHub can show room in one GraphQL counter while another refuses every call.
func (f File) budgets(now int64) formBudgets {
	rest, gql := f.lines()
	b := formBudgets{rest: formReading(rest, now), gql: formReading(gql, now), now: now}
	if until := f.Mark(now).Until(); until != 0 {
		b.gql.left, b.gql.reset = 0, until
	}
	return b
}

// formReading is line's budget at now, and a full one when line is missing, does not parse, has no limit
// or names a reset that has passed.
func formReading(line string, now int64) ghrateReading {
	r, ok := ghrateParse(line)
	if !ok || r.limit == 0 || now >= r.reset {
		return ghrateReading{left: formWhole, limit: formWhole}
	}
	return r
}

// said is what r has left, in unit, as a person reads it. A budget the mark alone calls spent has no limit
// to name.
func (r ghrateReading) said(unit string) string {
	if r.limit == formWhole {
		return "no " + unit
	}
	return fmt.Sprintf("%d of %d %s", r.left, r.limit, unit)
}

// under reports whether r has under percent of its limit left.
func (r ghrateReading) under(percent int64) bool { return r.left*100 < percent*r.limit }

// spent reports whether r is nearly spent: under ghrateStopPercent.
func (r ghrateReading) spent() bool { return r.under(ghrateStopPercent) }

// of is the budget reads of form spend.
func (b formBudgets) of(form Form) ghrateReading {
	if form == FormREST {
		return b.rest
	}
	return b.gql
}

// next is the rule. A nearly spent budget comes first: GraphQL's reads by REST, even when REST's is spent
// too, and REST's alone by GraphQL. Then ModeREST is REST, and ModeAuto keeps last unless the other budget
// is ahead of its own. Everything else is GraphQL.
func (b formBudgets) next(mode Mode, last Form) Form {
	switch {
	case b.gql.spent():
		return FormREST
	case b.rest.spent():
		return FormGraphQL
	case mode == ModeREST:
		return FormREST
	case mode == ModeAuto && last == FormREST && !b.gql.ahead(b.rest):
		return FormREST
	case mode == ModeAuto && last != FormREST && b.rest.ahead(b.gql):
		return FormREST
	}
	return FormGraphQL
}

// ahead reports whether r's share of its limit is at least formMargin points above other's. Its products
// are floats: exact for GitHub's limits, and no overflow on a line of 12-digit numbers.
func (r ghrateReading) ahead(other ghrateReading) bool {
	rl, rm, ol, om := float64(r.left), float64(r.limit), float64(other.left), float64(other.limit)
	return 100*(rl*om-ol*rm) >= formMargin*rm*om
}

// formPreferred is the form mode reads by while neither budget is nearly spent and neither is ahead.
func formPreferred(mode Mode, last Form) Form {
	if mode == ModeREST || (mode == ModeAuto && last == FormREST) {
		return FormREST
	}
	return FormGraphQL
}
