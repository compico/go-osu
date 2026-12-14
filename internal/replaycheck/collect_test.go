package replaycheck

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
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

func TestCollectBrokenReplay(t *testing.T) {
	tmp := t.TempDir()
	osr := filepath.Join(tmp, "abc-123.osr")
	osu := filepath.Join(tmp, "m.osu")
	if err := os.WriteFile(osr, []byte("not a replay"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(osu, []byte("osu file format v14"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := Collect(Options{Replay: osr, Map: osu}, filepath.Join(tmp, "out"), []string{"ERROR: x"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "check.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "ERROR:") {
		t.Errorf("check.txt: %s", b)
	}
	for _, n := range []string{"abc-123.osr", "m.osu"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Error(err)
		}
	}
}
