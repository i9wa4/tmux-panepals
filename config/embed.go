// Package config embeds the standard configuration.
package config

import "embed"

//go:embed panepals.md heartbeat.md
var Content embed.FS
