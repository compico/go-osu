package replaycheck

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestZipAndCopy(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(filepath.Join(src, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a", "x.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(tmp, "copy.txt")
	if err := copyFile(filepath.Join(src, "a", "x.txt"), dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hello" {
		t.Errorf("copy: %q", b)
	}
	zp := filepath.Join(tmp, "out.zip")
	if err := Zip(src, zp); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(zp)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 1 || r.File[0].Name != "a/x.txt" {
		t.Errorf("zip: %+v", r.File)
	}
}
