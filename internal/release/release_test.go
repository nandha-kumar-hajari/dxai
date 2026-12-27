package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
)

func pack(t *testing.T, program string) []byte {
	var b bytes.Buffer
	if runtime.GOOS == "windows" {
		z := zip.NewWriter(&b)
		f, _ := z.Create("dxai.exe")
		f.Write([]byte(program))
		z.Close()
		return b.Bytes()
	}
	gz := gzip.NewWriter(&b)
	w := tar.NewWriter(gz)
	w.WriteHeader(&tar.Header{Name: "dxai", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))})
	w.Write([]byte(program))
	w.Close()
	gz.Close()
	return b.Bytes()
}

func TestOnlyTheSignedProgramIsInstalled(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	name := ArchiveName("2.1.0", runtime.GOOS, runtime.GOARCH)
	good := pack(t, "new program")
	for _, c := range []struct {
		what   string
		file   []byte
		sums   string
		key    ed25519.PublicKey
		passes bool
	}{
		{"the real release", good, "", public, true},
		{"a swapped program", pack(t, "evil program"), "", public, false},
		{"an edited list", good, fsx.Hash(good) + "  dxai_9.9.9_x_y.zip\n", public, false},
		{"a stranger's signature", good, "", other, false},
	} {
		sums := fsx.Hash(good) + "  " + name + "\n"
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(private, []byte(sums)))
		if c.sums != "" {
			sums = c.sums
		}
		files := map[string][]byte{"/" + SumsFile: []byte(sums), "/" + SigFile: []byte(sig), "/" + name: c.file}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(files[r.URL.Path]) }))
		self := filepath.Join(t.TempDir(), "dxai")
		os.WriteFile(self, []byte("old program"), 0o755)
		src := Source{Base: srv.URL, Keys: []ed25519.PublicKey{c.key}}
		r, err := src.Latest(context.Background())
		if err == nil {
			err = src.Install(context.Background(), r, self)
		}
		srv.Close()
		got, _ := os.ReadFile(self)
		if c.passes != (err == nil) || c.passes != (string(got) == "new program") || !c.passes && string(got) != "old program" {
			t.Errorf("%s: err %v, program is %q", c.what, err, got)
		}
	}
}

func TestNoKeyMeansNoUpdate(t *testing.T) {
	if _, err := (Source{Base: "http://127.0.0.1:1"}).Latest(context.Background()); err == nil {
		t.Error("accepted")
	}
	if _, err := Open([]byte("x"), nil, nil); err == nil {
		t.Error("accepted")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"2.0.1", "2.0.0", true}, {"2.10.0", "2.9.9", true}, {"2.0.0", "2.0.0", false}, {"1.9.9", "2.0.0", false},
		{"2.0.0", "2.0.0-beta.1", true}, {"2.0.0-beta.1", "2.0.0", false}, {"3.0.0", "dev", false}, {"x", "2.0.0", false},
	} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
}
