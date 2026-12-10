package leadqueue

// outage.go is wait --lead's read of a pane whose turn ended on a network error: the machine lost its
// network (a DNS failure, a reset connection, a timeout), so Claude Code could not reach the API. Once
// the network answers again, wait --lead resumes it as it does a sleep stop, and a resume tell goes to
// it at once. The binary's _stuck-kinds entry asks whether the network answers, by dialing the host
// OutageHost names, only when a pane shows such a stop.

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/screen"
)

// KindOutage is an API error stop on a network error, read while the network answers.
const KindOutage = "outage"

// outageCauses are the words a network error's `API Error:` line holds: Node's error codes for a
// failed DNS lookup, a reset, refused or unreachable connection and a timeout, and Claude Code's own
// words for the same.
var outageCauses = []string{
	"ENOTFOUND", "EAI_AGAIN", "ECONNRESET", "ECONNREFUSED", "ETIMEDOUT", "ENETUNREACH", "EHOSTUNREACH",
	"Can't reach the API server", "Connection error", "Request timed out",
}

// The hosts OutageHost names when no base URL is set, and the ports it dials.
const (
	outageAnthropicHost = "api.anthropic.com"
	outageBedrockHost   = "bedrock-runtime.%s.amazonaws.com"
	outageBedrockRegion = "us-east-1"
	outageFoundryHost   = ".services.ai.azure.com"
	outageVertexHost    = "%s-aiplatform.googleapis.com"
	outageVertexGlobal  = "aiplatform.googleapis.com"
	outageHTTPSPort     = "443"
	outageHTTPPort      = "80"
)

// OutageStop reports whether text, a pane read, shows its turn ended on a network error: screen's
// api-error stop whose line holds one of outageCauses. That stop is the last APIStop line, since an
// api-error kind means the turn's last stop line is one, and no later APIStop line can follow it.
func OutageStop(text string) bool {
	if screen.StuckKind(text) != screen.KindAPIError {
		return false
	}
	stop := ""
	for _, l := range strings.Split(text, "\n") {
		if screen.APIStop.MatchString(l) {
			stop = l
		}
	}
	for _, c := range outageCauses {
		if strings.Contains(stop, c) {
			return true
		}
	}
	return false
}

// OutageKind is the kind _stuck-kinds prints for text, kind being screen.LeadKind's for it: KindOutage,
// with kind's manual mark kept, when the turn ended on a network error (OutageStop) and up says the
// network answers; else kind. up is asked only for such a stop, so a run with none dials nothing.
// While the network does not answer the stop stays api-error: a resume then would end on the same error.
func OutageKind(kind, text string, up func() bool) string {
	base, mark := strings.CutSuffix(kind, screen.ManualMark)
	if base != screen.KindAPIError || !OutageStop(text) || !up() {
		return kind
	}
	if mark {
		return KindOutage + screen.ManualMark
	}
	return KindOutage
}

// OutageHost is the host:port the probe dials for the API the agents call, as getenv gives Claude
// Code's settings. On Bedrock (CLAUDE_CODE_USE_BEDROCK)
// ANTHROPIC_BEDROCK_BASE_URL's, else the bedrock-runtime host of AWS_REGION (us-east-1 when unset); on
// Vertex (CLAUDE_CODE_USE_VERTEX) ANTHROPIC_VERTEX_BASE_URL's, else the aiplatform host of
// CLOUD_ML_REGION (the global one when unset or global); on Foundry (CLAUDE_CODE_USE_FOUNDRY)
// ANTHROPIC_FOUNDRY_BASE_URL's, else ANTHROPIC_FOUNDRY_RESOURCE's services.ai.azure.com host; with no
// provider on, ANTHROPIC_BASE_URL's host, else api.anthropic.com (a Foundry with neither also takes it). A flag is on only as 1 or true, as agent_env_names (bin/lib/agents.sh) reads it.
// With HTTPS_PROXY (or https_proxy; HTTP_PROXY or http_proxy for an http API URL) set, and NO_PROXY (or no_proxy) not naming the API's host, the
// probe dials the proxy instead, as Claude Code reaches the API through it. A URL with no port takes
// 443, or 80 for http; a URL with no host (or no scheme) is passed over.
func OutageHost(getenv func(string) string) string {
	api, plain := outageAPI(getenv)
	keys := []string{"HTTPS_PROXY", "https_proxy"}
	if plain {
		keys = []string{"HTTP_PROXY", "http_proxy"}
	}
	proxy := outageURLHost(outageEnv(getenv, keys...))
	if proxy == "" || outageBypass(outageEnv(getenv, "NO_PROXY", "no_proxy"), api) {
		return api
	}
	return proxy
}

// outageAPI is the API's host:port, as OutageHost gives it with no proxy, and whether its URL is http.
func outageAPI(getenv func(string) string) (string, bool) {
	url := func(key string) (string, bool) {
		return outageURLHost(getenv(key)), strings.HasPrefix(getenv(key), "http://")
	}
	on := func(key string) bool { v := getenv(key); return v == "1" || v == "true" }
	switch {
	case on("CLAUDE_CODE_USE_BEDROCK"):
		if h, plain := url("ANTHROPIC_BEDROCK_BASE_URL"); h != "" {
			return h, plain
		}
		region := getenv("AWS_REGION")
		if region == "" {
			region = outageBedrockRegion
		}
		return outageHostPort(strings.Replace(outageBedrockHost, "%s", region, 1)), false
	case on("CLAUDE_CODE_USE_VERTEX"):
		if h, plain := url("ANTHROPIC_VERTEX_BASE_URL"); h != "" {
			return h, plain
		}
		if region := getenv("CLOUD_ML_REGION"); region != "" && region != "global" {
			return outageHostPort(strings.Replace(outageVertexHost, "%s", region, 1)), false
		}
		return outageHostPort(outageVertexGlobal), false
	case on("CLAUDE_CODE_USE_FOUNDRY"):
		if h, plain := url("ANTHROPIC_FOUNDRY_BASE_URL"); h != "" {
			return h, plain
		}
		if r := getenv("ANTHROPIC_FOUNDRY_RESOURCE"); r != "" {
			return outageHostPort(r + outageFoundryHost), false
		}
	default:
		if h, plain := url("ANTHROPIC_BASE_URL"); h != "" {
			return h, plain
		}
	}
	return outageHostPort(outageAnthropicHost), false
}

// outageEnv is the first of keys getenv gives a value for, or "".
func outageEnv(getenv func(string) string, keys ...string) string {
	for _, k := range keys {
		if v := getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// outageURLHost is raw's host:port, its port 443 (80 for http) when it names none, or "" for a URL
// with no scheme or no host. A user:password@ before the host is dropped.
func outageURLHost(raw string) string {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	if _, after, at := strings.Cut(host, "@"); at {
		host = after
	}
	switch {
	case host == "":
		return ""
	case !strings.HasSuffix(host, "]") && strings.Contains(host, ":"):
		return host
	case scheme == "http":
		return host + ":" + outageHTTPPort
	}
	return outageHostPort(host)
}

// outageBypass reports whether noProxy, a comma-separated NO_PROXY list, names api's host: * names
// every host, and an entry names its own host and every host under it (a leading dot or *. dropped); an
// entry with a port (host:port) names that host on that port alone. Names compare in lower case.
func outageBypass(noProxy, api string) bool {
	api = strings.ToLower(api)
	host := api
	if i := strings.LastIndex(api, ":"); i >= 0 {
		host = api[:i]
	}
	for _, e := range strings.Split(noProxy, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "*" {
			return true
		}
		e = strings.TrimPrefix(strings.TrimPrefix(e, "*"), ".")
		name := host
		if !strings.HasSuffix(e, "]") && strings.Contains(e, ":") {
			name = api // an entry with a port names that port alone
		}
		if e != "" && (name == e || strings.HasSuffix(name, "."+e)) {
			return true
		}
	}
	return false
}

// outageHostPort is host with outageHTTPSPort after it, or "" for no host.
func outageHostPort(host string) string {
	if host == "" {
		return ""
	}
	return host + ":" + outageHTTPSPort
}
