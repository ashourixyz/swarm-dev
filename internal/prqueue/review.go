package prqueue

// The lead queue's review items, rule for rule from bin/lib/lifecycle.sh's lead_review_items,
// lead_merge_shown, lead_unreported, lead_head_wakes, lead_heads and lead_queue's review loop: what
// waits on the user's merge as the queue weighs it (ReviewItems), a held row as the queue prints it
// (MergeShown), the heads pass that writes each item's verdict (Heads), and the queue's merge: and
// kept: lines from those verdicts (ReviewLines). cmd/swarm/lead_heads.go's entries run them, and bash's
// copies are gone.

import (
	"errors"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The tags ReviewItems puts before an item's merge: line, as lead_review_items does.
const (
	// ReviewTagHeld is a row of PRs held for a protected path, for dropped base lines or for a review
	// the repo requires, with or without costs money.
	ReviewTagHeld = "p"
	// ReviewTagCosts is a costs: money row.
	ReviewTagCosts = "1"
	// ReviewTagPlain is any other row awaiting the user's merge.
	ReviewTagPlain = "-"
	// ReviewKept starts a kept story's item: a give-up's PR, not reviewed, never one to merge.
	ReviewKept = "kept:"
)

// The verdicts Heads writes for an item: every head green, none red but one unread, or red.
const (
	ReviewGreen  = "green"
	ReviewUnread = "unread"
	ReviewRed    = "red"
)

const (
	// reviewIndent starts each of waiting_on_user's rows.
	reviewIndent = "  "
	// reviewKeptRow starts waiting_on_user's row for a kept story.
	reviewKeptRow = reviewIndent + ReviewKept + " "
	// reviewMergeRow starts an untagged awaiting-your-merge row.
	reviewMergeRow = reviewIndent + "awaiting your merge: "
	// reviewCostsRow starts a costs: money row.
	reviewCostsRow = reviewIndent + "awaiting your merge (costs money): "
	// reviewTagEnd ends a row's tags: the item's name comes after it.
	reviewTagEnd = "): "
	// reviewEpic starts an epic's name on a row.
	reviewEpic = "epic "
	// reviewMerge starts an item's merge: line.
	reviewMerge = "merge: "
	// reviewHuman is the merge setting under which every review item waits on the user.
	reviewHuman = "human"
	// reviewUnreadable starts a hold's what for a PR whose files could not be read, and reviewUnreadWhy
	// is how a held line says it.
	reviewUnreadable = "unreadable: "
	reviewUnreadWhy  = "its files could not be read: "
	// reviewUnreadLine starts the line for an unread item whose merge: line the seen file lacks, and
	// reviewUnreadExit ends it, after the item's slug and PRs.
	reviewUnreadLine = "unread: "
	reviewUnreadExit = " (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails"
	// reviewDropped starts a checked dropped-lines what.
	reviewDropped = "dropped base lines: "
	// The exits a held line names.
	reviewExitUser      = "the user merges it"
	reviewExitDropped   = "the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"
	reviewExitUnchecked = "the user checks the merge by hand and merges it, or runs swarm.sh merge again"
	// reviewHeld starts what follows a held merge: line's PRs.
	reviewHeld = " (held: "
	// reviewChanges starts a held line's paths, and reviewWhyNone is its why when no entry gave one.
	reviewChanges = "changes "
	reviewWhyNone = "a protected path"
	// reviewPathSep and reviewWhySep join a held line's paths, and its whys and exits.
	reviewPathSep = ", "
	reviewWhySep  = "; "
	// reviewRedSep is around each "<PR URL> <head>" the fresh re-read found red, as lead_heads keeps them.
	reviewRedSep = "|"
	// reviewIFS is the blanks bash's word splitting splits a list of URLs at.
	reviewIFS = " \t\n"
)

// reviewHeldRows start the rows of PRs held for a protected path, dropped base lines or a required review.
var reviewHeldRows = []string{
	reviewIndent + "awaiting your merge (protected path): ",
	reviewIndent + "awaiting your merge (costs money) (protected path): ",
	reviewIndent + "awaiting your merge (dropped base lines): ",
	reviewIndent + "awaiting your merge (costs money) (dropped base lines): ",
	reviewIndent + "awaiting your merge (review required): ",
	reviewIndent + "awaiting your merge (costs money) (review required): ",
}

// ReviewDeps is what the review items, the heads pass and the queue's merge: lines work through.
type ReviewDeps struct {
	// Heads is what the heads pass reads PR heads through, and its Store the files below. Its Fresh
	// is the first read's, as bash's LEAD_FRESH is; the re-read before a wake sets it.
	Heads HeadsDeps
	// Merge is the merge setting: CFG_merge.
	Merge string
	// Waiting is `waiting_on_user [holds]`: its rows, one a line. given says holds was passed.
	Waiting func(holds string, given bool) ([]string, error)
	// DroppedWhat is dropped_lines_what: whether a hold's what is the one swarm.sh merge records for
	// dropped base lines.
	DroppedWhat func(what string) (bool, error)
	// Holds is protected_holds: `<PR URL> <what>` a line. Heads reads it after the held file is
	// written, as lead_heads does, so a hold the builder pushed past is stale by then.
	Holds func() (string, error)
	// Seen and Verdicts are the lead's files: LEAD_SEEN and LEAD_HEADS.
	Seen, Verdicts string
	// Threads reads a PR's open review-bot threads, which Heads needs: it reads them for each item
	// whose heads are green. ThreadsFile is the file it writes them to, which ReviewLines reads.
	// ReviewLines reads them again too, for each green merge: line about to print, and says through Say
	// when a spent GraphQL budget refused that read.
	Threads     ThreadsRead
	ThreadsFile string
	Say         ThreadsSay
}

// ReviewItems is lead_review_items: waiting_on_user's review items as the lead's queue weighs them.
// A `kept: <slug> <PR URL>... (not reviewed)` row is given as it is, without its indent. A row
// awaiting the user's merge is `<tag> merge: <slug> <PR URL>...`, an epic's without its "epic ", with
// <tag> ReviewTagHeld for a row held for a protected path, dropped base lines or a required review,
// ReviewTagCosts for a costs: money one and ReviewTagPlain for the rest. With a merge setting other than human only a
// held or costs: money row waits on the user, as merge holds it for them, so a plain one is left out.
// Every other row is left out. holds and given go to Waiting. Waiting's error is returned, with no
// item: bash reads no status of it and weighs what it printed, which would make a failed read an
// empty queue.
func ReviewItems(d ReviewDeps, holds string, given bool) ([]string, error) {
	rows, err := d.Waiting(holds, given)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, row := range rows {
		if strings.HasPrefix(row, reviewKeptRow) {
			items = append(items, strings.TrimPrefix(row, reviewIndent))
			continue
		}
		tag, ok := reviewTag(row)
		if !ok || (d.Merge != reviewHuman && tag == ReviewTagPlain) {
			continue
		}
		if _, rest, cut := strings.Cut(row, reviewTagEnd); cut {
			row = rest
		}
		row = strings.TrimPrefix(strings.TrimPrefix(row, reviewMergeRow), reviewEpic)
		items = append(items, tag+" "+reviewMerge+row)
	}
	return items, nil
}

// reviewTag is a waiting_on_user row's tag, and false for a row that is not one awaiting the user's
// merge.
func reviewTag(row string) (string, bool) {
	for _, p := range reviewHeldRows {
		if strings.HasPrefix(row, p) {
			return ReviewTagHeld, true
		}
	}
	switch {
	case strings.HasPrefix(row, reviewCostsRow):
		return ReviewTagCosts, true
	case strings.HasPrefix(row, reviewMergeRow):
		return ReviewTagPlain, true
	}
	return "", false
}

// MergeShown is lead_merge_shown: line, a `merge: <slug> <PR URL>...` line, as the queue prints it, and
// so as the seen file holds it. A line of any tag but ReviewTagHeld is given as it is. A held one gets
// ` (held: <why>; exit: <exit>)` after it, <why> from each PR's first entry in holds, joined by "; ":
// `changes <path>[, <path>]...` for the paths, first, and `its files could not be read: <why>` for each
// unreadable one, with the exit "the user merges it"; an entry dropped says is dropped base lines as it
// is, with the exit for a checked one or an unchecked one; and merge.DirectReviewWhat as it is, with the
// exit "the user merges it". Each why, path and exit is named once. A PR
// with no entry adds nothing; with none at all the why is "a protected path" and the exit "the user
// merges it". dropped's error is returned, with no line.
func MergeShown(tag, line, holds string, dropped func(string) (bool, error)) (string, error) {
	if tag != ReviewTagHeld {
		return line, nil
	}
	var paths, why, exits string
	for _, u := range reviewWords(reviewAfterSlug(line)) {
		w := reviewHoldWhat(holds, u)
		e := reviewExitUser
		switch {
		case w == "":
			continue
		case strings.HasPrefix(w, reviewUnreadable):
			w = reviewUnreadWhy + strings.TrimPrefix(w, reviewUnreadable)
		case w == merge.DirectReviewWhat: // said as it is
		default:
			isDropped, err := dropped(w)
			switch {
			case err != nil:
				return "", err
			case !isDropped:
				paths = reviewJoinOnce(paths, reviewPathSep, w)
				w = ""
			case strings.HasPrefix(w, reviewDropped):
				e = reviewExitDropped
			default:
				e = reviewExitUnchecked
			}
		}
		if w != "" {
			why = reviewJoinOnce(why, reviewWhySep, w)
		}
		exits = reviewJoinOnce(exits, reviewWhySep, e)
	}
	if paths != "" {
		why = reviewJoin(why, reviewWhySep, reviewChanges+paths, true)
	}
	if why == "" {
		why = reviewWhyNone
	}
	if exits == "" {
		exits = reviewExitUser
	}
	return line + reviewHeld + why + "; exit: " + exits + ")", nil
}

// reviewAfterSlug is what `${line#merge: * }` leaves: line past "merge: ", the slug and the blank after
// it, or line as it is when it has no blank after "merge: ".
func reviewAfterSlug(line string) string {
	rest, ok := strings.CutPrefix(line, reviewMerge)
	if !ok {
		return line
	}
	if _, after, found := strings.Cut(rest, " "); found {
		return after
	}
	return line
}

// reviewHoldWhat is the what of u's first entry in holds, as lead_merge_shown's awk reads it: the
// first line whose first field is u, past its first word and the space after it, or the line as it is
// when it does not start with a word and a space. "" when no line names u.
func reviewHoldWhat(holds, u string) string {
	for _, l := range strings.Split(holds, "\n") {
		if headsFields(l, 2)[0] != u {
			continue
		}
		if i := strings.IndexByte(l, ' '); i > 0 {
			return l[i+1:]
		}
		return l
	}
	return ""
}

// reviewJoin is list with item after it, or before it with first, sep between them when list is not
// empty.
func reviewJoin(list, sep, item string, first bool) string {
	switch {
	case list == "":
		return item
	case first:
		return item + sep + list
	}
	return list + sep + item
}

// reviewJoinOnce is reviewJoin, but list as it is when it holds item already: `<sep><item><sep>` in
// list with sep around it, as bash's glob tests it.
func reviewJoinOnce(list, sep, item string) string {
	if strings.Contains(sep+list+sep, sep+item+sep) {
		return list
	}
	return reviewJoin(list, sep, item, false)
}

// reviewWords is s split as bash's word splitting splits it with the default IFS.
func reviewWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(reviewIFS, r) })
}

// reviewSplit is an item's merge: line cut into its slug and its PRs, which keep the blank before
// each URL, as lead_heads cuts them.
func reviewSplit(line string) (slug, prs string) {
	slug = strings.TrimPrefix(line, reviewMerge)
	slug, _, _ = strings.Cut(slug, " ")
	return slug, strings.TrimPrefix(line, reviewMerge+slug)
}

// Unreported is lead_unreported: each URL of urls that seen, a space-separated list, does not hold,
// after a space.
func Unreported(seen string, urls []string) string {
	s := " " + seen + " "
	var b strings.Builder
	for _, u := range urls {
		if !strings.Contains(s, " "+u+" ") {
			b.WriteString(" " + u)
		}
	}
	return b.String()
}

// HeadWakes is lead_head_wakes: whether a review item with verdict is in the lead's queue: green, held
// for an open review-bot thread, or unread while the seen file holds shown, the line as the queue
// prints it, as a whole line, so a gh error wakes no one with a merge: line; ReviewLines prints an
// unread: line for it instead.
func HeadWakes(d ReviewDeps, verdict, shown string) bool {
	return verdict == ReviewGreen || verdict == ReviewThreads || (verdict == ReviewUnread && headsHasLine(d.Heads.Store, d.Seen, shown))
}

// reviewVerdict is HeadsGreen's code as a verdict.
func reviewVerdict(code int) string {
	switch code {
	case HeadsAllGreen:
		return ReviewGreen
	case HeadsUnread:
		return ReviewUnread
	}
	return ReviewRed
}

// Heads is lead_heads, the heads pass. It reads the heads of holdURLs, the PRs a protected hold names
// (protected_holds urls), to the held file first (HeldHeads), and only then reads the holds, so a hold
// the builder pushed past is stale by then. For each review item ReviewItems lists, a kept one aside,
// it reads its PRs' heads (HeadsGreen) and writes `<verdict> <merge: line>` to the verdicts file, keyed
// by the item's whole line as ReviewLines looks it up. A held PR (a costs: money, protected path,
// dropped-lines or required-review row) is reported once: a later held row that lists it, as a story's and its epic's
// both may, leaves it out (Unreported), and a row left with none gets no verdict. It is reported once
// its row wakes the lead (HeadWakes) or is unread, which ReviewLines reports with its merge: line or its
// unread: line, so a later row listing it still wakes the lead when this one was red, and one failed
// read wakes it once. A green item with a head from the green file whose line, as MergeShown prints it, is not
// in the seen file is about to wake the lead: its heads are read again with Fresh set, as a re-run can
// have turned a cached head red, and a head that re-read finds red or pending leaves the green file.
// The green file then holds this pass's green heads, the first for each PR, and of its own lines those
// of a PR this pass did not reach that is still in review. A green item's PRs then have their review
// threads read (Threads): one with an unresolved thread a bot opened makes its verdict ReviewThreads,
// a read that fails makes it ReviewUnread, and one refused for a spent GraphQL budget makes it
// ReviewLimited, which counts as reported, as unread does. Every PR's read goes to the threads file, one line
// each. The pass's green heads go to a temp file of its own beside the green file (green.new, a dot
// and a random part), which it removes at its end, whether it wrote its files or not; _heads-green's
// green.new is not read. The verdicts, green and threads files are each written through a temp file of
// the pass's own beside it, renamed over it (reviewReplace). So two passes at once, as a wait --lead
// that a newer one stopped can leave running, never remove or rename each other's files.
// HeldHeads' error is dropped, as bash drops it; an error from Holds, ReviewItems or MergeShown, or no
// Threads, is returned with no file written, so the last good pass's stand, and a write's error, or the
// removal's, is returned.
func Heads(d ReviewDeps, holdURLs []string) (err error) {
	if d.Threads == nil || d.ThreadsFile == "" {
		return errors.New("the heads pass has no read of review threads, or no file to write them to")
	}
	st := d.Heads.Store
	acc, err := st.CreateTemp(d.Heads.Green+headsNewSuffix, nil)
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := st.Remove(acc); err == nil {
			err = rmErr
		}
	}()
	d.Heads.New = acc
	known, _ := HeldHeads(d.Heads, holdURLs)
	holds, err := d.Holds()
	if err != nil {
		return err
	}
	items, err := ReviewItems(d, holds, true)
	if err != nil {
		return err
	}
	var verdicts, urls strings.Builder
	seen, red := " ", reviewRedSep
	threads := &threadsPass{read: d.Threads, got: map[string]threadsLine{}}
	for _, item := range items {
		f := headsFields(item, 2)
		tag, line := f[0], f[1]
		if tag == ReviewKept {
			continue
		}
		slug, prs := reviewSplit(line)
		urls.WriteString(prs)
		if tag != ReviewTagPlain {
			if prs = Unreported(seen, reviewWords(prs)); prs == "" {
				continue
			}
		}
		shown, err := MergeShown(tag, reviewMerge+slug+prs, holds, d.DroppedWhat)
		if err != nil {
			return err
		}
		r := HeadsGreen(d.Heads, reviewWords(prs), known)
		if r.Code == HeadsAllGreen && r.Cached && !headsHasLine(st, d.Seen, shown) {
			fresh := d.Heads
			fresh.Fresh = true
			if r = HeadsGreen(fresh, reviewWords(prs), known); r.Red != "" {
				red += r.Red + reviewRedSep
			}
		}
		v := reviewVerdict(r.Code)
		if v == ReviewGreen {
			if held := threads.of(reviewWords(prs)); held != "" {
				v = held
			}
		}
		verdicts.WriteString(v + " " + line + "\n")
		if tag != ReviewTagPlain && (v == ReviewUnread || v == ReviewLimited || HeadWakes(d, v, shown)) {
			seen += strings.TrimPrefix(prs, " ") + " "
		}
	}
	if err := reviewReplace(st, d.Verdicts, verdicts.String()); err != nil {
		return err
	}
	if err := reviewReplace(st, d.ThreadsFile, threads.text()); err != nil {
		return err
	}
	return reviewGreenFold(d, urls.String()+" ", red)
}

// reviewGreenFold writes the green file as lead_heads' awk does: each line of the pass's green heads
// (d.Heads.New) that red does not name, the first for each PR, then each of the green file's own lines
// red does not name whose PR the pass's heads did not have and keep, a space-separated list with a
// space at each end, holds. Heads removes its file of green heads.
func reviewGreenFold(d ReviewDeps, keep, red string) error {
	st, green := d.Heads.Store, d.Heads.Green
	newer, _ := st.ReadFile(d.Heads.New)
	older, _ := st.ReadFile(green)
	got := map[string]bool{}
	var b strings.Builder
	for _, l := range reviewLines(newer) {
		if strings.Contains(red, reviewRedSep+l+reviewRedSep) {
			continue
		}
		pr := headsFields(l, 2)[0]
		if !got[pr] {
			b.WriteString(l + "\n")
		}
		got[pr] = true
	}
	for _, l := range reviewLines(older) {
		pr := headsFields(l, 2)[0]
		if !strings.Contains(red, reviewRedSep+l+reviewRedSep) && !got[pr] && strings.Contains(keep, " "+pr+" ") {
			b.WriteString(l + "\n")
		}
	}
	return reviewReplace(st, green, b.String())
}

// reviewLines is b's lines as awk reads its records: split at each newline, a last line with no
// newline kept.
func reviewLines(b []byte) []string {
	s := string(b)
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// reviewReplace makes file hold data through a temp file of this call's own beside it, file's name,
// .tmp, a dot and a random part (the store's CreateTemp), renamed over it. Two calls at once never
// write or rename each other's temp file, so each lands whole. A rename that fails removes the temp
// file; a KILL between the write and the rename leaves it, and file as it was.
func reviewReplace(st iface.StampStore, file, data string) error {
	tmp, err := st.CreateTemp(file+headsTmpSuffix, []byte(data))
	if err != nil {
		return err
	}
	if err := st.Rename(tmp, file); err != nil {
		return errors.Join(err, st.Remove(tmp))
	}
	return nil
}

// ReviewLines is lead_queue's review loop: one line for each review item waiting on the lead, holds
// the protected_holds read the queue made for all its lines. A kept item is its `kept: ` line. A merge:
// item's verdict is the verdicts file's for its whole line, from the last heads pass, and it is
// printed only when that verdict wakes the lead (HeadWakes), as MergeShown prints it, or is unread; a
// held row loses each PR an earlier line reported (Unreported), and a row left with none goes. The verdicts file, when
// it is there, is written again with only the verdicts of items still in review, so an item that left
// review, or came back to it, waits for the next heads pass: a verdict on a head read before it left
// says nothing about the head it comes back with. A green line the seen file does not hold yet, which is
// about to print, has its PRs' threads read again (threadsLive), and is held for an open one or a read
// that failed. An unread item whose line the seen file lacks prints the unread: line in its place,
// `unread: <slug> <PR URL>...` and its exit, on each poll, which the seen file dedupes, so a first read
// while gh fails still says so once. An item whose threads' read GitHub refused for a spent GraphQL
// budget, by the verdict or by the read made again here, prints only the merge: line for its PRs the seen
// file holds, as it was (reviewSeenMerge), and counts as reported. An error from ReviewItems or MergeShown
// is returned with no line and the verdicts file as it was; that write's error, or Say's, is returned with
// the lines, as bash prints them whether or not it lands.
func ReviewLines(d ReviewDeps, holds string) ([]string, error) {
	items, err := ReviewItems(d, holds, true)
	if err != nil {
		return nil, err
	}
	st := d.Heads.Store
	verdicts, _ := st.ReadFile(d.Verdicts)
	var out []string
	var keep strings.Builder
	seen := " "
	live := threadsNewPass(d.Threads)
	for _, item := range items {
		f := headsFields(item, 2)
		tag, line := f[0], f[1]
		if tag == ReviewKept {
			out = append(out, ReviewKept+" "+line)
			continue
		}
		v := reviewVerdictOf(verdicts, line)
		if v != "" {
			keep.WriteString(v + " " + line + "\n")
		}
		slug, rest := reviewSplit(line)
		shown, prs := line, rest
		if tag != ReviewTagPlain {
			if prs = Unreported(seen, reviewWords(rest)); prs == "" {
				continue
			}
			if shown, err = MergeShown(tag, reviewMerge+slug+prs, holds, d.DroppedWhat); err != nil {
				return nil, err
			}
		}
		// A PR with an open review-bot thread is no PR to merge yet, whatever else holds it.
		switch {
		case v == ReviewThreads:
			shown = threadsHeld(threadsFile(st, d.ThreadsFile), slug, prs)
		case v == ReviewGreen && !headsHasLine(st, d.Seen, shown):
			shown, v = threadsLive(live, slug, prs, shown)
		}
		switch {
		case v == ReviewLimited:
			if kept := reviewSeenMerge(st, d.Seen, reviewMerge+slug+prs); kept != "" {
				out = append(out, kept)
			}
		case v == ReviewUnread && !headsHasLine(st, d.Seen, shown):
			out = append(out, reviewUnreadLine+slug+prs+reviewUnreadExit)
		case HeadWakes(d, v, shown):
			out = append(out, shown)
		default:
			continue
		}
		if tag != ReviewTagPlain {
			seen += strings.TrimPrefix(prs, " ") + " "
		}
	}
	err = d.Say.say(live.got)
	if st.IsFile(d.Verdicts) {
		err = errors.Join(err, reviewReplace(st, d.Verdicts, keep.String()))
	}
	return out, err
}

// reviewSeenMerge is the seen file's line for base, `merge: <slug> <PR URL>...`: that line alone, or held
// for any reason; "" when it has none.
func reviewSeenMerge(st iface.Store, seen, base string) string {
	data, _ := st.ReadFile(seen)
	for _, l := range reviewLines(data) {
		if l == base || strings.HasPrefix(l, base+reviewHeld) {
			return l
		}
	}
	return ""
}

// reviewVerdictOf is line's verdict in the verdicts file's bytes, as lead_queue's awk reads it: the
// first field of the first line whose text past its first space is line, or "" when none is.
func reviewVerdictOf(verdicts []byte, line string) string {
	for _, l := range reviewLines(verdicts) {
		rest := l
		if i := strings.IndexByte(l, ' '); i >= 0 {
			rest = l[i+1:]
		}
		if rest == line {
			return headsFields(l, 2)[0]
		}
	}
	return ""
}
