package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

func operatorLine(t *testing.T, f *publicApprovalFixture) (string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := f.child(ctx, "", "get-status", "--oneline")
	var out, diagnostic bytes.Buffer
	command.Stdout, command.Stderr = &out, &diagnostic
	err := command.Run()
	return out.String(), diagnostic.String(), err
}

func statusTree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		key, _ := filepath.Rel(root, path)
		value := fmt.Sprintf("%s/%d/%d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		if !entry.IsDir() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += fmt.Sprintf("/%x", sha256.Sum256(raw))
		}
		result[key] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestStatusOnelineColdPaneCandidatesDoNotInitializeState(t *testing.T) {
	f := newPublicApprovalFixture(t)
	raw, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.config, append([]byte("---\nskill_path: /nonexistent/status-must-not-open-catalogs\n---\n"), raw...), 0o600); err != nil {
		t.Fatal(err)
	}
	line, diagnostic, err := operatorLine(t, f)
	if err == nil || line != "?\n" || diagnostic == "" {
		t.Fatal(line, diagnostic, err)
	}
	if _, err := os.Stat(f.stateHome); !os.IsNotExist(err) {
		t.Fatal("operator initialized application state", err)
	}
}

func TestStatusOnelineReadsAllSessionsAndWindowsWithoutMutatingMail(t *testing.T) {
	f := newPublicApprovalFixture(t)
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	child := f.tmux("new-session", "-d", "-s", "child", "-c", childRoot, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", child, "-T", "worker")
	other := f.tmux("new-window", "-d", "-t", "work:", "-c", filepath.Join(f.home, "work"), "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", other, "-T", "other")
	configuration := "## `edges`\n```mermaid\ngraph LR\nworker --- peer\nworker --- other\n```\n"
	if err := os.WriteFile(f.config, []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := f.run(f.peer, "unread request\n", "send-heredoc", "--to", "worker"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	for _, pane := range []string{other, child} {
		if output, err := f.run(pane, "", "pop"); err != nil || !output.Success {
			t.Fatal(output, err)
		}
	}
	before := statusTree(t, f.stateRoot())
	for range 2 {
		line, diagnostic, err := operatorLine(t, f)
		if err != nil || line != "[0]⬛🖤:⚫ [1]⚫\n" {
			t.Fatal(line, diagnostic, err)
		}
	}
	if after := statusTree(t, f.stateRoot()); !reflect.DeepEqual(before, after) {
		t.Fatal("status refresh changed saved mail, ownership or capture state")
	}
	if err := os.WriteFile(filepath.Join(f.box("worker", "inbox"), "invalid-entry"), []byte("private malformed fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]?🖤:⚫ [1]⚫\n" || !strings.Contains(diagnostic, "unexpected mailbox entry") {
		t.Fatal("partial read corrupted another node/session", line, diagnostic, err)
	}
}

func TestStatusOnelineRenamedOrReplacedPaneCannotKeepHealthyCounts(t *testing.T) {
	f := newPublicApprovalFixture(t)
	if output, err := f.run(f.peer, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	if output, err := f.run(f.worker, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	f.tmux("select-pane", "-t", f.worker, "-T", "editor")
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]?⚫\n" || !strings.Contains(diagnostic, "renamed") {
		t.Fatal(line, diagnostic, err)
	}
	f.tmux("select-pane", "-t", f.worker, "-T", "worker")
	f.tmux("respawn-pane", "-k", "-t", f.worker, "exec sleep 120")
	refreshPublicStatus(t, f)
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]?⚫\n" {
		t.Fatal("pane replacement reused an old role identity", line, diagnostic, err)
	}
	if output, err := f.run(f.worker, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]⚫⚫\n" {
		t.Fatal("verified replacement did not retain known mailbox facts with unknown activity", line, diagnostic, err)
	}
}

func TestStatusOnelineActualTmuxStatusJobAndEmojiPresentation(t *testing.T) {
	f := newPublicApprovalFixture(t)
	wrong := newPublicApprovalFixture(t)
	rebuilt := newRebuiltCLIFixture(t)
	if output, err := f.run(f.peer, "unread request\n", "send-heredoc", "--to", "worker"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	before := statusTree(t, f.stateRoot())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for k, v := range map[string]string{"HOME": f.home, "XDG_STATE_HOME": f.stateHome, "TMUX": wrong.socket + ",0,0", "TMUX_PANE": "%999999"} {
		f.tmux("set-environment", "-g", k, v)
	}
	f.tmux("set-option", "-g", "status", "2")
	f.tmux("set-option", "-g", "status-interval", "1")
	f.tmux("set-option", "-g", "status-format[0]", "palette 🟢🟡🟠🔴⚫ 🟩🟨🟧🟥⬛ 💚💛🧡❤️🖤")
	job := "env -u TMUX_PANE TMUX='#{socket_path},#{pid},0' " + launchShellWord(rebuilt.bin) + " get-status --oneline 2>/dev/null"
	f.tmux("set-option", "-g", "status-format[1]", "#[align=right]#("+job+")")
	cmd := exec.CommandContext(ctx, "tmux", "-S", f.socket, "attach-session", "-t", "work")
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "TMUX=") && !strings.HasPrefix(v, "TMUX_PANE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 160})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = terminal.Close(); _ = cmd.Wait() }()
	var raw []byte
	buf := make([]byte, 65536)
	for !bytes.Contains(raw, []byte("[0]⬛🖤")) || !bytes.Contains(raw, []byte("❤️")) {
		n, err := terminal.Read(buf)
		raw = append(raw, buf[:n]...)
		if err != nil {
			t.Fatalf("real tmux status job: %v, %q", err, raw[max(0, len(raw)-5000):])
		}
	}
	if after := statusTree(t, f.stateRoot()); !reflect.DeepEqual(before, after) {
		t.Fatal("actual status job mutated mail/capture/binding files")
	}
}

func TestStatusOnelineUnconfiguredSessionsStayVisibleAndConfigIsNotRead(t *testing.T) {
	f := newPublicApprovalFixture(t)
	for _, pane := range []string{f.worker, f.peer} {
		f.tmux("select-pane", "-t", pane, "-T", "unrelated")
	}
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]\n" || diagnostic != "" {
		t.Fatal(line, diagnostic, err)
	}
	if err := os.Remove(f.config); err != nil {
		t.Fatal(err)
	}
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]\n" || diagnostic != "" {
		t.Fatal(line, diagnostic, err)
	}
}
