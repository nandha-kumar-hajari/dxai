package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportCarriesOverWhatIsStillOffered(t *testing.T) {
	x := newTrial(t, "")
	if x.run([]string{"import"}); !strings.Contains(x.out.String(), "nothing from dxai 1.x") {
		t.Errorf("%s", x.out)
	}
	home, _ := os.UserHomeDir()
	os.MkdirAll(filepath.Join(home, ".dxai"), 0o755)
	manifest := `{"version":1,"mcp":{"cursor":{"linear":{},"memory":{}},"claude-code":{"linear":{},"neon":{}}},"skills":{"pdf":{"dirs":["/x"]},"better-auth":{}}}`
	if err := os.WriteFile(filepath.Join(home, ".dxai", "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	x.run([]string{"add", "linear"})
	x.run([]string{"remove", "linear"}) // back to not chosen
	for range 2 {
		if code := x.run([]string{"import"}); code != 0 {
			t.Fatalf("%s", x.err)
		}
	}
	s, _ := x.merged(true)
	if len(s.Skills) != 1 || len(s.Servers) != 3 { // context7, linear, neon
		t.Errorf("%+v", s)
	}
	if !strings.Contains(x.out.String(), "better-auth, memory") {
		t.Errorf("%s", x.out)
	}
}
