// Command triggers validates every offline suite before starting any evaluator.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type fields = map[string]any

func local(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path || !info.Mode().IsRegular() {
		return fmt.Errorf("expected a local regular file: %s", path)
	}
	return nil
}

func plain(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return false
	}
	if n.Tag == "!!bool" && n.Value != "true" && n.Value != "false" {
		return false
	}
	for i, v := range n.Content {
		if n.Kind == yaml.MappingNode && i%2 == 0 && v.Tag != "!!str" {
			return false
		}
		if !plain(v) {
			return false
		}
	}
	return true
}

func read(path string) (fields, error) {
	if err := local(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 256*1024+1))
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(b))
	var obj fields
	if len(b) > 256*1024 || d.Decode(&doc) != nil || !plain(&doc) || doc.Decode(&obj) != nil || obj == nil || d.Decode(new(yaml.Node)) != io.EOF {
		return nil, fmt.Errorf("%s: expected one unambiguous YAML mapping (max 256 KiB)", path)
	}
	return obj, nil
}

func text(v any) bool { s, ok := v.(string); return ok && strings.TrimSpace(s) != "" }
func metadata(m fields, allowed string) bool {
	for k, v := range m {
		switch k {
		case "name", "description", "version":
			if !text(v) {
				return false
			}
		case "tags":
			tags, ok := v.([]any)
			if !ok {
				return false
			}
			for _, t := range tags {
				if !text(t) {
					return false
				}
			}
		}
		if !slices.Contains(strings.Fields(allowed), k) {
			return false
		}
	}
	return text(m["name"])
}

type suite struct {
	name, path string
	count      int
}

func preflight(root string) ([]suite, error) {
	dirs, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return nil, err
	}
	var suites []suite
	for _, dir := range dirs {
		if !dir.IsDir() && dir.Type()&os.ModeSymlink == 0 {
			continue
		}
		name := dir.Name()
		base := filepath.Join(root, "skills", name)
		skill, spec := filepath.Join(base, "SKILL.md"), filepath.Join(base, "evals/trigger/eval.yaml")
		_, a := os.Lstat(skill)
		_, b := os.Lstat(spec)
		if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
			continue
		}
		if err := local(skill); err != nil {
			return nil, err
		}
		m, err := read(spec)
		if err != nil {
			return nil, err
		}
		config := fields{"executor": "mock", "model": "offline-mock", "timeout_seconds": 30, "parallel": false, "trials_per_task": 1, "skill_directories": []any{"../.."}}
		if !metadata(m, "name description version skill config tasks metrics graders") || m["skill"] != name || !reflect.DeepEqual(m["config"], config) || !reflect.DeepEqual(m["tasks"], []any{"tasks/*.yaml"}) {
			return nil, fmt.Errorf("%s: require bounded offline mock configuration", spec)
		}
		for _, k := range []string{"graders", "metrics"} {
			if v, ok := m[k]; ok && !reflect.DeepEqual(v, []any{}) {
				return nil, fmt.Errorf("%s: unexpected %s", spec, k)
			}
		}
		files, err := os.ReadDir(filepath.Join(filepath.Dir(spec), "tasks"))
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		modes := map[bool]bool{}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".yaml") {
				continue
			}
			p := filepath.Join(filepath.Dir(spec), "tasks", file.Name())
			task, err := read(p)
			if err != nil {
				return nil, err
			}
			id, _ := task["id"].(string)
			inputs, _ := task["inputs"].(fields)
			expected, _ := task["expected"].(fields)
			yes, ok := expected["should_trigger"].(bool)
			graders, _ := task["graders"].([]any)
			if !metadata(task, "id name description tags inputs expected graders") || !text(id) || seen[id] || len(inputs) != 1 || !text(inputs["prompt"]) || len(expected) != 1 || !ok || len(graders) != 1 {
				return nil, fmt.Errorf("%s: invalid trigger task or duplicate ID", p)
			}
			grader, _ := graders[0].(fields)
			mode := "negative"
			if yes {
				mode = "positive"
			}
			if len(grader) != 3 || grader["type"] != "trigger" || !text(grader["name"]) || !reflect.DeepEqual(grader["config"], fields{"skill_path": "skills/" + name + "/SKILL.md", "mode": mode}) {
				return nil, fmt.Errorf("%s: incorrect grader", p)
			}
			seen[id] = true
			modes[yes] = true
		}
		if len(modes) != 2 {
			return nil, fmt.Errorf("%s: need positive and negative tasks", spec)
		}
		suites = append(suites, suite{name, spec, len(seen)})
	}
	if len(suites) == 0 {
		return nil, errors.New("no deterministic trigger suites")
	}
	return suites, nil
}

func evaluate(root, waza string, s suite) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, waza, "--no-update-check", "run", s.path)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: trigger evaluation failed: %w", s.name, err)
	}
	return nil
}

func run() error {
	root := flag.String("root", ".", "repository")
	bin := flag.String("waza", os.Getenv("WAZA_BIN"), "evaluator")
	only := flag.Bool("preflight-only", false, "validate without execution")
	flag.Parse()
	if *bin == "" {
		*bin = "waza"
	}
	r, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	r, err = filepath.EvalSymlinks(r)
	if err != nil {
		return err
	}
	suites, err := preflight(r)
	if err != nil {
		return err
	}
	total := 0
	for _, s := range suites {
		total += s.count
	}
	fmt.Printf("Preflight: %d skills, %d deterministic tasks\n", len(suites), total)
	if !*only {
		for _, s := range suites {
			if err := evaluate(r, *bin, s); err != nil {
				return err
			}
		}
		fmt.Println("Deterministic skill triggers: PASS")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
