package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// readJSONC reads JSON that may hold comments and trailing commas, as several
// agents allow. A missing file leaves v alone.
func readJSONC(path string, v any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(StripJSONC(raw), v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// StripJSONC blanks out comments and trailing commas, leaving strings alone.
func StripJSONC(raw []byte) []byte {
	out := append([]byte(nil), raw...)
	comma := -1 // a comma that nothing has followed yet
	for i := 0; i < len(out); i++ {
		switch c := out[i]; {
		case c == '"':
			comma = -1
			for i++; i < len(out) && out[i] != '"'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
		case c == '/' && i+1 < len(out) && out[i+1] == '/':
			for ; i < len(out) && out[i] != '\n'; i++ {
				out[i] = ' '
			}
		case c == '/' && i+1 < len(out) && out[i+1] == '*':
			for ; i < len(out) && !(out[i] == '*' && i+1 < len(out) && out[i+1] == '/'); i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			if i+1 < len(out) {
				out[i], out[i+1] = ' ', ' '
				i++
			}
		case c == ',':
			comma = i
		case c == '}' || c == ']':
			if comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
		case c != ' ' && c != '\t' && c != '\n' && c != '\r':
			comma = -1
		}
	}
	return out
}

// covers reports whether any of the folders is dir or holds it.
func covers(folders []string, dir string) bool {
	for _, f := range folders {
		if real, err := filepath.EvalSymlinks(f); err == nil {
			f = real
		}
		if filepath.IsAbs(f) && fsx.Inside(f, dir) {
			return true
		}
	}
	return false
}
