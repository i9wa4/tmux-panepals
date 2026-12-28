package workspace

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/messageid"
)

const (
	// maxOperationIDNames bounds how many directory entries are listed; names
	// are only compared as text, so the bound is generous.
	maxOperationIDNames = 200000
	// operationIDWindow is how far from the operation ID's own time a request's
	// message ID may lie. The operation ID is made by the requesting command
	// moments before it sends the request, so a narrow window finds the request
	// and keeps the number of archives that are read small.
	operationIDWindow = time.Hour
	// maxOperationIDReads bounds the archives that are opened (each with its claim file: at most about 1,025 files and the folder).
	maxOperationIDReads = 512
)

// executionRequestByOperationID finds the claimed execution request of this
// caller whose parsed operation_id field equals id. It runs only after id was
// not found as a message ID, never writes, and opens only archives of the same
// kind of ID as the operation ID: when it has a time, only archives whose message
// ID was made within an hour of it; when it has none, only archives without one
// (at most 512 archives are opened, each with its claim file; then it gives up). It skips every file it cannot read or
// that is not an execution request for this caller, and reports no match when
// two requests carry the same operation_id.
func executionRequestByOperationID(read *os.Root, role, id string) (string, bool) {
	at, timed := messageid.Timestamp(id)
	dir, err := read.Open(".")
	if err != nil {
		return "", false
	}
	entries, readErr := dir.ReadDir(maxOperationIDNames + 1)
	_ = dir.Close()
	if (readErr != nil && !errors.Is(readErr, io.EOF)) || len(entries) > maxOperationIDNames {
		return "", false
	}
	found, reads := "", 0
	for _, entry := range entries {
		base, ok := strings.CutSuffix(entry.Name(), ".md")
		if !ok || !messageID(base) {
			continue
		}
		stamp, has := messageid.Timestamp(base)
		if has != timed {
			// An operation ID with a time never belongs to a request without
			// one, and the other way round.
			continue
		}
		if has && (stamp.Before(at.Add(-operationIDWindow)) || stamp.After(at.Add(operationIDWindow))) {
			continue
		}
		if reads++; reads > maxOperationIDReads {
			return "", false
		}
		msg, err := readMessage(read, entry.Name())
		if err != nil || msg.To != role || msg.Kind != "execution-request" || msg.ID != base {
			continue
		}
		var receipt ClaimReceipt
		if readJSON(read, base+".pop.json", &receipt) != nil || receipt.Version != 1 || receipt.ID != base || receipt.Role != role {
			continue
		}
		request, err := decodeExecutionRequest(msg)
		if err != nil || request.OperationID != id {
			continue
		}
		if found != "" {
			return "", false
		}
		found = base
	}
	return found, found != ""
}

// ExecutionDecisionSource resolves only this caller's claimed execution request.
// A matching operation ID is returned for guidance only; deciding still requires
// the exact message ID and revalidation under the mutation lock.
func (m Mail) ExecutionDecisionSource(ctx context.Context, rt Runtime, id string) (Message, bool, error) {
	var source Message
	fromOperation := false
	err := retryNoticeAdmission(ctx, func() error {
		return m.Store.withView(ctx, rt, func(ws *os.Root, s Snapshot) error {
			role := s.Caller.Role
			sources, err := claimedReplySources(ws, role, []string{id})
			resolved := id
			if errors.Is(err, errReplySourceNotClaimed) {
				read, openErr := openOwnBox(ws, role, "read")
				if openErr != nil {
					return err
				}
				match, ok := executionRequestByOperationID(read, role, id)
				_ = read.Close()
				if !ok {
					return err
				}
				resolved = match
				sources, err = claimedReplySources(ws, role, []string{resolved})
			}
			if err != nil {
				return err
			}
			msg := sources[0]
			request, err := decodeExecutionRequest(msg)
			if err != nil {
				return err
			}
			if msg.ID != resolved || msg.FromSession != "" || msg.ToSession != "" ||
				(resolved != id && request.OperationID != id) {
				return errReplySourceNotClaimed
			}
			source = msg
			fromOperation = resolved != id
			return nil
		})
	})
	return source, fromOperation, err
}
