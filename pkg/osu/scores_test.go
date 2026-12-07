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
	want := time.Date(2026, 10, 28, 18, 33, 8, 208_800_000, time.UTC)

	// The same moment as a Windows file time (the Data/r file name's number)
	// and as .NET ticks.
	const fileTime = 134376859882088005
	if got := (Score{Timestamp: fileTime}).Time(); !got.Equal(want.Add(500)) {
		t.Errorf("file time: got %v, want %v", got, want)
	}
	if got := (Score{Timestamp: fileTime + dotNetFileTimeEpoch}).Time(); !got.Equal(want.Add(500)) {
		t.Errorf(".NET ticks: got %v, want %v", got, want)
	}
	if got := (Score{Timestamp: fileTime}).Time(); got.Location() != time.UTC {
		t.Errorf("location = %v, want UTC", got.Location())
	}
}

func TestScoreTimeUnixEpoch(t *testing.T) {
	if got := (Score{Timestamp: dotNetEpochToUnix}).Time(); !got.Equal(time.Unix(0, 0)) {
		t.Errorf(".NET ticks of the Unix epoch: %v", got)
	}
	if got := (Score{Timestamp: fileTimeEpochToUnix}).Time(); !got.Equal(time.Unix(0, 0)) {
		t.Errorf("file time of the Unix epoch: %v", got)
	}
	// Before 1970, but after 1601: still .NET ticks.
	if got := (Score{Timestamp: dotNetEpochToUnix - 10*ticksPerSecond}).Time(); !got.Equal(time.Unix(-10, 0)) {
		t.Errorf(".NET ticks 10 s before the Unix epoch: %v", got)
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
