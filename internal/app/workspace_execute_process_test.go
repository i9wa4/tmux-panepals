package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Run the real public main in a child process so its ExitCode forwarding and
// stdout/stderr contract are observed across an OS process boundary.
func TestIssue937PublicCLIChild(t *testing.T) {
	raw := os.Getenv("POSTMAN_TEST_PUBLIC_ARGS")
	if raw == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatal(err)
	}
	os.Args = append([]string{"postman"}, args...)
	Main()
	os.Exit(0)
}

func TestWorkspaceExecuteUnknownResultIdentifiesItsAudit(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.writeConfig(false)
	marker := filepath.Join(f.home, "started")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := f.execution(ctx, "printf started > "+marker+"; sleep 30; printf unexpected")
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("command did not reach its start marker")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil || ctx.Err() != nil {
		t.Fatal("interrupted execution did not terminate", err, ctx.Err())
	}
	result := decodeExecutionOutput(t, diagnostic.Bytes())
	if result.Success || result.Executed != nil || result.ExitCode != nil || !strings.HasPrefix(result.RecoveryOperationID, "m-") || out.Len() != 0 {
		t.Fatal(result, out.String(), diagnostic.String())
	}
	if result.OperationID != result.RecoveryOperationID {
		t.Fatal("operation IDs differ for the same uncertain execution", result)
	}
	assertExecutionFieldsOmitted(t, diagnostic.Bytes(), "request_id")
	path := filepath.Join(f.stateRoot(), "work", "agents", "worker", "executions", result.RecoveryOperationID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("returned recovery identity has no audit", err)
	}
	var audit struct {
		OperationID string `json:"operation_id"`
		Executed    *bool  `json:"executed"`
		Status      string `json:"status"`
	}
	if json.Unmarshal(raw, &audit) != nil || audit.OperationID != result.RecoveryOperationID || audit.Executed != nil || audit.Status != "cancelled" {
		t.Fatal("recovery identity did not locate this exact uncertain invocation", string(raw))
	}
}

func TestWorkspaceExecuteHeredocProcessPreservesExitAndStreams(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.writeConfig(false)
	// Historical approval-looking records cannot authorize or affect a fresh run.
	legacy := filepath.Join(f.stateHome, "legacy", "approved.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"decision":"approved","command":"old"}`)
	if err := os.WriteFile(legacy, original, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := f.execution(ctx, "printf protocol-output; printf diagnostic >&2; exit 7")
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	assertExit(t, err, 7)
	result := decodeExecutionOutput(t, diagnostic.Bytes())
	if out.String() != "protocol-output" || !bytes.HasPrefix(diagnostic.Bytes(), []byte("diagnostic\n{")) || result.Success || result.Executed == nil || !*result.Executed || result.ExitCode == nil || *result.ExitCode != 7 || result.Approval != nil {
		t.Fatal(result, out.String(), diagnostic.String())
	}
	if !strings.HasPrefix(result.OperationID, "m-") {
		t.Fatal("advisory execution lost its operation ID", result)
	}
	assertExecutionFieldsOmitted(t, diagnostic.Bytes(), "request_id", "recovery_operation_id")
	raw, err := os.ReadFile(legacy)
	if err != nil || !bytes.Equal(raw, original) {
		t.Fatal("historical approval changed", err)
	}
}

func TestWorkspaceExecuteHeredocOmitsUnavailableCorrelation(t *testing.T) {
	f := newPublicApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "execute-heredoc", "--reason", " ")
	cmd.Stdin = strings.NewReader("true")
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	if err := cmd.Run(); err == nil || ctx.Err() != nil {
		t.Fatal("blank reason was not rejected", err, diagnostic.String())
	}
	result := decodeExecutionOutput(t, diagnostic.Bytes())
	if result.Success || result.Executed == nil || *result.Executed {
		t.Fatal("invalid execution result", result)
	}
	assertExecutionFieldsOmitted(t, diagnostic.Bytes(), "operation_id", "request_id", "recovery_operation_id")
}

func assertExecutionFieldsOmitted(t *testing.T, raw []byte, names ...string) {
	t.Helper()
	raw = bytes.TrimSuffix(raw, []byte{'\n'})
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw[bytes.LastIndexByte(raw, '\n')+1:], &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if _, found := fields[name]; found {
			t.Fatalf("unexpected %s in final execution result: %s", name, raw)
		}
	}
}
