package review

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// A held record is what a review that a parent's merge holds leaves in .swarm/review-held/<slug>: the
// story, its PR, the head the review passed and the parents it waits for, one `<key>: <value>` line
// each, in this order. It exists so a later step can record the pass on that head without guessing
// it. The events.tsv line of a held review (verdict=held) carries no head, so nothing reads one as a
// record.
const (
	heldSlugKey    = "slug"
	heldPRKey      = "pr"
	heldHeadKey    = "head"
	heldParentsKey = "held_by"
)

// heldKeys is the record's keys in the order Held writes them and ParseHeld wants them.
var heldKeys = []string{heldSlugKey, heldPRKey, heldHeadKey, heldParentsKey}

// heldSep is what parts a record line's key from its value.
const heldSep = ": "

// What each part of a record must look like: a board slug (open_parents' and the board's form), a
// GitHub PR URL (mark_review's check), a full 40-character SHA (mark_review's --head check), and the
// parents, open_parents' space-separated slugs.
var (
	heldSlugRE    = regexp.MustCompile(`^[a-z0-9-]+$`)
	heldPRRE      = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pull/[0-9]+$`)
	heldHeadRE    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	heldParentsRE = regexp.MustCompile(`^[a-z0-9-]+( [a-z0-9-]+)*$`)
)

// HeldRecord is a held record's parts.
type HeldRecord struct {
	Slug, URL, Head, Parents string
}

// Held is the text of the held record for slug's PR url, its reviewed head and the parents it waits
// for: four lines, each ending in a newline. It refuses, writing nothing, a slug that is not a board
// slug, a url that is not a PR URL, a head that is not a full 40-character SHA, or parents that are
// not one or more slugs parted by single spaces, so every record it gives ParseHeld reads back.
func Held(slug, url, head, parents string) (string, error) {
	r := HeldRecord{Slug: slug, URL: url, Head: head, Parents: parents}
	if err := r.check(); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, v := range []string{r.Slug, r.URL, r.Head, r.Parents} {
		b.WriteString(heldKeys[i] + heldSep + v + "\n")
	}
	return b.String(), nil
}

// ParseHeld reads a record Held wrote. It refuses an empty record, one whose lines are not Held's four
// keys in Held's order, and one whose parts Held would refuse: a head that is not a full 40-character
// SHA, or no PR URL among them.
func ParseHeld(text string) (HeldRecord, error) {
	if text == "" {
		return HeldRecord{}, errors.New("the held record is empty")
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != len(heldKeys) {
		return HeldRecord{}, errors.New("a held record has " + strconv.Itoa(len(heldKeys)) + " lines (" +
			strings.Join(heldKeys, ", ") + "), and this one has " + strconv.Itoa(len(lines)))
	}
	vals := make([]string, len(heldKeys))
	for i, line := range lines {
		k, v, ok := strings.Cut(line, heldSep)
		if !ok || k != heldKeys[i] {
			return HeldRecord{}, errors.New("line " + strconv.Itoa(i+1) + " of a held record is `" + heldKeys[i] +
				heldSep + "<value>`, not '" + line + "'")
		}
		vals[i] = v
	}
	r := HeldRecord{Slug: vals[0], URL: vals[1], Head: vals[2], Parents: vals[3]}
	if err := r.check(); err != nil {
		return HeldRecord{}, err
	}
	return r, nil
}

// HeldSlug refuses a slug that is not a board slug, so a record's path never leaves its folder.
func HeldSlug(slug string) error {
	if !heldSlugRE.MatchString(slug) {
		return errors.New("a held record's slug is a board slug, not '" + slug + "'")
	}
	return nil
}

// check refuses a record with a part Held does not write.
func (r HeldRecord) check() error {
	if err := HeldSlug(r.Slug); err != nil {
		return err
	}
	switch {
	case !heldPRRE.MatchString(r.URL):
		return errors.New("a held record names its PR URL, not '" + r.URL + "'")
	case !heldHeadRE.MatchString(r.Head):
		return errors.New("a held record's head is a full 40-character SHA, not '" + r.Head + "'")
	case !heldParentsRE.MatchString(r.Parents):
		return errors.New("a held record names the parents it waits for, not '" + r.Parents + "'")
	}
	return nil
}
