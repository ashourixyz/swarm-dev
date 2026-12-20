package brief

import "strings"

// This file is the builder brief's rules that other briefs print too, through _rule's table: bash's
// guard_rule (the review agent's and conductor's briefs), sign_rule (the conductor's) and reply_sentence
// (findings_goal and goal_condition) each run their row here. ConfigTrailers is the builder brief's and
// BriefTrailers' (trailers.go).

// The rows' names in _rule's table, bash's function names with dashes.
const (
	sharedGuardName = "guard-rule"
	sharedSignName  = "sign-rule"
	sharedReplyName = "reply-sentence"
)

// sharedSignKey is the config key of the setting sign-rule reads.
const sharedSignKey = "sign_commits"

// sharedSpace is the bytes sed's [[:space:]] trims from each end of a trailer.
const sharedSpace = " \t\n\v\f\r"

func init() {
	registryAdd(sharedGuardName, Rule{Args: "<waits>", Arity: 1, Text: func(_ Input, args []string) (string, string) {
		return GuardRule(args[0]), ""
	}})
	registryAdd(sharedSignName, Rule{Text: func(in Input, _ []string) (string, string) {
		return Rules{SignCommits: in.Setting(sharedSignKey)}.SignRule(), ""
	}})
	registryAdd(sharedReplyName, Rule{Text: func(Input, []string) (string, string) { return ReplySentence(), "" }})
}

// ConfigTrailers is commit_trailers as bash's config_trailers printed it: split at each ';', each part
// with its leading and trailing whitespace trimmed and a newline after it, a blank part kept as an empty
// line; nothing for an empty setting.
func ConfigTrailers(trailers string) string {
	if trailers == "" {
		return ""
	}
	var b strings.Builder
	for part := range strings.SplitSeq(strings.ReplaceAll(trailers, ";", "\n"), "\n") {
		b.WriteString(strings.Trim(part, sharedSpace) + "\n")
	}
	return b.String()
}
