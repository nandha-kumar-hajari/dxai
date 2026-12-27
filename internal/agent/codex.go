package agent

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Codex starts the Codex CLI. Checked 2026-12-27 against version 0.174.0 and
// https://learn.chatgpt.com/docs/config-file/config-reference.
type Codex struct{}

func (Codex) ID() string   { return "codex" }
func (Codex) Name() string { return "Codex" }

func (Codex) Find() (string, error) { return find("codex", ".local/bin/codex") }

func (Codex) InstallHint() string { return "https://learn.chatgpt.com/docs/codex/cli" }

func (Codex) Direct(args []string) bool {
	if hasFlag(args, "--version", "-V", "--help", "-h") {
		return true
	}
	return slices.Contains([]string{
		"login", "logout", "mcp", "plugin", "app-server", "remote-control", "app", "completion", "update", "doctor",
		"sandbox", "debug", "apply", "a", "queue", "archive", "delete", "migrate-rollouts", "migrate-nfs-db",
		"unarchive", "cloud", "exec-server", "features", "help",
	}, firstWord(args))
}

type codexConfig struct {
	Instructions string         `toml:"developer_instructions"`
	SandboxMode  string         `toml:"sandbox_mode"`
	Permissions  string         `toml:"default_permissions"`
	Servers      map[string]any `toml:"mcp_servers"`
	Projects     map[string]struct {
		Trust string `toml:"trust_level"`
	} `toml:"projects"`
}

func (Codex) Plan(path string, s Session) (Plan, error) {
	p := Plan{Path: path}
	skillsOnly(&p, s, "Codex")
	home, err := codexHome()
	if err != nil {
		return p, err
	}
	user, err := readCodexConfig(filepath.Join(home, "config.toml"))
	if err != nil {
		return p, err
	}
	set := func(key string, value any) error {
		v, err := tomlValue(value)
		if err != nil {
			return err
		}
		p.Args = append(p.Args, "-c", key+"="+v)
		return nil
	}
	taken := map[string]bool{}
	for name := range user.Servers {
		taken[name] = true
	}

	if len(s.Untrusted) > 0 {
		if err := codexUntrusted(&p, s, user, set); err != nil {
			return p, err
		}
	} else if cfg, err := readCodexConfig(filepath.Join(s.Dir, ".codex", "config.toml")); err != nil {
		return p, err
	} else {
		for name := range cfg.Servers {
			taken[name] = true
		}
	}

	for _, srv := range s.Servers {
		if taken[srv.Name] {
			p.Notes = append(p.Notes, srv.Name+": using the one you already set up in Codex")
			continue
		}
		key := "mcp_servers." + srv.Name
		if srv.URL != "" {
			err = set(key+".url", srv.URL)
		} else {
			err = errors.Join(set(key+".command", srv.Command), set(key+".args", srv.Args))
		}
		if err != nil {
			return p, err
		}
	}
	if skills := AllSkills(s); len(skills) > 0 {
		// Codex only finds skills in fixed folders, so point it at ours in words.
		if err := set("developer_instructions", strings.TrimSpace(user.Instructions+"\n\n"+skillList(skills))); err != nil {
			return p, err
		}
	}
	if s.Safety != "relaxed" {
		// Codex uses either these rules or the older sandbox settings, never
		// both, so a user's own choice is left alone.
		if user.SandboxMode != "" || user.Permissions != "" || hasFlag(s.UserArgs,
			"--sandbox", "-s", "--profile", "-p", "--full-auto", "--dangerously-bypass-approvals-and-sandbox", "--yolo") {
			p.Notes = append(p.Notes, "using your own Codex sandbox settings, so dxai's "+s.Safety+" safety level is not added")
		} else if err := errors.Join(
			set("permissions."+codexRules, codexSafety(s, user)), set("default_permissions", codexRules)); err != nil {
			return p, err
		}
	}
	if s.Options.Model != "" && !hasFlag(s.UserArgs, "--model", "-m") {
		if err := set("model", s.Options.Model); err != nil {
			return p, err
		}
	}
	if s.Options.Effort != "" {
		if err := set("model_reasoning_effort", s.Options.Effort); err != nil {
			return p, err
		}
	}
	p.Args = append(p.Args, s.UserArgs...)
	return p, nil
}

// codexUntrusted leaves out what an unapproved project carries. Codex reads a
// project's config.toml and hooks only after its own trust question; if that
// was answered yes, no launch option can undo it, so dxai stops instead.
func codexUntrusted(p *Plan, s Session, user codexConfig, set func(string, any) error) error {
	var skills []map[string]any
	for _, it := range s.Untrusted {
		switch {
		case strings.Contains(it.Path, ".codex/") && !strings.HasSuffix(it.Path, "/skills"):
			if codexTrusts(user, s.Dir) || hasFlag(s.UserArgs, "--trust") {
				return alreadyTrusted("Codex", it)
			}
		case it.For("codex") && len(it.Agents) > 0:
			found, err := skillFiles(s.Dir)
			if err != nil {
				return err
			}
			for _, f := range found {
				skills = append(skills, map[string]any{"path": f, "enabled": false})
			}
		case strings.HasSuffix(it.Path, "AGENTS.md") || strings.HasSuffix(it.Path, "AGENTS.override.md"):
			if err := set("project_doc_max_bytes", 0); err != nil {
				return err
			}
		}
	}
	if len(skills) > 0 {
		return set("skills.config", skills)
	}
	return nil
}

// skillFiles lists the project skills Codex would load, in dir and above it.
func skillFiles(dir string) ([]string, error) {
	var out []string
	for d := dir; ; d = filepath.Dir(d) {
		for _, base := range []string{filepath.Join(d, ".agents", "skills"), filepath.Join(d, ".codex", "skills")} {
			err := filepath.WalkDir(base, func(path string, e fs.DirEntry, err error) error {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				if err != nil {
					return err
				}
				if e.Name() == "SKILL.md" {
					out = append(out, path)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || filepath.Dir(d) == d {
			slices.Sort(out)
			return slices.Compact(out), nil
		}
	}
}

func codexTrusts(user codexConfig, dir string) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if user.Projects[d].Trust == "trusted" {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

func skillList(skills []Skill) string {
	var b strings.Builder
	b.WriteString("Extra skills are available. When a task matches one, read its SKILL.md first and follow it.\n")
	for _, sk := range skills {
		fmt.Fprintf(&b, "- %s: %s (file: %s)\n", sk.Name, sk.Description, filepath.Join(sk.Dir, "SKILL.md"))
	}
	return b.String()
}

func codexHome() (string, error) {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".codex"), err
}

func readCodexConfig(path string) (codexConfig, error) {
	var c codexConfig
	_, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

const codexRules = "dxai"

// codexSafety keeps commands away from credential files. The system enforces
// it for every program a command starts.
func codexSafety(s Session, user codexConfig) map[string]any {
	files := map[string]any{}
	for _, c := range slices.Concat(credentialFolders, credentialFiles) {
		files["~/"+c] = "deny"
	}
	if s.Safety == "strict" {
		files[":workspace_roots"] = map[string]any{"**/.env": "deny", "**/.env.*": "deny"}
		files["glob_scan_max_depth"] = 6 // how far Linux and Windows look for them
	}
	// Codex lets commands write only in projects it was told to trust. Never
	// start from more than that.
	base := ":read-only"
	if len(s.Untrusted) == 0 && codexTrustsExactly(user, s.Dir) {
		base = ":workspace"
	}
	return map[string]any{"extends": base, "filesystem": files}
}

// codexTrustsExactly looks only at the folder and its git root, which is where
// Codex records its own answer.
func codexTrustsExactly(user codexConfig, dir string) bool {
	if t := user.Projects[dir].Trust; t != "" {
		return t == "trusted"
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return user.Projects[d].Trust == "trusted"
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

// tomlValue writes one value the way it would appear after "key = ", with
// tables kept on one line.
func tomlValue(v any) (string, error) {
	switch v := v.(type) {
	case []map[string]any:
		parts := make([]string, len(v))
		for i, m := range v {
			var err error
			if parts[i], err = tomlValue(m); err != nil {
				return "", err
			}
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	case map[string]any:
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			key, err := tomlValue(k)
			if err != nil {
				return "", err
			}
			value, err := tomlValue(v[k])
			if err != nil {
				return "", err
			}
			parts = append(parts, key+"="+value)
		}
		return "{" + strings.Join(parts, ",") + "}", nil
	}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(map[string]any{"v": v}); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimPrefix(b.String(), "v = ")), nil
}
