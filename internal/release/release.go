// Package release finds, checks and installs new versions of dxai. Nothing is
// installed unless it was signed with a key built into this copy.
package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// Repo is where releases are published.
const Repo = "nandha-kumar-hajari/dxai"

const (
	SumsFile = "SHA256SUMS"
	SigFile  = "SHA256SUMS.sig"
	maxSums  = 64 << 10
	maxFile  = 100 << 20
)

//go:embed keys.txt
var keysFile string

// Keys returns the public keys built into this copy.
func Keys() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, line := range strings.Split(keysFile, "\n") {
		line = strings.TrimSpace(line)
		if raw, err := base64.StdEncoding.DecodeString(line); err == nil && len(raw) == ed25519.PublicKeySize {
			out = append(out, raw)
		}
	}
	return out
}

// ArchiveName is the file for one system. The version is part of the name, so
// the signature covers it and an old release cannot pose as a new one.
func ArchiveName(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return "dxai_" + version + "_" + goos + "_" + goarch + ext
}

// Release is one signed release.
type Release struct {
	Version string
	sums    map[string]string // file name to SHA-256
}

var (
	line        = regexp.MustCompile(`^([0-9a-f]{64})  ([A-Za-z0-9._-]+)$`)
	archiveName = regexp.MustCompile(`^dxai_([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9a-z.]+)?)_[a-z0-9]+_[a-z0-9]+\.(?:tar\.gz|zip)$`)
)

// Open checks the signature and reads the list of files.
func Open(sums, sig []byte, keys []ed25519.PublicKey) (Release, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	good := false
	for _, k := range keys {
		good = good || err == nil && ed25519.Verify(k, sums, raw)
	}
	if !good {
		return Release{}, errors.New("the release is not signed with dxai's key")
	}
	r := Release{sums: map[string]string{}}
	for _, l := range strings.Split(strings.TrimSuffix(string(sums), "\n"), "\n") {
		m := line.FindStringSubmatch(l)
		if m == nil {
			return Release{}, fmt.Errorf("the release's file list has a line that makes no sense: %q", l)
		}
		r.sums[m[2]] = m[1]
		if a := archiveName.FindStringSubmatch(m[2]); a != nil {
			if r.Version != "" && r.Version != a[1] {
				return Release{}, errors.New("the release mixes two versions")
			}
			r.Version = a[1]
		}
	}
	if r.Version == "" {
		return Release{}, errors.New("the release has no programs in it")
	}
	return r, nil
}

// Newer reports whether version a comes after b. Anything that is not a plain
// release number, such as "dev", is never compared.
func Newer(a, b string) bool {
	pa, preA, okA := split(a)
	pb, preB, okB := split(b)
	if !okA || !okB {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return preB != "" && preA == "" // 2.0.0 comes after 2.0.0-beta.1
}

func split(v string) (n [3]int, pre string, ok bool) {
	core, pre, _ := strings.Cut(v, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return n, "", false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, "", false
		}
		n[i] = x
	}
	return n, pre, true
}

// Source is a place that serves releases.
type Source struct {
	Base string // ends without a slash
	Keys []ed25519.PublicKey
}

// base can be set while building, for a rehearsal against a local server. The
// signature is needed either way.
var base = "https://github.com/" + Repo + "/releases/latest/download"

// GitHub serves the newest published release.
func GitHub() Source {
	return Source{Base: base, Keys: Keys()}
}

// Latest reads and checks the newest release.
func (s Source) Latest(ctx context.Context) (Release, error) {
	if len(s.Keys) == 0 {
		return Release{}, errors.New("this copy of dxai has no key to check updates with")
	}
	sums, err := s.get(ctx, SumsFile, maxSums)
	if err != nil {
		return Release{}, err
	}
	sig, err := s.get(ctx, SigFile, maxSums)
	if err != nil {
		return Release{}, err
	}
	return Open(sums, sig, s.Keys)
}

func (s Source) get(ctx context.Context, name string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", name, res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(raw)) > limit {
		err = fmt.Errorf("%s is too large", name)
	}
	return raw, err
}

// Install downloads r for this system, checks it, and puts it in place of the
// program at self.
func (s Source) Install(ctx context.Context, r Release, self string) error {
	name := ArchiveName(r.Version, runtime.GOOS, runtime.GOARCH)
	want := r.sums[name]
	if want == "" {
		return fmt.Errorf("dxai %s has no program for %s on %s", r.Version, runtime.GOOS, runtime.GOARCH)
	}
	raw, err := s.get(ctx, name, maxFile)
	if err != nil {
		return err
	}
	if fsx.Hash(raw) != want {
		return fmt.Errorf("%s is not the file that was signed", name)
	}
	program, err := unpack(name, raw)
	if err != nil {
		return err
	}
	return replace(self, program)
}

// ProgramName is the program's file name inside an archive.
func ProgramName(goos string) string {
	if goos == "windows" {
		return "dxai.exe"
	}
	return "dxai"
}

func unpack(name string, raw []byte) ([]byte, error) {
	want := ProgramName(runtime.GOOS)
	if strings.HasSuffix(name, ".zip") {
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, err
		}
		f, err := z.Open(want)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, maxFile))
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	t := tar.NewReader(gz)
	for {
		h, err := t.Next()
		if err != nil {
			return nil, fmt.Errorf("%s has no %s in it: %w", name, want, err)
		}
		if h.Name == want && h.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(t, maxFile))
		}
	}
}

// replace swaps the program. The old one is moved aside first, because Windows
// does not let anyone overwrite a program that is running.
func replace(self string, program []byte) error {
	self, err := filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	fresh, old := self+".new", self+".old"
	if err := fsx.WriteAtomic(fresh, program, 0o755); err != nil {
		return fmt.Errorf("cannot write next to %s: %w", self, err)
	}
	defer os.Remove(fresh)
	if runtime.GOOS != "windows" {
		return os.Rename(fresh, self)
	}
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		return err
	}
	if err := os.Rename(fresh, self); err != nil {
		return errors.Join(err, os.Rename(old, self))
	}
	return nil
}

// Manager names the command that updates dxai when a package manager put it
// there, or returns "".
func Manager(self string) string {
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	p := filepath.ToSlash(self)
	switch {
	case strings.Contains(p, "/Cellar/"):
		return "brew upgrade dxai"
	case strings.Contains(p, "/scoop/"):
		return "scoop update dxai"
	case strings.HasPrefix(p, "/nix/"):
		return "your Nix configuration"
	}
	return ""
}

// Seen remembers the newest version the last check found.
type Seen struct {
	Version string    `json:"version"`
	Checked time.Time `json:"checked"`
}
