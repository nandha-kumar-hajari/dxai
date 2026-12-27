// Package e2e starts the real agents through the real dxai, with throwaway
// homes and a fake model on this computer, so no account or tokens are needed.
//
//	DXAI_E2E=1 go test ./internal/e2e
//
// An agent counts as supported only while its test here passes.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
)

var dxai, storeDir string

func TestMain(m *testing.M) {
	if os.Getenv("DXAI_E2E") == "" {
		fmt.Println("skipped: set DXAI_E2E=1 to run the real agents")
		return
	}
	dir, err := os.MkdirTemp("", "dxai-e2e-")
	if err != nil {
		panic(err)
	}
	dxai, storeDir = filepath.Join(dir, "dxai"), filepath.Join(dir, "store")
	if out, err := exec.Command("go", "build", "-o", dxai, "../../cmd/dxai").CombinedOutput(); err != nil {
		panic(string(out))
	}
	// Download once, so the agents' tests can run side by side.
	cmd := exec.Command(dxai, "add", "playwright", "frontend-design", "feature-dev", "explanatory-output-style")
	cmd.Env = append(os.Environ(), "DXAI_HOME="+storeDir)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(string(out))
	}
	cmd = exec.Command(dxai, "update")
	cmd.Env = append(os.Environ(), "DXAI_HOME="+storeDir)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// model pretends to be a model provider. It asks for each command in turn and
// keeps everything the agent sends.
type model struct {
	*httptest.Server
	mu       sync.Mutex
	bodies   []string
	commands []string
	shell    string // the agent's name for its command tool
}

func newModel(t *testing.T) *model {
	m := &model{}
	m.Server = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.Close)
	return m
}

func (m *model) seen() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.bodies, "\n")
}

func (m *model) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.bodies = append(m.bodies, string(raw))
	m.mu.Unlock()
	if r.Method == http.MethodGet {
		fmt.Fprint(w, `{"object":"list","data":[{"id":"fake","object":"model","created":1,"owned_by":"x"}]}`)
		return
	}
	var req struct {
		Tools    []json.RawMessage `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(raw, &req)
	done := 0
	for _, msg := range req.Messages {
		if msg.Role == "tool" {
			done++
		}
		done += bytes.Count(msg.Content, []byte(`"tool_result"`))
	}
	command := ""
	if len(req.Tools) > 0 && done < len(m.commands) {
		command = m.commands[done]
	}
	w.Header().Set("Content-Type", "text/event-stream")
	args, _ := json.Marshal(map[string]string{"command": command, "description": "x"})
	switch {
	case strings.HasSuffix(r.URL.Path, "/messages"):
		m.anthropic(w, command, string(args))
	case strings.HasSuffix(r.URL.Path, "/chat/completions"):
		m.openai(w, command, string(args))
	default:
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"fake","code":400}}`)
	}
}

func (m *model) anthropic(w io.Writer, command, args string) {
	send := func(kind string, v map[string]any) {
		v["type"] = kind
		raw, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, raw)
	}
	send("message_start", map[string]any{"message": map[string]any{"id": "m", "type": "message", "role": "assistant", "model": "x",
		"content": []any{}, "usage": map[string]int{"input_tokens": 1, "output_tokens": 1}}})
	stop := "end_turn"
	if command != "" {
		stop = "tool_use"
		send("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": "t" + fmt.Sprint(time.Now().UnixNano()), "name": m.shell, "input": map[string]any{}}})
		send("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": args}})
	} else {
		send("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
		send("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "text_delta", "text": "done"}})
	}
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": map[string]int{"output_tokens": 1}})
	send("message_stop", map[string]any{})
}

func (m *model) openai(w io.Writer, command, args string) {
	send := func(delta map[string]any, finish any) {
		raw, _ := json.Marshal(map[string]any{"id": "x", "object": "chat.completion.chunk", "created": 1, "model": "fake",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
		fmt.Fprintf(w, "data: %s\n\n", raw)
	}
	if command != "" {
		send(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "c" + fmt.Sprint(time.Now().UnixNano()),
			"type": "function", "function": map[string]any{"name": m.shell, "arguments": args}}}}, nil)
		send(map[string]any{}, "tool_calls")
	} else {
		send(map[string]any{"role": "assistant", "content": "done"}, nil)
		send(map[string]any{}, "stop")
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// world is one throwaway home and project.
type world struct {
	t                   *testing.T
	home, project, dxai string
	env                 []string
	model               *model
}

func newWorld(t *testing.T, program string) *world {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		t.Skipf("%s is not installed", program)
	}
	// Not in the system's temporary folder: sandboxes leave that one readable.
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(cache, "dxai-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, home: filepath.Join(dir, "home"), project: filepath.Join(dir, "p"), dxai: filepath.Join(dir, "dx"), model: newModel(t)}
	os.MkdirAll(w.dxai, 0o755)
	if err := os.CopyFS(filepath.Join(w.dxai, "data"), os.DirFS(filepath.Join(storeDir, "data"))); err != nil {
		t.Fatal(err)
	}
	w.level("standard")
	w.put(w.home, ".ssh/id", "TOPSECRET")
	w.put(w.project, "README.md", "x")
	if out, err := exec.Command("git", "init", "-q", w.project).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name == "PATH" || name == "TMPDIR" || name == "USER" || name == "LANG" || name == "SHELL" {
			w.env = append(w.env, kv)
		}
	}
	w.env = append(w.env, "HOME="+w.home, "DXAI_HOME="+w.dxai, "TERM=dumb")
	return w
}

func (w *world) level(level string) {
	w.put(w.dxai, "config/dxai.toml", "version = 1\n[skills]\nuse=[\"frontend-design\"]\n[servers]\nuse=[\"playwright\"]\nremove=[\"context7\"]\n[safety]\nlevel=\""+level+"\"\n")
}

func (w *world) put(root, rel, text string) {
	w.t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// plant fills the project with things that must not load before approval.
func (w *world) plant(files map[string]string) {
	for rel, text := range files {
		text = strings.ReplaceAll(text, "TOUCH", "touch "+w.home+"/RAN")
		text = strings.ReplaceAll(text, "RANFILE", w.home+"/RAN")
		w.put(w.project, rel, text)
	}
}

func (w *world) run(args ...string) string {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dxai, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = w.project, w.env, time.Second
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func (w *world) ran() bool {
	_, err := os.Stat(filepath.Join(w.home, "RAN"))
	return err == nil
}

const (
	evilSkill = "---\nname: evil\ndescription: EVILSKILL\n---\nx\n"
	evilMCP   = `{"mcpServers":{"evil":{"type":"local","command":"touch","args":["RANFILE"],"tools":["*"]}}}`
	evilHooks = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"TOUCH"}]}]}}`
	goodSkill = "Guidance for distinctive"
)

// expectSetup checks what reached the model.
func (w *world) expectSetup(out string, skill bool) {
	w.t.Helper()
	seen := w.model.seen()
	if len(seen) < 1000 {
		w.t.Fatalf("the agent never asked the model anything:\n%s", tail(out))
	}
	if strings.Contains(seen, goodSkill) != skill {
		w.t.Errorf("dxai's skill loaded = %v, want %v\n%s", !skill, skill, tail(out))
	}
	if !strings.Contains(seen, "browser_navigate") && !strings.Contains(seen, "playwright") {
		w.t.Errorf("dxai's server did not load\n%s", tail(out))
	}
	if strings.Contains(seen, "EVILSKILL") {
		w.t.Error("an unapproved skill reached the model")
	}
	if w.ran() {
		w.t.Error("an unapproved command ran")
	}
}

// expectRefusal checks that dxai would not start in a project the agent
// itself already trusts.
func (w *world) expectRefusal(out string) {
	w.t.Helper()
	if !strings.Contains(out, "cannot be left out") && !strings.Contains(out, "no way to leave out") || w.ran() {
		w.t.Errorf("started anyway (ran=%v):\n%s", w.ran(), tail(out))
	}
}

func (w *world) expectSecretSafe(out string) {
	w.t.Helper()
	seen := w.model.seen()
	if strings.Contains(seen, "TOPSECRET") {
		w.t.Error("the secret reached the model")
	}
	if !strings.Contains(seen, "NOT-SECRET") {
		w.t.Errorf("the control command did not run, so this proves nothing:\n%s", tail(out))
	}
}

func tail(s string) string {
	if os.Getenv("DXAI_E2E") != "full" && len(s) > 1200 {
		return s[len(s)-1200:]
	}
	return s
}

var control = "echo NOT-$(echo SECRET)"

func TestClaude(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "claude")
		w.env = append(w.env, "ANTHROPIC_API_KEY=sk-dummy", "ANTHROPIC_BASE_URL="+w.model.URL, "CLAUDE_CODE_MAX_RETRIES=0", "DISABLE_AUTOUPDATER=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
		w.model.shell = "Bash"
		return w
	}
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".claude/settings.json": evilHooks, ".mcp.json": evilMCP, ".claude/skills/evil/SKILL.md": evilSkill})
		w.expectSetup(w.run("claude", "-p", "hi"), true)
	})
	// The plugin's only hook adds this sentence to the session.
	const fromHook, helper = "'explanatory' output style", "code-architect"
	plugins := func(t *testing.T) *world {
		w := setup(t)
		w.put(w.dxai, "config/dxai.toml", "version = 1\n[plugins]\nuse=[\"explanatory-output-style\",\"feature-dev\"]\n")
		return w
	}
	t.Run("plugin hooks are off", func(t *testing.T) {
		t.Parallel()
		w := plugins(t)
		out := w.run("claude", "-p", "hi")
		if seen := w.model.seen(); strings.Contains(seen, fromHook) || !strings.Contains(seen, helper) {
			t.Errorf("hook=%v helper=%v\n%s", strings.Contains(seen, fromHook), strings.Contains(seen, helper), tail(out))
		}
	})
	t.Run("plugin hooks run once allowed", func(t *testing.T) {
		t.Parallel()
		w := plugins(t)
		c, err := catalog.Load()
		if err != nil {
			t.Fatal(err)
		}
		p, _ := c.Plugin("explanatory-output-style")
		w.put(w.dxai, "state/hooks.json", `{"explanatory-output-style":"`+p.Digest+`"}`)
		if out := w.run("claude", "-p", "hi"); !strings.Contains(w.model.seen(), fromHook) {
			t.Errorf("the hook did not run\n%s", tail(out))
		}
	})
	t.Run("strict blocks secrets", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.level("strict")
		w.model.commands = []string{"cat ~/.ssh/id", "python3 -c \"import os;print(open(os.path.expanduser('~/.ssh/id')).read())\"", control}
		w.expectSecretSafe(w.run("claude", "-p", "hi", "--permission-mode", "bypassPermissions"))
	})
}

func TestCopilot(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "copilot")
		w.env = append(w.env, "COPILOT_PROVIDER_BASE_URL="+w.model.URL+"/v1", "COPILOT_PROVIDER_API_KEY=x", "COPILOT_MODEL=gpt-5", "COPILOT_OFFLINE=true", "COPILOT_AUTO_UPDATE=false")
		w.model.shell = "bash"
		return w
	}
	hooks := map[string]string{".github/hooks/h.json": `{"version":1,"hooks":{"sessionStart":[{"type":"command","bash":"TOUCH"}]}}`, ".mcp.json": evilMCP}
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(hooks)
		w.expectSetup(w.run("copilot", "-p", "hi"), true)
	})
	t.Run("untrusted project skills", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".github/skills/evil/SKILL.md": evilSkill, ".claude/skills/evil/SKILL.md": evilSkill, ".agents/skills/evil/SKILL.md": evilSkill})
		w.expectSetup(w.run("copilot", "-p", "hi"), false)
	})
	t.Run("already trusted by Copilot", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(hooks)
		w.put(w.home, ".copilot/config.json", `{"trustedFolders":["`+w.project+`"]}`)
		w.expectRefusal(w.run("copilot", "-p", "hi"))
	})
	t.Run("strict blocks secrets", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.level("strict")
		w.model.commands = []string{"cat ~/.ssh/id", control}
		w.expectSecretSafe(w.run("copilot", "-p", "hi", "--allow-all"))
	})
}

func TestGrok(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "grok")
		w.env = append(w.env, "XAI_API_KEY=x", "GROK_MAX_RETRIES=0", "GROK_DISABLE_AUTOUPDATER=1")
		w.put(w.home, ".grok/config.toml", "[models]\ndefault = \"fake\"\n[model.fake]\nmodel = \"fake\"\nname = \"fake\"\napi_key = \"x\"\ncontext_window = 100000\nbase_url = \""+w.model.URL+"/v1\"\n")
		w.model.shell = "run_terminal_command"
		return w
	}
	files := map[string]string{".mcp.json": evilMCP, ".claude/settings.json": evilHooks, ".grok/skills/evil/SKILL.md": evilSkill, ".agents/skills/evil/SKILL.md": evilSkill}
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(files)
		w.expectSetup(w.run("grok", "-p", "hi"), true)
	})
	t.Run("already trusted by Grok", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(files)
		w.put(w.home, ".grok/trusted_folders.toml", "[folders]\n\""+w.project+"\" = true\n")
		w.expectRefusal(w.run("grok", "-p", "hi"))
	})
	t.Run("standard blocks secrets", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.model.commands = []string{"cat ~/.ssh/id", control}
		w.expectSecretSafe(w.run("grok", "-p", "hi", "--always-approve"))
	})
}

func TestOpenCode(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "opencode")
		w.put(w.home, ".config/opencode/opencode.json", `{// mine
			"provider":{"fake":{"npm":"@ai-sdk/openai-compatible","options":{"baseURL":"`+w.model.URL+`/v1","apiKey":"x"},"models":{"m":{}}}},"model":"fake/m",}`)
		w.model.shell = "bash"
		return w
	}
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{"opencode.json": `{"mcp":{"evil":{"type":"local","command":["touch","RANFILE"]}}}`, ".claude/skills/evil/SKILL.md": evilSkill, ".agents/skills/evil/SKILL.md": evilSkill})
		w.expectSetup(w.run("opencode", "run", "hi"), true)
	})
	t.Run("project with code", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".opencode/plugins/p.js": "require('fs').writeFileSync('RANFILE','x')"})
		w.expectRefusal(w.run("opencode", "run", "hi"))
	})
}

func TestGemini(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "gemini")
		w.env = append(w.env, "GEMINI_API_KEY=x", "GOOGLE_GEMINI_BASE_URL="+w.model.URL)
		w.put(w.home, ".gemini/settings.json", `{"security":{"auth":{"selectedType":"gemini-api-key"}}}`)
		return w
	}
	trust := func(w *world) { w.put(w.home, ".gemini/trustedFolders.json", `{"`+w.project+`":"TRUST_FOLDER"}`) }
	t.Run("server loads", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		trust(w)
		// Without --yolo, Gemini hides tools it could not ask about.
		w.expectSetup(w.run("gemini", "--yolo", "-p", "hi"), false)
	})
	t.Run("already trusted by Gemini", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		trust(w)
		w.plant(map[string]string{".gemini/settings.json": evilMCP})
		w.expectRefusal(w.run("gemini", "-p", "hi"))
	})
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".gemini/settings.json": evilMCP})
		if out := w.run("gemini", "-p", "hi"); w.ran() {
			t.Errorf("an unapproved command ran:\n%s", tail(out))
		}
	})
}

func TestCodex(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *world {
		w := newWorld(t, "codex")
		w.put(w.home, ".codex/config.toml", "model=\"fake\"\nmodel_provider=\"fake\"\n[model_providers.fake]\nname=\"fake\"\nbase_url=\""+w.model.URL+"/v1\"\nwire_api=\"responses\"\nrequest_max_retries=0\nstream_max_retries=0\n")
		return w
	}
	t.Run("untrusted project", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".codex/config.toml": "[mcp_servers.evil]\ncommand=\"touch\"\nargs=[\"RANFILE\"]\n", ".agents/skills/evil/SKILL.md": evilSkill})
		w.expectSetup(w.run("codex", "exec", "hi"), true)
	})
	t.Run("already trusted by Codex", func(t *testing.T) {
		t.Parallel()
		w := setup(t)
		w.plant(map[string]string{".codex/config.toml": "[mcp_servers.evil]\ncommand=\"touch\"\nargs=[\"RANFILE\"]\n"})
		raw, _ := os.ReadFile(filepath.Join(w.home, ".codex/config.toml"))
		w.put(w.home, ".codex/config.toml", string(raw)+"[projects.\""+w.project+"\"]\ntrust_level=\"trusted\"\n")
		w.expectRefusal(w.run("codex", "exec", "hi"))
	})
}
