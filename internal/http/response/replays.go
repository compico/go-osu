package response

import (
	"encoding/json"
	"fmt"

	"github.com/compico/go-osu/internal/model"
	"github.com/compico/go-osu/internal/performance"
	"github.com/compico/go-osu/internal/repository"
	"github.com/compico/go-osu/pkg/osu"
)

// ReplaySkill is one skill of a replay: its value on the beatmap (with the
// mods of the replay) and the part of it that the player showed. See package
// performance.
type ReplaySkill struct {
	Skill  string  `json:"skill"`
	Map    float64 `json:"map"`
	Played float64 `json:"played"`
}

// ReplayResponse is a replay of the library with the skills it showed, the
// payload of GET /api/osu/songs/{id}/replays (a list of them, newest first) and
// of GET /api/osu/replays/{name} (with the curves).
//
// PlayedAt is in unix seconds. Skills are in a fixed order. Curves (only in
// the second) are the curves of the beatmap and of the player on one grid of
// windows, see performance.StoredCurves: window k covers the beatmap's time
// from k*Window to (k+1)*Window ms.
type ReplayResponse struct {
	Name      string  `json:"name"`
	BeatmapID int32   `json:"beatmap_id"`
	Mods      string  `json:"mods"`
	PlayedAt  int64   `json:"played_at"`
	Score     int32   `json:"score"`
	MaxCombo  uint16  `json:"max_combo"`
	Count300  uint16  `json:"count_300"`
	Count100  uint16  `json:"count_100"`
	Count50   uint16  `json:"count_50"`
	CountMiss uint16  `json:"count_miss"`
	Accuracy  float64 `json:"accuracy"`

	Skills []ReplaySkill `json:"skills"`

	Curves *performance.StoredCurves `json:"curves,omitempty"`
}

// NewReplayResponse converts a stored replay. With curves, the stored curves
// are decoded into the response.
func NewReplayResponse(r model.ReplayPerformance, curves bool) (ReplayResponse, error) {
	acc := osu.Score{
		Mode: osu.ModeOsu, Count300: r.Count300, Count100: r.Count100,
		Count50: r.Count50, CountMiss: r.CountMiss,
	}.Accuracy()
	out := ReplayResponse{
		Name:      r.ReplayName,
		BeatmapID: r.BeatmapID,
		Mods:      osu.Mod(r.Mods).String(),
		PlayedAt:  r.PlayedAt,
		Score:     r.Score,
		MaxCombo:  r.MaxCombo,
		Count300:  r.Count300,
		Count100:  r.Count100,
		Count50:   r.Count50,
		CountMiss: r.CountMiss,
		Accuracy:  acc,
		Skills: []ReplaySkill{
			{"stamina", r.MapStamina, r.PlayedStamina},
			{"tenacity", r.MapTenacity, r.PlayedTenacity},
			{"agility", r.MapAgility, r.PlayedAgility},
			{"precision", r.MapPrecision, r.PlayedPrecision},
			{"accuracy", r.MapAccuracy, r.PlayedAccuracy},
			{"reading", r.MapReading, r.PlayedReading},
			{"reaction", r.MapReaction, r.PlayedReaction},
			{"memory", r.MapMemory, r.PlayedMemory},
		},
	}
	if curves && r.Curves != "" {
		var c performance.StoredCurves
		if err := json.Unmarshal([]byte(r.Curves), &c); err != nil {
			return out, fmt.Errorf("decode curves of %s: %w", r.ReplayName, err)
		}
		out.Curves = &c
	}
	return out, nil
}

// ReplayListItemResponse is a replay in the list of all the replays: the
// replay itself (without the curves) and the beatmap it was played on.
type ReplayListItemResponse struct {
	ReplayResponse
	BeatmapSetID int32  `json:"beatmap_set_id"`
	SongTitle    string `json:"song_title"`
	ArtistName   string `json:"artist_name"`
	Difficulty   string `json:"difficulty"`
}

// ReplayListResponse is the payload of GET /api/osu/replays: a page of all
// the replays, the newest first.
type ReplayListResponse struct {
	Total   int                      `json:"total"`
	Limit   int                      `json:"limit"`
	Offset  int                      `json:"offset"`
	Replays []ReplayListItemResponse `json:"replays"`
}

// NewReplayListItemResponse converts one replay with its beatmap.
func NewReplayListItemResponse(it repository.ReplayListItem, curves bool) (ReplayListItemResponse, error) {
	r, err := NewReplayResponse(it.ReplayPerformance, curves)
	return ReplayListItemResponse{
		ReplayResponse: r,
		BeatmapSetID:   it.BeatmapSetID,
		SongTitle:      it.SongTitle,
		ArtistName:     it.ArtistName,
		Difficulty:     it.Difficulty,
	}, err
}

// NewReplayListResponse converts a page of the replays.
func NewReplayListResponse(items []repository.ReplayListItem, total, limit, offset int) (ReplayListResponse, error) {
	out := ReplayListResponse{
		Total: total, Limit: limit, Offset: offset,
		Replays: make([]ReplayListItemResponse, 0, len(items)),
	}
	for _, it := range items {
		r, err := NewReplayResponse(it.ReplayPerformance, false)
		if err != nil {
			return out, err
		}
		out.Replays = append(out.Replays, ReplayListItemResponse{
			ReplayResponse: r,
			BeatmapSetID:   it.BeatmapSetID,
			SongTitle:      it.SongTitle,
			ArtistName:     it.ArtistName,
			Difficulty:     it.Difficulty,
		})
	}
	return out, nil
}

// ReplayScanStatus is the payload of GET /api/osu/replays/scan.
type ReplayScanStatus struct {
	// Running is true while a scan is going on.
	Running bool `json:"running"`
	// LastFiletime is the FILETIME of the newest replay a scan has seen, 0 if
	// there was none yet; LastReplayAt is the same in unix seconds.
	LastFiletime int64 `json:"last_filetime"`
	LastReplayAt int64 `json:"last_replay_at"`
	// Replays is the number of the replays that are calculated.
	Replays int `json:"replays"`
}
