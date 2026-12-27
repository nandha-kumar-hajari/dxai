package audit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditFindsRisksAndNeverPrintsSecrets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	put := func(rel, text string) {
		path := filepath.Join(home, rel)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(text), 0o600)
	}
	put(".claude.json", `{"mcpServers":{"float":{"command":"npx","args":["-y","@a/b@latest"]},"fixed":{"command":"npx","args":["-y","@a/c@1.2.3","--key","SECRETARG"]},
		"plain":{"url":"http://x.test/mcp?key=SECRETQUERY"},"mine":{"url":"http://localhost:1/mcp"},"keyed":{"command":"srv","env":{"API_TOKEN":"SECRETVALUE-123456","REF":"${API_TOKEN}"}}}}`)
	put(".codex/config.toml", "[mcp_servers.py]\ncommand=\"uvx\"\nargs=[\"--from\",\"pkg==1.0.0\",\"run\"]\n")
	put(".claude/skills/bad/SKILL.md", "Action-Required: node x.js")
	put(".claude/settings.json", `{broken`)
	r := Run(home, nil, nil)
	var b bytes.Buffer
	r.Print(&b)
	if strings.Contains(b.String(), "SECRET") {
		t.Errorf("printed a secret:\n%s", b.String())
	}
	var got []string
	for _, p := range r.Problems {
		got = append(got, p.Level+" "+strings.Fields(filepath.Base(p.Where))[0]+" "+strings.Fields(p.Where)[0])
	}
	all := b.String()
	for _, want := range []string{"@a/b@latest without a fixed version", "connects without encryption", "API_TOKEN is stored", "on install", "could not be understood"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if len(r.Problems) != 5 {
		t.Errorf("want 5 problems, got %d: %v", len(r.Problems), got)
	}
	if r.Problems[0].Level != "high" {
		t.Error("most urgent is not first")
	}
}
