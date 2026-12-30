package codexreview

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// promptTestDir holds bash's recorded runs. Each case is a story, <case>.md, and for some a findings
// log, <case>.tsv. They were recorded at d51aeb592 by running `bash bin/swarm.sh codex-review <base>`
// (macOS's /bin/bash 3.2) in a project of their own, with the story at docs/stories/s1.md, the log at
// .swarm/findings.tsv, SWARM_STORY=s1, SWARM_PR as the case names it, the binary built from the same
// commit, and a codex stub on PATH that wrote its last argument, the prompt, to <case>.out. A story
// codex-review refused, which started no codex, has its stderr in <case>.err in place of a <case>.out,
// past its "swarm: SWARM_STORY=s1: <story file> " start, so the file names no SWARM_ name for
// internal/layers/swarm_names_test.go to want a row for, nor the recording's temp path.
const promptTestDir = "testdata/prompt"

// promptTestPR is the PR the cases that set SWARM_PR name.
const promptTestPR = "https://github.com/o/r/pull/12"

// promptTestCases are the recorded runs: the case, the base and SWARM_PR ("" for unset).
var promptTestCases = []struct{ name, base, pr string }{
	{"plain", "main", ""},
	{"from-review", "main", ""},
	{"risk-high", "main", ""},
	{"touches-token", "main", ""},
	{"scope-words", "main", ""},
	{"declines-two", "main", promptTestPR},
	{"declines-none", "main", promptTestPR},
	{"no-pr", "main", ""},
	{"full", "release/2.x", promptTestPR},
	{"crlf", "main", ""},
	{"nul", "main", ""},
	{"nul-only", "main", ""},
	{"no-done-when", "main", ""},
	{"no-heading", "main", ""},
}

// promptTestRead is the recorded file <name>, or nil when there is none.
func promptTestRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(promptTestDir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// promptTestFM is `fm <story> <key>` over a story with no state file: the first `<key>:` line
// anywhere, the spaces after the colon dropped, with its newline, as sed prints it.
func promptTestFM(text []byte, key string) []byte {
	for _, line := range strings.SplitAfter(string(text), "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return []byte(strings.TrimLeft(v, " "))
		}
	}
	return nil
}

// promptTestInput is the PromptInput a recorded run had.
func promptTestInput(t *testing.T, name, base, pr string) PromptInput {
	text := promptTestRead(t, name+".md")
	return PromptInput{Base: base, Text: text, Risk: promptTestFM(text, "risk"),
		Touches: promptTestFM(text, "touches"), PR: pr, Findings: promptTestRead(t, name+".tsv")}
}

// TestPromptRecorded wants bash's bytes from each recorded run, and no prompt for each story bash
// refused. A sentence that drifts from codex_story_prompt, a part left uncut or cut past its trailing
// newlines (a \r stays), a NUL kept, the checklist given to a story security_story leaves out or
// kept from one it picks, a declined row of another PR or of no SWARM_PR listed, or the From review,
// checklist and declines in another order goes red.
func TestPromptRecorded(t *testing.T) {
	for _, c := range promptTestCases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Prompt(promptTestInput(t, c.name, c.base, c.pr))
			want := promptTestRead(t, c.name+".out")
			if want == nil {
				if ok || got != "" {
					t.Errorf("Prompt = %q, %v; want no prompt, as bash refused:\n%s", got, ok, promptTestRead(t, c.name+".err"))
				}
				return
			}
			if !ok || got != string(want) {
				t.Errorf("Prompt = %v\ngot  %q\nwant %q", ok, got, want)
			}
		})
	}
}

// TestPromptRecordingsHoldEachCase checks the recordings themselves: each refused run's stderr is
// codex-review's no-Done-when line, and each part shows in exactly the runs it should, so a recording
// made from the wrong story or env cannot pass for bash's text. Each phrase is written out here, not
// taken from prompt.go.
func TestPromptRecordingsHoldEachCase(t *testing.T) {
	const (
		checklist = "so review it against this security checklist too."
		declines  = "Findings declined on this PR in earlier rounds"
		ownRow    = "- round 1, declined as nit: the retry is untested (because: covered by the retry test)"
		otherRow  = "another PR's decline"
		review    = "\n\nIts From review:\nround 1\n- the empty row is untested"
	)
	with := map[string][]string{
		checklist: {"risk-high", "touches-token", "scope-words", "full"},
		declines:  {"declines-two", "full"},
		ownRow:    {"declines-two", "full"},
		review:    {"from-review", "full"},
		otherRow:  {},
	}
	for _, c := range promptTestCases {
		out := string(promptTestRead(t, c.name+".out"))
		if out == "" {
			if err := string(promptTestRead(t, c.name+".err")); !strings.Contains(err, "has no **Done when** with an item under it") {
				t.Errorf("%s: no prompt, and its stderr is not the no-Done-when line: %q", c.name, err)
			}
			continue
		}
		for phrase, names := range with {
			if want := slices.Contains(names, c.name); strings.Contains(out, phrase) != want {
				t.Errorf("%s: holds %q = %v, want %v", c.name, phrase, !want, want)
			}
		}
	}
}
