// Package dirs decides where dxai keeps its files.
package dirs

import (
	"os"
	"path/filepath"
	"runtime"
)

// Dirs holds the four folders dxai writes to.
type Dirs struct {
	Config string // the user's own dxai.toml and dxai.lock
	Data   string // verified skills and servers
	State  string // which projects are trusted
	Cache  string // generated session files, safe to delete
}

// Default returns the folders for this user. DXAI_HOME puts all four under one
// folder, which keeps tests and trial runs away from the real ones.
func Default() (Dirs, error) {
	if root := os.Getenv("DXAI_HOME"); root != "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return Dirs{}, err
		}
		return Dirs{
			Config: filepath.Join(abs, "config"),
			Data:   filepath.Join(abs, "data"),
			State:  filepath.Join(abs, "state"),
			Cache:  filepath.Join(abs, "cache"),
		}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, err
	}
	if runtime.GOOS == "windows" {
		local := envOr("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
		roaming := envOr("APPDATA", filepath.Join(home, "AppData", "Roaming"))
		return Dirs{
			Config: filepath.Join(roaming, "dxai"),
			Data:   filepath.Join(local, "dxai", "data"),
			State:  filepath.Join(local, "dxai", "state"),
			Cache:  filepath.Join(local, "dxai", "cache"),
		}, nil
	}
	return Dirs{
		Config: filepath.Join(envOr("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "dxai"),
		Data:   filepath.Join(envOr("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), "dxai"),
		State:  filepath.Join(envOr("XDG_STATE_HOME", filepath.Join(home, ".local", "state")), "dxai"),
		Cache:  filepath.Join(envOr("XDG_CACHE_HOME", filepath.Join(home, ".cache")), "dxai"),
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); filepath.IsAbs(v) {
		return v
	}
	return fallback
}
