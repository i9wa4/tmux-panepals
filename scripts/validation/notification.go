package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

func lookup(name string) string { p, e := exec.LookPath(name); check(e); return abs(p) }
func configText(f *fixture, roles []string, cross, approval bool, source string) string {
	if source != "" {
		s := read(source)
		for _, n := range []string{"postman-usage", "panepals-send-message"} {
			write(f.root+"/skills/"+n+"/SKILL.md", "---\nname: "+n+"\ndescription: Fixed metadata for deterministic notification fixtures.\n---\n")
		}
		return strings.ReplaceAll(s, "/nonexistent/postman-regression-do-not-open-catalog", f.root+"/skills")
	}
	if cross {
		return "---\ninterface_node: gateway\n---\n## 1. `edges`\n```mermaid\ngraph LR\ngateway\nclass gateway interface_node\n```\n## 2. `gateway`\nRoute to the nearest live gateway.\n"
	}
	s := "## 1. `edges`\n```mermaid\ngraph LR\ncoordinator --- " + roles[1] + "\n"
	for _, role := range roles[2:] {
		s += role + " --- approver\n"
	}
	if approval {
		s += "class approver command_approver_node\n"
	}
	return s + "```\n\n## 2. `common_template`\nShared instructions are not a node.\n\n## 3. `message_footer`\nPresentation text is not a node.\n"
}

func failActor(dir string) {
	if paths := glob(dir + "/*.error.txt"); len(paths) > 0 {
		panic(paths[0] + ": " + read(paths[0]))
	}
}

func (o options) notify(f *fixture, name, editor string, report object) {
	cross := name == "parent-child" || name == "child-parent"
	approval := name == "approval" || name == "rejected" || name == "approval-burst"
	roles := []string{"coordinator", "builder"}
	if approval {
		roles[1] = "approver"
	}
	if name == "approval-burst" {
		roles = append(roles, "builder-a", "builder-b", "builder-c")
	}
	from, to := roles[0], roles[1]
	if name == "child-parent" {
		from, to = to, from
	}
	f.vars["POSTMAN_SMOKE_INITIATOR"] = from
	config := configText(f, roles, cross, approval, o.config)
	write(f.home+"/.config/panepals/panepals.md", config)
	if o.config != "" {
		report["topology_source"] = abs(o.config)
		report["topology_sha256"] = digest(config)
	}
	if o.agent == "codex" {
		stop := o.setupCodex(f)
		defer stop()
	}
	await := func(label string, ok func() bool) {
		wait(time.Now().Add(o.timeout()), label, func() bool { failActor(f.proof); return ok() })
	}
	panes, native, sessions, ids := env{}, env{}, env{}, env{}
	ready := map[string]object{}
	for i, role := range roles {
		dir := f.work
		session := "work"
		native[role] = role
		if cross {
			native[role] = "gateway"
			if role == "builder" {
				session = "child"
				dir += "/child"
				mkdir(dir)
			}
		}
		sessions[role] = session
		args := []string{"new-session", "-d", "-s", session}
		if i > 0 && !cross {
			args = []string{"split-window", "-d", "-t", panes[roles[0]]}
		}
		pane := f.tmux(append(args, "-c", dir, "-P", "-F", "#{pane_id}", "exec sleep 600")...)
		panes[role] = pane
		if i == 0 {
			f.tmux("set-option", "-g", "default-shell", lookup("bash"))
		}
		f.tmux("set-option", "-t", session, "remain-on-exit", "on")
		f.tmux("resize-window", "-t", pane, "-x", "240", "-y", "60")
		f.tmux("select-pane", "-t", pane, "-T", native[role])
		id := nonce()
		ids[role] = id
		launch := []string{"env", "POSTMAN_SMOKE_ROLE=" + role, "POSTMAN_SMOKE_NATIVE_ROLE=" + native[role], "POSTMAN_SMOKE_CONVERSATION=" + nonce()}
		if o.agent == "codex" {
			launch = append(launch, o.codexArgs(role, id)...)
		} else {
			launch = append(launch, executable(), "terminal", id, editor)
		}
		f.tmux("respawn-pane", "-k", "-t", pane, "-c", dir, "exec "+shell(launch...))
		path := f.proof + "/" + role + ".ready.json"
		await(role+" setup", func() bool { return exists(path) })
		ready[role] = decode(read(path))
	}
	report["conversations"] = ready
	if name == "disabled" {
		f.tmux("copy-mode", "-t", panes[to])
	}
	if name == "busy" {
		await("busy", func() bool { return exists(f.proof + "/busy") })
	}
	claims := func() []string { return glob(f.proof + "/*.claim.*.json") }
	if approval {
		o.approvals(f, name, panes, report)
	} else {
		n := 1
		if name == "concurrent" || name == "absorbed-enter" {
			n = 2
		}
		target := to
		if cross {
			target = sessions[to] + ":" + native[to]
		}
		sends := make([]object, n)
		send := func(i int) {
			body := "Smoke ping " + nonce() + "; full archive read required.\nUnicode 日本語\nEOF_MARKER\n"
			start := time.Now()
			res := decode(f.cli(panes[from], body, "send-heredoc", "--to", target))
			res["seconds"] = time.Since(start).Seconds()
			res["mail_evidence"] = sent(f.state, native[from], body, "")
			sends[i] = res
		}
		if name == "concurrent" {
			parallel(n, func(i int) { time.Sleep(time.Duration(i) * 300 * time.Millisecond); send(i) })
		} else {
			for i := range n {
				send(i)
			}
		}
		report["sends"] = sends
		if name == "absorbed-enter" || name == "disabled" || o.baseline {
			status := "unavailable"
			if name == "absorbed-enter" {
				status = "unknown"
				obs := decode(read(f.proof + "/builder.absorbed.json"))
				require(obs["enter_count"] == float64(6) && strings.Count(str(obs, "draft"), "Hello, builder! You've got mail.") == 2, "incorrect retry bound")
			}
			time.Sleep(500 * time.Millisecond)
			require(len(claims()) == 0, "unexpected claim")
			for _, s := range sends {
				require(sub(s, "notification")["status"] == status && len(workspaceFiles(f.state, "agents/*/inbox/"+str(sub(s, "mail_evidence"), "id")+".md")) == 1, "negative control lost durable mail")
			}
		} else {
			if name == "busy" {
				time.Sleep(time.Second)
				require(len(claims()) == 0, "busy actor consumed early")
				write(f.proof+"/release", "")
				report["queued_while_busy"] = true
			}
			for count := 1; count <= 4; count++ {
				await(fmt.Sprintf("claim %d", count), func() bool { return len(claims()) >= count })
			}
			require(len(claims()) == 4, "wrong claim count")
			byID := map[string]object{}
			for _, path := range claims() {
				p := decode(read(path))
				byID[str(sub(p, "message"), "id")] = p
			}
			for _, s := range sends {
				current := sub(s, "mail_evidence")
				for range 4 / n {
					id := str(current, "id")
					proof := byID[id]
					require(proof != nil, "missing or repeated hop %s", id)
					delete(byID, id)
					current = sub(sub(proof, "send"), "mail_evidence")
				}
			}
			if o.agent == "fixture" {
				for _, r := range roles {
					require(strings.Count(read(f.proof+"/"+r+".input.jsonl"), noticeHead) == 2, "incorrect notice count for %s", r)
				}
			}
			if name == "newline-retry" || name == "concurrent" && o.agent == "fixture" {
				count := decode(read(f.proof + "/builder.absorbed.json"))["enter_count"].(float64)
				require(count > 0, "missing absorbed Enter")
				if name == "newline-retry" {
					keys := strings.Split(strings.TrimSpace(read(f.proof+"/builder.keys.jsonl")), "\n")
					require(count == 2 && len(keys) >= 4 && len(keys) <= 6, "newline retry count")
					last := -1.0
					for _, line := range keys {
						at := decode(line)["at"].(float64)
						require(at-last >= 0.59, "rapid Enter")
						last = at
					}
				}
			}
		}
	}
	if o.agent == "fixture" {
		await("terminal idle", func() bool {
			for _, role := range roles {
				p := f.proof + "/" + role + ".terminal-progress.json"
				if !exists(p) {
					return false
				}
				m := decode(read(p))
				if m["nonce"] != ids[role] || m["submitted"] != m["completed"] {
					return false
				}
			}
			return true
		})
	}
	var proofs []object
	for _, path := range claims() {
		p := decode(read(path))
		role := str(p, "role")
		require(p["conversation_id"] == ready[role]["conversation_id"] && p["context_nonce"] == ids[role] && digest(read(str(p, "archive"))) == p["full_archive_sha256"], "wrong conversation or archive")
		msg := sub(p, "message")
		reply := sub(sub(p, "send"), "mail_evidence")
		if p["send_kind"] == "reply" {
			require(correlated(msg, reply), "uncorrelated reply")
		} else if reply != nil {
			require(reply["needs_reply"] == true, "expected new request")
		}
		proofs = append(proofs, p)
	}
	report["claims"] = proofs
	if name == "rally" {
		report["final_refresh"] = decode(f.cli(panes[from], "", "get-status", "--refresh"))
		status := decode(f.cli(panes[from], "", "get-status"))
		report["final_status"] = status
		for _, s := range list(status, "sessions") {
			for _, w := range list(s.(object), "windows") {
				for _, p := range list(w.(object), "panes") {
					if row := sub(p.(object), "status"); row != nil {
						require(row["unread_count"] != nil, "missing mailbox status")
					}
				}
			}
		}
	}
}

func correlated(m, r object) bool {
	for _, v := range list(r, "replies") {
		ref := v.(object)
		if ref["message_id"] == m["id"] && str(ref, "input_request_id") == str(m, "input_request_id") {
			return true
		}
	}
	return r["reply_to"] == m["id"] && str(r, "fills_input_request_id") == str(m, "input_request_id")
}

func execute(ctx context.Context, work string, vars env, bin, reason, source string, good bool) object {
	cmd := command(ctx, work, vars, bin, "execute-heredoc", "--reason", reason)
	cmd.Stdin = strings.NewReader(source)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	require(ctx.Err() == nil && (err == nil) == good, "execution: %v %s", err, stderr.String())
	result := decode(lines[len(lines)-1])
	decision := "approved"
	if !good {
		decision = "rejected"
	}
	require(sub(result, "approval")["decision"] == decision && result["executed"] == good, "execution policy mismatch %v", result)
	return result
}

func (o options) approvals(f *fixture, name string, panes env, report object) {
	n := 1
	budget := o.timeout()
	if name == "approval-burst" {
		n = 8
		budget = max(budget, 20*time.Second)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(n)*budget)
	defer cancel()
	outcomes := make([]object, n)
	var completed atomic.Int32
	expected := map[string]bool{}
	roles := []string{"coordinator", "builder-a", "builder-b", "builder-c"}
	for i := range n {
		expected[roles[i%4]+fmt.Sprintf("printf once >> %s/executed-%d", f.work, i)] = true
	}
	good := name != "rejected"
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		parallel(n, func(i int) {
			marker := fmt.Sprintf("%s/executed-%d", f.work, i)
			want := "once"
			source := "printf once >> " + marker
			reason := fmt.Sprintf("simultaneous execution %d", i)
			if n == 1 {
				want = "approved"
				source = "printf approved > " + marker
				reason = "notification-driven smoke test"
			}
			outcomes[i] = execute(ctx, f.work, f.caller(panes[roles[i%4]]), f.bin, reason, source, good)
			require(exists(marker) == good && (!good || read(marker) == want), "unexpected execution evidence")
			completed.Add(1)
		})
	}()
	idle := time.Now().Add(budget)
	var prev [4]int
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				panic(err)
			}
			running = false
		case <-time.After(100 * time.Millisecond):
			failActor(f.proof)
			current := [4]int{len(workspaceFiles(f.state, "agents/approver/read/m-*.pop.json")), len(workspaceFiles(f.state, "agents/approver/sent/m-*.md")), len(glob(f.proof + "/approver.claim.*.json")), int(completed.Load())}
			if current != prev {
				prev = current
				idle = time.Now().Add(budget)
			}
			require(time.Now().Before(idle), "approval stalled %v", prev)
		}
	}
	claims := func() []string { return glob(f.proof + "/approver.claim.*.json") }
	wait(time.Now().Add(budget), "approval proofs", func() bool { failActor(f.proof); return len(claims()) == n })
	for _, path := range claims() {
		p := decode(read(path))
		msg := sub(p, "message")
		decision := sub(p, "decision")
		req := decode(str(msg, "body"))
		if n == 8 {
			key := str(msg, "from") + str(req, "command")
			require(expected[key] && decision["decision"] == "approved" && decision["command"] == req["command"] && decision["operation_id"] == req["operation_id"], "incorrect decision")
			delete(expected, key)
		} else {
			id := str(sub(sub(p, "send"), "mail_evidence"), "id")
			require(len(workspaceFiles(f.state, "agents/*/read/"+id+".md")) == 1 && len(workspaceFiles(f.state, "agents/*/inbox/"+id+".md")) == 0, "unclaimed decision")
		}
	}
	report["executions"] = outcomes
	for _, r := range outcomes {
		if sub(r, "notification")["status"] != "unavailable" {
			return
		}
	}
	panic("no working approval notification")
}
