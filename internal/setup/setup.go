// Package setup reads dxai.toml files and merges them into one Setup.
package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	FileName      = "dxai.toml"
	LocalFileName = "dxai.local.toml"
)

// Safety levels, loosest first.
var safetyLevels = []string{"relaxed", "standard", "strict"}

// List is a set of catalogue names. Remove takes out names a lower layer added.
type List struct {
	Use    []string `toml:"use,omitempty"`
	Remove []string `toml:"remove,omitempty"`
}

// AgentOptions are settings for one agent only.
type AgentOptions struct {
	Model  string `toml:"model,omitempty"`
	Effort string `toml:"effort,omitempty"`
}

// File is one dxai.toml.
type File struct {
	Version int                     `toml:"version"`
	Skills  List                    `toml:"skills,omitempty"`
	Plugins List                    `toml:"plugins,omitempty"`
	Servers List                    `toml:"servers,omitempty"`
	Safety  Safety                  `toml:"safety,omitempty"`
	Agents  map[string]AgentOptions `toml:"agents,omitempty"`
}

type Safety struct {
	Level string `toml:"level,omitempty"`
}

// Layer is a File and where it came from.
type Layer struct {
	Name string // "dxai defaults", "project", "user", "local"
	Path string
	File File
	// FromProject marks layers a repository can carry. They may tighten safety
	// but never loosen it.
	FromProject bool
}

// Item is one chosen name and the layer that chose it.
type Item struct {
	Name string
	From string
}

// Setup is the merged result.
type Setup struct {
	Skills  []Item
	Plugins []Item
	Servers []Item
	// ServersRemoved are names a layer took out, so a plugin cannot bring them back.
	ServersRemoved []string
	Safety         string
	SafetyFrom     string
	Agents         map[string]AgentOptions
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ValidName reports whether s can be a skill, server or agent name.
func ValidName(s string) bool { return nameRE.MatchString(s) }

// Read loads one file. A missing file returns fs.ErrNotExist.
func Read(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	return Parse(data, path)
}

// Parse decodes and checks a dxai.toml. Unknown keys are errors, so a typo is
// never silently ignored.
func Parse(data []byte, path string) (File, error) {
	var f File
	meta, err := toml.Decode(string(data), &f)
	if err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}
	if extra := meta.Undecoded(); len(extra) > 0 {
		return File{}, fmt.Errorf("%s: unknown setting %q", path, extra[0].String())
	}
	if f.Version != 1 {
		return File{}, fmt.Errorf("%s: needs version = 1", path)
	}
	if f.Safety.Level != "" && !slices.Contains(safetyLevels, f.Safety.Level) {
		return File{}, fmt.Errorf("%s: safety level %q is not one of %s", path, f.Safety.Level, strings.Join(safetyLevels, ", "))
	}
	for _, list := range [][]string{f.Skills.Use, f.Skills.Remove, f.Plugins.Use, f.Plugins.Remove, f.Servers.Use, f.Servers.Remove} {
		for _, name := range list {
			if !ValidName(name) {
				return File{}, fmt.Errorf("%s: %q is not a valid name", path, name)
			}
		}
	}
	return f, nil
}

// Layers reads the project, user and local files that exist. project may be
// empty when the current folder is not a project.
func Layers(configDir, project string) ([]Layer, error) {
	type source struct {
		name, path  string
		fromProject bool
	}
	var sources []source
	if project != "" {
		sources = append(sources, source{"project", filepath.Join(project, FileName), true})
	}
	sources = append(sources, source{"user", filepath.Join(configDir, FileName), false})
	if project != "" {
		sources = append(sources, source{"local", filepath.Join(project, LocalFileName), true})
	}
	var layers []Layer
	for _, s := range sources {
		f, err := Read(s.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		layers = append(layers, Layer{Name: s.name, Path: s.path, File: f, FromProject: s.fromProject})
	}
	return layers, nil
}

// Merge combines layers, lowest first.
func Merge(layers []Layer) Setup {
	out := Setup{Safety: "standard", SafetyFrom: "dxai defaults", Agents: map[string]AgentOptions{}}
	for _, l := range layers {
		out.Skills = mergeList(out.Skills, l.File.Skills, l.Name)
		out.Plugins = mergeList(out.Plugins, l.File.Plugins, l.Name)
		out.Servers = mergeList(out.Servers, l.File.Servers, l.Name)
		out.ServersRemoved = slices.DeleteFunc(append(out.ServersRemoved, l.File.Servers.Remove...), func(n string) bool {
			return slices.Contains(l.File.Servers.Use, n)
		})
		if lvl := l.File.Safety.Level; lvl != "" {
			looser := slices.Index(safetyLevels, lvl) < slices.Index(safetyLevels, out.Safety)
			if !(l.FromProject && looser) {
				out.Safety, out.SafetyFrom = lvl, l.Name
			}
		}
		for id, o := range l.File.Agents {
			cur := out.Agents[id]
			if o.Model != "" {
				cur.Model = o.Model
			}
			if o.Effort != "" {
				cur.Effort = o.Effort
			}
			out.Agents[id] = cur
		}
	}
	// A project asking for more safety than the user's level must win, even
	// though the user's file is read after it.
	for _, l := range layers {
		lvl := l.File.Safety.Level
		if l.FromProject && lvl != "" && slices.Index(safetyLevels, lvl) > slices.Index(safetyLevels, out.Safety) {
			out.Safety, out.SafetyFrom = lvl, l.Name
		}
	}
	return out
}

func mergeList(items []Item, l List, from string) []Item {
	items = slices.DeleteFunc(items, func(i Item) bool { return slices.Contains(l.Remove, i.Name) })
	for _, name := range l.Use {
		if !slices.ContainsFunc(items, func(i Item) bool { return i.Name == name }) {
			items = append(items, Item{Name: name, From: from})
		}
	}
	return items
}
