package main

import (
	"strings"
	"testing"
)

func rejects(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("accepted invalid fixture")
		}
	}()
	fn()
}

func TestNoticeEvidence(t *testing.T) {
	if !strings.Contains(read("../../internal/workspace/notification.go"), notice) {
		t.Fatal("notice drift")
	}
	n := "<!-- message start --> Hello, builder! " + notice + " <!-- end of message -->"
	if notices(n+"\n"+n, "builder") != 2 {
		t.Fatal("lost concatenated notice")
	}
	for _, bad := range []string{n[:30], n[30:], n + "garbage", strings.Replace(n, "builder", "other", 1)} {
		rejects(t, func() { notices(bad, "builder") })
	}
}

func TestPartialTrace(t *testing.T) {
	dir := t.TempDir()
	scope := dir + "/team-root"
	mkdir(scope)
	write(scope+"/builder.input.jsonl", noticeHead+noticeHead)
	write(scope+"/builder.actions.jsonl", "{\"hint\":\"m1\"}\n{\"hint\":")
	write(scope+"/builder.claim.m1.json", "{}")
	if s, c, p := scopeCounts(scope); s != 2 || c != 1 || p != 1 {
		t.Fatal(s, c, p)
	}
	report := object{}
	traceFailures(dir, report)
	events := report["hop_events"].([]object)
	issues := report["hop_trace_errors"].([]object)
	if len(events) != 1 || events[0]["message_id"] != "m1" || len(issues) != 1 || issues[0]["line"] != 2 {
		t.Fatal(report)
	}
}

func TestTeamPolicy(t *testing.T) {
	raw := read("../../testdata/config/recursive.md")
	compiled := compilePolicy(raw)
	if !strings.Contains(compiled, "interface_node: messenger") {
		t.Fatal("missing interface")
	}
	rejects(t, func() { compilePolicy(compiled) })
	rejects(t, func() { compilePolicy("---\nfoo: bar\n---\n") })
	rejects(t, func() { compilePolicy(raw + "\n## `messenger`\na") })
	roles, text := policy("## `messenger`\n### title\n~~~\n## `ignored`\n~~~")
	if len(roles) != 1 || !strings.Contains(text, "\ntitle\n~~~\n## `ignored`") {
		t.Fatal(text)
	}
	order, parents := tree("branch", 6)
	if len(order) != 8 || parents["team-b2"] != "team-b1" || parents["team-a5"] != "team-a4" {
		t.Fatal(parents)
	}
}

func TestArchive(t *testing.T) {
	path := t.TempDir() + "/mail.md"
	for _, version := range []int{1, 2} {
		tail, tag := "", ""
		ctx := object{"version": version}
		if version == 2 {
			tail = "end"
			tag = "3\n"
			ctx["body_offset"] = 3
		}
		ctx["bytes"] = 3 + len(tail)
		ctx["sha256"] = digest(tag + "abc" + tail)
		put := func() { write(path, "<!-- postman "+encoded(object{"context": ctx})+" -->\n\nabc本文"+tail) }
		put()
		if archive(path)["body"] != "本文" {
			t.Fatal("body mismatch")
		}
		ctx["sha256"] = "bad"
		put()
		rejects(t, func() { archive(path) })
	}
}

func TestMailVisibility(t *testing.T) {
	path := t.TempDir() + "/mail.md"
	mail := strings.Repeat("長い文\n", 500) + "EOF\n"
	write(path, mail)
	item := func(body string) object {
		return object{"type": "function_call_output", "call_id": "read", "output": body}
	}
	verify := func(mode, want string, items ...any) {
		t.Helper()
		got := observe(object{"input": items}, path, mode, "read")
		if got["status"] != want {
			t.Fatal(got)
		}
	}
	wrapper := "Chunk ID: id\nWall time: 1\nProcess exited with code 0\nOriginal token count: 1\nOutput:\n"
	verify("read", "complete", item(mail))
	verify("read", "complete", item(wrapper+mail))
	verify("read", "incomplete", item(wrapper+"Warning: truncated output (original token count: 2)\n"+mail))
	verify("read", "incomplete", item(mail[:100]+mail[200:]))
	verify("read", "incomplete", item(mail), item(mail))
	verify("read", "incomplete")
	for _, code := range []int{0, 1} {
		body := encoded(object{"markdown_absolute_path": path, "markdown": mail})
		verify("pop", []string{"complete", "incomplete"}[code], item(encoded(object{"exit_code": code, "output": body})))
	}
}
