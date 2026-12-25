package guard

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// wordsRecord is testdata/words.json: cases of the six readers words.go ports, each want as
// hooks/merge-guard.sh's Python gave it. The PR that added the file carries the script that records it;
// a case name says the rule it holds.
type wordsRecord struct {
	GhWords []struct {
		Name string   `json:"name"`
		Rest []string `json:"rest"`
		Want []string `json:"want"`
	} `json:"gh_words"`
	ReadsOnly []struct {
		Name string   `json:"name"`
		Sub  string   `json:"sub"`
		Rest []string `json:"rest"`
		Want bool     `json:"want"`
	} `json:"reads_only"`
	CleanArgs []struct {
		Name string   `json:"name"`
		Rest []string `json:"rest"`
		Want struct {
			Opts  []string `json:"opts"`
			Paths []string `json:"paths"`
		} `json:"want"`
	} `json:"clean_args"`
	LongOption []struct {
		Name   string `json:"name"`
		Word   string `json:"word"`
		Option string `json:"option"`
		Want   bool   `json:"want"`
	} `json:"long_option"`
	RestoreArgs []struct {
		Name string   `json:"name"`
		Rest []string `json:"rest"`
		Want struct {
			Worktree bool     `json:"worktree"`
			Staged   bool     `json:"staged"`
			Source   *string  `json:"source"`
			Paths    []string `json:"paths"`
		} `json:"want"`
	} `json:"restore_args"`
	DryRun []struct {
		Name string   `json:"name"`
		Rest []string `json:"rest"`
		Want []string `json:"want"`
	} `json:"dry_run"`
}

// wordsLoad reads testdata/words.json, failing on a key the record does not know and on a reader
// with no case, so a file the script no longer writes cannot pass as an empty one.
func wordsLoad(t *testing.T) wordsRecord {
	t.Helper()
	raw, err := os.ReadFile("testdata/words.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var rec wordsRecord
	if err := dec.Decode(&rec); err != nil {
		t.Fatalf("testdata/words.json: %v", err)
	}
	for name, n := range map[string]int{
		"gh_words": len(rec.GhWords), "reads_only": len(rec.ReadsOnly), "clean_args": len(rec.CleanArgs),
		"long_option": len(rec.LongOption), "restore_args": len(rec.RestoreArgs), "dry_run": len(rec.DryRun),
	} {
		if n == 0 {
			t.Fatalf("testdata/words.json holds no %s case", name)
		}
	}
	return rec
}

// If GhWords stops taking a separate -R or --repo's value, or takes one from -Ro/r, a case goes red.
func TestWordsGhWords(t *testing.T) {
	for _, c := range wordsLoad(t).GhWords {
		t.Run(c.Name, func(t *testing.T) {
			if got := GhWords(c.Rest); !slices.Equal(got, c.Want) {
				t.Errorf("GhWords(%q) = %q, want %q", c.Rest, got, c.Want)
			}
		})
	}
}

// If ReadsOnly lets the first of -n and --no-dry-run win, misses a -n in a cluster or a cut-short
// --dry, or reads -e's or --exclude's pattern as an option, a case goes red.
func TestWordsReadsOnly(t *testing.T) {
	for _, c := range wordsLoad(t).ReadsOnly {
		t.Run(c.Name, func(t *testing.T) {
			if got := ReadsOnly(c.Sub, c.Rest); got != c.Want {
				t.Errorf("ReadsOnly(%q, %q) = %v, want %v", c.Sub, c.Rest, got, c.Want)
			}
		})
	}
}

// If CleanArgs leaves a cluster whole, splits it by byte, or stops joining -e or --exclude to its
// pattern, a case goes red.
func TestWordsCleanArgs(t *testing.T) {
	for _, c := range wordsLoad(t).CleanArgs {
		t.Run(c.Name, func(t *testing.T) {
			opts, paths := CleanArgs(c.Rest)
			if !slices.Equal(opts, c.Want.Opts) || !slices.Equal(paths, c.Want.Paths) {
				t.Errorf("CleanArgs(%q) = %q, %q, want %q, %q", c.Rest, opts, paths, c.Want.Opts, c.Want.Paths)
			}
		})
	}
}

// Python splits a cluster by character, and a lone surrogate, held as its three-byte form as
// internal/pyjson decodes one, is one character: clean_args(["-x\ud800"]) is (["-x", "-\ud800"], []).
// JSON cannot carry the case through encoding/json, which reads a lone surrogate as U+FFFD, so it is
// written here. If wordsChars splits the three bytes, it goes red.
func TestWordsCleanArgsSurrogate(t *testing.T) {
	opts, paths := CleanArgs([]string{"-x\xed\xa0\x80"})
	if want := []string{"-x", "-\xed\xa0\x80"}; !slices.Equal(opts, want) || len(paths) != 0 {
		t.Errorf("CleanArgs = %q, %q, want %q, []", opts, paths, want)
	}
}

// If LongOption takes -- alone, or a word longer than the option, a case goes red.
func TestWordsLongOption(t *testing.T) {
	for _, c := range wordsLoad(t).LongOption {
		t.Run(c.Name, func(t *testing.T) {
			if got := LongOption(c.Word, c.Option); got != c.Want {
				t.Errorf("LongOption(%q, %q) = %v, want %v", c.Word, c.Option, got, c.Want)
			}
		})
	}
}

// If RestoreArgs reads -sHEAD's source from the next word, stops taking a cut-short option, or reads
// a prefix of both --source and --staged as --source, a case goes red.
func TestWordsRestoreArgs(t *testing.T) {
	for _, c := range wordsLoad(t).RestoreArgs {
		t.Run(c.Name, func(t *testing.T) {
			got := RestoreArgs(c.Rest)
			w := c.Want
			source := w.Source != nil && got.HasSource && *w.Source == got.Source || w.Source == nil && !got.HasSource
			if got.Worktree != w.Worktree || got.Staged != w.Staged || !source || !slices.Equal(got.Paths, w.Paths) {
				t.Errorf("RestoreArgs(%q) = %+v, want %+v (source %s)", c.Rest, got, w, wordsSource(w.Source))
			}
		})
	}
}

// wordsSource is a recorded source as the Python printed it: None, or the string quoted.
func wordsSource(s *string) string {
	if s == nil {
		return "None"
	}
	return "'" + *s + "'"
}

// If DryRun keeps -i, -q or --no-dry-run, drops -f, or leaves -n off either end, a case goes red.
func TestWordsDryRun(t *testing.T) {
	for _, c := range wordsLoad(t).DryRun {
		t.Run(c.Name, func(t *testing.T) {
			if got := DryRun(c.Rest); !slices.Equal(got, c.Want) {
				t.Errorf("DryRun(%q) = %q, want %q", c.Rest, got, c.Want)
			}
		})
	}
}
