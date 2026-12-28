// Package skill carries the instructions that teach AI agents to use jobproof.
package skill

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed SKILL.md
var Text string

// Install writes the skill under root, once for Claude Code and once for the
// agents that share .agents/skills (Codex, Cursor, Copilot, OpenCode and others).
func Install(root string) ([]string, error) {
	var out []string
	for _, d := range []string{".claude", ".agents"} {
		dir := filepath.Join(root, d, "skills", "jobproof")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return out, err
		}
		f := filepath.Join(dir, "SKILL.md")
		if err := os.WriteFile(f, []byte(strings.ReplaceAll(Text, "\r", "")), 0o644); err != nil {
			return out, err
		}
		out = append(out, f)
	}
	return out, nil
}
