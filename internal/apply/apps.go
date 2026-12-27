// Package apply puts a Setup into apps that dxai cannot start with one, such
// as editors, and takes it out again. Only entries dxai wrote are ever changed.
package apply

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
)

// App is a program that reads its servers and skills from fixed places.
type App struct {
	ID, Name string
	MCP      string // the file that lists its servers, under "mcpServers"
	Skills   string // its folder for the user's own skills
	Check    string // how the user can see the result
	urlKey   string
	extra    map[string]any // keys every entry needs
	typed    bool           // entries need a "type"
	found    []string       // any of these means it is installed
	command  string
}

// Apps lists the apps for a home folder. Each place is the one in the vendor's
// own documentation on 2026-12-27.
func Apps(home string) []App {
	at := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	copilot := os.Getenv("COPILOT_HOME")
	if !filepath.IsAbs(copilot) {
		copilot = at(".copilot")
	}
	return []App{
		{ // docs.grok.com/build/agents-window/mcp and /skills
			ID: "cursor", Name: "Cursor (now Grok Build)", MCP: at(".cursor", "mcp.json"), Skills: at(".cursor", "skills"),
			urlKey: "url", typed: true, command: "cursor",
			found: []string{"/Applications/Cursor.app", "/Applications/Grok Build.app", at("AppData", "Local", "Programs", "cursor")},
			Check: "restart it, then look under Settings > MCP",
		},
		{ // code.visualstudio.com/docs/copilot/reference/mcp-configuration
			ID: "vscode", Name: "VS Code", MCP: filepath.Join(copilot, "mcp-config.json"), Skills: filepath.Join(copilot, "skills"),
			urlKey: "url", typed: true, extra: map[string]any{"tools": []string{"*"}}, command: "code",
			found: []string{"/Applications/Visual Studio Code.app", at("AppData", "Local", "Programs", "Microsoft VS Code")},
			Check: "restart it, choose Copilot as the session target, then look under MCP servers. Copilot CLI reads the same files",
		},
		{ // antigravity.google/docs/mcp and /docs/skills
			ID: "antigravity", Name: "Antigravity", MCP: at(".gemini", "config", "mcp_config.json"), Skills: at(".gemini", "config", "skills"),
			urlKey: "serverUrl", command: "agy",
			found: []string{"/Applications/Antigravity.app", "/Applications/Antigravity IDE.app", at("AppData", "Local", "Programs", "Antigravity")},
			Check: "restart it, or run: agy mcp list",
		},
		{ // docs.devin.ai/desktop/cascade/mcp and /skills
			ID: "devin", Name: "Devin", MCP: at(".config", "devin", "mcp_config.json"), Skills: at(".config", "devin", "skills"),
			urlKey: "url", command: "devin",
			found: []string{"/Applications/Devin.app", at("AppData", "Local", "Programs", "Devin")},
			Check: "restart it, or run: devin mcp list",
		},
	}
}

// Installed reports whether the app is on this computer.
func (a App) Installed() bool {
	if _, err := exec.LookPath(a.command); err == nil {
		return true
	}
	for _, p := range a.found {
		if runtime.GOOS != "darwin" && filepath.Ext(p) == ".app" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// entry spells one server the way the app reads it.
func (a App) entry(s agent.Server, env map[string]string) map[string]any {
	e := map[string]any{}
	for k, v := range a.extra {
		e[k] = v
	}
	kind := "http"
	if s.URL != "" {
		e[a.urlKey] = s.URL
	} else {
		kind = "stdio"
		e["command"], e["args"] = s.Command, s.Args
		if len(env) > 0 {
			e["env"] = env
		}
	}
	if a.typed {
		e["type"] = kind
	}
	return e
}
