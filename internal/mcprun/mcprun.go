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

// CleanEnv keeps only the variables every program needs.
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

// Blocks reports whether credential files are out of a server's reach here.
func Blocks(srv catalog.Server) bool {
	return runtime.GOOS == "darwin" && srv.NPM != nil && !srv.NPM.OwnSandbox
}

// block wraps a command so it cannot read credential files. Only macOS has a
// tool for this that is always there.
func block(path string, args []string) (string, []string, error) {
	if runtime.GOOS != "darwin" {
		return path, args, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	if home, err = filepath.EvalSymlinks(home); err != nil {
		return "", nil, err
	}
	return "/usr/bin/sandbox-exec", append([]string{"-p", profile(home), path}, args...), nil
}

func profile(home string) string {
	var b strings.Builder
	b.WriteString("(version 1)(allow default)(deny file-read* file-write*")
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, dir := range []string{
		".ssh", ".aws", ".gnupg", ".kube", ".azure", ".config/gcloud", ".config/gh", ".docker",
		"Library/Keychains", "Library/Cookies", "Library/Application Support/Google/Chrome",
		"Library/Application Support/Firefox", "Library/Application Support/BraveSoftware",
		".claude/.credentials.json", ".codex/auth.json",
		".netrc", ".npmrc", ".pypirc", ".git-credentials",
	} {
		fmt.Fprintf(&b, ` (subpath "%s")`, quote.Replace(filepath.Join(home, dir)))
	}
	b.WriteString(")")
	return b.String()
}
