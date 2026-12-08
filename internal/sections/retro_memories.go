package sections

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// retroMemoriesName is the memories section's name: its marker is bin/sections/retro/memories.
const retroMemoriesName = "memories"

// The memories section's words: the tag a swarm-dev note sets, the word that marks one by its name or
// description, the block a tag may sit under, Claude Code's index of the notes, and a note's suffix.
const (
	memoriesProject = "swarm-dev"
	memoriesWord    = "swarm"
	memoriesBlock   = "metadata"
	memoriesIndex   = "MEMORY.md"
	memoriesSuffix  = ".md"
	memoriesFence   = "---"
	memoriesQuotes  = "\"'"
)

func init() {
	Register(RetroRunner, retroMemoriesName, Section{Run: retroMemories})
}

// retroMemories is retro's memories section: the lead's swarm-dev memory notes not yet placed, one line
// per <memory>/*.md but MEMORY.md (Claude Code's index of them), in name order:
// `<file>: <name> — <description>`, from the note's front matter name: and description: lines (its
// file name, or "(no description: line)", when it has none). A note is listed only when it is a
// swarm-dev note: its front matter sets `project: swarm-dev`, at its top level or under metadata:, or
// its name: or description: contains "swarm" in any case. The folder can be a personal store that
// holds other notes too, so after the list one line counts the notes it skipped, and a note that should
// have been tagged is still noticed. It reads only the regular *.md files in that one folder (a symlink
// followed), never a dot name, a subfolder or a *.jsonl session log beside them. An empty or missing
// folder prints one line that says which.
//
// A note is read as UTF-8 with each bad sequence a U+FFFD, and split into lines as Python's
// str.splitlines splits them. A note it cannot read prints the lines before it, then the path and the
// error on stderr, and exits 1; the wrong number of arguments exits 2.
func retroMemories(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroMemoriesName+": "+err.Error())
		return 2
	}
	var b strings.Builder
	code := memoriesList(in, r.Value("memory"), &b)
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return code
}

// memoriesList writes folder's lines to b, as retroMemories says, and returns the section's code.
func memoriesList(in Input, folder string, b *strings.Builder) int {
	if info, err := in.Store.Stat(folder); err != nil || !info.IsDir() {
		b.WriteString("no memory notes: " + folder + " does not exist\n")
		return 0
	}
	paths, err := in.Store.Glob(folder, "*"+memoriesSuffix)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroMemoriesName+": "+err.Error())
		return 1
	}
	var notes []string
	for _, p := range paths {
		if filepath.Base(p) != memoriesIndex && in.Store.IsFile(p) {
			notes = append(notes, p)
		}
	}
	if len(notes) == 0 {
		b.WriteString("no memory notes: " + folder + " holds none\n")
		return 0
	}
	skipped := 0
	for _, p := range notes {
		data, err := in.Store.ReadFile(p)
		if err != nil {
			_, _ = fmt.Fprintln(in.Stderr, retroMemoriesName+": "+err.Error())
			return 1
		}
		// A note with no front matter is never a swarm-dev note, so only front matter is read.
		fm, ok := memoriesFront(splitLines(pytext.Text(data, pytext.DecodeReplace)))
		if !ok || !memoriesSwarmNote(fm) {
			skipped++
			continue
		}
		base := filepath.Base(p)
		name := memoriesField(fm, "name")
		if name == "" {
			name = strings.TrimSuffix(base, memoriesSuffix)
		}
		desc := memoriesField(fm, "description")
		if desc == "" {
			desc = "(no description: line)"
		}
		b.WriteString(base + ": " + name + " — " + desc + "\n")
	}
	fmt.Fprintf(b, "%d other notes skipped (not tagged project: %s)\n", skipped, memoriesProject)
	return 0
}

// memoriesFront returns the lines between a leading --- and the next ---, or to the end when no ---
// closes them, and true; or false when the note has no front matter. A fence is a line that is ---
// once Python's str.strip has taken its whitespace.
func memoriesFront(lines []string) ([]string, bool) {
	if len(lines) == 0 || strings.TrimFunc(lines[0], notesSpace) != memoriesFence {
		return nil, false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimFunc(lines[i], notesSpace) == memoriesFence {
			return lines[1:i], true
		}
	}
	return lines[1:], true
}

// memoriesField returns the value of the first line that starts with key and a colon, its whitespace
// and then its quotes trimmed from both ends, or "" when no line does. An indented line is not one.
func memoriesField(lines []string, key string) string {
	for _, line := range lines {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimFunc(value, notesSpace), memoriesQuotes)
		}
	}
	return ""
}

// memoriesTagged reports whether the front matter sets project: swarm-dev at its top level or under
// metadata:. A line that starts with whitespace sits in the block the last top-level line opened, named
// by the text before that line's first colon. A blank or comment line, top-level or not, leaves the
// block as it was, and a trailing " #" comment is not the value. The value's whitespace, then its
// quotes, are trimmed.
func memoriesTagged(lines []string) bool {
	block := ""
	for _, line := range lines {
		if strings.TrimFunc(line, notesSpace) == "" || strings.HasPrefix(strings.TrimLeftFunc(line, notesSpace), "#") {
			continue
		}
		first, _ := utf8.DecodeRuneInString(line)
		top := !notesSpace(first)
		if top {
			head, _, _ := strings.Cut(line, ":")
			block = strings.TrimFunc(head, notesSpace)
		}
		text, _, _ := strings.Cut(line, " #")
		key, value, _ := strings.Cut(strings.TrimFunc(text, notesSpace), ":")
		if key == "project" && strings.Trim(strings.TrimFunc(value, notesSpace), memoriesQuotes) == memoriesProject &&
			(top || block == memoriesBlock) {
			return true
		}
	}
	return false
}

// memoriesSwarmNote reports whether the front matter is a swarm-dev note's: tagged, or with "swarm" in
// its name: or description: in any case.
func memoriesSwarmNote(fm []string) bool {
	return memoriesTagged(fm) ||
		strings.Contains(strings.ToLower(memoriesField(fm, "name")+"\n"+memoriesField(fm, "description")), memoriesWord)
}
