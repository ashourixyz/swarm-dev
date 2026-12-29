package ghshim

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// condRows reads testdata/cond/<file>.tsv, which record.sh wrote from the shim, as a map from each
// row's case to its fields past the case, each Go-unquoted. It fails on a case the want list does not
// name and on one it names that the file lacks, as a test that runs the rows it finds would pass with
// a case deleted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/ghshim/testdata/cond/record.sh
func condRows(t *testing.T, file string, want []string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cond", file+".tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		fields := strings.Split(line, "\t")
		for i, f := range fields[1:] {
			u, err := strconv.Unquote(`"` + f + `"`)
			if err != nil {
				t.Fatalf("%s.tsv, case %s, field %d: %v", file, fields[0], i+1, err)
			}
			fields[i+1] = u
		}
		rows[fields[0]] = fields[1:]
	}
	got := make([]string, 0, len(rows))
	for name := range rows {
		got = append(got, name)
	}
	slices.Sort(got)
	if want = slices.Sorted(slices.Values(want)); !slices.Equal(want, got) {
		t.Fatalf("%s.tsv's cases are %q, want %q", file, got, want)
	}
	return rows
}

// condCases are cond.tsv's cases: each flag form, alone and with its value missing; an If- header;
// a jq that reads now, env or $ENV and ones that only hold those letters in a longer word; a second
// path; {owner}; graphql as a path, a URL and with a query; the flags that leave a call plain.
var condCases = []string{
	"plain", "query", "paginate", "paginate-alone", "header", "header-long", "header-if", "header-if-lower",
	"header-missing", "jq", "jq-long", "jq-now", "jq-nowhere", "jq-env", "jq-dollar-env", "jq-envs",
	"jq-missing", "method-get", "method-get-lower", "method-post", "hostname", "preview", "preview-long",
	"second-path", "owner", "graphql", "graphql-url", "graphql-query", "field", "flag-equals", "include",
	"slurp", "not-api", "bare", "api-alone", "empty-then-path",
}

// If CondArgs let a call go conditional that the shim's cond_args runs plainly (an If- header of the
// caller's own, a jq that reads the clock, a second path, graphql, {owner}), a kept answer would be
// served where the caller asked for a fresh one; if it refused one cond_args allows, the two shims
// would spend the budget differently. Either way a case's result differs from the bash's, and this
// goes red.
func TestCondArgsAsTheShim(t *testing.T) {
	for name, f := range condRows(t, "cond", condCases) {
		ok, paged := CondArgs(f[2:])
		if want := f[0] == "0"; ok != want {
			t.Errorf("%s: CondArgs(%q) = %v, want %v, as cond_args gave", name, f[2:], ok, want)
		}
		if want := f[1] == "1"; ok && paged != want {
			t.Errorf("%s: CondArgs(%q) paged = %v, want %v", name, f[2:], paged, want)
		}
	}
}

// If Key quoted a word otherwise than bash's printf '%q ' (a space, a quote or a tab left bare, the
// trailing space dropped, GH_HOST left out), the Go shim would key a call to another file than the
// bash shim, and the two would never share a kept answer.
func TestKeyAsTheShim(t *testing.T) {
	for name, f := range condRows(t, "key", []string{"plain", "host", "space", "quote", "tab", "query"}) {
		if got := Key(f[1], f[2:]); got != f[0] {
			t.Errorf("%s: Key(%q, %q) = %q, want %q, as printf '%%q ' gave", name, f[1], f[2:], got, f[0])
		}
	}
}

// If Checksum left out the newline the here-string adds, or the length, or took another CRC, a kept
// file the bash shim wrote would never pass its checksum here, nor its name match.
func TestChecksumAsTheShim(t *testing.T) {
	inputs := map[string]string{"empty": "", "mb": strings.Repeat("0123456789abcdef", 65536)}
	for name, f := range condRows(t, "checksum", []string{"empty", "mb"}) {
		if got := Checksum(inputs[name]); got != f[0] {
			t.Errorf("Checksum(%s) = %q, want %q, as checksum gave", name, got, f[0])
		}
	}
}
