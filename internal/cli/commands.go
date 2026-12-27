package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/audit"
	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/mcprun"
	"github.com/nandha-kumar-hajari/dxai/internal/setup"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

func (a *app) printSetup(s setup.Setup) {
	for _, it := range s.Skills {
		sk, _ := a.catalog.Skill(it.Name)
		fmt.Fprintf(a.out, "  skill   %-22s %-12s from %s\n", it.Name, a.catalog.PublisherName(sk.Publisher), it.From)
	}
	for _, it := range s.Servers {
		srv, _ := a.catalog.Server(it.Name)
		fmt.Fprintf(a.out, "  server  %-22s %-12s from %s\n", it.Name, a.catalog.PublisherName(srv.Publisher), it.From)
	}
	fmt.Fprintf(a.out, "  safety  %-22s %-12s from %s\n", s.Safety, "", s.SafetyFrom)
}

// projectItems returns the project's items and those not approved.
func (a *app) projectItems() (items, untrusted []trust.Item, err error) {
	if items, err = trust.Scan(a.root, a.dir); err != nil {
		return nil, nil, err
	}
	untrusted, err = a.trust.Untrusted(a.root, items)
	return items, untrusted, err
}

// setupTrusted reports whether the project's own dxai files may be used.
func setupTrusted(untrusted []trust.Item) bool {
	return !slices.ContainsFunc(untrusted, func(i trust.Item) bool { return len(i.Agents) == 0 })
}

func (a *app) status() int {
	_, untrusted, err := a.projectItems()
	if err != nil {
		return a.fail("%v", err)
	}
	s, err := a.merged(setupTrusted(untrusted))
	if err != nil {
		return a.fail("%v", err)
	}
	fmt.Fprintln(a.out, "Your Setup here:")
	a.printSetup(s)
	fmt.Fprintln(a.out, "\nAgents:")
	for _, ag := range a.agents {
		if path, err := ag.Find(); err == nil {
			fmt.Fprintf(a.out, "  %-8s %s\n", ag.ID(), path)
		} else {
			fmt.Fprintf(a.out, "  %-8s not installed: %s\n", ag.ID(), ag.InstallHint())
		}
	}
	code := 0
	for _, it := range s.Skills {
		if sk, ok := a.catalog.Skill(it.Name); !ok {
			code = a.fail("the skill %q is not in the catalogue", it.Name)
		} else if _, err := a.store.VerifySkill(sk); err != nil && !store.Missing(err) {
			code = a.fail("%v. Get a clean copy with: dxai update", err)
		}
	}
	for _, it := range s.Servers {
		if srv, ok := a.catalog.Server(it.Name); !ok {
			code = a.fail("the server %q is not in the catalogue", it.Name)
		} else if srv.NPM != nil {
			if _, err := a.store.VerifyNPM(srv); err != nil && !store.Missing(err) {
				code = a.fail("%v. Get a clean copy with: dxai update", err)
			}
		}
	}
	if len(untrusted) > 0 {
		fmt.Fprintf(a.out, "\nNot trusted yet: %s\nReview with: dxai trust\n", paths(untrusted))
	}
	return code
}

// update downloads whatever is missing or damaged. The versions themselves
// come from the catalogue built into this copy of dxai.
func (a *app) update() int {
	_, untrusted, err := a.projectItems()
	if err != nil {
		return a.fail("%v", err)
	}
	s, err := a.merged(setupTrusted(untrusted))
	if err != nil {
		return a.fail("%v", err)
	}
	var skills []catalog.Skill
	var servers []catalog.Server
	for _, it := range s.Skills {
		if sk, ok := a.catalog.Skill(it.Name); ok {
			if _, err := a.store.VerifySkill(sk); err != nil {
				skills = append(skills, sk)
			}
		}
	}
	for _, it := range s.Servers {
		if srv, ok := a.catalog.Server(it.Name); ok && srv.NPM != nil {
			if _, err := a.store.VerifyNPM(srv); err != nil {
				servers = append(servers, srv)
			}
		}
	}
	if len(skills)+len(servers) == 0 {
		fmt.Fprintln(a.out, "Everything is in place.")
		return 0
	}
	code := 0
	for what, err := range a.download(skills, servers) {
		code = a.fail("%s: %v", what, err)
	}
	if code == 0 {
		fmt.Fprintln(a.out, "Everything is in place.")
	}
	return code
}

func (a *app) search(words []string) int {
	found := a.catalog.Search(strings.Join(words, " "))
	if len(found) == 0 {
		return a.fail("nothing in the catalogue matches %q", strings.Join(words, " "))
	}
	for _, m := range found {
		fmt.Fprintf(a.out, "%-7s %-22s %s\n%-7s from %s\n", m.Kind, m.ID, m.Description, "", m.Publisher)
	}
	return 0
}

// change adds names to a dxai.toml or takes them out.
func (a *app) change(args []string, add bool) int {
	project := false
	var names []string
	for _, arg := range args {
		switch {
		case arg == "--project":
			project = true
		case strings.HasPrefix(arg, "-"):
			return a.fail("unknown option %q", arg)
		case !slices.Contains(names, arg):
			names = append(names, arg)
		}
	}
	if len(names) == 0 {
		return a.fail("name at least one skill or server. Find them with: dxai search")
	}
	path := filepath.Join(a.dirs.Config, setup.FileName)
	if project {
		if a.root == "" {
			return a.fail("this folder is not a project")
		}
		path = filepath.Join(a.root, setup.FileName)
	}
	_, untrusted, err := a.projectItems()
	if err != nil {
		return a.fail("%v", err)
	}
	wasTrusted := !slices.ContainsFunc(untrusted, func(i trust.Item) bool { return i.Path == setup.FileName })
	if project && !wasTrusted {
		return a.fail("review this project's %s first with: dxai trust", setup.FileName)
	}
	now, err := a.merged(setupTrusted(untrusted))
	if err != nil {
		return a.fail("%v", err)
	}

	isServer := map[string]bool{}
	for _, n := range names {
		_, skill := a.catalog.Skill(n)
		_, server := a.catalog.Server(n)
		inUse := func(items []setup.Item) bool {
			return slices.ContainsFunc(items, func(i setup.Item) bool { return i.Name == n })
		}
		switch {
		case !add && inUse(now.Servers):
			isServer[n] = true
		case !add && inUse(now.Skills):
		case !add:
			return a.fail("%q is not in your Setup", n)
		case server:
			isServer[n] = true
		case !skill:
			return a.fail("%q is not in the catalogue. Find names with: dxai search", n)
		}
	}
	changed, err := setup.Edit(path, func(skills, servers *setup.List) {
		for _, n := range names {
			list, items := skills, now.Skills
			if isServer[n] {
				list, items = servers, now.Servers
			}
			without := func(l []string) []string { return slices.DeleteFunc(l, func(s string) bool { return s == n }) }
			if add {
				list.Remove = without(list.Remove)
				if !slices.Contains(list.Use, n) {
					list.Use = append(list.Use, n)
				}
				continue
			}
			mine := slices.Contains(list.Use, n)
			list.Use = without(list.Use)
			// Something a lower layer chose has to be taken out by name.
			lower := slices.ContainsFunc(items, func(i setup.Item) bool { return i.Name == n && i.From == "dxai defaults" }) ||
				!mine
			if lower && !slices.Contains(list.Remove, n) {
				list.Remove = append(list.Remove, n)
			}
		}
	})
	if err != nil {
		return a.fail("%v", err)
	}
	if project && changed {
		// The user just wrote this file through dxai, so do not ask about it.
		items, _, err := a.projectItems()
		if err != nil {
			return a.fail("%v", err)
		}
		items = slices.DeleteFunc(items, func(i trust.Item) bool { return i.Path != setup.FileName })
		if err := a.trust.Approve(a.root, items); err != nil {
			return a.fail("%v", err)
		}
	}
	list := strings.Join(names, ", ")
	switch {
	case !changed:
		fmt.Fprintf(a.out, "Nothing to change in %s.\n", path)
	case add:
		fmt.Fprintf(a.out, "Added %s in %s.\n", list, path)
	default:
		fmt.Fprintf(a.out, "Removed %s in %s.\n", list, path)
	}
	if !add {
		after, err := a.merged(setupTrusted(untrusted))
		if err != nil {
			return a.fail("%v", err)
		}
		for _, it := range append(after.Skills, after.Servers...) {
			if slices.Contains(names, it.Name) {
				return a.fail("%s is still in your Setup here, chosen by: %s", it.Name, it.From)
			}
		}
		return 0
	}
	for _, n := range names {
		if srv, ok := a.catalog.Server(n); ok && srv.URL != "" {
			fmt.Fprintf(a.out, "%s is run by %s at %s. Your agent may ask you to sign in.\n", n, a.catalog.PublisherName(srv.Publisher), srv.URL)
		}
		if sk, ok := a.catalog.Skill(n); ok && len(sk.Scripts) > 0 {
			fmt.Fprintf(a.out, "%s includes %d scripts your agent may ask to run.\n", n, len(sk.Scripts))
		}
	}
	return 0
}

func (a *app) trustCommand(args []string) int {
	if a.root == "" {
		return a.fail("this folder is not a project")
	}
	if len(args) == 1 && args[0] == "--forget" {
		had, err := a.trust.Forget(a.root)
		if err != nil {
			return a.fail("%v", err)
		}
		if had {
			fmt.Fprintln(a.out, "This project is no longer trusted.")
		} else {
			fmt.Fprintln(a.out, "This project was not trusted.")
		}
		return 0
	}
	if len(args) > 0 {
		return a.fail("did not expect %q", args[0])
	}
	items, untrusted, err := a.projectItems()
	if err != nil {
		return a.fail("%v", err)
	}
	if len(untrusted) == 0 {
		fmt.Fprintf(a.out, "Nothing to review. %d approved.\n", len(items))
		return 0
	}
	a.show(untrusted)
	if !a.interactive {
		return a.fail("approving needs a person at a terminal")
	}
	if !a.confirm("Trust these?") {
		return 1
	}
	if err := a.trust.Approve(a.root, untrusted); err != nil {
		return a.fail("%v", err)
	}
	fmt.Fprintln(a.out, "Trusted. You will be asked again if any of it changes.")
	return 0
}

func (a *app) audit() int {
	home, err := os.UserHomeDir()
	if err != nil {
		return a.fail("%v", err)
	}
	items, untrusted, err := a.projectItems()
	if err != nil {
		return a.fail("%v", err)
	}
	report := audit.Run(home, items, untrusted)
	report.Print(a.out)
	return 0
}

func (a *app) mcpRun(id string) int {
	srv, ok := a.catalog.Server(id)
	if !ok {
		return a.fail("%q is not in the catalogue", id)
	}
	path, args, err := mcprun.Command(a.store, srv)
	if err != nil {
		return a.fail("%s: %v", id, err)
	}
	code, err := a.replace(path, args, mcprun.CleanEnv(os.Environ()))
	if err != nil {
		return a.fail("%s: %v", id, err)
	}
	return code
}

// statusline prints one line under Claude's prompt.
func (a *app) statusline(in io.Reader) int {
	var s struct {
		Model struct {
			Name string `json:"display_name"`
		} `json:"model"`
		Cost struct {
			USD float64 `json:"total_cost_usd"`
		} `json:"cost"`
		Context struct {
			Used *float64 `json:"used_percentage"`
		} `json:"context_window"`
	}
	if err := json.NewDecoder(in).Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return a.fail("%v", err)
	}
	parts := []string{"dxai"}
	if s.Model.Name != "" {
		parts = append(parts, s.Model.Name)
	}
	if s.Context.Used != nil {
		parts = append(parts, fmt.Sprintf("context %.0f%%", *s.Context.Used))
	}
	if s.Cost.USD > 0 {
		parts = append(parts, fmt.Sprintf("$%.2f", s.Cost.USD))
	}
	fmt.Fprintln(a.out, strings.Join(parts, " | "))
	return 0
}
