package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestMissingArchivedSenderSessionEscapesName(t *testing.T) {
	reason := missingArchivedSenderSession("old\"\x1b\n", "caller\t\x07").Error()
	if !strings.Contains(reason, "archived sender session \"old\\\"\\x1b\\n\"") ||
		!strings.Contains(reason, "Caller session: \"caller\\t\\a\"") ||
		strings.ContainsAny(reason, "\x1b\n\t\x07") {
		t.Fatalf("archived sender name was not safely escaped: %q", reason)
	}
}

func TestDirectoryRouteCLIWithoutTree(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	socketDir, err := os.MkdirTemp("/tmp", "pm-cli-route-owned' socket-")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(socketDir, "s")
	home := t.TempDir()
	for key, value := range map[string]string{
		"HOME": home, "ZDOTDIR": home, "XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_STATE_HOME": filepath.Join(home, "state"), "XDG_DATA_HOME": filepath.Join(home, "data"),
		"XDG_CACHE_HOME": filepath.Join(home, "cache"), "HISTFILE": filepath.Join(home, "history"),
		"PANEPALS_CONFIG": "",
	} {
		t.Setenv(key, value)
	}
	runTmux := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("tmux", append([]string{"-S", socket}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("owned tmux %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() {
		_ = exec.Command("tmux", "-S", socket, "kill-server").Run()
		if err := os.RemoveAll(socketDir); err != nil {
			t.Error(err)
		}
	})
	parentRoot := filepath.Join(home, "parent")
	childRoot := filepath.Join(parentRoot, "branch", "leaf")
	siblingRoot := filepath.Join(home, "sibling")
	for _, root := range []string{childRoot, siblingRoot} {
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	parentAlias := filepath.Join(home, "Parent-Alias")
	if err := os.Symlink(parentRoot, parentAlias); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parentAlias)
	t.Setenv("PWD", parentAlias)
	parentPane := runTmux("-f", "/dev/null", "new-session", "-d", "-s", "parent", "-c", parentRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", parentPane, "-T", "coordinator")
	childPane := runTmux("new-session", "-d", "-s", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", childPane, "-T", "coordinator")
	serverPID := runTmux("display-message", "-p", "-t", parentPane, "#{pid}")
	t.Setenv("TMUX", socket+","+serverPID+",0")

	invoke := func(pane, body string, fn func([]string) error, args ...string) (mailOutput, error) {
		t.Helper()
		t.Setenv("TMUX_PANE", pane)
		input, err := os.CreateTemp(t.TempDir(), "stdin-")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = input.Close() }()
		if _, err := input.WriteString(body); err != nil {
			t.Fatal(err)
		}
		if _, err := input.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		output, err := os.CreateTemp(t.TempDir(), "stdout-")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = output.Close() }()
		oldInput, oldOutput := os.Stdin, os.Stdout
		os.Stdin, os.Stdout = input, output
		defer func() { os.Stdin, os.Stdout = oldInput, oldOutput }()
		callErr := fn(args)
		if _, err := output.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		var result mailOutput
		if err := json.NewDecoder(output).Decode(&result); err != nil {
			t.Fatalf("decode CLI result: %v", err)
		}
		return result, callErr
	}
	claimArchive := func(pane, body string) (workspace.Message, mailOutput) {
		t.Helper()
		result, err := invoke(pane, "", RunWorkspacePop)
		if err != nil || result.MarkdownPath == nil || *result.MarkdownPath == nil {
			t.Fatalf("CLI POP: %+v %v", result, err)
		}
		archive, err := os.ReadFile(**result.MarkdownPath)
		if err != nil || !strings.Contains(string(archive), body) {
			t.Fatalf("complete claimed archive: %v", err)
		}
		if body == "exact alpha reply with beta unknown\n" &&
			(!strings.Contains(string(archive), "Parent and child contacts are unavailable because the directory could not be verified.") ||
				strings.Contains(string(archive), "beta:coordinator (child)")) {
			t.Fatal("uncertain directory contacts were presented as verified", string(archive))
		}
		firstLine, _, ok := strings.Cut(string(archive), "\n")
		if !ok || !strings.HasPrefix(firstLine, "<!-- postman ") || !strings.HasSuffix(firstLine, " -->") {
			t.Fatal("claimed archive lacks metadata")
		}
		var msg workspace.Message
		if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(firstLine, "<!-- postman "), " -->")), &msg); err != nil {
			t.Fatal(err)
		}
		if workspace.IsOrdinaryReply(msg) &&
			(!strings.Contains(string(archive), "start a fresh request") ||
				strings.Contains(string(archive), "send-heredoc --to "+msg.ID)) {
			t.Fatal("ordinary reply archive offers an invalid exact reply", string(archive))
		}
		return msg, result
	}
	claim := func(pane, body string) workspace.Message {
		t.Helper()
		msg, _ := claimArchive(pane, body)
		return msg
	}
	// A local interface send must not wait for advisory whole-server discovery.
	// Slow any pre-stage enumeration in an owned server with many sessions and
	// record whether the CLI attempted it before a durable draft existed.
	messengerPane := runTmux("split-window", "-d", "-t", parentPane, "-c", parentRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", messengerPane, "-T", "messenger")
	for i := 0; i < 16; i++ {
		runTmux("new-session", "-d", "-s", "unrelated-"+strconv.Itoa(i), "-c", home,
			"-P", "-F", "#{pane_id}", "exec sleep 120")
	}
	realTmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal(err)
	}
	shimDir := t.TempDir()
	shim := filepath.Join(shimDir, "tmux")
	logPath := filepath.Join(shimDir, "pre-stage-enumerations")
	script := "#!/bin/sh\nfor arg do\n  if [ \"$arg\" = list-sessions ] && [ -z \"$(find \"$POSTMAN_TEST_STATE\" -type f \\( -path '*/draft/*.md' -o -path '*/sent/*.md' \\) -print -quit)\" ]; then\n    printf 'pre-stage list-sessions\\n' >> \"$POSTMAN_TEST_LOG\"\n    sleep 3\n  fi\ndone\nexec \"$POSTMAN_REAL_TMUX\" \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	oldPath := os.Getenv("PATH")
	t.Setenv("POSTMAN_TEST_STATE", filepath.Join(home, "state"))
	t.Setenv("POSTMAN_TEST_LOG", logPath)
	t.Setenv("POSTMAN_REAL_TMUX", realTmux)
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+oldPath)
	local, localErr := invoke(messengerPane, "local interface task\n", RunWorkspaceSendHeredoc, "--to", "coordinator")
	if err := os.Setenv("PATH", oldPath); err != nil {
		t.Fatal(err)
	}
	if localErr != nil || !local.Success {
		t.Fatalf("local interface send: %+v %v", local, localErr)
	}
	if data, err := os.ReadFile(logPath); err == nil {
		t.Fatalf("local interface send enumerated sessions before staging: %s", data)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	t.Log("local interface send with 18 native sessions: pre-stage full-server enumerations: 0")
	localRequest := claim(parentPane, "local interface task\n")
	if result, err := invoke(messengerPane, "qualified local task\n", RunWorkspaceSendHeredoc, "--to", "parent:coordinator"); err != nil || !result.Success {
		t.Fatalf("non-interface own-session qualified send: %+v %v", result, err)
	}
	qualifiedRequest := claim(parentPane, "qualified local task\n")
	if qualifiedRequest.From != localRequest.From || qualifiedRequest.To != localRequest.To ||
		qualifiedRequest.FromSession != localRequest.FromSession || qualifiedRequest.ToSession != localRequest.ToSession {
		t.Fatalf("qualified local request did not use bare local route: bare=%+v qualified=%+v", localRequest, qualifiedRequest)
	}
	if result, err := invoke(messengerPane, "cross-session shortcut must fail\n", RunWorkspaceSendHeredoc, "--to", "child:coordinator"); err == nil || !strings.Contains(err.Error(), "recipient is not a directory interface") || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("non-interface cross-session target was not rejected: %+v %v", result, err)
	}
	// Report a peer title conflict before sending or notifying either candidate.
	t.Logf("owned ambiguity route fixture socket: %s", socket)
	conflict := runTmux("split-window", "-d", "-t", childPane, "-c", home,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", conflict, "-T", "coordinator")
	mailboxFiles := func() string {
		t.Helper()
		var paths []string
		err := filepath.Walk(filepath.Join(home, "state"), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !info.IsDir() && strings.HasSuffix(path, ".md") {
				switch filepath.Base(filepath.Dir(path)) {
				case "inbox", "sent", "draft":
					paths = append(paths, path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(paths, "\n")
	}
	beforeConflict := mailboxFiles()
	const rejectedBody = "ambiguous fixture payload must not be delivered"
	ambiguousResult, ambiguousErr := invoke(parentPane, rejectedBody, RunWorkspaceSendHeredoc, "--to", "child:coordinator")
	if ambiguousErr == nil || ambiguousResult.Success || ambiguousResult.RecoveryMessageID != "" {
		t.Fatalf("ambiguous peer send did not fail before staging: %+v %v", ambiguousResult, ambiguousErr)
	}
	diagnostic := ambiguousErr.Error()
	quotedSocket := "'" + strings.ReplaceAll(socket, "'", "'\"'\"'") + "'"
	repairPrefix := "tmux -S " + quotedSocket + " select-pane -t "
	if !strings.Contains(diagnostic, "ambiguous peer role binding") ||
		!strings.Contains(diagnostic, repairPrefix+"'"+childPane+"' -T 'unique-title'") ||
		!strings.Contains(diagnostic, repairPrefix+"'"+conflict+"' -T 'unique-title'") ||
		strings.Contains(diagnostic, rejectedBody) || strings.Contains(diagnostic, "exec sleep 120") {
		t.Fatalf("unexpected operator diagnostic: %q", diagnostic)
	}
	if afterConflict := mailboxFiles(); afterConflict != beforeConflict {
		t.Fatal("ambiguous peer send changed durable mailbox files")
	}
	runTmux("kill-pane", "-t", conflict)

	if result, err := invoke(parentPane, "bare local interface task\n", RunWorkspaceSendHeredoc, "--to", "messenger"); err != nil || !result.Success {
		t.Fatalf("interface bare local send: %+v %v", result, err)
	}
	bareInterfaceRequest := claim(messengerPane, "bare local interface task\n")
	if result, err := invoke(parentPane, "qualified local interface task\n", RunWorkspaceSendHeredoc, "--to", "parent:messenger"); err != nil || !result.Success {
		t.Fatalf("interface own-session qualified send: %+v %v", result, err)
	}
	qualifiedInterfaceRequest := claim(messengerPane, "qualified local interface task\n")
	if qualifiedInterfaceRequest.From != bareInterfaceRequest.From || qualifiedInterfaceRequest.To != bareInterfaceRequest.To ||
		qualifiedInterfaceRequest.FromSession != bareInterfaceRequest.FromSession || qualifiedInterfaceRequest.ToSession != bareInterfaceRequest.ToSession {
		t.Fatalf("interface qualified request did not use bare local route: bare=%+v qualified=%+v", bareInterfaceRequest, qualifiedInterfaceRequest)
	}
	if result, err := invoke(parentPane, "local answer\n", RunWorkspaceSendHeredoc, "--to", localRequest.ID); err != nil || !result.Success {
		t.Fatalf("local exact reply: %+v %v", result, err)
	}
	localAnswer := claim(messengerPane, "local answer\n")
	if result, err := invoke(messengerPane, "invalid reply to reply\n", RunWorkspaceSendHeredoc, "--to", localAnswer.ID); err == nil || !strings.Contains(err.Error(), "start a fresh request") || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("local reply-to-reply was not rejected before publication: %+v %v", result, err)
	}
	if result, err := invoke(messengerPane, "fresh local request\n", RunWorkspaceSendHeredoc, "--to", "coordinator"); err != nil || !result.Success {
		t.Fatalf("fresh local named request: %+v %v", result, err)
	}
	_ = claim(parentPane, "fresh local request\n")
	if result, err := invoke(childPane, "", RunWorkspacePop); err != nil || !result.Success {
		t.Fatalf("register child configuration: %+v %v", result, err)
	}
	parentName, err := workspace.DirectoryName("~/Parent-Alias", home)
	if err != nil {
		t.Fatal(err)
	}
	childName, err := workspace.DirectoryName("~/parent/branch/leaf", home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "state", "panepals", childName, "workspace.json")); err != nil {
		t.Fatal("caller alias affected child storage", err)
	}
	parentConfig := filepath.Join(home, "state", "panepals", parentName, "runtime",
		"status-config-p"+strings.TrimPrefix(parentPane, "%")+".json")
	registered, err := os.ReadFile(parentConfig)
	if err != nil {
		t.Fatal(err)
	}
	type statusConfig struct {
		Version     int               `json:"version"`
		Binding     workspace.Binding `json:"binding"`
		Path        string            `json:"path"`
		Fingerprint string            `json:"fingerprint"`
		Builtin     bool              `json:"builtin"`
	}
	var prior statusConfig
	if err := json.Unmarshal(registered, &prior); err != nil {
		t.Fatal(err)
	}
	currentFingerprint := prior.Fingerprint
	if prior.Version != 3 || !prior.Builtin {
		t.Fatal("normal built-in operation did not register v3", prior)
	}
	prior.Version = 2
	prior.Fingerprint = "sha256:819dd379f45c6df17bc9a2129648c769e68449804a73ff16a51f3f59052aa3e4"
	writePrior := func() {
		t.Helper()
		data, err := json.Marshal(prior)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(parentConfig, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writePrior()
	entries, err := os.ReadDir(filepath.Dir(parentConfig))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "status-config-p") || entry.Name() == filepath.Base(parentConfig) {
			continue
		}
		path := filepath.Join(filepath.Dir(parentConfig), entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var other statusConfig
		if err := json.Unmarshal(data, &other); err != nil {
			t.Fatal(err)
		}
		other.Version = 2
		other.Fingerprint = prior.Fingerprint
		data, err = json.Marshal(other)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if result, err := invoke(childPane, "prior builtin parent must reject\n", RunWorkspaceSendHeredoc, "--to", "parent:coordinator"); err == nil || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("CLI prior-built-in parent admitted mail: %+v %v", result, err)
	}
	if result, err := invoke(parentPane, "", RunWorkspacePop); err != nil || !result.Success {
		t.Fatalf("normal parent operation failed to re-register: %+v %v", result, err)
	}
	if result, err := invoke(messengerPane, "", RunWorkspacePop); err != nil || !result.Success {
		t.Fatalf("normal messenger operation failed to re-register: %+v %v", result, err)
	}
	if result, err := invoke(childPane, "re-registered builtin parent\n", RunWorkspaceSendHeredoc, "--to", "parent:coordinator"); err != nil || !result.Success {
		t.Fatalf("CLI re-registered parent send: %+v %v", result, err)
	}
	archiveResult, err := invoke(parentPane, "", RunWorkspacePop)
	if err != nil || archiveResult.MarkdownPath == nil || *archiveResult.MarkdownPath == nil {
		t.Fatalf("CLI prior-built-in parent POP: %+v %v", archiveResult, err)
	}
	archive, err := os.ReadFile(**archiveResult.MarkdownPath)
	if err != nil || !strings.Contains(string(archive), "re-registered builtin parent\n") ||
		!strings.Contains(string(archive), "<!-- postman recipient context v2 -->") ||
		!strings.Contains(string(archive), "## coordinator instructions") ||
		!strings.Contains(string(archive), "Team task coordinator; receives requests through the configured interface") {
		t.Fatalf("CLI prior-built-in parent archive context: %v", err)
	}
	var refreshed statusConfig
	data, err := os.ReadFile(parentConfig)
	if err != nil || json.Unmarshal(data, &refreshed) != nil || refreshed.Version != 3 || refreshed.Fingerprint != currentFingerprint {
		t.Fatalf("normal parent operation did not write structural v3 registration: %v %+v", err, refreshed)
	}
	messengerConfig := filepath.Join(filepath.Dir(parentConfig),
		"status-config-p"+strings.TrimPrefix(messengerPane, "%")+".json")
	var reRegistered statusConfig
	data, err = os.ReadFile(messengerConfig)
	if err != nil || json.Unmarshal(data, &reRegistered) != nil || reRegistered.Version != 3 || reRegistered.Fingerprint != currentFingerprint {
		t.Fatalf("other parent registration did not refresh through normal operation: %v %+v", err, reRegistered)
	}
	if result, err := invoke(childPane, "mixed builtin parent second\n", RunWorkspaceSendHeredoc, "--to", "parent:coordinator"); err != nil || !result.Success {
		t.Fatalf("CLI mixed-built-in parent second send: %+v %v", result, err)
	}
	secondResult, err := invoke(parentPane, "", RunWorkspacePop)
	if err != nil || secondResult.MarkdownPath == nil || *secondResult.MarkdownPath == nil {
		t.Fatalf("CLI mixed-built-in parent second POP: %+v %v", secondResult, err)
	}
	secondArchive, err := os.ReadFile(**secondResult.MarkdownPath)
	if err != nil || !strings.Contains(string(secondArchive), "mixed builtin parent second\n") ||
		!strings.Contains(string(secondArchive), "<!-- postman recipient context v2 -->") ||
		!strings.Contains(string(secondArchive), "## coordinator instructions") {
		t.Fatalf("CLI mixed-built-in parent second archive context: %v", err)
	}
	bindingPath := filepath.Join(filepath.Dir(parentConfig), "binding.json")
	bindingData, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Version  int                 `json:"version"`
		Owner    workspace.Owner     `json:"owner"`
		Bindings []workspace.Binding `json:"bindings"`
	}
	if err := json.Unmarshal(bindingData, &saved); err != nil {
		t.Fatal(err)
	}
	changed := false
	for i := range saved.Bindings {
		if saved.Bindings[i].Owner.Pane == parentPane {
			saved.Bindings[i].PanePID = "999999"
			changed = true
		}
	}
	if !changed {
		t.Fatal("parent coordinator binding absent")
	}
	bindingData, err = json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bindingPath, bindingData, 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := invoke(childPane, "stale parent must reject\n", RunWorkspaceSendHeredoc, "--to", "parent:coordinator"); err == nil || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("CLI stale parent pane admitted mail: %+v %v", result, err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "status-config-p") {
			continue
		}
		path := filepath.Join(filepath.Dir(parentConfig), entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var current statusConfig
		if err := json.Unmarshal(data, &current); err != nil {
			t.Fatal(err)
		}
		current.Fingerprint = currentFingerprint
		data, err = json.Marshal(current)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, direction := range []struct {
		name, target, sourcePane, targetPane string
	}{
		{"parent to child", "child:coordinator", parentPane, childPane},
		{"child to parent", "parent:coordinator", childPane, parentPane},
	} {
		t.Run(direction.name, func(t *testing.T) {
			body := "directory task: " + direction.name + "\n"
			if result, err := invoke(direction.sourcePane, body, RunWorkspaceSendHeredoc, "--to", direction.target); err != nil || !result.Success {
				t.Fatalf("CLI task send: %+v %v", result, err)
			}
			request, claimed := claimArchive(direction.targetPane, body)
			if !request.NeedsReply || request.FromSession+":coordinator" == direction.target ||
				request.ToSession+":coordinator" != direction.target {
				t.Fatalf("task owner/route: %+v", request)
			}
			answerBody := "directory answer: " + direction.name + "\n"
			if direction.sourcePane == parentPane {
				if request.FromSession != "parent" || claimed.Self.InboundCount == nil || *claimed.Self.InboundCount == 0 {
					t.Fatalf("claimed request has no pending obligation at the archived route: %+v %+v", request, claimed.Self)
				}
				archivePath := **claimed.MarkdownPath
				before, err := os.ReadFile(archivePath)
				if err != nil {
					t.Fatal(err)
				}
				senderSessionID := runTmux("display-message", "-p", "-t", parentPane, "#{session_id}")
				runTmux("rename-session", "-t", senderSessionID, "renamed-parent")
				result, sendErr := invoke(direction.targetPane, answerBody, RunWorkspaceSendHeredoc, "--to", request.ID)
				empty, popErr := invoke(direction.sourcePane, "", RunWorkspacePop)
				runTmux("rename-session", "-t", senderSessionID, "parent")
				if sendErr == nil || result.Success || result.RecoveryMessageID != "" {
					t.Fatalf("exact reply admitted after sender rename: %+v %v", result, sendErr)
				}
				if result.Self.InboundCount == nil || *result.Self.InboundCount != *claimed.Self.InboundCount {
					t.Fatalf("rename failure changed inbound count: before=%+v after=%+v", claimed.Self, result.Self)
				}
				after, err := os.ReadFile(archivePath)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("rename failure changed claimed archive: %v", err)
				}
				if popErr != nil || empty.MarkdownPath != nil && *empty.MarkdownPath != nil ||
					empty.Self.UnreadCount == nil || *empty.Self.UnreadCount != 0 {
					t.Fatalf("renamed sender received mail: %+v %v", empty, popErr)
				}
				if !strings.Contains(result.Reason, "archived sender session \"parent\"") ||
					!strings.Contains(result.Reason, "It may have been renamed or ended.") ||
					!strings.Contains(result.Reason, "Caller session: \"child\"") ||
					!strings.Contains(result.Reason, "The archived request and its reply obligation are unchanged. No mail was sent") {
					t.Errorf("missing archived sender diagnostic: %q", result.Reason)
				}
			}
			result, err := invoke(direction.targetPane, answerBody, RunWorkspaceSendHeredoc, "--to", request.ID)
			if err != nil || !result.Success {
				t.Fatalf("CLI exact reply send: %+v %v", result, err)
			}
			if direction.sourcePane == parentPane &&
				(result.Self.InboundCount == nil || *result.Self.InboundCount != *claimed.Self.InboundCount-1) {
				t.Fatalf("recovered exact reply did not close obligation: before=%+v after=%+v", claimed.Self, result.Self)
			}
			answer := claim(direction.sourcePane, answerBody)
			if len(answer.Replies) != 1 || answer.Replies[0].MessageID != request.ID ||
				answer.Replies[0].InputRequestID != request.InputRequestID || answer.NeedsReply ||
				answer.ToSession != request.FromSession || answer.FromSession != request.ToSession {
				t.Fatalf("claimed exact reply correlation: request=%+v answer=%+v", request, answer)
			}
			if result, err := invoke(direction.sourcePane, "invalid cross reply to reply\n", RunWorkspaceSendHeredoc, "--to", answer.ID); err == nil || !strings.Contains(err.Error(), "start a fresh request") || result.Success || result.RecoveryMessageID != "" {
				t.Fatalf("cross-session reply-to-reply was not rejected before publication: %+v %v", result, err)
			}
		})
	}
	removeProvenance := func(root, pane string) string {
		t.Helper()
		canonical, err := workspace.CanonicalRoot(root, home)
		if err != nil {
			t.Fatal(err)
		}
		name, err := workspace.DirectoryName(canonical, home)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(home, "state", "panepals", name, "runtime",
			"status-config-p"+strings.TrimPrefix(pane, "%")+".json")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	betaRoot := filepath.Join(parentRoot, "beta")
	if err := os.MkdirAll(betaRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	betaPane := runTmux("new-session", "-d", "-s", "beta", "-c", betaRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", betaPane, "-T", "coordinator")
	if result, err := invoke(betaPane, "", RunWorkspacePop); err != nil || !result.Success {
		t.Fatalf("register beta: %+v %v", result, err)
	}
	betaCanonical, err := workspace.CanonicalRoot(betaRoot, home)
	if err != nil {
		t.Fatal(err)
	}
	betaName, err := workspace.DirectoryName(betaCanonical, home)
	if err != nil {
		t.Fatal(err)
	}
	betaStatusPath := filepath.Join(home, "state", "panepals", betaName, "runtime",
		"status-config-p"+strings.TrimPrefix(betaPane, "%")+".json")
	betaRegistered, err := os.ReadFile(betaStatusPath)
	if err != nil {
		t.Fatal(err)
	}
	betaConfig := removeProvenance(betaRoot, betaPane)
	if result, err := invoke(parentPane, "off-route beta must not veto alpha\n", RunWorkspaceSendHeredoc, "--to", "child:coordinator"); err != nil || !result.Success {
		t.Fatalf("valid child send blocked by beta: %+v %v", result, err)
	}
	request := claim(childPane, "off-route beta must not veto alpha\n")
	// The native return route is healthy, but the recipient's unrelated
	// child has an invalid registration. Its contact list is unavailable.
	var staleBeta statusConfig
	if err := json.Unmarshal(betaRegistered, &staleBeta); err != nil {
		t.Fatal(err)
	}
	staleBeta.Fingerprint = "sha256:819dd379f45c6df17bc9a2129648c769e68449804a73ff16a51f3f59052aa3e4"
	staleData, err := json.Marshal(staleBeta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(betaConfig, staleData, 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := invoke(childPane, "exact alpha reply with beta unknown\n", RunWorkspaceSendHeredoc, "--to", request.ID); err != nil || !result.Success {
		t.Fatalf("valid exact reply blocked by beta: %+v %v", result, err)
	}
	answer := claim(parentPane, "exact alpha reply with beta unknown\n")
	if err := os.Remove(betaConfig); err != nil {
		t.Fatal(err)
	}
	if len(answer.Replies) != 1 || answer.Replies[0].MessageID != request.ID {
		t.Fatalf("off-route beta changed exact reply correlation: %+v", answer)
	}
	if result, err := invoke(parentPane, "unknown beta reject\n", RunWorkspaceSendHeredoc, "--to", "beta:coordinator"); err == nil || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("unknown beta became a route or durable draft: %+v %v", result, err)
	}

	siblingPane := runTmux("new-session", "-d", "-s", "sibling", "-c", siblingRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", siblingPane, "-T", "coordinator")
	if result, err := invoke(parentPane, "sibling reject\n", RunWorkspaceSendHeredoc, "--to", "sibling:coordinator"); err == nil || result.Success {
		t.Fatalf("CLI accepted sibling route: %+v %v", result, err)
	}
	middlePane := runTmux("new-session", "-d", "-s", "middle", "-c", filepath.Join(parentRoot, "branch"),
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	runTmux("select-pane", "-t", middlePane, "-T", "coordinator")
	if result, err := invoke(middlePane, "", RunWorkspacePop); err != nil || !result.Success {
		t.Fatalf("register intermediate configuration: %+v %v", result, err)
	}
	if result, err := invoke(parentPane, "skipped-level reject\n", RunWorkspaceSendHeredoc, "--to", "child:coordinator"); err == nil || result.Success {
		t.Fatalf("CLI accepted intermediate shortcut: %+v %v", result, err)
	}
	removeProvenance(filepath.Join(parentRoot, "branch"), middlePane)
	if result, err := invoke(parentPane, "unknown intermediate reject\n", RunWorkspaceSendHeredoc, "--to", "child:coordinator"); err == nil || result.Success || result.RecoveryMessageID != "" {
		t.Fatalf("unknown intermediate admitted mail before durable stage: %+v %v", result, err)
	}
}
