package graph

// costs.go reads a story's costs: as bin/lib/board.sh does: costs_value, costs_money and money_walk,
// which merge's money hold runs through pr_held. They keep bash's two contracts. CostsMoney is a
// silent yes or no that ignores an epic. CostsValue always gives a value, "unreadable" included. It
// has no caller yet. Its package-level names start with costs or money, so they never clash with the
// names other files of the package declare.
//
// For ASCII text the Go reads as bash does in the C locale, where the recorded rows came from. For a
// byte outside ASCII, bash's answer turns on the awk and the locale. macOS's awk in a UTF-8 locale
// fails on a line it reads that is not UTF-8, so costs_value answers unreadable. mawk reads such
// bytes as they are. An awk whose [[:space:]] holds Unicode spaces, such as gawk in a UTF-8 locale,
// joins a line indented with one. The Go takes the side that holds each time. It answers unreadable
// for a line that is not UTF-8, joins under costs: a line that starts with a byte outside ASCII, and
// keeps such bytes in the value. So a story some awk would hold, the Go holds too.
// Bash's awk prints its own error on stderr for a file it cannot open. The Go prints nothing and
// returns no error: "unreadable" is its whole answer.

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	// costsKey starts the front-matter line costs_value reads.
	costsKey = "costs:"
	// costsNone is the costs: value that spends no money. An empty value spends none either.
	costsNone = "none"
	// costsMoneyValue is the costs: value that spends money.
	costsMoneyValue = "money"
	// costsUnreadable is costs_value's answer for a file it cannot read, which costs_money holds.
	costsUnreadable = "unreadable"
	// costsDropped are the bytes costs_value takes out of a value, ASCII whitespace aside.
	costsDropped = `[]"',-`
	// costsStories is the folder under BOARD whose files costs_money reads, and money_why walks.
	costsStories = "/stories/"
	// moneyMergeAgent and moneyLiftOn are the merge and merge_costs values under which costs_lifted
	// lifts every money hold.
	moneyMergeAgent = "agent"
	moneyLiftOn     = "on"
)

// moneySlug is open_parents' plain slug: a depends_on word that is not one is never walked.
var moneySlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// errMoneyNoOpen is MoneyWalk's error when MoneyBoard.Open is nil, so it cannot tell which parents
// are open.
var errMoneyNoOpen = errors.New("graph: money_walk needs open_item for its parents, and no Open was given")

// CostsValue is `costs_value <file>`, as $( ) hands it back: the first costs: line of the file's
// front matter, with the lines of a block list under it, cleaned. The front matter is the lines after
// the first line that is exactly ---, up to the next such line or the end of the file. Under costs:,
// the lines of its list are joined on (costsJoins), and the first line that is not one ends the list.
// Each line is cut at its first #. The joined value loses its ASCII whitespace, brackets, quotes,
// commas and dashes, and is lowercased: costs: [Money] and a block item "- money" are both money.
// The answer is money, none, empty, any other value, or "unreadable" for a file that cannot be read.
// A directory is unreadable too, where macOS's awk reads one as empty: the Go holds it. So is a file
// with a line that is not UTF-8 up to the line that closes its front matter, the lines awk reads
// before it stops. Bash prints the answer with a newline and succeeds for each of them.
func CostsValue(r frontmatter.Reader, file string) string {
	b, err := r.Store.ReadFile(file)
	if err != nil {
		return costsUnreadable
	}
	var v strings.Builder
	marks, on, seen := 0, false, false
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if !utf8.ValidString(l) {
			return costsUnreadable
		}
		if l == delimiter {
			if marks++; marks == 2 {
				break
			}
		}
		if marks != 1 {
			continue
		}
		if on && costsJoins(l) {
			v.WriteString(costsCut(l))
			continue
		}
		on = false
		if rest, ok := strings.CutPrefix(l, costsKey); ok && !seen {
			seen, on = true, true
			v.WriteString(costsCut(rest))
		}
	}
	return costsClean(v.String())
}

// CostsMoney is `costs_money <file>`: true when file is a story (its path starts BOARD/stories/) whose
// CostsValue holds its merge: money, unreadable, or any value but none or empty. An epic's costs: is
// ignored. Bash prints nothing; its exit status is the answer.
func CostsMoney(r frontmatter.Reader, file string) bool {
	return strings.HasPrefix(file, r.Board+costsStories) && costsHolds(CostsValue(r, file))
}

// MoneyBoard is what money_walk reads: the board through Reader (Reader.Board is BOARD), the merge and
// merge_costs settings costs_lifted reads, and Open, open_item for a story file. Open is a caller's,
// so the package keeps no copy of open_item's rules (unblockscan.Opener's OpenItem is one).
type MoneyBoard struct {
	Reader     frontmatter.Reader
	Merge      string
	MergeCosts string
	Open       func(file string) (bool, error)
}

// MoneyWalk is `money_walk <slugs>`, as $( ) hands it back: why the PRs of these stories wait for the
// user's merge, or "". With merge = agent and merge_costs = on (costs_lifted) it reads nothing and
// gives "". Else it walks as money_why does, and the answer is the first story's line:
// "<slug> costs money", or "<slug> has costs: <value>, not money or none". Bash prints that line with
// a newline, and exits 0 whatever it prints.
//
// slugs is split at spaces and newlines, not tabs, and each word is read as BOARD/stories/<word>.md.
// The walk goes breadth first, each story once: a word whose file is not a regular file is skipped. A
// story whose CostsValue holds (CostsMoney: the path is always a story's) ends the walk. Else its open
// parents join the end of the queue: each word of StoryDeps (its depends_on, then a stacked_on its
// state file names) that is a plain slug and whose story file Open says is open. An epic's slug is
// never walked.
//
// A read that fails is one bash prints an error for and reads as no value, carrying on: StoryDeps gives
// its slugs as FMList does. An Open that fails reads the parent as open, as open_item reads a story
// whose status it cannot read, so the walk only reads more. Each such error is joined into the error
// MoneyWalk returns, beside the answer bash gives, so a caller can hold on it.
func MoneyWalk(m MoneyBoard, slugs string) (string, error) {
	if CostsLifted(m.Merge, m.MergeCosts) {
		return "", nil
	}
	return moneyWhy(m, slugs)
}

// CostsLifted is costs_lifted: true under merge = agent with merge_costs = on, where no money hold
// holds a merge. Every money hold in Go asks it, so the rule lives here alone.
func CostsLifted(merge, mergeCosts string) bool {
	return merge == moneyMergeAgent && mergeCosts == moneyLiftOn
}

// moneyWhy is money_why <slugs>: MoneyWalk's walk, which costs_lifted does not empty.
func moneyWhy(m MoneyBoard, slugs string) (string, error) {
	if m.Open == nil {
		return "", errMoneyNoOpen
	}
	todo := strings.Split(strings.ReplaceAll(slugs, "\n", " "), " ")
	seen := map[string]bool{}
	var errs []error
	for len(todo) > 0 {
		s := todo[0]
		todo = todo[1:]
		f := m.Reader.Board + costsStories + s + itemSuffix
		if s == "" || seen[s] || !m.Reader.Store.IsFile(f) {
			continue
		}
		seen[s] = true
		switch v := CostsValue(m.Reader, f); {
		case v == costsMoneyValue:
			return s + " costs money", errors.Join(errs...)
		case costsHolds(v):
			return s + " has costs: " + v + ", not money or none", errors.Join(errs...)
		}
		parents, err := moneyParents(m, f)
		errs = append(errs, err)
		todo = append(todo, parents...)
	}
	return "", errors.Join(errs...)
}

// moneyParents is open_parents <story>, split into words: its StoryDeps words, as an unquoted for
// splits them (at spaces, tabs and newlines), that are plain slugs and whose story file is open. Its
// error joins StoryDeps' and each Open's; an Open that fails keeps the parent.
func moneyParents(m MoneyBoard, story string) ([]string, error) {
	deps, err := StoryDeps(m.Reader, story)
	errs := []error{err}
	var out []string
	for _, p := range strings.FieldsFunc(deps, moneyIFS) {
		if !moneySlug.MatchString(p) {
			continue
		}
		open, err := m.Open(m.Reader.Board + costsStories + p + itemSuffix)
		if err != nil {
			open = true
			errs = append(errs, err)
		}
		if open {
			out = append(out, p)
		}
	}
	return out, errors.Join(errs...)
}

// moneyIFS says whether r is in bash's default IFS: space, tab or newline.
func moneyIFS(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }

// costsHolds says whether a CostsValue answer holds a merge: anything but none or empty.
func costsHolds(v string) bool { return v != "" && v != costsNone }

// costsListStart are the ASCII bytes a line of a costs: list may start with: whitespace, the dash of
// a list item and the # of a comment line.
const costsListStart = whitespace + "-" + comment

// costsJoins says whether a line under costs: is a line of its list. awk skips a blank line or a
// comment line (/^[[:space:]]*(#.*)?$/) and joins one that starts with [[:space:]] or a -. The Go
// joins all of these: cut at its #, a line awk skips leaves only whitespace, which the clean drops. It
// also joins a line that starts with a byte outside ASCII, which a locale's [[:space:]] may hold. So
// the one line that ends the list is a line that starts with an ASCII byte outside costsListStart,
// which ends it in every locale.
func costsJoins(l string) bool {
	return l == "" || strings.IndexByte(costsListStart, l[0]) >= 0 || l[0] >= utf8.RuneSelf
}

// costsCut is awk's sub(/#.*/, ""): l up to its first #.
func costsCut(l string) string {
	head, _, _ := strings.Cut(l, comment)
	return head
}

// costsClean is the bash after the awk: the value less its ASCII whitespace and the bytes of
// costsDropped, then lowercased, byte by byte so a byte outside ASCII is kept as it is.
func costsClean(v string) string {
	out := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case strings.IndexByte(whitespace, c) >= 0 || strings.IndexByte(costsDropped, c) >= 0:
		case c >= 'A' && c <= 'Z':
			out = append(out, c+'a'-'A')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
