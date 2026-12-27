// Package agent knows how to find and start each coding agent with a Setup
// that lasts for one session.
package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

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

// Plugin is a verified plugin folder.
type Plugin struct {
	Name    string
	Dir     string
	Skills  []Skill
	Hooks   bool // the plugin has hooks
	Allowed bool // the user approved those exact hooks
}

// Session is everything a launch needs.
type Session struct {
	Dir        string // the folder the user is in
	Skills     []Skill
	Plugins    []Plugin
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
	Env   []string          // "NAME=value" pairs to add
	Notes []string          // what was left out, and why
	// Limits are parts of the Setup this agent cannot take. They never change
	// between launches, so they are shown by --explain only.
	Limits []string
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
func All() []Agent { return []Agent{Claude{}, Codex{}, Copilot{}, Gemini{}, Grok{}, OpenCode{}} }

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

// pluginManifest names the plugin that carries dxai's parts for one session.
var pluginManifest = []byte(`{"name":"dxai","version":"1.0.0","description":"Your dxai Setup"}`)

func linkSkills(p *Plan, skills []Skill) {
	for _, sk := range skills {
		p.Links["plugin/skills/"+sk.Name] = sk.Dir
	}
}

// AllSkills returns every skill, those inside plugins too, for programs that
// take them one by one.
func AllSkills(s Session) []Skill {
	out := slices.Clone(s.Skills)
	for _, pl := range s.Plugins {
		for _, sk := range pl.Skills {
			if slices.ContainsFunc(out, func(o Skill) bool { return o.Name == sk.Name }) {
				sk.Name = pl.Name + "-" + sk.Name
			}
			out = append(out, sk)
		}
	}
	return out
}

// skillsOnly says what an agent does not take from plugins.
func skillsOnly(p *Plan, s Session, agent string) {
	for _, pl := range s.Plugins {
		p.Limits = append(p.Limits, "Plugin "+pl.Name+": "+agent+" gets its skills and hosted servers. Its commands, helper agents and hooks work in Claude Code only")
	}
}

func isSkills(i trust.Item) bool {
	return strings.HasSuffix(i.Path, "/skills") || i.Path == ".agents" || strings.HasSuffix(i.Path, "/.agents")
}

// loads finds an unapproved item this agent would load from a folder it trusts.
func loads(s Session, agent string) (trust.Item, bool) {
	for _, it := range s.Untrusted {
		if it.For(agent) && len(it.Agents) > 0 {
			return it, true
		}
	}
	return trust.Item{}, false
}

// alreadyTrusted explains why dxai stops: the agent trusts the folder, and no
// launch option can take that back.
func alreadyTrusted(agent string, it trust.Item) error {
	return fmt.Errorf("%s already trusts this project, so %s cannot be left out. Review it and approve it, or remove it", agent, it.Path)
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
