// Package config embeds the standard configuration.
package config

import "embed"

//go:embed panepals.md
var Content embed.FS
