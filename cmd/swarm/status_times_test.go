package main

import (
	"strings"
	"testing"
)

// If status ignores the switch for its time lines, or writes them with it off, this goes red.
// internal/status' TestReportAsBashPrinted holds the lines themselves.
func TestStatusTimes(t *testing.T) {
	fx := statusTestSetup(t, false, "120")
	for _, tc := range []struct{ name, env, want string }{
		{"on", nextTimesOn, "no-agent agents stacked waiting next idle total"},
		{"unset", "", ""},
		{"0", "0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(nextEnvTimes, tc.env)
			_, errs := statusRowsEntry(t, fx)
			var got []string
			for _, l := range strings.Split(errs, "\n") {
				if rest, ok := strings.CutPrefix(l, "time: "); ok {
					section, _, _ := strings.Cut(rest, " ")
					got = append(got, section)
				}
			}
			if s := strings.Join(got, " "); s != tc.want {
				t.Errorf("time lines for %q; want %q; stderr:\n%s", s, tc.want, errs)
			}
		})
	}
}
