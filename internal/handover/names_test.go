package handover

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// namesFile holds each case with the answer handover.py's own function gave. It was recorded once
// by a script that imported bin/lib/handover.py with python3 -I (Python 3.14.7; 3.9.6 gave the same
// answers). The PR that added it shows the run. This test starts no python3, so it outlives the .py.
// Bytes (Scrub's data) are written as latin-1 text, one code point per byte.
const namesFile = "testdata/names.json"

// recorded is namesFile's shape. A want of null is Python's None.
type recorded struct {
	RecordedWith string `json:"recorded_with"`
	Constants    struct {
		SlugSuffixes  []string          `json:"SLUG_SUFFIXES"`
		SessionsDir   string            `json:"SESSIONS_DIR"`
		StateDir      string            `json:"STATE_DIR"`
		Local         map[string]string `json:"LOCAL"`
		AgentsTSV     string            `json:"AGENTS_TSV"`
		SessionColumn int               `json:"SESSION_COLUMN"`
		NoSession     string            `json:"NO_SESSION"`
	} `json:"constants"`
	Known  []string `json:"known"`
	Search []struct {
		Name    string   `json:"name"`
		Matches []string `json:"matches"`
	} `json:"search"`
	CredentialNamed []struct {
		Name string `json:"name"`
		Want bool   `json:"want"`
	} `json:"credential_named"`
	LocalWhy []struct {
		Rel  string  `json:"rel"`
		Name string  `json:"name"`
		Want *string `json:"want"`
	} `json:"local_why"`
	Scrub []struct {
		Data   string `json:"data"`
		Agents bool   `json:"agents"`
		Want   string `json:"want"`
	} `json:"scrub"`
	PaneRecord []struct {
		Line string  `json:"line"`
		Want *string `json:"want"`
	} `json:"pane_record"`
	Readable []struct {
		Kind string  `json:"kind"`
		Name string  `json:"name"`
		Want *string `json:"want"`
	} `json:"readable"`
}

// load reads namesFile, failing on a key the shape does not name and on an empty table, either of
// which would let a case pass unchecked.
func load(t *testing.T) recorded {
	t.Helper()
	data, err := os.ReadFile(namesFile)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r recorded
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: %v", namesFile, err)
	}
	sizes := []int{len(r.Known), len(r.Search), len(r.CredentialNamed), len(r.LocalWhy), len(r.Scrub),
		len(r.PaneRecord), len(r.Readable)}
	if slices.Contains(sizes, 0) {
		t.Fatalf("%s has an empty table: sizes %v", namesFile, sizes)
	}
	return r
}

// known is the recording's known slugs as a Slugs.
func (r recorded) known() Slugs {
	k := Slugs{}
	for _, s := range r.Known {
		k[s] = true
	}
	return k
}

// none is a recorded want with Python's None as "", which every Go rule here returns for it.
func none(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// latin1 turns recorded latin-1 text back into its bytes.
func latin1(t *testing.T, s string) []byte {
	t.Helper()
	var b []byte
	for _, r := range s {
		if r > 0xff {
			t.Fatalf("%q is not latin-1 text", s)
		}
		b = append(b, byte(r))
	}
	return b
}

func TestConstantsAreHandoverPys(t *testing.T) {
	c := load(t).Constants
	if !slices.Equal(SlugSuffixes, c.SlugSuffixes) || SessionsDir != c.SessionsDir || StateDir != c.StateDir ||
		AgentsTSV != c.AgentsTSV || SessionColumn != c.SessionColumn || string(NoSession) != c.NoSession {
		t.Errorf("a constant differs from handover.py's: %+v", c)
	}
	if !maps.Equal(Local, c.Local) {
		t.Errorf("Local = %q, handover.py's LOCAL = %q", Local, c.Local)
	}
}

// patterns are the name patterns, in the order the recording lists a name's matches.
var patterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"CREDENTIAL_WORD", CredentialWord}, {"CREDENTIAL_FILE", CredentialFile}, {"SESSION_LOG", SessionLog},
	{"LOCK", Lock}, {"PID_FILE", PidFile},
}

func TestPatternsMatchAsPythonsSearch(t *testing.T) {
	for _, c := range load(t).Search {
		got := []string{}
		for _, p := range patterns {
			if p.re.MatchString(c.Name) {
				got = append(got, p.name)
			}
		}
		if !slices.Equal(got, c.Matches) {
			t.Errorf("%q matches %v, handover.py's patterns %v", c.Name, got, c.Matches)
		}
	}
}

func TestCredentialNamed(t *testing.T) {
	r := load(t)
	known := r.known()
	for _, c := range r.CredentialNamed {
		if got := known.CredentialNamed(c.Name); got != c.Want {
			t.Errorf("CredentialNamed(%q) = %v, handover.py %v (known %q)", c.Name, got, c.Want, r.Known)
		}
	}
}

func TestLocalWhy(t *testing.T) {
	for _, c := range load(t).LocalWhy {
		if got := LocalWhy(c.Rel, c.Name); got != none(c.Want) {
			t.Errorf("LocalWhy(%q, %q) = %q, handover.py %q", c.Rel, c.Name, got, none(c.Want))
		}
	}
}

func TestScrub(t *testing.T) {
	for _, c := range load(t).Scrub {
		if got, want := Scrub(latin1(t, c.Data), c.Agents), latin1(t, c.Want); !bytes.Equal(got, want) {
			t.Errorf("Scrub(%q, %v) = %q, handover.py %q", c.Data, c.Agents, got, want)
		}
	}
}

func TestPaneRecord(t *testing.T) {
	for _, c := range load(t).PaneRecord {
		m := PaneRecord.FindStringSubmatch(c.Line)
		if (m == nil) != (c.Want == nil) || (m != nil && m[1] != *c.Want) {
			t.Errorf("PaneRecord on %q = %q, handover.py's group 1 %q (null is no match)", c.Line, m, none(c.Want))
		}
	}
}

// askingStore is the store adapter, noting each path Readable asks it about.
type askingStore struct {
	iface.Store
	asked []string
}

func (s *askingStore) Lstat(p string) (fs.FileInfo, error) {
	s.asked = append(s.asked, p)
	return s.Store.Lstat(p)
}

func (s *askingStore) IsFile(p string) bool {
	s.asked = append(s.asked, p)
	return s.Store.IsFile(p)
}

// makeEntry makes name in root as the recording script made it for kind, and returns its path.
func makeEntry(t *testing.T, root, kind, name string) string {
	t.Helper()
	p := filepath.Join(root, name)
	var err error
	switch kind {
	case "file":
		err = os.WriteFile(p, nil, 0o600)
	case "dir":
		err = os.Mkdir(p, 0o700)
	case "symlink-file":
		if err = os.WriteFile(filepath.Join(root, "target-file"), nil, 0o600); err == nil {
			err = os.Symlink("target-file", p)
		}
	case "symlink-dir":
		if err = os.Mkdir(filepath.Join(root, "target-dir"), 0o700); err == nil {
			err = os.Symlink("target-dir", p)
		}
	case "symlink-missing":
		err = os.Symlink("no-such-target", p)
	case "missing":
	default:
		t.Fatalf("no such kind %q in %s", kind, namesFile)
	}
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A credential's name is judged before the store is asked anything, so no file named like one is
// stat'ed, let alone opened.
func TestReadable(t *testing.T) {
	r := load(t)
	known := r.known()
	for _, c := range r.Readable {
		p := makeEntry(t, t.TempDir(), c.Kind, c.Name)
		st := &askingStore{Store: store.Files{}}
		if got := known.Readable(st, p, c.Name); got != none(c.Want) {
			t.Errorf("Readable on a %s named %q = %q, handover.py %q", c.Kind, c.Name, got, none(c.Want))
		}
		if none(c.Want) == whyCredential && len(st.asked) > 0 {
			t.Errorf("Readable asked the store about %q before turning down its credential name", st.asked)
		}
	}
}
