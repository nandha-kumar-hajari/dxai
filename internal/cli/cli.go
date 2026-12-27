// Package cli holds the dxai commands.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/apply"
	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/dirs"
	"github.com/nandha-kumar-hajari/dxai/internal/proc"
	"github.com/nandha-kumar-hajari/dxai/internal/release"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

// Version is set when a release is built.
var Version = "dev"

// app is everything a command needs. Tests fill it in themselves.
type app struct {
	in          *bufio.Reader
	out, err    io.Writer
	interactive bool
	dirs        dirs.Dirs
	dir         string // the current folder, links resolved
	root        string // the project's folder, or "" outside a project
	self        string
	catalog     *catalog.Catalog
	store       *store.Store
	trust       trust.Store
	hooks       trust.Hooks
	applied     apply.Store
	releases    release.Source
	missed      int // chosen items that could not be used
	agents      []agent.Agent
	replace     func(path string, args, env []string) (int, error)
}

// Main runs one command and returns the exit code.
func Main(args []string) int {
	a, err := newApp()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dxai:", err)
		return 1
	}
	return a.run(args)
}

func newApp() (*app, error) {
	d, err := dirs.Default()
	if err != nil {
		return nil, err
	}
	c, err := catalog.Load()
	if err != nil {
		return nil, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &app{
		in: bufio.NewReader(os.Stdin), out: os.Stdout, err: os.Stderr,
		interactive: os.Getenv("CI") == "" && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd())),
		dirs:        d, dir: dir, root: trust.ProjectRoot(dir), self: self,
		catalog: c, store: store.New(d.Data), trust: trust.Store{Path: filepath.Join(d.State, "trust.json")},
		hooks:    trust.Hooks{Path: filepath.Join(d.State, "hooks.json")},
		applied:  apply.Store{Path: filepath.Join(d.State, "applied.json"), Backups: filepath.Join(d.State, "backups")},
		releases: release.GitHub(),
		agents:   agent.All(), replace: proc.Replace,
	}, nil
}

const help = `dxai starts your coding agent with a safe, ready-made Setup.
Starting an agent never changes that agent's own settings files.

Start an agent
  dxai claude [anything you would pass to claude]
  dxai codex, copilot, gemini, grok or opencode work the same way
    --explain        show what would be started, and start nothing
    --plain          start the agent without dxai's Setup

Your Setup
  dxai status        what is in your Setup here, and why
  dxai search WORDS  find skills, plugins and servers from verified publishers
  dxai add NAME      add a skill, plugin or server  (--project: for this project)
  dxai remove NAME   take one out                   (--project: for this project)
  dxai update        get the newest dxai and catalogue, and repair damaged copies
  dxai import        carry over your choices from the npm version, dxai 1.x

Apps that dxai cannot start with a Setup
  dxai apply APP     put your Setup into cursor, vscode, antigravity or devin
                     (--explain: only show what would change)
  dxai undo APP      take it out again

Safety
  dxai audit         list everything your agents can load, and what to fix first
  dxai allow PLUGIN  let a plugin run its hooks    (--stop: turn them off again)
  dxai trust         review what this project adds  (--forget: stop trusting it)

  dxai version
`

func (a *app) run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.out, help)
		return 0
	}
	name, rest := args[0], args[1:]
	if name == "run" && len(rest) > 0 {
		name, rest = rest[0], rest[1:]
		if a.agent(name) == nil {
			return a.fail("%q is not an agent dxai can start. It can start: %s", name, a.agentNames())
		}
	}
	if ag := a.agent(name); ag != nil {
		return a.launch(ag, rest)
	}
	for _, arg := range rest {
		if arg == "--help" || arg == "-h" {
			fmt.Fprint(a.out, help)
			return 0
		}
	}
	switch name {
	case "help", "--help", "-h":
		fmt.Fprint(a.out, help)
		return 0
	case "version", "--version", "-v":
		fmt.Fprintln(a.out, "dxai", Version)
		return 0
	case "status":
		return a.noArgs(rest, a.status)
	case "update":
		return a.noArgs(rest, a.update)
	case "audit":
		return a.noArgs(rest, a.audit)
	case "search":
		return a.search(rest)
	case "add":
		return a.change(rest, true)
	case "remove", "rm":
		return a.change(rest, false)
	case "import":
		return a.noArgs(rest, a.importOld)
	case "apply":
		return a.apply(rest)
	case "undo":
		return a.undo(rest)
	case "allow":
		return a.allow(rest)
	case "trust":
		return a.trustCommand(rest)
	case "check-version": // started by dxai itself
		return a.checkVersion(rest)
	case "statusline":
		return a.statusline(os.Stdin)
	case "mcp":
		if len(rest) == 3 && rest[0] == "run" {
			a.store = store.New(rest[2])
			rest = rest[:2]
		}
		if len(rest) == 2 && rest[0] == "run" {
			return a.mcpRun(rest[1])
		}
	}
	return a.fail("%q is not a dxai command. See: dxai help", strings.Join(args, " "))
}

func (a *app) noArgs(rest []string, f func() int) int {
	if len(rest) > 0 {
		return a.fail("did not expect %q", rest[0])
	}
	return f()
}

func (a *app) agent(id string) agent.Agent {
	for _, ag := range a.agents {
		if ag.ID() == id {
			return ag
		}
	}
	return nil
}

func (a *app) agentNames() string {
	var ids []string
	for _, ag := range a.agents {
		ids = append(ids, ag.ID())
	}
	return strings.Join(ids, ", ")
}

// say writes one line for the user. It goes to stderr so that scripts reading
// the agent's output never see it.
func (a *app) say(format string, args ...any) { fmt.Fprintf(a.err, "dxai: "+format+"\n", args...) }

func (a *app) fail(format string, args ...any) int {
	a.say(format, args...)
	return 1
}

func (a *app) confirm(question string) bool {
	fmt.Fprint(a.err, question+" [y/N] ")
	line, _ := a.in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}
