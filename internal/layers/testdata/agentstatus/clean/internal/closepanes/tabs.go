// Package closepanes holds HerdrStatus, which may read agent_status.
package closepanes

// HerdrStatus reads agent_status, as its entry allows.
func HerdrStatus(a map[string]any) any {
	return a["agent_status"]
}
