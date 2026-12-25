package guard

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// wordsDrops are git clean's long options DryRun drops, each as LongOption reads it: --interactive
// asks, --quiet lists nothing and --no-dry-run would undo the dry run.
var wordsDrops = []string{"--interactive", "--quiet", "--no-dry-run"}

// RestoreWords is git restore's words as RestoreArgs reads them.
type RestoreWords struct {
	Worktree  bool     // it writes the working tree
	Staged    bool     // it writes the index
	Source    string   // what it restores from, when HasSource
	HasSource bool     // a --source (-s) is given, perhaps with an empty value
	Paths     []string // the paths it restores
}

// GhWords is gh's words with its flags dropped, and the value of a separate -R or --repo
// (-Ro/r is one flag), as gh_words in hooks/merge-guard.sh reads them.
func GhWords(rest []string) []string {
	var args []string
	value := false
	for _, w := range rest {
		if !value && !strings.HasPrefix(w, "-") {
			args = append(args, w)
		}
		value = !value && (w == "-R" || w == "--repo")
	}
	return args
}

// ReadsOnly reports whether git <sub> <rest> changes nothing, as reads_only does: stash list or show,
// or a clean whose last -n, --dry-run or --no-dry-run is a dry run.
func ReadsOnly(sub string, rest []string) bool {
	if sub == "stash" {
		return len(rest) > 0 && (rest[0] == "list" || rest[0] == "show")
	}
	if sub != "clean" {
		return false
	}
	dry := false
	opts, _ := CleanArgs(rest)
	for _, w := range opts {
		if w == "-n" || LongOption(w, "--dry-run") {
			dry = true
		} else if LongOption(w, "--no-dry-run") {
			dry = false
		}
	}
	return dry
}

// CleanArgs is git clean <rest> as its options and its paths, as clean_args reads them: a cluster
// split into one word each, and -e or --exclude joined to its pattern (-e<pattern>,
// --exclude=<pattern>). -e takes the rest of its word, or the next word when it ends its word.
func CleanArgs(rest []string) (opts, paths []string) {
	for k := 0; k < len(rest); {
		w := rest[k]
		k++
		switch {
		case w == "--":
			return opts, append(paths, rest[k:]...)
		case strings.HasPrefix(w, "--"):
			if !strings.Contains(w, "=") && LongOption(w, "--exclude") && k < len(rest) {
				w, k = w+"="+rest[k], k+1
			}
			opts = append(opts, w)
		case strings.HasPrefix(w, "-") && len(w) > 1:
			flags, pattern, e := strings.Cut(w[1:], "e")
			if e && pattern == "" && k < len(rest) {
				pattern, k = rest[k], k+1
			}
			for _, c := range wordsChars(flags) {
				opts = append(opts, "-"+c)
			}
			if e {
				opts = append(opts, "-e"+pattern)
			}
		default:
			paths = append(paths, w)
		}
	}
	return opts, paths
}

// LongOption reports whether w, up to its first =, is the long option name or a prefix of it git
// takes (--dry for --dry-run), as long_option does. A bare -- is no prefix. Every caller's name is
// ASCII, so a w it matches is too, and its length in bytes is Python's in characters.
func LongOption(w, name string) bool {
	w, _, _ = strings.Cut(w, "=")
	return len(w) > 2 && strings.HasPrefix(name, w)
}

// RestoreArgs is git restore <rest> as restore_args reads it: it writes the working tree unless
// --staged (-S) comes without --worktree (-W), and the index with --staged, from --source (-s) when
// given, the last one winning. -s takes the rest of its word, or the next word when it ends its word.
// Long options may be cut short; one that is a prefix of both --source and --staged is --staged.
func RestoreArgs(rest []string) RestoreWords {
	var r RestoreWords
	for k := 0; k < len(rest); {
		w := rest[k]
		k++
		var takes, attached bool
		var value string
		switch {
		case w == "--":
			r.Paths = append(r.Paths, rest[k:]...)
			r.Worktree = r.Worktree || !r.Staged
			return r
		case strings.HasPrefix(w, "--"):
			name, v, eq := strings.Cut(w, "=")
			r.Staged = r.Staged || LongOption(name, "--staged")
			r.Worktree = r.Worktree || LongOption(name, "--worktree")
			takes, attached, value = LongOption(name, "--source") && !LongOption(name, "--staged"), eq, v
		case strings.HasPrefix(w, "-") && len(w) > 1:
			flags, v, s := strings.Cut(w[1:], "s")
			r.Staged = r.Staged || strings.Contains(flags, "S")
			r.Worktree = r.Worktree || strings.Contains(flags, "W")
			takes, attached, value = s, v != "", v
		default:
			r.Paths = append(r.Paths, w)
			continue
		}
		if takes && !attached && k < len(rest) {
			value, k = rest[k], k+1
		}
		if takes {
			r.Source, r.HasSource = value, true
		}
	}
	r.Worktree = r.Worktree || !r.Staged
	return r
}

// DryRun is git clean <rest> as a dry run that lists all it would remove and never removes, as dry_run
// gives it: -n first and last among the options, so the last of -n and --no-dry-run is -n; -i (it
// asks), -q (it lists nothing) and the wordsDrops dropped; -f kept, since -ff lists nested
// repositories too; then -- and the paths.
func DryRun(rest []string) []string {
	opts, paths := CleanArgs(rest)
	out := []string{"-n"}
	for _, w := range opts {
		drop := w == "-i" || w == "-q" || slices.ContainsFunc(wordsDrops, func(n string) bool { return LongOption(w, n) })
		if !drop {
			out = append(out, w)
		}
	}
	return append(append(out, "-n", "--"), paths...)
}

// wordsChars splits s into Python's characters: each rune, and a lone surrogate's three-byte form
// (WTF-8, as internal/pyjson holds one) as one, where utf8 reads three bad bytes.
func wordsChars(s string) []string {
	var out []string
	for s != "" {
		_, n := utf8.DecodeRuneInString(s)
		if n == 1 && len(s) >= 3 && s[0] == 0xed && s[1] >= 0xa0 && s[1] <= 0xbf && s[2] >= 0x80 && s[2] <= 0xbf {
			n = 3
		}
		out, s = append(out, s[:n]), s[n:]
	}
	return out
}
