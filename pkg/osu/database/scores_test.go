package database

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"github.com/compico/go-osu/pkg/osu"
)

// writer builds the game's binary types.
type writer struct{ bytes.Buffer }

func (w *writer) byte(v byte)    { w.WriteByte(v) }
func (w *writer) short(v uint16) { _ = binary.Write(w, binary.LittleEndian, v) }
func (w *writer) int(v int32)    { _ = binary.Write(w, binary.LittleEndian, v) }
func (w *writer) long(v int64)   { _ = binary.Write(w, binary.LittleEndian, v) }
func (w *writer) double(v float64) {
	_ = binary.Write(w, binary.LittleEndian, math.Float64bits(v))
}

func (w *writer) string(s string) {
	if s == "" {
		w.byte(0)
		return
	}
	w.byte(0x0b)
	n := uint64(len(s))
	for {
		b := byte(n & 0x7f)
		n >>= 7
		if n != 0 {
			w.byte(b | 0x80)
			continue
		}
		w.byte(b)
		break
	}
	w.WriteString(s)
}

func (w *writer) score(s osu.Score) {
	w.byte(byte(s.Mode))
	w.int(s.Version)
	w.string(s.BeatmapMD5)
	w.string(s.PlayerName)
	w.string(s.ReplayMD5)
	w.short(s.Count300)
	w.short(s.Count100)
	w.short(s.Count50)
	w.short(s.CountGeki)
	w.short(s.CountKatu)
	w.short(s.CountMiss)
	w.int(s.Score)
	w.short(s.MaxCombo)
	if s.PerfectCombo {
		w.byte(1)
	} else {
		w.byte(0)
	}
	w.int(int32(s.Mods))
	w.string("")
	w.long(s.Timestamp)
	w.int(-1)
	w.long(s.OnlineScoreID)
	if s.Mods&osu.ModTargetPractice != 0 {
		w.double(s.TargetPracticeAccuracy)
	}
}

func sampleScores() (osu.ScoresDatabase, []byte) {
	first := osu.Score{
		Mode: osu.ModeOsu, Version: 20150203,
		BeatmapMD5: "aaaabbbbccccddddaaaabbbbccccdddd", PlayerName: "compico", ReplayMD5: "11112222333344441111222233334444",
		Count300: 900, Count100: 20, Count50: 3, CountGeki: 100, CountKatu: 10, CountMiss: 2,
		Score: 12345678, MaxCombo: 640, PerfectCombo: false, Mods: osu.HD | osu.DT,
		Timestamp: 638_000_000_000_000_000, OnlineScoreID: 5_000_000_000,
	}
	second := first
	second.Count300, second.Count100, second.Count50, second.CountMiss = 40000, 0, 0, 0 // above the range of an int16
	second.PerfectCombo = true
	second.Mods = osu.NM
	second.ReplayMD5 = ""
	second.OnlineScoreID = 0
	target := first
	target.Mods = osu.ModTargetPractice
	target.TargetPracticeAccuracy = 123.5

	want := osu.ScoresDatabase{
		Version:          20201010,
		NumberOfBeatmaps: 2,
		Beatmaps: []osu.ScoresBeatmap{
			{MD5Hash: "aaaabbbbccccddddaaaabbbbccccdddd", Scores: []osu.Score{first, second}},
			{MD5Hash: "eeeeffff00001111eeeeffff00001111", Scores: []osu.Score{target}},
		},
	}

	var w writer
	w.int(want.Version)
	w.int(want.NumberOfBeatmaps)
	for _, bm := range want.Beatmaps {
		w.string(bm.MD5Hash)
		w.int(int32(len(bm.Scores)))
		for _, s := range bm.Scores {
			w.score(s)
		}
	}
	return want, w.Bytes()
}

func TestUnmarshalScoresData(t *testing.T) {
	want, data := sampleScores()

	var got osu.ScoresDatabase
	if err := UnmarshalScoresData(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	// The counts above 32767 are not negative.
	if c := got.Beatmaps[0].Scores[1].Count300; c != 40000 {
		t.Errorf("Count300 = %d, want 40000", c)
	}
}

func TestUnmarshalScoresDataEmpty(t *testing.T) {
	var w writer
	w.int(20201010)
	w.int(0)

	var got osu.ScoresDatabase
	if err := UnmarshalScoresData(w.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 20201010 || len(got.Beatmaps) != 0 {
		t.Errorf("got %+v", got)
	}
}

// A truncated file is an error at every length, never a panic.
func TestUnmarshalScoresDataTruncated(t *testing.T) {
	_, data := sampleScores()

	for n := 0; n < len(data); n++ {
		var got osu.ScoresDatabase
		if err := UnmarshalScoresData(data[:n], &got); err == nil {
			t.Fatalf("%d of %d bytes: no error", n, len(data))
		}
	}
}

func TestUnmarshalScoresDataBadCounts(t *testing.T) {
	cases := map[string]func(w *writer){
		"negative number of beatmaps": func(w *writer) { w.int(1); w.int(-1) },
		"huge number of beatmaps":     func(w *writer) { w.int(1); w.int(math.MaxInt32) },
		"huge number of scores": func(w *writer) {
			w.int(1)
			w.int(1)
			w.string("hash")
			w.int(math.MaxInt32)
		},
		"negative number of scores": func(w *writer) {
			w.int(1)
			w.int(1)
			w.string("hash")
			w.int(-5)
		},
		"string longer than the data": func(w *writer) {
			w.int(1)
			w.int(1)
			w.byte(0x0b)
			w.byte(0x7f) // 127 bytes, none follows
		},
		"endless length": func(w *writer) {
			w.int(1)
			w.int(1)
			w.byte(0x0b)
			for i := 0; i < 20; i++ {
				w.byte(0xff)
			}
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			var w writer
			build(&w)
			var got osu.ScoresDatabase
			if err := UnmarshalScoresData(w.Bytes(), &got); err == nil {
				t.Error("no error")
			}
		})
	}
}

func TestUnmarshalScoresMissingFile(t *testing.T) {
	var got osu.ScoresDatabase
	if err := UnmarshalScores(t.TempDir()+"/nope.db", &got); err == nil {
		t.Error("no error")
	}
}
