package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var roleHeader = regexp.MustCompile("^##\\s+(?:[0-9.]+\\s+)?`([a-zA-Z0-9_-]+)`\\s*$")
var heading = regexp.MustCompile("^( {0,3})#{1,6}[ \\t]+(?:(?:[0-9]+\\.)+[ \\t]+)?")
var fence = regexp.MustCompile("^(?:`{3,}|~{3,})")

// Compare authored text independently of heading depth. Do not normalize code blocks.
func policy(text string) (env, string) {
	require(len(text) <= 256*1024, "policy exceeds 256 KiB")
	roles := env{}
	current, marker := "", ""
	var normalized strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimSpace(line)
		m := fence.FindString(trimmed)
		rendered := line
		if m != "" {
			if marker == "" {
				marker = m
			} else if strings.HasPrefix(m, marker) && trimmed == m {
				marker = ""
			}
		} else if marker == "" {
			rendered = heading.ReplaceAllString(line, "$1")
		}
		normalized.WriteString(rendered)
		if match := roleHeader.FindStringSubmatch(trimmed); marker == "" && match != nil {
			current = match[1]
			_, dup := roles[current]
			require(!dup, "duplicate role %s", current)
			roles[current] = ""
		} else if current != "" {
			roles[current] += line
		}
	}
	for k, s := range roles {
		roles[k] = strings.TrimSpace(s)
	}
	return roles, normalized.String()
}

type team struct {
	*actor
	data    object
	builtin bool
}

func (t *team) persist() {
	save(t.path("state.json"), t.data)
	if index := str(t.data, "index"); index != "" {
		identity := str(t.data, "scope_identity")
		require(strings.Contains(read(index), identity), "lost scope identity")
		write(index, "# Fixture scope evidence\n\n"+identity+"\n\n```json\n"+encoded(object{"tasks": t.data["tasks"]})+"\n```\n")
	}
}

func (t *team) scope() object {
	snapshot := decode(run("", nil, "", t.bin, "get-status"))
	roots := env{}
	own := ""
	for _, v := range list(snapshot, "sessions") {
		s := v.(object)
		session := str(s, "name")
		for _, row := range list(s, "windows") {
			for _, item := range list(row.(object), "panes") {
				p := item.(object)
				root := str(p, "workspace")
				if p["id"] == os.Getenv("TMUX_PANE") {
					require(session == t.session && root == "~"+strings.TrimPrefix(t.work, os.Getenv("HOME")) && sub(p, "status")["node"] == t.role && sub(p, "scope")["interface_node"] == t.role, "wrong interface scope %v", p)
					own = root
				}
				if p["title"] == t.role && p["dead"] != true && p["linked"] != true {
					require(strings.HasPrefix(root, "~/") && roots[root] == "" && !slices.Contains(slices.Collect(maps.Values(roots)), session), "ambiguous interface")
					roots[root] = session
				}
			}
		}
	}
	require(own != "" && roots[own] == t.session, "missing live interface")
	parent := ""
	var children []string
	for root, name := range roots {
		if strings.HasPrefix(own, root+"/") && len(root) > len(parent) {
			parent = root
		}
		if !strings.HasPrefix(root, own+"/") {
			continue
		}
		direct := true
		for other := range roots {
			if strings.HasPrefix(other, own+"/") && strings.HasPrefix(root, other+"/") {
				direct = false
			}
		}
		if direct {
			children = append(children, name)
		}
	}
	slices.Sort(children)
	return object{"parent": roots[parent], "children": children}
}

func packet(task object, kind string, extra object) object {
	p := object{"kind": kind, "root_id": task["root_id"], "goal": task["goal"], "goal_sha256": task["goal_sha256"]}
	maps.Copy(p, extra)
	return p
}

func (t *team) send(to string, body object, stage, request, child string) {
	wire := maps.Clone(body)
	wire["wire_nonce"] = nonce()
	text := encoded(wire)
	t.cli(text, "send-heredoc", "--to", to)
	if stage != "" {
		m := sent(t.state, t.role, text, "")
		sub(t.data, "waiting")[str(m, "id")] = object{"stage": stage, "root_id": body["root_id"], "request_id": request, "child": child}
		t.persist()
	}
}

func (t *team) answer(to string, body object) { t.send(to, body, "", "", "") }
func (t *team) finish(task object) {
	status, verdict := "blocked", "FAIL"
	if task["reviewed"] == true {
		status, verdict = "done", "PASS"
	}
	task["status"] = status
	t.persist()
	t.answer(str(task, "request_id"), packet(task, "result", object{"status": status, "artifact": t.data["index"], "scope": t.session, "children": task["children"], "checklist": verdict}))
}

func (t *team) start(task, scope object) {
	task["scope"] = scope
	var children []string
	for _, v := range list(scope, "children") {
		children = append(children, v.(string))
	}
	if len(children) == 0 {
		children = []string{"local-builder"}
	}
	for _, name := range children {
		sub(task, "children")[name] = object{"status": "waiting"}
		if name == "local-builder" {
			t.send("builder", packet(task, "work", nil), "child", "", name)
		} else {
			t.send("messenger", packet(task, "relay", object{"target": name, "payload": packet(task, "task", nil)}), "child", "", name)
		}
	}
}

func (t *team) workOnce(task object) {
	task["phase"] = "executing"
	t.persist()
	root := str(task, "root_id")
	marker := t.work + "/executed-" + root
	good := os.Getenv("POSTMAN_TEAM_APPROVAL") == "approved"
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	result := execute(ctx, t.work, nil, t.bin, "fixture "+root, "printf once >> "+marker, good)
	require(exists(marker) == good && (!good || read(marker) == "once" && result["success"] == true), "unexpected marker")
	status := "blocked"
	if good {
		status = "done"
	}
	path := t.dir + "/work-" + root + ".md"
	write(path, "# Work evidence\n\n```json\n"+encoded(packet(task, "work", object{"execution": result, "owner": t.role, "scope": t.session, "status": status}))+"\n```\n")
	task["phase"] = status
	task["artifact"] = path
	t.persist()
	t.answer(str(task, "request_id"), packet(task, "result", object{"status": status, "artifact": path, "scope": t.session}))
}

func (t *team) handle(m, b object) {
	root, id := str(b, "root_id"), str(m, "id")
	require(regexp.MustCompile("^[a-f0-9]{32}$").MatchString(root) && digest(encoded(b["goal"])) == b["goal_sha256"], "changed goal")
	tasks, work, waiting := sub(t.data, "tasks"), sub(t.data, "work"), sub(t.data, "waiting")
	task := sub(tasks, root)
	if m["needs_reply"] != true {
		var pending object
		var ref string
		for _, v := range list(m, "replies") {
			key := str(v.(object), "message_id")
			if p := sub(waiting, key); p != nil {
				require(pending == nil, "ambiguous reply")
				pending = p
				ref = key
			}
		}
		if pending == nil {
			if t.role == "messenger" && b["kind"] == "result" && t.session == "team-root" {
				sub(t.data, "outcomes")[root] = object{"message": m, "body": b}
			}
			return
		}
		require(pending["root_id"] == root, "parallel goals crossed")
		delete(waiting, ref)
		switch pending["stage"] {
		case "forward":
			t.answer(str(pending, "request_id"), b)
		case "scope":
			t.start(task, sub(b, "scope"))
		case "question":
			require(b["decision"] == true, "missing decision")
			t.workOnce(sub(work, root))
		case "review":
			task["reviewed"] = b["verdict"] == "approved"
			t.finish(task)
		case "child":
			children := sub(task, "children")
			children[str(pending, "child")] = object{"status": b["status"], "artifact": b["artifact"], "request_id": ref, "reply_id": id}
			good := true
			for _, item := range children {
				state := item.(object)["status"]
				if state == "waiting" {
					return
				}
				if state != "done" {
					good = false
				}
			}
			if !good {
				t.finish(task)
				return
			}
			task["status"] = "reviewing"
			t.persist()
			t.send("review-lead", packet(task, "review", object{"artifact": t.data["index"]}), "review", "", "")
		default:
			panic("unknown handoff")
		}
		return
	}
	switch t.role {
	case "messenger":
		switch b["kind"] {
		case "scope-query":
			t.answer(id, packet(b, "scope", object{"scope": t.scope()}))
		case "relay":
			t.send(str(b, "target")+":messenger", sub(b, "payload"), "forward", id, "")
		default:
			t.send("coordinator", b, "forward", id, "")
		}
	case "coordinator":
		if b["kind"] == "question" {
			parent := str(sub(task, "scope"), "parent")
			if parent == "" {
				t.answer(id, packet(task, "decision", object{"decision": true}))
			} else {
				t.send("messenger", packet(task, "relay", object{"target": parent, "payload": b}), "forward", id, "")
			}
			return
		}
		require(b["kind"] == "task" && task == nil, "unexpected or replayed task")
		identity := "Scope: " + encoded(object{"repo": t.work, "branch": strings.TrimSpace(run("", nil, "", "git", "branch", "--show-current")), "owner": t.role})
		if t.data["index"] == nil {
			index := t.path("scope.md")
			require(!exists(index), "unowned index")
			write(index, identity)
			t.data["index"] = index
			t.data["scope_identity"] = identity
		}
		require(t.data["scope_identity"] == identity, "scope mismatch")
		task = packet(b, "task", object{"request_id": id, "status": "working", "children": object{}})
		tasks[root] = task
		t.persist()
		if t.builtin {
			t.start(task, t.scope())
		} else {
			t.send("messenger", packet(task, "scope-query", nil), "scope", "", "")
		}
	case "builder":
		require(b["kind"] == "work" && work[root] == nil, "worker replay")
		if sub(b, "goal")["inject_late"] == true {
			for _, v := range work {
				old := v.(object)
				if old["phase"] == "done" {
					t.answer(str(old, "request_id"), packet(old, "result", object{"status": "done", "artifact": old["artifact"], "late_fixture": true}))
					t.data["late_replies"] = true
					break
				}
			}
		}
		work[root] = packet(b, "work", object{"request_id": id, "phase": "question"})
		t.persist()
		t.send("coordinator", packet(b, "question", object{"question": "Confirm original scope"}), "question", "", "")
	case "review-lead":
		require(b["kind"] == "review", "missing review")
		t.send("review-peer", b, "forward", id, "")
	case "review-peer":
		full := read(str(b, "artifact"))
		_, data, ok := strings.Cut(full, "```json\n")
		require(ok, "missing review evidence")
		data, _, _ = strings.Cut(data, "\n```")
		reviewed := sub(sub(decode(data), "tasks"), root)
		require(reviewed["goal_sha256"] == b["goal_sha256"] && encoded(reviewed["goal"]) == encoded(b["goal"]), "review mismatch")
		for _, v := range sub(reviewed, "children") {
			c := v.(object)
			require(c["status"] == "done" && exists(str(c, "artifact")), "missing child evidence")
		}
		t.answer(id, packet(b, "verdict", object{"verdict": "approved", "simulated_review": true, "evidence_sha256": digest(full)}))
	default:
		panic("unexpected role")
	}
}

func (a *actor) teamAction(pop, m, p object) {
	config := os.Getenv("XDG_CONFIG_HOME") + "/panepals/panepals.md"
	builtin := !exists(config)
	if builtin {
		config = os.Getenv("POSTMAN_BUILTIN_POLICY")
	}
	sections, _ := policy(read(config))
	raw := str(m, "recipient_context")
	_, normalized := policy(raw)
	for _, s := range []string{"\n## Reading Instructions\n", "\n## Available Skills\n", "You can talk to:", "\n## Sender Message\n", "Read this complete archived Markdown through EOF"} {
		require(strings.Contains(raw, s), "missing context %s", s)
	}
	for _, name := range []string{"common_template", a.role} {
		_, part := policy(sections[name])
		require(part != "" && strings.Contains(normalized, part), "truncated policy %s", name)
	}
	require(strings.Contains(str(pop, "instruction"), "through EOF") && m["to"] == a.role && (str(m, "to_session") == "" || m["to_session"] == a.session), "incorrect POP context")
	p["policy_sha256"] = digest(sections["common_template"] + "\n" + sections[a.role])
	p["recipient_context_sha256"] = digest(raw)
	p["pop_instruction"] = pop["instruction"]
	data := object{"waiting": object{}, "work": object{}, "tasks": object{}, "outcomes": object{}}
	if path := a.path("state.json"); exists(path) {
		data = decode(read(path))
	}
	t := team{a, data, builtin}
	b := decode(str(m, "body"))
	if a.role == "approver" && m["kind"] == "execution-request" {
		reason := str(b, "reason")
		require(b["version"] == float64(2) && b["cwd"] == a.work && regexp.MustCompile("^fixture [0-9a-f]{32}$").MatchString(reason) && b["command"] == "printf once >> "+a.work+"/executed-"+strings.TrimPrefix(reason, "fixture "), "unexpected execution request %s", fmt.Sprint(b))
		action := "approve"
		if os.Getenv("POSTMAN_TEAM_APPROVAL") == "rejected" {
			action = "decline"
		}
		p["decision"] = a.cli("", action, "--to", str(m, "id"), "--reason", "fixed fixture decision")
	} else {
		t.handle(m, b)
	}
	t.persist()
}
