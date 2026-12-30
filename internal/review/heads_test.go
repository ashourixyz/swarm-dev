package review

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// headsSlowExit is within's exit for a command its alarm killed.
const headsSlowExit = 142

// headsCase is one row of testdata/heads/cases.tsv, its values decoded as printf %b decodes them,
// with record.sh's defaults for the keys the row leaves out.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/review/testdata/heads/record.sh
type headsCase struct {
	name string
	kv   map[string]string
}

// pick is the case's answer for key@suffix, else key's, as record.sh's pick reads its files.
func (c headsCase) pick(key, suffix string) string {
	if v, ok := c.kv[key+"@"+suffix]; ok {
		return v
	}
	return c.kv[key]
}

// headsCases reads testdata/heads/cases.tsv.
func headsCases(t *testing.T) []headsCase {
	t.Helper()
	data, err := os.ReadFile("testdata/heads/cases.tsv")
	if err != nil {
		t.Fatal(err)
	}
	a, c, d := strings.Repeat("a", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	var out []headsCase
	for _, row := range strings.Split(string(data), "\n") {
		if row == "" || strings.HasPrefix(row, "#") {
			continue
		}
		f := strings.Split(row, "\t")
		hc := headsCase{name: f[0], kv: map[string]string{
			"slug": "s", "story": "yes", "prs": "", "want": a, "urls": "", "list": "[]", "view": "",
			"head": `{"headRefOid":"` + a + `"}`, "info": `{"baseRefName":"main","changedFiles":3}`,
			"mo": "merges:" + c + " " + d, "ci": "0:",
		}}
		for _, kv := range f[1:] {
			k, v, _ := strings.Cut(kv, "=")
			hc.kv[k] = headsUnescape(t, v)
		}
		out = append(out, hc)
	}
	return out
}

// headsUnescape decodes printf %b's \n, \t, \\ and \xHH, the escapes cases.tsv uses.
func headsUnescape(t *testing.T, v string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 == len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'x':
			n, err := strconv.ParseUint(v[i+1:i+3], 16, 8)
			if err != nil {
				t.Fatalf("%q: %v", v, err)
			}
			b.WriteByte(byte(n))
			i += 2
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// headsExpected reads testdata/heads/expected.txt: each case's block, its `== <case>` line left out.
func headsExpected(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/heads/expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, block := range strings.Split(string(data), "== ")[1:] {
		name, body, _ := strings.Cut(block, "\n")
		out[name] = body
	}
	return out
}

// headsFake is the case's gh, MergesOnly and CIHead, each answering as record.sh's stubs do and
// logging its call. Each read's context must carry a deadline no later than HeadsBound from now.
type headsFake struct {
	t     *testing.T
	c     headsCase
	calls []string
}

// deadline fails the test unless ctx ends within HeadsBound.
func (f *headsFake) deadline(ctx context.Context, what string) {
	d, ok := ctx.Deadline()
	if !ok || time.Until(d) > HeadsBound || time.Until(d) <= 0 {
		f.t.Errorf("%s: context deadline %v (set %v), want one within %v", what, d, ok, HeadsBound)
	}
}

func (f *headsFake) Run(ctx context.Context, args ...string) iface.GhResult {
	line := "gh " + strings.Join(args, " ")
	f.calls = append(f.calls, line)
	f.deadline(ctx, line)
	var v string
	switch {
	case args[0] == "pr" && args[1] == "list":
		v = f.c.pick("list", args[3])
	case args[0] == "pr" && args[1] == "view" && args[6] == "headRefOid":
		v = f.c.pick("head", args[4]+"/"+args[2])
	case args[0] == "pr" && args[1] == "view":
		v = f.c.pick("info", args[4]+"/"+args[2])
	case args[0] == "repo" && args[1] == "view":
		if v = f.c.pick("view", args[2]); v == "" {
			v = args[2]
		}
	default:
		f.t.Fatalf("unexpected %s", line)
	}
	if v == "fail" {
		return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502: Bad Gateway\n")}
	}
	if out, cut := strings.CutPrefix(v, "slow:"); cut || v == "slow" {
		return iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte(out + "\n")} // what gh wrote before the cut
	}
	return iface.GhResult{Stdout: []byte(v + "\n")}
}

func (f *headsFake) mergesOnly(repo, n, reviewed, head, base string) (merge.MergesOnlyResult, error) {
	f.calls = append(f.calls, strings.Join([]string{"mo", repo, n, reviewed, head, base}, " "))
	v := f.c.pick("mo", repo+"/"+n)
	kind, rest, _ := strings.Cut(v, ":")
	switch kind {
	case "merges":
		return merge.MergesOnlyResult{Merges: strings.Fields(rest)}, nil
	case "carried":
		return merge.MergesOnlyResult{Carried: true}, nil
	case "why":
		return merge.MergesOnlyResult{Why: rest}, nil
	}
	return merge.MergesOnlyResult{}, errors.New(rest)
}

func (f *headsFake) ciHead(ctx context.Context, repo, head, base, n string, changed int) (int, string) {
	line := strings.Join([]string{"ci _ci-gate head", repo, head, base, n, strconv.Itoa(changed)}, " ")
	f.calls = append(f.calls, line)
	f.deadline(ctx, line)
	v := f.c.pick("ci", repo+"/"+n)
	if v == "slow" {
		return headsSlowExit, ""
	}
	rc, text, _ := strings.Cut(v, ":")
	code, err := strconv.Atoi(rc)
	if err != nil {
		f.t.Fatalf("ci answer %q: %v", v, err)
	}
	return code, text + "\n"
}

// headsBlock runs Heads over the case and gives its block as record.sh wrote bash's.
func headsBlock(t *testing.T, c headsCase) string {
	f := &headsFake{t: t, c: c}
	var stderr bytes.Buffer
	res, err := Heads(HeadsDeps{Host: f, Stderr: &stderr, Words: storyprs.Words, MergesOnly: f.mergesOnly, CIHead: f.ciHead},
		HeadsItem{Slug: c.kv["slug"], Story: c.kv["story"] == "yes", PRs: c.kv["prs"]}, c.kv["want"], strings.Fields(c.kv["urls"]))
	var b strings.Builder
	if err != nil {
		b.WriteString("rc 1\n")
	} else {
		b.WriteString("rc 0\nnamed " + strings.Join(res.Named, " ") + "\n")
		for _, a := range res.Accepted {
			b.WriteString("accepted " + a.URL + " " + a.Head + " " + a.Base + " " + a.Merges + "\n")
		}
	}
	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if err != nil {
		lines = append(lines, "swarm: "+err.Error())
	}
	for _, l := range lines {
		if l != "" {
			b.WriteString("stderr " + l + "\n")
		}
	}
	for _, l := range f.calls {
		b.WriteString("call " + l + "\n")
	}
	return b.String()
}

// If Heads parted from bash's review_heads on any case record.sh ran it over (a PR left uncovered, a
// twin under a former owner, a read that failed or ran past REVIEW_HEAD_SECONDS, a moved head that is or
// is not merges only, green or not), its block would differ from the one recorded from the bash: its
// exit, REVIEW_NAMED, REVIEW_ACCEPTED, its stderr lines or the reads it made, in order.
func TestHeadsRecorded(t *testing.T) {
	want := headsExpected(t)
	cases := headsCases(t)
	if len(want) != len(cases) {
		t.Fatalf("expected.txt has %d blocks for cases.tsv's %d cases", len(want), len(cases))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, ok := want[c.name]
			if !ok {
				t.Fatalf("no recorded block for %q", c.name)
			}
			if got := headsBlock(t, c); got != w {
				t.Errorf("Heads gave\n%s\nbash recorded\n%s", got, w)
			}
		})
	}
}

// If Heads read a URL it was not given as a PR URL, or a reviewed head that is not a full SHA, it would
// index past the URL's parts or the SHA's seventh character; it refuses both, as mark_review did first.
func TestHeadsRefusesBadInput(t *testing.T) {
	f := &headsFake{t: t}
	d := HeadsDeps{Host: f, Words: storyprs.Words, MergesOnly: f.mergesOnly, CIHead: f.ciHead}
	for _, c := range []struct{ want, url, line string }{
		{"abc", "https://github.com/o/r/pull/7", "review: --head takes a full 40-character SHA, not 'abc'"},
		{strings.Repeat("a", 40), "https://github.com/o/r/issues/7", "review: not a PR URL: https://github.com/o/r/issues/7"},
	} {
		if _, err := Heads(d, HeadsItem{Slug: "s"}, c.want, []string{c.url}); err == nil || err.Error() != c.line {
			t.Errorf("Heads(%q, %q): %v, want %q", c.want, c.url, err, c.line)
		}
	}
	if len(f.calls) > 0 {
		t.Errorf("Heads read %q before refusing", f.calls)
	}
}
