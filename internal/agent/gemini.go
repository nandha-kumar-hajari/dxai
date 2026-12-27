package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// Gemini starts Gemini CLI. Checked 2026-12-27 against version 0.42.0 and
// https://geminicli.com/docs/reference/configuration/.
type Gemini struct{}

func (Gemini) ID() string            { return "gemini" }
func (Gemini) Name() string          { return "Gemini CLI" }
func (Gemini) Find() (string, error) { return find("gemini", ".local/bin/gemini") }
func (Gemini) InstallHint() string   { return "https://geminicli.com/docs/get-started/installation/" }

func (Gemini) Direct(args []string) bool {
	return hasFlag(args, "--version", "-v", "--help", "-h", "--list-extensions", "-l") || slices.Contains([]string{
		"mcp", "extensions", "extension", "skills", "skill", "hooks", "hook", "gemma",
	}, firstWord(args))
}

func (Gemini) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path, Files: map[string][]byte{}}
	home, err := homeOr("GEMINI_CLI_HOME", "")
	if err != nil {
		return p, err
	}
	home = filepath.Join(home, ".gemini")
	if len(s.Untrusted) > 0 {
		trusted, err := geminiTrusts(home, s)
		if err != nil {
			return p, err
		}
		if it, ok := loads(s, "gemini"); ok && trusted {
			return p, alreadyTrusted("Gemini", it)
		}
	}
	servers := map[string]any{}
	for _, srv := range s.Servers {
		if srv.URL != "" {
			servers[srv.Name] = map[string]any{"httpUrl": srv.URL}
		} else {
			servers[srv.Name] = map[string]any{"command": srv.Command, "args": srv.Args}
		}
	}
	// Gemini's lowest layer, so everything the user set wins.
	settings := map[string]any{"mcpServers": servers}
	if s.Options.Model != "" {
		settings["model"] = map[string]any{"name": s.Options.Model}
	}
	const layer = "GEMINI_CLI_SYSTEM_DEFAULTS_PATH"
	if os.Getenv(layer) != "" {
		p.Notes = append(p.Notes, "your own "+layer+" is set, so dxai's servers are not added")
	} else {
		raw, err := json.MarshalIndent(settings, "", "  ")
		if err != nil {
			return p, err
		}
		p.Files["defaults.json"] = raw
		p.Env = append(p.Env, layer+"="+filepath.Join(s.SessionDir, "defaults.json"))
	}
	if len(allSkills(s)) > 0 {
		p.Limits = append(p.Limits, "Skills: Gemini CLI has no way to add skills for one session")
	}
	if s.Safety != "relaxed" {
		p.Limits = append(p.Limits, "Safety: Gemini CLI keeps its own rules. It asks before commands, but does not block credential files")
	}
	if s.Options.Effort != "" {
		p.Limits = append(p.Limits, "Effort: Gemini CLI has no such setting")
	}
	p.Args = s.UserArgs
	return p, nil
}

func geminiTrusts(home string, s Session) (bool, error) {
	if os.Getenv("GEMINI_CLI_TRUST_WORKSPACE") == "true" || hasFlag(s.UserArgs, "--skip-trust") {
		return true, nil
	}
	var settings struct {
		Security struct {
			FolderTrust struct {
				Enabled *bool `json:"enabled"`
			} `json:"folderTrust"`
		} `json:"security"`
	}
	if err := readJSONC(filepath.Join(home, "settings.json"), &settings); err != nil {
		return false, err
	}
	if on := settings.Security.FolderTrust.Enabled; on != nil && !*on {
		return true, nil
	}
	file := os.Getenv("GEMINI_CLI_TRUSTED_FOLDERS_PATH")
	if file == "" {
		file = filepath.Join(home, "trustedFolders.json")
	}
	folders := map[string]string{}
	if err := readJSONC(file, &folders); err != nil {
		return false, err
	}
	for folder, level := range folders {
		if level == "TRUST_PARENT" {
			folder = filepath.Dir(folder)
		} else if level != "TRUST_FOLDER" {
			continue
		}
		if covers([]string{folder}, s.Dir) {
			return true, nil
		}
	}
	return false, nil
}
