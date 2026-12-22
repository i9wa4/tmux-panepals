// Package help embeds the canonical command and workflow documentation.
package help

import "embed"

//go:embed *.md
var Content embed.FS
