package response

import (
	"encoding/json"
	"testing"

	"github.com/compico/go-osu/internal/model"
	"github.com/compico/go-osu/internal/performance"
	"github.com/compico/go-osu/internal/repository"
	"github.com/compico/go-osu/pkg/osu"
)

func TestNewReplayResponse(t *testing.T) {
	curves := performance.StoredCurves{Window: 5000, Speed: 1.5, Skills: []performance.SkillCurve{
		{Skill: "agility", Map: []float64{2, 8}, Played: []float64{2, 3}},
	}}
	row := model.ReplayPerformance{
		ReplayName: "008920e1ae99069dc03978ea8cc805a2-134240454743153651",
		BeatmapID:  7, Mods: int32(osu.DT), PlayedAt: 1779571874,
		Count300: 90, Count100: 6, Count50: 2, CountMiss: 2,
		MapAgility: 8, PlayedAgility: 3,
		Curves: curves.JSON(),
	}

	short, err := NewReplayResponse(row, false)
	if err != nil {
		t.Fatal(err)
	}
	if short.Curves != nil {
		t.Error("the curves are only in the full response")
	}
	if short.Mods != "DT" || short.BeatmapID != 7 || len(short.Skills) != 8 {
		t.Errorf("%+v", short)
	}
	if short.Accuracy <= 0.9 || short.Accuracy >= 1 {
		t.Errorf("accuracy %v", short.Accuracy)
	}
	var ag ReplaySkill
	for _, s := range short.Skills {
		if s.Skill == "agility" {
			ag = s
		}
	}
	if ag.Map != 8 || ag.Played != 3 {
		t.Errorf("agility %+v", ag)
	}

	full, err := NewReplayResponse(row, true)
	if err != nil {
		t.Fatal(err)
	}
	if full.Curves == nil || full.Curves.Window != 5000 || full.Curves.Skills[0].Played[1] != 3 {
		t.Fatalf("curves %+v", full.Curves)
	}
	if _, err := json.Marshal(full); err != nil {
		t.Fatal(err)
	}

	row.Curves = "{"
	if _, err := NewReplayResponse(row, true); err == nil {
		t.Error("broken curves must be an error")
	}
}

func TestNewReplayListResponse(t *testing.T) {
	items := []repository.ReplayListItem{{
		ReplayPerformance: model.ReplayPerformance{
			ReplayName: "a-1", BeatmapID: 7, PlayedAt: 100, Count300: 10,
			Curves: "must not get into the list",
		},
		BeatmapSetID: 3, SongTitle: "Song", ArtistName: "Artist", Difficulty: "Insane",
	}}
	out, err := NewReplayListResponse(items, 41, 20, 40)
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 41 || out.Limit != 20 || out.Offset != 40 || len(out.Replays) != 1 {
		t.Fatalf("page = %+v", out)
	}
	b, _ := json.Marshal(out)
	var m struct {
		Replays []map[string]any `json:"replays"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	r := m.Replays[0]
	if r["song_title"] != "Song" || r["difficulty"] != "Insane" || r["name"] != "a-1" || r["beatmap_set_id"] != float64(3) {
		t.Errorf("item = %v", r)
	}
	if _, ok := r["curves"]; ok {
		t.Error("the list has no curves")
	}
}
