// Package skill makes the agent workflow available in the installed binary.
package skill

import _ "embed"

// Markdown is the Go Anything migration skill.
//
//go:embed SKILL.md
var Markdown string
