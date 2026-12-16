package herdr

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// pluginCutAfter is the deadline of a run the tests cut: long enough for the stub to start its
	// child and write both pids first on a slow machine.
	pluginCutAfter = 2 * time.Second
	// pluginGrace is binary_within's grace (BINARY_WITHIN_GRACE, bin/lib/binary.sh).
	pluginGrace = 3 * time.Second
	// pluginKillSlack is how soon after the cut a stop with no grace must return: under pluginGrace,
	// so a return in time means the group was KILLed at once, not TERMed and waited for.
	pluginKillSlack = 2 * time.Second
)

// pluginSleeper is a script that writes its pid and its child's to $PLUGIN_TEST_PIDS, one a line,
// then waits on that child, which sleeps far past any bound. prelude runs first.
func pluginSleeper(prelude string) string {
	return prelude + "\necho $$ > \"$PLUGIN_TEST_PIDS\"\nsleep " + sleepSecs + " &\necho $! >> \"$PLUGIN_TEST_PIDS\"\nwait\n"
}

// pluginScript writes body to a script file in a temp folder and gives its path.
func pluginScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.sh")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// pluginStdin makes this process's stdin a file holding text until the test ends.
func pluginStdin(t *testing.T, text string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = f
	t.Cleanup(func() {
		os.Stdin = old
		_ = f.Close()
	})
}

// pluginPids gives the pids in file, one a line; none when it is missing.
func pluginPids(file string) []int {
	b, _ := os.ReadFile(file) // a missing file is no pids, which the callers check for
	var pids []int
	for _, field := range strings.Fields(string(b)) {
		if pid, err := strconv.Atoi(field); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// pluginKill sends SIGKILL to each pid in file, for a test that has failed with them running.
func pluginKill(file string) {
	for _, pid := range pluginPids(file) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// pluginRunScript runs call through Script under ctx, with $PLUGIN_TEST_PIDS naming pids, and fails
// the test unless it returns within killBound. It gives the result and how long the run took.
func pluginRunScript(t *testing.T, ctx context.Context, call iface.StartCall, pids string) (iface.StartResult, time.Duration) {
	t.Helper()
	call.Env = append(call.Env, "PLUGIN_TEST_PIDS="+pids)
	got := make(chan iface.StartResult, 1)
	start := time.Now()
	go func() { got <- Runner{}.Script(ctx, call) }()
	select {
	case res := <-got:
		return res, time.Since(start)
	case <-time.After(pluginCutAfter + pluginGrace + killBound):
		pluginKill(pids)
		t.Fatalf("Script still running %s after it started, past its stop: the stop did not end the stub's group",
			pluginCutAfter+pluginGrace+killBound)
	}
	return iface.StartResult{}, 0
}

// pluginGone fails the test for each pid in file still alive once killBound has passed, killing it,
// and when file does not hold the stub's two pids.
func pluginGone(t *testing.T, file string) {
	t.Helper()
	pids := pluginPids(file)
	if len(pids) != 2 {
		t.Fatalf("the stub wrote pids %v, want its own and its child's: it had not started before the stop", pids)
	}
	for _, pid := range pids {
		for waited := time.Duration(0); syscall.Kill(pid, 0) == nil && waited < killBound; waited += pollEvery {
			time.Sleep(pollEvery) // a killed child is a zombie until init reaps it
		}
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("process %d of the stub's group still ran after Script returned (kill -0: %v)", pid, err)
		}
	}
}

// pluginWant checks how a run ended.
func pluginWant(t *testing.T, got iface.StartResult, exit int, cut bool, stop string) {
	t.Helper()
	gotStop := ""
	if got.Stop != nil {
		gotStop = got.Stop.Error()
	}
	if got.Exit != exit || got.Cut != cut || gotStop != stop || got.Signal != 0 || got.NoStart != nil {
		t.Errorf("exit %d, cut %v, stop %q, signal %d, no start %v; want exit %d, cut %v, stop %q, signal 0, no start nil",
			got.Exit, got.Cut, gotStop, got.Signal, got.NoStart, exit, cut, stop)
	}
}

// If Claude hands claude this process's stdin, an update reads what the user types, or stops on a
// terminal; if it drops an argument or the exit code, a failed update reads as a success: this goes red.
func TestPluginClaudePassesArgsAndExitWithStdinClosed(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("PLUGIN_TEST_LOG", log)
	stub(t, "claude", `printf '%s\n' "$@" > "$PLUGIN_TEST_LOG"
if read -r line; then echo "stdin:$line"; else echo "stdin:closed"; fi >> "$PLUGIN_TEST_LOG"
exit 7`)
	pluginStdin(t, "typed\n")
	got := Runner{}.Claude(context.Background(), iface.StartCall{Args: []string{"plugin", "update", "a b"}})
	pluginWant(t, got, 7, false, "")
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if want := "plugin\nupdate\na b\nstdin:closed\n"; string(b) != want {
		t.Errorf("claude logged %q, want %q", b, want)
	}
}

// If Script drops the Env it adds, a stderr line, the caller's stdin when asked, or the exit code, a
// new copy's upgrade runs on the old project or its warning loses its why: this goes red.
func TestPluginScriptKeepsOutputAndAddsEnv(t *testing.T) {
	path := pluginScript(t, `echo "out $PLUGIN_TEST_VAR $*"
echo err >&2
read -r line
echo "in $line"
exit 3`)
	pluginStdin(t, "typed\n")
	call := iface.StartCall{Path: path, Args: []string{"upgrade"}, Env: []string{"PLUGIN_TEST_VAR=set"}, Stdin: true, Output: iface.OutputMerged}
	got := Runner{}.Script(context.Background(), call)
	pluginWant(t, got, 3, false, "")
	if want := "out set upgrade\nerr\nin typed\n"; string(got.Output) != want {
		t.Errorf("merged output %q, want %q", got.Output, want)
	}
	call.Stdin, call.Output = false, iface.OutputStdout
	got = Runner{}.Script(context.Background(), call)
	if want := "out set upgrade\nin \n"; string(got.Output) != want {
		t.Errorf("stdout alone, stdin /dev/null: output %q, want %q", got.Output, want)
	}
}

// If Script keeps a name UnsetPrefix names, a script it runs sees the caller's value, as the new
// copy's upgrade would see the old copy's SWARMDEV_BIN; if it drops a name that only shares the
// prefix's start, or a pair Env adds: this goes red.
func TestPluginScriptUnsetsThePrefixedNames(t *testing.T) {
	t.Setenv("PLUGIN_TEST_GONE_A", "a")
	t.Setenv("PLUGIN_TEST_GONE_B", "b")
	t.Setenv("PLUGIN_TEST_GON", "kept")
	path := pluginScript(t, `echo "a=${PLUGIN_TEST_GONE_A-unset} b=${PLUGIN_TEST_GONE_B-unset} gon=${PLUGIN_TEST_GON-unset} c=${PLUGIN_TEST_GONE_C-unset}"`)
	call := iface.StartCall{Path: path, Env: []string{"PLUGIN_TEST_GONE_C=added"}, UnsetPrefix: "PLUGIN_TEST_GONE_", Output: iface.OutputStdout}
	got := Runner{}.Script(context.Background(), call)
	pluginWant(t, got, 0, false, "")
	if want := "a=unset b=unset gon=kept c=added\n"; string(got.Output) != want {
		t.Errorf("output %q, want %q", got.Output, want)
	}
}

// If Script stops reading kept output when bash exits, or a short wait after, it gives output a
// process bash started was still writing, cut short but as a success: this goes red.
func TestPluginScriptReadsKeptOutputToItsEnd(t *testing.T) {
	path := pluginScript(t, "(sleep 3; echo late) &\necho early\n")
	got := Runner{}.Script(context.Background(), iface.StartCall{Path: path, Output: iface.OutputMerged})
	pluginWant(t, got, 0, false, "")
	if want := "early\nlate\n"; string(got.Output) != want {
		t.Errorf("output %q, want %q", got.Output, want)
	}
}

// If a cut that comes while only the read of kept output is left gives bash's exit 0, a caller takes
// the output the cut left as whole; if it leaves the child holding the pipe, it runs on: this goes red.
func TestPluginScriptCutWhileReadingIsACut(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	ctx, cancel := context.WithTimeout(context.Background(), pluginCutAfter)
	defer cancel()
	// bash exits at once; its child holds the pipe past the cut.
	script := "echo $$ > \"$PLUGIN_TEST_PIDS\"\nsleep " + sleepSecs + " &\necho $! >> \"$PLUGIN_TEST_PIDS\"\necho early\n"
	call := iface.StartCall{Path: pluginScript(t, script), Output: iface.OutputMerged}
	got, _ := pluginRunScript(t, ctx, call, pids)
	pluginWant(t, got, -1, true, "")
	if want := "early\n"; string(got.Output) != want {
		t.Errorf("output %q, want %q", got.Output, want)
	}
	pluginGone(t, pids)
}

// If Script's cut with no grace TERMs and waits, or kills bash alone, a child that ignores TERM holds
// the update past its bound, or runs on after it: this goes red.
func TestPluginScriptCutKillsTheGroupAtOnce(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	ctx, cancel := context.WithTimeout(context.Background(), pluginCutAfter)
	defer cancel()
	call := iface.StartCall{Path: pluginScript(t, pluginSleeper("trap '' TERM"))}
	got, took := pluginRunScript(t, ctx, call, pids)
	pluginWant(t, got, -1, true, "")
	if took > pluginCutAfter+pluginKillSlack {
		t.Errorf("a cut with no grace took %s past a %s deadline; want under %s more", took, pluginCutAfter, pluginKillSlack)
	}
	pluginGone(t, pids)
}

// If Script's cut with a grace KILLs at once, or leaves the group once bash is reaped, a nested
// binary_within never stops its own group, or a child runs on: this goes red.
func TestPluginScriptCutTermsTheGroupWithAGrace(t *testing.T) {
	dir := t.TempDir()
	pids, log := filepath.Join(dir, "pids"), filepath.Join(dir, "log")
	ctx, cancel := context.WithTimeout(context.Background(), pluginCutAfter)
	defer cancel()
	call := iface.StartCall{
		Path:  pluginScript(t, pluginSleeper(`trap 'echo TERM >> "$PLUGIN_TEST_LOG"; exit 0' TERM`)),
		Env:   []string{"PLUGIN_TEST_LOG=" + log},
		Grace: pluginGrace,
	}
	got, took := pluginRunScript(t, ctx, call, pids)
	pluginWant(t, got, -1, true, "")
	if took > pluginCutAfter+pluginGrace {
		t.Errorf("a stub that ends on TERM took %s past a %s deadline; want it back before the %s grace ran out", took, pluginCutAfter, pluginGrace)
	}
	if b, _ := os.ReadFile(log); string(b) != "TERM\n" {
		t.Errorf("the stub logged %q, want %q: it was not TERMed first", b, "TERM\n")
	}
	pluginGone(t, pids)
}

// If Script reports a cancel as a cut, a TERM to update prints within's 142 line and exits 142, not
// 128+15; if it leaves the group, the stub runs on: this goes red.
func TestPluginScriptStopKeepsTheCause(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	parent, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	ctx, cancel := context.WithTimeout(parent, killBound)
	defer cancel()
	go func() {
		for waited := time.Duration(0); len(pluginPids(pids)) < 2 && waited < startBound; waited += pollEvery {
			time.Sleep(pollEvery)
		}
		stop(errors.New("TERM"))
	}()
	call := iface.StartCall{Path: pluginScript(t, pluginSleeper(""))}
	got, _ := pluginRunScript(t, ctx, call, pids)
	pluginWant(t, got, -1, false, "TERM")
	pluginGone(t, pids)
}

// pluginServer serves the bodies, the 404, the redirects and the slow answer Fetch's tests read. The
// slow one answers only once its request ends.
func pluginServer(t *testing.T, file string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/body", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"version":"1.2.3"}`)) })
	mux.HandleFunc("/missing", http.NotFound)
	mux.HandleFunc("/from", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/body", http.StatusFound) })
	mux.HandleFunc("/to-file", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file://"+file, http.StatusFound)
	})
	mux.HandleFunc("/slow", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// If Fetch reads a 404 or a missing file as a body, a lookup reads an error page as the published
// version; if it follows no redirect, a moved URL never answers; if it outlives its ctx, over http or
// file://, version waits past curl's --max-time; if it reads a FIFO or a device, a read can wait or
// run on for ever; if it follows a redirect to file://, a server reads a local file: this goes red.
func TestPluginFetch(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plugin.json")
	if err := os.WriteFile(file, []byte(`{"version":"9.9.9"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := pluginServer(t, file)
	for _, c := range []struct {
		name, url, want string
		bound           time.Duration
	}{
		{"a body", srv.URL + "/body", `{"version":"1.2.3"}`, runBound},
		{"a 404", srv.URL + "/missing", "", runBound},
		{"a redirect", srv.URL + "/from", `{"version":"1.2.3"}`, runBound},
		{"a redirect to file://", srv.URL + "/to-file", "", runBound},
		{"a server slower than ctx", srv.URL + "/slow", "", cutBound},
		{"a file:// URL", "file://" + file, `{"version":"9.9.9"}`, runBound},
		{"a missing file:// URL", "file://" + file + ".gone", "", runBound},
		{"a file://localhost URL", "file://localhost" + file, `{"version":"9.9.9"}`, runBound},
		{"a file:// URL on another host", "file://example.com" + file, "", runBound},
		{"a file:// URL under an ended ctx", "file://" + file, "", 0},
		{"a file:// FIFO no writer opens", "file://" + fifo, "", cutBound},
		{"a file:// device", "file:///dev/null", "", runBound},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), c.bound)
			defer cancel()
			type fetched struct {
				body []byte
				err  error
			}
			got := make(chan fetched, 1)
			go func() {
				body, err := Runner{}.Fetch(ctx, c.url)
				got <- fetched{body, err}
			}()
			var body []byte
			var err error
			select {
			case f := <-got:
				body, err = f.body, f.err
			case <-time.After(c.bound + killBound):
				t.Fatalf("Fetch(%s) still reading %s past its %s ctx", c.url, killBound, c.bound)
			}
			if c.want == "" {
				if err == nil {
					t.Errorf("Fetch(%s) = %q, nil; want an error", c.url, body)
				}
				return
			}
			if err != nil || string(body) != c.want {
				t.Errorf("Fetch(%s) = %q, %v; want %q, nil", c.url, body, err, c.want)
			}
		})
	}
}

// pluginCancelOnRead cancels its ctx at its first read, then reads r.
type pluginCancelOnRead struct {
	r      io.Reader
	cancel context.CancelFunc
}

func (c pluginCancelOnRead) Read(p []byte) (int, error) {
	c.cancel()
	return c.r.Read(p)
}

// If a file:// read keeps reading once its ctx ends mid-read, Fetch hands on a large or slow file
// past its bound as a success: this goes red.
func TestPluginCtxReaderStopsWhenCtxEndsMidRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body, err := io.ReadAll(pluginCtxReader{ctx: ctx, r: pluginCancelOnRead{r: strings.NewReader("part"), cancel: cancel}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a read whose ctx ended after its first chunk gave %q, %v; want context.Canceled", body, err)
	}
}
