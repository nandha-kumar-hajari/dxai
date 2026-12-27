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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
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
	"sync"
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

// source is one repository. Patterns name folders, with "*" for one level.
type source struct {
	Repo     string   `json:"repo"`
	Evidence string   `json:"evidence"` // the publisher's own page that links to the repo
	Skills   []string `json:"skills"`
	Plugins  []string `json:"plugins"`
	// Prefix puts the publisher's name before names that say too little alone.
	Prefix bool `json:"prefix"`
}

type sources struct {
	Publishers []struct {
		catalog.Publisher
		Sources []source `json:"sources"`
	} `json:"publishers"`
	Servers []catalog.Server `json:"servers"`
}

func main() {
	accept := flag.String("accept", "", "comma-separated held items a person has read and accepts")
	recheck := flag.Bool("recheck", false, "run the checks again on items that did not change")
	flag.Parse()
	b := builder{ctx: context.Background(), accepted: strings.Split(*accept, ","), recheck: *recheck}
	if err := b.run(); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

type builder struct {
	ctx      context.Context
	accepted []string
	recheck  bool
	previous *catalog.Catalog
	seen     seenList
	mu       sync.Mutex // guards seen
}

// result is what one repository gave, in a fixed order.
type result struct {
	skills  []catalog.Skill
	plugins []catalog.Plugin
	log     strings.Builder
	err     error
}

func (b *builder) run() error {
	raw, err := os.ReadFile("tools/catalog/sources.json")
	if err != nil {
		return err
	}
	var src sources
	if err := json.Unmarshal(raw, &src); err != nil {
		return err
	}
	if b.previous, err = catalog.Load(); err != nil {
		b.previous = &catalog.Catalog{}
	}
	if b.seen, err = readSeen(); err != nil {
		return err
	}
	var results []*result
	var wg sync.WaitGroup
	for _, p := range src.Publishers {
		for _, from := range p.Sources {
			r := &result{}
			results = append(results, r)
			wg.Add(1)
			go func() {
				defer wg.Done()
				var broken *url.Error
				for try := 1; ; try++ { // a dropped connection is not news
					*r = result{}
					b.read(p.ID, from, r)
					if try == 3 || !errors.As(r.err, &broken) {
						return
					}
					time.Sleep(time.Duration(try) * 2 * time.Second)
				}
			}()
		}
	}
	wg.Wait()

	out := catalog.Catalog{Version: 1}
	for _, p := range src.Publishers {
		out.Publishers = append(out.Publishers, p.Publisher)
	}
	failed := 0
	taken := map[string]bool{}
	for _, r := range results {
		fmt.Print(r.log.String())
		if r.err != nil {
			fmt.Printf("failed  %v\n", r.err)
			failed++
		}
		for _, sk := range r.skills {
			// Two publishers can use one name; the later one gets a prefix.
			if taken[sk.ID] {
				sk.ID = sk.Publisher + "-" + sk.ID
			}
			if taken[sk.ID] {
				return fmt.Errorf("two skills are called %s", sk.ID)
			}
			taken[sk.ID] = true
			out.Skills = append(out.Skills, sk)
		}
	}
	for _, r := range results {
		for _, p := range r.plugins {
			if taken[p.ID] {
				return fmt.Errorf("%s is both a skill and a plugin", p.ID)
			}
			taken[p.ID] = true
			out.Plugins = append(out.Plugins, p)
		}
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
	if err := fsx.WriteAtomic(filepath.Join(dataDir, "catalog.json"), append(enc, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("\n%d skills, %d plugins, %d servers\n", len(out.Skills), len(out.Plugins), len(out.Servers))
	if err := b.seen.save(); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%d sources failed and kept their previous versions", failed)
	}
	return nil
}

// keep returns what the last catalogue had from a repository, so a failed
// download never empties it.
func (b *builder) keep(repo string, r *result) {
	for _, sk := range b.previous.Skills {
		if sk.Repo == repo {
			r.skills = append(r.skills, sk)
		}
	}
	for _, p := range b.previous.Plugins {
		if p.Repo == repo {
			r.plugins = append(r.plugins, p)
		}
	}
}

func (b *builder) read(publisher string, from source, r *result) {
	fail := func(err error) {
		r.err = fmt.Errorf("%s: %w", from.Repo, err)
		r.skills, r.plugins = nil, nil
		b.keep(from.Repo, r)
	}
	if err := proven(b.ctx, from); err != nil {
		fail(err)
		return
	}
	commit, err := b.pick(from.Repo)
	if err != nil {
		fail(err)
		return
	}
	body, err := store.GitHub(b.ctx, from.Repo, commit)
	if err != nil {
		fail(err)
		return
	}
	archive, err := io.ReadAll(body)
	body.Close()
	if err != nil {
		fail(err)
		return
	}
	names, err := fileNames(archive)
	if err != nil {
		fail(err)
		return
	}
	licensed := hasLicence(names)
	base := catalog.Skill{Publisher: publisher, Repo: from.Repo, Commit: commit}
	if from.Prefix {
		base.ID = publisher + "-"
	}
	for _, folder := range match(names, from.Skills, "SKILL.md") {
		if sk, _, ok := b.item(archive, base, folder, licensed, false, r); ok {
			r.skills = append(r.skills, sk)
		}
	}
	for _, folder := range match(names, from.Plugins, ".claude-plugin/plugin.json") {
		sk, files, ok := b.item(archive, base, folder, licensed, true, r)
		if !ok {
			continue
		}
		p := catalog.Plugin{Skill: sk}
		if files != nil {
			if p, err = describe(sk, files); err != nil {
				fmt.Fprintf(&r.log, "reject  %s: %v\n", sk.ID, err)
				continue
			}
		} else if old, ok := b.previous.Plugin(sk.ID); ok {
			p = old
		}
		r.plugins = append(r.plugins, p)
	}
}

// item checks one folder. files is nil when the previous version is kept.
func (b *builder) item(archive []byte, sk catalog.Skill, folder string, licensed, plugin bool, r *result) (catalog.Skill, map[string][]byte, bool) {
	id := sk.ID + strings.ToLower(path.Base(folder))
	old, had := b.old(sk.Repo, folder, plugin)
	log := func(f check.Finding) { fmt.Fprintf(&r.log, "%-7s %s: %s\n", f.Severity, id, f) }
	trees, err := store.Extract(bytes.NewReader(archive), []string{folder})
	if err != nil {
		log(check.Finding{Severity: check.Reject, Path: folder, Reason: err.Error()})
		return old, nil, had
	}
	files := trees[folder]
	sk.ID, sk.Path, sk.Digest, sk.Files, sk.Scripts = id, folder, fsx.HashFiles(files), len(files), check.Scripts(files)
	if had && old.Digest == sk.Digest && !b.recheck {
		return old, nil, true // unchanged: keep the version people already have
	}
	findings := check.Files(files)
	if !setup.ValidName(id) {
		findings = append(findings, check.Finding{Severity: check.Reject, Path: folder, Reason: "has an unusable name"})
	}
	if !licensed && !hasLicence(slices.Collect(maps.Keys(files))) {
		findings = append(findings, check.Finding{Severity: check.Reject, Path: folder, Reason: "has no licence file"})
	}
	if had && len(sk.Scripts) > len(old.Scripts) {
		findings = append(findings, check.Finding{Severity: check.Hold, Path: folder, Reason: "adds scripts"})
	}
	if !plugin {
		sk.Description = description(files["SKILL.md"])
		if sk.Description == "" {
			findings = append(findings, check.Finding{Severity: check.Reject, Path: folder, Reason: "has no description"})
		}
	}
	for _, f := range findings {
		log(f)
	}
	if check.Rejected(findings) || len(findings) > 0 && !slices.Contains(b.accepted, id) {
		// Never keep a version that the checks now rule out.
		return old, nil, had && old.Digest != sk.Digest
	}
	return sk, files, true
}

func (b *builder) old(repo, folder string, plugin bool) (catalog.Skill, bool) {
	if plugin {
		for _, p := range b.previous.Plugins {
			if p.Repo == repo && p.Path == folder {
				return p.Skill, true
			}
		}
		return catalog.Skill{}, false
	}
	for _, sk := range b.previous.Skills {
		if sk.Repo == repo && sk.Path == folder {
			return sk, true
		}
	}
	return catalog.Skill{}, false
}

// describe lists what a plugin holds. Parts in unusual places are refused,
// because dxai could not promise to leave them out.
func describe(sk catalog.Skill, files map[string][]byte) (catalog.Plugin, error) {
	p := catalog.Plugin{Skill: sk}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(files[".claude-plugin/plugin.json"], &manifest); err != nil {
		return p, fmt.Errorf("plugin.json: %w", err)
	}
	known := []string{"$schema", "name", "version", "description", "author", "homepage", "repository", "license", "keywords", "displayName", "category", "tags"}
	for key := range manifest {
		if !slices.Contains(known, key) {
			return p, fmt.Errorf("plugin.json sets %q, which dxai does not read", key)
		}
	}
	var text string
	if err := json.Unmarshal(manifest["description"], &text); err != nil {
		return p, fmt.Errorf("plugin.json: %w", err)
	}
	p.Description = firstSentence(text)
	for name := range files {
		if parts := strings.Split(name, "/"); len(parts) == 3 && parts[0] == "skills" && parts[2] == "SKILL.md" {
			p.Skills = append(p.Skills, parts[1])
		}
	}
	slices.Sort(p.Skills)
	if raw := files["hooks/hooks.json"]; raw != nil {
		var err error
		if p.Hooks, err = hookCommands(raw); err != nil {
			return p, fmt.Errorf("hooks.json: %w", err)
		}
	}
	if raw := files[".mcp.json"]; raw != nil {
		var f struct {
			Servers map[string]struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			return p, fmt.Errorf(".mcp.json: %w", err)
		}
		for _, name := range slices.Sorted(maps.Keys(f.Servers)) {
			srv := f.Servers[name]
			id := strings.ToLower(name)
			if strings.HasPrefix(srv.URL, "https://") && len(srv.Headers) == 0 && setup.ValidName(id) {
				p.Servers = append(p.Servers, catalog.Server{ID: id, Publisher: sk.Publisher, Description: "From the plugin " + sk.ID, URL: srv.URL})
			} else {
				p.Skipped = append(p.Skipped, "the server "+name+", which starts a program or needs a key")
			}
		}
	}
	for file, what := range map[string]string{".lsp.json": "a language server", "monitors/monitors.json": "background monitors", "settings.json": "settings"} {
		if files[file] != nil {
			p.Skipped = append(p.Skipped, what)
		}
	}
	slices.Sort(p.Skipped)
	return p, nil
}

func hookCommands(raw []byte) ([]string, error) {
	var f struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	var out []string
	for _, event := range slices.Sorted(maps.Keys(f.Hooks)) {
		for _, group := range f.Hooks[event] {
			for _, h := range group.Hooks {
				line := event + ": " + h.Command
				if h.Command == "" {
					line = event + ": a hook of type " + h.Type
				}
				if !slices.Contains(out, line) {
					out = append(out, line)
				}
			}
		}
	}
	return out, nil
}

// proven checks that the publisher's own page still links to the repository.
func proven(ctx context.Context, from source) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from.Evidence, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; link-check)")
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	page, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return err
	}
	text := strings.NewReplacer(`\u002F`, "/", `\u002f`, "/", `\/`, "/", "%2F", "/").Replace(string(page))
	link := regexp.MustCompile(`(?i)github\.com/` + regexp.QuoteMeta(from.Repo) + `([^A-Za-z0-9_-]|$)`)
	if res.StatusCode != http.StatusOK || !link.MatchString(text) {
		return fmt.Errorf("%s does not link to it (%s)", from.Evidence, res.Status)
	}
	return nil
}

func fileNames(archive []byte) ([]string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	var names []string
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		if _, name, ok := strings.Cut(h.Name, "/"); ok && h.Typeflag == tar.TypeReg {
			names = append(names, name)
		}
	}
}

// match finds folders that fit a pattern and hold the marker file.
func match(names, patterns []string, marker string) []string {
	var out []string
	for _, name := range names {
		folder, ok := strings.CutSuffix(name, "/"+marker)
		if !ok {
			continue
		}
		for _, pattern := range patterns {
			if fits, _ := path.Match(pattern, folder); fits && !slices.Contains(out, folder) {
				out = append(out, folder)
			}
		}
	}
	slices.Sort(out)
	return out
}

func hasLicence(names []string) bool {
	for _, p := range names {
		if strings.HasPrefix(strings.ToLower(p), "licen") {
			return true
		}
	}
	return false
}

var descriptionRE = regexp.MustCompile(`(?m)^description:[ \t]*(.*)((?:\n[ \t]+.*)*)`)

// description takes the first sentence of a skill's own description, which
// may continue on indented lines.
func description(md []byte) string {
	m := descriptionRE.FindStringSubmatch(strings.ReplaceAll(string(md), "\r\n", "\n"))
	if m == nil {
		return ""
	}
	first := strings.TrimSpace(m[1])
	if first == "|" || first == ">" || first == "|-" || first == ">-" {
		first = ""
	}
	return firstSentence(strings.Trim(strings.Join(strings.Fields(first+" "+m[2]), " "), `"'`))
}

func firstSentence(text string) string {
	text = strings.TrimSpace(text)
	if first, _, ok := strings.Cut(text, ". "); ok {
		text = first
	}
	if r := []rune(text); len(r) > 140 {
		text = strings.TrimSpace(string(r[:137])) + "..."
	}
	return strings.TrimSuffix(text, ".")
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
