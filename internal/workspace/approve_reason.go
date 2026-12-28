package workspace

import (
	"fmt"
	"strings"
	"unicode"
)

// minApproveReasonChars is the shortest reason that approve accepts, measured by approveReasonLength (not in bytes; a character outside
// ASCII counts as two). The check stops an accident, not a careless reason.
const minApproveReasonChars = 12

// The forms that the refusal texts and the help show. They are forms to fill in, never samples to copy: the approve form is a placeholder
// itself (see approvePlaceholders), so a caller who copies it unchanged is refused.
const ApproveReasonForm = "<what you checked and why it is allowed>"

// approveReasonLength is the one place that decides how a reason is measured: by characters, not bytes, and a character outside ASCII
// counts as two (so that a short reason in a script with wide characters is judged like an English one). If the measure is changed again,
// only this function changes.
func approveReasonLength(s string) int {
	n := 0
	for _, r := range s {
		if r > unicode.MaxASCII {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// approvePlaceholders holds words that stand in for a reason. Words shorter
// than minApproveReasonChars are refused by length already; they are listed so
// the list reads as a whole. Matching ignores case and strips spaces, quotes,
// angle brackets and full stops at both ends.
var approvePlaceholders = map[string]bool{
	"why": true, "reason": true, "test": true, "ok": true, "yes": true, "x": true,
	"todo": true, "tbd": true, "xxx": true, "n/a": true, "none": true,
	"approve": true, "approved": true, "placeholder": true,
	"your reason": true, "your reason here": true, "reason goes here": true,
	"why this is approved": true, "approved for now": true,
	// The form that the refusal text shows, so that copying it never approves.
	"what you checked and why it is allowed": true,
	// The same kind of word in Japanese (the whole reason, after trimming). The list is short on purpose: it catches placeholders, it does
	// not judge a reason.
	"承認しました": true, "承認いたします": true, "確認しました": true, "問題ありません": true, "許可します": true, "了解しました": true,
}

// stripReasonDecoration removes spaces, quotes, angle brackets and full stops
// (also the Japanese one) from both ends of a reason, in any order, so that
// '<why>', why and 'your reason here'. compare equal.
func stripReasonDecoration(s string) string {
	return strings.Trim(s, " \t\r\n'\"`<>.。")
}

// approveReasonProblem names the first rule that a reason for an approval
// breaks, or returns "" when the reason is acceptable. It is used for approve
// only; decline keeps the plain non-empty rule.
func approveReasonProblem(reason string) string {
	trimmed := strings.TrimSpace(reason)
	if approveReasonLength(trimmed) < minApproveReasonChars {
		return fmt.Sprintf("the reason is shorter than %d (a character outside ASCII counts as two, any other as one)", minApproveReasonChars)
	}
	bare := stripReasonDecoration(trimmed)
	if bare == "" {
		return "the reason holds no words"
	}
	if messageID(bare) {
		return "the reason is only a message ID or an operation ID"
	}
	word := strings.Join(strings.Fields(strings.ToLower(bare)), " ")
	if approvePlaceholders[word] {
		return "the reason is a placeholder"
	}
	return ""
}

// ExecutionDecisionReasonProblem applies the same reason policy in the CLI
// diagnostic and the workspace decision path. An empty result permits proceeding.
func ExecutionDecisionReasonProblem(reason string, approve bool) string {
	if strings.TrimSpace(reason) == "" || len(reason) > 4096 {
		return "execution decision requires a reason of 1 to 4096 bytes"
	}
	if approve {
		return approveReasonProblem(reason)
	}
	return ""
}
