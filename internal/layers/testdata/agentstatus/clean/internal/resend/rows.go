// Package resend holds statusOf, which may read agent_status.
package resend

func statusOf(a map[string]any) any {
	return a["agent_status"]
}
