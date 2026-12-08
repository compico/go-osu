package osu

import (
	"math"
	"testing"
	"time"
)

func TestScoreAccuracyStandard(t *testing.T) {
	s := Score{Mode: ModeOsu, Count300: 90, Count100: 6, Count50: 2, CountMiss: 2}
	want := (300.0*90 + 100*6 + 50*2) / (300.0 * 100)
	if got := s.Accuracy(); math.Abs(got-want) > 1e-12 {
		t.Errorf("got %v, want %v", got, want)
	}
	// Geki and katu do not count in osu!standard.
	s.CountGeki, s.CountKatu = 50, 20
	if got := s.Accuracy(); math.Abs(got-want) > 1e-12 {
		t.Errorf("with geki and katu: got %v, want %v", got, want)
	}
}

func TestScoreAccuracyOtherModes(t *testing.T) {
	cases := []struct {
		name string
		s    Score
		want float64
	}{
		{"taiko", Score{Mode: ModeTaiko, Count300: 80, Count100: 10, CountMiss: 10}, (80 + 5.0) / 100},
		{"catch", Score{Mode: ModeCtb, Count300: 80, Count100: 5, Count50: 5, CountKatu: 6, CountMiss: 4}, 90.0 / 100},
		{"mania", Score{Mode: ModeMania, CountGeki: 50, Count300: 30, CountKatu: 10, Count100: 5, Count50: 3, CountMiss: 2}, (305.0*50 + 300*30 + 200*10 + 100*5 + 50*3) / (305.0 * 100)},
	}
	for _, c := range cases {
		if got := c.s.Accuracy(); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestScoreAccuracyNoObjects(t *testing.T) {
	for _, m := range []GameMode{ModeOsu, ModeTaiko, ModeCtb, ModeMania} {
		if got := (Score{Mode: m}).Accuracy(); got != 0 {
			t.Errorf("mode %d: %v, want 0", m, got)
		}
	}
}

// A score of 99.5%: no miss, but a slider break is invisible to the counts.
func TestScoreAccuracyBelowTheRank(t *testing.T) {
	s := Score{Mode: ModeOsu, Count300: 950, Count100: 40, Count50: 0, CountMiss: 0}
	if got := s.Accuracy(); !(got > 0.97 && got < 0.98) {
		t.Errorf("got %v", got)
	}
}

func TestScoreTime(t *testing.T) {
	// The last score of the real scores.db this was checked on.
	got := (Score{Timestamp: 639322424790169690}).Time()
	want := time.Date(2026, 12, 7, 12, 14, 39, 16_969_000, time.UTC)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got.Location() != time.UTC {
		t.Errorf("location = %v, want UTC", got.Location())
	}
}

func TestScoreTimeUnixEpoch(t *testing.T) {
	if got := (Score{Timestamp: dotNetEpochToUnix}).Time(); !got.Equal(time.Unix(0, 0)) {
		t.Errorf("the Unix epoch: %v", got)
	}
	// Before 1970: negative seconds, with the sub-second part kept.
	if got := (Score{Timestamp: dotNetEpochToUnix - 10*ticksPerSecond - 5}).Time(); !got.Equal(time.Unix(-11, 999_999_500)) {
		t.Errorf("10 s and 5 ticks before the Unix epoch: %v", got)
	}
}

func TestScoreTimeWithoutTimestamp(t *testing.T) {
	if got := (Score{}).Time(); !got.IsZero() {
		t.Errorf("got %v, want the zero time", got)
	}
	if got := (Score{Timestamp: -5}).Time(); !got.IsZero() {
		t.Errorf("negative: got %v, want the zero time", got)
	}
}

// The name of a replay in Data/r, from a real score: the file
// 00a21a0c4bd6042daaf53d882a5194e1-134376859882088005.osr has the score with
// this timestamp in scores.db.
func TestScoreReplayFileName(t *testing.T) {
	s := Score{BeatmapMD5: "00a21a0c4bd6042daaf53d882a5194e1", Timestamp: 639288091882088005}
	if got, want := s.ReplayFileName(), "00a21a0c4bd6042daaf53d882a5194e1-134376859882088005.osr"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := (Score{Timestamp: 639288091882088005}).ReplayFileName(); got != "" {
		t.Errorf("no beatmap hash: %q, want empty", got)
	}
	if got := (Score{BeatmapMD5: "x"}).ReplayFileName(); got != "" {
		t.Errorf("no timestamp: %q, want empty", got)
	}
	// Before 1601 there is no file time.
	if got := (Score{BeatmapMD5: "x", Timestamp: 1000}).ReplayFileName(); got != "" {
		t.Errorf("a timestamp before 1601: %q, want empty", got)
	}
}
