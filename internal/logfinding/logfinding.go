// Package logfinding is `swarm.sh log-finding`: it reads the flags before the kind (Flags) and checks
// and builds the findings.tsv row for one review finding (Record), each check and its text in the order
// bin/lib/reports.sh's record_finding had them. It touches no file: the entry appends the row.
package logfinding

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Reasons are why a finding was declined (--declined <reason>); deferred is one the round cap held back
// from round 2, or one of demote_kinds' kinds held back before it.
var Reasons = []string{"out-of-scope", "nit", "wrong", "deferred"}

// The outcomes a row can carry: fixed by default, declined with --declined, filed with --filed, stale
// with --stale for a finding the code had already fixed when review raised it, and escaped for a defect
// a later fix found (--reviewer escaped).
const (
	Fixed    = "fixed"
	Declined = "declined"
	Filed    = "filed"
	Stale    = "stale"
	Escaped  = "escaped"
)

const (
	usage   = "usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>"
	textMax = 200 // the most characters a text, a --because or a --stale why keeps
)

var (
	lowerWord = regexp.MustCompile(`^[a-z-]+$`)
	roundForm = regexp.MustCompile(`^[0-9]{1,3}$`)
	prURL     = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/pull/[0-9]+(/[^[:space:]]*)?$`)
	prShort   = regexp.MustCompile(`^[^/#[:space:]]+/[^/#[:space:]]+#[0-9]+$`)
)

// Flags is what the flags before the kind say. Why is --stale's. Clash is the first --stale beside a
// --declined or --filed, both flags in the order given, and "" with none. Reviewer, Round and Because
// are nil when their flag is missing; Skip is how many words the flags took.
type Flags struct {
	Outcome, Reason          string
	Why, Clash               string
	Reviewer, Round, Because *string
	Skip                     int
}

// ParseFlags reads --declined [reason], --filed, --stale [why], --reviewer, --round and --because, in
// any order, from the front of args, as finding_flags did. A --declined or --stale followed by a flag or
// nothing takes no word; each other flag but --filed takes the next word, or "" when there is none. The
// last outcome flag wins, and Clash keeps a --stale beside another. It checks nothing and never fails,
// so main reads the events target with it before the command runs.
func ParseFlags(args []string) Flags {
	f := Flags{Outcome: Fixed}
	for f.Skip < len(args) {
		flag, rest := args[f.Skip], args[f.Skip+1:]
		next, n := "", 1
		if len(rest) > 0 {
			next, n = rest[0], 2
		}
		switch flag {
		case "--filed":
			f.setOutcome(Filed)
			n = 1
		case "--declined":
			f.setOutcome(Declined)
			if n == 2 && strings.HasPrefix(next, "--") {
				n = 1
			} else if n == 2 {
				f.Reason = next
			}
		case "--stale":
			f.setOutcome(Stale)
			if strings.HasPrefix(next, "--") {
				next, n = "", 1
			}
			f.Why = next
		case "--round":
			f.Round = &next
		case "--because":
			f.Because = &next
		case "--reviewer":
			f.Reviewer = &next
		default:
			return f
		}
		f.Skip += n
	}
	return f
}

// setOutcome takes an outcome flag's outcome, and keeps the first clash of --stale with another one.
func (f *Flags) setOutcome(to string) {
	if f.Clash == "" && f.Outcome != Fixed && f.Outcome != to && (f.Outcome == Stale || to == Stale) {
		f.Clash = "--" + f.Outcome + " and --" + to
	}
	f.Outcome = to
}

// Rule is what the frame hands over: the reviewers' list as bash holds it (space-separated), and the
// finding kind rule, the pattern a kind matches and its most characters.
type Rule struct {
	Reviewers, KindRE string
	KindMax           int
}

// Record checks one finding and gives its findings.tsv row, without its newline, and the recorded:
// line to print. words are the arguments after the flags: the kind, the PR, then the text's words. A row
// is today's date, kind, PR, text, outcome and reviewer (unknown with no --reviewer); a declined row
// adds the reason, --round an eighth field after an empty reason, and --because a ninth after an empty
// round, where a stale row has its why. The text, --because and the why are cut to 200 characters with
// tabs, newlines and carriage returns made spaces. A --stale beside --declined or --filed is refused
// first. The error's text is the line to die with, after "swarm: ".
func Record(today time.Time, f Flags, words []string, r Rule) (row, recorded string, err error) {
	if f.Clash != "" {
		return "", "", errors.New(f.Clash + " do not go together")
	}
	kind, pr, text := word(words, 0), word(words, 1), ""
	if len(words) > 2 {
		text = strings.Join(words[2:], " ")
	}
	if kind == "" || pr == "" || blank(text) {
		return "", "", errors.New(usage)
	}
	outcome, reviewer := f.Outcome, "unknown"
	if f.Reviewer != nil {
		reviewer = *f.Reviewer
	}
	// A defect review missed is no finding review raised: its own outcome keeps it out of their counts.
	if reviewer == Escaped {
		if outcome != Fixed {
			return "", "", errors.New("an escaped defect is fixed, never declined or filed: drop --" + outcome)
		}
		outcome = Escaped
	}
	tail, err := extra(f, outcome)
	if err != nil {
		return "", "", err
	}
	if f.Reviewer != nil && !inList(reviewer, r.Reviewers) {
		return "", "", errors.New("reviewer '" + reviewer + "' must be one of: " + r.Reviewers)
	}
	if !kindOK(kind, r) {
		return "", "", errors.New("kind '" + kind + "' must be short kebab-case (" + strconv.Itoa(r.KindMax) + " characters at most), like vacuous-test")
	}
	if !prURL.MatchString(pr) && !prShort.MatchString(pr) {
		return "", "", errors.New("pr '" + pr + "' must be a PR URL or owner/repo#N, so the same PR always counts once")
	}
	row = strings.Join([]string{today.Format(time.DateOnly), kind, flat(pr), flat(cut(text)), outcome, reviewer}, "\t") + tail
	return row, "recorded " + kind + " (" + outcome + ")", nil
}

// extra is the row's fields past the reviewer, each after a tab: a declined row's reason, --round's
// round and --because's reason or a stale row's why, each earlier one left empty where a later one is set.
func extra(f Flags, outcome string) (string, error) {
	reason, round, because := "", "", ""
	if outcome == Declined {
		if !inList(f.Reason, strings.Join(Reasons, " ")) {
			return "", errors.New("--declined needs a reason, one of: " + strings.Join(Reasons, " "))
		}
		reason = "\t" + f.Reason
	}
	if outcome == Stale {
		if blank(f.Why) {
			return "", errors.New("--stale needs why the finding was already fixed, one line")
		}
		reason, because = "\t", "\t"+flat(cut(f.Why))
	}
	if f.Round != nil {
		if !roundForm.MatchString(*f.Round) {
			return "", errors.New("--round needs the review round, a number (0 for a plan or board PR)")
		}
		round, reason = "\t"+*f.Round, reason+tabIfEmpty(reason)
	}
	if f.Because != nil {
		if outcome != Declined {
			return "", errors.New("--because is the builder's reason for a decline: it needs --declined <reason>")
		}
		if blank(*f.Because) {
			return "", errors.New("--because needs the builder's reason, one line")
		}
		because = "\t" + flat(cut(*f.Because))
	}
	if because != "" {
		round += tabIfEmpty(round)
	}
	return reason + round + because, nil
}

// kindOK is whether kind matches the frame's kind pattern and is no longer than its most characters. A
// pattern that does not compile matches nothing, as bash's =~ fails on it.
func kindOK(kind string, r Rule) bool {
	re, err := regexp.Compile(r.KindRE) // loose-match: ok the frame's finding kind pattern, fixed in internal/framefields
	return err == nil && re.MatchString(kind) && len([]rune(kind)) <= r.KindMax
}

// inList is whether w is one lowercase word of the space-separated list.
func inList(w, list string) bool {
	return lowerWord.MatchString(w) && slices.Contains(strings.Fields(list), w)
}

// blank is whether s is only whitespace, as bash's [[:space:]] under a UTF-8 locale.
func blank(s string) bool { return strings.TrimFunc(s, unicode.IsSpace) == "" }

// cut is s's first 200 characters, as bash's ${s:0:200}; a byte that is no UTF-8 counts as one.
func cut(s string) string {
	n := 0
	for i := range s {
		if n == textMax {
			return s[:i]
		}
		n++
	}
	return s
}

// flat is s with each tab, newline and carriage return made a space, so a row keeps its columns.
func flat(s string) string { return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s) }

func tabIfEmpty(s string) string {
	if s == "" {
		return "\t"
	}
	return ""
}

// word is words[i], or "" past its end.
func word(words []string, i int) string {
	if i < len(words) {
		return words[i]
	}
	return ""
}
