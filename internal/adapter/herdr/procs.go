package herdr

import (
	"context"
	"io"
	"os"
	"os/exec"
	"time"
)

// procsReapBound is how long run waits, once ctx has ended, for exec's kill to end the program and
// for Wait to reap it. A kill that lands is reaped in milliseconds; the bound only holds a run whose
// cmd.Cancel kills nothing, so a cut read still returns well inside next's 30 s limit.
const procsReapBound = 2 * time.Second

// run starts cmd, made with exec.CommandContext on ctx, with stdin closed, and gives what it wrote on
// stdout and stderr and how it ended. It returns once the program has exited and its output has
// closed, or once ctx ends, whichever is first. So a child the program left holding its output open
// is waited for, as Python's subprocess.run waits, but never past ctx. When ctx ends first the error
// is ctx's, and no output is given.
//
// When ctx ends while the program still runs, run waits for it to be reaped, for at most
// procsReapBound, before it returns. exec sends the kill (cmd.Cancel) from a goroutine of its own as
// ctx ends, so a run that returned at once could beat it, and a caller that exits straight after
// would leave the program, and under a group kill its children, running on.
//
// It reads the output from pipes of its own, not exec's, as exec's WaitDelay counts from the
// program's exit and would cut a child's output short before ctx ends. Closing the read ends once ctx
// ends stops the reads, so nothing run started is left waiting.
func run(ctx context.Context, cmd *exec.Cmd) (stdout, stderr []byte, err error) {
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = outR.Close() }()
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outW.Close()
		return nil, nil, err
	}
	defer func() { _ = errR.Close() }()
	cmd.Stdout, cmd.Stderr = outW, errW
	err = cmd.Start()
	_ = outW.Close() // the program holds its own copies; the reads end when the last writer closes
	_ = errW.Close()
	if err != nil {
		return nil, nil, err
	}
	outC, errC, waitC := readAll(outR), readAll(errR), make(chan error, 1)
	go func() { waitC <- cmd.Wait() }()
	for outC != nil || errC != nil || waitC != nil {
		select {
		case stdout = <-outC:
			outC = nil
		case stderr = <-errC:
			errC = nil
		case err = <-waitC:
			waitC = nil
		case <-ctx.Done():
			_ = procsReap(waitC) // at a cut the error is ctx's; the deferred closes end the reads
			return nil, nil, ctx.Err()
		}
	}
	return stdout, stderr, err
}

// procsReap waits for waitC, run's cmd.Wait, for at most procsReapBound, and gives Wait's error. A
// nil waitC, a program already reaped, returns nil at once, and so does a bound that passes first.
func procsReap(waitC chan error) error {
	if waitC == nil {
		return nil
	}
	bound, cancel := context.WithTimeout(context.Background(), procsReapBound)
	defer cancel()
	select {
	case err := <-waitC:
		return err
	case <-bound.Done():
		return nil
	}
}

// readAll reads r to its end, or until it is closed, and sends what it read.
func readAll(r io.Reader) chan []byte {
	got := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(r)
		got <- b
	}()
	return got
}

// Processes runs ps -A -o columns from PATH, stdin closed, and gives what it printed on stdout. ps
// is killed once bound passes. The error is for a ps that could not start, that failed, or that bound
// cut short.
func (r Runner) Processes(columns string, bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "ps", "-A", "-o", columns))
	return string(out), err
}

// ProcessesWide runs ps -A -ww -o columns from PATH, stdin closed, and gives what it printed on
// stdout. -ww keeps each line whole, however long. ps is killed once bound passes. The error is for a
// ps that could not start, that failed, or that bound cut short.
func (r Runner) ProcessesWide(columns string, bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "ps", "-A", "-ww", "-o", columns))
	return string(out), err
}
