package performance

import (
	"math"
	"testing"
)

func play(replay string, bm int32, mapV, played float64) Play {
	m := make([]float64, len(Skills))
	p := make([]float64, len(Skills))
	m[2], p[2] = mapV, played // agility
	return Play{Replay: replay, Beatmap: bm, Map: m, Played: p}
}

func TestProfileWeights(t *testing.T) {
	plays := []Play{
		play("a", 1, 100, 100),
		play("b", 2, 80, 40),
		play("c", 3, 60, 60),
		// the same beatmap again: only the better replay counts
		play("d", 3, 60, 30),
	}
	got := Profile(plays)[2]
	if got.Skill != "agility" || got.Plays != 3 || got.Peak != 100 {
		t.Fatalf("profile = %+v", got)
	}
	want := 100 + 0.95*60 + 0.95*0.95*40
	if math.Abs(got.Weighted-want) > 1e-9 {
		t.Errorf("weighted = %v, want %v", got.Weighted, want)
	}
	if sumW := 1 + 0.95 + 0.95*0.95; math.Abs(got.Level-want/sumW) > 1e-9 {
		t.Errorf("level = %v", got.Level)
	}
	// all three ask for at least half of 100: 200 of 240
	if math.Abs(got.Efficiency-200.0/240) > 1e-9 {
		t.Errorf("efficiency = %v", got.Efficiency)
	}
	if got.Best[1].Replay != "c" {
		t.Errorf("best = %+v", got.Best)
	}
}

func TestProfileEfficiencyIgnoresEasyMaps(t *testing.T) {
	plays := []Play{play("a", 1, 100, 100), play("b", 2, 10, 0)}
	if e := Profile(plays)[2].Efficiency; e != 1 {
		t.Errorf("efficiency = %v: a map that asks little must not count", e)
	}
}

func TestProfileEmptySkill(t *testing.T) {
	p := Profile([]Play{play("a", 1, 100, 100)})[0]
	if p.Plays != 0 || p.Weighted != 0 || p.Best == nil {
		t.Errorf("unused skill = %+v", p)
	}
}

func TestProfileShareIsTheWeightedPartOfTheCeiling(t *testing.T) {
	plays := []Play{
		play("a", 1, 100, 100),
		play("b", 2, 80, 40),
	}
	got := Profile(plays)[2]
	wantCeiling := 100 + 0.95*80
	wantWeighted := 100 + 0.95*40
	if math.Abs(got.Ceiling-wantCeiling) > 1e-9 || math.Abs(got.Share-wantWeighted/wantCeiling) > 1e-9 {
		t.Fatalf("ceiling %v share %v", got.Ceiling, got.Share)
	}
	if s := Profile([]Play{play("a", 1, 100, 100)})[2].Share; s != 1 {
		t.Errorf("a perfect play: share %v", s)
	}
}

func TestProfileOneExtremeMapDoesNotDecideWhichMapsCount(t *testing.T) {
	plays := []Play{play("x", 0, 1000, 0)} // an extreme map, failed
	for i := 1; i <= 120; i++ {
		plays = append(plays, play("n", int32(i), 100, 100))
	}
	got := Profile(plays)[2]
	// the extreme map is out of reach (1000 against the best 100), so it neither
	// sets which maps count nor is counted
	if got.Excluded != 1 || math.Abs(got.Efficiency-1) > 1e-9 {
		t.Errorf("excluded %d, efficiency = %v", got.Excluded, got.Efficiency)
	}
	// and the failed extreme map is not in the ceiling of the best plays
	if got.Share < 0.99 {
		t.Errorf("share = %v", got.Share)
	}
}

func TestSkillPlays(t *testing.T) {
	plays := []Play{play("a", 1, 100, 100), play("b", 2, 80, 40), play("c", 2, 80, 60)}
	list, ok := SkillPlays("agility", plays)
	if !ok || len(list) != 2 || list[0].Replay != "a" || list[1].Replay != "c" {
		t.Fatalf("list = %+v", list)
	}
	if _, ok := SkillPlays("nonsense", plays); ok {
		t.Error("unknown skill")
	}
}

func TestProfileLeavesOutTheMapsOutOfReach(t *testing.T) {
	plays := []Play{
		play("a", 1, 100, 90),
		play("b", 2, 150, 60),
		play("x", 3, 1000, 10), // more than 2 times the best play (90): out of reach
	}
	got := Profile(plays)[2]
	if got.Plays != 2 || got.Excluded != 1 {
		t.Fatalf("plays %d excluded %d", got.Plays, got.Excluded)
	}
	if got.Peak != 90 {
		t.Errorf("peak %v", got.Peak)
	}
	list, _ := SkillPlays("agility", plays)
	var marked []string
	for _, p := range list {
		if p.Outlier {
			marked = append(marked, p.Replay)
		}
	}
	if len(marked) != 1 || marked[0] != "x" {
		t.Errorf("marked %v", marked)
	}
}
