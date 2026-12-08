package codexstart

import "testing"

// TestProvider goes red if Provider reads a provider past the first table, drops a quote rule, or
// stops taking only the top-level model_provider line.
func TestProvider(t *testing.T) {
	cases := []struct{ name, config, want string }{
		{"no config file", "", ""},
		{"bedrock", "model_provider = \"bedrock\"\n", "bedrock"},
		{"amazon-bedrock in single quotes", "model_provider = 'amazon-bedrock'\n", "amazon-bedrock"},
		{"openai", "model = \"o3\"\nmodel_provider = \"openai\"\n", "openai"},
		{"only inside a profiles table", "model = \"o3\"\n[profiles.aws]\nmodel_provider = \"bedrock\"\n", ""},
		{"a comment after the value", "# x\nmodel_provider = \"bedrock\"  # the lead's Mac\n[model_providers.bedrock]\n", "bedrock"},
		{"an indented table ends the top level", "  [x]\nmodel_provider = \"bedrock\"\n", ""},
		{"unquoted, kept whole", "  model_provider\t=  bedrock # c\n", "bedrock # c"},
		{"no space round the equals, last line with no newline", "model_provider=\"openai\"", "openai"},
		{"the first line wins", "model_provider = \"a\"\nmodel_provider = \"b\"\n", "a"},
		{"a longer key is another key", "model_providers = \"bedrock\"\nmodel_provider_x = \"bedrock\"\n", ""},
		{"an unclosed quote keeps the rest", "model_provider = \"bedrock\n", "bedrock"},
		{"a CRLF line keeps its carriage return unquoted", "model_provider = bedrock\r\n", "bedrock\r"},
		{"the first = splits, not a later one", "model_provider = \"a=b\"\n", "a=b"},
	}
	for _, c := range cases {
		if got := Provider(c.config); got != c.want {
			t.Errorf("%s: Provider(%q) = %q, want %q", c.name, c.config, got, c.want)
		}
	}
}

// TestWebSearch goes red if codex_web = off stops turning search off, if live stops searching on a
// provider that can, or if a Bedrock provider stops turning it off.
func TestWebSearch(t *testing.T) {
	cases := []struct {
		setting, provider, want string
		says                    bool
	}{
		{"off", "openai", Disabled, false},
		{"off", "bedrock", Disabled, false},
		{"live", "openai", Live, false},
		{"live", "", Live, false},
		{"", "openai", Live, false},
		{"live", "bedrock", Disabled, true},
		{"live", "amazon-bedrock", Disabled, true},
		{"", "amazon-bedrock", Disabled, true},
		{"live", "Bedrock", Live, false},
		{"live", "bedrock\r", Live, false},
	}
	for _, c := range cases {
		if got := WebSearch(c.setting, c.provider); got != c.want {
			t.Errorf("WebSearch(%q, %q) = %q, want %q", c.setting, c.provider, got, c.want)
		}
		if got := SaysWhy(c.setting, c.provider); got != c.says {
			t.Errorf("SaysWhy(%q, %q) = %v, want %v", c.setting, c.provider, got, c.says)
		}
	}
}
