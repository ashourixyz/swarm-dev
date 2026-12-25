package guard

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fieldsCase is one case of testdata/fields.json, recorded from the hook's own agent_fields (python3
// 3.9.6) with each agent case of tests/merge_guard_test.sh and the edges around them: SWARM_AGENT's
// name, agents.tsv's bytes as latin-1 (one character a byte, so bytes that are not UTF-8 survive the
// JSON) or null for no file, whether the file was chmod 000, and the fields agent_fields gave.
type fieldsCase struct {
	Case       string   `json:"case"`
	Name       string   `json:"name"`
	TSV        *string  `json:"tsv"`
	Unreadable bool     `json:"unreadable"`
	Want       []string `json:"want"`
}

// fieldsDir is the main checkout every case's agents.tsv is under.
const fieldsDir = "/p"

// fieldsStore holds one case's agents.tsv under fieldsDir: its bytes, or err for a file that cannot
// be read. A read of any other path fails with fs.ErrNotExist; it has no other method.
type fieldsStore struct {
	iface.Store
	tsv []byte
	err error
}

func (s fieldsStore) ReadFile(path string) ([]byte, error) {
	if path != filepath.Join(fieldsDir, ".swarm", "agents.tsv") {
		return nil, fs.ErrNotExist
	}
	return s.tsv, s.err
}

// fieldsBytes is a recorded latin-1 text as the bytes it stands for.
func fieldsBytes(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return b
}

// fieldsStoreFor is the store a case reads.
func fieldsStoreFor(c fieldsCase) fieldsStore {
	switch {
	case c.TSV == nil:
		return fieldsStore{err: fs.ErrNotExist}
	case c.Unreadable:
		return fieldsStore{err: fs.ErrPermission}
	}
	return fieldsStore{tsv: fieldsBytes(*c.TSV)}
}

// If AgentFields read agents.tsv for the lead, kept a NAME_MAX-character name's slug, counted a name
// in bytes, took the first line naming the agent in place of the newest, split lines at LF alone, gave
// role= from a file that is not UTF-8, or read a role's prefix other than agent_slug does, the case
// for it goes red: each want is the Python's.
func TestFieldsAsRecorded(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "fields.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []fieldsCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("testdata/fields.json has no cases")
	}
	for _, c := range cases {
		if got := AgentFields(fieldsStoreFor(c), fieldsDir, c.Name); !slices.Equal(got, c.Want) {
			t.Errorf("%s: AgentFields(%q) = %q, want %q", c.Case, c.Name, got, c.Want)
		}
	}
}
