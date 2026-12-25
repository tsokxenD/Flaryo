package updatebundle

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testPE() []byte {
	b := make([]byte, 256)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[60:], 64)
	copy(b[64:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[68:], 0x8664)
	return b
}
func makeFixture(t *testing.T, wrong string) (string, string, int64) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	m := Manifest{Version: "1.0.2"}
	for i, n := range Names {
		data := testPE()
		data[200] = byte(i)
		m.Files = append(m.Files, Entry{Name: n, Size: int64(len(data)), SHA256: Sum(data)})
		if wrong == "traversal" && i == 0 {
			n = "../" + n
		}
		if wrong == "duplicate" && i == 0 {
			n = Names[1]
		}
		f, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = f.Write(data)
	}
	if wrong == "manifest" {
		m.Version = "1.0.1a"
	}
	if wrong == "digest" {
		m.Files[0].SHA256 = Sum([]byte("bad"))
	}
	f, _ := z.Create("manifest.json")
	b, _ := json.Marshal(m)
	_, _ = f.Write(b)
	z.Close()
	data := buf.Bytes()
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	return p, Sum(data), int64(len(data))
}
func TestVerifyBundleAndRejectTampered(t *testing.T) {
	p, d, n := makeFixture(t, "")
	v, e := Verify(p, d, n, "1.0.2")
	if e != nil || len(v.Files) != 2 {
		t.Fatal(v, e)
	}
	for _, bad := range []string{"traversal", "duplicate", "manifest", "digest"} {
		p, d, n = makeFixture(t, bad)
		if _, e = Verify(p, d, n, "1.0.2"); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	p, d, n = makeFixture(t, "")
	if _, e = Verify(p, Sum([]byte("tampered")), n, "1.0.2"); e == nil {
		t.Fatal("accepted wrong outer digest")
	}
	if _, e = Verify(p, d, n+1, "1.0.2"); e == nil {
		t.Fatal("accepted wrong length")
	}
}
func TestTransactionRollbackPreservesSettings(t *testing.T) {
	dir := t.TempDir()
	newBundle := Bundle{Files: map[string][]byte{Names[0]: []byte("new-helper"), Names[1]: []byte("new-app")}}
	original := map[string]string{Names[0]: "old-helper", Names[1]: "old-app", "settings.json": "secret-user-settings", "profiles.dat": "existing-profiles", "uninstall.exe": "installer"}
	for k, v := range original {
		if e := os.WriteFile(filepath.Join(dir, k), []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	check := func(want map[string]string) {
		t.Helper()
		for k, v := range want {
			b, e := os.ReadFile(filepath.Join(dir, k))
			if e != nil || string(b) != v {
				t.Fatal(k, e)
			}
		}
	}
	stage, _ := os.MkdirTemp(dir, ".flaryo-update-")
	_, e := Apply(dir, stage, newBundle, func(src, dst string) error {
		if filepath.Base(src) == "new-"+Names[1] {
			return errors.New("test lock")
		}
		return os.Rename(src, dst)
	})
	if e == nil {
		t.Fatal("expected simulated lock")
	}
	check(original)
	stage, _ = os.MkdirTemp(dir, ".flaryo-update-")
	rb, e := Apply(dir, stage, newBundle, os.Rename)
	if e != nil {
		t.Fatal(e)
	}
	check(map[string]string{Names[0]: "new-helper", Names[1]: "new-app", "settings.json": "secret-user-settings", "profiles.dat": "existing-profiles", "uninstall.exe": "installer"})
	if e = rb(); e != nil {
		t.Fatal(e)
	}
	check(original)
}
func TestActualReleaseZip(t *testing.T) {
	p := os.Getenv("FLARYO_TEST_UPDATE_ZIP")
	if p == "" {
		t.Skip("set to packaged Windows update zip")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	v, e := Verify(p, Sum(b), int64(len(b)), "1.0.1a")
	if e != nil || len(v.Files) != 2 {
		t.Fatal(e)
	}
}
