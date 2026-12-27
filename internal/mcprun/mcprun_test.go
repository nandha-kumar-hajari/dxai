package mcprun

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestKeysNeverReachAServer(t *testing.T) {
	got := CleanEnv([]string{"PATH=/bin", "Path=C:\\x", "HOME=/h", "ANTHROPIC_API_KEY=k", "AWS_SECRET_ACCESS_KEY=k", "GITHUB_TOKEN=k", "NODE_OPTIONS=--require x", "npm_config_registry=x"})
	if !slices.Equal(got, []string{"PATH=/bin", "Path=C:\\x", "HOME=/h"}) {
		t.Errorf("got %v", got)
	}
}

func TestServerCannotReadCredentialFiles(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS blocks files")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)
	os.WriteFile(filepath.Join(home, ".ssh", "id"), []byte("SECRET"), 0o600)
	os.WriteFile(filepath.Join(home, "notes"), []byte("fine"), 0o600)
	path, args, err := block("/bin/cat", []string{filepath.Join(home, ".ssh", "id"), filepath.Join(home, "notes")})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(path, args...).CombinedOutput()
	if strings.Contains(string(out), "SECRET") || !strings.Contains(string(out), "fine") {
		t.Errorf("got %s", out)
	}
}
