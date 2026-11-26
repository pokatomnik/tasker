//go:build windows

package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ctrlCByte = 0x03

	// closeTimeout bounds Close: a read that starts after CancelIoEx is not
	// cancelled and may never finish, and os.File.Close waits for it.
	// The job cleanup makes that unlikely; the timeout makes it harmless.
	closeTimeout = 2 * time.Second

	// jobWaitTimeout bounds how long Close waits for the job processes to
	// disappear after they are terminated.
	jobWaitTimeout = 500 * time.Millisecond

	// jobPollInterval is the delay between job accounting queries.
	jobPollInterval = 5 * time.Millisecond
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procSetInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
	procQueryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
)

// errJobAssign marks a failure to associate the command with its job. Such a
// failure is expected when the environment forbids nested jobs; the terminal
// then falls back to working without tree termination.
var errJobAssign = errors.New("assign process to job")

// jobObjectBasicAccountingInformation mirrors the Win32 struct of the same
// name, which x/sys/windows does not define.
type jobObjectBasicAccountingInformation struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

// readChunk is a piece of the child's output or a read error.
type readChunk struct {
	data []byte
	err  error
}

// ptyHandle emulates the PTY I/O contract with plain pipes on Windows, where
// ConPTY is not available through creack/pty. The child gets no terminal, so
// TTY-dependent behaviour (full-screen programs, colours, line editing)
// degrades, but output, input and process lifecycle keep working.
type ptyHandle struct {
	out *os.File
	in  *os.File
	pid int
	// job owns the command and its descendants. It is 0 when assignment
	// failed (e.g. the parent is in a job that disallows nesting); the
	// terminal then works without tree cleanup. jobErr is the reason,
	// kept for diagnostics and tests.
	job    windows.Handle
	jobErr error

	chunks chan readChunk
	done   chan struct{}

	closing atomic.Bool

	// pending is the remainder of a chunk that did not fit into a Read
	// buffer. It is only touched by the single reader goroutine (pump).
	pending []byte
}

// startCommand starts cmd without a PTY: stdin/stdout/stderr are connected to
// pipes. The returned handle reads the combined output and writes input.
func startCommand(cmd *exec.Cmd, _, _ int) (*ptyHandle, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}

	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = outW
	// A new process group is required for Ctrl+Break delivery via
	// GenerateConsoleCtrlEvent and keeps console Ctrl+C away from the child.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}

	if err := cmd.Start(); err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, err
	}

	// The child has inherited its own copies; close the parent ones so reads
	// see EOF when every process holding the write end exits.
	_ = inR.Close()
	_ = outW.Close()

	// The job is assigned right after Start, so a descendant spawned by the
	// command before the assignment is not tracked and can still hold the
	// pipes. Close's watchdog covers that case.
	job, jobErr := newJob(cmd.Process.Pid)
	h := &ptyHandle{
		out:    outR,
		in:     inW,
		pid:    cmd.Process.Pid,
		job:    job,
		jobErr: jobErr,
		chunks: make(chan readChunk),
		done:   make(chan struct{}),
	}
	go h.readLoop()

	return h, nil
}

// newJob creates a job object that owns pid and its future descendants.
// Closing the last job handle terminates the whole tree: this matches
// killProcessGroup on Unix when a session ends normally, and unlike Unix it
// also cleans up when tasker itself exits without closing the terminal.
// It returns 0 and a reason when the job cannot be created or assigned;
// cleanup is best effort and the terminal then works without tree
// termination.
func newJob(pid int) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("create job object: %w", err)
	}

	if err := setKillOnJobClose(job); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("set job limits: %w", err)
	}

	proc, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(proc)

	// The command may already belong to a job inherited from tasker.
	// Windows 8+ allows nested jobs; on older systems this fails and the
	// terminal falls back to the job-less path.
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("%w: %w", errJobAssign, err)
	}

	return job, nil
}

// setKillOnJobClose makes closing the last job handle terminate every process
// still associated with it.
func setKillOnJobClose(job windows.Handle) error {
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	// LazyProc.Call is //go:uintptrescapes, so the pointer stays valid for the
	// whole call; the generated x/sys wrapper accepts a bare uintptr and does
	// not give that guarantee.
	ret, _, err := procSetInformationJobObject.Call(
		uintptr(job),
		uintptr(windows.JobObjectExtendedLimitInformation),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if ret == 0 {
		return err
	}
	return nil
}

// killJob terminates the processes left in the job and waits until they are
// gone. Once no process holds the pipe ends, a read that starts after
// CancelIoEx fails with ERROR_BROKEN_PIPE instead of blocking, so Close can
// finish.
func (h *ptyHandle) killJob() {
	job := h.job
	if job == 0 {
		return
	}
	h.job = 0

	_ = windows.TerminateJobObject(job, 1)
	waitJobEmpty(job)
	_ = windows.CloseHandle(job)
}

// waitJobEmpty waits until the job has no active processes left, so their
// handles to the pipes are closed. A job handle is signaled only when an
// end-of-job time limit is exceeded, so WaitForSingleObject cannot be used
// here; poll the accounting instead.
func waitJobEmpty(job windows.Handle) {
	deadline := time.Now().Add(jobWaitTimeout)
	for {
		active, err := jobActiveProcesses(job)
		if err != nil || active == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			return
		}
		time.Sleep(jobPollInterval)
	}
}

// jobActiveProcesses returns the number of processes currently associated with
// the job.
func jobActiveProcesses(job windows.Handle) (uint32, error) {
	info := jobObjectBasicAccountingInformation{}

	// See setKillOnJobClose for why Call is used instead of the x/sys wrapper.
	ret, _, err := procQueryInformationJobObject.Call(
		uintptr(job),
		uintptr(windows.JobObjectBasicAccountingInformation),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
		0,
	)
	if ret == 0 {
		return 0, err
	}
	return info.ActiveProcesses, nil
}

// readLoop publishes pipe output as chunks so Read can honour stop.
func (h *ptyHandle) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		n, err := h.out.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			select {
			case h.chunks <- readChunk{data: data}:
			case <-h.done:
				return
			}
		}
		if err != nil {
			select {
			case h.chunks <- readChunk{err: err}:
			case <-h.done:
			}
			return
		}
	}
}

func (h *ptyHandle) Read(p []byte, stop <-chan struct{}) (int, error) {
	for {
		if len(h.pending) > 0 {
			n := copy(p, h.pending)
			h.pending = h.pending[n:]
			return n, nil
		}

		select {
		case <-stop:
			return 0, io.EOF
		case chunk := <-h.chunks:
			if chunk.err != nil {
				return 0, chunk.err
			}
			if len(chunk.data) == 0 {
				continue
			}

			n := copy(p, chunk.data)
			if n < len(chunk.data) {
				h.pending = chunk.data[n:]
			}
			return n, nil
		}
	}
}

func (h *ptyHandle) Write(p []byte, stop <-chan struct{}, urgent func() []byte) (int, error) {
	written := 0
	for written < len(p) {
		if u := urgent(); len(u) > 0 {
			if err := h.interrupt(u, stop); err != nil {
				return written, err
			}
		}
		if isStopped(stop) {
			return written, io.EOF
		}

		n, err := h.in.Write(p[written:])
		written += n
		if err != nil {
			return written, err
		}
	}

	return written, nil
}

// tryInterrupt delivers Ctrl+C as a console break event. The child runs
// without a console line discipline, so writing the ETX byte to its stdin
// would be treated as ordinary input. It reports false when the event cannot
// be delivered, in which case the caller falls back to the input queue.
func (h *ptyHandle) tryInterrupt(p []byte) bool {
	if h.pid <= 0 || len(p) != 1 || p[0] != ctrlCByte {
		return false
	}

	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(h.pid)) == nil
}

func (h *ptyHandle) interrupt(p []byte, stop <-chan struct{}) error {
	if isStopped(stop) {
		return io.EOF
	}

	if h.tryInterrupt(p) {
		return nil
	}

	_, err := h.in.Write(p)
	return err
}

// setSize is a no-op: a child started without a PTY cannot be resized.
func (h *ptyHandle) setSize(_, _ int) error {
	return nil
}

func (h *ptyHandle) Close() error {
	if !h.closing.CompareAndSwap(false, true) {
		return nil
	}

	closed := make(chan struct{})
	go func() {
		defer close(closed)

		close(h.done)

		// Kill the command tree before closing the pipes. When no process is
		// left to hold the pipe ends open, a read that starts after CancelIoEx
		// fails immediately instead of blocking forever.
		h.killJob()

		// Closing out cancels an in-flight ReadFile (Go calls CancelIoEx for
		// pipes). A read that starts in the tiny window after cancellation but
		// before the handle is closed is not covered by it: killJob makes such
		// a read fail fast, and the timeout below covers the case when a
		// process outside the job keeps the pipe open. Close both ends
		// independently so one stuck Close does not leave the other open.
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = h.out.Close()
		}()
		go func() {
			defer wg.Done()
			_ = h.in.Close()
		}()
		wg.Wait()
	}()

	select {
	case <-closed:
	case <-time.After(closeTimeout):
		// os.File.Close is waiting for a read CancelIoEx missed. Leaking this
		// goroutine (and the kernel handles it holds) until the process exits
		// is better than hanging the terminal and the whole program.
	}

	return nil
}

// killProcessGroup is a no-op on Windows: there are no Unix process groups.
// The job object created by startCommand terminates the command tree instead.
func killProcessGroup(*os.Process) {}
