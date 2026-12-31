package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

const HeartbeatCommandWorkerEnv = "PANEPALS_HEARTBEAT_COMMAND_WORKER"

type heartbeatCommandStatus struct {
	Started bool
	Exit    int
}

// RunHeartbeatCommandWorker runs one command with no arguments. The
// supervisor stays in its own group until the collector tears it down.
func RunHeartbeatCommandWorker(executable string) error {
	status := os.NewFile(3, "heartbeat-command-status")
	if status == nil {
		return errors.New("missing private heartbeat command status pipe")
	}
	defer func() { _ = status.Close() }()
	mode, err := status.Stat()
	owner, ownerErr := os.Stdin.Stat()
	group, groupErr := syscall.Getpgid(0)
	if err != nil || ownerErr != nil || groupErr != nil || group != os.Getpid() ||
		mode.Mode()&os.ModeNamedPipe == 0 || owner.Mode()&os.ModeNamedPipe == 0 {
		return errors.New("invalid private heartbeat command handoff")
	}
	syscall.CloseOnExec(3)
	ownerClosed := make(chan struct{})
	go func() {
		defer close(ownerClosed)
		_, _ = io.Copy(io.Discard, os.Stdin)
		// The worker is still its own group leader. An abandoned collector
		// must not leave this command's group running.
		_ = syscall.Kill(-group, syscall.SIGKILL)
	}()
	result := heartbeatCommandStatus{Exit: -1}
	if path, err := trustedHeartbeatPath(executable, false); err == nil &&
		path == executable && verifiedHeartbeatExecutable(path, true) {
		child := exec.Command(path)
		child.Env = HeartbeatWorkerEnvironment()
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if child.Start() == nil {
			result.Started = true
			_ = child.Wait()
			if child.ProcessState != nil {
				result.Exit = child.ProcessState.ExitCode()
			}
		}
	}
	_ = json.NewEncoder(status).Encode(result)
	_ = status.Close()
	<-ownerClosed
	return nil
}

func runHeartbeatCommand(ctx context.Context, executable, directory string, env []string, timeout time.Duration) (string, string) {
	const launchFailure = "Failed: could not start executable."
	workerPath, err := os.Executable()
	if err != nil {
		return "", launchFailure
	}
	var read, write [4]*os.File
	for i := range read {
		r, w, err := os.Pipe()
		if err != nil {
			return "", launchFailure
		}
		read[i], write[i] = r, w
		defer func() { _ = r.Close(); _ = w.Close() }()
	}
	const (
		statusPipe = iota
		ownerPipe
		stdoutPipe
		stderrPipe
	)
	worker := exec.Command(workerPath, "adapter", "slack", executable)
	worker.Env = env
	worker.Env = append(worker.Env, HeartbeatCommandWorkerEnv+"=1")
	worker.Dir = directory
	worker.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	worker.ExtraFiles = []*os.File{write[statusPipe]}
	worker.Stdin = read[ownerPipe]
	worker.Stdout, worker.Stderr = write[stdoutPipe], write[stderrPipe]
	call, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if call.Err() != nil || worker.Start() != nil {
		return "", launchFailure
	}
	_ = read[ownerPipe].Close()
	_ = write[statusPipe].Close()
	_ = write[stdoutPipe].Close()
	_ = write[stderrPipe].Close()

	var overflow atomic.Bool
	stdout := &heartbeatStream{cancel: cancel, overflow: &overflow}
	stderr := &heartbeatStream{cancel: cancel, overflow: &overflow}
	streamsDone := make(chan error, 2)
	go func() { _, err := io.Copy(stdout, read[stdoutPipe]); streamsDone <- err }()
	go func() { _, err := io.Copy(stderr, read[stderrPipe]); streamsDone <- err }()
	results := make(chan heartbeatCommandStatus, 1)
	go func() {
		result := heartbeatCommandStatus{Exit: -1}
		if json.NewDecoder(io.LimitReader(read[statusPipe], 256)).Decode(&result) != nil {
			result = heartbeatCommandStatus{Exit: -1}
		}
		results <- result
	}()
	var result heartbeatCommandStatus
	select {
	case result = <-results:
	case <-call.Done():
	}

	// Nobody has waited on the supervisor yet. Its allocated PID still
	// identifies our process group even if the supervisor exited unexpectedly.
	killErr := syscall.Kill(-worker.Process.Pid, syscall.SIGKILL)
	_ = write[ownerPipe].Close()
	_ = read[statusPipe].Close()
	deadline := time.Now().Add(time.Second)
	_ = read[stdoutPipe].SetReadDeadline(deadline)
	_ = read[stderrPipe].SetReadDeadline(deadline)
	if killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
		_ = worker.Process.Kill()
	}
	_ = worker.Wait()
	streamErr := errors.Join(<-streamsDone, <-streamsDone)

	switch {
	case overflow.Load():
		return "", "Failed: stream limit exceeded; output was truncated."
	case errors.Is(call.Err(), context.DeadlineExceeded):
		return "", "Failed: command timed out."
	case call.Err() != nil || (killErr != nil && !errors.Is(killErr, syscall.ESRCH)):
		return "", "Failed: command did not complete."
	case streamErr != nil:
		return "", "Failed: subprocess kept an output stream open."
	case !result.Started:
		return "", launchFailure
	case result.Exit < 0:
		return "", "Failed: command did not complete."
	case result.Exit != 0:
		return "", fmt.Sprintf("Failed: exit status %d.", result.Exit)
	case !utf8.Valid(stdout.buffer.Bytes()) || bytes.IndexByte(stdout.buffer.Bytes(), 0) >= 0:
		return "", "Failed: stdout is not valid UTF-8 text."
	default:
		return stdout.buffer.String(), ""
	}
}
