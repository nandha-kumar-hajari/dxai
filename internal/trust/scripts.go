package trust

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// Keys whose text an agent runs as a command.
var commandKeys = []string{
	"command", "args", "bash", "powershell", "cmd",
	"apiKeyHelper", "awsAuthRefresh", "awsCredentialExport", "otelHeadersHelper",
}

// withScripts adds the project's files that an item's commands name, so that
// changing such a script asks again. Scripts started by those scripts are not
// followed.
func (s *scanner) withScripts(path, digest string) (string, []string) {
	var files []string
	if info, err := os.Stat(path); err != nil {
		return digest, nil
	} else if !info.IsDir() {
		files = []string{path}
	} else if entries, err := os.ReadDir(path); err == nil {
		for _, e := range entries {
			files = append(files, filepath.Join(path, e.Name()))
		}
	}
	found := map[string][]byte{}
	for _, f := range files {
		for _, command := range commandText(f) {
			for _, script := range s.named(command, path) {
				if data, err := os.ReadFile(script); err == nil {
					rel, _ := filepath.Rel(s.root, script)
					found[filepath.ToSlash(rel)] = data
				}
			}
		}
	}
	if len(found) == 0 {
		return digest, nil
	}
	var used []string
	for rel := range found {
		used = append(used, "uses the file: "+shorten(rel))
	}
	slices.Sort(used)
	return fsx.Hash([]byte(digest + fsx.HashFiles(found))), used
}

// commandText returns the commands in a JSON or TOML settings file.
func commandText(path string) []string {
	var v any
	switch filepath.Ext(path) {
	case ".json", ".jsonc":
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(fsx.StripJSONC(raw), &v) != nil {
			return nil
		}
	case ".toml":
		var m map[string]any
		if _, err := toml.DecodeFile(path, &m); err != nil {
			return nil
		}
		v = m
	default:
		return nil
	}
	var out []string
	var walk func(v any, isCommand bool)
	walk = func(v any, isCommand bool) {
		switch v := v.(type) {
		case string:
			if isCommand {
				out = append(out, v)
			}
		case []any:
			for _, e := range v {
				walk(e, isCommand)
			}
		case []map[string]any:
			for _, e := range v {
				walk(e, false)
			}
		case map[string]any:
			for k, e := range v {
				walk(e, slices.Contains(commandKeys, k))
			}
		}
	}
	walk(v, false)
	return out
}

// Ways to write the project's folder in a command.
var projectFolder = []string{
	"${CLAUDE_PROJECT_DIR}", "$CLAUDE_PROJECT_DIR", "%CLAUDE_PROJECT_DIR%",
	"${GEMINI_PROJECT_DIR}", "$GEMINI_PROJECT_DIR", "$(git rev-parse --show-toplevel)", "$(pwd)", "${PWD}", "$PWD",
}

// named finds the project's own files that a command mentions.
func (s *scanner) named(command, item string) []string {
	command = strings.NewReplacer(`"`, "", "'", "").Replace(command)
	for _, name := range projectFolder {
		command = strings.ReplaceAll(command, name, s.root)
	}
	words := strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune(" \t\n;|&()<>=`", r) })
	var out []string
	for _, w := range append(words, command) { // the whole text too: a path may have spaces
		for _, base := range []string{s.root, filepath.Dir(item), filepath.Dir(filepath.Dir(item))} {
			full := filepath.FromSlash(w)
			if !filepath.IsAbs(full) {
				full = filepath.Join(base, full)
			}
			info, err := os.Stat(full)
			if err != nil || !info.Mode().IsRegular() || info.Size() > 10<<20 || !fsx.Inside(s.root, full) || full == item {
				continue
			}
			if !slices.Contains(out, full) {
				out = append(out, full)
			}
		}
	}
	return out
}
