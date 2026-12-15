package ghcache

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// GH runs gh with args and returns its JSON as pyjson decodes it, or nil when gh fails, as
// report.py's gh does. The caller passes it, so this package starts no process.
type GH func(args ...string) any

// ErrNotObject is a member gh_cache.py reads with .get that holds a value neither empty nor an
// object, such as a PR's head given as a string. gh_cache.py raises AttributeError there.
var ErrNotObject = errors.New("ghcache: a member read as an object holds something else")

// ErrUnkeyable is an updated_at that is a list or an object, which gh_cache.py's as_of writes with
// Python's str() and the Go does not. GitHub sends a string or null.
var ErrUnkeyable = errors.New("ghcache: an updated_at that is a list or an object names no record")

// The members of a PR that pull keeps and commits reads.
const (
	stateKey     = "state"
	closedState  = "closed"
	mergedAtKey  = "merged_at"
	updatedKey   = "updated_at"
	refKey       = "ref"
	shaKey       = "sha"
	commitKey    = "commit"
	messageKey   = "message"
	committerKey = "committer"
	dateKey      = "date"
)

// refSides are the PR's two branches pull keeps, in the order it keeps them.
var refSides = [...]string{"head", "base"}

// Cached is gh_cache.py's cached: k's record from the cache when done says it is finished (a
// damaged one is not), else fetch's answer, written as what keep keeps of it once done says it is
// finished. A nil keep keeps it all. An error from keep returns with nothing written.
func (c Cache) Cached(k Key, fetch func() any, done func(any) bool, keep func(any) (any, error)) (any, error) {
	if got := c.Get(k); got != nil && done(got) {
		return got, nil
	}
	got := fetch()
	if got == nil || !done(got) {
		return got, nil
	}
	if keep != nil {
		var err error
		if got, err = keep(got); err != nil {
			return nil, err
		}
	}
	c.Put(k, got)
	return got, nil
}

// Closed reports whether pr is an object whose state is "closed".
func Closed(pr any) bool {
	o, ok := pr.(pyjson.Object)
	return ok && member(o, stateKey) == closedState
}

// Merged reports whether pr is closed with a merged_at Python reads as true.
func Merged(pr any) bool {
	return Closed(pr) && truthy(member(pr.(pyjson.Object), mergedAtKey))
}

// Pull is gh api repos/<repo>/pulls/<n>, cached once the PR is merged (a closed one can be
// reopened, so it is read again each time). It keeps what flow reads alone: state, merged_at,
// updated_at and the head and base refs, in that order.
func (c Cache) Pull(repo, n string, gh GH) (any, error) {
	return c.Cached(Key{repo, "pulls/" + n}, func() any { return gh("api", "repos/"+repo+"/pulls/"+n) }, Merged, keepPull)
}

func keepPull(v any) (any, error) {
	p := v.(pyjson.Object) // Merged said it is one
	kept := pyjson.Object{
		{Key: stateKey, Value: member(p, stateKey)},
		{Key: mergedAtKey, Value: member(p, mergedAtKey)},
		{Key: updatedKey, Value: member(p, updatedKey)},
	}
	for _, side := range refSides {
		ref, err := getOr(member(p, side), refKey)
		if err != nil {
			return nil, err
		}
		kept = append(kept, pyjson.Member{Key: side, Value: pyjson.Object{{Key: refKey, Value: ref}}})
	}
	return kept, nil
}

// AsOf is the key of PR n's records as pr (Pull's) stands, as gh_cache.py's as_of: <n>-<updated_at>,
// as a reopened PR, or a push to it, moves its updated_at; n alone when pr is no object.
func AsOf(n string, pr any) (string, error) {
	o, ok := pr.(pyjson.Object)
	if !ok {
		return n, nil
	}
	at := member(o, updatedKey)
	if !truthy(at) {
		return n + "-", nil
	}
	s, err := pyStr(at)
	return n + "-" + s, err
}

// Forget deletes PR n's kind records kept under another updated_at than pr's (Pull's), as
// gh_cache.py's forget, best effort: a reopened PR, or one read again under a fresh run, is then
// kept under its newest key alone. It does nothing with no cache or when pr is no object.
func (c Cache) Forget(repo, kind, n string, pr any) {
	if _, ok := pr.(pyjson.Object); !ok || c.root() == "" {
		return
	}
	at, err := AsOf(n, pr)
	if err != nil {
		return
	}
	keep := c.path(Key{repo, kind + "/" + at})
	found, err := c.Store.Glob(pyDirname(keep), n+"-*"+fileSuffix)
	if err != nil {
		return
	}
	for _, p := range found {
		if p != keep {
			_ = c.Store.Remove(p) // best effort, as gh_cache.py's forget
		}
	}
}

// Commits is PR n's commits, their pages slurped, cached while pr (Pull's) is closed, each its sha,
// message and committer date alone. A record cached before the date was kept has none, so a caller
// reads a missing date as unknown. It then forgets the commits kept under pr's older keys.
func (c Cache) Commits(repo, n string, pr any, gh GH) (any, error) {
	at, err := AsOf(n, pr)
	if err != nil {
		return nil, err
	}
	fetch := func() any {
		return gh("api", "--paginate", "--slurp", "repos/"+repo+"/pulls/"+n+"/commits?per_page=100")
	}
	done := func(pages any) bool {
		_, ok := pages.([]any)
		return Closed(pr) && ok
	}
	got, err := c.Cached(Key{repo, "commits/" + at}, fetch, done, keepCommits)
	if err != nil {
		return nil, err
	}
	c.Forget(repo, "commits", n, pr)
	return got, nil
}

// keepCommits keeps each page that is a list, and of it each commit that is an object, as
// {"sha": ..., "commit": {"message": ..., "committer": {"date": ...}}}. flow's review_wait section
// reads the date: when a merge of main into the branch was made.
func keepCommits(v any) (any, error) {
	kept := []any{}
	for _, page := range v.([]any) { // done said it is a list
		list, ok := page.([]any)
		if !ok {
			continue
		}
		out := []any{}
		for _, item := range list {
			commit, ok := item.(pyjson.Object)
			if !ok {
				continue
			}
			msg, err := getOr(member(commit, commitKey), messageKey)
			if err != nil {
				return nil, err
			}
			committer, err := getOr(member(commit, commitKey), committerKey)
			if err != nil {
				return nil, err
			}
			date, err := getOr(committer, dateKey)
			if err != nil {
				return nil, err
			}
			out = append(out, pyjson.Object{
				{Key: shaKey, Value: member(commit, shaKey)},
				{Key: commitKey, Value: pyjson.Object{
					{Key: messageKey, Value: msg},
					{Key: committerKey, Value: pyjson.Object{{Key: dateKey, Value: date}}},
				}},
			})
		}
		kept = append(kept, out)
	}
	return kept, nil
}

// getOr is Python's (v or {}).get(key): nil when v is false to Python, key's value when v is an
// object, else ErrNotObject.
func getOr(v any, key string) (any, error) {
	if !truthy(v) {
		return nil, nil
	}
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil, ErrNotObject
	}
	return member(o, key), nil
}

// truthy is Python's bool() of a value pyjson decodes.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case int:
		return x != 0
	case float64:
		return x != 0 // NaN is true, as in Python
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt, past int64, is never zero
}

// pyStr is Python's str() of a scalar pyjson decodes; a list or an object gives ErrUnkeyable.
func pyStr(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case bool:
		if x {
			return "True", nil
		}
		return "False", nil
	case float64:
		return pyFloat(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case int:
		return strconv.Itoa(x), nil
	case pyjson.BigInt:
		return string(x), nil
	case nil:
		return "None", nil
	}
	return "", ErrUnkeyable // a list or an object
}

// The decimal exponents between which Python's repr of a float writes no exponent.
const (
	minPlainExp = -4
	maxPlainExp = 16
)

// pyFloat is Python's repr of f: its shortest digits, with an exponent of at least two digits when
// that exponent is below -4 or 16 or more, else plainly with at least one decimal.
func pyFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(sci[strings.LastIndexByte(sci, 'e')+1:])
	if exp < minPlainExp || exp >= maxPlainExp {
		return sci
	}
	plain := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(plain, ".") {
		plain += ".0"
	}
	return plain
}
