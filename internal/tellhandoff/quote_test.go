package tellhandoff

import "testing"

// Each want is what bash's printf %q printed for the path under LC_ALL=en_US.UTF-8: an apostrophe or
// a shell character left bare, or a letter past ASCII written as octal escapes, goes red.
func TestQuoteMatchesBash(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/q/it's a q/b1.findings.undelivered", `/q/it\'s\ a\ q/b1.findings.undelivered`},
		{"/q/café/naïve", "/q/café/naïve"},
		{"/q/a$b(c)&d;e|f`g\"h", "/q/a\\$b\\(c\\)\\&d\\;e\\|f\\`g\\\"h"},
		{"", "''"},
		{"/q/new\nline", `$'/q/new\nline'`},
	} {
		if got := quote(tc.path); got != tc.want {
			t.Errorf("quote(%q) = %s, bash's printf %%q gave %s", tc.path, got, tc.want)
		}
	}
}
