package waitagent

import "strings"

// builderSep is agents.tsv's field separator; builderRoleField and builderNameField are where a
// line holds the agent's role and its name, counted from 0 (awk's $2 and $3).
const (
	builderSep       = "\t"
	builderRoleField = 1
	builderNameField = 2
)

// IsBuilder is bash's is_builder <name>: whether the role on the newest line of agents (agents.tsv's
// text) whose name field is name is one of roles, BUILDER_ROLES' space-separated words. With no line
// for name, or an empty role on its newest one, it is false. As the awk did, a line's fields are
// split on each tab, and a field past the line's end is empty.
func IsBuilder(agents, name, roles string) bool {
	role := builderRole(agents, name)
	return role != "" && strings.Contains(" "+roles+" ", " "+role+" ")
}

// builderRole is the role on the newest line of agents whose name field is name, "" with none.
func builderRole(agents, name string) string {
	role := ""
	for line := range strings.Lines(agents) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), builderSep)
		if builderField(f, builderNameField) == name {
			role = builderField(f, builderRoleField)
		}
	}
	return role
}

// builderField is field i of f, or "" past its end.
func builderField(f []string, i int) string {
	if i >= len(f) {
		return ""
	}
	return f[i]
}
