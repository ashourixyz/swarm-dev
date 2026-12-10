package leadqueue

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/screen"
)

// outagePane is a pane whose turn ended on stop, the input box under it.
func outagePane(stop string) string {
	return "⏺ Running the tests.\n" + stop + "\n\n────────\n❯ \n────────\n"
}

// outageENOTFOUND is the stop four agents sat on through the 2026-12-08 outage.
const outageENOTFOUND = "⏺ API Error: Can't reach the API server (ENOTFOUND)"

// outageUp is a stub network that answers as up says, counting how often it was asked.
func outageUp(up bool, asked *int) func() bool {
	return func() bool { *asked++; return up }
}

// If OutageKind resumes a network stop while the network is down, or never once it answers, or asks
// the network for any other stop, these go red.
func TestOutageKindWaitsForTheNetwork(t *testing.T) {
	cases := []struct {
		name, text string
		up         bool
		want       string
		asks       int
	}{
		{"ENOTFOUND, the network down", outagePane(outageENOTFOUND), false, screen.KindAPIError, 1},
		{"ENOTFOUND, the network up", outagePane(outageENOTFOUND), true, KindOutage, 1},
		{"ECONNRESET, the network up", outagePane("⏺ API Error: read ECONNRESET"), true, KindOutage, 1},
		{"a timeout, the network up", outagePane("⏺ API Error: Request timed out."), true, KindOutage, 1},
		{"a server error", outagePane("⏺ API Error: 500 Internal server error"), true, screen.KindAPIError, 0},
		{"the sleep stop", outagePane("⏺ API Error: " + screen.SleepStop + "."), true, screen.KindSleep, 0},
		// The resume was taken: a prompt after the stop starts a new turn, so the stop is over.
		{"a resumed turn", outagePane(outageENOTFOUND + "\n❯ carry on\n⏺ Carrying on."), true, screen.KindNone, 0},
	}
	for _, c := range cases {
		asked := 0
		got := OutageKind(screen.LeadKind(c.text), c.text, outageUp(c.up, &asked))
		if got != c.want || asked != c.asks {
			t.Errorf("%s: OutageKind = %q, the network asked %d times; want %q and %d", c.name, got, asked, c.want, c.asks)
		}
	}
	asked := 0
	if got := OutageKind(screen.KindAPIError+screen.ManualMark, outagePane(outageENOTFOUND), outageUp(true, &asked)); got != "outage:m" {
		t.Errorf("an outage over the manual-mode footer: OutageKind = %q, want outage:m", got)
	}
}

// If OutageHost stops following Claude Code's provider settings, an agent's API is never asked, so
// its outage is never resumed (or is resumed while its API is down): these go red.
func TestOutageHost(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"no settings", nil, "api.anthropic.com:443"},
		{"a base URL", map[string]string{"ANTHROPIC_BASE_URL": "https://proxy.example/v1"}, "proxy.example:443"},
		{"a base URL with a port", map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:8080"}, "127.0.0.1:8080"},
		{"an http base URL", map[string]string{"ANTHROPIC_BASE_URL": "http://proxy.example"}, "proxy.example:80"},
		{"a base URL with no scheme", map[string]string{"ANTHROPIC_BASE_URL": "proxy.example"}, "api.anthropic.com:443"},
		{"Bedrock", map[string]string{"CLAUDE_CODE_USE_BEDROCK": "1", "AWS_REGION": "eu-west-2"}, "bedrock-runtime.eu-west-2.amazonaws.com:443"},
		{"Bedrock with no region", map[string]string{"CLAUDE_CODE_USE_BEDROCK": "1"}, "bedrock-runtime.us-east-1.amazonaws.com:443"},
		{"Foundry", map[string]string{"CLAUDE_CODE_USE_FOUNDRY": "1", "ANTHROPIC_FOUNDRY_RESOURCE": "res"}, "res.services.ai.azure.com:443"},
		{"Bedrock turned off", map[string]string{"CLAUDE_CODE_USE_BEDROCK": "0", "CLAUDE_CODE_USE_FOUNDRY": "true", "ANTHROPIC_FOUNDRY_RESOURCE": "res"}, "res.services.ai.azure.com:443"},
		{"Vertex", map[string]string{"CLAUDE_CODE_USE_VERTEX": "1", "CLOUD_ML_REGION": "us-east5"}, "us-east5-aiplatform.googleapis.com:443"},
		{"Vertex's global region", map[string]string{"CLAUDE_CODE_USE_VERTEX": "1", "CLOUD_ML_REGION": "global"}, "aiplatform.googleapis.com:443"},
		{"a proxy", map[string]string{"HTTPS_PROXY": "http://proxy.corp:3128"}, "proxy.corp:3128"},
		{"an http API behind HTTP_PROXY", map[string]string{"ANTHROPIC_BASE_URL": "http://gw.corp:8080", "HTTPS_PROXY": "http://s.corp:1", "http_proxy": "http://p.corp:3128"}, "p.corp:3128"},
		{"an https API ignores HTTP_PROXY", map[string]string{"HTTP_PROXY": "http://p.corp:3128"}, "api.anthropic.com:443"},
		{"Bedrock over a leftover base URL", map[string]string{"CLAUDE_CODE_USE_BEDROCK": "1", "ANTHROPIC_BEDROCK_BASE_URL": "https://bedrock.internal", "ANTHROPIC_BASE_URL": "https://old.gateway"}, "bedrock.internal:443"},
		{"NO_PROXY in another case", map[string]string{"ANTHROPIC_BASE_URL": "https://API.Anthropic.com", "HTTPS_PROXY": "http://p.corp:3128", "NO_PROXY": "api.anthropic.COM"}, "API.Anthropic.com:443"},
		{"a proxy NO_PROXY bypasses", map[string]string{"https_proxy": "http://proxy.corp:3128", "NO_PROXY": "localhost, .anthropic.com"}, "api.anthropic.com:443"},
		{"a proxy NO_PROXY=* bypasses", map[string]string{"HTTPS_PROXY": "http://proxy.corp:3128", "no_proxy": "x.example,*"}, "api.anthropic.com:443"},
		{"a proxy NO_PROXY with the port bypasses", map[string]string{"HTTPS_PROXY": "http://proxy.corp:3128", "NO_PROXY": "api.anthropic.com:443"}, "api.anthropic.com:443"},
		{"a proxy NO_PROXY with another port", map[string]string{"HTTPS_PROXY": "http://proxy.corp:3128", "NO_PROXY": "api.anthropic.com:8443"}, "proxy.corp:3128"},
		{"a proxy NO_PROXY does not name", map[string]string{"HTTPS_PROXY": "http://proxy.corp:3128", "NO_PROXY": "anthropic.co"}, "proxy.corp:3128"},
		{"Foundry's base URL", map[string]string{"CLAUDE_CODE_USE_FOUNDRY": "1", "ANTHROPIC_FOUNDRY_BASE_URL": "https://f.example/anthropic"}, "f.example:443"},
	}
	for _, c := range cases {
		if got := OutageHost(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%s: OutageHost = %q, want %q", c.name, got, c.want)
		}
	}
}
