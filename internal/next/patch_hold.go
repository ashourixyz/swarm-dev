package next

// patch_hold.go asks the patch rule (patch_verdict.go) at the release arm's two patch places: the bare
// patch (releaseBare) and a held stage's `patch <V>` (Release). The kinds of the changes since the tag,
// and the board's open port groups, come from PatchKinds (patch_kinds.go).

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

// patchHoldUnread starts the release-held: line of a patch whose kinds could not be read, and
// patchHoldUnreadTail comes after the tag, before PatchKinds' error.
const (
	patchHoldUnread     = "release-held: no patch is named, as the kinds of the changes since "
	patchHoldUnreadTail = " could not be read: "
	patchHoldLineSep    = "\n"
)

// PatchHold is the release-held: lines of a patch that waits, none when the patch is named. The caller
// asks only where it would name a patch: every change from tag.Commit to origin/<base> is a fix.
// batch is the patch_batch setting.
//
// With batch 1 or less and no epic on the board carrying group:, PatchKinds reads only the board, and
// the patch is named at once, as next named it before the patch rule. Otherwise PatchDecide gives the
// answer over each change's kind and the board's open port groups. A verdict that holds with no line
// to say why names the patch, so no patch ever waits unexplained.
//
// A read that fails names no patch: its one line names the tag and PatchKinds' error.
func PatchHold(d release.Deps, tag release.OriginTag, base string, batch int) []string {
	read, err := PatchKinds(d, tag, base, batch)
	if err != nil {
		return []string{patchHoldUnread + tag.Name + patchHoldUnreadTail + err.Error()}
	}
	if !read.Read {
		return nil
	}
	v := PatchDecide(PatchInput{Changes: read.Changes, Open: read.Open, Batch: batch, Tag: tag.Name})
	if v.Named {
		return nil
	}
	return v.Held
}

// patchHoldJoin is held with each of more after it, one release-held: line a line, "" when there are
// none: next prints RELEASE_HELD as it stands, so its lines print in order.
func patchHoldJoin(held string, more []string) string {
	lines := make([]string, 0, len(more)+1)
	if held != "" {
		lines = append(lines, held)
	}
	return strings.Join(append(lines, more...), patchHoldLineSep)
}
