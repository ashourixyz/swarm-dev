// Package rules reads agent_status where no entry lists it. TestAgentStatusFixtures names its
// lines, so keep them where they are.
package rules

// key is a package-level constant.
const key = "agent_status"

// other reads it in a function no entry lists.
func other(a map[string]any) any {
	return a["agent_status"]
}

// herdrState has a listed name, in a package its entry does not name.
func herdrState(a map[string]any) any {
	return a[`agent_status`]
}

type lister struct{}

// statusOf is a method, lister.statusOf, which no entry lists.
func (l *lister) statusOf(a map[string]any) any { return a["agent_status"] }

// joined reads it through a + of strings.
func joined(a map[string]any) any {
	k := ("agent_" + "status")
	return a[k]
}

// later reads it in a function literal.
func later() func(map[string]any) any {
	return func(a map[string]any) any { return a["agent_status"] }
}
