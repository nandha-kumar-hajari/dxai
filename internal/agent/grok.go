package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Grok starts Grok Build. Checked 2026-12-27 against version 1.0.116 and
// https://docs.grok.com/build/cli/reference.
type Grok struct{}

func (Grok) ID() string            { return "grok" }
func (Grok) Name() string          { return "Grok Build" }
func (Grok) Find() (string, error) { return find("grok", ".grok/bin/grok", ".local/bin/grok") }
func (Grok) InstallHint() string   { return "https://docs.grok.com/build/overview" }

func (Grok) Direct(args []string) bool {
	return hasFlag(args, "--version", "-v", "--help", "-h") || slices.Contains([]string{
		"agent", "clone", "completions", "dashboard", "doctor", "du", "disk-usage", "export", "help", "inspect", "leader",
		"login", "logout", "mcp", "memory", "models", "plugin", "sessions", "setup", "trace", "update", "usage",
		"version", "v", "worker", "worktree", "wrap",
	}, firstWord(args))
}

func (Grok) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path, Files: map[string][]byte{}}
	skillsOnly(&p, s, "Grok")
	home, err := homeOr("GROK_HOME", ".grok")
	if err != nil {
		return p, err
	}
	if len(s.Untrusted) > 0 {
		// Grok leaves a project's parts out until its own trust question is
		// answered with yes.
		trusted, err := grokTrusts(home, s.Dir)
		if err != nil {
			return p, err
		}
		if it, ok := loads(s, "grok"); ok && trusted {
			return p, alreadyTrusted("Grok", it)
		}
	}
	user, err := readCodexConfig(filepath.Join(home, "config.toml")) // the same [mcp_servers] table
	if err != nil {
		return p, err
	}
	servers := map[string]any{}
	for _, srv := range s.Servers {
		if user.Servers[srv.Name] != nil {
			p.Notes = append(p.Notes, ownServer(srv, "Grok"))
		} else if srv.URL != "" {
			servers[srv.Name] = map[string]any{"type": "http", "url": srv.URL}
		} else {
			servers[srv.Name] = map[string]any{"command": srv.Command, "args": srv.Args}
		}
	}
	if len(servers) > 0 {
		raw, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
		if err != nil {
			return p, err
		}
		p.Files["plugin/.claude-plugin/plugin.json"] = pluginManifest
		p.Files["plugin/.mcp.json"] = raw
		p.Args = append(p.Args, "--plugin-dir="+filepath.Join(s.SessionDir, "plugin"))
	}
	if skills := AllSkills(s); len(skills) > 0 {
		if hasFlag(s.UserArgs, "--rules") {
			p.Notes = append(p.Notes, "you passed your own --rules, so dxai's skills are not added")
		} else {
			p.Args = append(p.Args, "--rules="+skillList(skills))
		}
	}
	if s.Safety != "relaxed" {
		for _, c := range credentialFolders {
			p.Args = append(p.Args, "--deny=Read(~/"+c+"/**)")
		}
		for _, c := range credentialFiles {
			p.Args = append(p.Args, "--deny=Read(~/"+c+")")
		}
		if s.Safety == "strict" {
			p.Args = append(p.Args, "--deny=Read(**/.env)", "--deny=Read(**/.env.*)")
		}
	}
	if s.Options.Model != "" && !hasFlag(s.UserArgs, "--model", "-m") {
		p.Args = append(p.Args, "--model="+s.Options.Model)
	}
	if s.Options.Effort != "" && !hasFlag(s.UserArgs, "--reasoning-effort", "--effort") {
		p.Args = append(p.Args, "--reasoning-effort="+s.Options.Effort)
	}
	p.Args = append(p.Args, s.UserArgs...)
	return p, nil
}

// grokTrusts looks for the folder, or one above it, in Grok's own list. The
// file's layout is not documented, so any mention counts.
func grokTrusts(home, dir string) (bool, error) {
	raw, err := os.ReadFile(filepath.Join(home, "trusted_folders.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for d := dir; filepath.Dir(d) != d; d = filepath.Dir(d) {
		quoted, err := tomlValue(d)
		if err != nil {
			return false, err
		}
		if strings.Contains(string(raw), quoted) || strings.Contains(string(raw), "'"+d+"'") {
			return true, nil
		}
	}
	return false, nil
}
