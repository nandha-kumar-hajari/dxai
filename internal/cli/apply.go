package cli

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/apply"
	"github.com/nandha-kumar-hajari/dxai/internal/mcprun"
)

func apps() ([]apply.App, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return apply.Apps(home), nil
}

// pickApps finds the named apps.
func pickApps(names []string) ([]apply.App, error) {
	all, err := apps()
	if err != nil {
		return nil, err
	}
	var out []apply.App
	for _, n := range names {
		i := slices.IndexFunc(all, func(app apply.App) bool { return app.ID == n })
		if i < 0 {
			var ids []string
			for _, app := range all {
				ids = append(ids, app.ID)
			}
			return nil, fmt.Errorf("%q is not an app dxai can apply a Setup to. It can do: %s", n, strings.Join(ids, ", "))
		}
		out = append(out, all[i])
	}
	return out, nil
}

// apply writes the user's own Setup into apps. A project's part stays out,
// because these files count for every project.
func (a *app) apply(args []string) int {
	args, dry, _ := takeFlags(args)
	if len(args) == 0 {
		a.printApps(false)
		return 0
	}
	chosen, err := pickApps(args)
	if err != nil {
		return a.fail("%v", err)
	}
	root := a.root
	a.root = ""
	s, err := a.merged(false)
	a.root = root
	if err != nil {
		return a.fail("%v", err)
	}
	skills, plugins, servers := a.prepare(s, !dry)
	if a.missed > 0 {
		return a.fail("nothing was changed, because part of your Setup is not ready")
	}
	env := map[string]string{}
	if node, err := exec.LookPath("node"); err == nil {
		env[mcprun.NodeHint] = node
	}
	self := stablePath(a.self)
	for i := range servers {
		if servers[i].Command != "" {
			servers[i].Command = self
		}
	}
	all := agent.AllSkills(agent.Session{Skills: skills, Plugins: plugins})
	code := 0
	for _, app := range chosen {
		if !app.Installed() {
			code = a.fail("%s is not installed here", app.Name)
			continue
		}
		res, err := a.applied.Apply(app, all, servers, env, dry)
		if err != nil {
			code = a.fail("%s: %v", app.Name, err)
			continue
		}
		a.printResult(app, res, dry)
		if !dry && len(res.Added)+len(res.Updated)+len(res.Removed) > 0 {
			fmt.Fprintf(a.out, "  To see it: %s.\n", app.Check)
		}
	}
	if len(plugins) > 0 {
		fmt.Fprintln(a.out, "\nFrom plugins, apps get the skills and hosted servers. Commands, helper agents and hooks work in Claude Code only.")
	}
	fmt.Fprintln(a.out, "\nThese apps keep their own safety settings. dxai's safety level counts only for agents that dxai starts.")
	return code
}

func (a *app) undo(args []string) int {
	records, err := a.applied.Load()
	if err != nil {
		return a.fail("%v", err)
	}
	if len(records) == 0 {
		fmt.Fprintln(a.out, "dxai has not put anything into an app.")
		return 0
	}
	if len(args) == 0 {
		for id := range records {
			args = append(args, id)
		}
		if len(args) > 1 {
			slices.Sort(args)
			return a.fail("say which: %s", strings.Join(args, ", "))
		}
	}
	chosen, err := pickApps(args)
	if err != nil {
		return a.fail("%v", err)
	}
	code := 0
	for _, app := range chosen {
		if _, ok := records[app.ID]; !ok {
			fmt.Fprintf(a.out, "%s: dxai has not put anything there.\n", app.Name)
			continue
		}
		res, err := a.applied.Apply(app, nil, nil, nil, false)
		if err != nil {
			code = a.fail("%s: %v", app.Name, err)
			continue
		}
		a.printResult(app, res, false)
	}
	return code
}

func (a *app) printResult(app apply.App, res apply.Result, dry bool) {
	fmt.Fprintf(a.out, "%s:\n", app.Name)
	verbs := []string{"added", "updated", "removed"}
	if dry {
		verbs = []string{"would add", "would update", "would remove"}
	}
	for i, list := range [][]string{res.Added, res.Updated, res.Removed} {
		if len(list) > 0 {
			fmt.Fprintf(a.out, "  %s %s\n", verbs[i], strings.Join(list, ", "))
		}
	}
	if len(res.Added)+len(res.Updated)+len(res.Removed) == 0 {
		fmt.Fprintln(a.out, "  nothing to change")
	}
	for _, k := range res.Kept {
		fmt.Fprintf(a.out, "  %s\n", k)
	}
	if res.Backup != "" {
		fmt.Fprintf(a.out, "  the file as it was: %s\n", res.Backup)
	}
}

// printApps lists apps that take a Setup only through their own files.
func (a *app) printApps(installedOnly bool) {
	all, err := apps()
	if err != nil {
		return
	}
	records, err := a.applied.Load()
	if err != nil {
		a.say("%v", err)
	}
	title := "\nApps (dxai apply NAME):\n"
	for _, app := range all {
		state := "not installed"
		_, applied := records[app.ID]
		switch {
		case applied:
			state = "has your Setup"
		case app.Installed():
			state = "without your Setup"
		case installedOnly:
			continue
		}
		fmt.Fprintf(a.out, "%s  %-12s %s\n", title, app.ID, state)
		title = ""
	}
}

// remindApplied points out that apps hold a copy, not the live Setup.
func (a *app) remindApplied() {
	records, err := a.applied.Load()
	if err != nil || len(records) == 0 {
		return
	}
	var ids []string
	for id := range records {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	fmt.Fprintf(a.out, "To bring your apps up to date too: dxai apply %s\n", strings.Join(ids, " "))
}

// stablePath prefers the name on PATH when it leads to this same program. A
// package manager's real path has the version in it and breaks on an update.
func stablePath(self string) string {
	onPath, err := exec.LookPath("dxai")
	if err != nil {
		return self
	}
	a, errA := os.Stat(onPath)
	b, errB := os.Stat(self)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return onPath
	}
	return self
}
