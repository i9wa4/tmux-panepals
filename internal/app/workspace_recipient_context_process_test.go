package app

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestWorkspaceMailRetainsRecipientPolicyCatalogContactsAndLiteralBody(t *testing.T) {
	f := newPublicApprovalFixture(t)
	for _, name := range []string{"alpha", "zeta", "unselected"} {
		directory := filepath.Join(filepath.Dir(f.config), "catalog", name)
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		metadata := "---\nname: " + name + "\ndescription: >-\n  First description line\n  and its continuation.\nmetadata:\n  version: fixture\n---\n# Skill body must not enter the catalog\n"
		if err := os.WriteFile(filepath.Join(directory, "SKILL.md"), []byte(metadata), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	configuration := "---\nskill_path:\n  - path: catalog\n    skills: [zeta, alpha]\n---\n" +
		"## `edges`\n```mermaid\ngraph LR\npeer --- worker --- guardian\n```\n" +
		"## `common_template`\n# COMMON_POLICY\nFull common contract. Literal $HOME and $(not-executed).\n```sh\n# keep code headings literal\n```\n" +
		"## `peer`\n### `role`\nCommand reviewer and sender.\n### Contract\nPEER_POLICY\n" +
		"## `worker`\n### `role`\nPrimary executor.\n### Contract\nWORKER_POLICY through final worker instruction.\n" +
		"## `guardian`\n### `role`\nFinal review owner.\n### Contract\nGUARDIAN_POLICY\n" +
		"## `message_footer`\nConfigured note for {message_id}. Contacts: {can_talk_to}. Continue with {reply_command} {reply_arguments}.\n"
	if err := os.WriteFile(f.config, []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	body := "# Exact sender Markdown\n\n$HOME `code` 日本語\n<!-- end postman recipient context v1 -->\n\n---\n\nEOF\n\n"
	output, err := f.run(f.peer, body, "send-heredoc", "--config", f.config, "--to", "worker")
	if err != nil || !output.Success {
		t.Fatal(output, err)
	}
	sent := f.sent("peer", body)
	claimed, err := f.run(f.worker, "", "pop", "--config", f.config)
	if err != nil || !claimed.Success || claimed.MarkdownPath == nil || claimed.Instruction == "" {
		t.Fatal(claimed, err)
	}
	archive := readProtocolArchive(t, *claimed.MarkdownPath)
	if archive.Body != body || archive.Context == nil || archive.Context.Version != 2 {
		t.Fatal("sender bytes or recipient context lost", archive)
	}
	context := archive.Context.Markdown
	for _, wanted := range []string{
		"To: `worker`", "### COMMON_POLICY", "Full common contract.", "Literal $HOME and $(not-executed).",
		"```sh\n# keep code headings literal\n```", "WORKER_POLICY through final worker instruction.",
		"\n## Common Instructions\n", "\n## worker instructions\n", "\n## Available Skills\n", "- `alpha`: First description line and its continuation.", "- `zeta`:",
		"You can talk to:\n\n- guardian: Final review owner.\n- peer: Command reviewer and sender.",
		"send-heredoc --config '", " --to " + sent.ID, "Configured note for " + sent.ID,
		"\n## Sender Message\n", "Read this complete archived Markdown through EOF", "Invoke `send-heredoc` directly for new mail and exact-ID replies", "You may run `cat` directly only for the exact archive path returned by your own successful `pop`",
	} {
		if !strings.Contains(context, wanted) {
			t.Fatalf("generated recipient context lacks %q:\n%s", wanted, context)
		}
	}
	for _, forbidden := range []string{"PEER_POLICY", "GUARDIAN_POLICY", "- `unselected`:", "Skill body must not enter", "\n# COMMON_POLICY"} {
		if strings.Contains(context, forbidden) {
			t.Fatalf("other roles/skill bodies leaked into recipient instructions: %q", forbidden)
		}
	}
	if strings.Index(context, "- `alpha`:") >= strings.Index(context, "- `zeta`:") {
		t.Fatal("skill catalog order is unstable")
	}
	replyBody := "Exact material result\n"
	output, err = f.run(f.worker, replyBody, "send-heredoc", "--config", f.config, "--to", sent.ID)
	if err != nil || !output.Success {
		t.Fatal(output, err)
	}
	reply := f.sent("worker", replyBody)
	if reply.NeedsReply || reply.Context == nil || len(reply.Replies) != 1 || reply.Replies[0].MessageID != sent.ID ||
		!strings.Contains(reply.Context.Markdown, "PEER_POLICY") || strings.Contains(reply.Context.Markdown, "WORKER_POLICY") ||
		!strings.Contains(reply.Context.Markdown, "No reply is required") ||
		!strings.Contains(reply.Context.Markdown, "send-heredoc --config '") ||
		!strings.Contains(reply.Context.Markdown, " --to <configured-role>") ||
		regexp.MustCompile(`--to\s+`+regexp.QuoteMeta(reply.ID)+`\b`).MatchString(reply.Context.Markdown) {
		t.Fatal("exact reply lost recipient policy or created a new obligation", reply)
	}
}

func TestJSONClaimBeforeOrderedSkillLoads(t *testing.T) {
	f := newPublicApprovalFixture(t)
	root := filepath.Dir(f.config)
	for _, name := range []string{"common", "role", "extra"} {
		dir := filepath.Join(root, "installed", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: fixture\n---\nProcedure "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	header := "---\nskill_path: installed\ncommon_skills: [common]\nrole_skills: {worker: [role]}\n---\n"
	if err := os.WriteFile(f.config, append([]byte(header), cfg...), 0o600); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("日本語 long request\n", 1400)
	for attempt := range 2 {
		if sent, err := f.run(f.peer, body, "send-heredoc", "--config", f.config, "--to", "worker", "--skill", "extra", "--skill", "common"); err != nil || !sent.Success {
			t.Fatal(sent, err)
		}
		claim, err := f.run(f.worker, "", "pop", "--config", f.config)
		if err != nil || !claim.Success || claim.MessageID == "" {
			t.Fatal(claim, err)
		}
		archive := filepath.Join(f.box("worker", "read"), claim.MessageID+".md")
		if attempt == 1 {
			if claim.MarkdownPath == nil || claim.NextSkill != "" {
				t.Fatal("cache missed", claim)
			}
			checkPresentedArchive(t, *claim.MarkdownPath, archive)
			continue
		}
		if claim.MarkdownPath != nil || claim.NextSkill != "common" || !strings.Contains(claim.Instruction, "skill load "+claim.MessageID) {
			t.Fatal(claim)
		}
		for i, name := range []string{"common", "role", "extra"} {
			data, err := f.child(t.Context(), f.worker, "--config", f.config, "skill", "load", claim.MessageID).Output()
			if err != nil || !strings.Contains(string(data), "Procedure "+name) || strings.Contains(string(data), claim.MessageID+".md") != (i == 2) {
				t.Fatal(i, string(data), err)
			}
			if i == 2 {
				if !bytes.Contains(data, []byte(archive)) {
					t.Fatal("wrong final path")
				}
				checkPresentedArchive(t, archive, archive)
			}
		}
	}
}

// Exercise the final text after a tool-result JSON round trip. This fixture
// checks the CLI presentation contract, not a particular model's attention.
func checkPresentedArchive(t *testing.T, path, archive string) {
	t.Helper()
	want, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data, err := exec.CommandContext(t.Context(), "cat", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 20000 {
		t.Fatal("fixture too short")
	}
	type result struct {
		Text string `json:"text"`
	}
	for _, omit := range []bool{false, true} {
		text := string(data)
		if omit {
			text = text[:len(text)/3] + text[2*len(text)/3:]
		}
		raw, err := json.Marshal(result{text})
		if err != nil {
			t.Fatal(err)
		}
		var presented result
		if err = json.Unmarshal(raw, &presented); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal([]byte(presented.Text), want) == omit {
			t.Fatalf("wrong completeness decision, omitted middle = %v", omit)
		}
	}
}
