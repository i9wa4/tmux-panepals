package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func tree(name string, depth int) ([]string, env) {
	order := []string{"team-root"}
	parents := env{"team-root": ""}
	if name == "chain" {
		depth = 4
	} else if name != "branch" {
		depth = 1
	}
	for i := 1; i < depth; i++ {
		n := fmt.Sprintf("team-a%d", i)
		parents[n] = order[i-1]
		order = append(order, n)
	}
	if name == "branch" {
		parents["team-b1"] = "team-root"
		parents["team-b2"] = "team-b1"
		order = append(order, "team-b1", "team-b2")
	}
	return order, parents
}

func compilePolicy(s string) string {
	sections, _ := policy(s)
	require(sections["common_template"] != "" && sections["messenger"] != "", "missing role section")
	front, body, ok := strings.Cut(s, "\n---\n")
	require(ok && strings.HasPrefix(front, "---\n") && !regexp.MustCompile("(?m)^(workspace_tree|interface_node):").MatchString(front), "unexpected frontmatter")
	result := front + "\ninterface_node: messenger\n---\n" + body
	require(len(result) <= 256*1024, "large policy")
	return result
}

func (o options) teamConfig(f *fixture, caseName string, n int) {
	f.vars["SHELL"] = lookup("bash")
	f.vars["GIT_CONFIG_GLOBAL"] = os.DevNull
	f.vars["GIT_CONFIG_NOSYSTEM"] = "1"
	f.vars["POSTMAN_SMOKE_CASE"] = "recursive-team"
	f.vars["POSTMAN_TEAM_APPROVAL"] = "approved"
	if caseName == "declined" {
		f.vars["POSTMAN_TEAM_APPROVAL"] = "rejected"
	}
	if n > 1 {
		f.vars["POSTMAN_TEAM_DIRECTORY"] = "1"
	}
	if o.builtin {
		f.vars["POSTMAN_BUILTIN_POLICY"] = o.repo + "/config/panepals.md"
		return
	}
	path := o.config
	if path == "" {
		path = o.repo + "/testdata/config/recursive.md"
	}
	content := compilePolicy(read(path))
	write(f.home+"/.config/panepals/panepals.md", content)
	front, _, _ := strings.Cut(content, "\n---\n")
	for _, m := range regexp.MustCompile("(?m)^\\s+- ([a-z0-9][a-z0-9-]*)$").FindAllStringSubmatch(front, -1) {
		name := m[1] + "/SKILL.md"
		dest := f.home + "/.codex/skills/" + name
		for _, root := range append(o.skills, o.repo+"/skills") {
			if exists(root + "/" + name) {
				write(dest, read(root+"/"+name))
				break
			}
		}
		require(exists(dest), "missing metadata %s", name)
	}
}

func scopeCounts(dir string) (int, int, int) {
	submitted, completed := 0, 0
	for _, p := range glob(dir + "/*.input.jsonl") {
		submitted += strings.Count(read(p), noticeHead)
	}
	for _, p := range glob(dir + "/*.actions.jsonl") {
		completed += strings.Count(read(p), "\n")
	}
	return submitted, completed, len(glob(dir + "/*.claim.*.json"))
}

func traceFailures(dir string, report object) {
	var events, issues []object
	for _, path := range glob(dir + "/*/*.actions.jsonl") {
		raw, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, object{"path": path, "error": err.Error()})
			continue
		}
		for i, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var m object
			if json.Unmarshal([]byte(line), &m) != nil || str(m, "hint") == "" {
				issues = append(issues, object{"path": path, "line": i + 1})
				continue
			}
			events = append(events, object{"session": filepath.Base(filepath.Dir(path)), "role": strings.TrimSuffix(filepath.Base(path), ".actions.jsonl"), "message_id": m["hint"], "terminal_action_completed_at": m["completed_at"]})
		}
	}
	report["hop_events"] = events
	report["hop_trace_errors"] = issues
}

func (o options) launchTeam(f *fixture, session, dir, work string, report object) env {
	bin := f.root + "/bin"
	bash := lookup("bash")
	stub := "#!/bin/sh\nset -eu\nexport POSTMAN_TEAM_SESSION=" + quote(session) + " POSTMAN_SMOKE_EVIDENCE=" + quote(dir) + "\nexport POSTMAN_SMOKE_ROLE=$(tmux -S " + quote(f.socket) + " display-message -p -t \"$TMUX_PANE\" '#{pane_title}')\nexport POSTMAN_SMOKE_CONVERSATION=fixture-$$\nexec " + quote(executable()) + " terminal fixture-$$ plain\n"
	for _, name := range []string{"codex", "claude", "bash"} {
		body := stub
		if name == "bash" {
			body = "#!/bin/sh\ncase \"$1\" in -il) shift; set -- -i \"$@\" ;; esac\nexport PATH=" + quote(f.vars["PATH"]) + "\nexec " + quote(bash) + " --noprofile --norc \"$@\"\n"
		}
		write(bin+"/"+name, body)
		check(os.Chmod(bin+"/"+name, 0700))
	}
	f.tmux("set-option", "-g", "default-shell", bin+"/bash")
	f.tmux("set-environment", "-g", "XDG_CONFIG_HOME", "/stale/server/xdg")
	pane := f.tmux("new-session", "-d", "-s", session, "-c", work, "-P", "-F", "#{pane_id}", "exec sleep 3600")
	sid := f.tmux("display-message", "-p", "-t", pane, "#{session_id}")
	vars := f.caller(pane)
	vars["TMUX"] = f.socket + "," + f.tmux("display-message", "-p", "-t", pane, "#{pid}") + "," + sid[1:]
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := command(ctx, work, vars, f.bin, "launch-agents", o.launch)
	raw, e := cmd.Output()
	check(e)
	launch := sub(decode(string(raw)), "launch")
	require(launch["session_id"] == sid, "wrong launch session")
	report["launch"] = launch
	panes := env{}
	for _, v := range list(launch, "panes") {
		m := v.(object)
		panes[str(m, "role")] = str(m, "pane")
	}
	require(len(panes) == 7, "expected seven panes")
	return panes
}

func (o options) recursive(f *fixture, name string, report object) {
	sessions, parents := tree(name, o.depth)
	o.teamConfig(f, name, len(sessions))
	start := time.Now()
	deadline := start.Add(o.timeout())
	milestones := []string{"setup"}
	defer func() {
		if e := recover(); e != nil {
			report["elapsed_seconds"] = time.Since(start).Seconds()
			report["milestones"] = milestones
			traceFailures(f.proof, report)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			captures := env{}
			if raw, err := command(ctx, f.work, f.vars, "tmux", "-S", f.socket, "list-panes", "-a", "-F", "#{pane_id}").Output(); err == nil {
				for _, pane := range strings.Fields(string(raw)) {
					if len(captures) >= 8 {
						break
					}
					if buf, err := command(ctx, f.work, f.vars, "tmux", "-S", f.socket, "capture-pane", "-p", "-t", pane, "-S", "-10").Output(); err == nil {
						captures[pane] = string(buf[max(0, len(buf)-2048):])
					}
				}
			}
			report["captures"] = captures
			actorErrors := env{}
			for _, p := range glob(f.proof + "/*/*.error.txt") {
				if b, err := os.ReadFile(p); err == nil {
					actorErrors[p] = string(b[:min(len(b), 2048)])
				}
			}
			report["actor_errors"] = actorErrors
			panic(e)
		}
	}()
	await := func(label string, ok func() bool) {
		for {
			for _, s := range sessions {
				failActor(f.proof + "/" + s)
			}
			if time.Now().After(deadline) {
				var scope []string
				for _, s := range sessions {
					a, b, c := scopeCounts(f.proof + "/" + s)
					scope = append(scope, fmt.Sprintf("%s pending %d (submitted %d, completed %d), claims %d", s, max(0, a-b), a, b, c))
				}
				panic(fmt.Sprintf("timed out: %s, elapsed %.1f s of the %d s case deadline; last milestones: %v; scopes: %s", label, time.Since(start).Seconds(), o.seconds, milestones[max(0, len(milestones)-5):], strings.Join(scope, ", ")))
			}
			if ok() {
				milestones = append(milestones, label)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	roots := env{}
	panes := map[string]env{}
	commands := map[string]env{}
	f.tmux("new-session", "-d", "-s", "numbering-gap", "-c", f.home, "exec sleep 3600")
	for _, session := range sessions {
		work := roots[parents[session]] + "/" + session
		if session == "team-root" {
			work = f.home + "/scopes/" + session
		}
		roots[session] = work
		mkdir(work)
		dir := f.proof + "/" + session
		mkdir(dir)
		run(work, f.vars, "", "git", "init", "-q", "-b", "fixture")
		run(work, f.vars, "", "git", "-c", "core.hooksPath=/dev/null", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "fixture")
		panes[session] = env{}
		commands[session] = env{}
		if o.launch != "" {
			panes[session] = o.launchTeam(f, session, dir, work, report)
		}
		roles := strings.Fields("messenger coordinator builder approver review-lead review-peer")
		if o.launch != "" {
			roles = append(roles, "builder-alt")
		}
		for i, role := range roles {
			if o.launch == "" {
				editor := "bracketed"
				if name == "root" {
					editor = "plain"
				}
				cmd := "exec " + shell("env", "POSTMAN_TEAM_SESSION="+session, "POSTMAN_SMOKE_ROLE="+role, "POSTMAN_SMOKE_EVIDENCE="+dir, "POSTMAN_SMOKE_CONVERSATION="+nonce(), executable(), "terminal", nonce(), editor)
				commands[session][role] = cmd
				args := []string{"new-session", "-d", "-s", session}
				if i > 0 {
					args = []string{"new-window", "-d", "-t", session + ":"}
				}
				pane := f.tmux(append(args, "-c", work, "-P", "-F", "#{pane_id}", cmd)...)
				panes[session][role] = pane
				f.tmux("select-pane", "-t", pane, "-T", role)
			}
			f.tmux("resize-window", "-t", panes[session][role], "-x", "240", "-y", "60")
			await(session+"/"+role, func() bool { return exists(dir + "/" + role + ".ready.json") })
		}
	}
	f.tmux("kill-session", "-t", "numbering-gap")
	sid := f.tmux("display-message", "-p", "-t", "team-root:", "#{session_id}")
	label := "[" + sid[1:] + "]"
	vars := f.caller("")
	if !exists(f.state) {
		cmd := command(context.Background(), f.work, vars, f.bin, "get-status", "--oneline")
		b, e := cmd.Output()
		require(e != nil && string(b) == "?\n" && !exists(f.state), "cold status mutated storage")
	}
	snap := decode(run(f.work, vars, "", f.bin, "get-status", "--refresh"))
	require(snap["status"] == "updated" || snap["status"] == "partial", "status refresh failed")
	require(label != "[0]" && strings.HasPrefix(run(f.work, vars, "", f.bin, "get-status", "--oneline"), label), "missing session ID")
	report["operator_session_label"] = label
	if o.builtin {
		require(!exists(f.home+"/.config/panepals/panepals.md") && !exists(f.home+"/.codex/skills"), "builtin installed configuration")
	}
	root := "team-root"
	probes := [][3]string{{root, "builder", "review-peer"}}
	if name == "missing" {
		probes = append(probes, [3]string{root, "messenger", "team-missing:messenger"})
	}
	if len(sessions) > 2 {
		probes = append(probes, [3]string{root, "messenger", sessions[2] + ":messenger"})
	}
	if name == "branch" {
		probes = append(probes, [3]string{"team-a1", "messenger", "team-b1:messenger"})
	}
	for _, p := range probes {
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		c := command(ctx, roots[p[0]], f.caller(panes[p[0]][p[1]]), f.bin, "send-heredoc", "--to", p[2])
		c.Stdin = strings.NewReader("must be denied")
		out, err := c.Output()
		cancel()
		require(err != nil && decode(string(out))["success"] == false, "route accepted %v", p)
	}
	report["route_probes"] = probes
	idle := func() bool {
		for _, s := range sessions {
			d := f.proof + "/" + s
			a, b, _ := scopeCounts(d)
			if a != b {
				return false
			}
			for _, path := range glob(d + "/*.input.jsonl") {
				progress := strings.TrimSuffix(path, ".input.jsonl") + ".terminal-progress.json"
				if !exists(progress) {
					return false
				}
				p := decode(read(progress))
				if p["submitted"] != p["completed"] {
					return false
				}
			}
		}
		return true
	}
	var flows []object
	indexes := env{}
	batch := func(n int, late bool) {
		requests := make([]object, n)
		goals := make([]object, n)
		parallel(n, func(i int) {
			goal := object{"objective": "Preserve this goal across team scopes", "case": name, "inject_late": late, "constraints": []string{"no production writes", "no model APIs", "exact reply correlation"}}
			packet := object{"kind": "task", "root_id": nonce(), "goal": goal, "goal_sha256": digest(encoded(goal))}
			goals[i] = packet
			body := encoded(packet)
			run(roots[root], f.caller(panes[root]["messenger"]), body, f.bin, "send-heredoc", "--to", "coordinator")
			requests[i] = sent(f.state, "messenger", body, "")
		})
		for i, g := range goals {
			id := str(g, "root_id")
			var outcome object
			await("root outcome "+id, func() bool {
				p := f.proof + "/team-root/messenger.state.json"
				if !exists(p) {
					return false
				}
				outcome = sub(sub(decode(read(p)), "outcomes"), id)
				return outcome != nil
			})
			expected := "done"
			if name == "declined" {
				expected = "blocked"
			}
			body := sub(outcome, "body")
			require(body["status"] == expected && body["goal_sha256"] == g["goal_sha256"] && correlated(requests[i], sub(outcome, "message")), "incorrect root result")
			markers := 0
			for _, session := range sessions {
				path := f.proof + "/" + session + "/coordinator.scope.md"
				if late {
					require(indexes[session] == path, "index replaced")
				}
				indexes[session] = path
				_, jsonText, ok := strings.Cut(read(path), "```json\n")
				require(ok, "missing scope evidence")
				jsonText, _, _ = strings.Cut(jsonText, "\n```")
				task := sub(sub(decode(jsonText), "tasks"), id)
				require(task["status"] == expected && task["goal_sha256"] == g["goal_sha256"], "bad scope outcome %s", session)
				marker := roots[session] + "/executed-" + id
				if exists(marker) {
					markers++
					require(read(marker) == "once", "command replay")
				}
			}
			leaves := 0
			for _, s := range sessions {
				if !slices.Contains(slices.Collect(maps.Values(parents)), s) {
					leaves++
				}
			}
			if expected == "blocked" {
				leaves = 0
			}
			require(markers == leaves, "wrong execution count %d/%d", markers, leaves)
			flows = append(flows, object{"root_id": id, "request_id": requests[i]["id"], "result_id": sub(outcome, "message")["id"], "status": expected, "markers": markers, "goal_sha256": g["goal_sha256"]})
		}
		await("all terminal tools completed", idle)
	}
	count := 1
	if name == "branch" {
		count = 2
	}
	batch(count, false)
	if name == "chain" {
		leaf := sessions[len(sessions)-1]
		for _, r := range []string{"messenger", "coordinator", "builder"} {
			file := f.proof + "/" + leaf + "/" + r + ".ready.json"
			check(os.Remove(file))
			f.tmux("respawn-pane", "-k", "-t", panes[leaf][r], "-c", roots[leaf], commands[leaf][r])
			await("restart "+r, func() bool { return exists(file) })
		}
		batch(1, true)
		require(decode(read(f.proof + "/" + leaf + "/builder.state.json"))["late_replies"] == true, "stale control missing")
		report["restart_verified"] = true
	}
	policies := env{}
	var claims []object
	for _, p := range glob(f.proof + "/*/*.claim.*.json") {
		m := decode(read(p))
		role := str(m, "role")
		hash := str(m, "policy_sha256")
		require(hash != "" && (policies[role] == "" || policies[role] == hash) && digest(read(str(m, "archive"))) == m["sha256"], "claim integrity mismatch")
		policies[role] = hash
		claims = append(claims, object{"session": m["session"], "role": role, "id": sub(m, "message")["id"], "sha256": m["sha256"]})
	}
	report["claimed_full_archives"] = claims
	report["flows"] = flows
	report["scope_indexes"] = indexes
	report["role_policy_equal_across_depth"] = true
	report["false_completions"] = 0
}
