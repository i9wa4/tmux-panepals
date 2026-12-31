// Package config embeds the standard configuration.
package config

import "embed"

//go:embed PANEPALS.md HEARTBEAT.md
var Content embed.FS
