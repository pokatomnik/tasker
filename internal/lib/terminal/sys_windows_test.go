//go:build windows

package terminal

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const (
	helperTimeout = 5 * time.Second
	waitTimeoutMS = 2000
)

// TestCloseTerminatesCommand checks that closing a terminal kills the command
// instead of only closing its pipes.
func TestCloseTerminatesCommand(t *testing.T) {
	t.Setenv(helperEnv, helperValue)
	t.Setenv(helperPayload, "sleep")

	cmd := exec.Command(os.Args[0])
	h, err := startCommand(cmd, 80, 24)
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}

	var proc windows.Handle
	t.Cleanup(func() {
		if proc != 0 {
			_ = windows.TerminateProcess(proc, 1)
			_ = windows.CloseHandle(proc)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = h.Close()
	})

	proc, err = openProcess(h.pid)
	if err != nil {
		t.Fatalf("OpenProcess: %v", err)
	}

	requireJob(t, h)

	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	waitProcessDone(t, proc, h.pid)
}

// TestCloseKillsDescendantHoldingPipes reproduces the blocking scenario: the
// direct child exits while its descendant keeps the stdout pipe open. Without
// the job cleanup, os.File.Close can wait for a read that CancelIoEx missed.
func TestCloseKillsDescendantHoldingPipes(t *testing.T) {
	t.Setenv(helperEnv, helperValue)
	t.Setenv(helperPayload, "spawn-on-input")

	cmd := exec.Command(os.Args[0])
	h, err := startCommand(cmd, 80, 24)
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}

	var (
		childPID  int
		childProc windows.Handle
	)
	t.Cleanup(func() {
		if childProc != 0 {
			_ = windows.TerminateProcess(childProc, 1)
			_ = windows.CloseHandle(childProc)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = h.Close()
	})

	readUntil(t, h, "ready")

	// startCommand has returned, so the direct child is already assigned to
	// the job: the descendant spawned now inherits it.
	if _, err := h.in.Write([]byte("\n")); err != nil {
		t.Fatalf("trigger descendant: %v", err)
	}

	childPID = readChildPID(t, h)
	// Keep the process object alive so the PID cannot be reused before the
	// assertions and the cleanup below.
	childProc, err = openProcess(childPID)
	if err != nil {
		t.Fatalf("OpenProcess(%d): %v", childPID, err)
	}

	// The direct child exits while the silent descendant keeps stdout open.
	if err := cmd.Wait(); err != nil {
		t.Fatalf("waiting for the direct child: %v", err)
	}

	requireJob(t, h)

	start := time.Now()
	if err := h.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed >= closeTimeout {
		t.Fatalf("Close used the watchdog (%v): the pipe was still held", elapsed)
	}

	waitProcessDone(t, childProc, childPID)
}

// requireJob skips the test when the environment forbids assigning the
// command to a job and fails when the setup failed for any other reason.
func requireJob(t *testing.T, h *ptyHandle) {
	t.Helper()

	if h.job != 0 {
		return
	}
	if errors.Is(h.jobErr, errJobAssign) && errors.Is(h.jobErr, windows.ERROR_ACCESS_DENIED) {
		t.Skipf("job assignment is not permitted in this environment: %v", h.jobErr)
	}
	t.Fatalf("job object was not created: %v", h.jobErr)
}

// readUntil reads terminal output until marker appears.
func readUntil(t *testing.T, h *ptyHandle, marker string) string {
	t.Helper()

	out, err := readOutput(t, h, func(out []byte) bool {
		return bytes.Contains(out, []byte(marker))
	})
	if err != nil {
		t.Fatalf("waiting for %q: %v (output %q)", marker, err, out)
	}
	return string(out)
}

// readChildPID reads output until the complete "child:<pid>" line arrives.
func readChildPID(t *testing.T, h *ptyHandle) int {
	t.Helper()

	out, err := readOutput(t, h, func(out []byte) bool {
		_, ok := parseChildPID(out)
		return ok
	})
	if err != nil {
		t.Fatalf("waiting for child pid: %v (output %q)", err, out)
	}

	pid, ok := parseChildPID(out)
	if !ok {
		t.Fatalf("child pid is missing from output %q", out)
	}
	return pid
}

// readOutput reads chunks until ready reports true.
func readOutput(t *testing.T, h *ptyHandle, ready func([]byte) bool) ([]byte, error) {
	t.Helper()

	stop := make(chan struct{})
	timer := time.AfterFunc(helperTimeout, func() { close(stop) })
	defer timer.Stop()

	var out []byte
	buf := make([]byte, 4096)
	for !ready(out) {
		n, err := h.Read(buf, stop)
		if n > 0 {
			out = append(out, buf[:n]...)
			if ready(out) {
				return out, nil
			}
		}
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// parseChildPID extracts the PID printed by the spawn-on-input helper. It
// reports false until the whole line is available.
func parseChildPID(out []byte) (int, bool) {
	const marker = "child:"
	i := bytes.Index(out, []byte(marker))
	if i < 0 {
		return 0, false
	}

	rest := out[i+len(marker):]
	j := bytes.IndexByte(rest, '\n')
	if j < 0 {
		return 0, false
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(rest[:j])))
	if err != nil {
		return 0, false
	}
	return pid, true
}

// openProcess opens pid with the rights needed to wait for and terminate it.
func openProcess(pid int) (windows.Handle, error) {
	return windows.OpenProcess(
		windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid),
	)
}

// waitProcessDone fails unless proc has terminated.
func waitProcessDone(t *testing.T, proc windows.Handle, pid int) {
	t.Helper()

	event, err := windows.WaitForSingleObject(proc, waitTimeoutMS)
	if err != nil {
		t.Fatalf("WaitForSingleObject(%d): %v", pid, err)
	}
	if event != windows.WAIT_OBJECT_0 {
		t.Fatalf("process %d is still running (event %#x)", pid, event)
	}
}
