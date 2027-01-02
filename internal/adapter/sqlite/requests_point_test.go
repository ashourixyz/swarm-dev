package sqlite

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

// If RequestPoint lost the kind, the name or the time, changed another request, or left the old ones once a
// request is pointed anew, this goes red.
func TestRequestPointSetsAllThree(t *testing.T) {
	r := requestsTestRecord(t)
	want := requestsTestAdd(t, r, "one", "two")
	at := requestsTestAt.Add(time.Hour)
	for _, to := range []struct {
		kind requests.Kind
		name string
	}{{requests.Story, "a"}, {requests.Epic, "b"}, {requests.PR, "https://github.com/o/r/pull/1"}} {
		if err := r.RequestPoint(want[1], to.kind, to.name, at); err != nil {
			t.Fatal(err)
		}
		want[1].Points, want[1].PointsTo, want[1].Pointed = to.kind, to.name, at
		if got := requestsTestAll(t, r); !slices.Equal(got, want) {
			t.Errorf("the requests are\n     %+v\nwant %+v", got, want)
		}
		at = at.Add(time.Hour)
	}
}

// If RequestPoint or RequestForget changed a request that another process changed after the read, this goes red.
func TestRequestPointAfterAnotherChange(t *testing.T) {
	calls := map[string]func(Record, requests.Request) error{
		"point":  func(r Record, q requests.Request) error { return r.RequestPoint(q, requests.Epic, "b", requestsTestAt) },
		"forget": Record.RequestForget,
	}
	for what, change := range map[string]string{
		"dropped":                  "UPDATE requests SET ended = 9, end = 'dropped'",
		"deleted":                  "DELETE FROM requests",
		"pointed at another story": "UPDATE requests SET points_to = 'b'",
	} {
		for name, call := range calls {
			r := requestsTestRecord(t)
			q := requestsTestPoint(t, r, requestsTestAdd(t, r, "one")[0])
			var before []requests.Request
			later := r
			later.Files = &requestsTestBetween{between: func() {
				checkTestExec(t, r, change)
				before = requestsTestAll(t, r)
			}}
			const want = "request 1 changed or is not there; nothing was stored"
			if err := call(later, q); err == nil || err.Error() != want {
				t.Errorf("%s of a request that was %s gives %v, want %s", name, what, err, want)
			}
			if after := requestsTestAll(t, r); !slices.Equal(after, before) {
				t.Errorf("%s of a request that was %s leaves\n     %+v\nwant %+v", name, what, after, before)
			}
		}
	}
}

// If RequestForget took another request, refused one that has ended, or left the words in a file of the store
// while another process has it open, this goes red.
func TestRequestForgetOverwritesTheLine(t *testing.T) {
	const open, ended = "marker-of-an-open-request", "marker-of-an-ended-request"
	r := requestsTestRecord(t)
	all := requestsTestAdd(t, r, "kept", open, ended)
	if err := r.RequestEnd(all[2], requests.Dropped, requestsTestAt); err != nil {
		t.Fatal(err)
	}
	checkTestExec(t, r, "CREATE TABLE rows (v TEXT)") // the second process writes there as it ends
	other := lockStart(t, r, lockWriter)
	for _, q := range requestsTestAll(t, r)[1:] {
		if len(fileHolding(t, r, q.Line)) == 0 {
			t.Fatalf("no file of the store holds %s before its request goes, so this test shows nothing", q.Line)
		}
		if err := r.RequestForget(q); err != nil {
			t.Errorf("RequestForget of %s gives %v", q.Line, err)
		}
		if names := fileHolding(t, r, q.Line); len(names) != 0 {
			t.Errorf("%s is still in %q after its request was forgotten", q.Line, names)
		}
	}
	if left := requestsTestAll(t, r); !slices.Equal(left, all[:1]) {
		t.Errorf("the requests are %+v, want %+v", left, all[:1])
	}
	other.end()
}

// If Mend no longer rolled back a write that was cut short, this goes red: swarm.sh request could then find no
// request by its id until another write ran.
func TestRequestsAfterMendOfAWriteCutShort(t *testing.T) {
	source := requestsTestRecord(t)
	want := requestsTestAdd(t, source, "one")
	r := fileCutShort(t, source)[0]
	r.steps = nil
	if _, err := r.Requests(); !errors.Is(err, iface.ErrRecordUnread) {
		t.Fatalf("Requests gives %v, want ErrRecordUnread, or this store shows nothing", err)
	}
	if err := r.Mend(); err != nil {
		t.Fatal(err)
	}
	if got := requestsTestAll(t, r); !slices.Equal(got, want) {
		t.Errorf("after Mend the requests are %+v, want %+v", got, want)
	}
}
