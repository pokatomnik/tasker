package terminal

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

const (
	helperEnv     = "TASKER_TEST_HELPER"
	helperValue   = "terminal-test-helper"
	helperPayload = "TASKER_TEST_PAYLOAD"
)

// TestMain lets the test binary double as a portable child command. When the
// helper variables are set, the process behaves as requested instead of
// running the test suite. This keeps run tests independent of platform shells.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == helperValue && os.Getenv(helperPayload) != "" {
		runHelper()
		return
	}

	os.Exit(m.Run())
}

func runHelper() {
	switch os.Getenv(helperPayload) {
	case "sleep":
		fmt.Fprintln(os.Stdout, "ready")
		time.Sleep(time.Minute)
	case "sleep-silent":
		// No output: the parent reader stays blocked in ReadFile.
		time.Sleep(time.Minute)
	case "stdin":
		// Bubble Tea's init queries the terminal over stdin and consumes any
		// input already buffered there. Announce readiness first so the test
		// sends its payload only after the query has been answered.
		fmt.Fprintln(os.Stdout, "ready")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Fprint(os.Stdout, line)
	case "env":
		fmt.Fprintf(os.Stdout, "%s|%s", os.Getenv("TASKER_PARENT"), os.Getenv("TASKER_CHILD"))
	case "env-override":
		fmt.Fprint(os.Stdout, os.Getenv("TASKER_OVERRIDE"))
	case "spawn-on-input":
		// Print readiness, wait for the test to confirm that the direct child
		// has been assigned to a job, then spawn a descendant that inherits
		// stdio and exit. The descendant must outlive the direct child.
		fmt.Fprintln(os.Stdout, "ready")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')

		child := exec.Command(os.Args[0])
		// Duplicate keys are resolved in favour of the last value.
		child.Env = append(os.Environ(), helperPayload+"=sleep-silent")
		child.Stdin = os.Stdin
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			fmt.Fprintf(os.Stdout, "spawn-error: %v", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout, "child:%d\n", child.Process.Pid)
	case "args":
		fmt.Fprintf(os.Stdout, "ARGS:%q:END", os.Args[1:])
	default:
		fmt.Fprint(os.Stdout, os.Getenv(helperPayload))
	}

	os.Exit(0)
}

// helperTerminal returns a terminal that runs the test binary itself as a
// child process. payload selects the helper behaviour and, for the default
// mode, the text written to stdout.
func helperTerminal(title, payload string, env map[string]string) *Terminal {
	childEnv := make(map[string]string, len(env)+2)
	maps.Copy(childEnv, env)
	childEnv[helperEnv] = helperValue
	childEnv[helperPayload] = payload

	return NewTerminal(title, os.Args[0], []string{}, childEnv)
}

// readyWriter buffers output and signals when the child announces readiness.
type readyWriter struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	ready chan struct{}
	once  sync.Once
}

func newReadyWriter() *readyWriter {
	return &readyWriter{ready: make(chan struct{})}
}

func (w *readyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n, err := w.buf.Write(p)
	if bytes.Contains(w.buf.Bytes(), []byte("ready")) {
		w.once.Do(func() { close(w.ready) })
	}

	return n, err
}

func (w *readyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// waitReader blocks until the child is ready and only then yields input. stop
// unblocks it when the child never becomes ready.
type waitReader struct {
	ready <-chan struct{}
	stop  <-chan struct{}
	r     io.Reader
}

func (r *waitReader) Read(p []byte) (int, error) {
	select {
	case <-r.ready:
	case <-r.stop:
		return 0, io.EOF
	}

	return r.r.Read(p)
}
