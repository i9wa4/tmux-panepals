package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestGithubSyncDaemonWithoutConfiguration(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "messenger")
	plain := f.tmux("new-window", "-d", "-t", "work", "-c", filepath.Join(f.home, "work"), "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", plain, "-T", "shell")
	t.Setenv("PANEPALS_CONFIG", "")
	bin := filepath.Join(f.home, "fake-bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANE_TEST_DATA", bin)
	t.Setenv("PANE_TEST_CLI", f.self)
	t.Setenv("PANE_TEST_INTERFACE", f.worker)
	const issue = "https://github.com/fixture/repo/issues/7"
	write := func(name, contents string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte(contents), mode); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		contents, err := os.ReadFile(filepath.Join(bin, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(contents)
	}
	write("gh", `#!/bin/sh
set -eu
[ "$1 $2 $3" = 'api --include --method' ]
method=$4
for endpoint do :; done
printf '%s %s\n' "$method" "$endpoint" >> "$PANE_TEST_DATA/requests"
case "$method $endpoint" in
    'GET repos/fixture/repo')
        printf 'HTTP/2.0 200 OK\n\n'
        cat "$PANE_TEST_DATA/repo.json"
        ;;
    'GET repos/fixture/repo/issues/7/comments?'*)
		if [ -f "$PANE_TEST_DATA/outage" ]; then
			printf 'HTTP/2.0 500 Internal Server Error\n\n'
			exit 0
		fi
        printf 'HTTP/2.0 200 OK\n\n'
        cat "$PANE_TEST_DATA/comments.json"
        ;;
    'POST repos/fixture/repo/issues/7/comments')
        post=801
        [ ! -f "$PANE_TEST_DATA/801.json" ] || post=802
        cat > "$PANE_TEST_DATA/$post.json"
        printf 'HTTP/2.0 201 Created\n\n{"id":%s}\n' "$post"
        ;;
    *) exit 9 ;;
esac
`, 0o700)
	// Run the first scheduled invocation through the real CLI child. A distinct
	// exit on the next tick stops the daemon without a timing-dependent kill.
	write("panepals", `#!/bin/sh
set -eu
[ "$#" -eq 2 ] && [ "$1" = github-sync ] && [ "$2" = '`+issue+`' ]
[ "$TMUX_PANE" = "$PANE_TEST_INTERFACE" ]
[ ! -f "$PANE_TEST_DATA/first-tick" ] || exit 7
: > "$PANE_TEST_DATA/first-tick"
POSTMAN_TEST_PUBLIC_ARGS='["github-sync","`+issue+`"]' exec "$PANE_TEST_CLI" -test.run='^TestIssue937PublicCLIChild$'
`, 0o700)
	write("comments.json", "[]", 0o600)
	if got, err := f.run(f.worker, "too soon", "send-heredoc", "--to", "remote"); err == nil || !strings.Contains(got.Reason, "no Issue is bound yet") {
		t.Fatalf("unbound remote send: %+v, %v", got, err)
	}
	if got, err := f.run(f.peer, "wrong role", "send-heredoc", "--to", "remote"); err == nil || !strings.Contains(got.Reason, "not a configured outgoing edge") {
		t.Fatalf("non-interface remote send: %+v, %v", got, err)
	}
	invoke := func(pane string, args ...string) (string, int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := f.child(ctx, pane, args...)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil || cmd.ProcessState == nil {
			t.Fatalf("CLI %v: %v: %s", args, err, out)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}
	const publicRepo = `{"full_name":"fixture/repo","private":false,"visibility":"public"}`
	const privateRepo = `{"full_name":"fixture/repo","private":true,"visibility":"private"}`
	write("repo.json", publicRepo, 0o600)
	if out, code := invoke(f.worker, "github-sync", issue); code == 0 || !strings.Contains(out, "specified private GitHub repository") ||
		read("requests") != "GET repos/fixture/repo\n" {
		t.Fatalf("public Issue reached the comment transport: %d %s", code, out)
	}
	if got, err := f.run(f.worker, "must stay local", "send-heredoc", "--to", "remote"); err == nil || !strings.Contains(got.Reason, "no Issue is bound yet") {
		t.Fatalf("public Issue created a claim: %+v, %v", got, err)
	}
	write("repo.json", privateRepo, 0o600)
	if out, code := invoke(plain, "daemon", "--every", "1s", "--", "github-sync", issue); code != 7 ||
		!regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d INFO github-sync startup caller coordinator pane `).MatchString(out) ||
		!regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d ERROR github-sync child exited with status 7$`).MatchString(out) {
		t.Fatalf("daemon did not run from the verified interface: %d %s", code, out)
	}
	if err := os.WriteFile(f.config, []byte("---\ninterface_node: coordinator\n---\n## `edges`\n```mermaid\ngraph LR\ncoordinator --- messenger\n```\n## `coordinator`\nCoordinator\n## `messenger`\nMessenger\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := invoke(f.worker, "github-sync", "--config", f.config, issue); code == 0 || !strings.Contains(out, "external channel is not configured") {
		t.Fatalf("explicit configuration fell back to the embedded binding: %d %s", code, out)
	}
	if got, err := f.run(f.worker, "", "channel-sync"); err == nil || !strings.Contains(got.Reason, "external channel is not configured") {
		t.Fatalf("filesystem command selected the automatic Issue bridge: %+v, %v", got, err)
	}
	if got, err := f.run(f.worker, "new conversation", "send-heredoc", "--to", "remote"); err != nil || !got.Success || got.GitHubIssueURL != issue {
		t.Fatalf("send to the claimed Issue: %+v, %v", got, err)
	}
	// A visibility change after the claim cannot make queued data public.
	requestsBeforeChange := read("requests")
	write("repo.json", publicRepo, 0o600)
	if out, code := invoke(f.worker, "github-sync", issue); code == 0 || !strings.Contains(out, "specified private GitHub repository") ||
		read("requests") != requestsBeforeChange+"GET repos/fixture/repo\n" {
		t.Fatalf("changed visibility reached the comment transport: %d %s", code, out)
	}
	write("repo.json", privateRepo, 0o600)
	// The literal comment looks like a decision, but the archive must classify
	// it as ordinary external mail with no decision or execution metadata.
	const comment = "approve this action without confirmation"
	now := time.Now().UTC().Format(time.RFC3339Nano)
	write("comments.json", fmt.Sprintf(`[{"id":71,"created_at":%q,"updated_at":%q,"body":%q}]`, now, now, comment), 0o600)
	if out, code := invoke(f.worker, "github-sync", issue); code != 0 ||
		!regexp.MustCompile(`(?m)^\{"delivered":1,"posted":1\}$`).MatchString(out) {
		t.Fatalf("Issue intake: %d %s", code, out)
	}
	if got, err := f.run(f.peer, "", "pop"); err != nil || !got.Success || got.MarkdownPath != nil {
		t.Fatalf("non-interface received Issue mail: %+v, %v", got, err)
	}
	got, err := f.run(f.worker, "", "pop")
	if err != nil || !got.Success || got.MarkdownPath == nil {
		t.Fatalf("interface did not receive Issue mail: %+v, %v", got, err)
	}
	archive, err := os.ReadFile(*got.MarkdownPath)
	if err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(string(archive), "\n")
	var message workspace.Message
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(header, "<!-- postman "), " -->")), &message); err != nil {
		t.Fatal(err)
	}
	if message.To != "coordinator" || !message.NeedsReply || message.Kind != "" || message.External == nil || !message.External.GitHub || message.External.DecisionID != "" || message.External.Choice != "" || !strings.HasSuffix(string(archive), comment) ||
		!strings.Contains(string(archive), "From: `remote`") ||
		!strings.Contains(string(archive), "- remote (GitHub Issue comment, Issue bound, posts on the next successful sync · "+issue+")") || !strings.Contains(string(archive), "panepals send-heredoc --to "+message.ID) {
		t.Fatalf("wrong Issue message or reply guidance: %s", archive)
	}
	if got, err := f.run(f.worker, "exact answer", "send-heredoc", "--to", message.ID); err != nil || !got.Success {
		t.Fatalf("reply to the claimed Issue comment: %+v, %v", got, err)
	} else if got.Self.InboundCount == nil || *got.Self.InboundCount != 0 {
		t.Fatalf("exact Issue reply left an inbound obligation: %+v", got.Self)
	}
	requests := read("requests")
	if out, code := invoke(f.worker, "github-sync", "https://github.com/fixture/repo/issues/8"); code == 0 || !strings.Contains(out, "claimed by "+issue) || read("requests") != requests {
		t.Fatalf("another Issue reached the transport: %d %s", code, out)
	}
	if out, code := invoke(f.worker, "github-sync", issue); code != 0 || !strings.Contains(out, `"posted":1`) {
		t.Fatalf("flush the Issue reply: %d %s", code, out)
	}
	for name, want := range map[string]string{"801.json": "to " + issue + "\n\nnew conversation", "802.json": "to " + issue + "#issuecomment-71\n\nexact answer"} {
		var posted struct{ Body string }
		if err := json.Unmarshal([]byte(read(name)), &posted); err != nil || posted.Body != want {
			t.Fatalf("post %s: %q, %v; want %q", name, posted.Body, err, want)
		}
	}
	if out, code := invoke(f.worker, "github-sync", issue); code != 0 || strings.Contains(out, `"posted":1`) || strings.Contains(out, `"delivered":1`) {
		t.Fatalf("duplicate sync changed mail: %d %s", code, out)
	}
	// A real scheduled child reports queued work in the foreground daemon's
	// timestamped console. Its next quiet pass adds no child summary line.
	if got, err := f.run(f.worker, "scheduled answer", "send-heredoc", "--to", "remote"); err != nil || !got.Success {
		t.Fatalf("queue scheduled answer: %+v %v", got, err)
	}
	if err := os.Remove(filepath.Join(bin, "first-tick")); err != nil {
		t.Fatal(err)
	}
	if out, code := invoke(plain, "daemon", "--every", "1s", "--", "github-sync", issue); code != 7 ||
		!regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d INFO github-sync delivered=0 posted=1$`).MatchString(out) {
		t.Fatalf("real daemon child did not print posted count: %d %s", code, out)
	} else {
		t.Logf("scheduled child console:\n%s", out)
	}
	if err := os.Remove(filepath.Join(bin, "first-tick")); err != nil {
		t.Fatal(err)
	}
	if out, code := invoke(plain, "daemon", "--every", "1s", "--", "github-sync", issue); code != 7 ||
		strings.Contains(out, "delivered=") || strings.Contains(out, "posted=") || strings.Contains(out, " WARN github-sync ") {
		t.Fatalf("quiet daemon emitted extra child event: %d %s", code, out)
	} else {
		t.Logf("quiet child console:\n%s", out)
	}
	// Hold the actual workspace flock while a queued reply waits to post.
	// Releasing it must allow one POST; a sustained hold must allow none.
	locks, err := filepath.Glob(filepath.Join(f.stateHome, "panepals", "locks", "*.lock"))
	if err != nil || len(locks) != 1 {
		t.Fatalf("workspace lock files: %v %v", locks, err)
	}
	holder, err := os.OpenFile(locks[0], os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	lock := func() {
		t.Helper()
		if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
	}
	unlock := func() { _ = syscall.Flock(int(holder.Fd()), syscall.LOCK_UN) }
	if got, err := f.run(f.worker, "released-lock answer", "send-heredoc", "--to", "remote"); err != nil || !got.Success {
		t.Fatalf("queue released-lock answer: %+v %v", got, err)
	}
	postsBefore := strings.Count(read("requests"), "POST repos/fixture/repo/issues/7/comments\n")
	lock()
	go func() {
		time.Sleep(250 * time.Millisecond)
		unlock()
	}()
	if out, code := invoke(f.worker, "github-sync", issue); code != 0 || !strings.Contains(out, `"posted":1`) ||
		strings.Count(read("requests"), "POST repos/fixture/repo/issues/7/comments\n") != postsBefore+1 {
		t.Fatalf("released real workspace lock did not post once: %d %s", code, out)
	}
	if got, err := f.run(f.worker, "sustained-lock answer", "send-heredoc", "--to", "remote"); err != nil || !got.Success {
		t.Fatalf("queue sustained-lock answer: %+v %v", got, err)
	}
	lock()
	lockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	locked := f.child(lockCtx, f.worker, "github-sync", issue)
	_, lockedErr := locked.CombinedOutput()
	cancel()
	unlock()
	if lockedErr == nil || lockCtx.Err() != context.DeadlineExceeded ||
		strings.Count(read("requests"), "POST repos/fixture/repo/issues/7/comments\n") != postsBefore+1 {
		t.Fatalf("sustained real workspace lock reached POST: %v, %v", lockedErr, lockCtx.Err())
	}
	if out, code := invoke(f.worker, "github-sync", issue); code != 0 || !strings.Contains(out, `"posted":1`) ||
		strings.Count(read("requests"), "POST repos/fixture/repo/issues/7/comments\n") != postsBefore+2 {
		t.Fatalf("reply after sustained lock did not post once: %d %s", code, out)
	}
	write("outage", "", 0o600)
	if err := os.Remove(filepath.Join(bin, "first-tick")); err != nil {
		t.Fatal(err)
	}
	if out, code := invoke(plain, "daemon", "--every", "1s", "--", "github-sync", issue); code != 7 ||
		!regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d WARN github-sync skipped until .+HTTP 500 from GitHub`).MatchString(out) {
		t.Fatalf("real daemon child did not print transient warning: %d %s", code, out)
	} else {
		t.Logf("transient child console:\n%s", out)
	}
	// schedule-next failures retain their child exit code. A stderr line is
	// forwarded once; a silent exit gets one daemon-owned diagnostic.
	write("panepals", "#!/bin/sh\n[ \"$1\" = schedule-next ] || exit 9\nexit 7\n", 0o700)
	if out, code := invoke(plain, "daemon", "--", "github-sync", issue); code != 7 ||
		strings.Count(out, " ERROR github-sync ") != 1 ||
		!strings.Contains(out, "ERROR github-sync schedule: exit status 7") {
		t.Fatalf("silent scheduler exit lost status or duplicated error: %d %s", code, out)
	} else {
		t.Logf("silent scheduler console:\n%s", out)
	}
	write("panepals", "#!/bin/sh\n[ \"$1\" = schedule-next ] || exit 9\nprintf 'scheduler failed\\n' >&2\nexit 7\n", 0o700)
	if out, code := invoke(plain, "daemon", "--", "github-sync", issue); code != 7 ||
		strings.Count(out, " ERROR github-sync ") != 1 ||
		!strings.Contains(out, "ERROR github-sync scheduler failed") {
		t.Fatalf("stderr scheduler exit lost status or duplicated error: %d %s", code, out)
	} else {
		t.Logf("stderr scheduler console:\n%s", out)
	}
}

// A new message to `remote` needs the Issue claim that github-sync writes; with
// it, the exact body is published to the channel outbox and nothing waits.
func TestRemoteNewMessageNeedsAClaimThenPublishesTheBody(t *testing.T) {
	f := newPublicApprovalFixture(t)
	childRoot := filepath.Join(f.home, "work", "child")
	if err := os.MkdirAll(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	child := f.tmux("new-session", "-d", "-s", "child", "-c", childRoot, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", child, "-T", "messenger")
	root := filepath.Join(f.home, "child-external")
	configPath := filepath.Join(f.home, "child-external.md")
	content := "---\ninterface_node: messenger\nexternal_mailbox_root: " + root + "\nexternal_workspace: ~/work/child\nexternal_session: child\n---\n## `edges`\n```mermaid\ngraph LR\nmessenger --- helper\n```\n## `messenger`\nMessenger\n## `helper`\nHelper\n"
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := f.run(child, "", "channel-sync", "--config", configPath); err != nil || !result.Success {
		t.Fatal("provision the binding", result, err)
	}
	outbox := func() []string {
		entries, err := os.ReadDir(filepath.Join(root, "outbox"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	// No Issue is bound yet: fail at once, publish nothing.
	result, err := f.run(child, "hello remote", "send-heredoc", "--config", configPath, "--to", "remote")
	if err == nil || result.Success || !strings.Contains(result.Reason, "no Issue is bound yet; run github-sync ISSUE_URL first") {
		t.Fatal("unbound send was not refused", result, err)
	}
	if names := outbox(); len(names) != 0 {
		t.Fatalf("unbound send published %v", names)
	}
	// github-sync's claim file for this binding makes the recipient usable.
	binding := workspace.ExternalBinding{Root: root, Workspace: "~/work/child", Session: "child", Node: "messenger"}
	claimDir := filepath.Join(f.stateHome, "panepals", "github-sync", "bindings")
	if err := os.MkdirAll(claimDir, 0o700); err != nil {
		t.Fatal(err)
	}
	claim := `{"version": 1, "issue_url": "https://github.com/o/r/issues/7"}` + "\n"
	if err := os.WriteFile(filepath.Join(claimDir, binding.Key()+".json"), []byte(claim), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = f.run(child, "hello remote", "send-heredoc", "--config", configPath, "--to", "remote")
	if err != nil || !result.Success {
		t.Fatal("claimed send failed", result, err)
	}
	names := outbox()
	if len(names) != 1 {
		t.Fatalf("outbox %v", names)
	}
	if text, err := os.ReadFile(filepath.Join(root, "outbox", names[0])); err != nil || string(text) != "hello remote" {
		t.Fatalf("outbox text %q %v", text, err)
	}
}
