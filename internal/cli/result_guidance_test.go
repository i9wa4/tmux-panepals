package cli

import (
	"strings"
	"testing"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func resultCount(n int) *int { return &n }

func TestResultGuidance(t *testing.T) {
	zero, one, two := resultCount(0), resultCount(1), resultCount(2)
	cases := []struct {
		name, operation, existing string
		self                      workspace.NodeStatus
		success, claimed, pending bool
		want, absent              []string
	}{
		{
			"claimed POP and next unread", "pop", "Read this exact archive through EOF.",
			workspace.NodeStatus{UnreadCount: two, InboundCount: one, OutboundCount: one},
			true, true, false,
			[]string{"Read this exact archive through EOF. Remaining unread messages after this POP: 2", "Received requests lack exact reply references", "approve or decline"},
			[]string{"Sent requests lack exact reply references"},
		},
		{
			"empty POP despite positive observation", "pop", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: one},
			true, false, false,
			[]string{"Received requests lack exact reply references"},
			[]string{"panepals pop"},
		},
		{
			"failed POP despite positive observation", "pop", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: one},
			false, false, false,
			[]string{"Received requests lack exact reply references"},
			[]string{"panepals pop"},
		},
		{
			"empty POP without obligations", "pop", "",
			workspace.NodeStatus{UnreadCount: zero, InboundCount: zero, OutboundCount: one},
			true, false, false,
			nil,
			[]string{"panepals pop", "Received requests lack exact reply references", "Sent requests lack exact reply references"},
		},
		{
			"send with own unread", "mail", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: zero, OutboundCount: one},
			true, false, false,
			[]string{"Run `panepals pop`", "read its complete archive through EOF"},
			[]string{"Sent requests lack exact reply references"},
		},
		{
			"exact reply leaves own unread", "mail", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: zero, OutboundCount: zero},
			true, false, false,
			[]string{"Run `panepals pop`"},
			[]string{"Received requests lack exact reply references"},
		},
		{
			"typed decision with claimed pending work", "mail", "",
			workspace.NodeStatus{UnreadCount: zero, InboundCount: one, OutboundCount: one},
			true, false, false,
			[]string{"Received requests lack exact reply references", "Answers sent separately", "approve or decline for typed requests", "Keep long-running work pending"},
			[]string{"Sent requests lack exact reply references", "Run `panepals pop`"},
		},
		{
			"outbound only", "execute", "",
			workspace.NodeStatus{UnreadCount: zero, InboundCount: zero, OutboundCount: one},
			true, false, false,
			[]string{"Sent requests lack exact reply references", "A separate answer may already exist", "Wait for a genuine reply"},
			[]string{"Run `panepals pop`", "Received requests lack exact reply references"},
		},
		{
			"zero obligations", "mail", "",
			workspace.NodeStatus{UnreadCount: zero, InboundCount: zero, OutboundCount: zero},
			true, false, false,
			nil,
			[]string{"pop", "wait", "all clear"},
		},
		{
			"unknown counts", "mail", "",
			workspace.NodeStatus{Reason: "summary unavailable"},
			true, false, false,
			nil,
			[]string{"pop", "wait", "all clear"},
		},
		{
			"unknown inbound prevents wait", "mail", "",
			workspace.NodeStatus{UnreadCount: zero, OutboundCount: one},
			true, false, false,
			nil,
			[]string{"Sent requests lack exact reply references"},
		},
		{
			"uncertain send still permits own mail", "mail", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: zero, OutboundCount: one},
			false, false, false,
			[]string{"Run `panepals pop`"},
			[]string{"resend", "retry delivery"},
		},
		{
			"external partial and pending", "channel-sync", "",
			workspace.NodeStatus{UnreadCount: one, InboundCount: one, OutboundCount: one},
			false, false, true,
			[]string{"Run `panepals pop`", "External decisions are pending in channel.pending"},
			[]string{"Sent requests lack exact reply references", "retry"},
		},
		{
			"external pending outbound only", "channel-sync", "",
			workspace.NodeStatus{UnreadCount: zero, InboundCount: zero, OutboundCount: one},
			true, false, true,
			[]string{"External decisions are pending in channel.pending"},
			[]string{"Sent requests lack exact reply references"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resultGuidance(tc.self, tc.operation, tc.success, tc.claimed, tc.existing, tc.pending, false)
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("guidance %q lacks %q", got, want)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(got, absent) {
					t.Errorf("guidance %q unexpectedly contains %q", got, absent)
				}
			}
		})
	}
}
