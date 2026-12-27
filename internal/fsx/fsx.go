// Package fsx holds the few file operations the rest of dxai shares.
package fsx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WriteAtomic writes a file through a temporary sibling, so a crash never
// leaves half a file behind.
func WriteAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dxai-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Follow finds the real file behind a link, as people keep settings in a
// dotfiles folder. Replacing the link itself would cut that connection.
func Follow(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); err == nil {
			return "", fmt.Errorf("%s is a link to a file that does not exist", path)
		}
		return path, nil
	}
	return real, err
}

// Lock waits until no other dxai holds the lock file, then holds it.
func Lock(path string, wait time.Duration) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	for end := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		f, err := tryLock(path)
		if err != nil {
			return nil, err
		}
		if f != nil {
			return func() { f.Close() }, nil
		}
		if time.Now().After(end) {
			return nil, errors.New("another dxai is busy with this; try again in a moment")
		}
	}
}

// Hash returns the hex SHA-256 of data.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashFiles fingerprints a set of files by path and content. The same files
// give the same result on every system.
func HashFiles(files map[string][]byte) string {
	hashes := make(map[string]string, len(files))
	for p, data := range files {
		hashes[p] = Hash(data)
	}
	return combine(hashes)
}

func combine(hashes map[string]string) string {
	paths := make([]string, 0, len(hashes))
	for p := range hashes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		// %q keeps a newline in a file name from faking another entry.
		fmt.Fprintf(&b, "%q %s\n", p, hashes[p])
	}
	return Hash([]byte(b.String()))
}

// ErrSpecialFile is returned for a link, socket or device inside a tree.
var ErrSpecialFile = errors.New("contains a link or special file")

// HashTree fingerprints every file under root. Links are refused unless they
// stay inside root, where their target counts as their content.
func HashTree(root string, allowInnerLinks bool) (string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 && allowInnerLinks {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			full := filepath.Join(filepath.Dir(path), target)
			if filepath.IsAbs(target) || !Inside(root, full) {
				return fmt.Errorf("%s: %w", rel, ErrSpecialFile)
			}
			hashes[rel] = "link:" + Hash([]byte(filepath.ToSlash(target)))
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: %w", rel, ErrSpecialFile)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hashes[rel] = Hash(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	return combine(hashes), nil
}

// Inside reports whether path is root or lies under it.
func Inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
