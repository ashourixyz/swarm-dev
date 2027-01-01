package ghrate

// The line swarm.sh ends a command with, once per budget and reset, when GitHub reads have left a spent
// budget for the other (docs/reference-models.md § Settings, gh_api). The gh shim moves them and says
// nothing, as its callers read its two streams together.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Notice is what the line is made from: the budget file, the mark of a spent GraphQL budget, whose Store
// and clock it uses, and the gh_api setting. Said is the file that keeps the reset last said for each
// budget, one `<form> <epoch>` line each.
type Notice struct {
	Budgets File
	Mark    SpentMark
	Mode    Mode
	Said    string
}

// Line is the line to print, "" for none, and keeps in Said that it was said. It is for a spent budget
// that Mode reads by, and never for ModeAuto's change to the budget with more room. host is asked for
// GraphQL's reset only when a new line would name a mark that may still be SpentHold's guess. A Said that
// cannot be written gives no line, as each command after it would say it again.
// ponytail: two commands that end at once may each say it; a lock if that ever matters.
func (n Notice) Line(ctx context.Context, host iface.CodeHost) string {
	from, to, reset := n.moved()
	said, others := n.said(from)
	if reset <= said { // no reset is 0, and so is none said
		return ""
	}
	if from == FormGraphQL && reset == n.Mark.Until() && reset <= n.Mark.now()+int64(SpentHold/time.Second) {
		if reset = n.Mark.Find(ctx, host); reset <= said {
			return ""
		}
	}
	if n.Mark.Store.WriteAtomic(n.Said, fmt.Appendf(nil, "%s%s %d\n", others, from, reset)) != nil {
		return ""
	}
	names := map[Form]string{FormGraphQL: "GraphQL", FormREST: "REST"}
	return fmt.Sprintf("GitHub's %s budget is spent until %s, so reads go by %s until then", names[from], UTC(reset), names[to])
}

// moved is the spent budget reads have left, the form they take and the reset they come back at, 0 when
// they have left none. GraphQL is spent while the mark is ahead or the budget file has it nearly spent,
// until the later of the two. With both spent every mode reads by REST, so ModeREST has left none.
func (n Notice) moved() (from, to Form, reset int64) {
	restLine, graphQLLine := n.Budgets.lines() // as written: the mark is weighed here
	rest, gql := formReading(restLine, n.Mark.now()), formReading(graphQLLine, n.Mark.now())
	graphQL := n.Mark.Until()
	if gql.spent() {
		graphQL = max(graphQL, gql.reset)
	}
	switch {
	case graphQL != 0 && n.Mode != ModeREST:
		return FormGraphQL, FormREST, graphQL
	case graphQL == 0 && rest.spent() && (n.Mode == ModeREST || n.Mode == ModeAuto):
		return FormREST, FormGraphQL, rest.reset
	}
	return "", "", 0
}

// said is the reset Said keeps for form, 0 for none, and the file's other lines.
func (n Notice) said(form Form) (reset int64, others string) {
	data, _ := n.Mark.Store.ReadFile(n.Said) // one that cannot be read has nothing said
	for line := range strings.Lines(string(data)) {
		if at, ok := strings.CutPrefix(line, string(form)+" "); ok {
			reset, _ = strconv.ParseInt(strings.TrimSpace(at), 10, 64)
			continue
		}
		others += line
	}
	return reset, others
}
