package notify

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// notifyAt is the stopped clock's start, and notifyInterval the least time between two groups.
var notifyAt = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

const notifyInterval = 30 * time.Minute

// notifyAll is every kind, as a caller that could read all of them gives it.
var notifyAll = func() []next.WaitKind {
	var ks []next.WaitKind
	for k := range classes {
		ks = append(ks, k)
	}
	return ks
}()

// notifyStore is the real store, whose lock folders get the stopped clock's time, with a hook before a
// read and before a write of the record. A hook's error is the call's.
type notifyStore struct {
	store.Files
	rig             *notifyRig
	onRead, onWrite func() error
	keepLock        bool // a release does nothing, as when its holder was killed
}

func (s *notifyStore) MakeDir(path string) error {
	if err := s.Files.MakeDir(path); err != nil {
		return err
	}
	return os.Chtimes(path, s.rig.now, s.rig.now)
}

func (s *notifyStore) RemoveDir(path string) error {
	if s.keepLock {
		return nil
	}
	return s.Files.RemoveDir(path)
}

func (s *notifyStore) ReadFile(path string) ([]byte, error) {
	b, err := s.Files.ReadFile(path)
	if s.onRead != nil {
		if herr := s.onRead(); herr != nil {
			return nil, herr
		}
	}
	return b, err
}

func (s *notifyStore) WriteAtomic(path string, data []byte) error {
	if s.onWrite != nil {
		if err := s.onWrite(); err != nil {
			return err
		}
	}
	return s.Files.WriteAtomic(path, data)
}

// notifyRig is one project with a stopped clock. posts is each text posted, by any sender.
type notifyRig struct {
	t     *testing.T
	dir   string
	now   time.Time
	posts []string
}

func newNotifyRig(t *testing.T) *notifyRig {
	r := &notifyRig{t: t, dir: filepath.Join(t.TempDir(), "shop"), now: notifyAt}
	if err := os.MkdirAll(r.dir+"/.swarm", 0o755); err != nil {
		t.Fatal(err)
	}
	return r
}

// sender is one sender's deps, over a store of its own.
func (r *notifyRig) sender() (Deps, *notifyStore) {
	st := &notifyStore{rig: r}
	return Deps{
		File: File{Store: st, Now: func() time.Time { return r.now }, Project: r.dir,
			Sleep: func(d time.Duration) { r.now = r.now.Add(d) }},
		Interval: notifyInterval,
		Post: func(_, text string) error {
			r.posts = append(r.posts, text)
			return nil
		},
	}, st
}

// at moves the clock to d after its start.
func (r *notifyRig) at(d time.Duration) { r.now = notifyAt.Add(d) }

// read is a good read of every kind, made now.
func (r *notifyRig) read() Read { return Read{Kinds: notifyAll, At: r.now} }

// send runs Send with a good read of items, and wants it to end with no error and want posts in all.
func (r *notifyRig) send(d Deps, want int, items ...Item) {
	r.t.Helper()
	if _, err := Send(d, items, r.read()); err != nil {
		r.t.Fatalf("Send at %s: %v", r.now.Sub(notifyAt), err)
	}
	r.wantPosts(want)
}

func (r *notifyRig) wantPosts(want int) {
	r.t.Helper()
	if len(r.posts) != want {
		r.t.Fatalf("at %s: %d posts in all, want %d: %q", r.now.Sub(notifyAt), len(r.posts), want, r.posts)
	}
}

// wantLast wants the last post to hold each of words.
func (r *notifyRig) wantLast(words ...string) {
	r.t.Helper()
	if len(r.posts) == 0 {
		r.t.Fatalf("no post, want one that holds %q", words)
	}
	for _, w := range words {
		if last := r.posts[len(r.posts)-1]; !strings.Contains(last, w) {
			r.t.Errorf("the last post is %q, want it to hold %q", last, w)
		}
	}
}

// record is the file's text, "" with no file.
func (r *notifyRig) record() string {
	b, err := os.ReadFile(r.dir + recordPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(b)
}

func notifyPR(n int) Item {
	return Item{Kind: next.WaitMerge, Slug: fmt.Sprintf("story-%d", n), Link: fmt.Sprintf("https://github.com/o/r/pull/%d", n), Head: "aaaa"}
}

// notifyLater is an item of a grouped kind.
func notifyLater(n int) Item {
	return Item{Kind: next.WaitLaterStory, Slug: fmt.Sprintf("later-%d", n), Link: fmt.Sprintf("stories/later-%d.md", n)}
}

// notifyQuiet is quiet hours from start to end after notifyAt, once.
func notifyQuiet(start, end time.Duration) func(time.Time) (bool, time.Time) {
	from, to := notifyAt.Add(start), notifyAt.Add(end)
	return func(now time.Time) (bool, time.Time) {
		if now.Before(to) {
			return !now.Before(from), time.Time{}
		}
		return false, to
	}
}

// If a kind moved to another class, a wait that stops a build would come late, one that can wait would
// interrupt, or one the user can do nothing about would notify: this goes red. It reads next's own file,
// so a kind added there with no class chosen here goes red too.
func TestNotifyClasses(t *testing.T) {
	cases := []struct {
		kind        next.WaitKind
		decision    bool
		bare, holds class // with nothing held up, and with something
	}{
		{Question, false, urgent, urgent},
		{Login, false, urgent, urgent},
		{BoardPR, false, urgent, urgent},
		{next.WaitMerge, false, urgent, urgent},
		{next.WaitRefused, false, urgent, urgent},
		{next.WaitStagePR, false, urgent, urgent},
		{next.WaitPlanPR, false, urgent, urgent},
		{next.WaitFinishPR, false, urgent, urgent},
		{next.WaitReady, true, grouped, urgent},
		{next.WaitLaterStory, false, grouped, grouped},
		{next.WaitKept, false, grouped, grouped},
		{next.WaitLaterEpic, true, grouped, urgent},
		{next.WaitDraftEpic, true, grouped, urgent},
		{next.WaitDraftEpic, false, never, never}, // the lead's to set active
		{next.WaitDraftHLD, true, grouped, urgent},
		{next.WaitUnplannedHLD, true, grouped, urgent},
		{next.WaitBlocked, false, never, never},
		{next.WaitStagedEpic, false, never, never},
		{next.WaitMergeUnread, false, never, never},
	}
	tested := map[string]bool{}
	for _, c := range cases {
		tested[string(c.kind)] = true
		it := Item{Kind: c.kind, Decision: c.decision}
		if got := it.class(); got != c.bare {
			t.Errorf("%s (decision %v) with nothing held up: class %d, want %d", c.kind, c.decision, got, c.bare)
		}
		it.HoldsUp = []string{"other"}
		if got := it.class(); got != c.holds {
			t.Errorf("%s (decision %v) with something held up: class %d, want %d", c.kind, c.decision, got, c.holds)
		}
	}
	src, err := os.ReadFile("../next/waititem.go")
	if err != nil {
		t.Fatal(err)
	}
	kinds := regexp.MustCompile(`WaitKind += "([^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(kinds) == 0 {
		t.Fatal("no kind found in next/waititem.go")
	}
	for _, m := range kinds {
		if _, ok := classes[next.WaitKind(m[1])]; !ok || !tested[m[1]] {
			t.Errorf("next's kind %q has no class in classes, or no case here", m[1])
		}
	}
}

// If each item got a post of its own, or what was sent had no record, the user would get a burst, or
// the same news each minute: this goes red.
func TestNotifyManyItemsGiveOnePost(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	items := []Item{
		{Kind: Question, Slug: "build-a", Link: "w1:p2", Since: notifyAt},
		notifyPR(1), notifyPR(2), notifyPR(3), notifyPR(4),
		notifyLater(1), notifyLater(2), notifyLater(3),
	}
	r.send(d, 1, items...)
	r.wantLast("shop: 8 new: 1 question, 4 merge, 3 later story.", "build-a in pane w1:p2", "swarm.sh waits")
	r.at(time.Minute)
	r.send(d, 1, items...)
}

// If the text lost the one item's link, or a PR nobody checked read as checked, the user would act on
// less than is known; if a control character got through, it would reach the screen: this goes red.
func TestNotifyText(t *testing.T) {
	pr, odd := notifyPR(1), notifyPR(2)
	pr.Unchecked = true
	odd.Slug = "a\x1b[31m\tb\n"
	for _, c := range []struct {
		items []Item
		want  string
	}{
		{[]Item{pr}, "shop: merge story-1 https://github.com/o/r/pull/1 (not checked)"},
		{[]Item{odd}, "shop: merge a[31mb https://github.com/o/r/pull/2"},
		{[]Item{pr, odd}, "shop: 2 new: 2 merge. PRs not checked: 1. See swarm.sh waits"},
	} {
		if got := text("shop", c.items); got != c.want {
			t.Errorf("text = %q, want %q", got, c.want)
		}
	}
}

// If an urgent item waited for the interval, or restarted it, or a grouped one did not wait for it, the
// user would hear late or too often: this goes red.
func TestNotifyInterval(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	r.send(d, 1, notifyLater(1))
	r.at(time.Minute)
	r.send(d, 2, notifyLater(1), notifyLater(2), notifyPR(1))
	r.wantLast("merge story-1")
	r.at(29 * time.Minute)
	r.send(d, 2, notifyLater(1), notifyLater(2), notifyPR(1))
	r.at(30 * time.Minute)
	r.send(d, 3, notifyLater(1), notifyLater(2), notifyPR(1))
	r.wantLast("later story later-2")
}

// If quiet hours recorded what they held, those items would never notify; if the interval still held
// after them, the first post would leave some out: this goes red.
func TestNotifyQuietHours(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	d.Quiet = notifyQuiet(5*time.Minute, 15*time.Minute)
	r.send(d, 1, notifyLater(1))
	before := r.record()
	for _, m := range []time.Duration{5, 10} {
		r.at(m * time.Minute)
		r.send(d, 1, notifyLater(1), notifyLater(2), notifyPR(1))
	}
	if got := r.record(); got != before {
		t.Errorf("quiet hours changed the record from %q to %q", before, got)
	}
	r.at(15 * time.Minute)
	r.send(d, 2, notifyLater(1), notifyLater(2), notifyPR(1))
	r.wantLast("2 new: 1 later story, 1 merge")
}

// If a machine that can show nothing recorded its items, they would count as seen: this goes red.
func TestNotifyHiddenWritesNothing(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	d.Hidden = "over SSH"
	r.send(d, 0, notifyPR(1))
	if got := r.record(); got != "" {
		t.Errorf("the record holds %q, want no file", got)
	}
}

// If an item that left kept its row, its next wait would be silent; if a failed read dropped rows, the
// same wait would notify twice: this goes red.
func TestNotifyGoneAndBack(t *testing.T) {
	merge := []next.WaitKind{next.WaitMerge}
	for _, c := range []struct {
		name  string
		items []Item
		kinds []next.WaitKind
		posts int // once the item is back
	}{
		{"gone from a good read", nil, merge, 2},
		{"its kind could not be read", nil, []next.WaitKind{next.WaitReady}, 1},
		{"its own merge rows could not be read", []Item{{Kind: next.WaitMergeUnread, Slug: "story-1"}}, merge, 1},
		{"another item's merge rows could not be read", []Item{{Kind: next.WaitMergeUnread, Slug: "story-2"}}, merge, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newNotifyRig(t)
			d, _ := r.sender()
			r.send(d, 1, notifyPR(1))
			r.at(time.Minute)
			if _, err := Send(d, c.items, Read{Kinds: c.kinds, At: r.now}); err != nil {
				t.Fatal(err)
			}
			r.at(2 * time.Minute)
			r.send(d, c.posts, notifyPR(1))
		})
	}
}

// If a sender decided before the lock alone, two at once would post the same item twice, two groups
// inside one interval, or again right after a failed post: this goes red. The second sender runs whole
// inside the first one's Check, so the first has decided by then and has not taken the lock.
func TestNotifyTwoSends(t *testing.T) {
	failed := errors.New("no desktop")
	for _, c := range []struct {
		name          string
		first, second Item
		err           error
	}{
		{"the same item", notifyPR(1), notifyPR(1), nil},
		{"a grouped item each", notifyLater(1), notifyLater(2), nil},
		{"a post that fails", notifyPR(1), notifyPR(2), failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newNotifyRig(t)
			first, _ := r.sender()
			second, _ := r.sender()
			second.Post = func(_, text string) error {
				r.posts = append(r.posts, text)
				return c.err
			}
			first.Check = func(items []Item) []Item {
				if _, err := Send(second, []Item{c.second}, r.read()); !errors.Is(err, c.err) {
					t.Errorf("the second Send = %v, want %v", err, c.err)
				}
				return items
			}
			r.send(first, 1, c.first)
			r.wantLast(c.second.Slug)
		})
	}
}

// If a sender posted while another held the lock, both would post the same item; if a lock a killed
// sender left never went stale, nothing would notify again: this goes red.
func TestNotifyLock(t *testing.T) {
	r := newNotifyRig(t)
	first, _ := r.sender()
	second, _ := r.sender()
	post := first.Post
	first.Post = func(title, text string) error {
		if _, err := Send(second, []Item{notifyPR(1)}, r.read()); !errors.Is(err, dirlock.ErrHeld) {
			t.Errorf("Send beside a held lock = %v, want an error wrapping ErrHeld", err)
		}
		return post(title, text)
	}
	r.send(first, 1, notifyPR(1))

	_, st := r.sender()
	if err := st.MakeDir(r.dir + lockPath); err != nil {
		t.Fatal(err)
	}
	r.now = r.now.Add(lockStale + time.Second)
	r.send(second, 2, notifyPR(1), notifyPR(2))
}

// If a failed post recorded its item, the user would never hear of it; if it was tried each poll, a
// broken desktop would be asked each minute: this goes red.
func TestNotifyFailedPost(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	post, tries := d.Post, 0
	failed := errors.New("no desktop")
	d.Post = func(string, string) error { tries++; return failed }
	if _, err := Send(d, []Item{notifyPR(1)}, r.read()); !errors.Is(err, failed) {
		t.Fatalf("Send = %v, want the post's error", err)
	}
	if got := r.record(); tries != 1 || strings.Contains(got, "story-1") {
		t.Errorf("after %d tries the record holds %q, want 1 and no row for the item", tries, got)
	}
	d.Post = post
	r.at(4 * time.Minute)
	r.send(d, 0, notifyPR(1))
	r.at(5 * time.Minute)
	r.send(d, 1, notifyPR(1))
}

// If Send posted before it knew the record can be read and written, the same item would notify on each
// poll: this goes red.
func TestNotifyNoRecordNoPost(t *testing.T) {
	broken := errors.New("disk full")
	for _, c := range []struct {
		name string
		set  func(*notifyStore)
	}{
		{"a file that cannot be written", func(s *notifyStore) { s.onWrite = func() error { return broken } }},
		{"a file that cannot be read", func(s *notifyStore) { s.onRead = func() error { return broken } }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newNotifyRig(t)
			d, st := r.sender()
			c.set(st)
			if _, err := Send(d, []Item{notifyPR(1)}, r.read()); !errors.Is(err, broken) {
				t.Errorf("Send = %v, want the store's error", err)
			}
			r.wantPosts(0)
		})
	}
}

// If Check's answer was dropped, a PR that is not ready would notify, or be asked about on each poll; if
// its mark was, an unchecked PR would read as checked: this goes red.
func TestNotifyCheckHoldsBack(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	asked := 0
	d.Check = func(items []Item) []Item {
		asked++
		out := items[:0]
		for _, it := range items {
			if it.Slug != "story-1" {
				it.Unchecked = true
				out = append(out, it)
			}
		}
		return out
	}
	r.send(d, 1, notifyPR(1), notifyPR(2))
	r.wantLast("merge story-2", "(not checked)")
	r.at(4 * time.Minute)
	r.send(d, 1, notifyPR(1), notifyPR(2))
	if asked != 1 {
		t.Errorf("Check ran %d times in 4 minutes, want once", asked)
	}
	d.Check = nil
	r.at(5 * time.Minute)
	r.send(d, 2, notifyPR(1), notifyPR(2))
	r.at(6 * time.Minute)
	r.send(d, 2, notifyPR(1), notifyPR(2))
}

// If the quiet hours were read before Check alone, a slow check would notify inside them: this goes red.
func TestNotifyCheckRunsIntoQuietHours(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	d.Quiet = notifyQuiet(time.Minute, time.Hour)
	d.Check = func(items []Item) []Item {
		r.at(time.Minute)
		return items
	}
	r.send(d, 0, notifyPR(1))
	if got := r.record(); got != "" {
		t.Errorf("the record holds %q, want no file", got)
	}
	d.Check = nil
	r.at(time.Hour)
	r.send(d, 1, notifyPR(1))
}

// If a sender dropped every row its own list lacks, one that read the list before an item came would
// drop the record another made since, and the item would notify twice: this goes red.
func TestNotifyOldListKeepsANewerRecord(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	old := r.read()
	r.at(time.Second)
	r.send(d, 1, notifyPR(1))
	r.at(2 * time.Second)
	if _, err := Send(d, []Item{notifyPR(2)}, old); err != nil {
		t.Fatal(err)
	}
	r.send(d, 2, notifyPR(1), notifyPR(2))
}

// If the key left out a PR's head, or a question's start, a new wait on the same PR or agent would be
// silent: this goes red.
func TestNotifyNewHeadIsANewWait(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	pr := notifyPR(1)
	ask := Item{Kind: Question, Slug: "build-a", Link: "w1:p2", Since: notifyAt}
	r.send(d, 1, pr, ask)
	r.at(time.Minute)
	r.send(d, 1, pr, ask)
	pr.Head = "bbbb"
	r.send(d, 2, pr, ask)
	r.wantLast("merge story-1")
	ask.Since = r.now
	r.send(d, 3, pr, ask)
	r.wantLast("question build-a")
}

// If SetRow wrote without the lock, it and a Send beside it would each replace the file from an old
// read, and doctor's yes or an item's record would be lost: this goes red.
func TestNotifySetRowBesideSend(t *testing.T) {
	check := func(t *testing.T, r *notifyRig, d Deps) {
		t.Helper()
		if at, err := d.Row(RowYes); err != nil || at.IsZero() {
			t.Errorf("Row(%q) = %v, %v; want its time", RowYes, at, err)
		}
		r.send(d, 1, notifyPR(1))
	}
	t.Run("the row comes while Send posts", func(t *testing.T) {
		r := newNotifyRig(t)
		d, _ := r.sender()
		other, _ := r.sender()
		// The row's writer finds the lock held and sleeps, here until Send has let go of it.
		waits, sent, done := make(chan struct{}, 1), make(chan struct{}), make(chan error, 1)
		other.Sleep = func(time.Duration) {
			select {
			case waits <- struct{}{}:
			default:
			}
			<-sent
		}
		post := d.Post
		d.Post = func(title, text string) error {
			go func() { done <- other.SetRow(RowYes) }()
			select {
			case <-waits:
			case err := <-done: // it took no lock: its row is written by now
				done <- err
			}
			return post(title, text)
		}
		r.send(d, 1, notifyPR(1))
		close(sent)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		check(t, r, d)
	})
	t.Run("Send comes while the row is written", func(t *testing.T) {
		r := newNotifyRig(t)
		d, _ := r.sender()
		other, st := r.sender()
		st.onRead = func() error {
			st.onRead = nil
			if _, err := Send(d, []Item{notifyPR(1)}, r.read()); err != nil && !errors.Is(err, dirlock.ErrHeld) {
				t.Error(err)
			}
			return nil
		}
		if err := other.SetRow(RowYes); err != nil {
			t.Fatal(err)
		}
		check(t, r, d)
	})
}

// If a write dropped a line it cannot read, a newer version's record would be lost to an older one; if a
// second write of a named row added a line, the old time would win: this goes red.
func TestNotifyKeepsRowsItDoesNotKnow(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	odd := "later-version\t2027-01-01T00:00:00Z\ta\tb\n" + "no time\n" + "group\tyesterday\n"
	if err := os.WriteFile(r.dir+recordPath, []byte(odd), 0o600); err != nil {
		t.Fatal(err)
	}
	r.send(d, 1, notifyLater(1))
	for range 2 {
		r.now = r.now.Add(time.Minute)
		if err := d.SetRow(RowTest); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.record(); !strings.HasPrefix(got, odd) || strings.Count(got, "\n"+RowTest+"\t") != 1 {
		t.Errorf("the record holds %q, want the lines it does not know first, as they were, and one %s row", got, RowTest)
	}
	if at, err := d.Row(RowTest); err != nil || !at.Equal(r.now) {
		t.Errorf("Row(%q) = %v, %v; want %v", RowTest, at, err, r.now)
	}
}

// If a sender killed between its post and its record had recorded first, a post it never made would be
// lost; if its lock stayed, nothing would notify again: this goes red. The kill is a record that fails
// and a lock that is never let go of.
func TestNotifyKilledAfterItsPost(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	r.send(d, 1, notifyPR(1))
	r.at(time.Minute)
	dying, st := r.sender()
	killed := errors.New("killed")
	st.onWrite = func() error {
		if len(r.posts) > 1 {
			st.keepLock = true
			return killed
		}
		return nil
	}
	if _, err := Send(dying, []Item{notifyPR(1), notifyPR(2)}, r.read()); !errors.Is(err, killed) {
		t.Fatalf("the killed Send = %v, want %v", err, killed)
	}
	r.wantPosts(2)
	r.now = r.now.Add(lockStale + time.Second)
	r.send(d, 3, notifyPR(1), notifyPR(2))
	r.wantLast("merge story-2")
	r.now = r.now.Add(time.Minute)
	r.send(d, 3, notifyPR(1), notifyPR(2))
}

// If a refused merge's key held the PR's head, each merge of the base into a PR that waits for the user's yes
// would notify again: this goes red.
func TestNotifyRefusedMergeOnce(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	it := notifyPR(1)
	it.Kind = next.WaitRefused
	r.send(d, 1, it)
	r.wantLast("refused merge story-1 https://github.com/o/r/pull/1")
	r.at(time.Minute)
	it.Head = "bbbb"
	r.send(d, 1, it)
}
