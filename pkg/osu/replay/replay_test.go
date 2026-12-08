package replay

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/compico/go-osu/pkg/osu"
)

func str(b *bytes.Buffer, s string) {
	if s == "" {
		b.WriteByte(0)
		return
	}
	b.WriteByte(0x0b)
	b.WriteByte(byte(len(s))) // short strings only
	b.WriteString(s)
}

func le(b *bytes.Buffer, v any) { _ = binary.Write(b, binary.LittleEndian, v) }

// build makes an .osr around a packed blob; tail is written after it.
func build(mods osu.Mod, life string, packed, tail []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(0)
	le(&b, int32(20220101))
	str(&b, "0123456789abcdef0123456789abcdef")
	str(&b, "player")
	str(&b, "replaymd5")
	for _, c := range []uint16{300, 20, 3, 40, 10, 2} {
		le(&b, c)
	}
	le(&b, int32(1234567))
	le(&b, uint16(500))
	b.WriteByte(1)
	le(&b, int32(mods))
	str(&b, life)
	le(&b, int64(638000000000000000))
	le(&b, int32(len(packed)))
	b.Write(packed)
	b.Write(tail)
	return b.Bytes()
}

func packedText(t *testing.T) []byte {
	t.Helper()
	b, _ := hex.DecodeString(lzmaVectors[2].packed) // "textKnown", has no seed
	return b
}

func TestUnmarshalDataHeader(t *testing.T) {
	var id bytes.Buffer
	le(&id, int64(777))
	data := build(0, "0|1,1000|0.5,", packedText(t), id.Bytes())

	var r Replay
	if err := UnmarshalData(data, &r); err != nil {
		t.Fatal(err)
	}
	if r.PlayerName != "player" || r.ReplayMD5 != "replaymd5" || r.Version != 20220101 ||
		r.Count300 != 300 || r.CountMiss != 2 || r.Score.Score != 1234567 || r.MaxCombo != 500 ||
		!r.PerfectCombo || r.OnlineScoreID != 777 || r.Timestamp != 638000000000000000 {
		t.Fatalf("header: %+v", r.Score)
	}
	if len(r.LifeBar) != 2 || r.LifeBar[1].Time != 1000 || r.LifeBar[1].Life != 0.5 {
		t.Fatalf("life bar: %+v", r.LifeBar)
	}
	if len(r.Frames) != 300 {
		t.Fatalf("%d frames", len(r.Frames))
	}
}

func TestFramesTimeSeedAndKeys(t *testing.T) {
	var r Replay
	if err := r.parseFrames([]byte("0|256|-500|0,3057|256.5|-500|0,-3042|10|20|5,5|1|2|2,-12345|0|0|50788")); err != nil {
		t.Fatal(err)
	}
	if len(r.Frames) != 4 || r.Seed != 50788 {
		t.Fatalf("%d frames, seed %d", len(r.Frames), r.Seed)
	}
	want := []int32{0, 3057, 15, 20}
	for i, f := range r.Frames {
		if f.Time != want[i] {
			t.Fatalf("frame %d time %d, want %d", i, f.Time, want[i])
		}
	}
	if r.Frames[1].X != 256.5 || r.Frames[2].Delta != -3042 {
		t.Fatalf("%+v", r.Frames)
	}
	if !r.Frames[2].Keys.Pressed(K1) || !r.Frames[2].Keys.Click() || r.Frames[0].Keys.Click() {
		t.Fatal("keys")
	}
}

func TestFramesErrors(t *testing.T) {
	for _, s := range []string{"1|2|3", "1|2|3|4|5", "a|1|2|3", "1|x|2|3", "1|2|y|3", "1|2|3|z", "-12345|0|0|q"} {
		var r Replay
		if err := r.parseFrames([]byte(s)); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestTargetPracticeTail(t *testing.T) {
	var tail bytes.Buffer
	le(&tail, int64(5))
	le(&tail, float64(0.75))
	var r Replay
	if err := UnmarshalData(build(osu.ModTargetPractice, "", packedText(t), tail.Bytes()), &r); err != nil {
		t.Fatal(err)
	}
	if r.OnlineScoreID != 5 || r.TargetPracticeAccuracy != 0.75 {
		t.Fatalf("%d %v", r.OnlineScoreID, r.TargetPracticeAccuracy)
	}
}

func TestShortTails(t *testing.T) {
	var r Replay
	if err := UnmarshalData(build(0, "", packedText(t), nil), &r); err != nil || r.OnlineScoreID != 0 {
		t.Fatalf("no tail: %v %d", err, r.OnlineScoreID)
	}
	if err := UnmarshalData(build(0, "", packedText(t), []byte{9, 0, 0, 0}), &r); err != nil || r.OnlineScoreID != 9 {
		t.Fatalf("4 byte tail: %v %d", err, r.OnlineScoreID)
	}
}

func TestNoFrames(t *testing.T) {
	var r Replay
	if err := UnmarshalData(build(0, "", nil, nil), &r); err != nil || len(r.Frames) != 0 {
		t.Fatalf("%v %d", err, len(r.Frames))
	}
}

func TestTruncatedNeverPanics(t *testing.T) {
	data := build(0, "0|1,", packedText(t), make([]byte, 8))
	for n := 0; n < len(data)-8; n++ {
		var r Replay
		if err := UnmarshalData(data[:n], &r); err == nil {
			t.Fatalf("prefix %d: no error", n)
		}
	}
	bad := build(0, "", packedText(t), nil)
	bad[1+4] = 7 // string marker of the md5
	var r Replay
	if err := UnmarshalData(bad, &r); err == nil {
		t.Fatal("bad marker")
	}
}

func TestNegativeSize(t *testing.T) {
	data := build(0, "", nil, nil)
	binary.LittleEndian.PutUint32(data[len(data)-4:], 0xffffffff)
	var r Replay
	if err := UnmarshalData(data, &r); err == nil {
		t.Fatal("negative size")
	}
}

func TestMissingFile(t *testing.T) {
	var r Replay
	if err := Unmarshal(filepath.Join(t.TempDir(), "no.osr"), &r); err == nil {
		t.Fatal("expected error")
	}
}

// OSU_REPLAY_DIR points at a folder with real replays (Data/r); they are not
// part of the repository.
func TestRealReplays(t *testing.T) {
	dir := os.Getenv("OSU_REPLAY_DIR")
	if dir == "" {
		t.Skip("OSU_REPLAY_DIR is not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.osr"))
	for _, f := range files {
		var r Replay
		if err := Unmarshal(f, &r); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		t.Logf("%s: %s %d frames seed %d last %+v", filepath.Base(f), r.PlayerName, len(r.Frames), r.Seed, r.Frames[len(r.Frames)-1])
	}
}
