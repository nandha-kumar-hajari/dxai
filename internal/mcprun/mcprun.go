// Package mcprun starts a local MCP server from its verified copy, without the
// user's keys, and without access to credential files where the system allows.
package mcprun

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
)

// NodeHint is a variable that says where Node.js is, for apps started from the
// desktop: those often do not get the user's PATH.
const NodeHint = "DXAI_NODE"

// kept are the only environment variables a server gets. Everything else,
// such as cloud keys and tokens, stays out.
var kept = map[string]bool{
	"PATH": true, "HOME": true, "USER": true, "LOGNAME": true, "SHELL": true, "TERM": true, "TMPDIR": true,
	"LANG": true, "LC_ALL": true, "LC_CTYPE": true, "TZ": true,
	"DISPLAY": true, "WAYLAND_DISPLAY": true, "XAUTHORITY": true, "XDG_RUNTIME_DIR": true,
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true, "NODE_EXTRA_CA_CERTS": true,
	"SYSTEMROOT": true, "SYSTEMDRIVE": true, "WINDIR": true, "COMSPEC": true, "PATHEXT": true, "TEMP": true, "TMP": true,
	"USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true, "APPDATA": true, "LOCALAPPDATA": true,
	"PROGRAMFILES": true, "PROGRAMFILES(X86)": true, "PROGRAMDATA": true,
}

// CleanEnv does not make the keys unreachable. A program can read the variables
// of other programs of the same user, and no sandbox rule on macOS stops that
// (tested 2026-12-27). On Linux, covers does. It keeps only the variables every program needs.
func CleanEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if kept[strings.ToUpper(name)] {
			out = append(out, kv)
		}
	}
	return out
}

// Command returns the exact program and arguments that start srv.
func Command(st *store.Store, srv catalog.Server) (path string, args []string, err error) {
	if srv.NPM == nil {
		return "", nil, fmt.Errorf("%s is a hosted server, so there is nothing to start", srv.ID)
	}
	entry, err := st.VerifyNPM(srv)
	if store.Missing(err) {
		return "", nil, fmt.Errorf("%s is not installed yet; run: dxai update", srv.ID)
	}
	if err != nil {
		return "", nil, fmt.Errorf("not starting it: %w; run: dxai update", err)
	}
	node, err := exec.LookPath("node")
	if hint := os.Getenv(NodeHint); err != nil && filepath.IsAbs(hint) {
		node, err = exec.LookPath(hint)
	}
	if err != nil {
		return "", nil, errors.New("needs Node.js, which is not installed: https://nodejs.org")
	}
	args = append([]string{entry}, srv.NPM.Args...)
	if srv.NPM.OwnSandbox {
		return node, args, nil
	}
	return block(node, args)
}

// secrets are the places in the home folder that no server needs to read.
func secrets() []string {
	list := []string{
		".ssh", ".aws", ".gnupg", ".kube", ".azure", ".config/gcloud", ".config/gh", ".docker",
		".claude/.credentials.json", ".codex/auth.json",
		".netrc", ".npmrc", ".pypirc", ".git-credentials",
	}
	if runtime.GOOS == "darwin" {
		return append(list,
			"Library/Keychains", "Library/Cookies", "Library/Application Support/Google/Chrome",
			"Library/Application Support/Firefox", "Library/Application Support/BraveSoftware")
	}
	return append(list,
		".local/share/keyrings", ".mozilla", ".config/google-chrome", ".config/chromium", ".config/BraveSoftware")
}

// CanBlock reports whether this computer can keep credential files out of a
// server's reach. macOS always can. Linux needs bubblewrap, and a system that
// lets it work. Windows has nothing for this.
func CanBlock() bool {
	switch runtime.GOOS {
	case "darwin":
		return true
	case "linux":
		bwrap, err := exec.LookPath("bwrap")
		return err == nil && exec.Command(bwrap, "--dev-bind", "/", "/", "--unshare-pid", "--proc", "/proc", "true").Run() == nil
	}
	return false
}

// block wraps a command so it cannot read credential files, where possible.
func block(path string, args []string) (string, []string, error) {
	if !CanBlock() {
		return path, args, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	if home, err = filepath.EvalSymlinks(home); err != nil {
		return "", nil, err
	}
	if runtime.GOOS == "darwin" {
		return "/usr/bin/sandbox-exec", append([]string{"-p", profile(home), path}, args...), nil
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return "", nil, err
	}
	return bwrap, append(append(covers(home), path), args...), nil
}

// covers hides each secret that exists behind an empty folder or file.
func covers(home string) []string {
	// Its own view of running programs keeps it from reading the agent's
	// variables, where the user's keys may be.
	out := []string{"--dev-bind", "/", "/", "--die-with-parent", "--unshare-pid", "--proc", "/proc"}
	for _, rel := range secrets() {
		// Follow links: people keep these in a dotfiles folder.
		real, err := filepath.EvalSymlinks(filepath.Join(home, rel))
		if err != nil {
			continue
		}
		if info, err := os.Stat(real); err == nil && info.IsDir() {
			out = append(out, "--tmpfs", real)
		} else if err == nil {
			out = append(out, "--ro-bind", "/dev/null", real)
		}
	}
	return append(out, "--")
}

func profile(home string) string {
	var b strings.Builder
	b.WriteString("(version 1)(allow default)(deny file-read* file-write*")
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, rel := range secrets() {
		path := filepath.Join(home, rel)
		fmt.Fprintf(&b, ` (subpath "%s")`, quote.Replace(path))
		if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
			fmt.Fprintf(&b, ` (subpath "%s")`, quote.Replace(real))
		}
	}
	b.WriteString(")")
	// Renaming a folder above a secret would carry the secret out of reach of
	// these rules.
	b.WriteString("(deny file-write*")
	for _, rel := range secrets() {
		for dir := filepath.Dir(filepath.Join(home, rel)); dir != home && fsx.Inside(home, dir); dir = filepath.Dir(dir) {
			fmt.Fprintf(&b, ` (literal "%s")`, quote.Replace(dir))
		}
	}
	b.WriteString(")")
	return b.String()
}
