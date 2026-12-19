package agentnames

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// fieldsDir holds the agents.tsv and board bash's agent_fields read when recorded.tsv was recorded.
const fieldsDir = "testdata/fields"

// fieldsRoles is the BUILDER_ROLES the recording ran with.
const fieldsRoles = "code code-opus code-sonnet code-risky escalate verify"

// fieldsBacklogName is conductor_name backlog in the recording, and fieldsNoBacklog marks a row
// recorded with it failing.
const (
	fieldsBacklogName = "conduct-backlog-proj-abc123"
	fieldsNoBacklog   = "nob"
)

// fieldsEmpty stands for an empty column in recorded.tsv.
const fieldsEmpty = "~"

// TestFieldsRecorded holds Fields to bash's agent_fields, row by row from testdata/fields/recorded.tsv:
// a builder, a review agent, a conductor, the backlog conductor (none of its slug), an s-prefixed slug
// either way, a -done name under the limit and one at it (no role read), a 32-character name whole and
// cut, a slug given, and no agent.
func TestFieldsRecorded(t *testing.T) {
	data, err := os.ReadFile(fieldsDir + "/recorded.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		c := strings.Split(line, "\t")
		if len(c) != 5 {
			t.Fatalf("recorded.tsv line %q has %d columns, want 5", line, len(c))
		}
		for i := range 4 {
			if c[i] == fieldsEmpty {
				c[i] = ""
			}
		}
		d := FieldsDeps{Store: store.Files{}, Agents: fieldsDir + "/agents.tsv", Stories: fieldsDir + "/board/stories",
			Roles: fieldsRoles, Backlog: fieldsBacklogName, Max: 32}
		if c[3] == fieldsNoBacklog {
			d.Backlog = ""
		}
		if got := d.Fields(c[0], c[1], c[2] != ""); got != c[4] {
			t.Errorf("Fields(%q, %q, whole %v, backlog %q) = %q, bash printed %q", c[0], c[1], c[2] != "", d.Backlog, got, c[4])
		}
		rows++
	}
	if rows == 0 {
		t.Fatal("recorded.tsv holds no rows")
	}
}
