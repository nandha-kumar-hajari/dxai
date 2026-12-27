package apply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
)

type world struct {
	t     *testing.T
	home  string
	store Store
}

func newWorld(t *testing.T) world {
	home := t.TempDir()
	t.Setenv("COPILOT_HOME", "")
	return world{t, home, Store{Path: filepath.Join(home, "state", "applied.json"), Backups: filepath.Join(home, "state", "backups")}}
}

func (w world) app(id string) App {
	for _, a := range Apps(w.home) {
		if a.ID == id {
			return a
		}
	}
	w.t.Fatal(id)
	return App{}
}

func (w world) write(path, text string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		w.t.Fatal(err)
	}
}

func (w world) read(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "(" + err.Error() + ")"
	}
	return string(raw)
}

func (w world) apply(app App, skills []agent.Skill, servers []agent.Server) Result {
	w.t.Helper()
	res, err := w.store.Apply(app, skills, servers, map[string]string{"DXAI_NODE": "/n/node"}, false)
	if err != nil {
		w.t.Fatal(err)
	}
	return res
}

func (w world) skill(name, text string) agent.Skill {
	dir := filepath.Join(w.home, "store", name)
	w.write(filepath.Join(dir, "SKILL.md"), text)
	return agent.Skill{Name: name, Dir: dir}
}

var (
	hosted = agent.Server{Name: "context7", URL: "https://mcp.context7.com/mcp"}
	local  = agent.Server{Name: "playwright", Command: "/bin/dxai", Args: []string{"mcp", "run", "playwright"}}
)

func TestEachAppGetsItsOwnSpelling(t *testing.T) {
	for id, want := range map[string]string{
		"cursor":      `{"context7":{"type":"http","url":"https://mcp.context7.com/mcp"},"playwright":{"args":["mcp","run","playwright"],"command":"/bin/dxai","env":{"DXAI_NODE":"/n/node"},"type":"stdio"}}`,
		"vscode":      `{"context7":{"tools":["*"],"type":"http","url":"https://mcp.context7.com/mcp"},"playwright":{"args":["mcp","run","playwright"],"command":"/bin/dxai","env":{"DXAI_NODE":"/n/node"},"tools":["*"],"type":"stdio"}}`,
		"antigravity": `{"context7":{"serverUrl":"https://mcp.context7.com/mcp"},"playwright":{"args":["mcp","run","playwright"],"command":"/bin/dxai","env":{"DXAI_NODE":"/n/node"}}}`,
		"devin":       `{"context7":{"url":"https://mcp.context7.com/mcp"},"playwright":{"args":["mcp","run","playwright"],"command":"/bin/dxai","env":{"DXAI_NODE":"/n/node"}}}`,
	} {
		w := newWorld(t)
		app := w.app(id)
		w.apply(app, nil, []agent.Server{hosted, local})
		var got struct{ McpServers map[string]any }
		if err := json.Unmarshal([]byte(w.read(app.MCP)), &got); err != nil {
			t.Fatal(id, err)
		}
		if s := string(encode(got.McpServers)); s != want {
			t.Errorf("%s:\n got %s\nwant %s", id, s, want)
		}
	}
}

const mine = `{
    "zeta": 1.50,
    "mcpServers": {
        "my-tool": {
            "command": "a<b",
            "env": {
                "KEY": "secret"
            }
        }
    },
    "alpha": [
        1
    ]
}
`

func TestUndoPutsEverythingBack(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	w.write(app.MCP, mine)
	w.write(filepath.Join(app.Skills, "own", "SKILL.md"), "own")
	res := w.apply(app, []agent.Skill{w.skill("pdf", "v1")}, []agent.Server{hosted, local})
	if len(res.Added) != 3 || w.read(res.Backup) != mine {
		t.Errorf("%+v", res)
	}
	if !strings.Contains(w.read(app.MCP), `"a<b"`) || w.read(filepath.Join(app.Skills, "pdf", "SKILL.md")) != "v1" {
		t.Error(w.read(app.MCP))
	}
	before := w.read(app.MCP)
	if res := w.apply(app, []agent.Skill{w.skill("pdf", "v1")}, []agent.Server{hosted, local}); len(res.Added)+len(res.Updated)+len(res.Removed)+len(res.Kept) > 0 || w.read(app.MCP) != before {
		t.Errorf("a second time changed something: %+v", res)
	}
	w.apply(app, nil, nil)
	if got := w.read(app.MCP); got != mine {
		t.Errorf("got %s", got)
	}
	if _, err := os.Stat(filepath.Join(app.Skills, "pdf")); err == nil {
		t.Error("the skill is still there")
	}
	if w.read(filepath.Join(app.Skills, "own", "SKILL.md")) != "own" {
		t.Error("the user's skill is gone")
	}
	if r, _ := w.store.Load(); len(r) != 0 {
		t.Errorf("%+v", r)
	}
	if info, _ := os.Stat(app.MCP); os.PathSeparator == '/' && info.Mode().Perm() != 0o640 {
		t.Errorf("mode is now %v", info.Mode())
	}
}

func TestUndoLeavesNoFilesBehind(t *testing.T) {
	w := newWorld(t)
	app := w.app("devin")
	w.apply(app, []agent.Skill{w.skill("pdf", "v1")}, []agent.Server{hosted})
	w.apply(app, nil, nil)
	for _, p := range []string{app.MCP, app.Skills} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
}

func TestTheUsersOwnThingsAreNeverTouched(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	w.write(app.MCP, `{"mcpServers":{"playwright":{"command":"mine"},"docs":{"url":"https://mcp.context7.com/mcp"}}}`)
	w.write(filepath.Join(app.Skills, "pdf", "SKILL.md"), "mine")
	before := w.read(app.MCP)
	skills := []agent.Skill{w.skill("pdf", "v1")}
	if res := w.apply(app, skills, []agent.Server{hosted, local}); len(res.Kept) != 3 || len(res.Added) != 0 {
		t.Errorf("%+v", res)
	}
	w.apply(app, nil, nil)
	if w.read(app.MCP) != before || w.read(filepath.Join(app.Skills, "pdf", "SKILL.md")) != "mine" {
		t.Error("changed")
	}
}

func TestEditedItemsStay(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	w.apply(app, []agent.Skill{w.skill("pdf", "v1"), w.skill("docx", "v1")}, []agent.Server{hosted, local})
	w.write(app.MCP, strings.Replace(w.read(app.MCP), "/bin/dxai", "/my/dxai", 1))
	w.write(filepath.Join(app.Skills, "pdf", "notes.md"), "my notes")
	// A new version replaces only the untouched one.
	res := w.apply(app, []agent.Skill{w.skill("pdf", "v2"), w.skill("docx", "v2")}, []agent.Server{hosted, local})
	if len(res.Kept) != 2 || len(res.Updated) != 1 || w.read(filepath.Join(app.Skills, "docx", "SKILL.md")) != "v2" {
		t.Errorf("%+v", res)
	}
	w.apply(app, nil, nil)
	if got := w.read(app.MCP); !strings.Contains(got, "/my/dxai") || strings.Contains(got, "context7") {
		t.Error(got)
	}
	if w.read(filepath.Join(app.Skills, "pdf", "notes.md")) != "my notes" {
		t.Error("the user's notes are gone")
	}
}

func TestFilesThatCannotBeKeptIntactAreRefused(t *testing.T) {
	for _, text := range []string{"{\n// mine\n\"mcpServers\":{}}", `{"mcpServers":`, `[]`, `{"mcpServers":[]}`, `{"mcpServers":{"a":{},"a":{}}}`} {
		w := newWorld(t)
		app := w.app("cursor")
		w.write(app.MCP, text)
		if _, err := w.store.Apply(app, []agent.Skill{w.skill("pdf", "v1")}, []agent.Server{hosted}, nil, false); err == nil {
			t.Errorf("accepted %s", text)
		}
		if _, err := os.Stat(app.Skills); err == nil || w.read(app.MCP) != text {
			t.Errorf("changed something for %s", text)
		}
	}
}

func TestLinkedSettingsFileStaysLinked(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	real := filepath.Join(w.home, "dotfiles", "mcp.json")
	w.write(real, "{}")
	os.MkdirAll(filepath.Dir(app.MCP), 0o755)
	if err := os.Symlink(real, app.MCP); err != nil {
		t.Skip(err)
	}
	w.apply(app, nil, []agent.Server{hosted})
	if info, _ := os.Lstat(app.MCP); info.Mode()&os.ModeSymlink == 0 || !strings.Contains(w.read(real), "context7") {
		t.Error("the link was replaced")
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	res, err := w.store.Apply(app, []agent.Skill{{Name: "pdf", Dir: filepath.Join(w.home, "not-downloaded")}}, []agent.Server{hosted}, nil, true)
	if err != nil || len(res.Added) != 2 {
		t.Errorf("%+v %v", res, err)
	}
	if entries, _ := os.ReadDir(w.home); len(entries) != 0 {
		t.Errorf("%v", entries)
	}
}

func TestLinkedSkillsFolderSurvivesUndo(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	real := filepath.Join(w.home, "dotfiles", "skills")
	os.MkdirAll(real, 0o755)
	os.MkdirAll(filepath.Dir(app.Skills), 0o755)
	if err := os.Symlink(real, app.Skills); err != nil {
		t.Skip(err)
	}
	w.apply(app, []agent.Skill{w.skill("pdf", "v1")}, nil)
	w.apply(app, nil, nil)
	if _, err := os.Lstat(app.Skills); err != nil {
		t.Error("the link is gone")
	}
}

func TestInterruptedUpdateIsStillDxais(t *testing.T) {
	w := newWorld(t)
	app := w.app("cursor")
	w.apply(app, []agent.Skill{w.skill("pdf", "v1")}, []agent.Server{local})
	newer := local
	newer.Command = "/new/dxai"
	// Something in the way of the backup folder makes the update fail halfway.
	w.write(w.store.Backups, "")
	if _, err := w.store.Apply(app, []agent.Skill{w.skill("pdf", "v2")}, []agent.Server{newer}, nil, false); err == nil {
		t.Fatal("should have failed")
	}
	os.Remove(w.store.Backups)
	if res := w.apply(app, []agent.Skill{w.skill("pdf", "v2")}, []agent.Server{newer}); len(res.Updated) != 2 || len(res.Kept) != 0 {
		t.Errorf("%+v", res)
	}
	w.apply(app, nil, nil)
	if _, err := os.Stat(app.MCP); err == nil {
		t.Error("left behind")
	}
}

func TestTwoAtOnceKeepBothRecords(t *testing.T) {
	for range 10 {
		w := newWorld(t)
		done := make(chan error)
		ids := []string{"cursor", "vscode", "antigravity", "devin"}
		for _, id := range ids {
			app := w.app(id)
			go func() {
				_, err := w.store.Apply(app, nil, []agent.Server{hosted}, nil, false)
				done <- err
			}()
		}
		for range ids {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		if r, _ := w.store.Load(); len(r) != len(ids) {
			t.Fatalf("%d records", len(r))
		}
	}
}
