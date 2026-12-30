package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTriggerContracts(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	suites, err := preflight(root)
	if err != nil || len(suites) == 0 {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err = preflight(dir); err == nil {
		t.Fatal("empty inventory")
	}
	skill := "skills/panepals-send-message"
	if err = os.CopyFS(filepath.Join(dir, skill), os.DirFS(filepath.Join(root, skill))); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(dir, skill, "evals/trigger/eval.yaml")
	task := filepath.Join(filepath.Dir(spec), "tasks/01-positive.yaml")
	for _, c := range [][3]string{
		{spec, "executor: mock", "executor: claude"}, {spec, "executor: mock", ""}, {spec, "skill: panepals-send-message", "skill: other"}, {spec, "parallel: false", "parallel: 0"}, {spec, "tasks:", "graders: [{type: model}]\ntasks:"},
		{task, "true", "yes"}, {task, "true", "1"}, {task, "true", "\"true\""}, {task, "true", "&unsafe true"}, {task, "true", "true\nid: duplicate"}, {task, "type: trigger", "type: model"}, {task, "type: trigger", "type: code"}, {task, "skill_path: skills/", "skill_path: ../"}, {task, "inputs:", "resources: [remote]\ninputs:"},
	} {
		raw, err := os.ReadFile(c[0])
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(string(raw), c[1], c[2], 1)
		if changed == string(raw) {
			t.Fatal("fixture drift", c)
		}
		if err = os.WriteFile(c[0], []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = preflight(dir); err == nil {
			t.Error("accepted", c)
		}
		if err = os.WriteFile(c[0], raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = preflight(dir); err != nil {
		t.Fatal(err)
	}
	if bin := os.Getenv("WAZA_BIN"); bin != "" {
		raw, err := os.ReadFile(task)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(task); err != nil {
			t.Fatal(err)
		}
		wrong := strings.NewReplacer("true", "false", "mode: positive", "mode: negative").Replace(string(raw))
		if err = os.WriteFile(task, []byte(wrong), 0600); err != nil {
			t.Fatal(err)
		}
		ss, err := preflight(dir)
		if err != nil {
			t.Fatal(err)
		}
		if evaluate(dir, bin, ss[0]) == nil {
			t.Fatal("wrong expectation passed")
		}
	}
	if err = os.Rename(task, task+".hidden"); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(task+".hidden", task); err != nil {
		t.Fatal(err)
	}
	if _, err = preflight(dir); err == nil {
		t.Fatal("accepted symlink")
	}
	if err = os.RemoveAll(filepath.Dir(task)); err != nil {
		t.Fatal(err)
	}
	if _, err = preflight(dir); err == nil {
		t.Fatal("missing tasks")
	}
	if err = os.Remove(spec); err != nil {
		t.Fatal(err)
	}
	if _, err = preflight(dir); err == nil {
		t.Fatal("missing suite")
	}
}
