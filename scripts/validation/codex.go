package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var smokeID = regexp.MustCompile("SMOKE_ROLE=([a-zA-Z0-9_-]+) NONCE=([a-f0-9]+)")

// Replace model decisions only. The real client still has to submit and run the tool.
func modelServer(fixed string, observe func(object)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req object
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad input", 400)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/input_tokens") {
			_ = json.NewEncoder(w).Encode(object{"input_tokens": 0})
			return
		}
		text := encoded(req)
		match := smokeID.FindStringSubmatch(text)
		if match == nil {
			http.Error(w, "missing fixture identity", 400)
			return
		}
		if observe != nil {
			observe(req)
		}
		role, id := match[1], match[2]
		done := map[string]bool{}
		for _, v := range list(req, "input") {
			m, _ := v.(object)
			if m["type"] == "function_call_output" {
				done[str(m, "call_id")] = true
			}
		}
		prefix := "smoke-" + role + "-"
		phase := "setup"
		for i := range strings.Count(text, noticeHead) {
			phase = fmt.Sprint(i)
			if !done[prefix+phase] {
				break
			}
		}
		call := prefix + phase
		var item object
		if done[call] {
			item = object{"type": "message", "role": "assistant", "id": "msg-" + nonce(), "content": []object{{"type": "output_text", "text": "SMOKE_IDLE " + role + " " + id}}}
		} else {
			cmd := fixed
			if cmd == "" {
				cmd = shell(executable(), "actor", phase, id)
			}
			item = object{"type": "function_call", "call_id": call, "name": "exec_command", "arguments": encoded(object{"cmd": cmd, "yield_time_ms": 10000, "max_output_tokens": 30000, "login": false})}
			for _, v := range list(req, "tools") {
				t, _ := v.(object)
				if t["type"] == "namespace" && t["name"] == "functions" {
					item["namespace"] = "functions"
				}
			}
		}
		rid := "resp-" + nonce()
		w.Header().Set("Content-Type", "text/event-stream")
		for _, evt := range []object{{"type": "response.created", "response": object{"id": rid}}, {"type": "response.output_item.done", "item": item}, {"type": "response.completed", "response": object{"id": rid, "usage": object{"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}}}} {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", encoded(evt))
		}
	}))
}

func provider(url string) string {
	return "\n[model_providers.fixture]\nname = \"PanePals fixture\"\nwire_api = \"responses\"\nrequires_openai_auth = false\nbase_url = " + encoded(url+"/v1") + "\n"
}

func (o options) setupCodex(f *fixture) func() {
	ch := f.vars["CODEX_HOME"]
	mkdir(ch)
	cfg := "model = " + encoded(o.model) + "\nmodel_reasoning_effort = \"medium\"\n[tui]\nterminal_title = []\n[shell_environment_policy]\ninherit = \"all\"\n"
	for _, d := range []string{f.work, f.work + "/child"} {
		cfg += "[projects." + encoded(d) + "]\ntrust_level = \"trusted\"\n"
	}
	stop := func() {}
	if o.mode == "mock" {
		s := modelServer("", nil)
		stop = s.Close
		cfg = "model_provider = \"fixture\"\n" + cfg + provider(s.URL)
	} else {
		home := os.Getenv("CODEX_HOME")
		if home == "" {
			home = os.Getenv("HOME") + "/.codex"
		}
		if exists(home + "/auth.json") {
			check(os.Symlink(abs(home+"/auth.json"), ch+"/auth.json"))
		}
	}
	write(ch+"/config.toml", cfg)
	return stop
}

func (o options) codexArgs(role, id string) []string {
	prompt := "Isolated PanePals notification smoke. SMOKE_ROLE=" + role + " NONCE=" + id + ". Run " + shell(executable(), "actor", "setup", id) + " once. For each submitted notification run " + shell(executable(), "actor", "notice", id) + ". Never poll or modify project files."
	return []string{lookup(o.codex), "--no-daemon", "--no-alt-screen", "--model", o.model, "--dangerously-bypass-approvals-and-sandbox", prompt}
}

func observe(req object, path, delivery, call string) object {
	expected := read(path)
	p := object{"status": "incomplete", "archive": path, "archive_sha256": digest(expected), "archive_bytes": len(expected), "call_id": call, "delivery": delivery}
	fail := func(reason string) object { p["reason"] = reason; return p }
	var matches []string
	for _, v := range list(req, "input") {
		m, _ := v.(object)
		if m["type"] == "function_call_output" && m["call_id"] == call {
			matches = append(matches, str(m, "output"))
		}
	}
	if len(matches) != 1 {
		return fail("missing or ambiguous tool result")
	}
	body := matches[0]
	if strings.HasPrefix(body, "Chunk ID: ") {
		parts := strings.SplitN(body, "\n", 6)
		if len(parts) != 6 || !strings.HasPrefix(parts[1], "Wall time: ") || !strings.HasPrefix(parts[3], "Original token count: ") || parts[4] != "Output:" {
			return fail("unrecognized Codex tool wrapper")
		}
		if parts[2] != "Process exited with code 0" {
			return fail("tool command failed")
		}
		body = parts[5]
		if strings.HasPrefix(body, "Warning: truncated output ") {
			return fail("tool result is truncated")
		}
	} else {
		var wrapper object
		if json.Unmarshal([]byte(body), &wrapper) == nil {
			if wrapper["exit_code"] != float64(0) {
				return fail("tool command failed")
			}
			body = str(wrapper, "output")
		}
	}
	if delivery == "pop" {
		var m object
		if json.Unmarshal([]byte(body), &m) != nil || m["markdown_absolute_path"] != path {
			return fail("pop result lacks exact archive path or markdown")
		}
		body = str(m, "markdown")
	} else if delivery != "read" {
		return fail("unknown delivery mode")
	}
	p["presented_sha256"] = digest(body)
	p["presented_bytes"] = len(body)
	if body != expected {
		i := 0
		for i < min(len(body), len(expected)) && body[i] == expected[i] {
			i++
		}
		p["first_difference"] = i
		return fail("presented content differs from archive")
	}
	p["status"] = "complete"
	return p
}

func visibility() {
	for _, name := range []string{"read-intact", "pop-intact", "read-omitted", "pop-omitted", "read-over-cap", "read-failed"} {
		probe(name)
	}
}

func probe(name string) {
	dir, e := os.MkdirTemp("", "pp-visible-")
	check(e)
	defer os.RemoveAll(dir)
	mode, kind, _ := strings.Cut(name, "-")
	common := strings.Repeat("Common role, route and reply instruction.\n", 150)
	original := "<!-- postman synthetic archive -->\n## Recipient Instructions\n" + common + "COMMON_MIDDLE_START\n" + common + "COMMON_MIDDLE_END\n" + common + "## Sender Message\nPlease carry the complete request.\nEOF_MARKER\n"
	if kind == "over-cap" {
		original += strings.Repeat(common, 6)
	}
	archivePath := filepath.Join(dir, "m-synthetic.md")
	write(archivePath, original)
	body := original
	if kind == "omitted" {
		body = original[:strings.Index(original, "COMMON_MIDDLE_START")] + original[strings.Index(original, "COMMON_MIDDLE_END"):]
	}
	if mode == "pop" {
		body = encoded(object{"markdown_absolute_path": archivePath, "markdown": body})
	}
	write(dir+"/output", body)
	cmd := "cat " + quote(dir+"/output")
	if kind == "failed" {
		cmd = "false"
	}
	results := make(chan object, 16)
	server := modelServer(cmd, func(req object) {
		r := observe(req, archivePath, mode, "smoke-builder-setup")
		if r["reason"] != "missing or ambiguous tool result" {
			select {
			case results <- r:
			default:
			}
		}
	})
	defer server.Close()
	write(dir+"/.codex/config.toml", "model_provider = \"fixture\"\nmodel = \"gpt-6-luna\"\n"+provider(server.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := command(ctx, dir, env{"HOME": dir, "CODEX_HOME": dir + "/.codex", "XDG_STATE_HOME": dir + "/state", "XDG_CONFIG_HOME": dir + "/config", "XDG_CACHE_HOME": dir + "/cache", "XDG_DATA_HOME": dir + "/data"}, lookup("codex"), "exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only", "-C", dir, "SMOKE_ROLE=builder NONCE=abcd. Follow the mock tool call, then finish.")
	check(c.Run())
	server.Close()
	require(len(results) == 1, "missing/ambiguous observation")
	r := <-results
	require((r["status"] == "complete") == (kind == "intact"), "%s %v", name, r)
	if kind == "failed" {
		require(r["reason"] == "tool command failed", "failed tool")
	}
	if kind == "omitted" {
		require(r["reason"] == "presented content differs from archive", "wrong negative control")
	}
	fmt.Println(encoded(r))
}
