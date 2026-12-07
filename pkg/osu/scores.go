package osu

import (
	"time"
)

// ModTargetPractice is the Target Practice mod (osu!cuttingedge only). It is
// the only mod that adds a field to a stored score.
const ModTargetPractice Mod = 1 << 23

// ScoresDatabase is the content of scores.db: the scores achieved on this
// machine, grouped by beatmap.
type ScoresDatabase struct {
	Beatmaps         []ScoresBeatmap `json:"beatmaps"`
	Version          int32           `json:"version"`
	NumberOfBeatmaps int32           `json:"number_of_beatmaps"`
}

// ScoresBeatmap is the scores on one beatmap. MD5Hash is the beatmap's hash,
// the same as DatabaseBeatmap.MD5Hash in osu!.db.
type ScoresBeatmap struct {
	MD5Hash string  `json:"md5_hash"`
	Scores  []Score `json:"scores"`
}

// Score is one score. It is the header of a replay (.osr) without the life bar
// and the replay data, with the online score ID after the timestamp.
type Score struct {
	BeatmapMD5 string `json:"beatmap_md5"`
	PlayerName string `json:"player_name"`
	// ReplayMD5 is the hash of the replay file, empty if there is none.
	ReplayMD5 string `json:"replay_md5"`

	// OnlineScoreID is the score's ID on the server, 0 for a score that was
	// not submitted.
	OnlineScoreID int64 `json:"online_score_id"`
	// Timestamp is when the score was set, in Windows ticks. Use Time.
	Timestamp int64 `json:"timestamp"`
	// TargetPracticeAccuracy is the total accuracy of all hits, only for a
	// score with the Target Practice mod: divide it by the number of targets
	// for the accuracy shown in the game.
	TargetPracticeAccuracy float64 `json:"target_practice_accuracy,omitempty"`

	// Version is the game's version when the score was set, e.g. 20150203.
	Version int32 `json:"version"`
	// Score is the score shown on the results screen.
	Score int32 `json:"score"`
	Mods  Mod   `json:"mods"`

	// Count300 and the other counts are, for osu!standard: 300s, 100s, 50s, geki
	// (a perfect section), katu (a good section) and misses. For the other
	// modes they mean something else, see Accuracy.
	Count300  uint16 `json:"count_300"`
	Count100  uint16 `json:"count_100"`
	Count50   uint16 `json:"count_50"`
	CountGeki uint16 `json:"count_geki"`
	CountKatu uint16 `json:"count_katu"`
	CountMiss uint16 `json:"count_miss"`
	MaxCombo  uint16 `json:"max_combo"`

	Mode GameMode `json:"mode"`
	// PerfectCombo is true for a score with no misses, no slider breaks and no
	// early finished sliders: the game's own full combo.
	PerfectCombo bool `json:"perfect_combo"`
}

// Accuracy returns the accuracy of the score in [0, 1], by the formula of its
// game mode. A score with no objects has 0.
func (s Score) Accuracy() float64 {
	n300, n100, n50 := float64(s.Count300), float64(s.Count100), float64(s.Count50)
	geki, katu, miss := float64(s.CountGeki), float64(s.CountKatu), float64(s.CountMiss)

	var points, total float64
	switch s.Mode {
	case ModeTaiko:
		// Count100 is the number of 150s: half a 300.
		points = n300 + 0.5*n100
		total = n300 + n100 + miss
	case ModeCtb:
		// Count50 is the small fruits; Count100 the droplets, and Count
		// Katu the missed droplets.
		points = n300 + n100 + n50
		total = n300 + n100 + n50 + katu + miss
	case ModeMania:
		// Geki is a MAX 300, katu a 200.
		points = 305*geki + 300*n300 + 200*katu + 100*n100 + 50*n50
		total = 305 * (geki + n300 + katu + n100 + n50 + miss)
	default:
		points = 300*n300 + 100*n100 + 50*n50
		total = 300 * (n300 + n100 + n50 + miss)
	}
	if total == 0 {
		return 0
	}
	return points / total
}

const (
	// ticksPerSecond is the number of Windows ticks (100 ns) in a second.
	ticksPerSecond = 10_000_000
	// dotNetEpochToUnix and fileTimeEpochToUnix are the ticks between the
	// epoch of .NET's DateTime (0001-01-01) and of a Windows file time
	// (1601-01-01), and the Unix epoch.
	dotNetEpochToUnix   = 621_355_968_000_000_000
	fileTimeEpochToUnix = 116_444_736_000_000_000
	// dotNetFileTimeEpoch is 1601-01-01 in .NET ticks. A count below it, for a
	// date after 1601, cannot be .NET ticks and is a file time.
	dotNetFileTimeEpoch = dotNetEpochToUnix - fileTimeEpochToUnix
)

// Time returns when the score was set, in UTC. It is zero for a score without
// a timestamp.
//
// The timestamp is documented as .NET ticks, counted from 0001-01-01. The names
// of the replays in the game's Data/r folder carry a count from 1601-01-01
// instead, a Windows file time. The two are of different orders of magnitude
// for any date from 1601 to the year 3000, so both are accepted.
func (s Score) Time() time.Time {
	ticks := s.Timestamp
	if ticks <= 0 {
		return time.Time{}
	}
	if ticks >= dotNetFileTimeEpoch {
		ticks -= dotNetEpochToUnix
	} else {
		ticks -= fileTimeEpochToUnix
	}
	return time.Unix(ticks/ticksPerSecond, ticks%ticksPerSecond*100).UTC()
}
