package codexstart

import (
	"slices"
	"testing"
)

// TestArgs goes red if a fixed flag is dropped or moved, or the effort or web value is not quoted
// in its place, for each web value.
func TestArgs(t *testing.T) {
	for _, web := range []string{Live, Disabled} {
		want := []string{
			"-c", "features.hooks=false",
			"-c", `model_reasoning_effort="high"`,
			"-c", "check_for_update_on_startup=false",
			"-c", `approval_policy="never"`,
			"-c", `web_search="` + web + `"`,
		}
		if got := Args(web, "high"); !slices.Equal(got, want) {
			t.Errorf("Args(%q, high) = %q, want %q", web, got, want)
		}
	}
}
