package brief

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// What a reviewer holds out of scope, and the fallback reviewer's checklist, in _rule's table. bash's
// codex_story_prompt (bin/swarm.sh) runs `_rule scope`, ReviewBrief calls Scope in process, and
// review_checklist runs `_rule review-checklist <story file>`.
const (
	scopeName          = "scope"
	scopeChecklistName = "review-checklist"
	scopeChecklistArgs = "<story file, or empty for none>"

	// scopeRule is what a reviewer holds out of scope, in the review agent's brief and codex's story
	// prompt (so the fallback reviewer's too), the same words in each.
	scopeRule = "A point that only a change to a file outside the touches can fix is out of scope, not a finding. A gap in the PR's own code is a finding, even where the touches and Done when do not name it."

	// scopeDecisionMax is the most of one marked line a review brief carries; a longer one is cut on a
	// character boundary, with "…". scopeDecisionsMax is the most all of them take together; a line past
	// it is left out, and the brief says how many were and in which files they are.
	scopeDecisionMax  = 1500
	scopeDecisionsMax = 2000
	scopeEllipsis     = "…"

	scopeEpicKey   = "epic"
	scopeEpics     = "/epics/"
	scopeItemExt   = ".md"
	scopeFence     = "```"
	scopeDoneWhen  = "**Done when"
	scopeBold      = "**"
	scopeHeading   = "#"
	scopeUTF8Cont  = 0x80 // 10xxxxxx: a UTF-8 continuation byte is at least this
	scopeUTF8Lead  = 0xC0 // and below this
	scopeChecklist = `Hold the PR to these as well:
- An exception to the scope rule above: a comment, doc or error-text line the changed code no longer matches is a finding at its file:line, even when that file is outside the touches.
- Another exception to the scope rule: a PR that changes what a user runs, sees or must do and does not update README.md, AGENTS.md, docs/ or command text to match is a finding.
- Report it at the stale doc's file:line, or at the change when no doc covers it. Example: swarm-dev's env: line, which kept the old env allowlist in AGENTS.md and README.md after the code changed.
- For each wait, external call (gh, herdr, curl) and status the diff adds, name its timeout, its failure, what clears it and what a second concurrent run does; a missing answer is a finding.
`
	scopeDecisionsCheck = "- A change that contradicts a decision marked `(user, <date>)` in the epic or story is a finding, even when it is stricter.\n"
	scopeDecisionsHead  = "The user's decisions, from the story and its epic:"
	scopeDecisionsTail  = "Read each decision in full at that line (it may continue on the following lines or list items) before you judge the PR against it."
)

// scopeSpanRE is an inline code span, whose text is no decision; scopeMarkRE is a decision's mark.
var (
	scopeSpanRE = regexp.MustCompile("`[^`]*`")
	scopeMarkRE = regexp.MustCompile(`\(user, [0-9]{4}-[0-9]{2}-[0-9]{2}`)
)

func init() {
	registryAdd(scopeName, Rule{Text: func(Input, []string) (string, string) { return Scope() + "\n", "" }})
	registryAdd(scopeChecklistName, Rule{Args: scopeChecklistArgs, Arity: 1, Text: func(in Input, a []string) (string, string) {
		return Checklist(in, a[0])
	}})
}

// Scope is SCOPE_RULE: what a reviewer holds out of scope.
func Scope() string { return scopeRule }

// ScopeFile is one file UserDecisions reads: its path, as the checklist was given it, and its bytes.
type ScopeFile struct {
	Path string
	Data []byte
}

// Checklist is review_checklist [story file]: the checks the lead learned by hand, one line each, for the
// fallback reviewer's brief alone (a review agent reads no diff, so its brief carries none); the generic
// ones live in rules.md (project-rules). With a story file that is there, also the check on the user's
// decisions and each decision its story and its epic (<board>/epics/<epic>.md, when it is there) mark
// (UserDecisions). warn says which of the two it could not read, empty when it read both.
func Checklist(in Input, story string) (text, warn string) {
	if story == "" || !in.Store.IsFile(story) {
		return scopeChecklist, ""
	}
	var b strings.Builder
	b.WriteString(scopeChecklist + scopeDecisionsCheck)
	r := frontmatter.Reader{Store: in.Store, Board: in.Board, ProjectDir: in.Project}
	paths := []string{story}
	epic, _, err := r.FM(story, scopeEpicKey)
	warn = scopeWarn(err)
	if e := strings.TrimRight(string(epic), "\n"); e != "" && in.Store.IsFile(in.Board+scopeEpics+e+scopeItemExt) {
		paths = append(paths, in.Board+scopeEpics+e+scopeItemExt)
	}
	files := make([]ScopeFile, 0, len(paths))
	for _, p := range paths {
		data, err := in.Store.ReadFile(p)
		if err != nil {
			warn += scopeWarn(err)
			continue
		}
		files = append(files, ScopeFile{Path: p, Data: data})
	}
	if d := strings.TrimRight(UserDecisions(in.Project, story, files), "\n"); d != "" {
		b.WriteString("\n" + scopeDecisionsHead + "\n" + d + "\n" + scopeDecisionsTail + "\n")
	}
	return b.String(), warn
}

// scopeWarn is err as a warning line, empty for none.
func scopeWarn(err error) string {
	if err == nil {
		return ""
	}
	return "swarm: " + scopeChecklistName + ": " + err.Error() + "\n"
}

// UserDecisions is user_decisions: each line of files that holds a `(user, <date>` mark, verbatim, as
// `- <path>:<line>: <text>` (the path relative to project), while they fit in scopeDecisionsMax bytes.
// A mark inside a fenced block (a ``` line toggles it), an inline code span or story's **Done when**
// section, which the brief already quotes, is not a decision; an epic's decisions sit in its Done when.
// A line over scopeDecisionMax bytes is cut there, backed off to the start of a UTF-8 character, with
// "…". It counts bytes, as bash's awk did under LC_ALL=C.
func UserDecisions(project, story string, files []ScopeFile) string {
	var out, where strings.Builder
	left, named := 0, map[string]bool{}
	for _, f := range files {
		for n, line := range scopeLines(f.Data, f.Path == story) {
			if line == "" {
				continue
			}
			d := "- " + scopeRel(project, f.Path) + ":" + strconv.Itoa(n+1) + ": " + scopeCut(line)
			if out.Len() > 0 {
				d = "\n" + d
			}
			if out.Len()+len(d) <= scopeDecisionsMax {
				out.WriteString(d)
				continue
			}
			left++
			if !named[f.Path] {
				named[f.Path] = true
				if where.Len() > 0 {
					where.WriteString(", ")
				}
				where.WriteString(scopeRel(project, f.Path))
			}
		}
	}
	s := out.String()
	if s != "" {
		s += "\n"
	}
	if left > 0 {
		verb := " is"
		if left > 1 {
			verb = "s are"
		}
		s += "\n" + strconv.Itoa(left) + " more decision" + verb + " left out of this brief (past " +
			strconv.Itoa(scopeDecisionsMax) + " bytes): read " + where.String() + ".\n"
	}
	return s
}

// scopeLines is data's lines, as awk splits them, with each line that is no decision made "": a fence
// line, a line inside a fence, one with no mark outside its code spans, and in the story (doneWhen
// true) one from its **Done when** line, up to the next bold line or heading.
func scopeLines(data []byte, story bool) []string {
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	fence, dw := false, false
	for i, l := range lines {
		lines[i] = ""
		if strings.HasPrefix(strings.TrimLeft(l, " "), scopeFence) {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if strings.HasPrefix(l, scopeBold) || strings.HasPrefix(l, scopeHeading) {
			dw = story && strings.HasPrefix(l, scopeDoneWhen)
		}
		if !dw && scopeMarkRE.MatchString(scopeSpanRE.ReplaceAllString(l, "")) {
			lines[i] = l
		}
	}
	return lines
}

// scopeCut is line cut to scopeDecisionMax bytes with "…", backed off while the byte after the cut is a
// UTF-8 continuation byte, so no character is split; a line that fits is as it was.
func scopeCut(line string) string {
	if len(line) <= scopeDecisionMax {
		return line
	}
	n := scopeDecisionMax
	for n > 0 && line[n] >= scopeUTF8Cont && line[n] < scopeUTF8Lead {
		n--
	}
	return line[:n] + scopeEllipsis
}

// scopeRel is path relative to project, as given when it is outside it.
func scopeRel(project, path string) string {
	return strings.TrimPrefix(path, project+"/")
}
