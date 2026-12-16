package waitpr

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// headView is the jq that gh pr view's head read hands gh: its six fields as one line of words.
const headView = `[.headRefOid, .mergeable, .baseRefName, .state, (.changedFiles | tostring), .headRefName] | join(" ")`

// headREST is PR_REST_HEAD: the same six words from REST's PR endpoint, for a read that leaves GraphQL
// out. A mergeable that is null is UNKNOWN, as GraphQL says while GitHub is still computing it.
const headREST = `[.head.sha, (if .mergeable == null then "UNKNOWN" elif .mergeable then "MERGEABLE" else "CONFLICTING" end), .base.ref, (if .merged then "MERGED" elif .state == "open" then "OPEN" else "CLOSED" end), (.changed_files | tostring), .head.ref] | join(" ")`

var headOid = regexp.MustCompile(`^[0-9a-f]{40}$`)

// HeadFields are the six words a head read gives: the head's SHA, its mergeable state, the base
// branch, the PR's state, its changed file count and its head branch.
type HeadFields struct {
	Oid, Mergeable, Base, State, Changed, Ref string
}

// ParseHeadFields is `read -r oid mergeable base state changed ref <<< "${out}"`: the first line's
// words, split on spaces and tabs, the last field taking the rest of the line; a field with no word
// is "".
func ParseHeadFields(out string) HeadFields {
	rest, _, _ := strings.Cut(out, "\n")
	var w [6]string
	for i := range 5 {
		rest = strings.TrimLeft(rest, " \t")
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			w[i], rest = rest, ""
			break
		}
		w[i], rest = rest[:end], rest[end:]
	}
	w[5] = strings.Trim(rest, " \t")
	return HeadFields{Oid: w[0], Mergeable: w[1], Base: w[2], State: w[3], Changed: w[4], Ref: w[5]}
}

// HeadRead is what one head read gave.
type HeadRead struct {
	Fields HeadFields
	OK     bool   // gh exited 0
	Cut    bool   // ctx ended first: the wait's 142, which ends it timed out
	Tail   string // the last line of gh's stderr, `$(tail -1 ...)` of it
}

// ReadHead reads a's PR's head once on host, within ctx: gh pr view's six fields, or with rest REST's
// PR endpoint in PR_REST_HEAD's words, which wait_pr reads once GraphQL's budget is spent. For rest the
// caller passes the conditional host (cmd/swarm/gh_env.go), whose REST reads go through .swarm/gh-etag.
func ReadHead(ctx context.Context, host iface.CodeHost, a Args, rest bool) HeadRead {
	args := []string{"pr", "view", a.N, "--repo", a.Repo, "--json",
		"headRefOid,mergeable,baseRefName,state,changedFiles,headRefName", "-q", headView}
	if rest {
		args = []string{"api", "repos/" + a.Repo + "/pulls/" + a.N, "-q", headREST}
	}
	r := host.Run(ctx, args...)
	return HeadRead{
		Fields: ParseHeadFields(string(r.Stdout)),
		OK:     r.Exit == 0 && r.NoStart == nil && !r.CutShort && r.Signal == 0,
		Cut:    r.CutShort,
		Tail:   headLastLine(string(r.Stderr)),
	}
}

// headLastLine is `$(tail -1 <file>)` of s: its last line, the empty one after a blank line too,
// without its newline.
func headLastLine(s string) string {
	s = strings.TrimSuffix(s, "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// HeadKind says what a head read means for the wait.
type HeadKind int

const (
	// HeadFound: the read found the PR's head. The wait takes it as its head when it has none yet, and
	// reads the PR again next pass while Unknown.
	HeadFound HeadKind = iota
	// HeadBehind: the PR's head is not --head's yet. The pass is pending, its checks not read, and Why is
	// its pending words.
	HeadBehind
	// HeadEnded: the wait ends here with exit 2, and Why is wait_pr_fail's words.
	HeadEnded
	// HeadUnread: the read failed, or gave no SHA. Why is the error the wait's error arm takes.
	HeadUnread
	// HeadCut: the read was cut at the deadline, which the wait ends on as timed out.
	HeadCut
)

// NoStale is HeadPass.Stale before any read found a head other than --head's.
const NoStale = -1

// HeadPass is what the wait knows when it judges a head read, its times in whole seconds on one clock,
// as bash's SECONDS.
type HeadPass struct {
	Head  string // the head the wait already found, "" before
	Stale int    // when the first read that found a head other than --head's came, or NoStale
	Now   int    // now
}

// HeadVerdict is a head read judged.
type HeadVerdict struct {
	Kind HeadKind
	Why  string
	// Unknown, on HeadFound, says the PR is open and GitHub is still computing its mergeable state.
	Unknown bool
	// Stale is the HeadPass.Stale the wait keeps for its next read.
	Stale int
}

// JudgeHead judges read for the wait a and p describe, as wait_pr does. A PR whose head is not --head's
// yet is pending until Grace after the first read that found it, and then ends the wait naming both;
// its mergeable state is that head's, so it is not judged. A head that is --head's, or any head when
// --head was not given or the wait has its head, ends the wait when it conflicts, naming the base.
func JudgeHead(read HeadRead, a Args, p HeadPass) HeadVerdict {
	v := HeadVerdict{Stale: p.Stale}
	f := read.Fields
	switch {
	case read.Cut:
		v.Kind = HeadCut
	case !read.OK || !headOid.MatchString(f.Oid):
		v.Kind, v.Why = HeadUnread, "gh cannot read the head of "+a.URL+": "+read.Tail
	case p.Head == "" && a.Want != "" && !strings.HasPrefix(f.Oid, a.Want):
		if v.Stale == NoStale {
			v.Stale = p.Now
		}
		v.Kind, v.Why = HeadBehind, "head "+f.Oid[:7]+", not "+a.Want
		if p.Now-v.Stale >= a.Grace {
			v.Kind = HeadEnded
			v.Why = fmt.Sprintf("the PR's head is %s, not %s, %ds after the first read that found it", f.Oid, a.Want, p.Now-v.Stale)
		}
	case f.Mergeable == "CONFLICTING":
		v.Kind, v.Why = HeadEnded, "conflicts with "+f.Base+": merge origin/"+f.Base+" in, then push"
	default:
		v.Kind, v.Unknown = HeadFound, f.Mergeable == "UNKNOWN" && f.State == "OPEN"
	}
	return v
}
