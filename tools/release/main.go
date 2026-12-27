// Command release builds and signs dxai's releases.
//
//	keygen            make a signing key: the public half goes into
//	                  internal/release/keys.txt, the private half to stdout
//	build VERSION DIR build every system's archive, and the Homebrew formula
//	sign DIR          write SHA256SUMS and its signature, using the private key
//	                  in DXAI_SIGNING_KEY
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/template"

	"golang.org/x/term"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/release"
)

const keysPath = "internal/release/keys.txt"

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "keygen":
		err = keygen()
	case len(args) == 3 && args[0] == "build":
		err = build(args[1], args[2])
	case len(args) == 2 && args[0] == "sign":
		err = sign(args[1], os.Getenv("DXAI_SIGNING_KEY"), release.Keys())
	default:
		err = errors.New("use: release keygen | build VERSION DIR | sign DIR")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func keygen() error {
	if term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("this prints the private key, so send it straight to GitHub:\n  go run ./tools/release keygen | gh secret set DXAI_SIGNING_KEY --env release")
	}
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(keysPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, base64.StdEncoding.EncodeToString(public)); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Print(base64.StdEncoding.EncodeToString(private.Seed()))
	fmt.Fprintln(os.Stderr, "Added the public key to "+keysPath+". Commit that file.")
	return nil
}

type target struct{ os, arch string }

var targets = []target{{"darwin", "arm64"}, {"darwin", "amd64"}, {"linux", "arm64"}, {"linux", "amd64"}, {"windows", "arm64"}, {"windows", "amd64"}}

var versionShape = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9a-z.]+)?$`)

func build(version, dir string) error {
	if !versionShape.MatchString(version) {
		return fmt.Errorf("%q is not a version such as 2.0.0", version)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	license, err := os.ReadFile("LICENSE")
	if err != nil {
		return err
	}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 2) // each build already uses several cores
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			errs[i] = buildOne(version, dir, t, license)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return formula(version, dir)
}

func buildOne(version, dir string, t target, license []byte) error {
	tmp, err := os.MkdirTemp("", "dxai-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := release.ProgramName(t.os)
	bin := filepath.Join(tmp, name)
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false",
		"-ldflags", "-s -w -buildid= -X github.com/nandha-kumar-hajari/dxai/internal/cli.Version="+version, "-o", bin, "./cmd/dxai")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.os, "GOARCH="+t.arch)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", t.os, t.arch, err)
	}
	program, err := os.ReadFile(bin)
	if err != nil {
		return err
	}
	archive := release.ArchiveName(version, t.os, t.arch)
	pack := packTar
	if strings.HasSuffix(archive, ".zip") {
		pack = packZip
	}
	raw, err := pack([]file{{name, 0o755, program}, {"LICENSE", 0o644, license}})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, archive), raw, 0o644)
}

type file struct {
	name string
	mode int64
	data []byte
}

// The archives carry no times or owners, so building the same code twice gives
// the same bytes.
func packTar(files []file) ([]byte, error) {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Typeflag: tar.TypeReg, Mode: f.mode, Size: int64(len(f.data)), Format: tar.FormatUSTAR}
		if err := w.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := errors.Join(w.Close(), gz.Close())
	return b.Bytes(), err
}

func packZip(files []file) ([]byte, error) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range files {
		out, err := w.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := out.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := w.Close()
	return b.Bytes(), err
}

var formulaText = template.Must(template.New("").Parse(`class Dxai < Formula
  desc "Start any coding agent with a safe, ready-made setup"
  homepage "https://dxai.dev"
  version "{{.Version}}"
  license "MIT"
{{range $os, $archs := .Files}}
  on_{{$os}} do
{{- range $arch, $f := $archs}}
    on_{{$arch}} do
      url "https://github.com/{{$.Repo}}/releases/download/v{{$.Version}}/{{$f.Name}}"
      sha256 "{{$f.Hash}}"
    end
{{- end}}
  end
{{end}}
  def install
    bin.install "dxai"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/dxai version")
  end
end
`))

func formula(version, dir string) error {
	type entry struct{ Name, Hash string }
	files := map[string]map[string]entry{"macos": {}, "linux": {}}
	for _, t := range targets {
		if t.os == "windows" {
			continue
		}
		name := release.ArchiveName(version, t.os, t.arch)
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		files[map[string]string{"darwin": "macos", "linux": "linux"}[t.os]][map[string]string{"arm64": "arm", "amd64": "intel"}[t.arch]] = entry{name, fsx.Hash(raw)}
	}
	var b bytes.Buffer
	if err := formulaText.Execute(&b, map[string]any{"Version": version, "Repo": release.Repo, "Files": files}); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "dxai.rb"), b.Bytes(), 0o644)
}

func sign(dir, key string, public []ed25519.PublicKey) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("DXAI_SIGNING_KEY is not set to a signing key")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var list strings.Builder
	for _, e := range entries { // already in name order
		if slices.Contains([]string{release.SumsFile, release.SigFile}, e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		fmt.Fprintf(&list, "%s  %s\n", fsx.Hash(raw), e.Name())
	}
	sums := []byte(list.String())
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), sums)) + "\n")
	// Check it the way users' copies will, so a wrong key stops here.
	r, err := release.Open(sums, sig, public)
	if err != nil {
		return fmt.Errorf("%w (is the public key in %s?)", err, keysPath)
	}
	if err := os.WriteFile(filepath.Join(dir, release.SumsFile), sums, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, release.SigFile), sig, 0o644); err != nil {
		return err
	}
	fmt.Println("signed dxai", r.Version)
	return nil
}
