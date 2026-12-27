// Package catalog holds the signed-off list of skills and servers. It is built
// by tools/catalog from verified publishers' own repositories and shipped
// inside dxai.
package catalog

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed data
var data embed.FS

// Publisher is a company whose own repositories dxai takes items from.
type Publisher struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Evidence string `json:"evidence"` // the publisher's own page that names the repo
}

// Skill is one skill at one exact version.
type Skill struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Publisher   string   `json:"publisher"`
	Repo        string   `json:"repo"`
	Path        string   `json:"path"`
	Commit      string   `json:"commit"`
	Digest      string   `json:"digest"` // fingerprint of every file
	Files       int      `json:"files"`
	Scripts     []string `json:"scripts,omitempty"`
}

// Plugin bundles skills and more. Its files are fingerprinted like a skill's.
type Plugin struct {
	Skill
	Skills  []string `json:"skills,omitempty"`  // folders under skills/
	Servers []Server `json:"servers,omitempty"` // hosted ones only
	Hooks   []string `json:"hooks,omitempty"`   // commands it would run by itself
	Skipped []string `json:"skipped,omitempty"` // parts dxai never loads, in plain words
}

// Server is one MCP server: hosted (URL) or local (NPM).
type Server struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Publisher   string `json:"publisher"`
	URL         string `json:"url,omitempty"`
	NPM         *NPM   `json:"npm,omitempty"`
}

// NPM is a local server installed from a full lockfile.
type NPM struct {
	Package string   `json:"package"`
	Version string   `json:"version"`
	Entry   string   `json:"entry"` // the file node runs, inside the package
	Args    []string `json:"args,omitempty"`
	// OwnSandbox marks a server that brings its own sandbox and breaks inside
	// another one. Browsers do.
	OwnSandbox bool `json:"ownSandbox,omitempty"`
}

// Catalog is the whole list.
type Catalog struct {
	Version    int         `json:"version"`
	Publishers []Publisher `json:"publishers"`
	Skills     []Skill     `json:"skills"`
	Plugins    []Plugin    `json:"plugins"`
	Servers    []Server    `json:"servers"`
}

// Load returns the list built into this copy of dxai.
func Load() (*Catalog, error) {
	raw, err := data.ReadFile("data/catalog.json")
	if err != nil {
		return nil, err
	}
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("built-in catalogue: %w", err)
	}
	return &c, nil
}

// NPMLock returns package.json and package-lock.json for a local server.
func NPMLock(serverID string) (manifest, lock []byte, err error) {
	dir := "data/npm/" + serverID
	if manifest, err = data.ReadFile(dir + "/package.json"); err != nil {
		return nil, nil, err
	}
	lock, err = data.ReadFile(dir + "/package-lock.json")
	return manifest, lock, err
}

func (c *Catalog) Skill(id string) (Skill, bool) {
	for _, s := range c.Skills {
		if s.ID == id {
			return s, true
		}
	}
	return Skill{}, false
}

func (c *Catalog) Plugin(id string) (Plugin, bool) {
	for _, p := range c.Plugins {
		if p.ID == id {
			return p, true
		}
	}
	return Plugin{}, false
}

func (c *Catalog) Server(id string) (Server, bool) {
	for _, s := range c.Servers {
		if s.ID == id {
			return s, true
		}
	}
	return Server{}, false
}

// PublisherName returns the display name for a publisher id.
func (c *Catalog) PublisherName(id string) string {
	for _, p := range c.Publishers {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// Match is one search result.
type Match struct{ Kind, ID, Description, Publisher string }

// Search finds items whose name, description or publisher contains every word.
func (c *Catalog) Search(query string) []Match {
	words := strings.Fields(strings.ToLower(query))
	var out []Match
	consider := func(kind, id, desc, pub string) {
		name := c.PublisherName(pub)
		hay := strings.ToLower(id + " " + desc + " " + name)
		for _, w := range words {
			if !strings.Contains(hay, w) {
				return
			}
		}
		out = append(out, Match{kind, id, desc, name})
	}
	for _, s := range c.Skills {
		consider("skill", s.ID, s.Description, s.Publisher)
	}
	for _, p := range c.Plugins {
		consider("plugin", p.ID, p.Description, p.Publisher)
	}
	for _, s := range c.Servers {
		consider("server", s.ID, s.Description, s.Publisher)
	}
	return out
}
