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

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestGraphOutputEscapesLabels(t *testing.T) {
	var b bytes.Buffer
	s := workspace.ServerStatus{AsOf: "old", Sessions: []workspace.StatusSession{{ID: "$1", Name: "x\"]\nclick n0"}}, Graph: &workspace.StatusGraph{
		ClassDefs: []string{"classDef team fill:#abc"},
		Nodes:     []workspace.GraphNode{{Session: "$1", Role: "role", Classes: []string{"team"}, Reason: "new pane"}},
	}}
	if err := writeStatusGraph(&b, s); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"graph LR", "coverage partial", "as_of old", "classDef team fill:#abc", "class n0 team", "unverified: new pane"} {
		if !strings.Contains(b.String(), want) || strings.Contains(b.String(), "\nclick") {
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
	run("--graph", "graph LR\n    observation[\"as_of "+stamp+" / coverage partial", false, false)
	run("--oneline", "[9]\n", false, true)

}
