package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// Edit changes the skill, plugin and server lists of one dxai.toml, creating it when
// needed. Comments and everything else in the file stay as they are.
func Edit(path string, change func(f *File)) (changed bool, err error) {
	if path, err = fsx.Follow(path); err != nil {
		return false, err
	}
	raw, err := os.ReadFile(path)
	mode := os.FileMode(0o644)
	if errors.Is(err, fs.ErrNotExist) {
		raw = []byte("version = 1\n")
	} else if err != nil {
		return false, err
	} else if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	before, err := Parse(raw, path)
	if err != nil {
		return false, err
	}
	want := before
	want.Skills, want.Plugins, want.Servers = copyList(before.Skills), copyList(before.Plugins), copyList(before.Servers)
	change(&want)
	if sameFile(want, before) {
		return false, nil
	}
	text := string(raw)
	for _, e := range []struct {
		section, key string
		old, new     []string
	}{
		{"skills", "use", before.Skills.Use, want.Skills.Use},
		{"skills", "remove", before.Skills.Remove, want.Skills.Remove},
		{"plugins", "use", before.Plugins.Use, want.Plugins.Use},
		{"plugins", "remove", before.Plugins.Remove, want.Plugins.Remove},
		{"servers", "use", before.Servers.Use, want.Servers.Use},
		{"servers", "remove", before.Servers.Remove, want.Servers.Remove},
	} {
		if !slices.Equal(e.old, e.new) {
			text = setArray(text, e.section, e.key, e.new)
		}
	}
	// The text edit is only trusted when reading it back gives what we meant.
	got, err := Parse([]byte(text), path)
	if err != nil || !sameFile(got, want) {
		return false, fmt.Errorf("%s is written in a way dxai cannot edit safely; please change it by hand", path)
	}
	return true, fsx.WriteAtomic(path, []byte(text), mode)
}

func copyList(l List) List { return List{Use: slices.Clone(l.Use), Remove: slices.Clone(l.Remove)} }

func sameList(a, b List) bool { return slices.Equal(a.Use, b.Use) && slices.Equal(a.Remove, b.Remove) }

func sameFile(a, b File) bool {
	return a.Version == b.Version && sameList(a.Skills, b.Skills) && sameList(a.Plugins, b.Plugins) && sameList(a.Servers, b.Servers) &&
		a.Safety == b.Safety && reflect.DeepEqual(a.Agents, b.Agents)
}

func setArray(text, section, key string, values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = strconv.Quote(v)
	}
	line := key + " = [" + strings.Join(quoted, ", ") + "]"
	header := regexp.MustCompile(`(?m)^[ \t]*\[` + section + `\][^\n]*\n?`).FindStringIndex(text)
	if header == nil {
		return strings.TrimRight(text, "\n") + "\n\n[" + section + "]\n" + line + "\n"
	}
	body := text[header[1]:]
	end := len(body)
	if next := regexp.MustCompile(`(?m)^[ \t]*\[`).FindStringIndex(body); next != nil {
		end = next[0]
	}
	if at := regexp.MustCompile(`(?m)^[ \t]*` + key + `[ \t]*=[ \t]*\[[^\]]*\]`).FindStringIndex(body[:end]); at != nil {
		return text[:header[1]] + body[:at[0]] + line + body[at[1]:]
	}
	head := text[:header[1]]
	if !strings.HasSuffix(head, "\n") {
		head += "\n"
	}
	return head + line + "\n" + body
}
