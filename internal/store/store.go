// Package store keeps exact, verified copies of skills and local servers.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// ErrAltered means a stored copy is not what it was when it was verified.
var ErrAltered = errors.New("does not match its verified copy")

// Store is a folder of verified copies.
type Store struct {
	Root  string
	Fetch Fetcher
}

func New(root string) *Store { return &Store{Root: root, Fetch: GitHub} }

// SkillDir is where a skill's verified copy lives.
func (s *Store) SkillDir(sk catalog.Skill) string {
	return filepath.Join(s.Root, "skills", sk.Digest, sk.ID)
}

// VerifySkill checks every file of a stored skill.
func (s *Store) VerifySkill(sk catalog.Skill) (string, error) {
	dir := s.SkillDir(sk)
	if _, err := os.Stat(dir); err != nil {
		return "", err
	}
	got, err := fsx.HashTree(dir, false)
	if err != nil {
		return "", fmt.Errorf("%s: %w", sk.ID, err)
	}
	if got != sk.Digest {
		return "", fmt.Errorf("%s: %w", sk.ID, ErrAltered)
	}
	return dir, nil
}

// InstallSkills downloads the given skills, one archive per repository
// version, and keeps only those whose fingerprint matches the catalogue.
// The returned map holds an error for each skill that failed.
func (s *Store) InstallSkills(ctx context.Context, skills []catalog.Skill) map[string]error {
	failed := map[string]error{}
	unlock, err := s.lock()
	if err != nil {
		for _, sk := range skills {
			failed[sk.ID] = err
		}
		return failed
	}
	defer unlock()
	groups := map[string][]catalog.Skill{}
	for _, sk := range skills {
		if _, err := s.VerifySkill(sk); err == nil {
			continue // another dxai was faster
		}
		key := sk.Repo + "@" + sk.Commit
		groups[key] = append(groups[key], sk)
	}
	for _, group := range groups {
		files, err := s.download(ctx, group)
		for _, sk := range group {
			if err != nil {
				failed[sk.ID] = err
				continue
			}
			if err := s.saveSkill(sk, files[sk.Path]); err != nil {
				failed[sk.ID] = err
			}
		}
	}
	return failed
}

func (s *Store) download(ctx context.Context, group []catalog.Skill) (map[string]map[string][]byte, error) {
	body, err := s.Fetch(ctx, group[0].Repo, group[0].Commit)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	folders := make([]string, len(group))
	for i, sk := range group {
		folders[i] = sk.Path
	}
	return Extract(body, folders)
}

func (s *Store) saveSkill(sk catalog.Skill, files map[string][]byte) error {
	if fsx.HashFiles(files) != sk.Digest {
		return fmt.Errorf("the download %w", ErrAltered)
	}
	return s.replace(s.SkillDir(sk), func(tmp string) error {
		for rel, content := range files {
			if err := fsx.WriteAtomic(filepath.Join(tmp, filepath.FromSlash(rel)), content, 0o600); err != nil {
				return err
			}
		}
		return nil
	})
}

// replace builds a folder beside dst, then moves it into place.
func (s *Store) replace(dst string, build func(tmp string) error) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := build(tmp); err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// npmRecord is written next to an installed server. The installed files differ
// by system, so their fingerprint is taken right after npm checked them.
type npmRecord struct {
	Tree string `json:"tree"`
}

func (s *Store) npmDir(lock []byte) string { return filepath.Join(s.Root, "npm", fsx.Hash(lock)) }

// VerifyNPM checks an installed server and returns the file node should run.
func (s *Store) VerifyNPM(srv catalog.Server) (string, error) {
	_, lock, err := catalog.NPMLock(srv.ID)
	if err != nil {
		return "", err
	}
	dir := s.npmDir(lock)
	raw, err := os.ReadFile(dir + ".json")
	if err != nil {
		return "", err
	}
	var rec npmRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return "", fmt.Errorf("%s: %w", srv.ID, ErrAltered)
	}
	got, err := fsx.HashTree(dir, true)
	if err != nil {
		return "", fmt.Errorf("%s: %w", srv.ID, err)
	}
	if got != rec.Tree {
		return "", fmt.Errorf("%s: %w", srv.ID, ErrAltered)
	}
	return filepath.Join(dir, "node_modules", filepath.FromSlash(srv.NPM.Package), filepath.FromSlash(srv.NPM.Entry)), nil
}

// InstallNPM installs a local server from its lockfile with install scripts
// off. npm refuses any package whose hash differs from the lockfile.
func (s *Store) InstallNPM(ctx context.Context, srv catalog.Server) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := s.VerifyNPM(srv); err == nil {
		return nil // another dxai was faster
	}
	manifest, lock, err := catalog.NPMLock(srv.ID)
	if err != nil {
		return err
	}
	npm, err := exec.LookPath("npm")
	if err != nil {
		return errors.New("needs Node.js, which is not installed: https://nodejs.org")
	}
	dir := s.npmDir(lock)
	var tree string
	err = s.replace(dir, func(tmp string) error {
		if err := os.WriteFile(filepath.Join(tmp, "package.json"), manifest, 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, "package-lock.json"), lock, 0o600); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, npm, "ci", "--ignore-scripts", "--omit=dev", "--no-audit", "--no-fund")
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("npm could not install it: %s", lastLine(out, err))
		}
		entry := filepath.Join(tmp, "node_modules", filepath.FromSlash(srv.NPM.Package), filepath.FromSlash(srv.NPM.Entry))
		if _, err := os.Stat(entry); err != nil {
			return err
		}
		tree, err = fsx.HashTree(tmp, true)
		return err
	})
	if err != nil {
		return err
	}
	raw, err := json.Marshal(npmRecord{Tree: tree})
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(dir+".json", raw, 0o600)
}

// lock keeps two dxai processes from replacing each other's downloads.
func (s *Store) lock() (func(), error) {
	return fsx.Lock(filepath.Join(s.Root, ".lock"), 3*time.Minute)
}

// Missing reports whether err means "not installed yet".
func Missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func lastLine(out []byte, err error) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, l := range lines {
		if strings.Contains(l, "npm error code") {
			return strings.TrimSpace(l)
		}
	}
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return err.Error()
}
