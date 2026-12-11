// Package runexecai carries the interface's files inside the executable.
package runexecai

import "embed"

// Web holds the interface: one page, its style and its script.
//
//go:embed web
var Web embed.FS
