package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

func session(t *testing.T, args ...string) (Session, string) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("CODEX_HOME", home)
	return Session{Dir: t.TempDir(), Safety: "standard", UserArgs: args, SessionDir: "/s", Self: "/opt/my tools/dxai",
		Skills:  []Skill{{"demo", "Does \"things\"", "/store/demo"}},
		Servers: []Server{{Name: "web", URL: "https://x.test/mcp"}, {Name: "loc", Command: "/dxai", Args: []string{"mcp", "run", "loc"}}}}, home
}

func settings(t *testing.T, p Plan) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(p.Files["settings.json"], &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestClaudeKeepsTheUsersOwnChoices(t *testing.T) {
	s, home := session(t, "--settings", `{"model":"x","permissions":{"deny":["Bash(rm)"]}}`, "--model=mine", "hi there")
	s.Options.Model = "ours"
	os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{"statusLine":{"type":"command","command":"mine"}}`), 0o600)
	os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"web":{"url":"https://mine"}}}`), 0o600)
	p, err := Claude{}.Plan("claude", s)
	if err != nil {
		t.Fatal(err)
	}
	m := settings(t, p)
	if m["statusLine"] != nil || m["model"] != "x" {
		t.Errorf("settings: %v", m)
	}
	deny := m["permissions"].(map[string]any)["deny"].([]any)
	if !slices.Contains(deny, any("Bash(rm)")) || !slices.Contains(deny, any("Read(~/.ssh/**)")) {
		t.Errorf("deny: %v", deny)
	}
	if strings.Contains(string(p.Files["mcp.json"]), "web") || len(p.Notes) != 1 {
		t.Errorf("the user's own server was replaced: %s %v", p.Files["mcp.json"], p.Notes)
	}
	if slices.Contains(p.Args, "--model=ours") || p.Args[len(p.Args)-1] != "hi there" {
		t.Errorf("args: %v", p.Args)
	}
	for _, a := range p.Args[:len(p.Args)-2] {
		if !strings.Contains(a, "=") {
			t.Errorf("%q could swallow the next argument", a)
		}
	}
}

func TestClaudeLeavesOutAnUntrustedProject(t *testing.T) {
	s, _ := session(t)
	s.Untrusted = []trust.Item{{Path: ".mcp.json"}}
	p, err := Claude{}.Plan("claude", s)
	if err != nil || !slices.Contains(p.Args, "--setting-sources=user") {
		t.Errorf("%v %v", p.Args, err)
	}
	s.UserArgs = []string{"--setting-sources", "project"}
	if _, err := (Claude{}).Plan("claude", s); err == nil {
		t.Error("the user's flag would have loaded the project")
	}
}

func TestStatusLineSurvivesSpacesInThePath(t *testing.T) {
	s, _ := session(t)
	p, _ := Claude{}.Plan("claude", s)
	want := `'/opt/my tools/dxai' statusline`
	if runtime.GOOS == "windows" {
		want = `"/opt/my tools/dxai" statusline`
	}
	if got := settings(t, p)["statusLine"].(map[string]any)["command"]; got != want {
		t.Errorf("got %v", got)
	}
}

func TestCodexValuesAreValidTOML(t *testing.T) {
	s, home := session(t, "exec", "hi")
	s.Safety = "strict"
	s.Options.Effort = "high"
	os.WriteFile(filepath.Join(home, "config.toml"), []byte("developer_instructions = \"\"\"line1\n\"q\" line2\"\"\"\n"), 0o600)
	p, err := Codex{}.Plan("codex", s)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]any{}
	for i := 0; i+1 < len(p.Args) && p.Args[i] == "-c"; i += 2 {
		key, value, _ := strings.Cut(p.Args[i+1], "=")
		var m map[string]any
		if _, err := toml.Decode("v = "+value, &m); err != nil || strings.Contains(value, "\n") {
			t.Errorf("%s: %v in %q", key, err, value)
		}
		keys[key] = m["v"]
	}
	text, _ := keys["developer_instructions"].(string)
	if !strings.HasPrefix(text, "line1\n\"q\" line2\n") || !strings.Contains(text, filepath.Join("/store/demo", "SKILL.md")) {
		t.Errorf("instructions: %q", text)
	}
	rules := keys["permissions.dxai"].(map[string]any)
	if rules["extends"] != ":read-only" {
		t.Errorf("a project Codex was not told to trust became writable: %v", rules)
	}
	if !slices.Equal(p.Args[len(p.Args)-2:], []string{"exec", "hi"}) {
		t.Errorf("args: %v", p.Args)
	}
}

func TestCodexStopsWhenAProjectCannotBeLeftOut(t *testing.T) {
	s, home := session(t)
	s.Untrusted = []trust.Item{{Path: ".codex/config.toml", Agents: []string{"codex"}}}
	if _, err := (Codex{}).Plan("codex", s); err != nil {
		t.Fatal(err)
	}
	path, _ := tomlValue(s.Dir)
	os.WriteFile(filepath.Join(home, "config.toml"), []byte("[projects."+path+"]\ntrust_level = \"trusted\"\n"), 0o600)
	if _, err := (Codex{}).Plan("codex", s); err == nil {
		t.Error("started with settings nobody reviewed")
	}
}

func TestManagementCommandsGetNoSetup(t *testing.T) {
	for _, c := range []struct {
		a    Agent
		args string
		want bool
	}{{Claude{}, "mcp list", true}, {Claude{}, "--version", true}, {Claude{}, "fix the update command", false}, {Claude{}, "-p update", false},
		{Codex{}, "login", true}, {Codex{}, "exec hi", false}, {Codex{}, "resume", false}} {
		if got := c.a.Direct(strings.Fields(c.args)); got != c.want {
			t.Errorf("%s %q: got %v", c.a.ID(), c.args, got)
		}
	}
}
