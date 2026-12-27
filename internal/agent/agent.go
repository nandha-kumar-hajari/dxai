// Package agent knows how to find and start each coding agent with a Setup
// that lasts for one session.
package agent

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/nandha-kumar-hajari/dxai/internal/setup"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

// Skill is a verified skill folder.
type Skill struct{ Name, Description, Dir string }

// Server is an MCP server: an address, or a command that starts it.
type Server struct {
	Name    string
	URL     string
	Command string
	Args    []string
}

// Session is everything a launch needs.
type Session struct {
	Dir        string // the folder the user is in
	Skills     []Skill
	Servers    []Server
	Safety     string
	Options    setup.AgentOptions
	Untrusted  []trust.Item // project items the user has not approved
	UserArgs   []string
	SessionDir string // where generated files go
	Self       string // path of this dxai program
}

// Plan is the exact command to run.
type Plan struct {
	Path  string
	Args  []string
	Files map[string][]byte // generated files, relative to SessionDir
	Links map[string]string // links to verified skills, relative to SessionDir
	Notes []string          // what was left out, and why
}

// Agent is one coding agent.
type Agent interface {
	ID() string
	Name() string
	// Find returns the agent's program.
	Find() (string, error)
	// InstallHint tells the user how to get the agent from its vendor.
	InstallHint() string
	// Direct reports whether these arguments manage the agent itself, such as
	// "update" or "mcp list", so no Setup should be added.
	Direct(args []string) bool
	Plan(path string, s Session) (Plan, error)
}

// All lists the agents that pass their tests against the real program.
func All() []Agent { return []Agent{Claude{}, Codex{}} }

// ByID finds an agent.
func ByID(id string) (Agent, bool) {
	for _, a := range All() {
		if a.ID() == id {
			return a, true
		}
	}
	return nil, false
}

// find looks on PATH, then in the places vendors' installers use.
func find(name string, extra ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err == nil {
		return filepath.Abs(path)
	}
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		return "", err
	}
	for _, rel := range extra {
		if p, e := exec.LookPath(filepath.Join(home, rel)); e == nil {
			return p, nil
		}
	}
	return "", err
}

func firstWord(args []string) string {
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		return args[0]
	}
	return ""
}

func hasFlag(args []string, names ...string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		for _, n := range names {
			if a == n || len(a) > len(n) && a[:len(n)+1] == n+"=" {
				return true
			}
		}
	}
	return false
}

// Files in the home folder that agents never need to read.
var (
	credentialFolders = []string{".ssh", ".aws", ".gnupg", ".kube", ".azure", ".config/gcloud"}
	credentialFiles   = []string{".netrc", ".npmrc", ".pypirc", ".git-credentials", ".docker/config.json"}
)
