// Package skills embeds the complete canonical Skill packages.
package skills

import "embed"

//go:embed */SKILL.md */references/*.md tiers.json
var Content embed.FS
