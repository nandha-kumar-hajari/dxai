package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// OpenCode starts OpenCode. Checked 2026-12-27 against version 1.19.6 and
// https://opencode.ai/docs/config/.
type OpenCode struct{}

func (OpenCode) ID() string            { return "opencode" }
func (OpenCode) Name() string          { return "OpenCode" }
func (OpenCode) Find() (string, error) { return find("opencode", ".opencode/bin/opencode") }
func (OpenCode) InstallHint() string   { return "https://opencode.ai/docs/" }

func (OpenCode) Direct(args []string) bool {
	return hasFlag(args, "--version", "-v", "--help", "-h") || slices.Contains([]string{
		"completion", "acp", "mcp", "attach", "debug", "providers", "auth", "agent", "upgrade", "uninstall",
		"models", "stats", "export", "import", "github", "pr", "session", "plugin", "plug", "db",
	}, firstWord(args))
}

type openCodeConfig struct {
	Servers    map[string]any `json:"mcp"`
	Permission any            `json:"permission"`
	Model      string         `json:"model"`
}

func (OpenCode) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path, Links: map[string]string{}, Args: s.UserArgs}
	skillsOnly(&p, s, "OpenCode")
	if len(s.Untrusted) > 0 {
		for _, it := range s.Untrusted {
			if strings.HasPrefix(it.Path, ".opencode") || strings.Contains(it.Path, "/.opencode") {
				return p, fmt.Errorf("OpenCode has no way to leave out %s, which can run code. Review it and approve it, or remove it", it.Path)
			}
		}
		p.Env = append(p.Env, "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_EXTERNAL_SKILLS=1")
		if _, err := os.Stat(filepath.Join(s.Dir, "AGENTS.md")); err == nil {
			p.Notes = append(p.Notes, "OpenCode also ignores this project's AGENTS.md until you trust the project")
		}
	}

	// What the user set themselves has to win, and this layer would outrank it.
	var user openCodeConfig
	config, err := homeOr("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return p, err
	}
	files := []string{filepath.Join(config, "opencode", "opencode.json"), filepath.Join(config, "opencode", "opencode.jsonc"), os.Getenv("OPENCODE_CONFIG")}
	if len(s.Untrusted) == 0 {
		files = append(files, filepath.Join(s.Dir, "opencode.json"), filepath.Join(s.Dir, "opencode.jsonc"))
	}
	for _, f := range files {
		if f == "" {
			continue
		}
		if err := readJSONC(f, &user); err != nil {
			return p, err
		}
	}
	ours := map[string]any{}
	servers := map[string]any{}
	for _, srv := range s.Servers {
		if user.Servers[srv.Name] != nil {
			p.Notes = append(p.Notes, ownServer(srv, "OpenCode"))
		} else if srv.URL != "" {
			servers[srv.Name] = map[string]any{"type": "remote", "url": srv.URL}
		} else {
			servers[srv.Name] = map[string]any{"type": "local", "command": append([]string{srv.Command}, srv.Args...)}
		}
	}
	if len(servers) > 0 {
		ours["mcp"] = servers
	}
	if s.Options.Model != "" && user.Model == "" && !hasFlag(s.UserArgs, "--model", "-m") {
		ours["model"] = s.Options.Model
	}
	if s.Options.Effort != "" {
		p.Limits = append(p.Limits, "Effort: OpenCode sets this per model, in its own settings")
	}
	if s.Safety != "relaxed" {
		if user.Permission != nil {
			p.Notes = append(p.Notes, "using your own OpenCode permissions, so dxai's "+s.Safety+" safety level is not added")
		} else {
			ours["permission"] = openCodeRules(s.Safety)
			p.Limits = append(p.Limits, "Safety: OpenCode blocks these files for its own read tool and asks before each command, but has no sandbox")
		}
	}
	var own map[string]any
	if raw := os.Getenv("OPENCODE_CONFIG_CONTENT"); raw != "" {
		if err := json.Unmarshal(fsx.StripJSONC([]byte(raw)), &own); err != nil {
			return p, fmt.Errorf("OPENCODE_CONFIG_CONTENT: %w", err)
		}
	}
	raw, err := json.Marshal(overlay(ours, own))
	if err != nil {
		return p, err
	}
	p.Env = append(p.Env, "OPENCODE_CONFIG_CONTENT="+string(raw))
	if skills := AllSkills(s); len(skills) > 0 {
		if os.Getenv("OPENCODE_CONFIG_DIR") != "" {
			p.Notes = append(p.Notes, "your own OPENCODE_CONFIG_DIR is set, so dxai's skills are not added")
		} else {
			for _, sk := range skills {
				p.Links["opencode/skills/"+sk.Name] = sk.Dir
			}
			p.Env = append(p.Env, "OPENCODE_CONFIG_DIR="+filepath.Join(s.SessionDir, "opencode"))
		}
	}
	return p, nil
}

// openCodeRules asks before commands, because OpenCode allows them by default.
func openCodeRules(level string) map[string]any {
	read := map[string]any{}
	for _, c := range credentialFolders {
		read["~/"+c+"/**"] = "deny"
	}
	for _, c := range credentialFiles {
		read["~/"+c] = "deny"
	}
	if level == "strict" {
		for _, pattern := range []string{".env", ".env.*", "**/.env", "**/.env.*"} {
			read[pattern] = "deny"
		}
	}
	return map[string]any{"read": read, "bash": "ask", "external_directory": "ask"}
}
