package merge

import (
	"encoding/json"
	"os"
	"testing"
)

// pyexportRecorded is testdata/pyexport.json, what python3 (the version the file names) gave for each
// case: for an int case, str(int(in)), or str() of the ValueError int(in) raised; for a dumps case,
// json.dumps(json.loads(in), sort_keys=True).
type pyexportRecorded struct {
	Int []struct {
		In    string `json:"in"`
		Want  string `json:"want"`
		Error string `json:"error"`
	} `json:"int"`
	Dumps []struct {
		In   string `json:"in"`
		Want string `json:"want"`
	} `json:"dumps"`
}

// pyexportSurrogateKey is the recorded dumps case whose key is the surrogate Python holds for the
// byte 0x80.
const pyexportSurrogateKey = `{"\udc80": 1, "\u00e9": 2}`

func pyexportLoad(t *testing.T) pyexportRecorded {
	t.Helper()
	b, err := os.ReadFile("testdata/pyexport.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec pyexportRecorded
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Int) == 0 || len(rec.Dumps) == 0 {
		t.Fatal("testdata/pyexport.json has no int or no dumps cases")
	}
	return rec
}

// If PyInt read only ASCII digits, took a doubled underscore, kept a sign on zero or worded its error
// other than Python's ValueError, it would read a version field other than int() does: this goes red.
func TestPyexportPyIntAsRecorded(t *testing.T) {
	for _, c := range pyexportLoad(t).Int {
		got, err := PyInt(c.In)
		switch {
		case c.Error != "" && (err == nil || err.Error() != c.Error):
			t.Errorf("PyInt(%q) = %q, %v; want the error %q", c.In, got, err, c.Error)
		case c.Error == "" && (err != nil || got != c.Want):
			t.Errorf("PyInt(%q) = %q, %v; want %q", c.In, got, err, c.Want)
		}
	}
}

// If SortedDumps sorted only the top level, kept a repeated key's first value, or wrote NaN, -0.0,
// 1.0 or true other than json.dumps does, two plugin.json texts would compare other than Python's
// json.dumps(sort_keys=True) texts do: this goes red.
func TestPyexportSortedDumpsAsRecorded(t *testing.T) {
	for _, c := range pyexportLoad(t).Dumps {
		v, err := Loads(c.In)
		if err != nil {
			t.Errorf("Loads(%q): %v", c.In, err)
			continue
		}
		if got := SortedDumps(v); got != c.Want {
			t.Errorf("SortedDumps(Loads(%q)) = %q; want %q", c.In, got, c.Want)
		}
	}
}

// If SortedDumps sorted keys by their bytes, a key holding a byte that is not UTF-8 would sort as
// that byte, not as the surrogate Dumps writes it as and Python holds: this goes red.
func TestPyexportSortedDumpsSortsARawByteAsItsSurrogate(t *testing.T) {
	want := ""
	for _, c := range pyexportLoad(t).Dumps {
		if c.In == pyexportSurrogateKey {
			want = c.Want
		}
	}
	if want == "" {
		t.Fatalf("testdata/pyexport.json has no dumps case %s", pyexportSurrogateKey)
	}
	o := &Object{}
	o.Set("\x80", Int("1"))
	o.Set("é", Int("2"))
	if got := SortedDumps(o); got != want {
		t.Errorf("SortedDumps({b'\\x80': 1, 'é': 2}) = %q; want %q", got, want)
	}
}
