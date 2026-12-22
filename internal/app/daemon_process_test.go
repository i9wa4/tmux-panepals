package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestDaemonPublicChildStreamsAndExit(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "arbitrary scheduler")
	dir := t.TempDir()
	child := filepath.Join(dir, "panepals")
	script := "#!/bin/sh\nprintf 'out<>$\\n'\nprintf 'err\\r\\n' >&2\nexit 7\n"
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANEPALS_CONFIG", "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("exit=%v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	startup := "panepals daemon: startup caller pane " + f.peer + "\n"
	if stdout.String() != "out<>$\n" || !strings.HasPrefix(stderr.String(), startup) || strings.TrimPrefix(stderr.String(), startup) != "err\r\n" {
		t.Fatalf("child streams changed: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestHeartbeatPublicVerifiedCaller(t *testing.T) {
	f := newPublicApprovalFixture(t)
	t.Setenv("PANEPALS_CONFIG", "")
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "arbitrary scheduler")
	if got, err := f.run(f.peer, "", "heartbeat"); err == nil || !strings.Contains(got.Reason, "heartbeat requires --from SOURCE --to RECIPIENT") {
		t.Fatalf("heartbeat without explicit target: %+v, %v", got, err)
	}
	if got, err := f.run(f.worker, "", "heartbeat", "--from", "owner", "--to", "messenger"); err == nil || !strings.Contains(got.Reason, "reserved owner to interface route") {
		t.Fatalf("other role impersonated heartbeat: %+v, %v", got, err)
	}
	if got, err := f.run(f.peer, "", "heartbeat", "--from", "heartbeat", "--to", "messenger"); err == nil || !strings.Contains(got.Reason, "--from heartbeat is forbidden") {
		t.Fatalf("heartbeat to non-interface: %+v, %v", got, err)
	}
	if got, err := f.run(f.peer, "check Backlog", "heartbeat", "--from", "owner", "--to", "coordinator"); err != nil || !got.Success {
		t.Fatalf("heartbeat from verified caller failed: %+v, %v", got, err)
	}
	checkDelivery := func(body string) {
		t.Helper()
		got, err := f.run(f.worker, "", "pop")
		if err != nil || got.MarkdownPath == nil || got.Self.InboundCount == nil || *got.Self.InboundCount != 0 {
			t.Fatalf("heartbeat missing or created a reply obligation: %+v, %v", got, err)
		}
		archive, err := os.ReadFile(*got.MarkdownPath)
		if err != nil {
			t.Fatal(err)
		}
		header, _, _ := strings.Cut(string(archive), "\n")
		var msg workspace.Message
		if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(header, "<!-- postman "), " -->")), &msg); err != nil {
			t.Fatal(err)
		}
		if msg.From != "owner" || msg.To != "coordinator" || msg.NeedsReply || !strings.HasSuffix(strings.TrimSpace(string(archive)), body) {
			t.Fatalf("wrong heartbeat message: %s", archive)
		}
	}
	checkDelivery("check Backlog")
	if got, err := f.run(f.peer, "ordinary edge", "heartbeat", "--from", "messenger", "--to", "coordinator"); err != nil || !got.Success {
		t.Fatalf("configured ordinary edge from role-free caller failed: %+v, %v", got, err)
	}
	if got, err := f.run(f.worker, "", "pop"); err != nil || got.MarkdownPath == nil {
		t.Fatalf("ordinary edge reminder missing: %+v, %v", got, err)
	} else if archive, readErr := os.ReadFile(*got.MarkdownPath); readErr != nil || !strings.Contains(string(archive), "From: `messenger`") || !strings.HasSuffix(strings.TrimSpace(string(archive)), "ordinary edge") {
		t.Fatalf("ordinary edge reminder content: %s, %v", archive, readErr)
	}
	t.Log("role-free arbitrary-title caller delivered configured messenger to coordinator reminder")
	for i := 0; i < 2; i++ {
		pane := f.tmux("new-window", "-d", "-t", "work", "-c", filepath.Join(f.home, "work"), "-P", "-F", "#{pane_id}", "exec sleep 120")
		f.tmux("select-pane", "-t", pane, "-T", "heartbeat")
	}
	if got, err := f.run(f.peer, "multiple titles", "heartbeat", "--from", "owner", "--to", "coordinator"); err != nil || !got.Success {
		t.Fatalf("multiple titled panes blocked verified caller: %+v, %v", got, err)
	}
	checkDelivery("multiple titles")
	for _, args := range [][]string{
		{"--to", "coordinator"},
		{"--from", "", "--to", "coordinator"},
		{"--from", "heartbeat", "--to", "coordinator"},
		{"--from", "heartbeat", "--to", ""},
	} {
		if got, err := f.run(f.peer, "", append([]string{"heartbeat"}, args...)...); err == nil || got.Success {
			t.Fatalf("invalid heartbeat args %q accepted: %+v, %v", args, got, err)
		}
	}
	foreign := f.tmux("new-window", "-d", "-t", "work", "-c", f.home, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", foreign, "-T", "messenger")
	if got, err := f.run(foreign, "", "heartbeat", "--from", "owner", "--to", "coordinator"); err == nil || got.Success {
		t.Fatalf("cross-workspace caller accepted: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "heartbeat requires --from SOURCE --to RECIPIENT"},
		{[]string{"--from", "owner", "--to", "messenger"}, "reserved owner to interface route"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		args := append([]string{"daemon", "--", "heartbeat"}, tc.args...)
		out, err := f.child(ctx, f.peer, args...).CombinedOutput()
		cancel()
		if err == nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), "startup caller") {
			t.Fatalf("daemon validation %v: %v, %s", args, err, out)
		}
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANE_TEST_CLI", f.self)
	t.Setenv("PANE_TEST_TICK", filepath.Join(dir, "tick"))
	script := `#!/bin/sh
set -eu
[ "$#" -eq 5 ] && [ "$1 $2 $3 $4 $5" = 'heartbeat --from owner --to coordinator' ]
[ ! -f "$PANE_TEST_TICK" ] || exit 7
: > "$PANE_TEST_TICK"
POSTMAN_TEST_PUBLIC_ARGS='["heartbeat","--from","owner","--to","coordinator"]' exec "$PANE_TEST_CLI" -test.run='^TestIssue937PublicCLIChild$'
`
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || !strings.Contains(string(out), "startup caller pane "+f.peer) {
		t.Fatalf("daemon heartbeat failed: %v, %s", err, out)
	}
	checkDelivery("Record what moved, who owns the remaining actions and when they are due, and any blocker that needs a decision in Backlog.md.")
	parallelScript := `#!/bin/sh
POSTMAN_TEST_PUBLIC_ARGS='["heartbeat","--from","owner","--to","coordinator"]' "$PANE_TEST_CLI" -test.run='^TestIssue937PublicCLIChild$' || exit $?
exit 7
`
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(parallelScript), 0o700); err != nil {
		t.Fatal(err)
	}
	first := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator")
	second := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator")
	results := make(chan error, 2)
	go func() { _, err := first.CombinedOutput(); results <- err }()
	go func() { _, err := second.CombinedOutput(); results <- err }()
	for i := 0; i < 2; i++ {
		var exit *exec.ExitError
		if err := <-results; !errors.As(err, &exit) || exit.ExitCode() != 7 {
			t.Fatalf("concurrent daemon %d: %v", i, err)
		}
		checkDelivery("Record what moved, who owns the remaining actions and when they are due, and any blocker that needs a decision in Backlog.md.")
	}
}

func TestHeartbeatRoleTitleMatrix(t *testing.T) {
	f := newPublicApprovalFixture(t)
	t.Setenv("PANEPALS_CONFIG", "")
	work := filepath.Join(f.home, "work")
	hooks := filepath.Join(f.home, "heartbeat-matrix")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	writeHook := func(name, source string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(hooks, name), []byte(source), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	received := filepath.Join(hooks, "received")
	startHeartbeatNoticeReceiver(f, f.worker, "coordinator", received)
	addPane := func(title string) string {
		pane := f.tmux("new-window", "-d", "-t", "work", "-c", work, "-P", "-F", "#{pane_id}", "exec sleep 120")
		f.tmux("select-pane", "-t", pane, "-T", title)
		return pane
	}
	builder := addPane("builder")
	messenger := addPane("messenger")
	realTmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal(err)
	}
	noticeLog := filepath.Join(hooks, "notice-input")
	t.Setenv("HB_REAL_TMUX", realTmux)
	t.Setenv("HB_SOCKET", f.socket)
	t.Setenv("HB_NOTICE_LOG", noticeLog)
	t.Setenv("HB_CLI", f.self)
	writeHook("tmux", "#!/bin/sh\nset -eu\nowned=no\nsocket_next=no\nfor arg do\n"+
		"  if [ \"$socket_next\" = yes ]; then\n    [ \"$arg\" = \"$HB_SOCKET\" ] || exit 95\n"+
		"    socket_next=no\n    owned=yes\n    continue\n  fi\n"+
		"  case \"$arg\" in -u|-N) ;; -S) socket_next=yes;; -*) exit 95;; *) break;; esac\n"+
		"done\n[ \"$owned\" = yes ] && [ \"$socket_next\" = no ] || exit 95\n"+
		"for arg do\n  case \"$arg\" in send-keys|paste-buffer|load-buffer) printf '%s\\n' \"$arg\" >> \"$HB_NOTICE_LOG\"; break;; esac\ndone\n"+
		"exec \"$HB_REAL_TMUX\" \"$@\"\n")
	writeHook("panepals", "#!/bin/sh\nset -eu\n[ \"$#\" -eq 5 ] && [ \"$1 $2 $3 $4 $5\" = 'heartbeat --from owner --to coordinator' ] || exit 96\n"+
		"[ ! -f \"$HB_TICK\" ] || exit 7\n: > \"$HB_TICK\"\n"+
		"if [ -n \"${HB_RETITLE:-}\" ]; then \"$HB_REAL_TMUX\" -S \"$HB_SOCKET\" select-pane -t \"$HB_RETITLE\" -T coordinator; fi\n"+
		"if [ -n \"${HB_RESPAWN:-}\" ]; then \"$HB_REAL_TMUX\" -S \"$HB_SOCKET\" respawn-pane -k -t \"$HB_RESPAWN\" -c \"$HB_OTHER_ROOT\" 'exec sleep 120'; fi\n"+
		"POSTMAN_TEST_PUBLIC_ARGS='[\"heartbeat\",\"--from\",\"owner\",\"--to\",\"coordinator\"]' exec \"$HB_CLI\" -test.run='^TestIssue937PublicCLIChild$'\n")
	t.Setenv("PATH", hooks+string(os.PathListSeparator)+os.Getenv("PATH"))

	type evidence struct {
		mail    map[string]string
		binding struct {
			Owner    workspace.Owner
			Bindings []workspace.Binding
		}
		input, received int
		accepted        map[string]workspace.Binding
	}
	readEvidence := func(t *testing.T) evidence {
		t.Helper()
		e := evidence{mail: make(map[string]string), accepted: make(map[string]workspace.Binding)}
		err := filepath.WalkDir(f.stateHome, func(path string, d os.DirEntry, walkErr error) error {
			if errors.Is(walkErr, os.ErrNotExist) && path == f.stateHome {
				return nil
			}
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			parent := filepath.Base(filepath.Dir(path))
			switch {
			case (parent == "inbox" || parent == "sent") && strings.HasPrefix(d.Name(), "m-") && strings.HasSuffix(d.Name(), ".md"):
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				e.mail[path] = string(data)
			case parent == "runtime" && d.Name() == "binding.json":
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				return json.Unmarshal(data, &e.binding)
			case parent == "notices" && strings.HasSuffix(d.Name(), ".json"):
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				var receipt struct {
					MessageID string            `json:"message_id"`
					Recipient workspace.Binding `json:"recipient"`
					Status    string            `json:"status"`
				}
				if err := json.Unmarshal(data, &receipt); err != nil {
					return err
				}
				if receipt.Status == "accepted" {
					if d.Name() != receipt.MessageID+".json" {
						return fmt.Errorf("notice receipt ID mismatch: %s", d.Name())
					}
					e.accepted[receipt.MessageID] = receipt.Recipient
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(noticeLog); err == nil {
			e.input = bytes.Count(b, []byte("\n"))
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		b, err := os.ReadFile(received)
		if err != nil {
			t.Fatal(err)
		}
		e.received = bytes.Count(b, []byte("Hello, coordinator!"))
		return e
	}
	for _, row := range []struct {
		name, title, from, to, reason                            string
		duplicate, afterStartup, hideReceiver, samePane, respawn bool
	}{
		{name: "ordinary", title: "shell", from: "owner", to: "coordinator"},
		{name: "unrelated-builder-duplicate", title: "builder", from: "owner", to: "coordinator"},
		{name: "actual-destination-duplicate", title: "shell", from: "owner", to: "coordinator", reason: "ambiguous role or pane binding", duplicate: true},
		{name: "invalid-directed-edge", title: "shell", from: "messenger", to: "builder", reason: "configured directed edge"},
		{name: "destination-changed-after-startup", title: "shell", from: "owner", to: "coordinator", reason: "ambiguous role or pane binding", afterStartup: true},
		{name: "title-only-with-genuine-target", title: "coordinator", from: "owner", to: "coordinator"},
		{name: "title-only-without-target", title: "coordinator", from: "owner", to: "coordinator", reason: "heartbeat recipient has no matching verified local binding", hideReceiver: true},
		{name: "verified-same-pane", title: "shell", from: "owner", to: "coordinator", samePane: true},
		{name: "verified-same-pane-duplicate", title: "shell", from: "owner", to: "coordinator", reason: "ambiguous role or pane binding", samePane: true, duplicate: true},
		{name: "caller-respawn-after-child-admission", title: "shell", from: "owner", to: "coordinator", reason: "heartbeat caller identity changed", afterStartup: true, respawn: true},
	} {
		f.tmux("select-pane", "-t", f.peer, "-T", row.title)
		caller := f.peer
		if row.hideReceiver {
			f.tmux("select-pane", "-t", f.worker, "-T", "console")
		}
		if row.samePane {
			caller = f.worker
			if got, err := f.run(caller, "", "pop"); err != nil || !got.Success {
				t.Fatalf("establish ordinary coordinator registration: %+v, %v", got, err)
			}
			if !row.duplicate {
				f.tmux("select-pane", "-t", caller, "-T", "console")
			}
		}
		var duplicate string
		if row.duplicate {
			duplicate = addPane("coordinator")
		}
		for _, mode := range []string{"direct", "daemon"} {
			if row.afterStartup && mode == "direct" {
				continue
			}
			t.Run(row.name+"/"+mode, func(t *testing.T) {
				owned := *f
				owned.t = t
				before := readEvidence(t)
				args := []string{"heartbeat", "--from", row.from, "--to", row.to}
				var success, ticked bool
				var detail string
				if mode == "direct" {
					got, err := owned.run(caller, "heartbeat matrix", args...)
					success = err == nil && got.Success
					detail = got.Reason
					if got.Notification != nil {
						detail += " notification=" + got.Notification.Status + " " + got.Notification.Reason
					}
				} else {
					tick := filepath.Join(hooks, row.name+"-tick")
					ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
					defer cancel()
					cmd := owned.child(ctx, caller, append([]string{"daemon", "--every", "1s", "--"}, args...)...)
					retitle, respawn, oldPID := "", "", ""
					if row.respawn {
						respawn = caller
						oldPID = f.tmux("display-message", "-p", "-t", caller, "#{pane_pid}")
					} else if row.afterStartup {
						retitle = builder
					}
					cmd.Env = append(cmd.Env, "HB_TICK="+tick, "HB_RETITLE="+retitle, "HB_RESPAWN="+respawn, "HB_OTHER_ROOT="+f.home)
					out, err := cmd.CombinedOutput()
					if row.respawn {
						native := f.tmux("display-message", "-p", "-t", caller, "#{pane_id}|#{pane_pid}|#{pane_current_path}")
						fields := strings.Split(native, "|")
						expectedRoot, rootErr := filepath.EvalSymlinks(f.home)
						if len(fields) != 3 || fields[0] != caller || fields[1] == oldPID || rootErr != nil || fields[2] != expectedRoot {
							t.Fatalf("respawn did not preserve pane ID and change PID and root: old PID=%s native=%q", oldPID, native)
						}
					}
					detail = strings.TrimSpace(string(out))
					var exit *exec.ExitError
					success = errors.As(err, &exit) && exit.ExitCode() == 7 && strings.Contains(detail, "startup caller pane "+caller)
					_, statErr := os.Stat(tick)
					ticked = statErr == nil
					if ctx.Err() != nil {
						t.Errorf("daemon timed out: %s", detail)
					}
				}
				after := readEvidence(t)
				added, inbox := 0, 0
				var messageID string
				for path, body := range after.mail {
					if _, found := before.mail[path]; found {
						continue
					}
					added++
					if filepath.Base(filepath.Dir(path)) == "inbox" &&
						filepath.Base(filepath.Dir(filepath.Dir(path))) == row.to {
						header, _, _ := strings.Cut(body, "\n")
						var msg workspace.Message
						if json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(header, "<!-- postman "), " -->")), &msg) == nil &&
							msg.Kind == "heartbeat" && msg.From == row.from && msg.To == row.to && !msg.NeedsReply &&
							strings.Contains(body, "Message kind: Local heartbeat reminder\n") {
							inbox++
							messageID = msg.ID
							if filepath.Base(path) != msg.ID+".md" {
								t.Errorf("inbox copy ID mismatch: %s", filepath.Base(path))
							}
						}
					}
				}
				for path, body := range before.mail {
					if after.mail[path] != body {
						t.Errorf("prior fixture mail changed: %s", filepath.Base(path))
					}
				}
				input, receiver, accepted := after.input-before.input, after.received-before.received, len(after.accepted)-len(before.accepted)
				t.Logf("success=%t new_mail=%d intended_inbox=%d notice_input=%d receiver=%d accepted_receipts=%d child=%t detail=%q",
					success, added, inbox, input, receiver, accepted, ticked, detail)
				if row.reason != "" {
					if success || added != 0 || input != 0 || receiver != 0 || accepted != 0 || ticked != row.afterStartup || !strings.Contains(detail, row.reason) {
						t.Error("expected exact rejection with no mail or notice")
					}
					return
				}
				if !success || added != 2 || inbox != 1 || input == 0 || receiver != 1 || accepted != 1 ||
					(mode == "daemon" && !ticked) {
					t.Error("expected one exact archive and one accepted notice observed at the destination")
				}
				wantOwner := before.binding.Owner.Pane
				if wantOwner == "" {
					wantOwner = caller
				}
				if after.binding.Owner.Pane != wantOwner {
					t.Errorf("expected workspace owner %s, got %+v", wantOwner, after.binding.Owner)
				}
				sentMatches := false
				for path, body := range after.mail {
					if filepath.Base(filepath.Dir(path)) == "sent" && filepath.Base(path) == messageID+".md" &&
						filepath.Base(filepath.Dir(filepath.Dir(path))) == row.from {
						header, _, _ := strings.Cut(body, "\n")
						var msg workspace.Message
						sentMatches = json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(header, "<!-- postman "), " -->")), &msg) == nil &&
							msg.ID == messageID && msg.From == row.from && msg.To == row.to
					}
				}
				if !sentMatches || after.accepted[messageID].Owner.Pane != f.worker || after.accepted[messageID].Role != row.to {
					t.Errorf("inbox, sent and accepted notice do not correlate for %q", messageID)
				}
				registered := make(map[string]string)
				for _, binding := range after.binding.Bindings {
					registered[binding.Role] = binding.Owner.Pane
				}
				if registered["builder"] != builder || registered["messenger"] != messenger || registered["coordinator"] != f.worker {
					t.Errorf("unrelated or target registration changed: %v", registered)
				}
				if row.title == "builder" && mode == "daemon" {
					got, err := owned.run(f.worker, "", "pop")
					if err == nil || !strings.Contains(got.Reason, "ambiguous role or pane binding") {
						t.Errorf("ordinary POP must retain strict role validation: %+v, %v", got, err)
					}
				}
			})
		}
		if duplicate != "" {
			f.tmux("kill-pane", "-t", duplicate)
		}
		if row.afterStartup && !row.respawn {
			f.tmux("select-pane", "-t", builder, "-T", "builder")
		}
		if row.hideReceiver || row.samePane {
			f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
		}
	}
}

func TestHeartbeatPreservesCallerRegistration(t *testing.T) {
	f := newPublicApprovalFixture(t)
	if err := os.WriteFile(f.config, []byte("## `edges`\n```mermaid\ngraph LR\ncoordinator --- builder\n```\n## `coordinator`\nCoordinator\n## `builder`\nBuilder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	coordinatorLog := filepath.Join(t.TempDir(), "coordinator")
	builderLog := filepath.Join(t.TempDir(), "builder")
	startHeartbeatNoticeReceiver(f, f.worker, "coordinator", coordinatorLog)
	startHeartbeatNoticeReceiver(f, f.peer, "builder", builderLog)

	state := filepath.Join(f.stateHome, "panepals")
	name, err := workspace.Name("~/work")
	if err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(state, name, "runtime", "binding.json")
	readRegistry := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(registry)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	register := func(pane string) {
		t.Helper()
		if got, err := f.run(pane, "", "pop", "--config", f.config); err != nil || !got.Success {
			t.Fatalf("register ordinary role in %s: %+v, %v", pane, got, err)
		}
	}
	view := func(pane, role string, want bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		mail := workspace.Mail{Store: workspace.Store{StateRoot: state}}
		rt := workspace.Tmux{Socket: f.socket, Pane: pane, Home: f.home, Roles: []string{"coordinator", "builder"}}
		root, _, status := mail.Summary(ctx, rt, role)
		usable := root == "~/work" && status.Reason == "" && status.UnreadCount != nil
		if usable != want {
			t.Fatalf("ordinary saved view for %s: usable=%t want=%t root=%q status=%+v", role, usable, want, root, status)
		}
	}
	send := func(from, to, log string) {
		t.Helper()
		before, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		greeting := []byte("Hello, " + to + "!")
		got, err := f.run(f.worker, "registration regression", "heartbeat", "--config", f.config, "--from", from, "--to", to)
		if err != nil || !got.Success || got.Notification != nil {
			t.Fatalf("heartbeat %s to %s: %+v, %v", from, to, got, err)
		}
		after, err := os.ReadFile(log)
		if err != nil || bytes.Count(after, greeting) != bytes.Count(before, greeting)+1 {
			t.Fatalf("recipient %s did not observe exactly one reminder: %q, %v", to, after, err)
		}
	}
	rejectSelf := func() {
		t.Helper()
		got, err := f.run(f.worker, "must not route", "heartbeat", "--config", f.config, "--from", "builder", "--to", "coordinator")
		if err == nil || got.Success || !strings.Contains(got.Reason, "heartbeat recipient has no matching verified local binding") {
			t.Fatalf("same-pane heartbeat without independent proof: %+v, %v", got, err)
		}
	}
	unchanged := func(before []byte) {
		t.Helper()
		if after := readRegistry(); !bytes.Equal(after, before) {
			t.Fatalf("heartbeat rewrote the ordinary registry: before=%s after=%s", before, after)
		}
	}

	// First admission can establish the workspace but cannot register the
	// invoking pane as a role. Repetition supplies no additional proof.
	send("coordinator", "builder", builderLog)
	initial := readRegistry()
	send("coordinator", "builder", builderLog)
	unchanged(initial)
	view(f.worker, "coordinator", false)
	rejectSelf()

	register(f.worker)
	workerOwned := readRegistry()
	send("coordinator", "builder", builderLog)
	unchanged(workerOwned)
	view(f.worker, "coordinator", true)
	send("builder", "coordinator", coordinatorLog)
	unchanged(workerOwned)

	register(f.peer)
	peerOwned := readRegistry()
	var saved struct {
		Owner    workspace.Owner
		Bindings []workspace.Binding
	}
	if err := json.Unmarshal(peerOwned, &saved); err != nil || saved.Owner.Pane != f.peer {
		t.Fatalf("intervening ordinary writer did not own the record: %s, %v", peerOwned, err)
	}
	view(f.worker, "coordinator", true)
	for range 2 {
		send("coordinator", "builder", builderLog)
		unchanged(peerOwned)
		view(f.worker, "coordinator", true)
	}
	rejectSelf()
	unchanged(peerOwned)

	// A newly spawned recipient can receive a pinned heartbeat. Its old
	// durable binding cannot authorize an ordinary view with the new PID.
	oldPID := f.tmux("display-message", "-p", "-t", f.peer, "#{pane_pid}")
	newBuilderLog := filepath.Join(t.TempDir(), "replacement-builder")
	startHeartbeatNoticeReceiver(f, f.peer, "builder", newBuilderLog)
	if pid := f.tmux("display-message", "-p", "-t", f.peer, "#{pane_pid}"); pid == oldPID {
		t.Fatal("replacement recipient kept the old native PID")
	}
	view(f.peer, "builder", false)
	send("coordinator", "builder", newBuilderLog)
	unchanged(peerOwned)
	view(f.peer, "builder", false)
	register(f.peer)
	view(f.peer, "builder", true)
}

func startHeartbeatNoticeReceiver(f *publicApprovalFixture, pane, role, path string) {
	f.t.Helper()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	work := filepath.Join(f.home, "work")
	f.tmux("respawn-pane", "-k", "-t", pane, "-c", work,
		"exec env PANEPALS_HEARTBEAT_RECEIVER="+quote(path)+" "+quote(f.self)+" -test.run='^TestHeartbeatNoticeReceiver$'")
	f.tmux("select-pane", "-t", pane, "-T", role)
	deadline := time.Now().Add(4 * time.Second)
	for {
		if b, _ := os.ReadFile(path); strings.HasPrefix(string(b), "ready\n") {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("heartbeat receiver %s did not start", role)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHeartbeatNoticeReceiver(t *testing.T) {
	path := os.Getenv("PANEPALS_HEARTBEAT_RECEIVER")
	if path == "" {
		return
	}
	log, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	if _, err := fmt.Fprintln(log, "ready"); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(os.Stdin)
	for submission := 0; scanner.Scan(); submission++ {
		if _, err := fmt.Fprintln(log, scanner.Text()); err != nil {
			t.Fatal(err)
		}
		for row := 0; row < 7; row++ {
			fmt.Printf("heartbeat fixture submission %d row %d\n", submission, row)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestExternalAdapterRoundTrip(t *testing.T) {
	f := newPublicApprovalFixture(t)
	t.Setenv("PANEPALS_CONFIG", "")
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "daemon", "--", "external", "test-channel")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close(); cancel(); _ = cmd.Wait() }()
	dec := json.NewDecoder(out)
	exchange := func(request string) []struct {
		Body, SourceFile string
		Fresh            bool
	} { t.Helper(); if _, err := fmt.Fprintln(in, request); err != nil {
		t.Fatal(err)
	}; var result struct {
		Root    string
		Reports []struct {
			Body, SourceFile string
			Fresh            bool
		}
	}; if err := dec.Decode(&result); err != nil {
		t.Fatal(err)
	}; if result.Root != filepath.Join(f.stateHome, "panepals", "external") {
		t.Fatal(result.Root)
	}; return result.Reports }
	exchange("{}")
	exchange(`{"name":"example.md","body":"incoming"}`)
	got, err := f.run(f.worker, "", "pop")
	if err != nil || got.MarkdownPath == nil {
		t.Fatal(got, err)
	}
	id := strings.TrimSuffix(filepath.Base(*got.MarkdownPath), ".md")
	for _, to := range []string{id, "owner"} {
		if got, err := f.run(f.worker, "hello", "send-heredoc", "--to", to); err != nil || !got.Success {
			t.Fatal(got, err)
		}
	}
	reports := exchange("{}")
	if len(reports) != 2 || reports[0].SourceFile != "example.md" || !reports[1].Fresh || reports[1].Body != "hello" {
		t.Fatal(reports)
	}
}
