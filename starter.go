// Package starter contains goboot's version-matched starter project assets.
package starter

import "embed"

// Files contains the starter configs, editor schemas, and service templates.
//
//go:embed configs/*.yml schemas/* all:templates
var Files embed.FS
