package config

import (
	"errors"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// parseHeartbeatDefaults reads only the selected configuration. A custom file
// never inherits the embedded heartbeat body.
func parseHeartbeatDefaults(content string) (string, error) {
	lines := strings.Split(content, "\n")
	start, end, ok, err := frontmatterBounds(lines)
	if err != nil || !ok {
		return "", err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines[start+1:end], "\n")+"\n"), &doc); err != nil {
		return "", err
	}
	if len(doc.Content) == 0 {
		return "", nil
	}
	heartbeat := mappingValue(doc.Content[0], "heartbeat")
	if heartbeat == nil {
		// Read existing custom files during migration.
		heartbeat = mappingValue(mappingValue(mappingValue(doc.Content[0], "daemon"), "defaults"), "heartbeat")
	}
	if heartbeat == nil {
		return "", nil
	}
	body := mappingValue(heartbeat, "body")
	if body == nil || body.Kind != yaml.ScalarNode || body.Value == "" || len(body.Value) > 60*1024 || !utf8.ValidString(body.Value) {
		return "", errors.New("heartbeat body must contain 1 to 61440 UTF-8 bytes")
	}
	return body.Value, nil
}
