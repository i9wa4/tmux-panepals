package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestGraphOutputEscapesLabels(t *testing.T) {
	var b bytes.Buffer
	s := workspace.ServerStatus{AsOf: "old", Sessions: []workspace.StatusSession{{ID: "$1", Name: "x\"]\nclick n0"}}, Graph: &workspace.StatusGraph{
		ClassDefs: []string{"classDef team fill:#abc"},
		Nodes:     []workspace.GraphNode{{Session: "$1", Role: "role", Classes: []string{"team"}, Reason: "new pane"}},
	}}
	s.Sessions[0].Windows = []workspace.StatusWindow{{Panes: []workspace.StatusPane{{ID: "%12", RoleOption: "role"}, {ID: "%13", Title: "shell"}}}}
	s.Graph.Nodes[0].Pane = "%12"
	s.Graph.Nodes = append(s.Graph.Nodes, workspace.GraphNode{Role: "owner", Session: "$1"})
	s.Graph.Links = []workspace.GraphLink{{From: 0, To: 1}}
	if err := writeStatusGraph(&b, s, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"graph LR", "coverage partial", "as_of old", "classDef team fill:#abc", "class p12 team", "? %12 role ?"} {
		if !strings.Contains(b.String(), want) || strings.Contains(b.String(), "\nclick") || strings.Contains(b.String(), "owner") || strings.Contains(b.String(), "%13") {
			t.Fatal(b.String())
		}
	}
}

func TestStatusGraphCLI(t *testing.T) {
	if os.Getenv("PANEPALS_TEST_GRAPH_CHILD") == "1" {
		result := Dispatch("get-status", os.Args[3:], Handlers{GetSessionStatus: RunWorkspaceGetStatus, GetStatusGraph: RunWorkspaceGetStatusGraph, GetStatusOneline: RunWorkspaceGetStatusOneline, RefreshStatus: RunWorkspaceRefreshStatus})
		if result.Err != nil {
			fmt.Fprintln(os.Stderr, result.Err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	home := t.TempDir()
	socket := filepath.Join(home, "absent")
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", home)
	t.Setenv("TMUX", socket+",123,0")
	t.Setenv("PANEPALS_TEST_GRAPH_CHILD", "1")
	run := func(args, output string, fail, diagnostic bool) {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestStatusGraphCLI$", "--"}, strings.Fields(args)...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if (err != nil) != fail || (stderr.Len() != 0) != diagnostic || !strings.HasPrefix(string(stdout), output) || output == "" && len(stdout) != 0 {
			t.Fatalf("%s: %s / %s / %v", args, stdout, stderr.String(), err)
		}
	}
	run("--graph --oneline", "", true, true)
	run("--oneline --graph", "", true, true)
	run("--refresh --refresh --graph", "", true, true)
	run("--refresh --graph", "", true, true)
	run("--oneline --refresh", "?\n", true, true)
	run("--refresh", "{", true, true)
	dir := filepath.Join(home, "panepals", "%status", fmt.Sprintf("%x", sha256.Sum256([]byte(socket))))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const stamp = "2020-01-01T00:00:00Z"
	s := workspace.ServerStatus{Version: 1, StartedAt: stamp, AsOf: stamp, Server: workspace.StatusServer{Socket: socket, CanonicalSocket: socket, PID: 123, Incarnation: "123:1:2:3:4"}, Coverage: workspace.StatusCoverage{Complete: true}, Sessions: []workspace.StatusSession{{ID: "$9", Windows: []workspace.StatusWindow{}}}, Graph: &workspace.StatusGraph{}}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "status.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	run("--graph", "graph LR\n", false, false)
	run("--oneline", "[9]\n", false, false)
	run("--refresh --oneline", "[9]\n", true, true)
	run("--graph --refresh", "graph LR\n", true, true)
	s.Coverage = workspace.StatusCoverage{Enumerated: 1, Unavailable: 1, Reason: "missing capture"}
	s.Sessions[0].Windows = []workspace.StatusWindow{{ID: "@1", Panes: []workspace.StatusPane{{ID: "%1", PID: "123"}}}}
	raw, err = json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "status.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	run("--graph", "graph LR\n    %% as_of "+stamp+" / coverage partial", false, false)
	run("--oneline", "[9]\n", false, true)
}

func TestGraphAgeAndMail(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		age  time.Duration
		want string
	}{
		{35 * time.Second, "35s"},
		{time.Minute, "1m"},
		{32 * time.Minute, "32m"},
		{2 * time.Hour, "2h"},
		{135 * time.Minute, "2h15m"},
		{1840 * time.Minute, "30h40m"},
	} {
		if got := graphAge(tc.age); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
	a := glyphNode(1, 0, 0, now, 135*time.Minute)
	b := glyphNode(0, 0, 1, now, 32*time.Minute)
	panes := []workspace.StatusPane{{ID: "%68", RoleOption: "worker", Status: &a}, {ID: "%69", RoleOption: "worker", Status: &b}}
	nodes := []workspace.GraphNode{{Session: "$11", Pane: "%68", Role: "worker"}, {Session: "$11", Pane: "%69", Role: "worker"}}
	s := workspace.ServerStatus{Graph: &workspace.StatusGraph{Nodes: nodes, Links: []workspace.GraphLink{{From: 0, To: 1, Kind: "parent"}}}}
	s.Sessions = []workspace.StatusSession{{ID: "$11", Windows: []workspace.StatusWindow{{Panes: panes}}}}
	var out bytes.Buffer
	if err := writeStatusGraph(&out, s, now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"🟥 %68 worker 2h15m", "❤️ %69 worker 32m", "p68 -.> p69"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal(out.String())
		}
	}
}

func TestSavedJSONFeedsBothViews(t *testing.T) {
	const raw = `{
 "graph":{"header":"graph TD","nodes":[{"session":"$3","pane":"%17","role":"lead","classes":["interface_node"]}]},
 "coverage":{"complete":true},
 "sessions":[{"id":"$3","name":"team","windows":[{"panes":[{"id":"%17","role_option":"lead","current_command":"codex",
 "pending":[{"kind":"outbound","role":"peer","count":1,"oldest_at":"2026-01-01T01:20:00Z"}],
 "status":{"node":"lead","unread_count":0,"inbound_count":0,"outbound_count":1,"last_capture_at":"2026-01-01T02:00:00Z","last_screen_change_at":"2026-01-01T01:28:00Z"}}]}]}]}`
	var snapshot workspace.ServerStatus
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)
	var graph, line, diag bytes.Buffer
	if err := writeStatusGraph(&graph, snapshot, now); err != nil {
		t.Fatal(err)
	}
	if err := writeStatusOneline(&line, &diag, snapshot, now); err != nil {
		t.Fatal(err)
	}
	if line.String() != "[3]❤️\n" || diag.Len() != 0 || !strings.HasPrefix(graph.String(), "graph TD\n") || !strings.Contains(graph.String(), "❤️ %17 lead 32m") || !strings.Contains(graph.String(), "class p17 interface_node") {
		t.Fatal(line.String(), graph.String(), diag.String())
	}
}
