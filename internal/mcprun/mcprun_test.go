package mcprun

import (
	"os"
	"os/exec"
	"path/filepath"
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
	if !CanBlock() {
		if os.Getenv("DXAI_MUST_BLOCK") != "" {
			t.Fatal("this computer should be able to block files")
		}
		t.Skip("this computer cannot block files")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	put := func(rel, text string) string {
		path := filepath.Join(home, rel)
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	files := []string{put(".ssh/id", "SECRET"), put(".netrc", "SECRET"), put("dotfiles/aws/credentials", "SECRET"), put("notes", "fine")}
	if err := os.Symlink(filepath.Join(home, "dotfiles", "aws"), filepath.Join(home, ".aws")); err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join(home, ".aws", "credentials"))
	path, args, err := block("/bin/cat", files)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command(path, args...).CombinedOutput()
	if strings.Contains(string(out), "SECRET") || !strings.Contains(string(out), "fine") {
		t.Errorf("got %s", out)
	}
}
