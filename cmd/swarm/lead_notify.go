package main

// lead_notify.go is wait --lead's desktop notification: leadwait.Deps' Notify, run once a poll. It hands
// internal/notify what waits on the user, and notify.Send picks what is new, posts once and records it.
// The check outside any session (outside_check.go) sends through the same step, notifyStep, with items of its own.
//
//   - Questions and expired logins come from the record this poll has just written (.swarm/lead/stuck), over the
//     poll's own herdr list, each from the moment it was found.
//   - A login that stopped a build comes from .swarm/logins, from the time of its first refusal. A poll runs its check
//     again, as swarm.sh waits does, but at most once a minute (leadNotifyLoginRows).
//   - The rest are the rows swarm.sh waits prints (waitsBoard), with no age. So a poll with nothing new runs no
//     git log of the board, no second herdr list and, but for that check, no claude and no gh.
//   - A PR the user has to merge is checked as swarm.sh waits checks it (waitsReadyAnswers), only when it is about
//     to be sent. One whose merge Claude Code refused is sent unchecked, as a question is.
//
// Each source says whether it was read, and one that was not drops no record: its items may still wait.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/logins"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/notify"
	"github.com/redscaresu/swarm-dev/internal/questionwaits"
	"github.com/redscaresu/swarm-dev/internal/quiethours"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// The settings the step reads.
const (
	leadNotifyMinutesKey = "notify_minutes"
	leadNotifyQuietKey   = "quiet_hours"
)

// leadNotifySender is the poll's name in its warnings.
const leadNotifySender = "wait --lead"

// A project's file of when a poll last checked the logins in .swarm/logins, and how long the next check waits.
const (
	leadNotifyLoginsFile  = "/.swarm/logins.checked"
	leadNotifyLoginsEvery = time.Minute
)

// leadNotifyBoardKinds is every kind waitsBoard's items have.
var leadNotifyBoardKinds = []next.WaitKind{
	next.WaitReady, next.WaitBlocked, next.WaitLaterStory, next.WaitKept, next.WaitMerge, next.WaitMergeUnread,
	next.WaitRefused, next.WaitLaterEpic, next.WaitStagedEpic, next.WaitDraftEpic, next.WaitStagePR, next.WaitDraftHLD,
	next.WaitPlanPR, next.WaitFinishPR, next.WaitUnplannedHLD,
}

// leadNotifyChecked is the kinds of a PR the user has to merge. A kept PR is not one: nothing has reviewed it. Nor is
// a refused merge, whose answer is the user's whatever its checks say now.
var leadNotifyChecked = []next.WaitKind{next.WaitMerge, next.WaitStagePR, next.WaitPlanPR, next.WaitFinishPR, notify.BoardPR}

// notify is a poll's step: everything that waits on the user.
func (w *leadWaitWire) notify(ctx context.Context, bound time.Duration) error {
	_, err := w.notifyStep(ctx, bound, func(s *statusWire) (leadNotifyList, bool) {
		items, kinds := w.notifyItems(s)
		return leadNotifyList{items: items, kinds: kinds}, true
	})
	return err
}

// leadNotifyList is what a sender has to send: its items, and the kinds whose every read worked.
type leadNotifyList struct {
	items []notify.Item
	kinds []next.WaitKind
}

// notifyStep sends what list gives, and says what it posted. With false from list it sends nothing. Every read ends
// at bound or with ctx, and the post with ctx or the desktop's own bound. It calls list and reads nothing where no
// notification can show and in quiet hours. Once ctx has ended it posts and records nothing.
func (w *leadWaitWire) notifyStep(ctx context.Context, bound time.Duration, list func(s *statusWire) (leadNotifyList, bool)) (notify.Posted, error) {
	f := w.c.frame
	quiet, _ := quiethours.Parse(f.setting(leadNotifyQuietKey)) // the config refused one that does not parse
	minutes, _ := strconv.Atoi(f.setting(leadNotifyMinutesKey)) // and one that is no number
	d := desktop.Desktop{Ctx: ctx}
	hidden, now := d.Hidden(), clock.Real()
	if inside, _ := quiet.At(now); hidden != "" || inside {
		return nil, nil
	}
	reads, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	s, err := w.notifyWire(reads, bound)
	if err != nil {
		return nil, fmt.Errorf("the notification's reads could not start: %w", err)
	}
	defer s.end()
	l, send := list(s)
	if !send {
		return nil, nil
	}
	posted, err := notify.Send(notify.Deps{
		File:     w.notifyFile(),
		Hidden:   hidden,
		Interval: time.Duration(minutes) * time.Minute,
		Quiet: func(now time.Time) (bool, time.Time) {
			inside, ended := quiet.At(now)
			return inside || ctx.Err() != nil, ended // a run that a signal ended leaves the items to the next one
		},
		Check: func(picked []notify.Item) []notify.Item { return leadNotifyCheck(s, l.items, picked) },
		Post:  d.Notify,
	}, l.items, notify.Read{Kinds: l.kinds, At: now})
	if errors.Is(err, dirlock.ErrHeld) { // another sender is at it, and the next poll looks again
		err = nil
	}
	if errors.Is(reads.Err(), context.DeadlineExceeded) {
		err = errors.Join(err, fmt.Errorf("the notification's reads were cut at %v, so it may lack an item or say that a PR was not checked", bound))
	}
	return posted, err
}

// notifyFile is the project's record of what was sent.
func (w *leadWaitWire) notifyFile() notify.File {
	return notify.File{Store: w.c.store, Now: clock.Real, Sleep: clock.Sleep, Project: w.c.frame.project}
}

// notifyWire is the wire of swarm.sh waits over the run's call, its deadline bound from now, each process under ctx.
// Once ctx has ended it says nothing. end closes it.
func (w *leadWaitWire) notifyWire(ctx context.Context, bound time.Duration) (*statusWire, error) {
	c := *w.c
	c.ctx, c.kept, c.stderr = ctx, nil, statusMuted{ctx: ctx, w: w.c.stderr}
	s := &statusWire{c: &c}
	if _, err := s.start(); err != nil {
		return nil, err
	}
	s.w.window = reportwindow.Start(reportwindow.Env{Seconds: strconv.Itoa(int(bound / time.Second)),
		TmpDir: os.Getenv(nextEnvTmp), PID: os.Getpid()}, clock.Real())
	s.w.graph.Repo = refsRepo(ctx)
	s.w.board.Graph = s.w.graph
	s.polled, s.w.c.reposAsWritten = true, true // the board's reads alone: a PR's check still asks
	return s, nil
}

// notifyItems is everything that waits on the user, and the kinds whose every read worked.
func (w *leadWaitWire) notifyItems(s *statusWire) (items []notify.Item, read []next.WaitKind) {
	items, stopsRead := w.notifyStops(leadNotifySender)
	if stopsRead {
		read = append(read, notify.Question)
	}
	rows, err := leadNotifyLoginRows(s)
	kept, keptRead := w.notifyLogins(leadNotifySender, rows, err)
	items = append(items, kept...)
	if stopsRead && keptRead { // one kind from two sources
		read = append(read, notify.Login)
	}
	board, kinds := leadNotifyBoard(s)
	return append(items, board...), append(read, kinds...)
}

// leadNotifyBoard is what the board and the open board PRs give of it. It asks GitHub nothing.
func leadNotifyBoard(s *statusWire) (items []notify.Item, read []next.WaitKind) {
	b := s.waitsBoard()
	s.w.flush()
	if b.itemsRead {
		read = append(read, leadNotifyBoardKinds...)
	}
	if b.prsRead {
		read = append(read, notify.BoardPR)
	}
	for _, r := range b.items {
		items = append(items, leadNotifyItems(s, r, b)...)
	}
	for _, r := range b.prs {
		if r.PR { // the other row says the branches could not be listed
			link := waitsReadyKey(r)
			items = append(items, notify.Item{Kind: notify.BoardPR, Slug: path.Base(link), Link: link})
		}
	}
	return items, read
}

// notifyStops is the questions and the expired logins it could read, and whether that is all of them. who starts
// the warning of a read that failed.
func (w *leadWaitWire) notifyStops(who string) ([]notify.Item, bool) {
	if !w.listed {
		return nil, false
	}
	f := w.c.frame
	stops, err := questionwaits.Stops(questionwaits.Input{
		Store: w.c.store, Agents: w.list, Own: strings.Join(w.own(), "\n"), Roles: leadWaitRoles,
		AgentsLog: f.agentsLog, Projects: f.claudeProjects, Stuck: f.project + promptLinesStuck,
	})
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, nextWarnHead+who+": "+err.Error())
	}
	var items []notify.Item
	for _, s := range stops {
		kind := notify.Question
		if s.Kind == questionwaits.KindLogin {
			kind = notify.Login
		}
		items = append(items, notify.Item{Kind: kind, Slug: s.Agent, Link: s.Pane, Since: s.Since})
	}
	return items, err == nil
}

// leadNotifyLoginRows is .swarm/logins' rows, their logins checked again when no poll has for a minute. The time is
// kept in a file, so runs of wait --lead one after another share it, and is written before the check. With no row
// it checks and writes nothing, and where the time cannot be kept it checks nothing.
func leadNotifyLoginRows(s *statusWire) ([]logins.Row, error) {
	rows, err := loginFileRead(s.c)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	file, now := s.c.frame.project+leadNotifyLoginsFile, clock.Real()
	last, _ := s.c.store.ReadFile(file) // one that is missing or cannot be read holds no time
	at, err := time.Parse(time.RFC3339Nano, string(last))
	if ago := now.Sub(at); err == nil && ago >= 0 && ago < leadNotifyLoginsEvery {
		return rows, nil
	}
	if err := s.c.store.WriteAtomic(file, []byte(now.UTC().Format(time.RFC3339Nano))); err != nil {
		s.w.warn(fmt.Errorf("the logins that stopped a build were not checked again: %w", err))
		return rows, nil
	}
	return s.loginFileAgain()
}

// notifyLogins is rows, the logins that stopped a build from starting, as items, and whether they were read: err is
// why not. who starts that warning.
func (w *leadWaitWire) notifyLogins(who string, rows []logins.Row, err error) ([]notify.Item, bool) {
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, nextWarnHead+who+": "+statusWaitsLine(err))
	}
	var items []notify.Item
	for _, r := range rows {
		items = append(items, notify.Item{Kind: notify.Login, Slug: string(r.Login), Link: "exit: " + r.Login.Exit(), Since: r.Since})
	}
	return items, err == nil
}

// leadNotifyItems is a board row's items: one for each PR it names, else one. A PR the row names by its branch has
// the branch for its link, which stays the same whether or not origin could be read.
func leadNotifyItems(s *statusWire, r waitsRow, b waitsBoardRows) []notify.Item {
	it := notify.Item{Kind: r.Item.Kind, Slug: r.Item.Slug, Decision: r.Item.Decision, HoldsUp: r.Item.HoldsUp}
	if len(r.URLs) == 0 {
		it.Link = r.Link
		if r.Branch != "" {
			it.Link = r.Branch
		}
		return []notify.Item{it}
	}
	var out []notify.Item
	for _, u := range r.URLs {
		it.Link = u
		if it.Kind == next.WaitMerge {
			it.Head = leadNotifyHead(s, r.File, u, b)
		}
		out = append(out, it)
	}
	return out
}

// leadNotifyHead is the head of the PR at url that the board's records name: its hold's in the item at file, while
// holds has it, else the one its story's review passed, when the story has no other PR to merge. A review's file
// names no PR, so with two it could be either's. "" when none does.
func leadNotifyHead(s *statusWire, file, url string, b waitsBoardRows) string {
	if strings.Contains("\n"+b.holds, "\n"+url+" ") {
		held, _ := s.w.getFM(file, "protected") // the holds' own read said a failure
		for _, e := range strings.Split(held, " | ") {
			if f := strings.Fields(e); len(f) > 1 && f[0] == url {
				return f[1]
			}
		}
	}
	n := 0
	for _, r := range b.items {
		if r.Item.Kind == next.WaitMerge && r.File == file {
			n += len(r.URLs)
		}
	}
	if n != 1 || path.Base(path.Dir(file)) != nextStories {
		return ""
	}
	head, _ := review.ReadyPassed(reviewPassRead(s.c, reviewPassFile(s.c, strings.TrimSuffix(path.Base(file), nextItemExt), reviewPassItemExt)))
	return head
}

// leadNotifyCheck is picked less each PR that does not wait on the user yet: one that is not ready, merged or
// closed, a release an HLD's grant makes the swarm's to merge, and one known by its branch that items names by its
// URL too. A PR whose check could not run stays, as unchecked.
func leadNotifyCheck(s *statusWire, items, picked []notify.Item) []notify.Item {
	picked = slices.DeleteFunc(picked, func(it notify.Item) bool {
		return it.Kind == notify.BoardPR && s.boardPRRelease(it.Link) && s.boardPRGranted(next.WaitBoardPRRef{Branch: it.Link})
	})
	var rows []waitsRow
	for _, it := range picked {
		if slices.Contains(leadNotifyChecked, it.Kind) {
			rows = append(rows, leadNotifyRow(it))
		}
	}
	answers := waitsReadyAnswers(s, rows)
	var out []notify.Item
	for _, it := range picked {
		if slices.Contains(leadNotifyChecked, it.Kind) {
			a := answers[it.Link]
			twin := a.url != it.Link && slices.ContainsFunc(items, func(o notify.Item) bool { return o.Link == a.url })
			if twin || a.sha == "" && !a.unread {
				continue
			}
			it.Unchecked = a.unread
		}
		out = append(out, it)
	}
	return out
}

// leadNotifyRow is the row waitsReadyAnswers reads it's PR from, whose waitsReadyKey is it's link.
func leadNotifyRow(it notify.Item) waitsRow {
	if strings.HasPrefix(it.Link, waitsURL) {
		return waitsRow{PR: true, URLs: []string{it.Link}}
	}
	return waitsRow{PR: true, Branch: it.Link}
}
