package ghrate

import (
	"os"
	"testing"
)

// KeepREST leaves the file as bash's keep_rate (bin/gh-shim/gh) left it from each fixture under
// testdata/rate, with the same headers and signal; each after is what bash's run recorded, and
// wrote whether it rewrote the file. If someone drops the graphql line, writes a line the file
// already holds, takes a resource but core's, or writes after a signal, a row goes red.
func TestRestKeepREST(t *testing.T) {
	const gql = "graphql 10 5000 1700000300\n"
	cases := []struct {
		name, fixture string
		h             RESTHeaders
		signal        string
		unset         bool // the shim's rate variable unset: the File has no path
		after         string
		wrote         bool
	}{
		{name: "missing", fixture: ghrateTestNone, h: RESTHeaders{"4990", "5000", "1700000300", "core"}, after: "4990 5000 1700000300\n", wrote: true},
		{name: "rest-only", fixture: "rest-only", h: RESTHeaders{"4990", "5000", "1700000300", ""}, after: "4990 5000 1700000300\n", wrote: true},
		{name: "rest-and-gql", fixture: "rest-and-gql", h: RESTHeaders{"4990", "5000", "1700000300", "core"}, after: "4990 5000 1700000300\n" + gql, wrote: true},
		{name: "gql-only", fixture: "gql-only", h: RESTHeaders{"4990", "5000", "1700000300", ""}, after: "4990 5000 1700000300\n" + gql, wrote: true},
		{name: "gql-first", fixture: "gql-first", h: RESTHeaders{"4990", "5000", "1700000300", ""}, after: "4990 5000 1700000300\n" + gql, wrote: true},
		{name: "same", fixture: "rest-only", h: RESTHeaders{"4000", "5000", "1700000600", "core"}, after: "4000 5000 1700000600\n"},
		{name: "same-gql", fixture: "rest-and-gql", h: RESTHeaders{"4000", "5000", "1700000600", ""}, after: "4000 5000 1700000600\n" + gql},
		{name: "crlf", fixture: "crlf", h: RESTHeaders{"50", "5000", "1700000600", ""}, after: "50 5000 1700000600\n", wrote: true},
		{name: "search", fixture: "rest-only", h: RESTHeaders{"29", "30", "1700000060", "search"}, after: "4000 5000 1700000600\n"},
		{name: "cased-core", fixture: "rest-only", h: RESTHeaders{"4990", "5000", "1700000300", "Core"}, after: "4000 5000 1700000600\n"},
		{name: "thirteen", fixture: "rest-only", h: RESTHeaders{"1234567890123", "5000", "1700000300", ""}, after: "4000 5000 1700000600\n"},
		{name: "twelve", fixture: "rest-only", h: RESTHeaders{"123456789012", "5000", "1700000300", ""}, after: "123456789012 5000 1700000300\n", wrote: true},
		{name: "empty", fixture: "rest-only", h: RESTHeaders{"", "5000", "1700000300", ""}, after: "4000 5000 1700000600\n"},
		{name: "space", fixture: "rest-only", h: RESTHeaders{"4990 ", "5000", "1700000300", ""}, after: "4000 5000 1700000600\n"},
		{name: "sign", fixture: "rest-only", h: RESTHeaders{"+4990", "5000", "1700000300", ""}, after: "4000 5000 1700000600\n"},
		{name: "signal", fixture: "rest-and-gql", h: RESTHeaders{"4990", "5000", "1700000300", ""}, signal: "TERM", after: "4000 5000 1700000600\n" + gql},
		{name: "unset", fixture: "rest-only", h: RESTHeaders{"4990", "5000", "1700000300", ""}, unset: true, after: "4000 5000 1700000600\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, s := ghrateTestFile(t, c.fixture)
			path := f.Path
			if c.unset {
				f.Path = ""
			}
			f.KeepREST(c.h, c.signal)
			if got, err := os.ReadFile(path); string(got) != c.after {
				t.Errorf("the file holds %q, %v; bash left %q", got, err, c.after)
			}
			if (s.writes > 0) != c.wrote {
				t.Errorf("%d writes; bash wrote %v", s.writes, c.wrote)
			}
		})
	}
}
