package database

import (
	"fmt"
	"os"

	"github.com/compico/go-osu/pkg/osu"
)

// Lower bounds of the size of a beatmap's entry and of a score in scores.db,
// for the check of the counts only. A score is at least 52 bytes: the three
// strings and the empty one are one byte each when empty.
const (
	minScoresBeatmapSize = 5
	minScoreSize         = 52
)

// UnmarshalScores reads scores.db: the scores achieved on this machine.
func UnmarshalScores(filepath string, scores *osu.ScoresDatabase) error {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("cannot read file: %w", err)
	}

	return UnmarshalScoresData(data, scores)
}

// UnmarshalScoresData reads the content of scores.db. Strings of the result
// point into data: it must not change while the result is in use.
//
// The file is the version, the number of beatmaps, and for each beatmap its MD5
// hash and the number of its scores followed by the scores. A score is the
// header of a replay (.osr), see readScore.
func UnmarshalScoresData(data []byte, scores *osu.ScoresDatabase) error {
	d := newDecoder(data)

	scores.Version = d.decodeInt()
	scores.NumberOfBeatmaps = int32(d.count(minScoresBeatmapSize))
	scores.Beatmaps = make([]osu.ScoresBeatmap, scores.NumberOfBeatmaps)

	for i := range scores.Beatmaps {
		if d.err != nil {
			break
		}
		bm := &scores.Beatmaps[i]

		bm.MD5Hash = d.decodeString()
		bm.Scores = make([]osu.Score, d.count(minScoreSize))
		for j := range bm.Scores {
			if d.err != nil {
				break
			}
			d.readScore(&bm.Scores[j])
		}
	}

	if d.err != nil {
		return fmt.Errorf("scores.db: %w", d.err)
	}
	return nil
}

// readScore reads one score. It is the replay header of the .osr format, with
// the life bar always empty, the replay data replaced by a constant -1, and the
// online score ID after it.
func (d *decoder) readScore(s *osu.Score) {
	s.Mode = osu.GameMode(d.decodeByte())
	s.Version = d.decodeInt()
	s.BeatmapMD5 = d.decodeString()
	s.PlayerName = d.decodeString()
	s.ReplayMD5 = d.decodeString()
	s.Count300 = d.decodeUShort()
	s.Count100 = d.decodeUShort()
	s.Count50 = d.decodeUShort()
	s.CountGeki = d.decodeUShort()
	s.CountKatu = d.decodeUShort()
	s.CountMiss = d.decodeUShort()
	s.Score = d.decodeInt()
	s.MaxCombo = d.decodeUShort()
	s.PerfectCombo = d.decodeBoolean()
	s.Mods = osu.Mod(d.decodeInt())
	_ = d.decodeString() // the life bar: always empty here
	s.Timestamp = d.decodeLong()
	_ = d.decodeInt() // the replay data's length: always -1 here
	s.OnlineScoreID = d.decodeLong()
	if s.Mods&osu.ModTargetPractice != 0 {
		s.TargetPracticeAccuracy = d.decodeDouble()
	}
}
