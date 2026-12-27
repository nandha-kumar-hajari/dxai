package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Claude starts Claude Code. Checked 2026-12-27 against version 2.1.358 and
// https://code.claude.com/docs/en/settings and /cli-reference.
type Claude struct{}

func (Claude) ID() string   { return "claude" }
func (Claude) Name() string { return "Claude Code" }

func (Claude) Find() (string, error) { return find("claude", ".local/bin/claude") }

func (Claude) InstallHint() string { return "https://code.claude.com/docs/en/setup" }

func (Claude) Direct(args []string) bool {
	if hasFlag(args, "--version", "-v", "--help", "-h", "--bare", "--safe-mode") {
		return true
	}
	return slices.Contains([]string{
		"accept-program", "agents", "attach", "auth", "auto-mode", "doctor", "gateway", "import", "install",
		"logs", "mcp", "plugin", "plugins", "purge", "respawn", "rm", "setup-token", "stop", "kill",
		"ultrareview", "update", "upgrade",
	}, firstWord(args))
}

func (Claude) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path, Files: map[string][]byte{}, Links: map[string]string{}}

	settingsArg, args, err := takeSettings(s.UserArgs)
	if err != nil {
		return p, err
	}
	existing, err := claudeUserSettings(s)
	if err != nil {
		return p, err
	}
	ours := map[string]any{}
	if s.Safety != "relaxed" {
		var deny []any
		for _, c := range credentialFolders {
			deny = append(deny, "Read(~/"+c+"/**)")
		}
		for _, c := range credentialFiles {
			deny = append(deny, "Read(~/"+c+")")
		}
		if s.Safety == "strict" {
			deny = append(deny, "Read(./.env)", "Read(./.env.*)", "Read(./**/.env)", "Read(./**/.env.*)")
			// The rules above only cover commands Claude can recognise. Its
			// sandbox makes the system enforce them for every program.
			if !existing["sandbox"] {
				ours["sandbox"] = map[string]any{"enabled": true, "autoAllowBashIfSandboxed": false}
			}
		}
		ours["permissions"] = map[string]any{"deny": deny}
	}
	if !existing["statusLine"] {
		ours["statusLine"] = map[string]any{"type": "command", "command": shellQuote(s.Self) + " statusline"}
	}
	merged, err := json.MarshalIndent(overlay(ours, settingsArg), "", "  ")
	if err != nil {
		return p, err
	}
	p.Files["settings.json"] = merged
	p.Args = append(p.Args, "--settings="+filepath.Join(s.SessionDir, "settings.json"))

	if len(s.Untrusted) > 0 {
		if hasFlag(args, "--setting-sources") {
			return p, errors.New("--setting-sources cannot be used while this project is not trusted")
		}
		// Leaves out the project's hooks, servers, skills and settings.
		p.Args = append(p.Args, "--setting-sources=user")
		for _, name := range []string{"CLAUDE.md", ".claude/CLAUDE.md", "AGENTS.md"} {
			if _, err := os.Stat(filepath.Join(s.Dir, name)); err == nil {
				p.Notes = append(p.Notes, "Claude also ignores this project's "+name+" until you trust the project")
			}
		}
	}

	if len(s.Skills) > 0 {
		p.Files["plugin/.claude-plugin/plugin.json"] = pluginManifest
		linkSkills(&p, s.Skills)
		p.Args = append(p.Args, "--plugin-dir="+filepath.Join(s.SessionDir, "plugin"))
	}

	for _, pl := range s.Plugins {
		if err := claudePlugin(&p, pl); err != nil {
			return p, err
		}
		p.Args = append(p.Args, "--plugin-dir="+filepath.Join(s.SessionDir, "plugins", pl.Name))
	}

	servers := map[string]any{}
	taken, err := claudeServers(s)
	if err != nil {
		return p, err
	}
	for _, srv := range s.Servers {
		if taken[srv.Name] {
			p.Notes = append(p.Notes, srv.Name+": using the one you already set up in Claude")
			continue
		}
		if srv.URL != "" {
			servers[srv.Name] = map[string]any{"type": "http", "url": srv.URL}
		} else {
			servers[srv.Name] = map[string]any{"type": "stdio", "command": srv.Command, "args": srv.Args}
		}
	}
	if len(servers) > 0 {
		raw, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
		if err != nil {
			return p, err
		}
		p.Files["mcp.json"] = raw
		// The "=" matters: --mcp-config takes a list and would swallow a prompt.
		p.Args = append(p.Args, "--mcp-config="+filepath.Join(s.SessionDir, "mcp.json"))
	}
	if s.Options.Model != "" && !hasFlag(args, "--model") {
		p.Args = append(p.Args, "--model="+s.Options.Model)
	}
	if s.Options.Effort != "" && !hasFlag(args, "--effort") {
		p.Args = append(p.Args, "--effort="+s.Options.Effort)
	}
	p.Args = append(p.Args, args...)
	return p, nil
}

// Parts of a plugin that Claude only reads, or runs when the user asks.
var pluginParts = []string{"skills", "commands", "agents", "scripts", "references", "assets", "templates", "examples", "shared", "utils", "core"}

// Parts that start programs or change settings. They never load through dxai.
var pluginNever = []string{".claude-plugin", ".mcp.json", ".lsp.json", "monitors", "settings.json", "bin", "workflows"}

// claudePlugin rebuilds a plugin from links to its verified files, leaving out
// whatever has not been approved.
func claudePlugin(p *Plan, pl Plugin) error {
	entries, err := os.ReadDir(pl.Dir)
	if errors.Is(err, fs.ErrNotExist) { // --explain does not download
		p.Notes = append(p.Notes, "Plugin "+pl.Name+" will be downloaded on the first start")
	} else if err != nil {
		return err
	}
	base := "plugins/" + pl.Name + "/"
	manifest, err := json.Marshal(map[string]string{"name": pl.Name, "version": "1.0.0"})
	if err != nil {
		return err
	}
	p.Files[base+".claude-plugin/plugin.json"] = manifest
	for _, e := range entries {
		if slices.Contains(pluginParts, e.Name()) || pl.Allowed && !slices.Contains(pluginNever, e.Name()) {
			p.Links[base+e.Name()] = filepath.Join(pl.Dir, e.Name())
		}
	}
	return nil
}

func claudeHome() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".claude"), err
}

// claudeUserSettings returns the top-level keys the user or a trusted project
// already set. Launch settings outrank them, so dxai must not repeat them.
func claudeUserSettings(s Session) (map[string]bool, error) {
	home, err := claudeHome()
	if err != nil {
		return nil, err
	}
	paths := []string{filepath.Join(home, "settings.json")}
	if len(s.Untrusted) == 0 {
		paths = append(paths, filepath.Join(s.Dir, ".claude", "settings.json"), filepath.Join(s.Dir, ".claude", "settings.local.json"))
	}
	keys := map[string]bool{}
	for _, path := range paths {
		var m map[string]json.RawMessage
		if err := readJSON(path, &m); err != nil {
			return nil, err
		}
		for k := range m {
			keys[k] = true
		}
	}
	return keys, nil
}

// claudeServers returns the servers Claude will already load here.
func claudeServers(s Session) (map[string]bool, error) {
	path := ""
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		path = filepath.Join(d, ".claude.json")
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, ".claude.json")
	}
	type servers map[string]json.RawMessage
	var user struct {
		Servers  servers `json:"mcpServers"`
		Projects map[string]struct {
			Servers servers `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := readJSON(path, &user); err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for name := range user.Servers {
		taken[name] = true
	}
	if len(s.Untrusted) > 0 {
		return taken, nil
	}
	for name := range user.Projects[s.Dir].Servers {
		taken[name] = true
	}
	var project struct {
		Servers servers `json:"mcpServers"`
	}
	if err := readJSON(filepath.Join(s.Dir, ".mcp.json"), &project); err != nil {
		return nil, err
	}
	for name := range project.Servers {
		taken[name] = true
	}
	return taken, nil
}

// readJSON leaves v alone when the file does not exist.
func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// takeSettings pulls the user's own --settings out of args so it can be merged
// with ours; Claude keeps only one.
func takeSettings(args []string) (map[string]any, []string, error) {
	var rest []string
	var value string
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if v, ok := strings.CutPrefix(args[i], "--settings="); ok {
			value = v
		} else if args[i] == "--settings" && i+1 < len(args) {
			i++
			value = args[i]
		} else {
			rest = append(rest, args[i])
		}
	}
	if value == "" {
		return nil, rest, nil
	}
	raw := []byte(value)
	if !strings.HasPrefix(strings.TrimSpace(value), "{") {
		var err error
		if raw, err = os.ReadFile(value); err != nil {
			return nil, nil, fmt.Errorf("--settings: %w", err)
		}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, nil, fmt.Errorf("--settings: %w", err)
	}
	return m, rest, nil
}

// overlay puts top over base: maps merge, lists join, single values replace.
func overlay(base, top map[string]any) map[string]any {
	for k, v := range top {
		switch v := v.(type) {
		case map[string]any:
			if b, ok := base[k].(map[string]any); ok {
				base[k] = overlay(b, v)
				continue
			}
		case []any:
			if b, ok := base[k].([]any); ok {
				base[k] = append(b, v...)
				continue
			}
		}
		base[k] = v
	}
	return base
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " \t'\"\\$`&;|<>()*?[]{}!#~") {
		return s
	}
	if filepath.Separator == '\\' {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
