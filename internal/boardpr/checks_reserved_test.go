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

// TestChecksRetiredSlug holds the refusal of a new story or epic whose slug ends as a retired agent's
// name does, -done and any digits: tidy closed such a story's live agents. One the base has passes.
func TestChecksRetiredSlug(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	startGitEnv(t)
	const epic = "---\nstatus: draft\n---\n\n# An epic\n"
	for _, tc := range []struct {
		name  string
		files []string // under board/, without .md
		base  string   // the one of files the base has
		want  string   // the one the refusal names, "" for none
	}{
		{name: "a new -done story", files: []string{"stories/x-done"}, want: "stories/x-done"},
		{name: "a new -done2 story", files: []string{"stories/x-done2"}, want: "stories/x-done2"},
		{name: "a new -done12 story", files: []string{"stories/x-done12"}, want: "stories/x-done12"},
		{name: "a new -done epic", files: []string{"epics/x-done"}, want: "epics/x-done"},
		{name: "a new -done2 epic", files: []string{"epics/x-done2"}, want: "epics/x-done2"},
		{name: "-done inside the slug", files: []string{"stories/x-done-y", "stories/x-done2-y", "epics/x-done-y"}},
		{name: "done at its start or in a word", files: []string{"stories/done-x", "stories/x-undone", "epics/done-x"}},
		{name: "a -done story the base has", files: []string{"stories/x-done"}, base: "stories/x-done"},
		{name: "a -done epic the base has", files: []string{"epics/x-done"}, base: "epics/x-done"},
		{name: "a new one after one that passes and one the base has", files: []string{"stories/a-done-y", "stories/b-done", "stories/c-done"},
			base: "stories/b-done", want: "stories/c-done"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := func(p string) string {
				if strings.HasPrefix(p, "epics/") {
					return epic
				}
				return checksStory
			}
			c := checksCase{name: tc.name, setup: func(t *testing.T, f checksFx) {
				for _, p := range tc.files {
					f.write(t, "board/"+p+".md", text(p)+"more\n")
				}
			}}
			if tc.base != "" {
				c.base = map[string]string{"board/" + tc.base + ".md": text(tc.base)}
			}
			f := checksBuild(t, c)
			var errs bytes.Buffer
			_, _, err := checksDeps(f, &errs).Checks(checksIn(f, c))
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var refusal Refusal
			if !errors.As(err, &refusal) || !strings.HasPrefix(refusal.Text, "board-pr: "+tc.want+".md: the slug ends in -done") ||
				!strings.Contains(refusal.Text, "pick another slug") {
				t.Fatalf("err %v, want a refusal naming %s", err, tc.want)
			}
		})
	}
}
