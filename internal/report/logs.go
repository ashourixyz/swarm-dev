package report

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// Price is one model family's list price per million tokens, in Tokens' order: input, cache write,
// cache read and output.
type Price [4]float64

// FamilyPrice is a model family, matched as a substring of a log's model name, and its Price.
type FamilyPrice struct {
	Family string
	Price  Price
}

// Prices is report.py's PRICES, in its order, since a model takes the first family it contains: list
// prices per million tokens as of 2026-09, cache writes at the 1-hour cache's 2x input.
var Prices = []FamilyPrice{
	{"fable", Price{10, 20, 0.25, 20}},
	{"opus", Price{4, 8, 0.20, 20}},
	{"sonnet", Price{2, 4, 0.20, 10}},
	{"haiku", Price{1, 2, 0.10, 5}},
}

// tokensPerMillion is what a Price's unit divides by.
const tokensPerMillion = 1e6

// Tokens is one turn's or one session's token counts: input, cache write, cache read and output. A
// count is a float64, where Python keeps an int an int, so the sums and costs match report.py's
// while every count stays below 2^53, and an int and a whole float read alike.
type Tokens [4]float64

// tokenKeys are the usage fields Tokens reads, in its order.
var tokenKeys = [4]string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "output_tokens"}

// The suffixes of a session's live log and of close's copy of it.
const (
	liveSuffix    = ".jsonl"
	archiveSuffix = ".jsonl.gz"
	gzSuffix      = ".gz"
)

// noSession is the session field agents.tsv holds for an agent with no session log.
const noSession = "-"

// Logs reads Claude Code's session logs through a Store, as report.py's session_log, log_lines,
// turns and session_usage do.
type Logs struct {
	Store iface.Store
}

// SessionLog is report.py's session_log: the path of session's log, projects/*/<session>.jsonl, or
// else close's copy, archive/*-<session>.jsonl.gz, or "" for none, for a session of "" or "-", and
// for an archive of "". Both folders are taken literally, a name with [, ] or * in it too, and so is
// the session. Where Python takes the first path its glob lists, in the folder's own order, this
// takes the first in sorted order; a session's log is in one project folder.
func (l Logs) SessionLog(projects, session, archive string) string {
	if session == "" || session == noSession {
		return ""
	}
	if p := l.first(projects, "*"+string(filepath.Separator)+escapeGlob(session)+liveSuffix); p != "" || archive == "" {
		return p
	}
	return l.first(archive, "*-"+escapeGlob(session)+archiveSuffix)
}

// first is the first path Glob gives for pattern under dir, or "" for none or a bad pattern.
func (l Logs) first(dir, pattern string) string {
	paths, err := l.Store.Glob(dir, pattern)
	if err != nil || len(paths) == 0 {
		return ""
	}
	return paths[0]
}

// escapeGlob makes s match itself in a Glob pattern: a backslash before each byte filepath.Match
// reads as special.
func escapeGlob(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(`*?[]\`, s[i]) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// LogLines is report.py's log_lines: path's lines, each with its "\n" but a last one without, read
// as Python's text mode reads them. Bytes that are not UTF-8 are dropped, as errors="ignore" drops
// them, and "\r\n" and a lone "\r" end a line as "\n" does. A path ending .gz is gunzipped. A path
// that cannot be read gives none. A .gz that ends early or is damaged, a .gz holding plain text too,
// gives the lines that ended before the damage, as Python's reader yields them before it raises.
func (l Logs) LogLines(path string) []string {
	data, err := l.Store.ReadFile(path)
	if err != nil {
		return nil
	}
	damaged := false
	if strings.HasSuffix(path, gzSuffix) {
		data, damaged = gunzip(data)
	}
	text := pytext.DecodeIgnore(data)
	if damaged {
		// Python's newline decoder holds a last "\r" back until it sees whether "\n" follows.
		text = strings.TrimSuffix(text, "\r")
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if damaged {
		text = text[:strings.LastIndexByte(text, '\n')+1] // the line the damage cut is lost
	}
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// gunzip is data's gzip members unpacked, as Python's gzip reader hands them on before it raises, and
// whether a damaged or cut member stopped the read before the end. Zero bytes after a member are
// padding, which Python skips. A member that ends early, or whose checksum or length is wrong, keeps
// what it gave, as Python's reader returns that before the read that raises. A member whose deflate
// data is corrupt gives nothing, as zlib raises without returning what that read decoded. For a
// member longer than one of Python's reads, Python keeps the reads before the bad one, and where
// they end depends on the Python: 8 KiB a read on 3.9, 128 KiB on 3.14. No one rule matches both,
// so this keeps the rule they share for a short member.
func gunzip(data []byte) ([]byte, bool) {
	r := bytes.NewReader(data)
	var out []byte
	for first := true; ; first = false {
		if !first {
			skipZeros(r)
		}
		if r.Len() == 0 {
			return out, false // an empty file, which Python reads as no lines, or the last member's end
		}
		zr, err := gzip.NewReader(r)
		if err != nil {
			return out, true
		}
		zr.Multistream(false)
		member, err := io.ReadAll(zr)
		var corrupt flate.CorruptInputError
		if errors.As(err, &corrupt) {
			return out, true
		}
		out = append(out, member...)
		if err != nil {
			return out, true
		}
	}
}

// skipZeros moves r past the zero bytes at its place.
func skipZeros(r *bytes.Reader) {
	for {
		c, err := r.ReadByte()
		if err != nil {
			return
		}
		if c != 0 {
			_ = r.UnreadByte() // cannot fail straight after a ReadByte
			return
		}
	}
}

// Turn is one turn of a session's log, as report.py's turns yields it: the log line's record, the
// model, its tokens and its estimated cost in USD, 0 for a model no Prices family matches.
type Turn struct {
	Record pyjson.Object
	Model  string
	Tokens Tokens
	USD    float64
}

// Seen holds the message ids Turns has counted, as report.py's seen set does, keyed so that two ids
// Python's set takes as one (1, 1.0 and true) are one key here too.
type Seen map[string]bool

// unknownModel is the model a turn with no model field takes.
const unknownModel = "?"

// Turns is report.py's turns: each turn of path's log once, skipping a message id seen already holds
// and adding each it counts. A line is skipped when it is no JSON object, its message is no object,
// its usage or id is missing or empty, its id is a list or object, its usage is no object, a token is
// no number (true counts as 1, as a Python bool is an int) or its model is no string.
func (l Logs) Turns(path string, seen Seen) []Turn {
	var out []Turn
	for _, line := range l.LogLines(path) {
		t, key, ok := turnOf(line)
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

// turnOf is line's turn and its id's Seen key, or false when report.py's turns skips the line
// whatever seen holds.
func turnOf(line string) (Turn, string, bool) {
	v, err := pyjson.Decode([]byte(line))
	d, isObject := v.(pyjson.Object)
	if err != nil || !isObject {
		return Turn{}, "", false
	}
	m := pyjson.Object{}
	if msg, _ := d.Get("message"); truthy(msg) {
		if m, isObject = msg.(pyjson.Object); !isObject {
			return Turn{}, "", false
		}
	}
	u, _ := m.Get("usage")
	id, _ := m.Get("id")
	usage, isObject := u.(pyjson.Object)
	key, hashable := idKey(id)
	if !truthy(u) || !truthy(id) || !hashable || !isObject {
		return Turn{}, "", false
	}
	t := Turn{Record: d, Model: unknownModel}
	if model, has := m.Get("model"); has {
		if t.Model, isObject = model.(string); !isObject {
			return Turn{}, "", false
		}
	}
	for i, k := range tokenKeys {
		x, has := usage.Get(k)
		if !has {
			continue
		}
		if t.Tokens[i], isObject = number(x); !isObject {
			return Turn{}, "", false
		}
	}
	t.USD = cost(t.Model, t.Tokens)
	return t, key, true
}

// cost is tokens' estimated USD at the first Prices family model contains, summed in report.py's
// order, or 0 for none.
func cost(model string, tokens Tokens) float64 {
	for _, fp := range Prices {
		if strings.Contains(model, fp.Family) {
			sum := 0.0
			for i, x := range tokens {
				sum += x * fp.Price[i]
			}
			return sum / tokensPerMillion
		}
	}
	return 0
}

// number is v as a token count, and whether Python's isinstance(v, (int, float)) holds for it.
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case int64:
		return float64(v), true
	case pyjson.BigInt:
		f, _ := strconv.ParseFloat(string(v), 64) // past float64's range it is ±Inf, where Python raises
		return f, true
	case float64:
		return v, true
	}
	return 0, false
}

// truthy is Python's bool(v) for a decoded JSON value.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true // a BigInt is past int64, so never 0
}

// idKey is id's key in a Seen, equal for ids Python's set holds as one: a string by its text, and a
// number by its value, so 1, 1.0 and true share a key. A list or object is unhashable in Python,
// which raises TypeError, so it gives false.
func idKey(id any) (string, bool) {
	switch id := id.(type) {
	case string:
		return "s" + id, true
	case bool:
		if id {
			return "n1", true
		}
		return "n0", true
	case int64:
		return "n" + strconv.FormatInt(id, 10), true
	case pyjson.BigInt:
		return "n" + string(id), true
	case float64:
		if !math.IsInf(id, 0) && id == math.Trunc(id) {
			return "n" + strconv.FormatFloat(id, 'f', 0, 64), true // a whole float's exact digits
		}
		return "f" + strconv.FormatFloat(id, 'g', -1, 64), true
	}
	return "", false
}

// SessionUsage is report.py's session_usage: the sum of Turns' tokens and costs over path's log, and
// the set of models its turns name.
func (l Logs) SessionUsage(path string, seen Seen) (Tokens, float64, map[string]bool) {
	var tok Tokens
	usd, models := 0.0, map[string]bool{}
	for _, t := range l.Turns(path, seen) {
		models[t.Model] = true
		for i, x := range t.Tokens {
			tok[i] += x
		}
		usd += t.USD
	}
	return tok, usd, models
}
