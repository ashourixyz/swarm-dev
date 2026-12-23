// Package ladder holds the rules of the escalation ladder that bash's lifecycle.sh ran.
package ladder

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// The agents.tsv fields BuilderModel reads, counted from 0: record_agent writes date, role, name, kind,
// model, effort and session.
const (
	builderNameField  = 2
	builderModelField = 4
)

// BuilderModel is bash's builder_model: the model on the newest line of agents (agents.tsv's text)
// whose name field is slug's agent name, cut at limit bytes as agentnames.Cut does, or "" with no such
// line. The newest line wins even when its model is empty. As the awk did, a line's fields are split
// on each tab, and a field past the line's end is empty.
func BuilderModel(agents, slug string, limit int) string {
	name := agentnames.Cut(slug, limit)
	model := ""
	for line := range strings.Lines(agents) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if field(f, builderNameField) == name {
			model = field(f, builderModelField)
		}
	}
	return model
}

// field is field i of f, or "" past its end.
func field(f []string, i int) string {
	if i >= len(f) {
		return ""
	}
	return f[i]
}
