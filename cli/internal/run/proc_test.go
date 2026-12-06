package run

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is not a test: it is the agent stand-in the tests below
// start. As "parent" it starts a "child" (like a dev server), writes the
// child's PID, and either waits or exits, leaving the child running.
func TestHelperProcess(*testing.T) {
	switch os.Getenv("SENIORKIT_HELPER") {
	case "child":
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	case "parent", "parent-exits":
		child := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$") //nolint:gosec // G204: the test binary
		child.Env = append(os.Environ(), "SENIORKIT_HELPER=child")
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		_ = os.WriteFile(os.Getenv("SENIORKIT_HELPER_PID"), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		if os.Getenv("SENIORKIT_HELPER") == "parent" {
			time.Sleep(2 * time.Minute)
		}
		os.Exit(0)
	}
}

// startAgent starts the stand-in as Start starts Claude Code and returns the
// command and the PID of the process it started.
func startAgent(t *testing.T, ctx context.Context, mode string) (*exec.Cmd, int) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$") //nolint:gosec // G204: the test binary
	cmd.Env = append(os.Environ(), "SENIORKIT_HELPER="+mode, "SENIORKIT_HELPER_PID="+pidFile)
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	trackGroup(cmd)
	t.Cleanup(func() { untrackGroup(cmd) })
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		data, err := os.ReadFile(pidFile)
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
			t.Cleanup(func() {
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
			})
			return cmd, pid
		}
	}
	_ = cmd.Process.Kill()
	t.Fatal("the helper did not start its child")
	return nil, 0
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if !alive(pid) || zombie(pid) {
			return
		}
	}
	t.Errorf("process %d the agent started is still running", pid)
}

// zombie reports a process that exited but was not reaped yet, as in a
// container without an init process: it is stopped.
func zombie(pid int) bool {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	_, after, ok := strings.Cut(string(data), ") ")
	return ok && strings.HasPrefix(after, "Z")
}

// Stopping an agent stops what it started too, so no dev server keeps its
// port or memory.
func TestStopAgentStopsItsProcesses(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("process groups are best effort here")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, child := startAgent(t, ctx, "parent")
	if !alive(cmd.Process.Pid) || !alive(child) {
		t.Fatal("alive: the agent and its child must be running")
	}
	// The agent's memory is measured with everything it started.
	if use := groupUsage(ctx, []int{cmd.Process.Pid}); use != nil && use[cmd.Process.Pid].RSS == 0 {
		t.Errorf("no memory measured: %+v", use)
	} else if use == nil && runtime.GOOS == "windows" {
		t.Error("Windows must measure the agent's job")
	}
	cancel()
	_ = cmd.Wait()
	untrackGroup(cmd)
	waitGone(t, child)
	if alive(cmd.Process.Pid) {
		t.Error("the agent is still running")
	}
}

// A process the agent left running stops when the agent ends, so nothing it
// started can still write to the repository while the run merges its work.
func TestAgentEndStopsLeftovers(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("process groups are best effort here")
	}
	cmd, child := startAgent(t, context.Background(), "parent-exits")
	_ = cmd.Wait()
	untrackGroup(cmd)
	waitGone(t, child)
}

func TestAliveUnknownPID(t *testing.T) {
	if alive(0) || alive(-1) {
		t.Error("PID 0 and -1 are never an agent")
	}
	if !alive(os.Getpid()) {
		t.Error("this process is alive")
	}
}
