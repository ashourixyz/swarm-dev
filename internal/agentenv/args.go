package agentenv

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// argsDenyMerge is the tool no agent may call, a conductor with merge = agent included: it merges
// through swarm.sh merge, whose gh the guard never reaches. `gh api` could still merge, so the briefs
// say it too.
const argsDenyMerge = "Bash(gh pr merge:*)"

// ArgsReviewFallback is the fallback reviewer's role. It stands in for codex's read-only sandbox, so
// it gets no file tools and no commit or push (argsFallbackDeny).
const ArgsReviewFallback = "review-fallback"

// argsFallbackDeny are the tools ArgsReviewFallback may not call beside argsDenyMerge.
var argsFallbackDeny = []string{"Edit", "Write", "NotebookEdit", "Bash(git commit:*)", "Bash(git push:*)"}

// The variables --settings gives a builder whose project sets builder_subagent_model: without the
// _FORCE one, the model setting leaves an Explore subagent on the parent's model (opusplan-spike).
const (
	argsSubagentModel      = "CLAUDE_CODE_SUBAGENT_MODEL"
	argsSubagentModelForce = "CLAUDE_CODE_SUBAGENT_MODEL_FORCE"
)

// Claude is what a Claude agent's start flags are built from.
type Claude struct {
	Name, Role, Model, Effort string
	// SubagentModel is the builder_subagent_model setting, empty when unset.
	SubagentModel string
	// BuilderRoles are bin/swarm.sh's BUILDER_ROLES, the roles SubagentModel applies to.
	BuilderRoles []string
}

// ClaudeFlags are the flags a Claude agent starts with, in the order bash's start_agent gave them:
// --model, --effort, --permission-mode auto, --disallowedTools with argsDenyMerge (and
// argsFallbackDeny for ArgsReviewFallback), then --settings. The session's env goes through
// --settings, since herdr passes no env: SwarmAgent, set to the agent's name, tells the plugin's guard
// hook (hooks/merge-guard.sh) the session is an agent's, kept out of the main checkout; a role in
// BuilderRoles also gets argsSubagentModel and argsSubagentModelForce when SubagentModel is set.
func ClaudeFlags(c Claude) []string {
	deny := []string{argsDenyMerge}
	if c.Role == ArgsReviewFallback {
		deny = append(deny, argsFallbackDeny...)
	}
	env := []string{SwarmAgent, c.Name}
	if c.SubagentModel != "" && slices.Contains(c.BuilderRoles, c.Role) {
		env = append(env, argsSubagentModel, c.SubagentModel, argsSubagentModelForce, "1")
	}
	flags := append([]string{"--model", c.Model, "--effort", c.Effort, "--permission-mode", "auto", "--disallowedTools"}, deny...)
	return append(flags, "--settings", argsSettings(env))
}

// RestoreFile is the restore data file of the session whose resume files are named key, in resumeDir.
// The paths are joined as text, never cleaned, so resumeDir's own spelling stays.
func RestoreFile(resumeDir, key string) string { return resumeDir + "/" + key + ".restore" }

// ResumeArgv is what herdr runs to resume a Claude agent after a restart: the _restore entry of binary,
// a swarm binary's absolute path, over data, the agent's RestoreFile, then claude with session as its
// --resume and as it started, so the restart keeps every flag, the guards included. env comes first, as
// herdr refuses a command whose first word is a path (ResumeRefusal).
// ponytail: env reads a binary path with a = in it as an assignment, so that pane's restore fails;
// swarm.sh restart reopens it. A name on the pane's PATH would lift that.
func ResumeArgv(binary, data, session string, flags []string) []string {
	return append([]string{"env", binary, "_restore", data, "claude", "--resume", session}, flags...)
}

// CodexArgs is a pane codex's sandbox. A planning codex (outDir set: its tab's output dir) must write
// its one answer file, and read-only made it ask the user for every write, so it runs workspace-write
// rooted (-C) at outDir: it reads as before and writes only there. Any other codex stays read-only.
// Codex asks whether to trust a folder inside a git repo it has not trusted, and the start then fails
// as not ready, its brief never sent, so the repo at root is trusted for this session only: a -c
// override, never written to codex's config.toml. It is an inline table, as a dotted key would split a
// path holding a dot. A root that is empty, that the user marked untrusted in codex's own config
// (distrusted), or that argsTrustable refuses gets no override.
func CodexArgs(outDir, root string, distrusted bool) []string {
	args := []string{"-s", "read-only"}
	if outDir != "" {
		args = []string{"-s", "workspace-write", "-C", outDir}
	}
	if root != "" && !distrusted && argsTrustable(root) {
		args = append(args, "-c", `projects={"`+root+`"={trust_level="trusted"}}`)
	}
	return args
}

// argsTrustable reports whether root can go inside the override's TOML string as it is: no quote, no
// backslash and no control character (bash's *[\"\\[:cntrl:]]*), and valid UTF-8, which TOML requires.
func argsTrustable(root string) bool {
	return utf8.ValidString(root) && !strings.ContainsFunc(root, func(r rune) bool {
		return r == '"' || r == '\\' || unicode.IsControl(r)
	})
}

// argsSettings is the --settings JSON for env's name and value pairs, {"env":{...}} in their order,
// byte for byte as bash's python3 json.dumps with separators (",", ":") wrote it.
func argsSettings(env []string) string {
	var b strings.Builder
	b.WriteString(`{"env":{`)
	for i := 0; i+1 < len(env); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		argsJSONString(&b, env[i])
		b.WriteByte(':')
		argsJSONString(&b, env[i+1])
	}
	b.WriteString("}}")
	return b.String()
}

// argsJSONEscapes are the escapes Python's json.dumps writes by name.
var argsJSONEscapes = map[rune]string{'"': `\"`, '\\': `\\`, '\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`}

// argsJSONString writes s as Python's json.dumps writes a str with ensure_ascii: printable ASCII as
// it is, the escapes argsJSONEscapes names, every other character as \u and four lowercase hex digits
// (a surrogate pair past U+FFFF). A byte that is not UTF-8 is written as Python's argv decoding
// (surrogateescape) left it, \udc and the byte.
func argsJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch e, named := argsJSONEscapes[r]; {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(b, `\udc%02x`, s[i])
		case named:
			b.WriteString(e)
		case r >= ' ' && r <= '~':
			b.WriteRune(r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		default:
			fmt.Fprintf(b, `\u%04x`, r)
		}
		i += size
	}
	b.WriteByte('"')
}
