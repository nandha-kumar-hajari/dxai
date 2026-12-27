package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

const seenFile = "tools/catalog/seen.json"

// seenList records when this tool first saw each repository's newest commit.
// The waiting period counts from then: a commit carries whatever date its
// author chose, so its own date proves nothing.
type seenList map[string][]sighting

type sighting struct {
	Commit string    `json:"commit"`
	Seen   time.Time `json:"seen"`
}

func readSeen() (seenList, error) {
	raw, err := os.ReadFile(seenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return seenList{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := seenList{}
	return s, json.Unmarshal(raw, &s)
}

func (s seenList) save() error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(seenFile, append(raw, '\n'), 0o644)
}

// add notes the newest commit and returns the newest one old enough to use.
// Only that one and later ones are kept.
func (s seenList) add(repo, newest string, now time.Time) (string, bool) {
	list := s[repo]
	if len(list) == 0 || list[len(list)-1].Commit != newest {
		list = append(list, sighting{newest, now.UTC().Truncate(time.Second)})
	}
	ready := -1
	for i, e := range list {
		if now.Sub(e.Seen) >= waitDays*24*time.Hour {
			ready = i
		}
	}
	if ready > 0 {
		list, ready = list[ready:], 0
	}
	s[repo] = list
	if ready < 0 {
		return "", false
	}
	return list[ready].Commit, true
}

// pick chooses the commit to build from. Until a repository has been watched
// for the whole period, it stays on the version already in the catalogue. A
// repository that was just added has neither, so there the commit's own date
// is all there is.
func (b *builder) pick(repo string) (string, error) {
	newest, err := b.commit(repo, time.Time{})
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	ready, ok := b.seen.add(repo, newest, time.Now())
	b.mu.Unlock()
	if ok {
		return ready, nil
	}
	for _, sk := range b.previous.Skills {
		if sk.Repo == repo {
			return sk.Commit, nil
		}
	}
	for _, p := range b.previous.Plugins {
		if p.Repo == repo {
			return p.Commit, nil
		}
	}
	return b.commit(repo, time.Now().AddDate(0, 0, -waitDays))
}

// commit returns the newest commit on the main branch, before t if t is set.
func (b *builder) commit(repo string, t time.Time) (string, error) {
	address := "https://api.github.com/repos/" + repo + "/commits?per_page=1"
	if !t.IsZero() {
		address += "&until=" + url.QueryEscape(t.UTC().Format(time.RFC3339))
	}
	req, err := http.NewRequestWithContext(b.ctx, http.MethodGet, address, nil)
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
