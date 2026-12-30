package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type actor struct {
	role, native, id, conversation, scenario, dir, bin, state, session, work string
	last                                                                     object
}

func actorFromEnv(id string) *actor {
	get := os.Getenv
	role := get("POSTMAN_SMOKE_ROLE")
	native := get("POSTMAN_SMOKE_NATIVE_ROLE")
	if native == "" {
		native = role
	}
	conversation := get("CODEX_THREAD_ID")
	if conversation == "" {
		conversation = get("POSTMAN_SMOKE_CONVERSATION")
	}
	work, e := os.Getwd()
	check(e)
	return &actor{role: role, native: native, id: id, conversation: conversation, scenario: get("POSTMAN_SMOKE_CASE"), dir: get("POSTMAN_SMOKE_EVIDENCE"), bin: get("POSTMAN_BIN"), state: get("XDG_STATE_HOME") + "/panepals", session: get("POSTMAN_TEAM_SESSION"), work: work}
}

func (a *actor) path(name string) string { return a.dir + "/" + a.role + "." + name }
func (a *actor) cli(body string, args ...string) object {
	m := decode(run("", nil, body, a.bin, args...))
	require(m["success"] == true, "failed %v %v", args, m)
	a.last = sub(m, "self")
	return m
}

func (a *actor) action(phase string) {
	defer func() {
		if v := recover(); v != nil {
			write(a.path("error.txt"), fmt.Sprint(v))
			panic(v)
		}
	}()
	if phase == "setup" {
		if a.scenario == "parent-child" || a.scenario == "child-parent" || a.session != "" && a.role == "messenger" && os.Getenv("POSTMAN_TEAM_DIRECTORY") == "1" {
			require(a.cli("", "pop")["markdown_absolute_path"] == nil, "expected empty registration")
		}
		save(a.path("ready.json"), object{"role": a.role, "conversation_id": a.conversation, "nonce": a.id, "config": os.Getenv("XDG_CONFIG_HOME") + "/panepals/panepals.md"})
		if a.scenario == "busy" && a.role == "builder" {
			write(a.dir+"/busy", "")
			wait(time.Now().Add(30*time.Second), "release", func() bool { return exists(a.dir + "/release") })
		}
		fmt.Println("RECIPIENT_READY", a.role, a.conversation)
		return
	}
	for i := 0; ; i++ {
		require(i < 64, "known-mail batch too large")
		pop := a.cli("", "pop")
		path := str(pop, "markdown_absolute_path")
		if path == "" {
			break
		}
		msg := archive(path)
		raw := read(path)
		id := str(msg, "id")
		proof := object{"role": a.role, "session": a.session, "conversation_id": a.conversation, "context_nonce": a.id, "nonce": a.id, "message": msg, "full_archive_sha256": digest(raw), "sha256": digest(raw), "archive": path}
		switch {
		case a.session != "":
			a.teamAction(pop, msg, proof)
		case a.scenario == "launch":
			a.launchAction(raw, msg, proof)
		default:
			a.respond(msg, proof)
		}
		save(a.path("claim."+id+".json"), proof)
		fmt.Println("CLAIMED_AND_READ", a.role, id, digest(raw))
		if count, _ := a.last["unread_count"].(float64); count <= 0 {
			break
		}
	}
	if a.session != "" {
		appendJSON(a.path("actions.jsonl"), object{"hint": phase, "nonce": a.id, "completed_at": time.Now().UTC()})
	}
}

func (a *actor) launchAction(raw string, m, p object) {
	require(strings.Contains(raw, "LAUNCH_SELECTED_COMMON_POLICY"), "wrong common policy")
	p["selected_config"] = filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "panepals/panepals.md")
	if m["kind"] == "execution-request" {
		r := decode(str(m, "body"))
		require(a.role == "reviewer" && r["reason"] == "launch protocol check" && r["command"] == "printf executed > "+os.Getenv("POSTMAN_LAUNCH_QUOTED_MARKER"), "launch execution mismatch")
		p["decision"] = a.cli("", "approve", "--to", str(m, "id"), "--reason", "fixed launch fixture approval")
	} else if m["needs_reply"] == true {
		p["reply"] = a.cli("exact launched reply "+a.id, "send-heredoc", "--to", str(m, "id"))
	}
}

func (a *actor) respond(m, p object) {
	target := str(m, "id")
	if m["needs_reply"] == true {
		p["send_kind"] = "reply"
	} else {
		if a.role != os.Getenv("POSTMAN_SMOKE_INITIATOR") || len(glob(a.path("claim.*.json"))) != 0 || a.scenario == "concurrent" {
			return
		}
		target = str(m, "from")
		if session := str(m, "from_session"); session != "" {
			target = session + ":" + target
		}
		p["send_kind"] = "request"
	}
	var res object
	switch a.scenario {
	case "approval", "approval-burst", "rejected":
		decision := "approve"
		if a.scenario == "rejected" {
			decision = "decline"
		}
		res = a.cli("", decision, "--to", target, "--reason", "deterministic smoke decision")
		evidence := sent(a.state, a.native, "", target)
		res["mail_evidence"] = evidence
		p["decision"] = decode(str(evidence, "body"))
	default:
		body := fmt.Sprintf("Smoke response role=%s nonce=%s full-read=%s\n", a.role, a.id, p["full_archive_sha256"])
		res = a.cli(body, "send-heredoc", "--to", target)
		res["mail_evidence"] = sent(a.state, a.native, body, "")
	}
	require(sub(res, "notification")["status"] != "unavailable", "reply notification unavailable for %s", target)
	p["send"] = res
}

func wait(deadline time.Time, label string, ok func() bool) {
	for !ok() {
		require(time.Now().Before(deadline), "timed out: %s", label)
		time.Sleep(50 * time.Millisecond)
	}
}
