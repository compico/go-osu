package replaycheck

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func touch(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCandidates(t *testing.T) {
	dir := t.TempDir()
	// Only "good" has everything. "noosg" has no .osg, "nomap" is not in the
	// library, "nofile" is in the library but its .osu is gone.
	std := build(0, "", nil, nil)
	for _, n := range []string{"good", "noosg", "nomap", "nofile"} {
		touch(t, filepath.Join(dir, n+"-1.osr"), std)
		if n != "noosg" {
			touch(t, filepath.Join(dir, n+"-1.osg"), []byte{0})
		}
	}
	mapFile := filepath.Join(dir, "good.osu")
	touch(t, mapFile, []byte("x"))
	// A replay of another mode is skipped.
	mania := build(3, "", nil, nil)
	touch(t, filepath.Join(dir, "mania-1.osr"), mania)
	touch(t, filepath.Join(dir, "mania-1.osg"), []byte{0})

	lookup := func(md5 string) (string, bool, error) {
		switch md5 {
		case "good", "mania":
			return mapFile, true, nil
		case "nofile":
			return filepath.Join(dir, "gone.osu"), true, nil
		}
		return "", false, nil
	}
	// A second good one: both are listed, sorted by name.
	touch(t, filepath.Join(dir, "good-2.osr"), std)
	touch(t, filepath.Join(dir, "good-2.osg"), []byte{0})
	list, skipped, err := Candidates(dir, lookup, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || filepath.Base(list[0].Replay) != "good-1.osr" || filepath.Base(list[1].Replay) != "good-2.osr" ||
		list[0].Map != mapFile || filepath.Base(list[0].OSG) != "good-1.osg" {
		t.Fatalf("%+v", list)
	}
	if skipped != 4 { // noosg, nomap, nofile, mania
		t.Fatalf("skipped %d", skipped)
	}
}

func TestCandidatesNothing(t *testing.T) {
	_, _, err := Candidates(t.TempDir(), func(string) (string, bool, error) { return "", false, nil }, nil)
	if !errors.Is(err, errNone) {
		t.Fatal(err)
	}
}

func TestCandidatesLookupError(t *testing.T) {
	dir := t.TempDir()
	touch(t, filepath.Join(dir, "a-1.osr"), []byte{0})
	touch(t, filepath.Join(dir, "a-1.osg"), []byte{0})
	boom := errors.New("boom")
	if _, _, err := Candidates(dir, func(string) (string, bool, error) { return "", false, boom }, nil); !errors.Is(err, boom) {
		t.Fatal(err)
	}
}

// build makes a replay file with the given mode and no frames.
func build(mode byte, life string, _, _ []byte) []byte {
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) {
		if s == "" {
			b.WriteByte(0)
			return
		}
		b.WriteByte(0x0b)
		b.WriteByte(byte(len(s)))
		b.WriteString(s)
	}
	b.WriteByte(mode)
	le(int32(20220101))
	str("md5")
	str("player")
	str("replaymd5")
	for i := 0; i < 6; i++ {
		le(uint16(0))
	}
	le(int32(0))
	le(uint16(0))
	b.WriteByte(0)
	le(int32(0))
	str(life)
	le(int64(0))
	le(int32(0)) // no data
	return b.Bytes()
}
