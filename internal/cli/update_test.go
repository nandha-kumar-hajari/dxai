package cli

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nandha-kumar-hajari/dxai/internal/release"
)

func TestNewVersionIsMentionedOnTheNextLaunch(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	sums := strings.Repeat("0", 64) + "  dxai_2.5.0_plan9_mips.tar.gz\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sig") {
			sums := ed25519.Sign(private, []byte(sums))
			w.Write([]byte(base64.StdEncoding.EncodeToString(sums)))
			return
		}
		w.Write([]byte(sums))
	}))
	defer srv.Close()
	Version = "2.0.0"
	defer func() { Version = "dev" }()

	x := newTrial(t, "y\n")
	x.releases = release.Source{Base: srv.URL, Keys: []ed25519.PublicKey{public}}
	if code := x.run([]string{"check-version"}); code != 0 || x.out.Len()+x.err.Len() > 0 {
		t.Fatalf("code %d, printed %s%s", code, x.out, x.err)
	}
	if code := x.run([]string{"fake"}); code != 7 || !strings.Contains(x.err.String(), "dxai 2.5.0 is available") {
		t.Errorf("code %d: %s", code, x.err)
	}
	// This release has no program for this system, so nothing may be replaced.
	if code := x.run([]string{"update"}); code == 0 || !strings.Contains(x.err.String(), "has no program for") {
		t.Errorf("code %d: %s", code, x.err)
	}
}

func TestTheRealProgramKnowsWhereItsReleasesAre(t *testing.T) {
	t.Setenv("DXAI_HOME", t.TempDir())
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.releases.Base, "https://github.com/"+release.Repo+"/") || a.applied.Path == "" || a.hooks.Path == "" || a.trust.Path == "" {
		t.Errorf("%+v", a)
	}
}
