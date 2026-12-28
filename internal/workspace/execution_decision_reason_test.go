package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedExecutionRequest stores one execution request from "worker" for "peer"
// and claims it. kind is a hex character that makes the message ID, operation
// is the operation_id carried in the request body.
func seedExecutionRequest(t *testing.T, m Mail, kind, operation string) Message {
	t.Helper()
	return seedExecutionRequestAt(t, m, "m-"+strings.Repeat(kind, 32), "2026-01-01T00:00:00Z", operation)
}

// seedExecutionRequestAt is the same with an explicit message ID and creation
// time; for an ID that carries a time the two must agree.
func seedExecutionRequestAt(t *testing.T, m Mail, id, created, operation string) Message {
	t.Helper()
	raw, err := json.Marshal(ApprovalRequest{
		Version: 2, Command: "printf fixture", OperationID: operation,
		Reason: "reason fixture", CWD: t.TempDir(), Shell: "/bin/sh",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := Message{
		ID: id, From: "worker", To: "peer", Kind: "execution-request",
		NeedsReply: true, InputRequestID: inputRequestID(id), GuidanceVersion: 1,
		CreatedAt: created, Body: string(raw),
	}
	seedLegacyMessage(t, m, mailRuntime("worker"), request, false)
	claim, err := m.Claim(context.Background(), mailRuntime("peer"), "")
	if err != nil || claim == nil || claim.Message.ID != request.ID {
		t.Fatal(claim, err)
	}
	return request
}

func decisionRecordPath(m Mail, id string) string {
	return filepath.Join(m.Store.StateRoot, "repo", "agents", "peer", "executions", "decisions", id+".json")
}

func TestApproveRefusesWeakReasonsAndRecordsNothing(t *testing.T) {
	operation := "m-" + strings.Repeat("b", 32)
	requestID := "m-" + strings.Repeat("c", 32)
	for _, tc := range []struct{ name, reason string }{
		{"empty", ""},
		{"only spaces", "   \t "},
		{"eleven characters", "elevenchars"},
		{"five japanese characters", strings.Repeat("あ", 5)}, // a character outside ASCII counts as two: 10 of 12
		{"placeholder in capitals", "YOUR REASON HERE"},
		{"copied form", ApproveReasonForm},
		{"placeholder with quotes and full stop", "'Approved for now.'"},
		{"placeholder with the full stop outside the quotes", "'your reason here'."},
		{"only full stops", "............"},
		{"message ID", requestID},
		{"operation ID", operation},
		{"operation ID in quotes", "'" + operation + "'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := mailFixture(t)
			request := seedExecutionRequest(t, m, "c", operation)
			_, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, tc.reason, true)
			if err == nil || !strings.Contains(err.Error(), "Nothing was decided by this command") ||
				strings.Contains(err.Error(), "panepals approve") || strings.Contains(err.Error(), "still open") {
				t.Fatal("approve was not refused with the new text", err)
			}
			if _, statErr := os.Stat(decisionRecordPath(m, request.ID)); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatal("a refusal left a decision record", statErr)
			}
			if _, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, "exact reviewed source", true); err != nil {
				t.Fatal("the request was not decidable after a refusal", err)
			}
		})
	}
	assertJapanesePlaceholdersRefused(t)
}

// The Japanese placeholders are refused as the whole reason, with or without the final full stop. A bare 許可します is refused by its length
// (5 characters count 10), the others by the list; the test asks only that each is refused and that nothing is recorded. It is a helper of
// the test above, not a test of its own, so the number of test functions does not change.
func assertJapanesePlaceholdersRefused(t *testing.T) {
	t.Helper()
	m := mailFixture(t)
	request := seedExecutionRequest(t, m, "c", "m-"+strings.Repeat("b", 32))
	for _, phrase := range []string{"承認しました", "承認いたします", "確認しました", "問題ありません", "許可します", "了解しました"} {
		for _, reason := range []string{phrase, phrase + "。", " " + phrase + ". "} {
			if _, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, reason, true); err == nil ||
				!strings.Contains(err.Error(), "Nothing was decided by this command") {
				t.Fatal("a Japanese placeholder was not refused with the new text:", reason, err)
			}
		}
	}
	if _, statErr := os.Stat(decisionRecordPath(m, request.ID)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("a refusal left a decision record", statErr)
	}
}

func TestApproveAcceptsTwelveCharactersOfAnyLanguage(t *testing.T) {
	// The ID rule matches only a reason that IS an ID, never a real reason that
	// holds one.
	sentence := "checked request m-" + strings.Repeat("c", 32) + " and commit 30defbcbce825fb1c7cfe6948a5beba13ea4ee59 against the source"
	// A character outside ASCII counts as two: six of them are 12. These real reasons are accepted, and so is one that holds a placeholder phrase.
	japanese := []string{strings.Repeat("あ", 6), "差分を確認済み", "読み取り専用のコマンド", "テスト実行を承認します", "差分を確認しました。2ファイルのみ"}
	for _, reason := range append([]string{"twelve chars", "exact reviewed source", sentence, "Checked the exact command, cwd and shell"}, japanese...) {
		m := mailFixture(t)
		request := seedExecutionRequest(t, m, "c", "m-"+strings.Repeat("b", 32))
		if _, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, reason, true); err != nil {
			t.Fatal(reason, err)
		}
	}
}

func TestDeclineKeepsItsRuleAndNeverGetsHarder(t *testing.T) {
	operation := "m-" + strings.Repeat("b", 32)
	for _, reason := range []string{"ok", "x", "<why>", operation} {
		m := mailFixture(t)
		request := seedExecutionRequest(t, m, "c", operation)
		if _, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, reason, false); err != nil {
			t.Fatal("decline refused a short reason", reason, err)
		}
	}
	m := mailFixture(t)
	request := seedExecutionRequest(t, m, "c", operation)
	_, err := m.DecideExecution(context.Background(), mailRuntime("peer"), request.ID, "  ", false)
	if err == nil || !strings.Contains(err.Error(), "execution decision requires a reason of 1 to 4096 bytes") ||
		!strings.Contains(err.Error(), "Nothing was decided by this command") ||
		strings.Contains(err.Error(), "panepals decline") {
		t.Fatal("empty decline reason text", err)
	}
}

func TestOperationIDInPlaceOfMessageIDNamesTheRequest(t *testing.T) {
	operation := "m-" + strings.Repeat("b", 32)
	m := mailFixture(t)
	request := seedExecutionRequest(t, m, "c", operation)
	if _, err := m.ReplySources(context.Background(), mailRuntime("peer"), []string{operation}); !errors.Is(err, errReplySourceNotClaimed) {
		t.Fatal("ordinary reply lookup changed", err)
	}
	got, wrongKind, err := m.ExecutionDecisionSource(context.Background(), mailRuntime("peer"), operation)
	if err != nil || !wrongKind || got.ID != request.ID {
		t.Fatal("typed lookup did not resolve operation ID", got.ID, wrongKind, err)
	}
	if _, err := m.DecideExecution(context.Background(), mailRuntime("peer"), operation, "exact reviewed source", true); err == nil {
		t.Fatal("workspace decision accepted an operation ID")
	}
	if _, err := os.Stat(decisionRecordPath(m, request.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("lookup or refusal wrote a decision", err)
	}
}

// A timestamped operation must resolve only inside the bounded window.
func TestOperationIDLookupUsesTheTimeWindow(t *testing.T) {
	operation := "m-20260102T030400.000000000Z-OpIdAa"
	inside := "m-20260102T030405.000000000Z-InSide"
	outside := "m-20260102T060405.000000000Z-OutSid"
	m := mailFixture(t)
	seedExecutionRequestAt(t, m, outside, "2026-01-02T06:04:05Z", operation)
	if _, _, err := m.ExecutionDecisionSource(context.Background(), mailRuntime("peer"), operation); !errors.Is(err, errReplySourceNotClaimed) {
		t.Fatal("request outside the window was named", err)
	}
	seedExecutionRequestAt(t, m, inside, "2026-01-02T03:04:05Z", operation)
	got, wrongKind, err := m.ExecutionDecisionSource(context.Background(), mailRuntime("peer"), operation)
	if err != nil || !wrongKind || got.ID != inside {
		t.Fatal("request inside the window was not named", got.ID, err)
	}
}

func TestUnknownIDKeepsTheOldErrorAndTwoMatchesNameNothing(t *testing.T) {
	operation := "m-" + strings.Repeat("b", 32)
	m := mailFixture(t)
	seedExecutionRequest(t, m, "c", operation)
	if _, _, err := m.ExecutionDecisionSource(context.Background(), mailRuntime("peer"), "m-"+strings.Repeat("d", 32)); !errors.Is(err, errReplySourceNotClaimed) {
		t.Fatal("unknown ID changed its error", err)
	}
	seedExecutionRequest(t, m, "e", operation)
	if _, _, err := m.ExecutionDecisionSource(context.Background(), mailRuntime("peer"), operation); !errors.Is(err, errReplySourceNotClaimed) {
		t.Fatal("two requests with one operation ID must name neither", err)
	}
}
