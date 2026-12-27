package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

// Hooks remembers which plugins may run their hooks. An approval is for one
// exact version, so an update asks again.
type Hooks struct{ Path string }

func (h Hooks) load() (map[string]string, error) {
	raw, err := os.ReadFile(h.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", h.Path, err)
	}
	return m, nil
}

// Allowed reports whether this exact version was approved.
func (h Hooks) Allowed(plugin, digest string) (bool, error) {
	m, err := h.load()
	return err == nil && digest != "" && m[plugin] == digest, err
}

// Set approves one version, or forgets the plugin when digest is empty.
func (h Hooks) Set(plugin, digest string) error {
	unlock, err := fsx.Lock(h.Path+".lock", lockWait)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := h.load()
	if err != nil {
		return err
	}
	if digest == "" {
		delete(m, plugin)
	} else {
		m[plugin] = digest
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(h.Path, raw, 0o600)
}
