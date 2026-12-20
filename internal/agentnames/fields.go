// This file holds agent_fields' rule (bin/lib/agents.sh runs it as _agent-fields): the slug= and role= fields an incident, reap or
// pane-closed line on an agent carries.

package agentnames

import (
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fieldsNone is the name agent_fields reads as no agent, beside "".
const fieldsNone = "-"

// The prefixes whose rest is a slug or an epic, and the role each must have, or none.
const (
	fieldsReview      = "review-"
	fieldsReviewRole  = "review"
	fieldsConduct     = "conduct-"
	fieldsConductRole = "conduct"
	fieldsBacklog     = "conduct-backlog-"
)

// fieldsDoneSuffix starts the suffix retire_agent gives a name, and fieldsDone matches a name that ends
// in it: -done<N>.
const fieldsDoneSuffix = "-done"

var fieldsDone = regexp.MustCompile(`-done[0-9]*$`)

// fieldsForm is a name already in Cut's form, which agent_fields reads as it is, before its cut.
var fieldsForm = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// The columns of an agents.tsv line agent_fields reads: the role, and the agent's name.
const (
	fieldsRoleCol = 1
	fieldsNameCol = 2
)

// FieldsDeps is what Fields reads: Agents is AGENTS_LOG, Stories the board's stories folder, Roles
// BUILDER_ROLES as bash holds it (blank-separated), Backlog the backlog conductor's name (conductor_name
// backlog, "" when that failed) and Max AGENT_NAME_MAX.
type FieldsDeps struct {
	Store           iface.Store
	Agents, Stories string
	Roles, Backlog  string
	Max             int
}

// Fields is agent_fields <name> [slug] [whole]: "slug=<slug> role=<role>", a field it cannot know left
// out. name "" or "-" is no agent, and gives only slug. The role is agents.tsv's on the last line under
// name as Cut gives it; a name with none that ends in -done<N> and is shorter than Max reads the name
// before the suffix, when that has a line. slug, when given, is the slug; else it comes from the name
// (fromName), only when the name is shorter than Max, since a name that long may be cut, or whole says
// it is known whole.
func (d FieldsDeps) Fields(name, slug string, whole bool) string {
	role := ""
	if name == fieldsNone {
		name = ""
	}
	if name != "" {
		key := Cut(name, d.Max)
		if fieldsForm.MatchString(name) {
			key = name[:min(len(name), max(d.Max, 0))]
		} else {
			name = key
		}
		role = d.role(key)
		if role == "" && fieldsDone.MatchString(name) && len(name) < d.Max {
			before := name[:strings.LastIndex(name, fieldsDoneSuffix)]
			if r := d.role(before); r != "" {
				role, name = r, before
			}
		}
		if slug == "" && (len(name) < d.Max || whole) {
			slug = d.fromName(name, role)
		}
	}
	var out []string
	if slug != "" {
		out = append(out, "slug="+slug)
	}
	if role != "" {
		out = append(out, "role="+role)
	}
	return strings.Join(out, " ")
}

// fromName is the slug name stands for with role its role: a builder's name is its slug, but for an s
// before a character that is not a letter, which Cut adds before a slug that starts with none, where the
// board must hold exactly one of the two stories; a review-<slug> or conduct-<epic> of that role, or
// none, gives its rest, but for the backlog's conductor. Any other name gives "".
func (d FieldsDeps) fromName(name, role string) string {
	builder := role != "" && strings.Contains(" "+d.Roles+" ", " "+role+" ")
	switch {
	case len(name) > 1 && name[0] == lead && (name[1] < 'a' || name[1] > 'z') && (builder || role == ""):
		with, without := d.story(name), d.story(name[1:])
		if with && !without {
			return name
		}
		if without && !with {
			return name[1:]
		}
	case builder || role == "" && d.story(name):
		return name
	case len(name) > len(fieldsReview) && strings.HasPrefix(name, fieldsReview) && (role == "" || role == fieldsReviewRole):
		return name[len(fieldsReview):]
	case len(name) > len(fieldsConduct) && strings.HasPrefix(name, fieldsConduct) && (role == "" || role == fieldsConductRole):
		if name == d.Backlog || d.Backlog == "" && strings.HasPrefix(name, fieldsBacklog) {
			return ""
		}
		return name[len(fieldsConduct):]
	}
	return ""
}

// story reports whether the board holds the story slug.
func (d FieldsDeps) story(slug string) bool {
	return d.Store.IsFile(d.Stories + "/" + slug + ".md")
}

// role is agents.tsv's role on the last line whose name is name, or "" when none has it or the log
// cannot be read.
func (d FieldsDeps) role(name string) string {
	data, err := d.Store.ReadFile(d.Agents)
	if err != nil {
		return ""
	}
	role := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) > fieldsNameCol && cols[fieldsNameCol] == name {
			role = cols[fieldsRoleCol]
		}
	}
	return role
}
