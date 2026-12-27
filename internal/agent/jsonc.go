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
	if err := json.Unmarshal(fsx.StripJSONC(raw), v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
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
