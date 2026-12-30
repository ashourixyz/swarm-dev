package guard

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"sort"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Every want in testdata/suite.json is the Python's, recorded from hooks/merge-guard.sh's own program
// (its ASSIGNMENT, OPENERS, LEADS, at, unwrap, git_args and runs_suite, and os.path.basename), each
// command split into words by the hook's Shell parser, with the environment, pwd.getpwnam,
// pwd.getpwuid and os.path.isfile stubbed by the file's env, users, me and files. The PR shows the
// recording script. A folder the Python gives as None is "" here, as suite.go's readers give it.

// suiteData is testdata/suite.json.
type suiteData struct {
	Env        map[string]string `json:"env"`
	Users      map[string]string `json:"users"`
	Me         string            `json:"me"`
	Files      []string          `json:"files"`
	Openers    []string          `json:"openers"`
	Leads      []string          `json:"leads"`
	Assignment []struct {
		Word string `json:"word"`
		Want bool   `json:"want"`
	} `json:"assignment"`
	Basename []struct {
		Path string `json:"path"`
		Want string `json:"want"`
	} `json:"basename"`
	At []struct {
		D      string             `json:"d"`
		Path   string             `json:"path"`
		Env    map[string]*string `json:"env"`
		NoUser bool               `json:"no_user"`
		Want   string             `json:"want"`
	} `json:"at"`
	Unwrap []struct {
		D       string   `json:"d"`
		Command string   `json:"command"`
		Words   []string `json:"words"`
		Dir     string   `json:"dir"`
		K       int      `json:"k"`
	} `json:"unwrap"`
	GitArgs []struct {
		D       string   `json:"d"`
		Command string   `json:"command"`
		Words   []string `json:"words"`
		Dir     string   `json:"dir"`
		Rest    []string `json:"rest"`
		Opts    []string `json:"opts"`
	} `json:"git_args"`
	RunsSuite []struct {
		D       string   `json:"d"`
		Command string   `json:"command"`
		Words   []string `json:"words"`
		Want    bool     `json:"want"`
	} `json:"runs_suite"`
}

// suiteStore is the store runs asks: IsFile is true for the recorded files alone.
type suiteStore struct {
	iface.Store
	files []string
}

func (s suiteStore) IsFile(p string) bool { return slices.Contains(s.files, p) }

// suiteLoad reads testdata/suite.json.
func suiteLoad(t *testing.T) suiteData {
	t.Helper()
	b, err := os.ReadFile("testdata/suite.json")
	if err != nil {
		t.Fatal(err)
	}
	var data suiteData
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// suiteReaderFor is the reader over the recorded tables: the environment with env's changes (a nil
// value unsets the name) and the users, this user being none with noUser.
func suiteReaderFor(data suiteData, env map[string]*string, noUser bool) suiteReader {
	vars := maps.Clone(data.Env)
	for k, v := range env {
		if v == nil {
			delete(vars, k)
		} else {
			vars[k] = *v
		}
	}
	return suiteReader{
		Env: func(name string) (string, bool) { v, ok := vars[name]; return v, ok },
		UserHome: func(name string) (string, bool) {
			if name == "" && !noUser {
				name = data.Me
			}
			h, ok := data.Users[name]
			return h, ok
		},
		Store: suiteStore{files: data.Files},
	}
}

// suiteKeys is a set's names, sorted.
func suiteKeys(set map[string]bool) []string {
	var names []string
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// If a word set or ASSIGNMENT drifts from the Python's, or basename gives path.Base's answer ("gh" for
// "gh/"), a case goes red.
func TestSuiteWords(t *testing.T) {
	data := suiteLoad(t)
	if got := suiteKeys(suiteOpeners); !slices.Equal(got, data.Openers) {
		t.Errorf("suiteOpeners = %q, want %q", got, data.Openers)
	}
	if got := suiteKeys(suiteLeads); !slices.Equal(got, data.Leads) {
		t.Errorf("suiteLeads = %q, want %q", got, data.Leads)
	}
	for _, c := range data.Assignment {
		if got := suiteAssignment.MatchString(c.Word); got != c.Want {
			t.Errorf("suiteAssignment matches %q = %v, want %v", c.Word, got, c.Want)
		}
	}
	for _, c := range data.Basename {
		t.Run("basename "+c.Path, func(t *testing.T) {
			if got := suiteBase(c.Path); got != c.Want {
				t.Errorf("suiteBase(%q) = %q, want %q", c.Path, got, c.Want)
			}
		})
	}
}

// If at stops expanding ~user, ~ with HOME unset, or $VARs, keeps a path with a $ left, or loses
// normpath's two leading slashes, a case goes red.
func TestSuiteAt(t *testing.T) {
	data := suiteLoad(t)
	for _, c := range data.At {
		t.Run(c.D+" "+c.Path, func(t *testing.T) {
			if got := suiteReaderFor(data, c.Env, c.NoUser).at(c.D, c.Path); got != c.Want {
				t.Errorf("at(%q, %q) with env %v, no user %v = %q, want %q", c.D, c.Path, c.Env, c.NoUser, got, c.Want)
			}
		})
	}
}

// If unwrap stops reading past LEADS, a wrapper's options, timeout's duration or env's -C, a case goes
// red. Its index stops at len(words), where the Python's can pass it.
func TestSuiteUnwrap(t *testing.T) {
	data := suiteLoad(t)
	r := suiteReaderFor(data, nil, false)
	for _, c := range data.Unwrap {
		t.Run(c.D+" "+c.Command, func(t *testing.T) {
			d, k := r.unwrap(c.D, c.Words)
			if want := min(c.K, len(c.Words)); d != c.Dir || k != want {
				t.Errorf("unwrap(%q, %q) = %q, %d, want %q, %d", c.D, c.Words, d, k, c.Dir, want)
			}
		})
	}
}

// If git_args takes the next word only for -C and -c, or stops moving the folder through -C, a case
// goes red.
func TestSuiteGitArgs(t *testing.T) {
	data := suiteLoad(t)
	r := suiteReaderFor(data, nil, false)
	for _, c := range data.GitArgs {
		t.Run(c.D+" "+c.Command, func(t *testing.T) {
			d, rest, opts := r.gitArgs(c.D, c.Words)
			if d != c.Dir || !slices.Equal(rest, c.Rest) || !slices.Equal(opts, c.Opts) {
				t.Errorf("gitArgs(%q, %q) = %q, %q, %q, want %q, %q, %q", c.D, c.Words, d, rest, opts, c.Dir, c.Rest, c.Opts)
			}
		})
	}
}

// If runs_suite lets the first TESTS= win, stops following env's or make's -C, or reads timeout's
// duration as the command, a case goes red. The hook's old shell test's make test cases are among them.
func TestSuiteRunsSuite(t *testing.T) {
	data := suiteLoad(t)
	r := suiteReaderFor(data, nil, false)
	for _, c := range data.RunsSuite {
		t.Run(c.D+" "+c.Command, func(t *testing.T) {
			if got := r.runs(c.D, c.Words); got != c.Want {
				t.Errorf("runs(%q, %q) = %v, want %v", c.D, c.Words, got, c.Want)
			}
		})
	}
}
