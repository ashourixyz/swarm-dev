package guard

import (
	"fmt"
	"regexp"
	"strings"
)

// The kinds of the guard's two refusals, as an events.tsv incident line names them before the form.
const (
	verdictBlockedKind = "merge-blocked"
	verdictUnsafeKind  = "guard-blocked"
)

// verdictStart starts every refusal's message, before its form.
const verdictStart = "merge-guard: blocked ("

// verdictMergeText follows a Blocked's form in its message: the hook's MESSAGE past its {}.
const verdictMergeText = "). In a swarm project only `swarm.sh merge <PR URL>`, run alone,\n" +
	"merges a PR (docs/reference.md § Merging). Text that only mentions a merge, such as a PR body, can go\n" +
	"through the Write tool or --body \"$(cat <<'EOF' ... EOF)\"."

// Blocked is the guard's refusal of a merge any way but a lone swarm.sh merge, the hook's Blocked. Its
// form names the way, such as gh pr merge or a merge written to a file. text is its whole message where
// its rule gives one, or "" for the hook's.
type Blocked struct{ form, text string }

// NewBlocked is the refusal of a merge whose way form names.
func NewBlocked(form string) *Blocked { return &Blocked{form: form} }

// Error is b's own text, or the hook's message for its form.
func (b *Blocked) Error() string {
	if b.text != "" {
		return b.text
	}
	return verdictStart + b.form + verdictMergeText
}

// Form names the way b merges, as b's events.tsv line names it.
func (b *Blocked) Form() string { return b.form }

// Kind is the kind b's events.tsv line gives before its form.
func (b *Blocked) Kind() string { return verdictBlockedKind }

// Unsafe is the guard's refusal of a command that can lose work, or that a swarm agent must not run, the
// hook's Unsafe. NewUnsafe alone makes one, from its form's entry in verdictForms.
type Unsafe struct{ form, fix, rewrite string }

// Error is the hook's message for u: its form and fix, then, where its rule could write it, the command
// rewritten in the allowed form, on lines of its own.
func (u *Unsafe) Error() string {
	text := verdictStart + u.form + "). " + u.fix + "."
	if u.rewrite != "" {
		text += "\nRun it as:\n" + u.rewrite
	}
	return text
}

// Form names the command u refuses, as u's events.tsv line names it.
func (u *Unsafe) Form() string { return u.form }

// Kind is the kind u's events.tsv line gives before its form.
func (u *Unsafe) Kind() string { return verdictUnsafeKind }

// verdictForm is one form the guard refuses as Unsafe.
type verdictForm struct {
	fix       string // its fix: verdictFound stands for what its rule found, and "" means its rule gives the fix whole
	losesWork bool   // the command can lose work, another session's included, where the others break a rule of the swarm's
	rewrites  bool   // its rule gives the command rewritten in the allowed form, or "" when it cannot be (CdRewrite)
}

// verdictFound stands in a fix for what the form's rule found.
const verdictFound = "%s"

// verdictMainFix is the fix for an agent's git that moves or resets the project's main checkout.
const verdictMainFix = "A swarm agent never moves or resets the project's main checkout: run it in a worktree"

// verdictDropFix is the fix for a git that would drop work in the main checkout, which takes the paths it drops.
const verdictDropFix = "It drops " + verdictFound + ": commit them in a board PR, or back them up with cp"

// verdictForms is the table of the guard's Unsafe forms, by the name each refusal gives. A form whose rule
// gives its fix (StopKill's reason, StoryMergeRefusal) holds none here, so that text has one copy.
var verdictForms = map[string]verdictForm{
	"cd before ;": {
		fix: "If the cd fails, the rest runs where you were: use `cd <dir> || exit 1 &&`", losesWork: true, rewrites: true,
	},
	"git checkout in the main checkout":                     {fix: verdictMainFix, losesWork: true},
	"git switch in the main checkout":                       {fix: verdictMainFix, losesWork: true},
	"git restore in the main checkout":                      {fix: verdictMainFix, losesWork: true},
	"git stash in the main checkout":                        {fix: verdictMainFix, losesWork: true},
	"git clean in the main checkout":                        {fix: verdictMainFix, losesWork: true},
	"git reset in the main checkout":                        {fix: verdictMainFix, losesWork: true},
	"git reset --hard would drop work in the main checkout": {fix: verdictDropFix, losesWork: true},
	"git restore would drop work in the main checkout":      {fix: verdictDropFix, losesWork: true},
	"git clean would drop work in the main checkout":        {fix: verdictDropFix, losesWork: true},
	"git checkout over uncommitted changes": {
		fix: "git checkout drops them: back up with cp, then restore from the copy", losesWork: true,
	},
	StopFormPattern: {losesWork: true},
	"gh pr checks loop": {
		fix: "Wait on CI with `swarm.sh wait-pr <PR URL>` in the background: it exits on red, on a conflict and at a deadline",
	},
	"make test with no TESTS": {
		fix: "It runs the whole suite, for an hour or more: run `scripts/select-tests.sh --run` for the tests your " +
			"change maps to, or `make test TESTS=<files>`. CI's sharded run is the full suite",
	},
	StopFormSignal:                    {},
	"merge of another story's branch": {},
}

// NewUnsafe is the refusal of form, made from its entry in verdictForms. It is the one way to make an
// Unsafe, so no rule raises a form the table lacks. found is what the form's rule found as it raised it:
// the paths a drop names, where the fix takes them; the whole fix, where the entry holds none (StopKill's
// reason for its two forms, StoryMergeRefusal for a merge of another story's branch); the command
// rewritten (CdRewrite), or "" when it cannot be, for cd before ;; and "" for every other form. A form the
// table lacks, or a found its entry does not take, gives an error that is no Unsafe.
func NewUnsafe(form, found string) error {
	f, ok := verdictForms[form]
	if !ok {
		return fmt.Errorf("guard: %q is no form in the table of Unsafe forms", form)
	}
	if f.rewrites {
		return &Unsafe{form: form, fix: f.fix, rewrite: found}
	}
	fix := f.fix
	if fix == "" {
		fix = verdictFound
	}
	if strings.Contains(fix, verdictFound) != (found != "") {
		return fmt.Errorf("guard: %q does not fit the fix of the form %q", found, form)
	}
	return &Unsafe{form: form, fix: strings.Replace(fix, verdictFound, found, 1)}
}

// verdictSimpleCD is the hook's SIMPLE_CD, matched whole: a leading cd with one argument, a bare word or
// one quoted with no quote inside, then a ;, then the rest, its trailing blanks left out of it.
var verdictSimpleCD = regexp.MustCompile(`^cd[ \t]+([^` + PySpaceSet + `;&|<>()'"\\#]+|"[^"\\` + "`" + `]*"|'[^']*')` +
	`[ \t]*;[ \t]*([^` + PySpaceSet + `#].*?)[ \t]*$`)

// CdRewrite is the hook's cd_rewrite: code as `cd <dir> || exit 1 && <rest>` when it is `cd <dir>;
// <rest>`, a leading cd with one argument, then the code's only ;, and a rest on one line that runs no
// lone & (which would put the cd in a background subshell), is no comment and has no backslash (trimming
// the code could drop an escaped space at its end). It is "" for anything else, which keeps the plain
// refusal.
func CdRewrite(code string) string {
	m := verdictSimpleCD.FindStringSubmatch(PyStrip(code))
	if m == nil || strings.Count(code, ";") != 1 || strings.Contains(code, "\n") || strings.Contains(m[2], `\`) ||
		verdictLoneAmp(m[2]) {
		return ""
	}
	return "cd " + m[1] + " || exit 1 && " + m[2]
}

// verdictLoneAmp is the hook's LONE_AMP search, in code since RE2 has no look-behind: whether s holds a &
// that backgrounds a command, one with no &, <, > or | before it and no & or > after it, so not &&, >&,
// &>, <& or |&.
func verdictLoneAmp(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '&' || (i > 0 && strings.IndexByte("&<>|", s[i-1]) >= 0) ||
			(i+1 < len(s) && strings.IndexByte("&>", s[i+1]) >= 0) {
			continue
		}
		return true
	}
	return false
}
