package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/setup"
)

// importOld carries over what the npm version of dxai (1.x) had installed for
// this user. It only reads the old record; the old tool cleans up after itself.
func (a *app) importOld() int {
	home, err := os.UserHomeDir()
	if err != nil {
		return a.fail("%v", err)
	}
	path := filepath.Join(home, ".dxai", "manifest.json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(a.out, "There is nothing from dxai 1.x here.")
		return 0
	}
	if err != nil {
		return a.fail("%v", err)
	}
	var old struct {
		MCP    map[string]map[string]any `json:"mcp"`
		Skills map[string]any            `json:"skills"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return a.fail("%s: %v", path, err)
	}
	var skills, servers, gone []string
	sort := func(id string, known bool, into *[]string) {
		if !known {
			into = &gone
		}
		if !slices.Contains(*into, id) {
			*into = append(*into, id)
		}
	}
	for id := range old.Skills {
		_, ok := a.catalog.Skill(id)
		sort(id, ok, &skills)
	}
	for _, list := range old.MCP {
		for id := range list {
			_, ok := a.catalog.Server(id)
			sort(id, ok, &servers)
		}
	}
	for _, l := range [][]string{skills, servers, gone} {
		slices.Sort(l)
	}
	target := filepath.Join(a.dirs.Config, setup.FileName)
	changed, err := setup.Edit(target, func(f *setup.File) {
		for _, c := range []struct {
			list  *setup.List
			names []string
		}{{&f.Skills, skills}, {&f.Servers, servers}} {
			for _, n := range c.names {
				// A name the user has since taken out stays out.
				if !slices.Contains(c.list.Use, n) && !slices.Contains(c.list.Remove, n) {
					c.list.Use = append(c.list.Use, n)
				}
			}
		}
	})
	if err != nil {
		return a.fail("%v", err)
	}
	if changed {
		fmt.Fprintf(a.out, "Your Setup now has: %s\n", strings.Join(slices.Concat(skills, servers), ", "))
	} else {
		fmt.Fprintln(a.out, "Your Setup already has everything that can be carried over.")
	}
	if len(gone) > 0 {
		var names []string
		for _, n := range gone {
			names = append(names, clean(n))
		}
		fmt.Fprintf(a.out, "Not carried over, because no verified publisher offers them: %s\n", strings.Join(names, ", "))
	}
	fmt.Fprint(a.out, `
The old version also wrote into your agents' own settings. To take that out:
  npx dxai-cli@1.1.0 cleanup system
`)
	return 0
}
