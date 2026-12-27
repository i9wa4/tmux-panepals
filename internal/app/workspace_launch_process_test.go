package app

import (
	"bytes"
	"context"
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

type launchProtocol struct {
	DryRun  bool                   `json:"dry_run"`
	Presets []string               `json:"presets"`
	Plan    workspace.LaunchPlan   `json:"plan"`
	Success bool                   `json:"success"`
	Reason  string                 `json:"reason"`
	Launch  workspace.LaunchResult `json:"launch"`
}

func launchCLI(t *testing.T, f *publicApprovalFixture, pane, directory, config string, args ...string) (launchProtocol, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := f.child(ctx, pane, args...)
	cmd.Dir = directory
	xdg := filepath.Join(f.home, ".config")
	if config != "" {
		xdg = filepath.Dir(filepath.Dir(config))
	}
	cmd.Env = append(cmd.Env, "XDG_CONFIG_HOME="+xdg)
	var out, diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostics
	err := cmd.Run()
	var result launchProtocol
	if json.Unmarshal(out.Bytes(), &result) != nil {
		t.Fatalf("launch JSON: %s; %s (%v)", out.Bytes(), diagnostics.Bytes(), err)
	}
	return result, err
}

func launchConfig(t *testing.T, f *publicApprovalFixture, commands map[string]string) string {
	t.Helper()
	command := func(role string) string { raw, _ := json.Marshal(commands[role]); return string(raw) }
	source := "---\npresets:\n  dev:\n    columns:\n      - panes:\n          - role: worker\n            command: " + command("worker") + "\n          - role: peer\n            command: " + command("peer") + "\n      - panes:\n          - role: reviewer\n            command: " + command("reviewer") + "\n  single:\n    columns:\n      - panes:\n          - role: worker\n            command: " + command("worker") + "\n---\n## `edges`\n```mermaid\ngraph LR\nworker --- peer\nworker --- reviewer\n```\n## `common_template`\nRead the complete archive through EOF.\n"
	path := filepath.Join(f.home, "shared", "panepals", "panepals.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLaunchAgentsUsesCurrentDirectoryAndPassesConfigToConsoles(t *testing.T) {
	f := newPublicApprovalFixture(t)
	directory := filepath.Join(f.home, "launched team '$()")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	commands := map[string]string{}
	for _, role := range []string{"worker", "peer", "reviewer"} {
		marker := filepath.Join(directory, role+".started")
		commands[role] = fmt.Sprintf("printf '%%s\\n' \"$XDG_CONFIG_HOME/panepals/panepals.md\" > %s; pwd > %s; printf once\\n >> %s; exec sleep 120", launchShellWord(filepath.Join(directory, role+".config")), launchShellWord(filepath.Join(directory, role+".cwd")), launchShellWord(marker))
	}
	path := launchConfig(t, f, commands)
	got, err := launchCLI(t, f, "", directory, path, "launch-agents", "dev")
	if err != nil || !got.Success || len(got.Launch.Panes) != 3 {
		t.Fatal(got, err)
	}
	if got.Launch.Readiness == "" || got.Launch.Server == nil || got.Launch.SessionID == "" {
		t.Fatal(got)
	}
	root, err := workspace.CanonicalRoot(directory, f.home)
	if err != nil {
		t.Fatal(err)
	}
	if got.Launch.Session != workspace.DefaultLaunchSession(root, "dev") {
		t.Fatal("unexpected session without an invoking pane", got.Launch)
	}
	deadline := time.Now().Add(3 * time.Second)
	for _, role := range []string{"worker", "peer", "reviewer"} {
		for {
			if _, err := os.Stat(filepath.Join(directory, role+".config")); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("command not started", role)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	lefts, tops := map[string]string{}, map[string]string{}
	for _, pane := range got.Launch.Panes {
		if !pane.Started {
			t.Fatal(pane)
		}
		// tmux 3.8 display-message sanitizes literal control characters in
		// the format. Query native fields individually rather than splitting
		// a version-dependent human display separator.
		title := f.tmux("display-message", "-p", "-t", pane.Pane, "#{pane_title}")
		cwd := f.tmux("display-message", "-p", "-t", pane.Pane, "#{pane_current_path}")
		if title != pane.Role || cwd != directory {
			t.Fatal(title, cwd, pane)
		}
		tops[pane.Role] = f.tmux("display-message", "-p", "-t", pane.Pane, "#{pane_top}")
		lefts[pane.Role] = f.tmux("display-message", "-p", "-t", pane.Pane, "#{pane_left}")
		content, _ := os.ReadFile(filepath.Join(directory, pane.Role+".config"))
		if strings.TrimSpace(string(content)) != path {
			t.Fatal("selected config lost in new console", string(content))
		}
	}
	if lefts["worker"] != lefts["peer"] || lefts["worker"] == lefts["reviewer"] || tops["worker"] == tops["peer"] {
		t.Fatal("two-column physical ordering", lefts, tops)
	}
	repeated, err := launchCLI(t, f, "", directory, path, "launch-agents", "dev")
	if err == nil || repeated.Success {
		t.Fatal("duplicate launch accepted", repeated, err)
	}
	for _, role := range []string{"worker", "peer", "reviewer"} {
		raw, _ := os.ReadFile(filepath.Join(directory, role+".started"))
		if strings.Count(string(raw), "once") != 1 {
			t.Fatal("command started twice", role, string(raw))
		}
	}
	if f.tmux("display-message", "-p", "-t", f.worker, "#{pane_title}") != "worker" {
		t.Fatal("borrowed existing pane changed")
	}
	// Registration has real native bindings but creates no synthetic startup mail.
	err = filepath.WalkDir(f.stateRoot(), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "m-") {
			t.Error("synthetic startup mail", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func launchShellWord(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func TestPresetChildDirectoryFirstTaskAndExactReply(t *testing.T) {
	f := newPublicApprovalFixture(t)
	parentConfig := f.config
	if err := os.WriteFile(parentConfig, []byte("---\ninterface_node: worker\n---\n## `edges`\n```mermaid\ngraph LR\nworker --- peer\n```\n## `worker`\nWorker\n## `peer`\nPeer\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	childRoot := filepath.Join(f.home, "work", "child")
	if err := os.MkdirAll(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	childConfig := filepath.Join(f.home, "preset-child.md")
	childSource := "---\ninterface_node: messenger\npresets:\n  child:\n    columns:\n      - panes:\n          - role: messenger\n            command: 'exec sleep 120'\n---\n## `edges`\n```mermaid\ngraph LR\nmessenger --- helper\n```\n## `messenger`\nMessenger\n## `helper`\nHelper\n"
	if err := os.WriteFile(childConfig, []byte(childSource), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := f.withXDG(parentConfig).run(f.worker, "", "pop"); err != nil || !result.Success {
		t.Fatal("parent registration", result, err)
	}
	launched, err := launchCLI(t, f, "", childRoot, f.withXDG(childConfig).config, "launch-agents", "child")
	if err != nil || !launched.Success || len(launched.Launch.Panes) != 1 {
		t.Fatal("child launch", launched, err)
	}
	if launched.Launch.SessionID == f.tmux("display-message", "-p", "-t", f.worker, "#{session_id}") {
		t.Fatal("launch without an invoking pane did not create a dedicated child session", launched)
	}
	child := launched.Launch.Panes[0].Pane
	// No recipient POP, refresh or warm-up send before the first real task.
	f.tmux("select-pane", "-t", child, "-T", "editing docs")
	requestBody := "preset child task\n"
	if result, err := f.withXDG(parentConfig).run(f.worker, requestBody, "send-heredoc", "--to", launched.Launch.Session+":messenger"); err != nil || !result.Success {
		t.Fatal("first parent task", result, err)
	}
	pop, err := f.withXDG(childConfig).run(child, "", "pop")
	if err != nil || !pop.Success || pop.MarkdownPath == nil {
		t.Fatal("child POP", pop, err)
	}
	complete, err := os.ReadFile(*pop.MarkdownPath)
	if err != nil || !bytes.Contains(complete, []byte(requestBody)) {
		t.Fatal("complete child archive", err)
	}
	request := readProtocolArchive(t, *pop.MarkdownPath)
	if request.From != "worker" || request.To != "messenger" || request.FromSession != "work" || request.ToSession != launched.Launch.Session {
		t.Fatal(request)
	}
	answerBody := "preset child answer\n"
	if result, err := f.withXDG(childConfig).run(child, answerBody, "send-heredoc", "--to", request.ID); err != nil || !result.Success {
		t.Fatal("child exact reply", result, err)
	}
	pop, err = f.withXDG(parentConfig).run(f.worker, "", "pop")
	if err != nil || !pop.Success || pop.MarkdownPath == nil {
		t.Fatal("parent POP", pop, err)
	}
	complete, err = os.ReadFile(*pop.MarkdownPath)
	if err != nil || !bytes.Contains(complete, []byte(answerBody)) {
		t.Fatal("complete parent archive", err)
	}
	answer := readProtocolArchive(t, *pop.MarkdownPath)
	if len(answer.Replies) != 1 || answer.Replies[0].MessageID != request.ID || answer.To != "worker" {
		t.Fatal("reply correlation", answer)
	}
}

func TestLaunchAgentsFromPaneCreatesWindowInInvokingSession(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.tmux("select-pane", "-t", f.worker, "-T", "shell")
	f.tmux("select-pane", "-t", f.peer, "-T", "other")
	marker := filepath.Join(f.home, "window-started")
	path := launchConfig(t, f, map[string]string{
		"worker": "printf started > " + launchShellWord(marker) + "; exec sleep 120",
		"peer":   "exec sleep 120", "reviewer": "exec sleep 120",
	})
	got, err := launchCLI(t, f, f.worker, filepath.Join(f.home, "work"), path, "launch-agents", "single")
	if err != nil || !got.Success {
		t.Fatal(got, err)
	}
	originalSession := f.tmux("display-message", "-p", "-t", f.worker, "#{session_id}")
	if got.Launch.SessionID != originalSession || got.Launch.Window == "" {
		t.Fatalf("launched outside invoking session: %+v; original=%s", got.Launch, originalSession)
	}
	if got.Launch.Window == f.tmux("display-message", "-p", "-t", f.worker, "#{window_id}") {
		t.Fatal("reused invoking window")
	}
	if got := f.tmux("list-sessions", "-F", "#{session_name}"); got != "work" {
		t.Fatal("created another session", got)
	}
	if got := f.tmux("display-message", "-p", "-t", f.worker, "#{pane_title}"); got != "shell" {
		t.Fatal("changed invoking pane", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if raw, err := os.ReadFile(marker); err == nil && string(raw) == "started" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("new window command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLaunchAgentsPreviewAndRemovedPlacementOptionsAreInert(t *testing.T) {
	f := newPublicApprovalFixture(t)
	cwd := filepath.Join(f.home, "work")
	path := launchConfig(t, f, map[string]string{
		"worker": "exec sleep 120", "peer": "exec sleep 120", "reviewer": "exec sleep 120",
	})
	before := f.tmux("list-panes", "-a", "-F", "#{session_id} #{window_id} #{pane_id} #{pane_title}")
	sessionID := f.tmux("display-message", "-p", "-t", f.worker, "#{session_id}")

	listed, err := launchCLI(t, f, f.worker, cwd, path, "launch-agents", "--list")
	if err != nil || !listed.Success || strings.Join(listed.Presets, ",") != "dev,single" {
		t.Fatal("custom preset list", listed, err)
	}
	preview, err := launchCLI(t, f, f.worker, cwd, path, "launch-agents", "--dry-run", "--", "single")
	if err != nil || !preview.Success || !preview.DryRun ||
		preview.Plan.Session != "work" || preview.Plan.WindowSession != sessionID ||
		preview.Plan.Socket != f.socket || preview.Plan.CWD != cwd ||
		preview.Plan.Config != path || preview.Plan.Preset != "single" {
		t.Fatal("preview did not select the invoking session, cwd and explicit config", preview, err)
	}

	for _, option := range []string{"-h", "--help"} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := f.child(ctx, f.worker, "launch-agents", option)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil || !bytes.Contains(out, []byte("panepals launch-agents <preset>")) {
			t.Fatalf("launch-agents %s: %s (%v)", option, out, err)
		}
	}
	for _, option := range []string{"--cwd=" + cwd, "--socket=" + f.socket, "--session=explicit-team"} {
		got, err := launchCLI(t, f, f.worker, cwd, path, "launch-agents", "single", option)
		if err == nil || got.Success || !strings.Contains(got.Reason, "flag provided but not defined") {
			t.Fatalf("removed placement flag %q: %+v (%v)", option, got, err)
		}
	}
	got, err := launchCLI(t, f, "%999999", cwd, path, "launch-agents", "single")
	if err == nil || got.Success || !strings.Contains(got.Reason, "invoking tmux pane unavailable") {
		t.Fatal("invalid supplied pane did not fail", got, err)
	}
	if after := f.tmux("list-panes", "-a", "-F", "#{session_id} #{window_id} #{pane_id} #{pane_title}"); after != before {
		t.Fatalf("preview or invalid launch modified tmux: before %q, after %q", before, after)
	}
	if _, err := os.Stat(f.stateRoot()); !os.IsNotExist(err) {
		t.Fatal("preview or invalid launch initialized state", err)
	}
}

func TestLaunchedTerminalAgentsOwnFullReadRepliesAndExecutionApproval(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	f := newRebuiltCLIFixture(t)
	// An empty fixture HOME makes interactive zsh stop at its first-run menu.
	if err := os.WriteFile(filepath.Join(f.home, ".zshrc"), []byte("# test fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("owned launched protocol fixture: %s", f.dir)
	// An isolated HOME needs a startup file when the host default shell is zsh;
	// otherwise zsh-newuser-install intercepts the launched fixture command.
	if err := os.WriteFile(filepath.Join(f.home, ".zshrc"), []byte("# fixture shell\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(f.home, "launched")
	evidence := filepath.Join(f.dir, "launch-evidence")
	for _, path := range []string{directory, evidence, filepath.Join(f.home, ".config", "panepals")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Falling back to the ordinary default would reject all chosen roles.
	if err := os.WriteFile(filepath.Join(f.home, ".config", "panepals", "panepals.md"), []byte("## `unrelated`\nWrong default policy.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(directory, "executed-marker")
	commands := map[string]string{}
	for _, role := range []string{"worker", "peer", "reviewer"} {
		parts := []string{"env", "PATH=" + os.Getenv("PATH"), "POSTMAN_SMOKE_ROLE=" + role, "POSTMAN_SMOKE_EVIDENCE=" + evidence, "POSTMAN_BIN=" + f.bin, "POSTMAN_SMOKE_CASE=launch", "POSTMAN_SMOKE_CONVERSATION=launched-" + role, "POSTMAN_LAUNCH_QUOTED_MARKER=" + launchShellWord(marker), python, "-u", filepath.Join(repositorySource(t), "scripts/validation/terminal_agent.py"), "nonce-" + role, "bracketed", filepath.Join(repositorySource(t), "scripts/validation/launch_recipient.py")}
		quoted := []string{}
		for _, part := range parts {
			quoted = append(quoted, launchShellWord(part))
		}
		commands[role] = "exec " + strings.Join(quoted, " ")
	}
	public := &publicApprovalFixture{home: f.home}
	path := launchConfig(t, public, commands)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), "worker --- reviewer", "worker --- reviewer:::command_approver_node", 1))
	raw = []byte(strings.Replace(string(raw), "Read the complete archive through EOF.", "LAUNCH_SELECTED_COMMON_POLICY: Read the complete archive through EOF.", 1))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, "launch-agents", "dev")
	cmd.Dir = directory
	cmd.Env = append(f.tmuxFixture.Env(), "TMUX_PANE=", "POSTMAN_HOME=", "XDG_CONFIG_HOME="+filepath.Dir(filepath.Dir(path)))
	var out, diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostics
	var result launchProtocol
	if err := cmd.Run(); err != nil || json.Unmarshal(out.Bytes(), &result) != nil || !result.Success {
		t.Fatalf("launch: %s %s (%v)", out.Bytes(), diagnostics.Bytes(), err)
	}
	panes := map[string]string{}
	for _, pane := range result.Launch.Panes {
		panes[pane.Role] = pane.Pane
	}
	wait := func(label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				for _, role := range []string{"worker", "peer", "reviewer"} {
					if raw, err := os.ReadFile(filepath.Join(evidence, role+".error.txt")); err == nil {
						t.Logf("%s actor error: %s", role, raw)
					}
					ctx, cancel := context.WithTimeout(context.Background(), time.Second)
					out, err := f.tmuxFixture.Tmux(ctx, "capture-pane", "-p", "-t", panes[role], "-S", "-100")
					cancel()
					t.Logf("%s pane: %s (%v)", role, out, err)
				}
				t.Fatalf("%s timed out; launched panes may have exited; evidence=%s", label, evidence)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	for _, role := range []string{"worker", "peer", "reviewer"} {
		wait(role+" startup", func() bool { _, err := os.Stat(filepath.Join(evidence, role+".ready.json")); return err == nil })
	}
	env := []string{"XDG_CONFIG_HOME=" + filepath.Dir(filepath.Dir(path))}
	sent := f.runWithEnv(panes["worker"], "literal launch body $HOME `code`\nLAST_FULL_BODY_LINE\n", env, "send-heredoc", "--to", "peer")
	if sent.exit != 0 {
		t.Fatalf("send: %s %s", sent.stdout, sent.stderr)
	}
	claims := func(role string) []string {
		paths, _ := filepath.Glob(filepath.Join(evidence, role+".claim.*.json"))
		return paths
	}
	wait("recipient-owned exact reply", func() bool { return len(claims("peer")) == 1 && len(claims("worker")) == 1 })
	var requestID string
	for _, role := range []string{"peer", "worker"} {
		raw, err := os.ReadFile(claims(role)[0])
		if err != nil {
			t.Fatal(err)
		}
		var proof struct {
			Archive string            `json:"archive"`
			Hash    string            `json:"sha256"`
			Config  string            `json:"selected_config"`
			Message workspace.Message `json:"message"`
		}
		if json.Unmarshal(raw, &proof) != nil {
			t.Fatal(string(raw))
		}
		archive, err := os.ReadFile(proof.Archive)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(archive)
		if proof.Hash != fmt.Sprintf("%x", sum) || proof.Config != path || !bytes.Contains(archive, []byte("LAUNCH_SELECTED_COMMON_POLICY")) {
			t.Fatal("full read or config continuity failed", proof)
		}
		if role == "peer" {
			requestID = proof.Message.ID
			decoded, err := workspace.DecodeArchive(archive)
			if err != nil || !strings.HasSuffix(decoded.Body, "LAST_FULL_BODY_LINE\n") {
				t.Fatal("literal body truncated")
			}
		} else if len(proof.Message.Replies) != 1 || proof.Message.Replies[0].MessageID != requestID {
			t.Fatal("reply correlation failed", proof.Message)
		}
	}
	execution := f.runWithEnv(panes["worker"], "printf executed > "+launchShellWord(marker), env, "execute-heredoc", "--reason", "launch protocol check")
	outcome := decodeExecutionOutput(t, execution.stderr)
	if execution.exit != 0 || !outcome.Success || outcome.Executed == nil || !*outcome.Executed {
		t.Fatalf("execution: %+v %s", outcome, execution.stderr)
	}
	wait("recipient-owned approval", func() bool { return len(claims("reviewer")) == 1 })
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "executed" {
		t.Fatal(string(raw), err)
	}
}

func TestBuiltinPresetsInInvokingSession(t *testing.T) {
	for _, preset := range []string{"dev", "env-a", "env-b"} {
		t.Run(preset, func(t *testing.T) {
			f := newPublicApprovalFixture(t)
			work := filepath.Join(f.home, "work")
			bash, err := exec.LookPath("bash")
			if err != nil {
				t.Fatal(err)
			}
			// The fixture shell skips login files so only these stubs can run.
			write := func(name, source string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(f.home, name), []byte("#!/bin/sh\n"+source+"\n"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			write("bash", "export HISTFILE=/dev/null PATH="+launchShellWord(f.home)+":$PATH\nexec "+launchShellWord(bash)+" --noprofile --norc -i")
			for _, name := range []string{"codex", "claude"} {
				write(name, `printf '%s\n' "$PWD" "${PANEPALS_CONFIG-unset}" "${0##*/}" "$@" > "$PWD/$TMUX_PANE.args"
exec sleep 120`)
			}
			f.tmux("set-option", "-g", "default-shell", filepath.Join(f.home, "bash"))
			original := func() string {
				return f.tmux("list-panes", "-s", "-t", f.worker, "-F", "#{session_id}:#{window_id}:#{pane_id}:#{pane_title}:#{pane_pid}")
			}
			before := original()
			preview, err := launchCLI(t, f, f.worker, work, "", "launch-agents", preset, "--dry-run")
			if err != nil || !preview.Plan.BuiltinConfig || !preview.DryRun {
				t.Fatal(preview, err)
			}
			got, err := launchCLI(t, f, f.worker, work, "", "launch-agents", preset)
			if err != nil || !got.Success || got.Launch.SessionID != f.tmux("display-message", "-p", "-t", f.worker, "#{session_id}") || got.Launch.Window == f.tmux("display-message", "-p", "-t", f.worker, "#{window_id}") {
				t.Fatal(got, err)
			}
			expected := 2
			if preset != "dev" {
				expected = 7
			}
			if len(got.Launch.Panes) != expected {
				t.Fatal(got.Launch)
			}
			for _, p := range got.Launch.Panes {
				item := preview.Plan.Columns[p.Column].Panes[p.Row]
				identity := f.tmux("display-message", "-p", "-t", p.Pane, "#{window_id}|#{pane_title}|#{@panepals_role}|#{pane_current_path}")
				if identity != strings.Join([]string{got.Launch.Window, p.Title, item.Role, work}, "|") || p.Role != item.Role || p.Started != (item.Role != "") {
					t.Fatal(p, identity)
				}
				if p.Role == "" {
					continue
				}
				want := work + "\nunset\n" + strings.Join(strings.Fields(strings.ReplaceAll(item.Command, `"`, "")), "\n") + "\n"
				deadline := time.Now().Add(5 * time.Second)
				for {
					raw, err := os.ReadFile(filepath.Join(work, p.Pane+".args"))
					if err == nil && string(raw) == want {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("%s argv: got %q want %q (%v)", p.Role, raw, want, err)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			f.tmux("kill-window", "-t", got.Launch.Window)
			if after := original(); before != after {
				t.Fatalf("invoking window changed: %s -> %s", before, after)
			}
		})
	}
}

func TestManualPaneRolesReceiveFirstSendWithoutPop(t *testing.T) {
	f := newPublicApprovalFixture(t)
	for pane, role := range map[string]string{f.worker: "worker", f.peer: "peer"} {
		f.tmux("set-option", "-p", "-t", pane, "@panepals_role", role)
		f.tmux("select-pane", "-t", pane, "-T", "editing")
	}
	const body = "first task without warm-up\n"
	sent, err := f.run(f.worker, body, "send-heredoc", "--to", "peer")
	if err != nil || !sent.Success {
		t.Fatal(sent, err)
	}
	pop, err := f.run(f.peer, "", "pop")
	if err != nil || !pop.Success || pop.MarkdownPath == nil {
		t.Fatal(pop, err)
	}
	raw, err := os.ReadFile(*pop.MarkdownPath)
	if err != nil || !bytes.Contains(raw, []byte(body)) {
		t.Fatal("first message missing", err)
	}
}
