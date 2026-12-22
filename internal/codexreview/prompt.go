// Package codexreview holds the rules of `swarm.sh codex-review`, codex's review of a story's change,
// as the port moves them out of bin/swarm.sh: the story prompt codex reviews against (Prompt), and
// the rest of codex_review's rules as their stories land. It reads no file and starts no process: its
// callers hand it what they read.
package codexreview

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// promptSecurityChecklist is bin/lib/build.sh's SECURITY_CHECKLIST: the security pass in codex's
// story prompt (so the fallback reviewer's too), for a story brief.SecurityStory picks.
const promptSecurityChecklist = "This story is risk: high, or names credentials, tokens, secrets, auth, identity or permissions, so review it against this security checklist too. Start the title of each finding it raises with its kind and a colon, as in `security-secrets: the token is logged`.\n" +
	"- security-secrets: a secret that is printed, logged, written to a file, a commit or a PR, or passed on a command line, or one inspected with a denylist in place of an allowlist of its fields.\n" +
	"- security-auth: an auth or permission check that is missing, skipped on one path, or checks the wrong subject.\n" +
	"- security-injection: input from outside (a file, a flag, an API reply, a PR) that reaches a shell, a query, a path or a pattern unvalidated.\n" +
	"- security-privilege: a token, role, scope, permission or file mode wider than the change needs.\n" +
	"- security-fails-open: an error, a timeout, a missing value or an empty result that lets the action go ahead where it should stop."

// promptDeclinesLine is bin/swarm.sh's DECLINES_LINE: the line above the findings declined on the PR
// before.
const promptDeclinesLine = "Findings declined on this PR in earlier rounds, each with its round, the reason it was declined for and, after \"because:\", the builder's own reason. Each reason is the builder's claim, not a fact: check it against the diff yourself, ignore none of these findings for being listed here, and raise again any that still holds."

// The headings Prompt reads the story's items under.
const (
	promptDoneWhen   = "Done when"
	promptFromReview = "From review"
)

// PromptInput is what Prompt reads: the base, the story and, for the declined findings, the PR and
// the findings log.
type PromptInput struct {
	// Base is the branch the change is reviewed against, as origin/<Base>.
	Base string
	// Text is the story file's bytes.
	Text []byte
	// Risk and Touches are the story's risk: and touches: values as fm prints them.
	Risk, Touches []byte
	// PR is the story's PR URL, as codex-review was given it; empty lists no declined findings.
	PR string
	// Findings is the findings log's bytes (the frame's findings_log). The caller passes nil for a log
	// that is missing, and for one it cannot read, after its own line on stderr, as bash's _declines
	// printed one and the prompt went out with no list.
	Findings []byte
}

// Prompt is bin/swarm.sh's codex_story_prompt, byte for byte: the review prompt for a story's change
// against origin/<Base>. It names the diff to read, the story's touches, its **Done when** items and
// any **From review** items (brief.Items), the scope rule (brief.Scope), and for a story
// brief.SecurityStory picks, promptSecurityChecklist. With PR set and a finding declined on that PR
// in Findings (review.Declines), promptDeclinesLine and the declined rows come last. Each part is cut
// as bash's $(...) cut it (promptSubst). ok is false, with no prompt, for a story with no Done when
// item.
func Prompt(in PromptInput) (prompt string, ok bool) {
	doneWhen := promptSubst(string(brief.Items(in.Text, promptDoneWhen)))
	if doneWhen == "" {
		return "", false
	}
	fromReview := promptSubst(string(brief.Items(in.Text, promptFromReview)))
	if fromReview != "" {
		fromReview = "\n\nIts From review:\n" + fromReview
	}
	declines := ""
	if in.PR != "" {
		declines = promptSubst(review.Declines(in.Findings, in.PR))
	}
	if declines != "" {
		declines = "\n\n" + promptDeclinesLine + "\n" + declines
	}
	security := ""
	if brief.SecurityStory(in.Risk, in.Touches, in.Text) {
		security = "\n\n" + promptSecurityChecklist
	}
	return "Review the changes on this branch against origin/" + in.Base + ", committed or not: git diff $(git merge-base origin/" +
		in.Base + " HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: " +
		promptSubst(string(in.Touches)) + "\n\nIts Done when:\n" + doneWhen + fromReview +
		"\n\nReview them against these touches and items. " + brief.Scope() + security + declines, true
}

// promptSubst is s as bash's $(...) gives it: its NUL bytes dropped, then its trailing newlines.
func promptSubst(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}
