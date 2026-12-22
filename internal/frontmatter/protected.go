package frontmatter

import (
	"strconv"
	"strings"
)

const (
	// protectedKey is the state key that holds the protected-path holds swarm.sh merge records on an item.
	protectedKey = "protected"
	// protectedSep joins its entries, each `<PR URL> <head> <epoch seconds> <what>`.
	protectedSep = " | "
)

// Protected is bin/lib/board.sh's protected_record and protected_update: it sets url's entry in the
// item's protected: state to `<url> <head> <now> <what>`, or with what "" drops it. The other entries
// keep their order, and a set entry goes last. A drop when url has no entry writes nothing. Like Set it
// refuses an item that is not a story or epic on the board (with protected_record's name) or a state
// folder it cannot write. It holds the item's lock from the read to the write, so two merges that hold
// two of the item's PRs at once keep both entries. A read that fails is a write that fails, for a drop
// too: bash read it as no entries and dropped nothing with exit 0, once its die had said it could not
// read (set -e is off inside protected_record's `( ... ) || rc=1`).
func (w Writer) Protected(item, url, head, what string, now int64) error {
	tail := ""
	if what != "" {
		tail = head + " " + strconv.FormatInt(now, 10) + " " + what
	}
	return w.writerLocked(item, "protected_record", func(state string) error {
		v, _, err := w.GetFM(item, protectedKey)
		if err != nil {
			return writerError{state, err}
		}
		out, write := protectedEntries(strings.TrimSuffix(string(v), "\n"), url, tail)
		if !write {
			return nil
		}
		return w.Write(item, state, []Pair{{protectedKey, out}})
	})
}

// protectedEntries is protected_update's loop over v, the protected: value: every non-empty entry but
// those whose first word is exactly url, then `<url> <tail>` when tail is not "". write is false for a
// drop (tail "") that found no entry of url's, which writes nothing.
func protectedEntries(v, url, tail string) (out string, write bool) {
	var kept []string
	had := false
	for _, e := range strings.Split(v, protectedSep) {
		if e == "" {
			continue
		}
		if first, _, _ := strings.Cut(e, " "); first == url {
			had = true
			continue
		}
		kept = append(kept, e)
	}
	if tail != "" {
		kept = append(kept, url+" "+tail)
	}
	return strings.Join(kept, protectedSep), had || tail != ""
}
