// Package codexstart holds the rules for how a pane codex starts: the web search it gets and the
// fixed flags its command line carries.
package codexstart

import "strings"

// The web_search values a pane codex starts with.
const (
	Live     = "live"
	Disabled = "disabled"
)

// settingLive is the codex_web value that lets a pane codex search. An empty setting reads as it too,
// and any other value (off, the one other value the setting's check lets through) turns search off,
// as bash's ${CFG_codex_web:-live} == live test did.
const settingLive = "live"

// providerKey is the top-level config.toml key that names codex's model provider.
const providerKey = "model_provider"

// space is what awk's [[:space:]] matches in the C locale.
const space = " \t\n\v\f\r"

// bedrockIDs are the provider ids that are Bedrock: codex's built-in amazon-bedrock, and the plain
// bedrock a user's own [model_providers] table may name. No other id is guessed at, so a Bedrock
// provider under another name needs codex_web = off.
var bedrockIDs = []string{"bedrock", "amazon-bedrock"}

// Provider is codex's model_provider as config, the text of codex's config.toml, sets it at the top
// level, read as bash's codex_provider read it with awk. Lines are read up to the first one that
// starts a table ([, after any leading space), so a provider set in a profile is not read. The first
// line that starts `model_provider` (after any leading space), then any space, then `=`, gives the
// value: what follows its first `=` and the space after it. A value that starts with a double or a
// single quote is what lies between that quote and the next of the same kind, so a comment after it
// is dropped; any other value is kept whole. Empty when no such line comes before a table.
func Provider(config string) string {
	for _, line := range strings.Split(config, "\n") {
		rest := strings.TrimLeft(line, space)
		if strings.HasPrefix(rest, "[") {
			return ""
		}
		key, ok := strings.CutPrefix(rest, providerKey)
		if !ok || !strings.HasPrefix(strings.TrimLeft(key, space), "=") {
			continue
		}
		_, v, _ := strings.Cut(line, "=")
		return unquote(strings.TrimLeft(v, space))
	}
	return ""
}

// unquote is v without its quotes, as bash's case over the value cut it: a value that opens with "
// or ' is what lies between that quote and the next of the same kind (all of the rest, when none
// follows); any other value is v.
func unquote(v string) string {
	for _, q := range []string{`"`, `'`} {
		if inner, ok := strings.CutPrefix(v, q); ok {
			inner, _, _ = strings.Cut(inner, q)
			return inner
		}
	}
	return v
}

// Bedrock reports whether provider is one of bedrockIDs, exactly.
func Bedrock(provider string) bool {
	for _, id := range bedrockIDs {
		if provider == id {
			return true
		}
	}
	return false
}

// WebSearch is the web_search value a pane codex starts with, from setting (the codex_web setting)
// and provider (Provider's answer). A setting that lets it search (searchOn) is Live, unless provider
// is Bedrock, where a turn with search on fails ("web search is not supported for this request").
// Every other start is Disabled.
func WebSearch(setting, provider string) string {
	if !searchOn(setting) || Bedrock(provider) {
		return Disabled
	}
	return Live
}

// searchOn reports whether setting lets a pane codex search: live, or empty.
func searchOn(setting string) bool {
	return setting == "" || setting == settingLive
}

// SaysWhy reports whether a start with setting and provider has its search turned off by the
// provider, not by the setting, so the start says so on stderr: a setting that lets it search
// (searchOn) and a Bedrock provider. codex_web = off is the user's own choice, and is not said.
func SaysWhy(setting, provider string) bool {
	return searchOn(setting) && Bedrock(provider)
}
