package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The log lines TookPrompt's cases are made of.
const (
	tookBrief     = `{"type":"user","message":{"role":"user","content":"Implement the story."}}`
	tookCommand   = `{"type":"user","message":{"content":"<command-name>/clear</command-name>"}}`
	tookMeta      = `{"type":"user","isMeta":true,"message":{"content":"Caveat: local commands."}}`
	tookLater     = `{"type":"user","message":{"content":[{"type":"text","text":"Carry on."}]}}`
	tookSidechain = `{"type":"user","isSidechain":true,"message":{"content":"Read the file."}}`
	tookAssistant = `{"type":"assistant","message":{"content":"Done."}}`
	tookSummary   = `{"type":"summary","summary":"none"}`
	tookBadMsg    = `{"type":"user","message":"text"}`
)

// If TookPrompt stopped reading user entries, took a sidechain's or an automated entry's prompt as the
// session's, or failed to skip a line that is no JSON, a case here would go red. Each want is what
// restart_took's inline Python exits: 0 (true) or non-zero (false, with an error where it raised).
func TestTookPrompt(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name    string
		lines   []string
		want    bool
		wantErr bool
	}{
		{"the brief as a user prompt", []string{tookSummary, tookBrief}, true, false},
		{"a later prompt only, past automated, meta and assistant entries",
			[]string{tookCommand, tookMeta, tookAssistant, "not json", "[1]", tookLater}, true, false},
		{"a sidechain prompt only", []string{tookSummary, tookSidechain, tookAssistant}, false, false},
		{"no prompt at all", []string{tookSummary, tookCommand}, false, false},
		{"a message that is no object before any prompt", []string{tookBadMsg, tookBrief}, false, true},
		{"a message that is no object after the prompt", []string{tookBrief, tookBadMsg}, true, false},
	} {
		path := filepath.Join(dir, c.name+".jsonl")
		var data []byte
		for _, l := range c.lines {
			data = append(data, l+"\n"...)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Sessions{Store: store.Files{}}.TookPrompt(path)
		if got != c.want || (err != nil) != c.wantErr {
			t.Errorf("%s: TookPrompt = %v, %v; want %v, error %v", c.name, got, err, c.want, c.wantErr)
		}
		if c.wantErr && !errors.Is(err, ErrMessageNotObject) {
			t.Errorf("%s: error %v, want ErrMessageNotObject", c.name, err)
		}
	}
}

// If TookPrompt read a log for no path, or took a log that is not there as one with a prompt, this goes
// red: SessionLog gives "" for a session with no log, and a log can go between the glob and the read.
func TestTookPromptNoLog(t *testing.T) {
	s := Sessions{Store: store.Files{}}
	if got, err := s.TookPrompt(""); got || err != nil {
		t.Errorf("TookPrompt(\"\") = %v, %v; want false, nil", got, err)
	}
	if got, err := s.TookPrompt(filepath.Join(t.TempDir(), "gone.jsonl")); got || err == nil {
		t.Errorf("TookPrompt(a missing log) = %v, %v; want false and an error", got, err)
	}
}
