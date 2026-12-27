// Command catalog builds internal/catalog/data from tools/catalog/sources.json.
//
// Every skill and package comes from the publisher's own repository or npm
// name, at a version that has been public for at least the waiting period, and
// goes through internal/check. Rejected items are left out; held items keep
// their previous version until a person passes them with -accept.
//
//	go run ./tools/catalog            build
//	go run ./tools/catalog -accept x  build, accepting the held item x
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/check"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/setup"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
)

const (
	waitDays = 7
	dataDir  = "internal/catalog/data"
)

type sources struct {
	Publishers []struct {
		catalog.Publisher
		Repo   string   `json:"repo"`
		Skills []string `json:"skills"`
	} `json:"publishers"`
	Servers []catalog.Server `json:"servers"`
}

func main() {
	accept := flag.String("accept", "", "comma-separated held items a person has read and accepts")
	flag.Parse()
	if err := run(strings.Split(*accept, ",")); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func run(accepted []string) error {
	raw, err := os.ReadFile("tools/catalog/sources.json")
	if err != nil {
		return err
	}
	var src sources
	if err := json.Unmarshal(raw, &src); err != nil {
		return err
	}
	previous, err := catalog.Load()
	if err != nil {
		previous = &catalog.Catalog{}
	}
	ctx := context.Background()
	cutoff := time.Now().AddDate(0, 0, -waitDays)
	out := catalog.Catalog{Version: 1}
	for _, p := range src.Publishers {
		out.Publishers = append(out.Publishers, p.Publisher)
		if p.Repo == "" {
			continue
		}
		skills, err := readSkills(ctx, p.ID, p.Repo, p.Skills, cutoff, previous, accepted)
		if err != nil {
			return fmt.Errorf("%s: %w", p.Repo, err)
		}
		out.Skills = append(out.Skills, skills...)
	}
	for _, s := range src.Servers {
		if s.NPM != nil {
			if err := lockNPM(&s); err != nil {
				return fmt.Errorf("%s: %w", s.ID, err)
			}
		} else if u, err := url.Parse(s.URL); err != nil || u.Scheme != "https" {
			return fmt.Errorf("%s: needs an https address", s.ID)
		}
		out.Servers = append(out.Servers, s)
	}
	enc, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(filepath.Join(dataDir, "catalog.json"), append(enc, '\n'), 0o644)
}

func readSkills(ctx context.Context, publisher, repo string, folders []string, cutoff time.Time, previous *catalog.Catalog, accepted []string) ([]catalog.Skill, error) {
	commit, err := commitBefore(ctx, repo, cutoff)
	if err != nil {
		return nil, err
	}
	body, err := store.GitHub(ctx, repo, commit)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	trees, err := store.Extract(body, folders)
	if err != nil {
		return nil, err
	}
	var out []catalog.Skill
	for _, folder := range folders {
		files := trees[folder]
		id := path.Base(folder)
		sk := catalog.Skill{ID: id, Publisher: publisher, Repo: repo, Path: folder, Commit: commit,
			Digest: fsx.HashFiles(files), Files: len(files), Scripts: check.Scripts(files)}
		old, had := previous.Skill(id)
		if had && old.Digest == sk.Digest {
			out = append(out, old) // unchanged: keep the version people already have
			continue
		}
		findings := check.Files(files)
		if !setup.ValidName(id) || files["SKILL.md"] == nil {
			findings = append(findings, check.Finding{Severity: check.Reject, Path: folder, Reason: "is not a skill"})
		}
		if !hasLicence(files) {
			findings = append(findings, check.Finding{Severity: check.Reject, Path: folder, Reason: "has no licence file"})
		}
		if had && len(sk.Scripts) > len(old.Scripts) {
			findings = append(findings, check.Finding{Severity: check.Hold, Path: folder, Reason: "adds scripts"})
		}
		for _, f := range findings {
			fmt.Printf("%-7s %s: %s\n", f.Severity, id, f)
		}
		switch {
		case check.Rejected(findings), len(findings) > 0 && !slices.Contains(accepted, id):
			if had {
				out = append(out, old)
			}
			continue
		}
		sk.Description = description(string(files["SKILL.md"]))
		out = append(out, sk)
		fmt.Printf("ok      %s: %d files, %d scripts\n", id, sk.Files, len(sk.Scripts))
	}
	return out, nil
}

func hasLicence(files map[string][]byte) bool {
	for p := range files {
		if strings.HasPrefix(strings.ToLower(p), "licen") {
			return true
		}
	}
	return false
}

var descriptionRE = regexp.MustCompile(`(?m)^description:\s*(.+)$`)

// description takes the first sentence of a skill's own description.
func description(md string) string {
	m := descriptionRE.FindStringSubmatch(md)
	if m == nil {
		return ""
	}
	text := strings.Trim(strings.TrimSpace(m[1]), `"'`)
	if first, _, ok := strings.Cut(text, ". "); ok {
		text = first
	}
	if r := []rune(text); len(r) > 140 {
		text = strings.TrimSpace(string(r[:137])) + "..."
	}
	return strings.TrimSuffix(text, ".")
}

func commitBefore(ctx context.Context, repo string, t time.Time) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+repo+"/commits?per_page=1&until="+url.QueryEscape(t.UTC().Format(time.RFC3339)), nil)
	if err != nil {
		return "", err
	}
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", res.Status)
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(res.Body).Decode(&commits); err != nil {
		return "", err
	}
	if len(commits) == 0 {
		return "", fmt.Errorf("no commit older than %d days", waitDays)
	}
	return commits[0].SHA, nil
}

// lockNPM resolves a server to an exact version and writes its full lockfile.
func lockNPM(s *catalog.Server) error {
	dir := filepath.Join(dataDir, "npm", s.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	manifest := fmt.Sprintf("{\n  \"name\": \"dxai-server-%s\",\n  \"version\": \"0.0.0\",\n  \"private\": true\n}\n", s.ID)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(manifest), 0o644); err != nil {
		return err
	}
	cmd := exec.Command("npm", "install", "--package-lock-only", "--ignore-scripts", "--save-exact",
		"--min-release-age="+strconv.Itoa(waitDays), "--no-audit", "--no-fund", s.NPM.Package+"@latest")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("npm: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	if err != nil {
		return err
	}
	var lock struct {
		Packages map[string]struct {
			Version          string          `json:"version"`
			Integrity        string          `json:"integrity"`
			Resolved         string          `json:"resolved"`
			HasInstallScript bool            `json:"hasInstallScript"`
			Bin              json.RawMessage `json:"bin"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return err
	}
	for name, p := range lock.Packages {
		if name == "" {
			continue
		}
		if p.Integrity == "" || !strings.HasPrefix(p.Resolved, "https://registry.npmjs.org/") {
			return fmt.Errorf("%s has no verifiable source", name)
		}
		if p.HasInstallScript {
			fmt.Printf("note    %s: %s has an install script, which dxai never runs\n", s.ID, name)
		}
	}
	main := lock.Packages["node_modules/"+s.NPM.Package]
	var bins map[string]string
	if err := json.Unmarshal(main.Bin, &bins); err != nil || len(bins) != 1 {
		return fmt.Errorf("expected exactly one program in %s", s.NPM.Package)
	}
	for _, entry := range bins {
		s.NPM.Entry = path.Clean(entry)
	}
	s.NPM.Version = main.Version
	fmt.Printf("ok      %s: %s, %d packages locked\n", s.ID, main.Version, len(lock.Packages)-1)
	return nil
}
