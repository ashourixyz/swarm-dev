package logfinding

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

var testRule = Rule{Reviewers: "codex lead escaped", KindRE: `^[a-z0-9]+(-[a-z0-9]+)*$`, KindMax: 32}

func flagsFor(args ...string) string {
	f := ParseFlags(args)
	s := f.Outcome + "|" + f.Reason + "|" + strconv.Itoa(f.Skip)
	for _, p := range []*string{f.Reviewer, f.Round, f.Because} {
		if p == nil {
			s += "|-"
		} else {
			s += "|=" + *p
		}
	}
	return s
}

// TestParseFlags pins each flag's words, their order, a --declined with no reason before a flag, a bare
// trailing flag, and that the first word that is no flag ends them.
func TestParseFlags(t *testing.T) {
	cases := map[string][]string{
		"fixed||0|-|-|-":                 {"k", "o/r#1", "t"},
		"declined|nit|4|=codex|-|-":      {"--declined", "nit", "--reviewer", "codex", "k"},
		"declined||3|=codex|-|-":         {"--declined", "--reviewer", "codex", "k"},
		"declined||1|-|-|-":              {"--declined"},
		"filed||3|-|=2|-":                {"--filed", "--round", "2", "k"},
		"declined|wrong|4|-|-|=a reason": {"--because", "a reason", "--declined", "wrong", "k", "--round", "1"},
		"fixed||1|=|-|-":                 {"--reviewer"},
		"fixed||2|-|=--filed|-":          {"--round", "--filed"},
	}
	for want, args := range cases {
		if got := flagsFor(args...); got != want {
			t.Errorf("ParseFlags(%q) = %q, want %q", args, got, want)
		}
	}
}

// TestStaleParseFlags pins --stale's why and its words, a --stale with no why before a flag or at the end,
// and that a --stale beside another outcome flag is kept as a clash, in the order given.
func TestStaleParseFlags(t *testing.T) {
	cases := []struct {
		args                []string
		outcome, why, clash string
		skip                int
	}{
		{[]string{"--stale", "why", "k"}, Stale, "why", "", 2},
		{[]string{"--stale"}, Stale, "", "", 1},
		{[]string{"--stale", "--round", "2", "k"}, Stale, "", "", 3},
		{[]string{"--stale", "a", "--stale", "b", "k"}, Stale, "b", "", 4},
		{[]string{"--stale", "w", "--declined", "nit", "k"}, Declined, "w", "--stale and --declined", 4},
		{[]string{"--filed", "--stale", "w", "--declined", "nit", "k"}, Declined, "w", "--filed and --stale", 5},
		{[]string{"--filed", "--declined", "nit", "k"}, Declined, "", "", 3},
	}
	for _, c := range cases {
		f := ParseFlags(c.args)
		if f.Outcome != c.outcome || f.Why != c.why || f.Clash != c.clash || f.Skip != c.skip {
			t.Errorf("ParseFlags(%q) = outcome %q, why %q, clash %q, skip %d; want %q, %q, %q, %d",
				c.args, f.Outcome, f.Why, f.Clash, f.Skip, c.outcome, c.why, c.clash, c.skip)
		}
	}
}

// TestRecord pins each check's line in record_finding's order, each row's fields and the recorded: line.
func TestRecord(t *testing.T) {
	day := time.Date(2026, 12, 16, 23, 0, 0, 0, time.UTC)
	long := strings.Repeat("é", 210)
	cases := []struct{ name, args, row, err string }{
		{"fixed", "k|o/r#1|a|line", "2026-12-16\tk\to/r#1\ta line\tfixed\tunknown", ""},
		{"declined, round and because", "--declined|nit|--reviewer|codex|--round|2|--because|b\tc|k|https://github.com/o/r/pull/3/files|t",
			"2026-12-16\tk\thttps://github.com/o/r/pull/3/files\tt\tdeclined\tcodex\tnit\t2\tb c", ""},
		{"round leaves an empty reason", "--round|0|k|o/r#1|t", "2026-12-16\tk\to/r#1\tt\tfixed\tunknown\t\t0", ""},
		{"because leaves an empty round", "--declined|wrong|--because|x|k|o/r#1|t", "2026-12-16\tk\to/r#1\tt\tdeclined\tunknown\twrong\t\tx", ""},
		{"a because cut at 200 characters and flattened", "--declined|nit|--because|a\tb\nc\r" + long + "|k|o/r#1|t",
			"2026-12-16\tk\to/r#1\tt\tdeclined\tunknown\tnit\t\ta b c " + long[:2*194], ""},
		{"filed", "--filed|k|o/r#1|t", "2026-12-16\tk\to/r#1\tt\tfiled\tunknown", ""},
		{"escaped", "--reviewer|escaped|k|o/r#1|t", "2026-12-16\tk\to/r#1\tt\tescaped\tescaped", ""},
		{"text cut at 200 characters and flattened", "k|o/r#1|a\tb\nc\r" + long, "2026-12-16\tk\to/r#1\ta b c " + long[:2*194] + "\tfixed\tunknown", ""},
		{"stale", "--stale|why|k|o/r#1|a|line", "2026-12-16\tk\to/r#1\ta line\tstale\tunknown\t\t\twhy", ""},
		{"stale with a round", "--stale|why|--round|2|k|o/r#1|t", "2026-12-16\tk\to/r#1\tt\tstale\tunknown\t\t2\twhy", ""},
		{"a stale why cut at 200 characters and flattened", "--stale|a\tb" + strings.Repeat("x", 247) + "|k|o/r#1|t",
			"2026-12-16\tk\to/r#1\tt\tstale\tunknown\t\t\ta b" + strings.Repeat("x", 197), ""},
		{"stale with no word", "--stale", "", usage},
		{"stale with a blank why", "--stale| \t|k|o/r#1|t", "", "--stale needs why the finding was already fixed, one line"},
		{"stale before a flag", "--stale|--round|2|k|o/r#1|t", "", "--stale needs why the finding was already fixed, one line"},
		{"stale then declined", "--stale|w|--declined|nit|k|o/r#1|t", "", "--stale and --declined do not go together"},
		{"declined then stale", "--declined|nit|--stale|w|k|o/r#1|t", "", "--declined and --stale do not go together"},
		{"stale then filed", "--stale|w|--filed|k|o/r#1|t", "", "--stale and --filed do not go together"},
		{"filed then stale", "--filed|--stale|w|k|o/r#1|t", "", "--filed and --stale do not go together"},
		{"stale with no why then filed", "--stale|--filed|k|o/r#1|t", "", "--stale and --filed do not go together"},
		{"a clash before the usage", "--stale|--filed", "", "--stale and --filed do not go together"},
		{"stale and escaped", "--stale|w|--reviewer|escaped|k|o/r#1|t", "", "an escaped defect is fixed, never declined or filed: drop --stale"},
		{"because with stale", "--stale|w|--because|x|k|o/r#1|t", "", "--because is the builder's reason for a decline: it needs --declined <reason>"},
		{"no kind", "", "", usage},
		{"a blank text", "k|o/r#1| \t　", "", usage},
		{"escaped before the reason", "--declined|--reviewer|escaped|BAD|o/r#1|t", "", "an escaped defect is fixed, never declined or filed: drop --declined"},
		{"no reason", "--declined|--round|x|BAD|o/r#1|t", "", "--declined needs a reason, one of: out-of-scope nit wrong deferred"},
		{"a reason not listed", "--declined|maybe|k|o/r#1|t", "", "--declined needs a reason, one of: out-of-scope nit wrong deferred"},
		{"round before because", "--round|1000|--because|x|BAD|o/r#1|t", "", "--round needs the review round, a number (0 for a plan or board PR)"},
		{"an empty round", "--round||k|o/r#1|t", "", "--round needs the review round, a number (0 for a plan or board PR)"},
		{"a round that is a word", "--round|x|k|o/r#1|t", "", "--round needs the review round, a number (0 for a plan or board PR)"},
		{"a round below 0", "--round|-1|k|o/r#1|t", "", "--round needs the review round, a number (0 for a plan or board PR)"},
		{"a round that is no whole number", "--round|1.5|k|o/r#1|t", "", "--round needs the review round, a number (0 for a plan or board PR)"},
		{"because without declined", "--because|x|--reviewer|nobody|k|o/r#1|t", "", "--because is the builder's reason for a decline: it needs --declined <reason>"},
		{"because with filed", "--filed|--because|x|k|o/r#1|t", "", "--because is the builder's reason for a decline: it needs --declined <reason>"},
		{"a blank because", "--declined|nit|--because|  |k|o/r#1|t", "", "--because needs the builder's reason, one line"},
		{"reviewer before kind", "--reviewer|unknown|BAD|o/r#1|t", "", "reviewer 'unknown' must be one of: codex lead escaped"},
		{"an empty reviewer", "--reviewer||k|o/r#1|t", "", "reviewer '' must be one of: codex lead escaped"},
		{"two reviewers in one", "--reviewer|codex lead|k|o/r#1|t", "", "reviewer 'codex lead' must be one of: codex lead escaped"},
		{"kind before pr", "Vacuous|#1|t", "", "kind 'Vacuous' must be short kebab-case (32 characters at most), like vacuous-test"},
		{"an overlong kind", strings.Repeat("a", 33) + "|o/r#1|t", "", "kind '" + strings.Repeat("a", 33) + "' must be short kebab-case (32 characters at most), like vacuous-test"},
		{"a shorthand pr", "k|#12|t", "", "pr '#12' must be a PR URL or owner/repo#N, so the same PR always counts once"},
		{"junk after the number", "k|https://github.com/o/r/pull/1x2|t", "", "pr 'https://github.com/o/r/pull/1x2' must be a PR URL or owner/repo#N, so the same PR always counts once"},
	}
	for _, c := range cases {
		var args []string
		if c.args != "" {
			args = strings.Split(c.args, "|")
		}
		f := ParseFlags(args)
		row, recorded, err := Record(day, f, args[f.Skip:], testRule)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if row != c.row || got != c.err {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, row, got, c.row, c.err)
		}
		if c.err == "" && recorded != "recorded k ("+strings.Split(c.row, "\t")[4]+")" {
			t.Errorf("%s: recorded %q", c.name, recorded)
		}
	}
	bad := testRule
	bad.KindRE = "("
	if _, _, err := Record(day, ParseFlags(nil), []string{"k", "o/r#1", "t"}, bad); err == nil || !strings.HasPrefix(err.Error(), "kind 'k'") {
		t.Errorf("a kind pattern that does not compile: got %v, want the kind refusal", err)
	}
}
