package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Copilot starts GitHub Copilot CLI. Checked 2026-12-27 against version
// 1.0.129, its built-in help, and https://docs.github.com/en/copilot/concepts/agents/about-copilot-cli.
type Copilot struct{}

func (Copilot) ID() string            { return "copilot" }
func (Copilot) Name() string          { return "Copilot CLI" }
func (Copilot) Find() (string, error) { return find("copilot", ".local/bin/copilot") }
func (Copilot) InstallHint() string {
	return "https://docs.github.com/en/copilot/how-tos/copilot-cli/install-copilot-cli"
}

func (Copilot) Direct(args []string) bool {
	return hasFlag(args, "--version", "-v", "--help", "-h", "--acp") || slices.Contains([]string{
		"app", "login", "help", "init", "config", "update", "version", "workflow", "sessions", "memories",
		"plugin", "mcp", "skill", "instruction", "lsp", "sandbox", "completion",
	}, firstWord(args))
}

func (Copilot) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path, Files: map[string][]byte{}, Links: map[string]string{}}
	skillsOnly(&p, s, "Copilot")
	home, err := homeOr("COPILOT_HOME", ".copilot")
	if err != nil {
		return p, err
	}
	skills := allSkills(s)
	if len(s.Untrusted) > 0 {
		var state struct {
			Trusted []string `json:"trustedFolders"`
		}
		if err := readJSONC(filepath.Join(home, "config.json"), &state); err != nil {
			return p, err
		}
		if covers(state.Trusted, s.Dir) || hasFlag(s.UserArgs, "--trust-folder") {
			for _, it := range s.Untrusted {
				if it.For("copilot") && len(it.Agents) > 0 && !isSkills(it) {
					return p, alreadyTrusted("Copilot", it)
				}
			}
		}
		// Copilot offers a project's skills even in a folder it does not trust.
		// They can only be left out by turning its skill tool off.
		if slices.ContainsFunc(s.Untrusted, isSkills) {
			p.Args = append(p.Args, "--excluded-tools=skill")
			p.Notes = append(p.Notes, "all skills are off in Copilot until you trust this project's own")
			skills = nil
		}
	}
	if len(skills) > 0 {
		p.Files["plugin/.claude-plugin/plugin.json"] = pluginManifest
		linkSkills(&p, skills)
		p.Args = append(p.Args, "--plugin-dir="+filepath.Join(s.SessionDir, "plugin"))
	}

	var user struct {
		Servers map[string]any `json:"mcpServers"`
	}
	if err := readJSONC(filepath.Join(home, "mcp-config.json"), &user); err != nil {
		return p, err
	}
	servers := map[string]any{}
	for _, srv := range s.Servers {
		if user.Servers[srv.Name] != nil {
			p.Notes = append(p.Notes, ownServer(srv, "Copilot"))
		} else if srv.URL != "" {
			servers[srv.Name] = map[string]any{"type": "http", "url": srv.URL, "tools": []string{"*"}}
		} else {
			servers[srv.Name] = map[string]any{"type": "local", "command": srv.Command, "args": srv.Args, "tools": []string{"*"}}
		}
	}
	if len(servers) > 0 {
		raw, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
		if err != nil {
			return p, err
		}
		p.Files["mcp.json"] = raw
		p.Args = append(p.Args, "--additional-mcp-config=@"+filepath.Join(s.SessionDir, "mcp.json"))
	}
	switch s.Safety {
	case "standard":
		p.Limits = append(p.Limits, "Safety: Copilot asks before it reads outside the project, but does not block credential files. The strict level turns on its sandbox, which does")
	case "strict":
		if !hasFlag(s.UserArgs, "--sandbox") {
			p.Args = append(p.Args, "--sandbox")
		}
		p.Limits = append(p.Limits, "Safety: Copilot's sandbox blocks credential files, but not .env files inside the project")
	}
	if s.Options.Model != "" && !hasFlag(s.UserArgs, "--model") && os.Getenv("COPILOT_MODEL") == "" {
		p.Args = append(p.Args, "--model="+s.Options.Model)
	}
	if s.Options.Effort != "" && !hasFlag(s.UserArgs, "--reasoning-effort") {
		p.Args = append(p.Args, "--reasoning-effort="+s.Options.Effort)
	}
	p.Args = append(p.Args, s.UserArgs...)
	return p, nil
}

// homeOr returns the folder an agent keeps its settings in.
func homeOr(env, folder string) (string, error) {
	if d := os.Getenv(env); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(folder)), err
}

func ownServer(srv Server, agent string) string {
	return srv.Name + ": using the one you already set up in " + strings.TrimSpace(agent)
}
