package store

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

const (
	maxArchive = 300 << 20
	maxFile    = 30 << 20
	maxFiles   = 2000
)

var (
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	commitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Fetcher downloads a repository at one commit. Tests replace it.
type Fetcher func(ctx context.Context, repo, commit string) (io.ReadCloser, error)

// GitHub downloads the archive GitHub serves for a commit.
func GitHub(ctx context.Context, repo, commit string) (io.ReadCloser, error) {
	if !repoRE.MatchString(repo) || !commitRE.MatchString(commit) {
		return nil, fmt.Errorf("not an exact GitHub version: %s@%s", repo, commit)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://codeload.github.com/"+repo+"/tar.gz/"+commit, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("GitHub answered %s for %s", res.Status, repo)
	}
	return res.Body, nil
}

// Extract reads the files under each wanted folder from a repository archive.
// The result is keyed by folder, then by path inside it.
func Extract(archive io.Reader, folders []string) (map[string]map[string][]byte, error) {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	out := make(map[string]map[string][]byte, len(folders))
	for _, f := range folders {
		out[f] = map[string][]byte{}
	}
	tr := tar.NewReader(io.LimitReader(gz, maxArchive))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		// Archives start with one "<repo>-<commit>/" folder.
		_, name, ok := strings.Cut(h.Name, "/")
		if !ok || h.Typeflag == tar.TypeDir {
			continue
		}
		for _, folder := range folders {
			rel, ok := strings.CutPrefix(name, folder+"/")
			if !ok {
				continue
			}
			if h.Typeflag != tar.TypeReg {
				return nil, fmt.Errorf("%s is a link or special file", name)
			}
			if rel == "" || path.Clean(rel) != rel || path.IsAbs(rel) || strings.HasPrefix(rel, "../") || strings.Contains(rel, `\`) {
				return nil, fmt.Errorf("unsafe file name %q", name)
			}
			if h.Size > maxFile || len(out[folder]) >= maxFiles {
				return nil, fmt.Errorf("%s is too large to be a skill", folder)
			}
			content, err := io.ReadAll(tr)
			if err != nil {
				return nil, err
			}
			out[folder][rel] = content
			break // a tar entry can only be read once
		}
	}
}
