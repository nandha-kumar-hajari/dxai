package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

func archive(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	for _, h := range entries {
		body := []byte("content of " + h.Name)
		h.Mode = 0o644
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(body))
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			w.Write(body)
		}
	}
	w.Close()
	gz.Close()
	return b.Bytes()
}

func testStore(t *testing.T, data []byte) *Store {
	return &Store{Root: t.TempDir(), Fetch: func(context.Context, string, string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}}
}

func skill() catalog.Skill {
	return catalog.Skill{ID: "demo", Repo: "a/b", Path: "skills/demo", Commit: "c",
		Digest: fsx.HashFiles(map[string][]byte{"SKILL.md": []byte("content of b-c/skills/demo/SKILL.md")})}
}

func TestSkillIsStoredAndAnyChangeIsNoticed(t *testing.T) {
	st, sk := testStore(t, archive(t, tar.Header{Name: "b-c/skills/demo/SKILL.md"}, tar.Header{Name: "b-c/other"})), skill()
	if _, err := st.VerifySkill(sk); !Missing(err) {
		t.Fatalf("want missing, got %v", err)
	}
	if failed := st.InstallSkills(context.Background(), []catalog.Skill{sk}); len(failed) > 0 {
		t.Fatal(failed)
	}
	dir, err := st.VerifySkill(sk)
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(dir, "extra.sh")
	os.WriteFile(extra, nil, 0o600)
	if _, err := st.VerifySkill(sk); !errors.Is(err, ErrAltered) {
		t.Errorf("added file: %v", err)
	}
	os.Remove(extra)
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("evil"), 0o600)
	if _, err := st.VerifySkill(sk); !errors.Is(err, ErrAltered) {
		t.Errorf("edited file: %v", err)
	}
	if failed := st.InstallSkills(context.Background(), []catalog.Skill{sk}); len(failed) > 0 {
		t.Fatal(failed)
	}
	if _, err := st.VerifySkill(sk); err != nil {
		t.Errorf("not repaired: %v", err)
	}
}

func TestDownloadThatDiffersFromTheCatalogueIsRefused(t *testing.T) {
	st, sk := testStore(t, archive(t, tar.Header{Name: "b-c/skills/demo/SKILL.md"}, tar.Header{Name: "b-c/skills/demo/more.md"})), skill()
	if failed := st.InstallSkills(context.Background(), []catalog.Skill{sk}); !errors.Is(failed["demo"], ErrAltered) {
		t.Errorf("got %v", failed)
	}
	if _, err := st.VerifySkill(sk); !Missing(err) {
		t.Errorf("something was stored: %v", err)
	}
}

func TestUnsafeArchivesAreRefused(t *testing.T) {
	for name, h := range map[string]tar.Header{
		"climbs out": {Name: "b-c/skills/demo/../../../../evil"},
		"link":       {Name: "b-c/skills/demo/l", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
	} {
		files, err := Extract(bytes.NewReader(archive(t, h)), []string{"skills/demo"})
		if err == nil && len(files["skills/demo"]) > 0 {
			t.Errorf("%s: accepted %v", name, files)
		}
	}
}

func TestTwoInstallsAtOnceDoNotDisturbEachOther(t *testing.T) {
	root, sk := t.TempDir(), skill()
	good := archive(t, tar.Header{Name: "b-c/skills/demo/SKILL.md"})
	done := make(chan error)
	for range 8 {
		go func() {
			st := testStore(t, good)
			st.Root = root
			for range 20 {
				if failed := st.InstallSkills(context.Background(), []catalog.Skill{sk}); len(failed) > 0 {
					done <- failed[sk.ID]
					return
				}
				if _, err := st.VerifySkill(sk); err != nil {
					done <- err
					return
				}
			}
			done <- nil
		}()
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
