package merge

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	runURL        = "https://github.com/o/r/pull/7"
	runRepo       = "o/r"
	runSlug       = "s"                                        // the story the story route's item check finds in review
	runMoneyStory = "m"                                        // the story a money hold names
	runHeadA      = "abcdef0123456789abcdef0123456789abcdef01" // the PR's head
	runOID        = "0123456789abcdef0123456789abcdef01234567" // the merge commit
)

// runHolds are the hold kinds the steps that hold give with a refusal.
var runHolds = map[string]string{
	"money": "money", "story-files": "protected", "dropped": "dropped-lines", "grant": "protected",
	"board-costs": "money", "direct": "review", "queue": "dropped-lines",
}

// runStub is a RunSteps whose every step records its name in calls and refuses, lands or answers as the
// case sets. Its lock is a holder, as the switch's is: a branch takes it and keeps it on a refusal or a
// landed line, as bash's branches leave it to the EXIT trap; FreeLock frees it. A direct merge frees it
// as it merges, and an enqueue as it enqueues, but a release's.
type runStub struct {
	route, merge, admin, queue string
	asked                      func() bool
	refuse, landed             map[string]string
	draftOut                   string
	draftFails, refuseClaimed  bool
	methodOut                  string
	methodCode                 int
	oid                        string
	waitRC, waitStop, pushStop int
	waitWhy, tailDie           string

	calls   []string
	records [][]string
	methods []string // the method each step that takes one was given
	tail    []any    // what the tail or Landed was given
	locked  bool
}

func newRunStub(route, merge, admin, queue string) *runStub {
	return &runStub{route: route, merge: merge, admin: admin, queue: queue, refuse: map[string]string{},
		landed: map[string]string{}, methodOut: "squash", oid: runOID, waitWhy: "ok"}
}

// call records name and gives its refusal.
func (b *runStub) call(name string) string {
	b.calls = append(b.calls, name)
	return b.refuse[name]
}

func (b *runStub) note(name string) func(context.Context) {
	return func(context.Context) { b.call(name) }
}

func (b *runStub) refuser(name string) func(context.Context) string {
	return func(context.Context) string { return b.call(name) }
}

// holder is a step that may hold: a money hold's refusal names its own story, the others none.
func (b *runStub) holder(name string) func(context.Context) (string, string, string) {
	return func(context.Context) (string, string, string) {
		why := b.call(name)
		switch {
		case why == "":
			return "", "", ""
		case name == "money":
			return runMoneyStory, why, runHolds[name]
		}
		return "", why, runHolds[name]
	}
}

// branch takes the lock as a branch does, and frees it as merged unless free is false.
func (b *runStub) branch(name string, free bool) (landed, why string) {
	b.locked = true
	landed, why = b.landed[name], b.call(name)
	if landed == "" && why == "" && free {
		b.locked = false
	}
	return landed, why
}

func (b *runStub) steps() RunSteps {
	return RunSteps{
		Merge: b.merge, MergeAdmin: b.admin, Asked: b.asked,
		Record: func(command, target, outcome string, fields ...string) {
			b.records = append(b.records, append([]string{command, target, outcome}, fields...))
		},
		ReleaseClaim: func() { b.calls = append(b.calls, "release-claim") },
		FreeLock:     func() { b.calls = append(b.calls, "free-lock"); b.locked = false },
		Parse: func(args []string) (string, string, string, string, string) {
			b.calls = append(b.calls, "parse")
			url, target := args[len(args)-1], args[len(args)-1]
			if target == "" {
				target = "-"
			}
			return b.route, url, runRepo, target, b.refuse["parse"]
		},
		Start: func(context.Context) (bool, string, string, string) {
			why := b.call("start")
			return why == "" || b.refuseClaimed, runHeadA, "main", why
		},
		MoneyHold: b.holder("money"),
		Item: func(context.Context) (string, string) {
			why := b.call("item")
			if b.route == "" {
				return runSlug, why
			}
			return runURL, why
		},
		ReleaseCheck: b.refuser("release-check"),
		CostsNote:    b.note("costs-note"),
		PullForward:  b.note("pull-forward"),
		HeadCheck:    b.refuser("head"),
		AskedPlugin:  b.refuser("asked-plugin"),
		StoryFiles:   b.holder("story-files"),
		EpicGuard:    b.refuser("epic-guard"),
		DroppedHold:  b.holder("dropped"),
		Grant:        b.holder("grant"),
		BoardCosts:   b.holder("board-costs"),
		Methods: func(context.Context) (string, int) {
			b.call("methods")
			return b.methodOut, b.methodCode
		},
		AdminCheck: func(_ context.Context, method string) (string, int) {
			b.methods = append(b.methods, "admin "+method)
			if why := b.call("admin"); why != "" {
				return why, 1
			}
			return "", 0
		},
		QueueRead: func(context.Context) (string, int) {
			if why := b.call("queue-read"); why != "" {
				return why, 3
			}
			return b.queue, 0
		},
		BoardReady:   b.note("board-ready"),
		MinorNote:    b.note("minor-note"),
		PortUnlisted: b.holder("port-unlisted"),
		Draft: func(context.Context) (string, bool) {
			b.call("draft")
			return b.draftOut, !b.draftFails
		},
		Queue: func(context.Context) (string, string, string, string, int) {
			landed, why := b.branch("queue", b.route != runRelease)
			hold := ""
			if why != "" {
				hold = runHolds["queue"]
			}
			return b.oid, landed, why, hold, b.pushStop
		},
		Direct: func(_ context.Context, method string) (string, string, string, string) {
			b.methods = append(b.methods, "direct "+method)
			landed, why := b.branch("direct", true)
			if why != "" {
				return "", "", why, runHolds["direct"]
			}
			return b.oid, landed, "", ""
		},
		Landed: func(_ context.Context, line string) (int, string) {
			b.calls = append(b.calls, "landed")
			b.tail = []any{line}
			return 0, ""
		},
		Wait: func(_ context.Context, route, oid string, queued bool) (int, string, int) {
			b.calls = append(b.calls, "wait")
			return b.waitRC, b.waitWhy, b.waitStop
		},
		StoryTail: func(_ context.Context, oid string, rc int, why string) (int, string) {
			b.calls = append(b.calls, "story-tail")
			b.tail = []any{oid, rc, why}
			if b.tailDie != "" {
				return 1, b.tailDie
			}
			return 0, ""
		},
		RouteTail: func(_ context.Context, route, oid string, rc int, why string) string {
			b.calls = append(b.calls, "route-tail")
			b.tail = []any{route, oid, rc, why}
			return b.tailDie
		},
	}
}

// run runs Run on the stub with the PR's URL as the one argument.
func (b *runStub) run() (int, string) {
	return Run(context.Background(), []string{runURL}, b.steps())
}

// runCase is one route under one merge setting, merge_admin and queue answer, and the steps bash runs
// there, in its order.
type runCase struct {
	name, route, merge, admin, queue string
	want                             string
}

// runCases are merge_pr's order on each route, under merge = agent and human, merge_admin on and off,
// queued and direct, each list read off bin/lib/merge.sh's merge_pr. start is the caller check, the
// claim, the PR read and the pin (RouteStart); item is the lookup, lead_pr or the own-repo checks
// (RouteItem); the red-base step is inside each branch, after the queue's lock and after the direct
// branch's rounds.
var runCases = []runCase{
	{"story agent queued", "", "agent", "off", "yes",
		"parse start money item costs-note pull-forward head story-files epic-guard dropped methods queue-read minor-note port-unlisted draft queue free-lock wait story-tail"},
	{"story agent direct", "", "agent", "off", "no",
		"parse start money item costs-note pull-forward head story-files epic-guard dropped methods queue-read minor-note port-unlisted draft direct free-lock wait story-tail"},
	{"story human queued", "", "human", "off", "yes",
		"parse start item costs-note pull-forward head story-files epic-guard dropped grant money methods queue-read minor-note port-unlisted draft queue free-lock wait story-tail"},
	{"story human direct", "", "human", "off", "no",
		"parse start item costs-note pull-forward head story-files epic-guard dropped grant money methods queue-read minor-note port-unlisted draft direct free-lock wait story-tail"},
	{"story agent admin", "", "agent", "on", "yes",
		"parse start money item costs-note pull-forward head story-files epic-guard dropped methods admin minor-note port-unlisted draft direct free-lock wait story-tail"},
	{"story human admin", "", "human", "on", "yes",
		"parse start item costs-note pull-forward head story-files epic-guard dropped grant money methods admin minor-note port-unlisted draft direct free-lock wait story-tail"},
	{"board agent queued", "--board", "agent", "off", "yes",
		"parse start money item costs-note head epic-guard dropped board-costs methods queue-read board-ready draft queue free-lock wait route-tail"},
	{"board agent direct", "--board", "agent", "off", "no",
		"parse start money item costs-note head epic-guard dropped board-costs methods queue-read board-ready draft direct free-lock wait route-tail"},
	{"board human direct", "--board", "human", "off", "no",
		"parse start item costs-note head epic-guard dropped grant money board-costs methods queue-read board-ready draft direct free-lock wait route-tail"},
	{"board human admin", "--board", "human", "on", "no",
		"parse start item costs-note head epic-guard dropped grant money board-costs methods admin board-ready draft direct free-lock wait route-tail"},
	{"release agent queued", "--release", "agent", "off", "yes",
		"parse start money item release-check costs-note head methods queue-read draft queue free-lock wait route-tail"},
	{"release agent direct", "--release", "agent", "off", "no",
		"parse start money item release-check costs-note head methods queue-read draft direct free-lock wait route-tail"},
	{"release human queued", "--release", "human", "off", "yes",
		"parse start item release-check costs-note head methods queue-read draft queue free-lock wait route-tail"},
	{"release human admin", "--release", "human", "on", "yes",
		"parse start item release-check costs-note head methods admin draft direct free-lock wait route-tail"},
	{"lead agent queued", "--lead", "agent", "off", "yes",
		"parse start money item costs-note head story-files epic-guard dropped board-costs methods queue-read draft queue free-lock wait route-tail"},
	{"lead agent direct", "--lead", "agent", "off", "no",
		"parse start money item costs-note head story-files epic-guard dropped board-costs methods queue-read draft direct free-lock wait route-tail"},
	{"lead human direct", "--lead", "human", "off", "no",
		"parse start item costs-note head story-files epic-guard dropped grant money board-costs methods queue-read draft direct free-lock wait route-tail"},
	{"lead agent admin", "--lead", "agent", "on", "yes",
		"parse start money item costs-note head story-files epic-guard dropped board-costs methods admin draft direct free-lock wait route-tail"},
}

func (c runCase) stub() *runStub { return newRunStub(c.route, c.merge, c.admin, c.queue) }

// If a step moves, runs on a route or setting bash skips it on, or is skipped where bash runs it, its
// row goes red: the epic guard after the grant, the dropped-lines hold on --release, the draft check
// after the merge call, port_unlisted off the story route. A run that ends with the lock held (a
// release's, which its queue branch keeps to the merge), records a line or dies goes red too.
func TestRunOrder(t *testing.T) {
	for _, c := range runCases {
		t.Run(c.name, func(t *testing.T) {
			b := c.stub()
			code, die := b.run()
			if got := strings.Join(b.calls, " "); got != c.want {
				t.Errorf("calls:\n got  %s\n want %s", got, c.want)
			}
			if code != 0 || die != "" || len(b.records) != 0 || b.locked {
				t.Errorf("got exit %d, die %q, records %q, lock held %v; want 0, none, none, freed", code, die, b.records, b.locked)
			}
		})
	}
}

// runCanRefuse are the steps that may refuse.
var runCanRefuse = []string{"parse", "start", "money", "item", "release-check", "head", "story-files",
	"epic-guard", "dropped", "grant", "board-costs", "methods", "admin", "queue-read", "port-unlisted", "draft",
	"queue", "direct"}

// runRefuseAt makes b's step refuse with why, by its own means for the ones that answer with a code,
// and gives the refusal Run records.
func runRefuseAt(b *runStub, step, why string) string {
	switch step {
	case "methods":
		b.methodOut, b.methodCode = why, 1
		return "gh cannot read " + runRepo + "'s merge methods: " + why
	case "draft":
		b.draftOut, b.draftFails = why, true
		return why
	case "admin":
		b.refuse[step] = why
		return "--admin may not merge " + runHeadA[:7] + " into main: " + why
	case "queue-read":
		b.refuse[step] = why
		return "could not read whether main has a merge queue: " + why
	}
	b.refuse[step] = why
	return why
}

// runTarget is what a refusal at step i of want records under: the story a money hold names, the slug
// once the story route's item check has run (its own refusal included), else the URL.
func runTarget(route string, want []string, i int) string {
	switch {
	case want[i] == "money":
		return runMoneyStory
	case route == "" && slices.Contains(want[:i+1], "item"):
		return runSlug
	}
	return runURL
}

// If any refusal lets a later step run, records no line or a second one, drops its hold field or adds
// one, exits other than 1, dies with another line, leaves the lock a branch kept or frees one before a
// branch ran, or keeps the claim (or releases one the run never made), its row goes red.
func TestRunRefusalAtEachStep(t *testing.T) {
	for _, c := range runCases {
		want := strings.Fields(c.want)
		for i, step := range want {
			if !slices.Contains(runCanRefuse, step) {
				continue
			}
			t.Run(c.name+" "+step, func(t *testing.T) {
				b := c.stub()
				why := runRefuseAt(b, step, "no: "+step)
				code, die := b.run()
				calls := slices.Clone(want[:i+1])
				if step == "queue" || step == "direct" {
					calls = append(calls, "free-lock")
				}
				if slices.Contains(want[:i], "start") {
					calls = append(calls, "release-claim")
				}
				if got := strings.Join(b.calls, " "); got != strings.Join(calls, " ") {
					t.Errorf("calls:\n got  %s\n want %s", got, strings.Join(calls, " "))
				}
				record := []string{"merge", runTarget(c.route, want, i), why}
				if hold := runHolds[step]; hold != "" {
					record = append(record, "hold="+hold)
				}
				if !reflect.DeepEqual(b.records, [][]string{record}) {
					t.Errorf("records: got %q, want %q", b.records, [][]string{record})
				}
				if code != 1 || die != "merge: "+why || b.locked {
					t.Errorf("got exit %d, die %q, lock held %v; want 1, %q, freed", code, die, b.locked, "merge: "+why)
				}
			})
		}
	}
}

// If an --asked-file run skips the plugin step or runs it anywhere but between the head check and the
// story's files, skips the costs check or runs it anywhere but right before the method read, a run with none
// runs either, or Asked is called before the parse that answers it, its row goes red. So does a refusal at
// the plugin step that lets a later step run, carries a hold field or keeps the claim.
func TestRunAskedPlugin(t *testing.T) {
	const why = "no: asked-plugin"
	for _, c := range runCases {
		if c.route != "" {
			continue // RouteParse takes --asked-file on the story route alone
		}
		with := strings.Replace(c.want, " head ", " head asked-plugin ", 1)
		with = strings.Replace(with, " methods ", " board-costs methods ", 1)
		b := c.stub()
		parsed := func() bool { return slices.Contains(b.calls, "parse") }
		for _, a := range []struct {
			name  string
			asked func() bool
			want  string
		}{
			{"asked", parsed, with},
			{"not asked", func() bool { return false }, c.want},
			{"nil Asked", nil, c.want},
		} {
			t.Run(c.name+" "+a.name, func(t *testing.T) {
				b = c.stub()
				b.asked = a.asked
				b.run()
				if got := strings.Join(b.calls, " "); got != a.want {
					t.Errorf("calls:\n got  %s\n want %s", got, a.want)
				}
			})
		}
		t.Run(c.name+" refused", func(t *testing.T) {
			b = c.stub()
			b.asked, b.refuse["asked-plugin"] = parsed, why
			code, die := b.run()
			before, _, _ := strings.Cut(with, " story-files")
			if got, want := strings.Join(b.calls, " "), before+" release-claim"; got != want {
				t.Errorf("calls:\n got  %s\n want %s", got, want)
			}
			if want := [][]string{{"merge", runSlug, why}}; !reflect.DeepEqual(b.records, want) || code != 1 || die != "merge: "+why {
				t.Errorf("got records %q, exit %d, die %q; want %q, 1", b.records, code, die, want)
			}
		})
	}
}

// If an --asked-file run lets a PR whose diff changes a costs: line go on to the merge, or records the
// refusal with no hold=money, its row goes red. If its steps drop port_unlisted, the first check does.
func TestRunAskedCosts(t *testing.T) {
	for _, merge := range []string{"agent", "human"} {
		b := newRunStub("", merge, "off", "no")
		b.asked, b.refuse["board-costs"] = func() bool { return true }, "held: it changes a costs: line"
		code, die := b.run()
		if slices.Contains(b.calls, "methods") || slices.Contains(b.calls, "direct") {
			t.Errorf("merge = %s: calls %q go on past the costs check", merge, b.calls)
		}
		if want := [][]string{{"merge", runSlug, "held: it changes a costs: line", "hold=money"}}; !reflect.DeepEqual(b.records, want) || code != 1 || die == "" {
			t.Errorf("merge = %s: got records %q, exit %d, die %q; want %q, 1", merge, b.records, code, die, want)
		}
		b = newRunStub("", merge, "off", "no")
		b.asked = func() bool { return true }
		b.run()
		if !slices.Contains(b.calls, "board-costs") || !slices.Contains(b.calls, "port-unlisted") {
			t.Errorf("merge = %s: calls %q lack the costs check or port_unlisted", merge, b.calls)
		}
	}
}

// If a refusal after the claim (the PR read's or the pin's, inside Start) keeps it, a second merge of
// the PR is refused until the claim's pid is gone: red. So is a parse that names no URL recording under
// anything but -.
func TestRunClaimAndTarget(t *testing.T) {
	b := newRunStub("", "agent", "off", "no")
	b.refuse["start"], b.refuseClaimed = "https://github.com/o/r/pull/7 is CLOSED, not open", true
	b.run()
	if want := "parse start release-claim"; strings.Join(b.calls, " ") != want {
		t.Errorf("a refusal after the claim: calls %q, want %q", b.calls, want)
	}
	b = newRunStub("", "agent", "off", "no")
	b.refuse["parse"] = "usage: swarm.sh merge ..."
	code, die := Run(context.Background(), []string{""}, b.steps())
	if want := [][]string{{"merge", "-", "usage: swarm.sh merge ..."}}; !reflect.DeepEqual(b.records, want) || code != 1 || die != "merge: usage: swarm.sh merge ..." {
		t.Errorf("no URL: got records %q, exit %d, die %q; want %q, 1", b.records, code, die, want)
	}
}

// If a merged-elsewhere line from either branch lets a later step run, records a line, releases the
// claim itself (Landed does) or leaves the lock the branch kept, or Run does not give Landed's exit and
// line, its row goes red.
func TestRunLanded(t *testing.T) {
	line := "already merged: " + runURL + " merged while this run waited"
	for _, c := range []struct{ name, route, queue, step string }{
		{"queue", "", "yes", "queue"},
		{"queue on --release", "--release", "yes", "queue"},
		{"direct", "", "no", "direct"},
		{"direct on --board", "--board", "no", "direct"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newRunStub(c.route, "agent", "off", c.queue)
			b.landed[c.step] = line
			code, die := b.run()
			calls := b.calls[slices.Index(b.calls, "draft")+1:]
			if got, want := strings.Join(calls, " "), c.step+" free-lock landed"; got != want {
				t.Errorf("calls after the draft check: got %s, want %s", got, want)
			}
			if len(b.records) != 0 || b.locked || code != 0 || die != "" || !reflect.DeepEqual(b.tail, []any{line}) {
				t.Errorf("got records %q, lock held %v, exit %d, die %q, landed given %q", b.records, b.locked, code, die, b.tail)
			}
		})
	}
}

// If the method read's answer does not reach the admin check and the direct branch, or one of its three
// refusals changes, its row goes red; so does a refusal that lets the queue read run.
func TestRunMethods(t *testing.T) {
	for _, m := range []string{"squash", "merge", "rebase"} {
		b := newRunStub("", "agent", "on", "no")
		b.methodOut = m
		b.run()
		if want := []string{"admin " + m, "direct " + m}; !reflect.DeepEqual(b.methods, want) {
			t.Errorf("method %s: steps got %q, want %q", m, b.methods, want)
		}
	}
	pre := "gh cannot read " + runRepo + "'s merge methods: "
	for _, c := range []struct {
		name, out string
		code      int
		want      string
	}{
		{"every try on the network", "the read failed on the network after 3 tries: dial tcp: i/o timeout", methodsNetFailed,
			pre + "the read failed on the network after 3 tries: dial tcp: i/o timeout; run swarm.sh merge again"},
		{"another failure", "error HTTP 404: Not Found", 3, pre + "HTTP 404: Not Found"},
		{"another failure with no error word", "gh exited 1", 1, pre + "gh exited 1"},
		{"no method", "", 0, runRepo + " allows no merge method"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newRunStub("", "agent", "off", "no")
			b.methodOut, b.methodCode = c.out, c.code
			code, die := b.run()
			if want := [][]string{{"merge", runSlug, c.want}}; !reflect.DeepEqual(b.records, want) || code != 1 || die != "merge: "+c.want {
				t.Errorf("got records %q, exit %d, die %q; want %q", b.records, code, die, c.want)
			}
			if slices.Contains(b.calls, "queue-read") {
				t.Errorf("calls %q go on past the method read", b.calls)
			}
		})
	}
}

// If a failed draft check refuses with anything but its line, or, when it said nothing, anything but
// the line that says so, its row goes red; so does one that refuses after a check that passed.
func TestRunDraft(t *testing.T) {
	for _, c := range []struct{ name, out, want string }{
		{"its line", "held: " + runURL + " was a draft: marked it ready", "held: " + runURL + " was a draft: marked it ready"},
		{"no line", "", "_pr-ready failed on " + runURL + ", so whether it is a draft is unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newRunStub("--board", "agent", "off", "yes")
			b.draftOut, b.draftFails = c.out, true
			code, die := b.run()
			if want := [][]string{{"merge", runURL, c.want}}; !reflect.DeepEqual(b.records, want) || code != 1 || die != "merge: "+c.want {
				t.Errorf("got records %q, exit %d, die %q; want %q", b.records, code, die, c.want)
			}
		})
	}
	b := newRunStub("", "agent", "off", "no")
	b.draftOut = "marked ready"
	if code, die := b.run(); code != 0 || die != "" || len(b.records) != 0 {
		t.Errorf("a draft check that passed: got exit %d, die %q, records %q", code, die, b.records)
	}
}

// If the wait runs with no merge commit, a tail runs after a wait that stopped merge, a tail is not
// given the wait's verdict (ciOK and nothing when there was no wait), or Run does not end on the tail's
// exit and die line, its row goes red.
func TestRunWaitAndTail(t *testing.T) {
	b := newRunStub("", "agent", "off", "yes")
	b.oid = ""
	b.run()
	if got := b.calls[len(b.calls)-3:]; !reflect.DeepEqual(got, []string{"queue", "free-lock", "story-tail"}) || !reflect.DeepEqual(b.tail, []any{"", ciOK, ""}) {
		t.Errorf("no merge commit: got calls ending %q, tail given %v", got, b.tail)
	}
	b = newRunStub("", "agent", "off", "no")
	b.waitRC, b.waitWhy, b.tailDie = ciRed, "red test (failure)", "merge: CI on main at 0123456 is not green: red test"
	code, die := b.run()
	if !reflect.DeepEqual(b.tail, []any{runOID, ciRed, "red test (failure)"}) || code != 1 || die != b.tailDie {
		t.Errorf("story tail: given %v, got exit %d, die %q", b.tail, code, die)
	}
	b = newRunStub("--release", "agent", "off", "yes")
	b.tailDie = "merge: CI on main at 0123456 is not green: red test"
	code, die = b.run()
	if !reflect.DeepEqual(b.tail, []any{"--release", runOID, ciOK, "ok"}) || code != 1 || die != b.tailDie {
		t.Errorf("route tail: given %v, got exit %d, die %q", b.tail, code, die)
	}
	b = newRunStub("--board", "agent", "off", "no")
	b.waitStop = 3
	code, die = b.run()
	if got := b.calls[len(b.calls)-1]; got != "wait" || code != 3 || die != "" {
		t.Errorf("a wait that stopped merge: last call %q, exit %d, die %q; want wait, 3, none", got, code, die)
	}
}

// If a queue branch that stopped merge (ci_gate pushed failed under set -e) lets the wait or a tail
// run, records a line, releases the claim (bash's set -e exit does not), keeps the lock a release's
// branch held, or ends on another exit, its row goes red.
func TestRunQueueStop(t *testing.T) {
	for _, route := range []string{"", "--release"} {
		b := newRunStub(route, "agent", "off", "yes")
		b.pushStop = 2
		code, die := b.run()
		if got := b.calls[slices.Index(b.calls, "draft")+1:]; strings.Join(got, " ") != "queue free-lock" || code != 2 || die != "" || len(b.records) != 0 || b.locked {
			t.Errorf("route %q: calls after the draft check %q, exit %d, die %q, records %q, lock held %v; want queue free-lock, 2, none",
				route, got, code, die, b.records, b.locked)
		}
	}
}
