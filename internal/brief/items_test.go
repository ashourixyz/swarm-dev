package brief

import (
	"os"
	"path/filepath"
	"testing"
)

// TestItems runs Items over each story under testdata/items/ and compares it with the output bash's
// story_items gave for that story and heading, recorded beside it as <story>.<heading>.out (macOS awk
// and mawk gave the same).
func TestItems(t *testing.T) {
	cases := []struct{ story, heading, out string }{
		{"heading_text", "Done when", "heading_text.done-when.out"},     // text on the heading line, a bold line ends it
		{"heading_text", "From review", "heading_text.from-review.out"}, // the last section, ended by the file's end
		{"blank_inside", "Done when", "blank_inside.done-when.out"},     // blank lines inside, #tag and a lone # are items
		{"heading_ends", "Done when", "heading_ends.done-when.out"},     // a markdown heading ends it
		{"bold_ends", "Done when", "bold_ends.done-when.out"},           // a bold line ends it
		{"missing_heading", "Done when", "missing_heading.done-when.out"},
		{"crlf", "Done when", "crlf.done-when.out"}, // a \r stays on an item, a \r line is blank
		{"edge", "Done when", "edge.done-when.out"}, // a prefix heading starts it again, no final newline
	}
	for _, c := range cases {
		t.Run(c.story+"/"+c.heading, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join("testdata", "items", c.story+".md"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join("testdata", "items", c.out))
			if err != nil {
				t.Fatal(err)
			}
			if got := Items(text, c.heading); string(got) != string(want) {
				t.Errorf("Items(%s, %q) = %q, bash printed %q", c.story, c.heading, got, want)
			}
		})
	}
}

// TestSecurityStory checks SecurityStory against bash's security_story on each story here: the exit it
// gave (0 picked, 1 not) is the want. risk and touches are what fm printed for the story.
func TestSecurityStory(t *testing.T) {
	cases := []struct {
		name, risk, touches, text string
		picked                    bool
	}{
		{"risk high", "high\n", "[a.go]\n", "---\nrisk: high\ntouches: [a.go]\n---\n\n# T\n\nNothing here.\n", true},
		{"risk with spaces", "high\n", "", "---\nrisk:   high\n---\n", true},
		{"risk with a trailing blank", "high \n", "", "---\nrisk: high \n---\n", false},
		{"touches entry naming a token", "", "[bin/lib/creds.sh:token_read]\n",
			"---\nkind: code\ntouches: [bin/lib/creds.sh:token_read]\n---\n\n# T\n\nNothing here.\n", true},
		{"scope word", "", "[a.go]\n", "---\nkind: code\ntouches: [a.go]\n---\n\n# T\n\nIt reads the secret store.\n\n**Done when:**\n- x\n", true},
		{"title word", "", "[a.go]\n", "---\ntouches: [a.go]\n---\n\n# Rotate the Token\n", true},
		{"author", "", "[a.go]\n", "---\ntouches: [a.go]\n---\n\n# Fix the author field\n\nThe AUTHOR and authored lines.\n", false},
		{"auth at a line's end", "", "[a.go]\n", "---\ntouches: [a.go]\n---\n\nChecks the auth\n", true},
		{"AUTHENTICATION", "", "[a.go]\n", "---\ntouches: [a.go]\n---\n\nAUTHENTICATION changes.\n", true},
		{"authorize", "", "[a.go]\n", "---\ntouches: [a.go]\n---\n\nWho may authorize it.\n", true},
		{"word after the first bold line", "", "[a.go]\n",
			"---\ntouches: [a.go]\n---\n\n# T\n\nPlain words.\n\n**Done when:**\n- the credential check holds\n", false},
		{"word in front matter only", "", "[a.go]\n", "---\nenv: [GH_TOKEN]\ntouches: [a.go]\n---\n\n# T\n\nNothing here.\n", false},
		{"no front matter", "", "", "kind: code\nChanges the permission bits.\n", true},
		{"front matter never closed", "", "[a.go]\n", "---\ntouches: [a.go]\nsecret words in an unclosed front matter\n", false},
		{"crlf front matter is scope", "", "[a.go]\r\n", "---\r\ntouches: [a.go]\r\nnote: secret\r\n---\r\n", true},
		{"dashes after the front matter", "", "[a.go]\n", "---\ntouches: [a.go]\n---\nplain\n---\ntoken after a second dashes line\n", true},
		{"none", "low\n", "[a.go]\n", "---\nkind: code\nrisk: low\ntouches: [a.go]\n---\n\n# T\n\nNothing here.\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SecurityStory([]byte(c.risk), []byte(c.touches), []byte(c.text)); got != c.picked {
				t.Errorf("SecurityStory(%q, %q, %q) = %v, bash's security_story gave %v", c.risk, c.touches, c.text, got, c.picked)
			}
		})
	}
}
