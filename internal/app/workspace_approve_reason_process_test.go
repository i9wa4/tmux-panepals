package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

const reviewedApprovalReason = "reviewed exact source/cwd/shell"

type approvalWaitOutput struct {
	buffer   bytes.Buffer
	ready    chan struct{}
	signaled bool
}

func (w *approvalWaitOutput) Write(p []byte) (int, error) {
	n, err := w.buffer.Write(p)
	if !w.signaled && bytes.Contains(w.buffer.Bytes(), []byte("Waiting for execution approval")) {
		close(w.ready)
		w.signaled = true
	}
	return n, err
}

func TestApproveRefusalLeavesTheWaitingRequestDecidable(t *testing.T) {
	f := newPublicApprovalFixture(t)
	skillDir := filepath.Join(filepath.Dir(f.config), "skills", "review")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatal(err)
	}
	metadata := "---\nname: review\ndescription: approval fixture\n---\nReview the complete request.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(metadata), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	header := "---\nskill_path: skills\nrole_skills: {peer: [review]}\n---\n"
	if err := os.WriteFile(f.config, append([]byte(header), cfg...), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	marker := filepath.Join(f.home, "executed")
	cmd := f.execution(ctx, "printf x >> '"+marker+"'")
	stderr := approvalWaitOutput{ready: make(chan struct{})}
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-stderr.ready:
	case err := <-done:
		t.Fatal("execution exited before reaching its approval wait", err, stderr.buffer.String())
	case <-time.After(8 * time.Second):
		t.Fatal("execution did not reach its approval wait")
	}
	req := f.waitRequest()
	operation := approvalFixtureOperation(t, req)
	claim, err := f.run(f.peer, "", "pop")
	if err != nil || !claim.Success || claim.MessageID != req.ID || claim.NextSkill != "review" || claim.MarkdownPath != nil {
		t.Fatal("request was not staged", claim, err)
	}

	assertPending := func() {
		t.Helper()
		select {
		case err := <-done:
			t.Fatal("refusal ended the waiter", err, stderr.buffer.String())
		default:
		}
		audit := approvalFixtureAudit(t, f, operation)
		if audit.Status != "reserved" || audit.Executed == nil || *audit.Executed || audit.ReplyID != "" {
			t.Fatal("refusal changed the waiter audit", audit)
		}
		assertNoPublicApprovalSent(t, f, "peer")
		if _, err := os.Stat(filepath.Join(f.box("peer", "executions"), "decisions")); !os.IsNotExist(err) {
			t.Fatal("refusal wrote a decision", err)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("refusal produced an execution marker", err)
		}
	}
	refuse := func(to, reason, expectedTarget string, diagnostics ...string) {
		t.Helper()
		assertPending()
		args := []string{"approve", "--to", to, "--reason", reason}
		result, err := f.run(f.peer, "", args...)
		if err == nil || result.Success || !strings.Contains(result.Reason, "Nothing was decided by this command") {
			t.Fatal("expected refusal", result, err)
		}
		for _, want := range diagnostics {
			if !strings.Contains(result.Reason, want) {
				t.Fatalf("missing %q in %s", want, result.Reason)
			}
		}
		if expectedTarget == "" && (result.MarkdownPath != nil || strings.Contains(result.Reason, req.ID+".md")) {
			t.Fatal("refusal revealed an archive path", result)
		}
		var rejectedTarget string
		if to == operation {
			rejectedTarget = operation
		}
		assertDecisionTargets(t, result.Reason, expectedTarget, rejectedTarget)
		assertPending()
	}

	refuse(req.ID, reviewedApprovalReason, "", "request archive is not ready", "skill load "+req.ID)
	refuse(req.ID, "", "", "1 to 4096 bytes", "skill load "+req.ID)
	refuse(operation, reviewedApprovalReason, "", "operation ID", "skill load "+req.ID)
	if _, err := os.Stat(filepath.Join(f.stateRoot(), "work", "skill-loads")); !os.IsNotExist(err) {
		t.Fatal("claim or refusal created Skill load state", err)
	}
	loaded, err := f.child(ctx, f.peer, "skill", "load", req.ID).Output()
	archive := filepath.Join(f.box("peer", "read"), req.ID+".md")
	if err != nil || !bytes.Contains(loaded, []byte(archive)) || readProtocolArchive(t, archive).ID != req.ID {
		t.Fatal("load did not release the request archive", string(loaded), err)
	}

	refuse(req.ID, "", req.ID, "1 to 4096 bytes")
	refuse(req.ID, "x", req.ID, "shorter than 12")
	refuse(req.ID, "YOUR REASON HERE", req.ID, "placeholder")
	refuse(req.ID, req.ID, req.ID, "reason is only a message ID")
	refuse(operation, reviewedApprovalReason, req.ID, "operation ID")
	refuse(operation, "x", req.ID, "shorter than 12", "operation ID")
	refuse("m-"+strings.Repeat("f", 32), "x", "", "shorter than 12", "read the complete archive")

	decision, err := f.decide(req, true)
	if err != nil || !decision.Success {
		t.Fatal("normal reason was not accepted", decision, err)
	}
	if err := <-done; err != nil || ctx.Err() != nil {
		t.Fatal("requester did not receive the decision", err, stderr.buffer.String())
	}
	result := decodeExecutionOutput(t, stderr.buffer.Bytes())
	audit := approvalFixtureAudit(t, f, operation)
	marks, err := os.ReadFile(marker)
	if err != nil || string(marks) != "x" || result.Executed == nil || !*result.Executed ||
		audit.Status != "executed" || audit.RequestID != req.ID || audit.ReplyID == "" {
		t.Fatal("approved request did not execute exactly once", string(marks), result, audit, err)
	}
	assertOneApprovalFixtureDecision(t, f, req.ID, audit.ReplyID, operation, "approved")
}

func TestDeclineWithShortReasonStillWorks(t *testing.T) {
	f := newPublicApprovalFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	marker := filepath.Join(f.home, "executed")
	cmd := f.execution(ctx, "printf x >> '"+marker+"'")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	req := f.waitRequest()
	operation := approvalFixtureOperation(t, req)
	f.claimRequest(req)
	decision, err := f.run(f.peer, "", "decline", "--to", req.ID, "--reason", "no")
	if err != nil || !decision.Success {
		t.Fatal("short decline refused", decision, err)
	}
	waitErr := cmd.Wait()
	result := decodeExecutionOutput(t, stderr.Bytes())
	audit := approvalFixtureAudit(t, f, operation)
	if waitErr == nil || ctx.Err() != nil || result.Executed == nil || *result.Executed ||
		audit.Status != "rejected" || audit.RequestID != req.ID || audit.ReplyID == "" {
		t.Fatal("decline did not settle this waiter without dispatch", waitErr, result, audit)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("declined command produced a marker", err)
	}
	assertOneApprovalFixtureDecision(t, f, req.ID, audit.ReplyID, operation, "rejected")
}

func approvalFixtureOperation(t *testing.T, req workspace.Message) string {
	t.Helper()
	var payload workspace.ApprovalRequest
	if json.Unmarshal([]byte(req.Body), &payload) != nil || payload.OperationID == "" || payload.OperationID == req.ID {
		t.Fatal("request lacks a distinct operation ID")
	}
	return payload.OperationID
}

func approvalFixtureAudit(t *testing.T, f *publicApprovalFixture, operation string) workspace.ExecutionResult {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.box("worker", "executions"), operation+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var audit workspace.ExecutionResult
	if err := json.Unmarshal(raw, &audit); err != nil || audit.OperationID != operation {
		t.Fatal("operation audit mismatch", err)
	}
	return audit
}

func assertOneApprovalFixtureDecision(t *testing.T, f *publicApprovalFixture, id, replyID, operation, outcome string) {
	t.Helper()
	dir := filepath.Join(f.box("peer", "executions"), "decisions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var records []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() == "by-message" {
			continue
		}
		records = append(records, entry.Name())
	}
	t.Log("decision reservation entries", entries)
	if len(records) != 1 || records[0] != id+".json" {
		t.Fatal("expected one exact decision reservation", entries)
	}
	var reservation struct {
		MessageID string                     `json:"message_id"`
		Decision  workspace.ApprovalDecision `json:"decision"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, records[0]))
	if err != nil || json.Unmarshal(raw, &reservation) != nil || reservation.MessageID != replyID ||
		reservation.Decision.OperationID != operation || reservation.Decision.Decision != outcome {
		t.Fatal("request-keyed decision does not match the waiter", reservation, err)
	}
	indexDir := filepath.Join(dir, "by-message")
	indexes, err := os.ReadDir(indexDir)
	if err != nil || len(indexes) != 1 || indexes[0].IsDir() || indexes[0].Name() != replyID+".json" {
		t.Fatal("expected one outgoing decision index", indexes, err)
	}
	var index struct {
		RequestID string `json:"request_id"`
	}
	raw, err = os.ReadFile(filepath.Join(indexDir, indexes[0].Name()))
	if err != nil || json.Unmarshal(raw, &index) != nil || index.RequestID != id {
		t.Fatal("outgoing decision index does not match the request", index, err)
	}
}

func assertDecisionTargets(t *testing.T, diagnostic, expected, rejected string) {
	t.Helper()
	prompt := regexp.MustCompile(`panepals (?:approve|decline) --to ([^\s]+)[^\r\n]*`)
	matches := prompt.FindAllStringSubmatch(diagnostic, -1)
	count := strings.Count(diagnostic, "panepals approve ") + strings.Count(diagnostic, "panepals decline ")
	if len(matches) != count || (expected == "" && count != 0) || (expected != "" && count == 0) {
		t.Fatal("missing, unexpected or malformed decision suggestion", diagnostic)
	}
	for _, match := range matches {
		if strings.Contains(match[0], "--config") {
			t.Fatal("suggestion includes an obsolete configuration override", diagnostic)
		}
		if match[1] != expected || (rejected != "" && strings.Contains(match[0], rejected)) {
			t.Fatal("suggestion includes an unverified ID", diagnostic)
		}
	}
}
