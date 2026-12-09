// Package boardpr holds board-pr open's warning for a code story that no plan wrote. A lead who
// writes a build's stories by hand, outside /plan-epic, skips its survey, skeptics, codex pass and
// critic, and nothing else notices. The warning never refuses the PR: filing a fix from an issue by
// hand is normal. Each function takes what the caller read; none reads a file.
package boardpr

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// storiesDir is the board's folder of story files, after the board's own path.
const storiesDir = "stories/"

// storyExt ends every story file's name.
const storyExt = ".md"

// readme is the stories folder's README, which is no story.
const readme = "README.md"

// added is git diff --name-status's status for a new file.
const added = "A"

// codeKind is the one kind the warning is for: lead, docs and chore stories need no plan's review.
const codeKind = "code"

// fixTrue is the fix: value that marks a story filed to fix something, which needs no plan.
const fixTrue = "true"

// leadFile is the answer /plan-epic's lead agent writes under .swarm/<epic>/: the plan's stories.
const leadFile = "lead.json"

// fmDelimiter opens and closes a story's front matter.
const fmDelimiter = "---"

// issuePattern is a link to a GitHub issue: a story filed from one names it in its body.
const issuePattern = `https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/issues/[0-9]+`

// epicPattern is an epic slug safe to put in a path: no slash, and no leading dot, so never ..
const epicPattern = `^[A-Za-z0-9][A-Za-z0-9_.-]*$`

var (
	issueLink = regexp.MustCompile(issuePattern)
	epicSlug  = regexp.MustCompile(epicPattern)
)

// AddedStories returns the story files that changes adds, each as its path in the repo: changes is
// git diff -M --name-status's output (status, tab, path), and rel is the board's path in the repo
// with its trailing slash, or empty for a board at the root. A story file sits right under
// <rel>stories/ and ends .md; the README is none. A rename or copy is no new story.
func AddedStories(changes []byte, rel string) []string {
	var out []string
	for _, line := range strings.Split(string(changes), "\n") {
		status, p, ok := strings.Cut(line, "\t")
		if !ok || status != added {
			continue
		}
		name, ok := strings.CutPrefix(p, rel+storiesDir)
		if !ok || strings.Contains(name, "/") || name == readme || !strings.HasSuffix(name, storyExt) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Slug is the story's slug: its file's name without .md.
func Slug(file string) string { return strings.TrimSuffix(path.Base(file), storyExt) }

// NeedsPlan reports whether story, a story file's bytes, is one a plan should have written: its
// front matter says kind: code, or gives no kind (story_role in bin/lib/build.sh builds that as code),
// it has no fix: true, and its body links no GitHub issue it was filed from.
func NeedsPlan(story []byte) bool {
	kind := value(story, "kind")
	return (kind == "" || kind == codeKind) && value(story, "fix") != fixTrue && !issueLink.Match(body(story))
}

// Epic is the story's epic: value, or empty when it has none.
func Epic(story []byte) string { return value(story, "epic") }

// InScope reports whether epic, a story's epic: value, is the epic of the scope-<scope> plan PR: its
// name made clean as board_pr_names and story_taken (bin/lib) make an epic's file name clean (each
// ASCII capital lower-cased, each run of other characters than a-z and 0-9 turned into one -, and -
// trimmed from both ends) is scope. An empty epic, or one that cleans to nothing, is in no scope.
func InScope(epic, scope string) bool {
	c := clean(epic)
	return c != "" && c == scope
}

// LeadPath is where /plan-epic's lead agent wrote its stories for epic: <swarm>/<epic>/lead.json.
// ok is false, and the path empty, for an epic that is no slug safe to name a folder with: it could
// reach a file outside <swarm>.
func LeadPath(swarm, epic string) (p string, ok bool) {
	if !epicSlug.MatchString(epic) {
		return "", false
	}
	return path.Join(swarm, epic, leadFile), true
}

// Named reports whether lead, the bytes of a plan's lead.json ({stories:[{slug, ...}]}), names slug
// as one of its stories, by an exact match. A file that does not parse names none.
func Named(slug string, lead []byte) bool {
	var plan struct {
		Stories []struct {
			Slug string `json:"slug"`
		} `json:"stories"`
	}
	if json.Unmarshal(lead, &plan) != nil {
		return false
	}
	for _, s := range plan.Stories {
		if s.Slug == slug {
			return true
		}
	}
	return false
}

// Warning is the line board-pr open prints on stderr for a story NeedsPlan holds that no plan named.
func Warning(slug string) string {
	return "board-pr: warning: " + slug + " is a kind: code story that no /plan-epic or /plan-hld run wrote; " +
		"plan its work with /plan-epic <epic>, or, for a fix, give it fix: true or the link to the GitHub issue it was filed from"
}

// Unreadable is the line for a new story file board-pr open could not read, so cannot check.
func Unreadable(file string) string {
	return "board-pr: warning: cannot read " + file + ", so whether a plan wrote it is unknown"
}

// value is the first `<key>:` value in story's front matter, as get_fm reads it, with the spaces
// around it trimmed; empty when there is none.
func value(story []byte, key string) string {
	v, _, _ := frontmatter.Reader{}.GetFMText(story, key)
	return strings.TrimSpace(string(v))
}

// clean is name made clean as board_pr_names's tr and sed make it: see InScope.
func clean(name string) string {
	var b strings.Builder
	dash := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if ('a' <= c && c <= 'z') || ('0' <= c && c <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteByte(c)
			continue
		}
		dash = true
	}
	return b.String()
}

// body is what follows story's front matter: the lines after the second line that is exactly ---.
// A story with no closing --- has no front matter, so all of it is body.
func body(story []byte) []byte {
	rest := story
	for seen := 0; len(rest) > 0; {
		line, after, _ := bytes.Cut(rest, []byte("\n"))
		rest = after
		if string(line) == fmDelimiter {
			seen++
			if seen == 2 {
				return rest
			}
		}
	}
	return story
}
