package reviewagent

import "testing"

// Each Next case's output, calls and files are bash's, as bash.txt records them: round 2, a followed head, a head
// back at the recorded one, a head file with no newline, and each refusal, the base-merged head among
// them, which --next refuses as any head it is behind.
func TestNextMatchesBash(t *testing.T) { atheadReplayAll(t, "next") }
