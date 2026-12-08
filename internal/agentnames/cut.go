// Package agentnames holds the rules for the names swarm.sh gives its agents.
package agentnames

// dash stands in for each byte a name may not hold.
const dash = '-'

// lead goes first in a name that does not start with a letter.
const lead = 's'

// Cut is bash's agent_name in bin/swarm.sh, and v0.40.0's lead-stop hook's name(), with the length as a
// parameter: the agent name for name, at most limit bytes long.
// It works per byte, as tr does in the C locale and GNU tr does in any: an ASCII upper-case letter is
// lowered, each byte outside [a-z0-9_-] becomes one dash, so é gives two, and an s goes first when the
// result does not start with a letter. It then keeps the first limit bytes, and none for a limit
// below 1.
// It is not report.AgentNameCut, which works per code point as Python does.
func Cut(name string, limit int) string {
	b := make([]byte, 0, len(name)+1)
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if !allowed(c) {
			c = dash
		}
		b = append(b, c)
	}
	if len(b) == 0 || b[0] < 'a' || b[0] > 'z' {
		b = append([]byte{lead}, b...)
	}
	if limit < 0 {
		limit = 0
	}
	if len(b) > limit {
		b = b[:limit]
	}
	return string(b)
}

// allowed reports whether an agent name may hold the byte c as it is.
func allowed(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}
