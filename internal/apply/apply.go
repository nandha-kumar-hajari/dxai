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
	MCP         string            `json:"mcp"`
	Skills      string            `json:"skills"`
	Servers     map[string]string `json:"servers"` // name to fingerprint
	SkillFiles  map[string]string `json:"skillFiles"`
	CreatedFile bool              `json:"createdFile,omitempty"`
}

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
	records, err := s.Load()
	if err != nil {
		return res, err
	}
	old, had := records[app.ID]
	if had { // the places it was put into, even if they would differ today
		app.MCP, app.Skills = old.MCP, old.Skills
	}
	mcp, err := follow(app.MCP)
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
		MCP: app.MCP, Skills: app.Skills, Servers: map[string]string{}, SkillFiles: map[string]string{},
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
		mine := old.Servers[srv.Name]
		switch {
		case !exists:
			res.Added = append(res.Added, "server "+srv.Name)
		case mine == "" || fingerprint(now) != mine:
			res.Kept = append(res.Kept, "server "+srv.Name+": your own entry stays as it is")
			continue
		case fingerprint(entry) != mine:
			res.Updated = append(res.Updated, "server "+srv.Name)
		default:
			next.Servers[srv.Name] = mine
			continue
		}
		list.set(srv.Name, entry)
		next.Servers[srv.Name] = fingerprint(entry)
	}
	for _, name := range sorted(old.Servers) {
		now, exists := list.values[name]
		if wanted[name] || !exists {
			continue
		}
		if fingerprint(now) != old.Servers[name] {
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
		os.Remove(app.Skills) // only succeeds when it is empty
		return res, s.save(app.ID, nil)
	}
	return res, s.save(app.ID, &next)
}

// sameAddress finds an entry of the user's own for the same hosted server.
func sameAddress(list *object, mine map[string]string, srv agent.Server) string {
	if srv.URL == "" {
		return ""
	}
	for _, name := range list.keys {
		var e struct{ URL, ServerURL string }
		if name == srv.Name || mine[name] != "" || json.Unmarshal(list.values[name], &e) != nil {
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

// follow finds the real file behind a link, as people keep settings in a
// dotfiles folder. Replacing the link itself would cut that connection.
func follow(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); err == nil {
			return "", fmt.Errorf("%s is a link to a file that does not exist", path)
		}
		return path, nil
	}
	return real, err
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
func planSkills(dir string, skills []agent.Skill, old, next map[string]string, res *Result, dry bool) (copies []copying, removals []string, err error) {
	wanted := map[string]bool{}
	for _, sk := range skills {
		wanted[sk.Name] = true
		digest, err := fsx.HashTree(sk.Dir, false)
		if notYet := dry && errors.Is(err, fs.ErrNotExist); err != nil && !notYet {
			return nil, nil, fmt.Errorf("skill %s: %w", sk.Name, err)
		}
		to := filepath.Join(dir, sk.Name)
		state, err := look(to, old[sk.Name])
		switch {
		case err != nil:
			return nil, nil, err
		case state == other:
			res.Kept = append(res.Kept, "skill "+sk.Name+": your own copy stays as it is")
			continue
		case state == absent:
			res.Added = append(res.Added, "skill "+sk.Name)
		case digest != old[sk.Name]:
			res.Updated = append(res.Updated, "skill "+sk.Name)
		}
		next[sk.Name] = digest
		if state == absent || digest != old[sk.Name] {
			copies = append(copies, copying{sk.Dir, to, digest})
		}
	}
	for _, name := range sorted(old) {
		if wanted[name] {
			continue
		}
		to := filepath.Join(dir, name)
		switch state, err := look(to, old[name]); {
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

func look(dir, digest string) (state, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return absent, nil
	}
	if err != nil {
		return other, err
	}
	if !info.IsDir() || digest == "" {
		return other, nil
	}
	now, err := fsx.HashTree(dir, false)
	if errors.Is(err, fsx.ErrSpecialFile) || err == nil && now != digest {
		return other, nil
	}
	return own, err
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

func merge(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range []map[string]string{a, b} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func sorted(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
