// Package trust finds the parts of a project that can make an agent run
// something, and remembers which exact versions the user approved.
package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/nandha-kumar-hajari/dxai/internal/check"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/setup"
)

// Item is one thing in the project that needs the user's trust.
type Item struct {
	Path    string   // relative to the project root, with slashes
	Summary string   // plain words: what it can do
	Details []string // the commands or addresses themselves
	Digest  string
	Agents  []string // the agents that would load it; empty means all
}

// For reports whether the agent would load this item.
func (i Item) For(agent string) bool { return len(i.Agents) == 0 || slices.Contains(i.Agents, agent) }

// Several agents read each other's folders. Tested 2026-12-27.
var (
	claude    = []string{"claude"}
	codex     = []string{"codex"}
	copilot   = []string{"copilot"}
	gemini    = []string{"gemini"}
	grok      = []string{"grok"}
	opencode  = []string{"opencode"}
	likeHooks = []string{"claude", "copilot", "grok"}
	mcpFile   = []string{"claude", "copilot", "grok"}
	skillsOf  = []string{"claude", "copilot", "grok", "opencode"}
	shared    = []string{"codex", "copilot", "gemini", "grok", "opencode"}
)

// ProjectRoot returns the git root above dir, or dir itself when it carries a
// dxai.toml or agent settings. The home folder is never a project: its agent
// folders are the user's own.
func ProjectRoot(dir string) string {
	home, _ := os.UserHomeDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for d := dir; ; d = filepath.Dir(d) {
		if d == home {
			break
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	if dir == home || filepath.Dir(dir) == dir {
		return ""
	}
	return dir
}

// Scan lists what the project carries, looking in every folder from root down
// to dir, because agents read settings from all of them.
func Scan(root, dir string) ([]Item, error) {
	if root == "" {
		return nil, nil
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return nil, err
	}
	if !fsx.Inside(root, dir) {
		return nil, fmt.Errorf("%s is not inside %s", dir, root)
	}
	var folders []string
	for d := dir; fsx.Inside(root, d); d = filepath.Dir(d) {
		folders = append(folders, d)
		if d == root {
			break
		}
	}
	s := scanner{root: root}
	for _, d := range folders {
		s.folder(d)
	}
	if s.err != nil {
		return nil, s.err
	}
	sort.Slice(s.items, func(i, j int) bool { return s.items[i].Path < s.items[j].Path })
	return s.items, nil
}

type scanner struct {
	root  string
	items []Item
	err   error
}

func (s *scanner) folder(d string) {
	in := func(parts ...string) string { return filepath.Join(append([]string{d}, parts...)...) }
	s.claudeSettings(in(".claude", "settings.json"), false)
	s.claudeSettings(in(".claude", "settings.local.json"), true)
	s.mcpJSON(in(".mcp.json"), mcpFile)
	s.tree(in(".claude", "skills"), skillsOf, "adds skills")
	for _, sub := range []string{"agents", "commands", "plugins"} {
		s.tree(in(".claude", sub), claude, "adds Claude "+sub)
	}
	s.codexConfig(in(".codex", "config.toml"))
	s.file(in(".codex", "hooks.json"), codex, "runs commands during Codex sessions")
	s.tree(in(".codex", "skills"), codex, "adds Codex skills")
	s.tree(in(".agents"), shared, "adds skills or plugins")

	s.tree(in(".github", "hooks"), copilot, "runs commands during Copilot sessions")
	s.mcpJSON(in(".github", "mcp.json"), copilot)
	for _, sub := range []string{"skills", "agents", "plugins", "extensions", "copilot"} {
		s.tree(in(".github", sub), copilot, "adds Copilot "+sub)
	}
	s.tree(in(".gemini"), gemini, "changes Gemini settings, and can run commands")
	s.tree(in(".grok"), grok, "changes Grok settings, and can run commands")
	s.mcpJSON(in(".cursor", "mcp.json"), grok)
	s.file(in(".cursor", "hooks.json"), grok, "runs commands during Grok sessions")
	s.tree(in(".cursor", "skills"), grok, "adds skills")
	s.tree(in(".opencode"), opencode, "changes OpenCode settings, and can run code")
	s.file(in("opencode.json"), opencode, "changes OpenCode settings, and can start servers")
	s.file(in("opencode.jsonc"), opencode, "changes OpenCode settings, and can start servers")

	if d == s.root { // dxai reads these from the root only
		for _, name := range []string{setup.FileName, setup.LocalFileName} {
			s.file(in(name), nil, "changes your dxai Setup for this project")
		}
	}
	for _, name := range []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", "AGENTS.override.md", "GEMINI.md", ".github/copilot-instructions.md"} {
		s.instructions(in(filepath.FromSlash(name)))
	}
}

func (s *scanner) read(path string) ([]byte, bool) {
	if s.err != nil {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotDir) {
		return nil, false
	}
	if err != nil {
		s.err = err
		return nil, false
	}
	return data, true
}

func (s *scanner) add(path string, agents []string, summary, digest string, details []string) {
	if digest != "" {
		var used []string
		digest, used = s.withScripts(path, digest)
		details = append(details, used...)
	}
	rel, err := filepath.Rel(s.root, path)
	if err != nil {
		rel = path
	}
	s.items = append(s.items, Item{Path: filepath.ToSlash(rel), Agents: agents, Summary: summary, Digest: digest, Details: details})
}

func (s *scanner) file(path string, agents []string, summary string) {
	if data, ok := s.read(path); ok {
		s.add(path, agents, summary, fsx.Hash(data), nil)
	}
}

func (s *scanner) tree(path string, agents []string, summary string) {
	if s.err != nil {
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return
	}
	digest, err := fsx.HashTree(path, true)
	if errors.Is(err, fsx.ErrSpecialFile) {
		// A link out of the project can change without the project changing, so
		// it can never be remembered as trusted.
		s.add(path, agents, summary+", through a link to somewhere else", "", nil)
		return
	}
	if err != nil {
		s.err = err
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		s.err = err
		return
	}
	if len(entries) == 0 {
		return
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	s.add(path, agents, summary, digest, names)
}

// claudeSettings covers hooks, environment variables, permissions and every
// other key. The user's own untracked settings.local.json changes whenever
// they approve a permission, so there only the other keys count.
func (s *scanner) claudeSettings(path string, local bool) {
	data, ok := s.read(path)
	if !ok {
		return
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		s.add(path, likeHooks, "has Claude settings that cannot be read", fsx.Hash(data), nil)
		return
	}
	if local && !s.tracked(path) {
		delete(m, "permissions")
		if len(m) == 0 {
			return
		}
		if data, s.err = json.Marshal(m); s.err != nil {
			return
		}
	}
	var details []string
	if raw, ok := m["hooks"]; ok {
		details = append(details, commandsIn(raw)...)
	}
	for _, key := range []string{"apiKeyHelper", "statusLine", "awsAuthRefresh", "awsCredentialExport", "otelHeadersHelper", "env", "permissions"} {
		if raw, ok := m[key]; ok {
			details = append(details, key+": "+shorten(string(raw)))
		}
	}
	summary := "changes Claude settings"
	if _, ok := m["hooks"]; ok {
		summary = "runs commands during Claude sessions"
	}
	s.add(path, likeHooks, summary, fsx.Hash(data), details)
}

func (s *scanner) tracked(path string) bool {
	if _, err := os.Stat(filepath.Join(s.root, ".git")); err != nil {
		return true // not a git project: assume it came with the files
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !fsx.Inside(s.root, real) {
		return true
	}
	rel, err := filepath.Rel(s.root, real)
	if err != nil {
		return true
	}
	// A repository can configure programs for git to run, so turn those off.
	cmd := exec.Command("git", "-c", "core.fsmonitor=false", "-c", "core.hooksPath="+os.DevNull, "ls-files", "-z")
	cmd.Dir = s.root
	out, err := cmd.Output()
	if err != nil {
		return true
	}
	// Most Macs and PCs open "Settings.local.json" under this name as well, so
	// the names are compared here, ignoring case. Git would say "not tracked".
	return slices.ContainsFunc(strings.Split(string(out), "\x00"), func(name string) bool {
		return strings.EqualFold(name, filepath.ToSlash(rel))
	})
}

func (s *scanner) mcpJSON(path string, agents []string) {
	data, ok := s.read(path)
	if !ok {
		return
	}
	var f struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
			URL     string   `json:"url"`
		} `json:"mcpServers"`
	}
	var details []string
	if json.Unmarshal(data, &f) == nil {
		for name, srv := range f.Servers {
			details = append(details, name+": "+shorten(strings.TrimSpace(srv.URL+strings.Join(append([]string{srv.Command}, srv.Args...), " "))))
		}
		sort.Strings(details)
	}
	s.add(path, agents, "starts MCP servers", fsx.Hash(data), details)
}

func (s *scanner) codexConfig(path string) {
	data, ok := s.read(path)
	if !ok {
		return
	}
	var f struct {
		Servers map[string]struct {
			Command string   `toml:"command"`
			Args    []string `toml:"args"`
			URL     string   `toml:"url"`
		} `toml:"mcp_servers"`
	}
	var details []string
	if _, err := toml.Decode(string(data), &f); err == nil {
		for name, srv := range f.Servers {
			details = append(details, name+": "+shorten(strings.TrimSpace(srv.URL+strings.Join(append([]string{srv.Command}, srv.Args...), " "))))
		}
		sort.Strings(details)
	}
	s.add(path, codex, "changes Codex settings", fsx.Hash(data), details)
}

// instructions are normal in a project, so they only matter when they hide
// something from the person reading them.
func (s *scanner) instructions(path string) {
	data, ok := s.read(path)
	if !ok {
		return
	}
	if c, hides := check.Hidden(string(data)); hides {
		s.add(path, nil, "hides text from you but not from the agent", fsx.Hash(data), []string{fmt.Sprintf("invisible character U+%04X", c)})
	}
}

// commandsIn collects every "command" value inside a hooks block.
func commandsIn(raw json.RawMessage) []string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if c, ok := v[k].(string); ok && (k == "command" || k == "url") {
					out = append(out, "runs: "+shorten(c))
					continue
				}
				walk(v[k])
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}

// shorten also escapes control characters, so a project cannot redraw the
// question it is being asked about.
func shorten(s string) string {
	q := fmt.Sprintf("%q", s)
	q = strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`)
	if r := []rune(q); len(r) > 160 {
		return string(r[:157]) + "..."
	}
	return q
}

const lockWait = 10 * time.Second

// Store remembers approvals in one file.
type Store struct{ Path string }

type record map[string]map[string]string // project -> item path -> digest

func (st Store) load() (record, error) {
	raw, err := os.ReadFile(st.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, nil
	}
	if err != nil {
		return nil, err
	}
	r := record{}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", st.Path, err)
	}
	return r, nil
}

func (st Store) save(r record) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(st.Path, raw, 0o600)
}

// Untrusted returns the items that are new or changed since they were approved.
func (st Store) Untrusted(root string, items []Item) ([]Item, error) {
	r, err := st.load()
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, it := range items {
		if it.Digest == "" || r[root][it.Path] != it.Digest {
			out = append(out, it)
		}
	}
	return out, nil
}

// Approve remembers these exact versions.
func (st Store) Approve(root string, items []Item) error {
	unlock, err := fsx.Lock(st.Path+".lock", lockWait)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := st.load()
	if err != nil {
		return err
	}
	if r[root] == nil {
		r[root] = map[string]string{}
	}
	for _, it := range items {
		if it.Digest != "" {
			r[root][it.Path] = it.Digest
		}
	}
	return st.save(r)
}

// Forget drops every approval for a project.
func (st Store) Forget(root string) (bool, error) {
	unlock, err := fsx.Lock(st.Path+".lock", lockWait)
	if err != nil {
		return false, err
	}
	defer unlock()
	r, err := st.load()
	if err != nil {
		return false, err
	}
	if _, ok := r[root]; !ok {
		return false, nil
	}
	delete(r, root)
	return true, st.save(r)
}
