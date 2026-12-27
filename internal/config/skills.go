package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type SkillPolicy struct {
	Common   []string
	Roles    map[string][]string
	Interval time.Duration
	roots    []skillCatalogSpec
	path     string
	builtin  bool
}

var skillID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,79}$")

func CheckSkill(name string) error {
	if !skillID.MatchString(name) {
		return fmt.Errorf("invalid skill name %q", name)
	}
	return nil
}

func (t WorkspaceTopology) Skills(path string) (SkillPolicy, error) {
	p := SkillPolicy{Interval: 15 * time.Minute, path: path, builtin: t.builtin}
	lines := strings.Split(t.messageSource, "\n")
	start, end, ok, err := frontmatterBounds(lines)
	if err != nil || !ok {
		return p, err
	}
	var settings struct {
		Common   []string            `yaml:"common_skills"`
		Roles    map[string][]string `yaml:"role_skills"`
		Interval string              `yaml:"skill_reload_interval"`
	}
	if err = yaml.Unmarshal([]byte(strings.Join(lines[start+1:end], "\n")), &settings); err != nil {
		return p, err
	}
	p.Common, p.Roles = settings.Common, settings.Roles
	if settings.Interval != "" {
		p.Interval, err = time.ParseDuration(settings.Interval)
		if err != nil {
			return p, fmt.Errorf("invalid skill_reload_interval: %w", err)
		}
	}
	if p.Interval < 0 {
		return p, errors.New("negative skill_reload_interval")
	}
	_, p.roots, _, _, err = parsePanePalsFrontmatter(t.messageSource)
	if err != nil {
		return p, err
	}
	if len(p.roots) > 32 {
		return p, errors.New("too many skill roots")
	}
	for role, names := range p.Roles {
		if !slices.Contains(t.Nodes, role) {
			return p, fmt.Errorf("unknown skill role %q", role)
		}
		for _, n := range names {
			if err := CheckSkill(n); err != nil {
				return p, err
			}
		}
	}
	for _, n := range p.Common {
		if err := CheckSkill(n); err != nil {
			return p, err
		}
	}
	return p, nil
}

// Resolve only a named package in the selected roots. Later roots win,
// matching catalog precedence. Nix-managed package directories may be links.
func (p SkillPolicy) packageDir(name string) (string, error) {
	if err := CheckSkill(name); err != nil {
		return "", err
	}
	for i := len(p.roots) - 1; i >= 0; i-- {
		spec := p.roots[i]
		if !spec.All && !slices.Contains(spec.Names, name) {
			continue
		}
		root, err := resolveSkillPath(p.path, spec.Path)
		if err != nil {
			return "", err
		}
		dir := filepath.Join(root, name)
		file := filepath.Join(dir, "SKILL.md")
		info, err := os.Stat(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("invalid skill file %q", name)
		}
		return dir, nil
	}
	return "", fmt.Errorf("install skill %q under skill_path: %w", name, os.ErrNotExist)
}

func (p SkillPolicy) Required(role string, extra []string) ([]string, error) {
	var names []string
	for _, group := range [][]string{p.Common, p.Roles[role], extra} {
		for _, name := range group {
			if slices.Contains(names, name) {
				continue
			}
			if err := CheckSkill(name); err != nil {
				return nil, err
			}
			names = append(names, name)
		}
	}
	// A standalone installation may have no workflow packages. Explicit
	// configuration and sender selections always require the selected packages.
	if p.builtin {
		names = slices.DeleteFunc(names, func(n string) bool {
			_, err := p.packageDir(n)
			return errors.Is(err, os.ErrNotExist) && !slices.Contains(extra, n)
		})
	}
	return names, nil
}

func (p SkillPolicy) Read(name string, refs ...string) ([]byte, error) {
	dir, err := p.packageDir(name)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "SKILL.md")
	if len(refs) > 0 {
		ref := strings.TrimSuffix(refs[0], ".md")
		if strings.HasSuffix(refs[0], ".md") {
			ref = strings.TrimPrefix(ref, "references/")
		}
		if len(refs) != 1 || CheckSkill(ref) != nil {
			return nil, referenceError(dir, name)
		}
		file = filepath.Join(dir, "references", ref+".md")
	}
	data, err := readSkillFile(file)
	if err != nil && len(refs) > 0 {
		return nil, referenceError(dir, name)
	}
	if err == nil && len(refs) == 0 {
		fm, e := parseSkillFrontmatter(string(data))
		if e != nil || fm["name"] != "" && fm["name"] != name {
			return nil, fmt.Errorf("invalid SKILL.md for %q", name)
		}
	}
	return data, err
}

func referenceError(dir, name string) error {
	files, _ := filepath.Glob(filepath.Join(dir, "references", "*.md"))
	for i, path := range files {
		files[i] = filepath.Base(path)
	}
	return fmt.Errorf("invalid reference for %s: use <stem>, <stem>.md or references/<stem>.md. Available: %s", name, strings.Join(files, ", "))
}
func (p SkillPolicy) Catalog() (string, error) { return renderSkillCatalogs(p.path, p.roots) }
