package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/release"
)

// justUpdated tells the new version that it was started by the old one.
const justUpdated = "DXAI_JUST_UPDATED"

// updateSelf installs a newer dxai when there is one. The new version then
// carries on with the update, as it brings a newer catalogue.
func (a *app) updateSelf() (code int, handedOver bool) {
	if os.Getenv(justUpdated) != "" {
		return 0, false
	}
	if Version == "dev" {
		a.say("this is a test build, so it does not update itself")
		return 0, false
	}
	ctx, stop := interruptible()
	defer stop()
	latest, err := a.releases.Latest(ctx)
	if err != nil {
		return a.fail("could not look for a newer dxai: %v", err), false
	}
	a.remember(latest.Version)
	if !release.Newer(latest.Version, Version) {
		return 0, false
	}
	if how := release.Manager(a.self); how != "" {
		a.say("dxai %s is available. Get it with: %s", latest.Version, how)
		return 0, false
	}
	a.say("updating dxai from %s to %s. What changed: https://github.com/%s/releases/tag/v%s", Version, latest.Version, release.Repo, latest.Version)
	if err := a.releases.Install(ctx, latest, a.self); err != nil {
		return a.fail("%v", err), false
	}
	return a.start(a.self, []string{"update"}, []string{justUpdated + "=1"}), true
}

func (a *app) seenPath() string { return filepath.Join(a.dirs.State, "latest.json") }

func (a *app) seen() (s release.Seen, err error) {
	raw, err := os.ReadFile(a.seenPath())
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(raw, &s)
}

func (a *app) remember(version string) error {
	raw, err := json.Marshal(release.Seen{Version: version, Checked: time.Now()})
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(a.seenPath(), raw, 0o600)
}

// noticeUpdate mentions a newer dxai that an earlier check found, and once a
// day starts the next check in the background. A launch never waits for it.
func (a *app) noticeUpdate() {
	if Version == "dev" || !a.interactive || os.Getenv("DXAI_NO_UPDATE_CHECK") != "" {
		return
	}
	s, err := a.seen()
	if err == nil && release.Newer(s.Version, Version) {
		a.say("dxai %s is available. Get it with: dxai update", s.Version)
	}
	if err == nil && time.Since(s.Checked) < 24*time.Hour {
		return
	}
	// Count a failed check too, so being offline does not mean one per launch.
	if a.remember(s.Version) == nil {
		// The helper starts the real check and ends at once. Otherwise the agent
		// that this process turns into would inherit a finished child.
		_ = exec.Command(a.self, "check-version", "start").Run()
	}
}

// checkVersion is the background check. It is silent: the next launch reports.
func (a *app) checkVersion(args []string) int {
	if len(args) == 1 && args[0] == "start" {
		if err := exec.Command(a.self, "check-version").Start(); err != nil {
			return 1
		}
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	latest, err := a.releases.Latest(ctx)
	if err != nil || a.remember(latest.Version) != nil {
		return 1
	}
	return 0
}
