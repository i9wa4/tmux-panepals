package cli

import "testing"

func TestHeartbeatRouteArgsSharedForms(t *testing.T) {
	for _, args := range [][]string{
		{"--from", "owner", "--to", "coordinator"},
		{"--to", "coordinator", "--from", "owner"},
		{"--from=owner", "--to=coordinator"},
		{"--from", "other", "--to", "coordinator"},
	} {
		for _, allowConfig := range []bool{false, true} {
			got, err := parseHeartbeatRouteArgs(args, allowConfig)
			if err != nil || got.to != "coordinator" {
				t.Fatalf("args=%q allowConfig=%t: to=%q err=%v", args, allowConfig, got, err)
			}
		}
	}
	for _, args := range [][]string{
		{"--to", "coordinator"},
		{"--from", "heartbeat", "--to", "coordinator"},
		{"--from", "owner", "--to", ""},
		{"--from", "owner", "--to", "coordinator", "--to", "other"},
		{"--from", "owner", "--to", "coordinator", "--unknown"},
		{"--from", "owner", "--to", "coordinator", "extra"},
	} {
		for _, allowConfig := range []bool{false, true} {
			if _, err := parseHeartbeatRouteArgs(args, allowConfig); err == nil {
				t.Fatalf("args=%q allowConfig=%t accepted", args, allowConfig)
			}
		}
	}
}
