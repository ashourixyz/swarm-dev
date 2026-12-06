package review

import "github.com/redscaresu/swarm-dev/internal/report"

// NameSlug is the one slug of slugs whose agent name is name: prefix and the slug together, as
// report.AgentName makes and cuts it, equal name read the same way. herdr holds a name cut at
// report.AgentNameMax characters, so a conductor of a long epic runs under the first 32 characters of
// conduct-<epic>, which this maps back to <epic>; a whole name maps to the slug it names, as before.
// An empty slug is skipped, and so is a repeat of one already seen. When no slug matches, or two
// different ones share the cut name, it gives "" and false: herdr's name then never says whose it is.
// bash's agent_name works per byte and AgentName per code point, which agree on a slug in [a-z0-9-].
func NameSlug(name, prefix string, slugs []string) (string, bool) {
	want := report.AgentName(name)
	hit := ""
	for _, s := range slugs {
		if s == "" || s == hit || report.AgentName(prefix+s) != want {
			continue
		}
		if hit != "" {
			return "", false
		}
		hit = s
	}
	return hit, hit != ""
}
