package boardpr

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// TestChecksReserved holds the refusal of a new story whose slug starts with conduct- or review-: a
// builder takes the slug as its agent name, which those prefixes make a conductor's or review agent's.
// bash never had the check, so these cases stand beside TestChecks' recording, not in it.
func TestChecksReserved(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	startGitEnv(t)
	for _, tc := range []struct {
		name, story string
		base        map[string]string
		refused     bool
	}{
		{name: "a new conduct- story", story: "conduct-x", refused: true},
		{name: "a new review- story", story: "review-x", refused: true},
		{name: "a conductor- story", story: "conductor-x"},
		{name: "a conduct- story the base has", story: "conduct-x", base: map[string]string{"board/stories/conduct-x.md": checksStory}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := checksCase{name: tc.name, base: tc.base, setup: func(t *testing.T, f checksFx) {
				f.write(t, "board/stories/"+tc.story+".md", checksStory+"more\n")
			}}
			f := checksBuild(t, c)
			var errs bytes.Buffer
			_, _, err := checksDeps(f, &errs).Checks(checksIn(f, c))
			var refusal Refusal
			got := errors.As(err, &refusal) && strings.Contains(refusal.Text, "starts with")
			if got != tc.refused {
				t.Fatalf("refused = %v, want %v; err %v", got, tc.refused, err)
			}
			if tc.refused && !strings.HasPrefix(refusal.Text, "board-pr: "+tc.story+" starts with ") {
				t.Errorf("refusal %q does not name the slug", refusal.Text)
			}
		})
	}
}
