// Package brief holds the rules the builder, review and codex briefs read from a story: its items
// under a bold heading (Items) and whether it gets the security pass (SecurityStory). It reads no
// file: its callers hand it a story's text and front-matter values.
package brief

import (
	"bytes"
	"regexp"
	"strings"
)

// SecurityWordsRE is the words that put a story in the security pass, matched case-blind: auth not
// followed by o, so author and authored stay out.
const SecurityWordsRE = `credential|secret|token|identit|permission|auth($|[^o])|authori[sz]`

// itemsRisk is the risk value that puts a story in the security pass whatever its words.
const itemsRisk = "high"

// itemsSpace is awk's [[:space:]] in the C locale.
const itemsSpace = " \t\n\v\f\r"

// itemsFrontMatter is the line that opens and closes a story's front matter.
const itemsFrontMatter = "---"

var (
	// itemsBoldLead is the bold label at the start of a heading's line and the blanks after it, which
	// story_items' sub dropped.
	itemsBoldLead = regexp.MustCompile(`^\*\*[^*]*\*\*[ \t\n\v\f\r]*`)
	// itemsEnd is a line that ends the items: a bold line, or a markdown heading (#s, then a blank).
	itemsEnd = regexp.MustCompile(`^(\*\*|#+[ \t\n\v\f\r])`)
	// itemsSecurityWords is SecurityWordsRE case-blind, with $ at each line's end, as grep -Ei reads it.
	itemsSecurityWords = regexp.MustCompile(`(?im)` + SecurityWordsRE)
)

// Items is bin/swarm.sh's story_items over a story's text: the lines under the first line that starts
// with **<heading>, each with a newline. Any text on the heading's own line, past its bold label and
// the blanks after it, comes first; then each non-blank line, as it is, up to the next bold line or
// markdown heading. A blank line inside is skipped, not an end. A later line that starts with
// **<heading> starts it again. With no such line it is empty. The heading is read literally, where
// awk's -v would read a backslash escape in it; no caller passes one.
func Items(text []byte, heading string) []byte {
	var out bytes.Buffer
	on := false
	for _, line := range itemsLines(text) {
		if strings.HasPrefix(line, "**"+heading) {
			on = true
			if rest := itemsBoldLead.ReplaceAllString(line, ""); rest != "" {
				out.WriteString(rest + "\n")
			}
			continue
		}
		if !on {
			continue
		}
		if itemsEnd.MatchString(line) {
			break
		}
		if strings.Trim(line, itemsSpace) != "" {
			out.WriteString(line + "\n")
		}
	}
	return out.Bytes()
}

// SecurityStory is bin/lib/build.sh's security_story: whether a story gets the security pass. risk and
// touches are its risk: and touches: values as fm prints them, and text is the story. It is picked
// when risk is high, or when SecurityWordsRE, case-blind, matches touches or the story's scope: the
// lines above its first bold line, past its front matter.
func SecurityStory(risk, touches, text []byte) bool {
	if strings.TrimRight(string(risk), "\n") == itemsRisk {
		return true
	}
	scope := append(append([]byte{}, touches...), itemsScope(text)...)
	return itemsSecurityWords.Match(scope)
}

// itemsScope is security_story's awk over a story's text: each line, with a newline, up to its first
// bold line. When the first line is exactly ---, the lines up to the next exactly --- line are front
// matter and left out; with no such line, nothing is left.
func itemsScope(text []byte) []byte {
	var out bytes.Buffer
	lines := itemsLines(text)
	if len(lines) > 0 && lines[0] == itemsFrontMatter {
		end := 1
		for end < len(lines) && lines[end] != itemsFrontMatter {
			end++
		}
		lines = lines[min(end+1, len(lines)):]
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "**") {
			break
		}
		out.WriteString(line + "\n")
	}
	return out.Bytes()
}

// itemsLines is text's lines as awk reads them: split at each newline, with no empty line after a
// final newline.
func itemsLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}
