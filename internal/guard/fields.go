package guard

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fieldsNameMax is the hook's NAME_MAX, swarm.sh's AGENT_NAME_MAX: agent_name cuts an agent's name to
// this many characters. It is the guard's own copy, as a protected package may not import
// internal/agentnames; tests/merge_guard_test.sh's CUT case keeps it from drifting.
const fieldsNameMax = 32

// fieldsBuilderRoles is the hook's BUILDER_ROLES, swarm.sh's: the roles that keep an agent's whole
// name as its slug.
var fieldsBuilderRoles = map[string]bool{
	"code": true, "code-risky": true, "code-sonnet": true, "docs": true, "chore": true, "escalate": true, "verify": true,
}

// fieldsAgents is the agents.tsv under the main checkout, as agent_fields joins it.
var fieldsAgents = filepath.Join(".swarm", "agents.tsv")

// The agents.tsv columns agent_fields reads: the role, and the agent's name.
const (
	fieldsRoleCol = 1
	fieldsNameCol = 2
)

// The prefixes whose rest is a slug or an epic for an agent of that role, or of none, and the backlog
// conductor's prefix, whose name gives none.
const (
	fieldsReview  = "review"
	fieldsConduct = "conduct"
	fieldsBacklog = "conduct-backlog-"
)

// fieldsNewlines makes CRLF and a lone CR a LF, as Python's universal newlines read agents.tsv.
var fieldsNewlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// AgentSlug is the hook's agent_slug: the story an agent's name stands for, by agents.sh's
// agent_fields rule as far as the hook can follow it without the board, or "" for none. role is the
// name's agents.tsv role, "" when no line names it or the file was unread, which agent_slug reads
// alike. A name of fieldsNameMax characters or more (it may have been cut) gives none, and so does s
// then a byte that is not a-z, which only the board can settle. A building role keeps the whole name.
// Otherwise review-<rest> gives <rest> and conduct-<rest> <rest> when the role is review or conduct
// or "", the rest not empty and with no LF (Python's .+), and the backlog's conductor
// (conduct-backlog-...) gives none. With no role any other name is the slug, as a builder's is; with
// any other role it is none. The length is counted in characters, each byte that is not UTF-8 one, as
// Python counts a name it read with surrogateescape.
func AgentSlug(name, role string) string {
	if utf8.RuneCountInString(name) >= fieldsNameMax || len(name) > 1 && name[0] == 's' && (name[1] < 'a' || name[1] > 'z') {
		return ""
	}
	if fieldsBuilderRoles[role] {
		return name
	}
	if strings.HasPrefix(name, fieldsBacklog) {
		return ""
	}
	for _, kind := range []string{fieldsReview, fieldsConduct} {
		rest, ok := strings.CutPrefix(name, kind+"-")
		if ok && rest != "" && !strings.Contains(rest, "\n") && (role == kind || role == "") {
			return rest
		}
	}
	if role != "" {
		return ""
	}
	return name
}

// AgentFields is the hook's agent_fields for name, the agent's name from its environment, which the caller passes:
// nothing for "" (the lead's session), else slug= when AgentSlug gives one and role= whenever
// fieldsRole read the role, in that order. A field is given as it is, an empty role= too; the caller
// keeps the ones FIELD takes.
func AgentFields(s iface.Store, dir, name string) []string {
	if name == "" {
		return nil
	}
	role, read := fieldsRole(s, dir, name)
	var out []string
	if slug := AgentSlug(name, role); slug != "" {
		out = append(out, "slug="+slug)
	}
	if read {
		out = append(out, "role="+role)
	}
	return out
}

// fieldsRole is name's role in dir's agents.tsv, read through s: column 2 of the newest line whose
// column 3 is name, "" when no line names it, and false, unread, when the file cannot be read or is
// not UTF-8, as the hook's open(encoding="utf-8") raises. Its lines end at LF, CRLF or a lone CR.
func fieldsRole(s iface.Store, dir, name string) (string, bool) {
	data, err := s.ReadFile(filepath.Join(dir, fieldsAgents))
	if err != nil || !utf8.Valid(data) {
		return "", false
	}
	role := ""
	for line := range strings.SplitSeq(fieldsNewlines.Replace(string(data)), "\n") {
		c := strings.Split(line, "\t")
		if len(c) > fieldsNameCol && c[fieldsNameCol] == name {
			role = c[fieldsRoleCol]
		}
	}
	return role, true
}
