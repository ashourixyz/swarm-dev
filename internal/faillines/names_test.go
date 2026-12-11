package faillines

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// namesFile holds each case with the answer fail_lines' own Python gave. It was recorded once by a
// script that cut tests, kind, side_path, split and named out of bin/lib/reports.sh and ran them with
// python3 -I (Python 3.14.7; 3.9.6 gave the same answers). The PR that added it shows the run. This
// test starts no python3, so it outlives the Python.
const namesFile = "testdata/names.json"

// namesTest is a want's (kind, name) pair, as the Python's tuple.
type namesTest [2]any

// namesRecorded is namesFile's shape. A path of null is Python's None.
type namesRecorded struct {
	RecordedWith string `json:"recorded_with"`
	Diffs        []struct {
		Name  string `json:"name"`
		Diff  string `json:"diff"`
		Files []struct {
			Old     *string     `json:"old"`
			New     *string     `json:"new"`
			Lines   []string    `json:"lines"`
			Removed []namesTest `json:"removed"`
			Added   []namesTest `json:"added"`
		} `json:"files"`
	} `json:"diffs"`
	Named []struct {
		Name  string      `json:"name"`
		Path  string      `json:"path"`
		Side  string      `json:"side"`
		Lines []string    `json:"lines"`
		Want  []namesTest `json:"want"`
	} `json:"named"`
	Kind []struct {
		Path string `json:"path"`
		Want *int   `json:"want"`
	} `json:"kind"`
}

// namesLoad reads namesFile, failing on a key the shape does not name and on an empty table, either
// of which would let a case pass unchecked.
func namesLoad(t *testing.T) namesRecorded {
	t.Helper()
	data, err := os.ReadFile(namesFile)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r namesRecorded
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: %v", namesFile, err)
	}
	if r.RecordedWith == "" || len(r.Diffs) == 0 || len(r.Named) == 0 || len(r.Kind) == 0 {
		t.Fatalf("%s: a table is empty", namesFile)
	}
	return r
}

// namesWant is the recorded pairs as Tests, nil for none, as Named gives none.
func namesWant(t *testing.T, pairs []namesTest) []Test {
	t.Helper()
	var out []Test
	for _, p := range pairs {
		k, kok := p[0].(float64)
		n, nok := p[1].(string)
		if !kok || !nok {
			t.Fatalf("%s: a want is not a (kind, name) pair: %v", namesFile, p)
		}
		out = append(out, Test{int(k), n})
	}
	return out
}

// namesPath is a recorded path as Named takes it: "" for None, which has no kind either way.
func namesPath(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// namesShow is a recorded path as the Python prints it.
func namesShow(p *string) string {
	if p == nil {
		return "None"
	}
	return *p
}

// TestNamesSplit goes red if Split cuts a diff into other files, paths or lines than split() does:
// a/ and b/ kept, a trailing tab kept, /dev/null read as a path, a header line kept, a --- line in a
// hunk read as a path, or a line break Python's splitlines takes (or does not) handled otherwise.
func TestNamesSplit(t *testing.T) {
	for _, c := range namesLoad(t).Diffs {
		t.Run(c.Name, func(t *testing.T) {
			got := Split(c.Diff)
			if len(got) != len(c.Files) {
				t.Fatalf("Split gave %d files, want %d", len(got), len(c.Files))
			}
			for i, w := range c.Files {
				g := got[i]
				if namesShow(g.Old) != namesShow(w.Old) || namesShow(g.New) != namesShow(w.New) {
					t.Errorf("file %d: paths %q %q, want %q %q", i, namesShow(g.Old), namesShow(g.New), namesShow(w.Old), namesShow(w.New))
				}
				if len(g.Lines) != 0 || len(w.Lines) != 0 {
					if !reflect.DeepEqual(g.Lines, w.Lines) {
						t.Errorf("file %d: lines %q, want %q", i, g.Lines, w.Lines)
					}
				}
			}
		})
	}
}

// TestNamesKind goes red if Kind takes a path the Python's patterns do not, or misses one they take,
// such as a path that ends in a \n, before which Python's $ also matches.
func TestNamesKind(t *testing.T) {
	for _, c := range namesLoad(t).Kind {
		want := KindNone
		if c.Want != nil {
			want = *c.Want
		}
		if got := Kind(c.Path); got != want {
			t.Errorf("Kind(%q) = %d, want %d", c.Path, got, want)
		}
	}
}

// TestNamesNamed goes red if Named finds other tests than named() does: TestMainX dropped with
// TestMain, a heredoc opened by 1<<3 or <<<, \w or \s taken as ASCII, the JS name closed by the
// first quote kind in place of the one that opened it, or the lazy prefix tried at one place only.
// Each diff's files are read on both sides, as fail_lines reads them.
func TestNamesNamed(t *testing.T) {
	r := namesLoad(t)
	for _, c := range r.Named {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Side) != 1 {
				t.Fatalf("side %q is not one character", c.Side)
			}
			got, want := Named(c.Path, c.Lines, c.Side[0]), namesWant(t, c.Want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Named(%q, %c) = %+v, want %+v", c.Path, c.Side[0], got, want)
			}
		})
	}
	for _, c := range r.Diffs {
		t.Run(c.Name, func(t *testing.T) {
			for i, f := range c.Files {
				if got, want := Named(namesPath(f.Old), f.Lines, '-'), namesWant(t, f.Removed); !reflect.DeepEqual(got, want) {
					t.Errorf("file %d removed: %+v, want %+v", i, got, want)
				}
				if got, want := Named(namesPath(f.New), f.Lines, '+'), namesWant(t, f.Added); !reflect.DeepEqual(got, want) {
					t.Errorf("file %d added: %+v, want %+v", i, got, want)
				}
			}
		})
	}
}
