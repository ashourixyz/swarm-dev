// Package epicguard decides whether an epic may go active, as bin/lib/board.sh's epic guard did.
// ticket.go holds the tickets an epic set active must carry. It decides whether an epic can start,
// not whether anything merges, so it is an ordinary rules package and not one of the protected ones.
// The binary's _reader forms run it (cmd/swarm/reader_epicguard.go): bash's epic_unticketed,
// stage_gate and draft_lead_why are one call to them each.
package epicguard

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// AgreedMaxAge is AGREED_MAX_AGE: how many days back from today an agreed: date is a ticket.
const AgreedMaxAge = 7

// The words the ticket rules read and print.
const (
	ticketEpicsDir  = "epics/"
	ticketHLDDir    = "hld/"
	ticketReadme    = "README.md"
	ticketSuffix    = ".md"
	ticketActive    = "active"
	ticketSplit     = "split"
	ticketAgreed    = "agreed"
	ticketGrant     = "epics"
	ticketKeyAgreed = "agreed"
	ticketKeyParent = "parent"
	ticketKeyHLD    = "hld"
	ticketKeyStatus = "status"
	ticketKeyStage  = "stage"
	ticketBase      = "base"
	ticketHead      = "head"
	ticketLeadEpics = "lead_epics = on"
)

var (
	// ticketEpicName is a file right under epics/: no subfolder.
	ticketEpicName = regexp.MustCompile(`^[^/]+\.md$`)
	// ticketDate is the shape an agreed: date must have before it is compared with a day.
	ticketDate = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// ticketParentName is the slug a parent: must be.
	ticketParentName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	// ticketHLDName is item_hld's pattern for an hld: value: no /.
	ticketHLDName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// ErrAbsent is a Reader's error for a file that is not there at that end: bash's reader failing 1.
// Any other error is a file that cannot be read there: bash's reader failing 2.
var ErrAbsent = errors.New("absent")

// errTicketNoRef is BoardReader's Ref: the board as it is has no base to name.
var errTicketNoRef = errors.New("the board as it is has no base")

// Reader is epic_unticketed's <reader>: a PR's files at its base and its head. Base and Head give a
// file's bytes, an error wrapping ErrAbsent when it is not there, or another error when it cannot be
// read. From gives the old path a rename moved path from, "" for none, or an error when it cannot
// tell. Ref names the base, origin/<base> fetched with its tags, or an error saying why it cannot.
type Reader interface {
	Base(path string) ([]byte, error)
	Head(path string) ([]byte, error)
	From(path string) (string, error)
	Ref() (string, error)
}

// Grants is hld_grants over an HLD's bytes, with no temp file: the values of its grants:, one each,
// none for no line. On a bad value or a block list it gives the grants: line's number and the reason,
// such as "grants must be a one-line [..] list", with no file or line in the reason. name is the HLD's
// path, for the caller's own use. HLDTicket calls it on the raw bytes, and on the bytes as macOS's awk
// reads them when a NUL makes them differ (ticketMacView): for raw bytes with a NUL, it gives the
// answer that refuses.
type Grants func(name string, data []byte) (grants []string, line int, err error)

// Ticket is what epic_unticketed reads besides the paths. BoardRel is board_rel: the board's folder
// from the repository's root with a trailing /, or "" when the board is the root. Reader and Grants
// must be set.
type Ticket struct {
	Reader    Reader
	Grants    Grants
	BoardRel  string
	LeadEpics bool
}

// Unticketed is epic_unticketed: a line for each <board>/epics/<slug>.md among paths (README.md
// excepted) that goes active with no ticket, the slug, then for an agreed: a deleted epic had, a tab
// and the clause naming it. An epic goes active when it is active at the head and not at the base,
// where a renamed epic's base copy is read at its old path (ticketBaseCopy). Its tickets are an
// agreed: date (ticketAgreedDate) no deleted epic had (ticketReused), a parent: (ticketParent) and an
// hld: (HLDTicket). changed is every path the PR changes, a renamed file's old path and a deleted
// file's path too; empty means paths. There is no line with LeadEpics. A read error at either end, or
// an HLD's bad grants:, is the error, whose text is the line bash prints, so the caller refuses.
func (t Ticket) Unticketed(paths, changed []string) ([]string, error) {
	if t.LeadEpics {
		return nil, nil
	}
	if len(changed) == 0 {
		changed = paths
	}
	var out []string
	for _, p := range paths {
		line, err := t.ticketOne(p, changed)
		if err != nil {
			return nil, err
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}

// ticketOne is epic_unticketed's loop body for one path: its line, or "" when it needs none.
func (t Ticket) ticketOne(p string, changed []string) (string, error) {
	slug, ok := t.ticketEpic(p)
	if !ok {
		return "", nil
	}
	now, err := t.Reader.Head(p)
	if errors.Is(err, ErrAbsent) {
		return "", nil
	}
	if err != nil {
		return "", ticketCannotRead(p, ticketHead)
	}
	now = ticketText(now)
	if graph.RawStatus(now) != ticketActive {
		return "", nil
	}
	was, carried, err := t.ticketBaseCopy(p, now)
	if err != nil || carried {
		return "", err
	}
	clause := ""
	if ok, err := ticketAgreedDate(now, was); err != nil {
		return "", err
	} else if ok {
		// A deleted epic's date is no ticket: a new epic git did not pair with it as a rename could carry it.
		deleted, reused, err := t.ticketReused(now, p, changed)
		if err != nil || !reused {
			return "", err
		}
		clause = "\t: the agreed: date it carries is " + deleted + "'s, an epic this PR deletes"
	}
	if ok, err := ticketParent(t.Reader, now, p, changed); err != nil || ok {
		return "", err
	}
	if h := ticketValue(now, ticketKeyHLD); ticketHLDName.MatchString(h) {
		if ok, err := HLDTicket(t.Reader, t.Grants, t.BoardRel+ticketHLDDir+h+ticketSuffix); err != nil || ok {
			return "", err
		}
	}
	return slug + clause, nil
}

// ticketBaseCopy is the epic at p at the base, as epic_unticketed reads it: at p, or, absent there,
// at the old path Reader.From names when that is an epic too. carried says it is active there and
// its active carries over: always at p, and at an old path only while the epic keeps its heading.
// git and GitHub pair a rename by content, at half alike, so a deleted epic and a new one sharing its
// front matter pair too; its agreed: is compared under any heading, so a rename cannot launder it.
func (t Ticket) ticketBaseCopy(p string, now []byte) (was []byte, carried bool, err error) {
	b, kept := p, true
	was, err = t.Reader.Base(p)
	was = ticketText(was)
	if errors.Is(err, ErrAbsent) {
		if b, err = t.Reader.From(p); err != nil {
			return nil, false, fmt.Errorf("cannot tell what %s was renamed from", p)
		}
		err = ErrAbsent
		if _, ok := t.ticketEpic(b); ok {
			was, err = t.Reader.Base(b)
			was = ticketText(was)
			heading := graph.EpicHeading(now)
			kept = err == nil && heading != "" && heading == graph.EpicHeading(was)
		}
	}
	if errors.Is(err, ErrAbsent) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, ticketCannotRead(b, ticketBase)
	}
	return was, kept && graph.RawStatus(was) == ticketActive, nil
}

// ticketAgreedDate is epic_ticket_agreed: true when now has an agreed: date that was did not already
// have (none has none), and that date is one of the days from today back AgreedMaxAge, as date prints
// them. Today is the clock's local day, not the PR's merge base, which moves when the branch is
// updated from main. The shape is checked first, so a blank value never meets a day. The clock is
// read only then, and its error is the error.
func ticketAgreedDate(now, was []byte) (bool, error) {
	d := ticketValue(now, ticketKeyAgreed)
	if !ticketDate.MatchString(d) || d == ticketValue(was, ticketKeyAgreed) {
		return false, nil
	}
	today, err := clock.Today()
	if err != nil {
		return false, fmt.Errorf("cannot tell today's date: %w", err)
	}
	for i := 0; i <= AgreedMaxAge; i++ {
		if d == today.AddDate(0, 0, -i).Format(time.DateOnly) {
			return true, nil
		}
	}
	return false, nil
}

// ticketReused is epic_agreed_reused: reused, with its slug, when an epic among changed, other than
// the one at p, is absent at the head and at the base has the agreed: now has; the first such epic.
// A renamed epic's old path reads that way too. A read error at either end is the error.
func (t Ticket) ticketReused(now []byte, p string, changed []string) (string, bool, error) {
	d := ticketValue(now, ticketKeyAgreed)
	for _, e := range changed {
		slug, ok := t.ticketEpic(e)
		if e == p || !ok {
			continue
		}
		if _, err := t.Reader.Head(e); err == nil {
			continue // still there: not deleted
		} else if !errors.Is(err, ErrAbsent) {
			return "", false, ticketCannotRead(e, ticketHead)
		}
		was, err := t.Reader.Base(e)
		if errors.Is(err, ErrAbsent) {
			continue // on neither end
		}
		if err != nil {
			return "", false, ticketCannotRead(e, ticketBase)
		}
		if ticketValue(ticketText(was), ticketKeyAgreed) == d {
			return slug, true, nil
		}
	}
	return "", false, nil
}

// ticketParent is epic_ticket_parent: true when now's parent: names another epic, read beside the
// one at p, that is active or split at the base, so a PR cannot name a parent it adds, or a draft.
// When changed holds the parent's path, it must be active or split at the head too, so the PR cannot
// take it out of either. A parent the PR leaves alone is read at the base only: the merge keeps the
// base's copy. A read error is the error.
func ticketParent(r Reader, now []byte, p string, changed []string) (bool, error) {
	parent := ticketValue(now, ticketKeyParent)
	f := ticketDir(p) + "/" + parent + ticketSuffix
	if !ticketParentName.MatchString(parent) || f == p {
		return false, nil
	}
	for _, end := range []string{ticketBase, ticketHead} {
		if end == ticketHead && !slices.Contains(changed, f) {
			return true, nil
		}
		b, err := ticketRead(r, end, f)
		if err != nil && !errors.Is(err, ErrAbsent) {
			return false, ticketCannotRead(f, end)
		}
		if s := graph.RawStatus(ticketText(b)); s != ticketActive && s != ticketSplit { // absent: no status
			return false, nil
		}
	}
	return true, nil
}

// HLDTicket is hld_ticket: true when the HLD at path is status: agreed with epics among its grants
// (grants) at the base, so a PR cannot grant itself, and at the head, so it cannot drop the grant. It
// is false when it is not, or is absent at either end. bash reads the HLD with awk from a file, and
// the awks part at a NUL byte, so it is agreed only when both readings say so (ticketFileValues),
// and grants must grant epics on the raw bytes and on ticketMacView's, when that differs. A read error, or a bad grants:, is the error,
// naming path and the end: "<path> at the <end>, line <n>: <reason>".
func HLDTicket(r Reader, grants Grants, path string) (bool, error) {
	for _, end := range []string{ticketBase, ticketHead} {
		data, err := ticketRead(r, end, path)
		if errors.Is(err, ErrAbsent) {
			return false, nil
		}
		if err != nil {
			return false, ticketCannotRead(path, end)
		}
		if mac, gawk := ticketFileValues(data, ticketKeyStatus); mac != ticketAgreed || gawk != ticketAgreed {
			return false, nil
		}
		views := [][]byte{data}
		if mac := ticketMacView(data); !bytes.Equal(mac, data) {
			views = append(views, mac)
		}
		for _, view := range views {
			g, line, err := grants(path, view)
			if err != nil {
				return false, fmt.Errorf("%s at the %s, line %d: %v", path, end, line, err)
			}
			if !slices.Contains(g, ticketGrant) {
				return false, nil
			}
		}
	}
	return true, nil
}

// BoardReader is board_reader: the board as it is now through Store, the same bytes at either end. A
// path that does not stat, its symlinks followed, is absent ([[ -e ]]); one that stats but cannot be
// read fails. bash's board_reader is never asked from or ref: here From gives no rename, and Ref fails.
type BoardReader struct {
	Store iface.Store
}

// Base is the file at path now.
func (b BoardReader) Base(path string) ([]byte, error) { return b.ticketFile(path) }

// Head is the file at path now.
func (b BoardReader) Head(path string) ([]byte, error) { return b.ticketFile(path) }

// From is "": the board as it is has no rename.
func (BoardReader) From(string) (string, error) { return "", nil }

// Ref fails: the board as it is has no base.
func (BoardReader) Ref() (string, error) { return "", errTicketNoRef }

func (b BoardReader) ticketFile(path string) ([]byte, error) {
	if _, err := b.Store.Stat(path); err != nil {
		return nil, ErrAbsent
	}
	return b.Store.ReadFile(path)
}

// Draft is what draft_lead_why reads: the board as it is through Store, with Board its folder, as
// BOARD is. Grants must be set.
type Draft struct {
	Store     iface.Store
	Board     string
	Grants    Grants
	LeadEpics bool
}

// LeadWhy is draft_lead_why <epic>: why the lead may set this draft epic active with no agreement,
// through the guard's own tickets over the board as it is (BoardReader): "lead_epics = on",
// "parent <p> is <status>" (ticketParent) or "hld <h> grants epics" (HLDTicket). It is "" for a draft
// that needs the user's agreement, a read error included, and for one with a stage:, whatever its
// tickets: next's stage step or /epic opens a staged epic, never the lead unasked.
func (d Draft) LeadWhy(epic string) string {
	// get_fm reads stage: from the file, as either awk does (ticketFileValues): it is a stage when
	// either reads one. stage: is not a key the state file sets. A file that cannot be read has none,
	// as bash's failed $(get_fm) does, and then no tickets, as its failed cat does.
	raw, err := d.Store.ReadFile(epic)
	if mac, gawk := ticketFileValues(raw, ticketKeyStage); err == nil && (mac != "" || gawk != "") {
		return ""
	}
	if d.LeadEpics {
		return ticketLeadEpics
	}
	if err != nil {
		return ""
	}
	now := ticketText(raw)
	r := BoardReader{Store: d.Store}
	// No changed paths: both ends are the board as it is, so the base read decides.
	if ok, err := ticketParent(r, now, epic, nil); err == nil && ok {
		parent, status := ticketValue(now, ticketKeyParent), ""
		// Only the text of the line: ticketParent decided on the bytes as $( ) hands them back.
		if b, err := d.Store.ReadFile(d.Board + "/" + ticketEpicsDir + parent + ticketSuffix); err == nil {
			status = graph.RawStatus(ticketText(b))
		}
		return "parent " + parent + " is " + status
	}
	h := ticketValue(now, ticketKeyHLD)
	if !ticketHLDName.MatchString(h) {
		return ""
	}
	if ok, err := HLDTicket(r, d.Grants, d.Board+"/"+ticketHLDDir+h+ticketSuffix); err == nil && ok {
		return "hld " + h + " grants epics"
	}
	return ""
}

// ticketEpic is the slug of p when it is <board>/epics/<slug>.md, with no subfolder and not
// README.md: the paths the epic guard reads.
func (t Ticket) ticketEpic(p string) (string, bool) {
	s, ok := strings.CutPrefix(p, t.BoardRel+ticketEpicsDir)
	if !ok || !ticketEpicName.MatchString(s) || s == ticketReadme {
		return "", false
	}
	return strings.TrimSuffix(s, ticketSuffix), true
}

// ticketRead is r's file at end, with no bytes when it fails.
func ticketRead(r Reader, end, path string) ([]byte, error) {
	read := r.Base
	if end == ticketHead {
		read = r.Head
	}
	b, err := read(path)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// ticketValue is `slug_list "$(get_fm - <key> <<< "<b>")"`: key's value in b's front matter. b is
// text bash took through $( ) (ticketText), so it holds no NUL byte.
func ticketValue(b []byte, key string) string {
	v, _, _ := frontmatter.Reader{}.GetFMText(b, key)
	return graph.SlugList(string(v))
}

// ticketFileValues is key's value in b as `slug_list "$(get_fm <file> <key>)"` reads it when b is a
// file's bytes, once for each awk, since they part at a NUL byte: macOS's awk reads ticketMacView's
// lines (mac), and gawk reads each line whole, for $( ) to drop the NULs from its value (gawk). A
// caller takes the reading that refuses.
func ticketFileValues(b []byte, key string) (mac, gawk string) {
	m, _, _ := frontmatter.Reader{}.GetFMText(ticketMacView(b), key)
	g, _, _ := frontmatter.Reader{}.GetFMText(b, key)
	return graph.SlugList(string(m)), graph.SlugList(string(ticketText(g)))
}

// ticketMacView is b as macOS's awk reads a file: each line cut at its first NUL byte, the rest of
// the line unread, so "---" and a NUL is a front-matter delimiter there. b with no NUL is b.
func ticketMacView(b []byte) []byte {
	if bytes.IndexByte(b, 0) < 0 {
		return b
	}
	lines := bytes.Split(b, []byte("\n"))
	for i, l := range lines {
		lines[i], _, _ = bytes.Cut(l, []byte{0})
	}
	return bytes.Join(lines, []byte("\n"))
}

// ticketText is b as bash's $( ) hands a file's bytes back: with every NUL byte dropped, which bash
// 3.2 does silently. A PR's epic with "status: active" and a NUL is active to bash, so the guard
// reads it so too. A value bash's awk reads from a file is ticketFileValues'.
func ticketText(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0}, nil)
}

// ticketDir is ${p%/*}: p cut at its last /, or p itself when it has none.
func ticketDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// ticketCannotRead is the line for a read error, which merge's unticketed_why parses.
func ticketCannotRead(path, end string) error {
	return fmt.Errorf("cannot read %s at the %s", path, end)
}
