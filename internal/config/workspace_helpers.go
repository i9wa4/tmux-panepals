package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func workspaceFrontmatter(content string) (map[string]string, []string, error) {
	result := map[string]string{}
	lines := strings.Split(content, "\n")
	start, end, ok, err := frontmatterBounds(lines)
	if err != nil || !ok {
		return result, nil, err
	}
	var values map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines[start+1:end], "\n")), &values); err != nil {
		return nil, nil, err
	}
	for _, key := range []string{"interface_node", "external_mailbox_root", "external_workspace", "external_session"} {
		if v, ok := values[key]; ok {
			if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
				return nil, nil, fmt.Errorf("%s must be a string", key)
			}
			result[key] = v.Value
		}
	}
	var dirs []string
	if value, ok := values["body_file_dirs"]; ok {
		if value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
			return nil, nil, fmt.Errorf("body_file_dirs must be a nonempty list of absolute directories")
		}
		for _, dir := range value.Content {
			if dir.Kind != yaml.ScalarNode || dir.Tag != "!!str" || !filepath.IsAbs(dir.Value) || strings.ContainsAny(dir.Value, "\x00\r\n") {
				return nil, nil, fmt.Errorf("body_file_dirs must contain absolute directory paths")
			}
			dirs = append(dirs, dir.Value)
		}
	}
	return result, dirs, nil
}

func ParseEdges(edges []string) (map[string][]string, error) {
	result := map[string][]string{}
	for _, edge := range edges {
		nodes := strings.Split(edge, "---")
		if len(nodes) < 2 {
			return nil, fmt.Errorf("invalid edge %q", edge)
		}
		for i := range nodes {
			nodes[i] = strings.TrimSpace(nodes[i])
			if !validWorkspaceNode(nodes[i]) {
				return nil, fmt.Errorf("invalid edge node %q", nodes[i])
			}
		}
		for i := 0; i < len(nodes)-1; i++ {
			a, b := nodes[i], nodes[i+1]
			result[a] = append(result[a], b)
			result[b] = append(result[b], a)
		}
	}
	return result, nil
}

func appendUniqueNodeNames(order []string, names ...string) []string {
	seen := map[string]bool{}
	for _, s := range order {
		seen[s] = true
	}
	for _, s := range names {
		if s != "" && !seen[s] {
			order = append(order, s)
			seen[s] = true
		}
	}
	return order
}
