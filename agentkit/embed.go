// Package agentkit embeds the project instructions, skills and their licenses.
package agentkit

import "embed"

//go:embed AGENTS.md .agents/skills/*/SKILL.md .agents/licenses/*
var Files embed.FS
