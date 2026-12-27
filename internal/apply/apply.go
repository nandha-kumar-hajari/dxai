package apply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// Record is what dxai put into one app, so that it can be taken out again.
type Record struct {
	MCP         string `json:"mcp"`
	Skills      string `json:"skills"`
	Servers     marks  `json:"servers"`
	SkillFiles  marks  `json:"skillFiles"`
	CreatedFile bool   `json:"createdFile,omitempty"`
}

// marks holds the fingerprints of dxai's own entries by name. There are two
// only after an update was cut short: then either version may be there.
type marks map[string][]string

func (m marks) has(name, fingerprint string) bool { return slices.Contains(m[name], fingerprint) }

// Store keeps the records and the backups.
type Store struct {
	Path    string // applied.json
	Backups string
}

// Result says what happened, in words for the user.
type Result struct {
	Added, Updated, Removed []string
	Kept                    []string // left alone, and why
	Backup                  string
}

// Load returns the records by app.
func (s Store) Load() (map[string]Record, error) {
	raw, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]Record{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", s.Path, err)
	}
	return m, nil
}

func (s Store) save(app string, r *Record) error {
	m, err := s.Load()
	if err != nil {
		return err
	}
	if r == nil {
		delete(m, app)
	} else {
		m[app] = *r
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(s.Path, raw, 0o600)
}

// Apply makes the app hold exactly these items besides the user's own. Calling
// it with nothing takes everything out. With dry set, it only says what it
// would do.
func (s Store) Apply(app App, skills []agent.Skill, servers []agent.Server, env map[string]string, dry bool) (Result, error) {
	var res Result
	if !dry {
		unlock, err := fsx.Lock(s.Path+".lock", time.Minute)
		if err != nil {
			return res, err
		}
		defer unlock()
	}
	records, err := s.Load()
	if err != nil {
		return res, err
	}
	old, had := records[app.ID]
	if had { // the places it was put into, even if they would differ today
		app.MCP, app.Skills = old.MCP, old.Skills
	}
	mcp, err := fsx.Follow(app.MCP)
	if err != nil {
		return res, err
	}
	raw, err := os.ReadFile(mcp)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return res, err
	}
	doc, err := parse(raw)
	if err != nil {
		return res, fmt.Errorf("cannot change %s: %w", app.MCP, err)
	}
	list, err := parse(doc.values["mcpServers"])
	if err != nil {
		return res, fmt.Errorf("cannot change %s: under \"mcpServers\", %w", app.MCP, err)
	}

	next := Record{
		MCP: app.MCP, Skills: app.Skills, Servers: marks{}, SkillFiles: marks{},
		CreatedFile: old.CreatedFile || missing,
	}
	wanted := map[string]bool{}
	for _, srv := range servers {
		if twin := sameAddress(list, old.Servers, srv); twin != "" {
			res.Kept = append(res.Kept, "server "+srv.Name+": you already have it, as "+twin)
			continue
		}
		wanted[srv.Name] = true
		entry := encode(app.entry(srv, env))
		now, exists := list.values[srv.Name]
		if exists && !old.Servers.has(srv.Name, fingerprint(now)) {
			res.Kept = append(res.Kept, "server "+srv.Name+": your own entry stays as it is")
			continue
		}
		next.Servers[srv.Name] = []string{fingerprint(entry)}
		if exists && fingerprint(now) == fingerprint(entry) {
			continue
		}
		if exists {
			res.Updated = append(res.Updated, "server "+srv.Name)
		} else {
			res.Added = append(res.Added, "server "+srv.Name)
		}
		list.set(srv.Name, entry)
	}
	for _, name := range sorted(old.Servers) {
		now, exists := list.values[name]
		if wanted[name] || !exists {
			continue
		}
		if !old.Servers.has(name, fingerprint(now)) {
			res.Kept = append(res.Kept, "server "+name+": you changed it, so it stays")
			continue
		}
		list.remove(name)
		res.Removed = append(res.Removed, "server "+name)
	}
	fileChanged := len(res.Added)+len(res.Updated)+len(res.Removed) > 0

	copies, removals, err := planSkills(app.Skills, skills, old.SkillFiles, next.SkillFiles, &res, dry)
	if err != nil || dry {
		return res, err
	}

	// Record first: after a crash, dxai must still know what may be its own.
	claimed := next
	claimed.Servers, claimed.SkillFiles = merge(old.Servers, next.Servers), merge(old.SkillFiles, next.SkillFiles)
	if had || fileChanged || len(copies) > 0 {
		if err := s.save(app.ID, &claimed); err != nil {
			return res, err
		}
	}
	if fileChanged {
		if !missing {
			if res.Backup, err = s.backup(app.ID, raw); err != nil {
				return res, fmt.Errorf("could not make a backup, so nothing was changed: %w", err)
			}
		}
		if err := writeList(mcp, raw, doc, list, next.CreatedFile); err != nil {
			return res, err
		}
	}
	for _, dir := range removals {
		if err := os.RemoveAll(dir); err != nil {
			return res, err
		}
	}
	for _, c := range copies {
		if err := c.run(); err != nil {
			return res, err
		}
	}
	if len(next.Servers)+len(next.SkillFiles) == 0 {
		if !had {
			return res, nil
		}
		// Never a link: that is the user's own, whatever it leads to.
		if info, err := os.Lstat(app.Skills); err == nil && info.IsDir() {
			os.Remove(app.Skills) // only succeeds when it is empty
		}
		return res, s.save(app.ID, nil)
	}
	return res, s.save(app.ID, &next)
}

// sameAddress finds an entry of the user's own for the same hosted server.
func sameAddress(list *object, mine marks, srv agent.Server) string {
	if srv.URL == "" {
		return ""
	}
	for _, name := range list.keys {
		var e struct{ URL, ServerURL string }
		if name == srv.Name || len(mine[name]) > 0 || json.Unmarshal(list.values[name], &e) != nil {
			continue
		}
		if e.URL == srv.URL || e.ServerURL == srv.URL {
			return name
		}
	}
	return ""
}

func writeList(path string, raw []byte, doc, list *object, created bool) error {
	if len(list.keys) == 0 && created {
		doc.remove("mcpServers")
		if len(doc.keys) == 0 {
			err := os.Remove(path)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
	} else {
		doc.set("mcpServers", list.bytes())
	}
	var b bytes.Buffer
	if err := json.Indent(&b, doc.bytes(), "", indent(raw)); err != nil {
		return err
	}
	b.WriteByte('\n')
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return fsx.WriteAtomic(path, b.Bytes(), mode)
}

const keepBackups = 5

func (s Store) backup(app string, raw []byte) (string, error) {
	path := filepath.Join(s.Backups, app+"-"+time.Now().UTC().Format("20060102T150405.000000000")+".json")
	if err := fsx.WriteAtomic(path, raw, 0o600); err != nil {
		return "", err
	}
	old, err := filepath.Glob(filepath.Join(s.Backups, app+"-*.json"))
	if err != nil {
		return "", err
	}
	slices.Sort(old)
	for len(old) > keepBackups {
		os.Remove(old[0])
		old = old[1:]
	}
	return path, nil
}

type copying struct{ from, to, digest string }

// planSkills decides which skill folders to copy and which to delete.
func planSkills(dir string, skills []agent.Skill, old, next marks, res *Result, dry bool) (copies []copying, removals []string, err error) {
	wanted := map[string]bool{}
	for _, sk := range skills {
		wanted[sk.Name] = true
		digest, err := fsx.HashTree(sk.Dir, false)
		if notYet := dry && errors.Is(err, fs.ErrNotExist); err != nil && !notYet {
			return nil, nil, fmt.Errorf("skill %s: %w", sk.Name, err)
		}
		to := filepath.Join(dir, sk.Name)
		state, now, err := look(to, old[sk.Name])
		if err != nil {
			return nil, nil, err
		}
		if state == other {
			res.Kept = append(res.Kept, "skill "+sk.Name+": your own copy stays as it is")
			continue
		}
		next[sk.Name] = []string{digest}
		if state == own && now == digest {
			continue
		}
		if state == own {
			res.Updated = append(res.Updated, "skill "+sk.Name)
		} else {
			res.Added = append(res.Added, "skill "+sk.Name)
		}
		copies = append(copies, copying{sk.Dir, to, digest})
	}
	for _, name := range sorted(old) {
		if wanted[name] {
			continue
		}
		to := filepath.Join(dir, name)
		switch state, _, err := look(to, old[name]); {
		case err != nil:
			return nil, nil, err
		case state == other:
			res.Kept = append(res.Kept, "skill "+name+": you changed it, so it stays")
		case state == own:
			res.Removed = append(res.Removed, "skill "+name)
			removals = append(removals, to)
		}
	}
	return copies, removals, nil
}

type state int

const (
	absent state = iota
	own          // exactly what dxai put there
	other        // the user's, or changed by the user
)

func look(dir string, mine []string) (state, string, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return absent, "", nil
	}
	if err != nil {
		return other, "", err
	}
	if !info.IsDir() || len(mine) == 0 {
		return other, "", nil
	}
	now, err := fsx.HashTree(dir, false)
	if errors.Is(err, fsx.ErrSpecialFile) || err == nil && !slices.Contains(mine, now) {
		return other, "", nil
	}
	return own, now, err
}

// run copies next to the target first, so the app never sees half a skill.
func (c copying) run() error {
	if err := os.MkdirAll(filepath.Dir(c.to), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(c.to), ".dxai-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	fresh := filepath.Join(tmp, "skill")
	if err := os.CopyFS(fresh, os.DirFS(c.from)); err != nil {
		return err
	}
	if got, err := fsx.HashTree(fresh, false); err != nil || got != c.digest {
		return fmt.Errorf("%s changed while it was being copied", c.from)
	}
	if err := os.Rename(c.to, filepath.Join(tmp, "old")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(fresh, c.to)
}

func merge(a, b marks) marks {
	out := marks{}
	for _, m := range []marks{a, b} {
		for k, v := range m {
			for _, f := range v {
				if !out.has(k, f) {
					out[k] = append(out[k], f)
				}
			}
		}
	}
	return out
}

func sorted(m marks) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
