// Package audit lists what each agent can load on this computer. It only
// reads, and nothing leaves the computer.
package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/nandha-kumar-hajari/dxai/internal/check"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

// Problem is something to fix, most urgent level first.
type Problem struct {
	Level string // "high", "medium", "low"
	Where string
	What  string
}

// Report is the result.
type Report struct {
	Lines    []string
	Problems []Problem
}

func (r *Report) line(format string, args ...any) {
	r.Lines = append(r.Lines, printable(fmt.Sprintf(format, args...)))
}

func (r *Report) problem(level, where, what string) {
	// Two agents can load the same folder; one mention is enough.
	if p := (Problem{level, printable(where), printable(what)}); !slices.Contains(r.Problems, p) {
		r.Problems = append(r.Problems, p)
	}
}

// printable drops control characters, which could hide or fake lines.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7f && r < 0xa0 {
			return '?'
		}
		return r
	}, s)
}

// Run looks at the user's own agent settings and at the project's items.
func Run(home string, project, untrusted []trust.Item) Report {
	var r Report
	claude := envOr("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	claudeState := filepath.Join(home, ".claude.json")
	if os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		claudeState = filepath.Join(claude, ".claude.json")
	}
	r.line("Claude Code")
	r.claudeSettings(filepath.Join(claude, "settings.json"))
	r.claudeServers(claudeState)
	r.skills(filepath.Join(claude, "skills"))

	codex := envOr("CODEX_HOME", filepath.Join(home, ".codex"))
	r.line("Codex")
	r.codex(filepath.Join(codex, "config.toml"))
	r.skills(filepath.Join(codex, "skills"))
	r.skills(filepath.Join(home, ".agents", "skills"))

	if len(project) > 0 {
		r.line("This project")
	}
	for _, it := range project {
		pending := slices.ContainsFunc(untrusted, func(u trust.Item) bool { return u.Path == it.Path })
		state := "trusted"
		if pending {
			state = "not reviewed"
			r.problem("medium", it.Path, it.Summary+", and you have not reviewed it: dxai trust")
		}
		r.line("  %s: %s (%s)", it.Path, it.Summary, state)
	}
	order := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(r.Problems, func(i, j int) bool { return order[r.Problems[i].Level] < order[r.Problems[j].Level] })
	return r
}

// Print writes the report for a person.
func (r Report) Print(w io.Writer) {
	for _, l := range r.Lines {
		fmt.Fprintln(w, l)
	}
	if len(r.Problems) == 0 {
		fmt.Fprintln(w, "\nNo known problems found. That does not prove everything here is safe.")
		return
	}
	fmt.Fprintf(w, "\nFix first (%d):\n", len(r.Problems))
	for _, p := range r.Problems {
		fmt.Fprintf(w, "  %-6s %s\n         %s\n", p.Level, p.Where, p.What)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// read returns nil for a missing file and reports one it cannot read.
func (r *Report) read(path string) []byte {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.problem("medium", path, "could not be read, so it was not checked: "+err.Error())
	}
	return raw
}

func (r *Report) claudeSettings(path string) {
	raw := r.read(path)
	if raw == nil {
		return
	}
	var f struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
		Env     map[string]string `json:"env"`
		Plugins map[string]any    `json:"enabledPlugins"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		r.problem("medium", path, "could not be understood, so it was not checked: "+err.Error())
		return
	}
	for _, event := range sortedKeys(f.Hooks) {
		for _, group := range f.Hooks[event] {
			for _, h := range group.Hooks {
				if h.Command != "" {
					r.line("  hook on %s: %s", event, short(h.Command))
				}
			}
		}
	}
	for _, name := range sortedKeys(f.Plugins) {
		if on, ok := f.Plugins[name].(bool); !ok || on {
			r.line("  plugin %s", name)
		}
	}
	r.secrets(path, f.Env)
}

type server struct {
	Command string            `json:"command" toml:"command"`
	Args    []string          `json:"args" toml:"args"`
	URL     string            `json:"url" toml:"url"`
	Env     map[string]string `json:"env" toml:"env"`
	Headers map[string]string `json:"headers" toml:"http_headers"`
}

func (r *Report) claudeServers(path string) {
	raw := r.read(path)
	if raw == nil {
		return
	}
	var f struct {
		Servers  map[string]server `json:"mcpServers"`
		Projects map[string]struct {
			Servers map[string]server `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		r.problem("medium", path, "could not be understood, so it was not checked: "+err.Error())
		return
	}
	r.servers(path, f.Servers)
	for _, dir := range sortedKeys(f.Projects) {
		r.servers(path+" ("+dir+")", f.Projects[dir].Servers)
	}
}

func (r *Report) codex(path string) {
	raw := r.read(path)
	if raw == nil {
		return
	}
	var f struct {
		Servers map[string]server `toml:"mcp_servers"`
	}
	if _, err := toml.Decode(string(raw), &f); err != nil {
		r.problem("medium", path, "could not be understood, so it was not checked: "+err.Error())
		return
	}
	r.servers(path, f.Servers)
}

func (r *Report) servers(path string, servers map[string]server) {
	for _, name := range sortedKeys(servers) {
		s := servers[name]
		where := name + " in " + path
		if s.URL != "" {
			r.line("  server %s: %s", name, short(hideQuery(s.URL)))
			if strings.HasPrefix(s.URL, "http://") && !local.MatchString(s.URL) {
				r.problem("high", where, "connects without encryption")
			}
		} else {
			// Arguments can hold keys, so only the program and package are shown.
			pkg, floating := unpinned(s.Command, s.Args)
			r.line("  server %s: %s %s", name, filepath.Base(s.Command), pkg)
			if floating {
				r.problem("medium", where, "downloads "+pkg+" without a fixed version, so a bad release would run on the next start")
			}
		}
		r.secrets(where, s.Env)
		r.secrets(where, s.Headers)
	}
}

var (
	local       = regexp.MustCompile(`^http://(localhost|127\.0\.0\.1|\[::1\])(:|/|$)`)
	exact       = regexp.MustCompile(`(@|==)v?\d+\.\d+\.\d+[0-9A-Za-z.+-]*$`)
	secretName  = regexp.MustCompile(`(?i)(token|secret|password|passwd|api_?key|authorization|private_?key|credential)`)
	secretValue = regexp.MustCompile(`^(Bearer\s+)?(sk-|ghp_|gho_|github_pat_|glpat-|xox[abp]-|AKIA|ntn_|lin_api_|figd_|sbp_)`)
)

func hideQuery(url string) string {
	base, _, found := strings.Cut(url, "?")
	if found {
		return base + "?..."
	}
	return base
}

// unpinned names the package a launcher such as npx would fetch, and whether
// its version can change.
func unpinned(command string, args []string) (string, bool) {
	base := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(command), ".cmd"), ".exe")
	if (base == "npm" || base == "pnpm" || base == "yarn") && len(args) > 0 && slices.Contains([]string{"exec", "dlx", "x"}, args[0]) {
		args = args[1:]
	} else if base == "uv" && len(args) > 1 && args[0] == "tool" && args[1] == "run" {
		args = args[2:]
	} else if base != "npx" && base != "bunx" && base != "uvx" && base != "pipx" {
		return "", false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-p" || a == "--package" || a == "--from" {
			if i+1 < len(args) {
				return args[i+1], !exact.MatchString(args[i+1])
			}
		}
		if v, ok := strings.CutPrefix(a, "--package="); ok {
			return v, !exact.MatchString(v)
		}
		if a == "run" && base == "pipx" || strings.HasPrefix(a, "-") {
			continue
		}
		return a, !exact.MatchString(a) && !strings.HasPrefix(a, ".") && !filepath.IsAbs(a)
	}
	return "", false
}

// secrets reports keys written into a file, by name and never by value.
func (r *Report) secrets(where string, values map[string]string) {
	for _, name := range sortedKeys(values) {
		v := values[name]
		if v == "" || strings.Contains(v, "${") || strings.HasPrefix(v, "$") {
			continue
		}
		if secretValue.MatchString(v) || secretName.MatchString(name) && len(v) >= 16 {
			r.problem("medium", where, name+" is stored in this file as plain text")
		}
	}
}

func (r *Report) skills(root string) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		r.problem("medium", root, "could not be read, so it was not checked: "+err.Error())
		return
	}
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			continue
		}
		files, err := readTree(dir)
		if err != nil {
			r.problem("medium", dir, "could not be fully read, so it was not checked: "+err.Error())
			continue
		}
		r.line("  skill %s: %d files, %d scripts", e.Name(), len(files), len(check.Scripts(files)))
		for _, f := range check.Files(files) {
			level := "low"
			if f.Severity == check.Reject {
				level = "high"
			}
			r.problem(level, filepath.Join(dir, f.Path), f.Reason)
		}
	}
}

const maxSkillBytes = 64 << 20

func readTree(root string) (map[string][]byte, error) {
	files := map[string][]byte{}
	total := int64(0)
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && e.Name() == ".git" {
			return filepath.SkipDir
		}
		if !e.Type().IsRegular() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if total += info.Size(); total > maxSkillBytes {
			return errors.New("it is larger than 64 MB")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = data
		return err
	})
	return files, err
}

func short(s string) string {
	if r := []rune(s); len(r) > 100 {
		return string(r[:97]) + "..."
	}
	return s
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
