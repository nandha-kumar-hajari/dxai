package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func layer(name string, fromProject bool, text string, t *testing.T) Layer {
	t.Helper()
	f, err := Parse([]byte("version = 1\n"+text), name)
	if err != nil {
		t.Fatal(err)
	}
	return Layer{Name: name, File: f, FromProject: fromProject}
}

func TestProjectCanTightenSafetyButNotLoosenIt(t *testing.T) {
	relaxed, strict := "[safety]\nlevel = \"relaxed\"", "[safety]\nlevel = \"strict\""
	for _, c := range []struct{ project, user, want string }{
		{relaxed, "", "standard"}, {strict, "", "strict"}, {strict, relaxed, "strict"},
		{relaxed, strict, "strict"}, {"", relaxed, "relaxed"},
	} {
		got := Merge([]Layer{layer("project", true, c.project, t), layer("user", false, c.user, t)})
		if got.Safety != c.want {
			t.Errorf("project %q user %q: got %s, want %s", c.project, c.user, got.Safety, c.want)
		}
	}
}

func TestHigherLayerRemovesWhatALowerOneAdded(t *testing.T) {
	got := Merge([]Layer{layer("a", false, "[servers]\nuse=[\"x\",\"y\"]", t), layer("b", false, "[servers]\nremove=[\"x\"]\nuse=[\"z\"]", t)})
	if len(got.Servers) != 2 || got.Servers[0].Name != "y" || got.Servers[1] != (Item{"z", "b"}) {
		t.Errorf("got %v", got.Servers)
	}
}

func TestMistakesAreErrors(t *testing.T) {
	for _, text := range []string{"", "version = 2", "version = 1\nskils = 1", "version = 1\n[safety]\nlevel = \"off\"", "version = 1\n[skills]\nuse = [\"../x\"]"} {
		if _, err := Parse([]byte(text), "f"); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestEditKeepsCommentsAndOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	before := "# mine\nversion = 1\n\n[agents.claude]\nmodel = \"opus\" # best\n\n[skills] # some\n# keep\nuse = [\n  \"a\",\n]\n\n[safety]\nlevel = \"strict\"\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	add := func(f *File) {
		f.Skills.Use = []string{"a", "b"}
		f.Servers.Use = []string{"s"}
	}
	if changed, err := Edit(path, add); err != nil || !changed {
		t.Fatal(changed, err)
	}
	raw, _ := os.ReadFile(path)
	for _, want := range []string{"# mine", "# best", "# keep", `use = ["a", "b"]`, "[servers]\nuse = [\"s\"]", `level = "strict"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("lost %q in:\n%s", want, raw)
		}
	}
	if changed, err := Edit(path, add); err != nil || changed {
		t.Error("second edit was not a no-op", err)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Error("file mode changed")
	}
}

func TestEditRefusesWhatItCannotDoSafely(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	before := "version = 1\nskills = { use = [\"a\"] }\n"
	os.WriteFile(path, []byte(before), 0o600)
	if _, err := Edit(path, func(f *File) { f.Skills.Use = []string{"b"} }); err == nil {
		t.Error("expected an error")
	}
	if raw, _ := os.ReadFile(path); string(raw) != before {
		t.Error("file changed")
	}
}

func TestLinkedFileStaysLinked(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.toml"), filepath.Join(dir, "dxai.toml")
	if err := os.WriteFile(real, []byte("version = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	if _, err := Edit(link, func(f *File) { f.Skills.Use = []string{"pdf"} }); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(link)
	if raw, _ := os.ReadFile(real); info.Mode()&os.ModeSymlink == 0 || !strings.Contains(string(raw), "pdf") {
		t.Errorf("%v %s", info.Mode(), raw)
	}
}
