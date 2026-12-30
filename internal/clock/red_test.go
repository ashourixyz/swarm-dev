package clock

import "testing"

// TestRedOnPurpose fails so that this PR can show CI's test job go red. The next commit deletes it.
func TestRedOnPurpose(t *testing.T) { t.Error("red on purpose") }
