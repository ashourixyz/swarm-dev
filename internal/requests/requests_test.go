package requests

import (
	"strings"
	"testing"
)

// If a line that could break or turn a terminal's text passed, or a plain one were refused, this goes red.
func TestLineError(t *testing.T) {
	for line, want := range map[string]string{
		"Add a --json flag to `swarm.sh work`, é 漢字 🙂": "",
		strings.Repeat("é", LineMax/2):                 "",
		strings.Repeat("é", LineMax/2) + "a":           "has 2001 bytes, and the most is 2000",
		"":                                             "is blank",
		" \u00a0\u3000":                                "is blank",
		"a\x9b31mb":                                    "is not valid UTF-8",
		"a\nb":                                         "does not print",
		"a\r":                                          "does not print",
		"a\tb":                                         "does not print",
		"a\x1b[2Jb":                                    "does not print",
		"a\u009b31mb":                                  "does not print", // Cc, as two bytes
		"a\u202eb":                                     "does not print", // Cf, turns the text
		"a\u200bb":                                     "does not print", // Cf, has no width
		"a\u2028b":                                     "does not print", // Zl
		"a\u2029b":                                     "does not print", // Zp
	} {
		err := LineError(line)
		if (err == nil) != (want == "") || err != nil && !strings.HasSuffix(err.Error(), want) {
			t.Errorf("LineError(%.40q) gives %v, want %q", line, err, want)
		}
	}
}
