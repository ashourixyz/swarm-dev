package ghrate

// The file's REST line, as the gh shim writes it from the reply headers of a conditional read or of a
// read's REST form (cmd/ghshim/shim), and the bash shim's keep_rate (v0.48.11's bin/gh-shim/gh) did before it.

import "strings"

// RESTHeaders are a reply's X-RateLimit- headers as gh -i printed them: Remaining, Limit, Reset and
// Resource, each "" when the reply had none.
type RESTHeaders struct {
	Remaining, Limit, Reset, Resource string
}

// KeepREST is keep_rate: with the file named (the shim's rate variable set) and no signal caught
// while gh ran (signal ""), it writes h's budget as the file's first line, `<remaining> <limit>
// <reset>`, keeping the GraphQL line after it, through the temp file KeepGraphQL's write renames over
// the old one.
// Each number must be 1 to ghrateDigitsMax digits and nothing else, and the resource core's or none
// named; else it writes nothing. A file that already holds that line is left as it is, so an
// unchanged poll writes nothing. A bare `graphql ` line, which no writer makes, is dropped where
// keep_rate kept it. Best effort: a write that fails only leaves the loops at their last
// reading.
func (f File) KeepREST(h RESTHeaders, signal string) {
	if f.Path == "" || signal != "" {
		return
	}
	if !restWhole(h.Remaining) || !restWhole(h.Limit) || !restWhole(h.Reset) {
		return
	}
	if h.Resource != "" && h.Resource != budgetKeyREST {
		return
	}
	line := h.Remaining + " " + h.Limit + " " + h.Reset
	rest, gql := f.lines()
	if rest == line {
		return
	}
	data := line + "\n"
	if gql != "" {
		data += ghrateGraphQLWord + gql + "\n"
	}
	_ = f.Store.WriteAtomic(f.Path, []byte(data))
}

// restWhole is RATE_RE: s is 1 to ghrateDigitsMax ASCII digits.
func restWhole(s string) bool {
	return s != "" && len(s) <= ghrateDigitsMax && strings.Trim(s, "0123456789") == ""
}
