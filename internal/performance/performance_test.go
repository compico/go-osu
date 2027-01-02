package performance

import (
	"math"
	"testing"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/skills"
)

func TestResultsFromOSG(t *testing.T) {
	ev := func(c300, c100, c50, miss uint16) osg.Event {
		return osg.Event{Count300: c300, Count100: c100, Count50: c50, CountMiss: miss}
	}
	f := &osg.File{Events: []osg.Event{
		ev(1, 0, 0, 0),
		ev(1, 0, 0, 0), // a tick of a slider: no verdict
		ev(1, 1, 0, 0),
		ev(1, 1, 1, 0),
		ev(1, 1, 1, 1),
		ev(2, 1, 1, 1),
	}}
	// The last object has no event: it is in the counts of the score.
	final := osu.Score{Count300: 2, Count100: 2, Count50: 1, CountMiss: 1}
	want := []Result{Great, Ok, Meh, Miss, Great, Ok}
	got := ResultsFromOSG(f, final)
	if len(got) != len(want) {
		t.Fatalf("%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, want %v", got, want)
		}
	}
}

func TestResultsFromOSGTwoObjectsInOneEvent(t *testing.T) {
	f := &osg.File{Events: []osg.Event{{Count300: 1, CountMiss: 1}}}
	got := ResultsFromOSG(f, osu.Score{Count300: 1, CountMiss: 1})
	if len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// 10 objects every second; the curve of agility peaks at 5 s with 8.
func input(results []Result) Input {
	var times []float64
	for i := 0; i < 10; i++ {
		times = append(times, float64(i*1000))
	}
	return Input{
		Curves: &skills.Curves{
			Speed: 1,
			Agility: []skills.StrainPoint{
				{Time: 0, Value: 2}, {Time: 5000, Value: 8}, {Time: 9000, Value: 4},
			},
			Memory: []skills.StrainPoint{
				{Time: 0, Value: 1}, {Time: 5000, Value: 3}, {Time: 9000, Value: 4},
			},
		},
		ObjectTimes: times,
		Results:     results,
	}
}

func all(r Result) []Result {
	out := make([]Result, 10)
	for i := range out {
		out[i] = r
	}
	return out
}

func find(t *testing.T, s []SkillScore, name string) SkillScore {
	for _, x := range s {
		if x.Skill == name {
			return x
		}
	}
	t.Fatalf("no skill %s in %v", name, s)
	return SkillScore{}
}

func TestPerfectPlayKeepsTheSkill(t *testing.T) {
	s := Compute(input(all(Great)))
	a := find(t, s, "agility")
	if !near(a.Map, 8) || !near(a.Played, 8) {
		t.Fatalf("%+v", a)
	}
	if m := find(t, s, "memory"); !near(m.Played, 4) {
		t.Fatalf("memory %+v", m)
	}
}

func TestMissesAtThePeakTakeTheSkill(t *testing.T) {
	r := all(Great)
	r[3], r[4], r[5], r[6], r[7] = Miss, Miss, Miss, Miss, Miss // all around 5 s
	a := find(t, Compute(input(r)), "agility")
	// At 5 s the window holds objects 3..7: all misses, and it is the only
	// point that is close to the peak (8; the others are 2 and 4): nothing of
	// the skill is shown.
	if !near(a.Map, 8) || !near(a.Played, 0) {
		t.Fatalf("map %v played %v", a.Map, a.Played)
	}
}

func TestMissesAwayFromThePeakCostTheOverallQuality(t *testing.T) {
	r := all(Great)
	r[0], r[1] = Miss, Miss
	a := find(t, Compute(input(r)), "agility")
	// Nothing is lost at the peak, but 2 of 10 objects are: 0.8 of the play.
	if !near(a.Played, 8*0.8) {
		t.Fatalf("played %v", a.Played)
	}
}

func TestMemoryIsCumulative(t *testing.T) {
	r := all(Great)
	for i := 3; i <= 7; i++ {
		r[i] = Miss
	}
	m := find(t, Compute(input(r)), "memory")
	// 1 (at 0 s, played) + increment of 2 at 5 s (lost) + increment of 1 at 9 s
	// (window 7..9: objects 7, 8, 9 -> 1/3 of it, object 7 is a miss).
	want := (1 + 0 + 1.0*2.0/3.0) * 0.5 // half of the play is lost
	if !near(m.Played, want) {
		t.Fatalf("played %v, want %v", m.Played, want)
	}
}

func TestUnplayedObjectsAreMisses(t *testing.T) {
	a := find(t, Compute(input(nil)), "agility")
	if !near(a.Played, 0) {
		t.Fatalf("%v", a.Played)
	}
}

func TestSpeedMovesTheObjects(t *testing.T) {
	in := input(all(Great))
	in.Curves.Speed = 2 // DT: the curves' timeline is the beatmap's divided by 2
	in.Curves.Agility = []skills.StrainPoint{{Time: 2500, Value: 8}}
	in.Results[4], in.Results[5], in.Results[6] = Miss, Miss, Miss
	a := find(t, Compute(in), "agility")
	// The objects are at 0, 500, ..., 4500 on the curves' timeline; the window
	// of 2500 +- 2000 holds objects 1..9, three of them are misses.
	if !near(a.Played, 8*6.0/9.0*0.7) { // 3 of 10 objects are lost
		t.Fatalf("played %v", a.Played)
	}
}

func TestStore(t *testing.T) {
	r := all(Great)
	for i := 3; i <= 7; i++ {
		r[i] = Miss
	}
	st := Store(Compute(input(r)), 1)
	if st.Window != StoredWindow || len(st.Skills) != 2 {
		t.Fatalf("%+v", st)
	}
	var ag SkillCurve
	for _, s := range st.Skills {
		if s.Skill == "agility" {
			ag = s
		}
	}
	// 10 s of the map: two windows of 5 s; the peak (8 at 5 s) and the last point
	// (4 at 9 s, played at 2/3) are in the second.
	if len(ag.Map) != 2 || !near(ag.Map[1], 8) || math.Abs(ag.Played[1]-4*2.0/3.0*0.5) > 0.01 {
		t.Fatalf("%+v", ag)
	}
	if st.JSON() == "" {
		t.Fatal("empty json")
	}
}

// A play that is good at the hard part but lost as a whole keeps only the
// part of the skill that its overall quality is.
func TestOverallQualityScalesTheSkill(t *testing.T) {
	r := all(Ok) // every object is a 100: 0.5 around the peak and 0.5 of the play
	a := find(t, Compute(input(r)), "agility")
	if !near(a.Played, 8*0.5*0.5) {
		t.Fatalf("played %v", a.Played)
	}
}

// A gap in the objects does not give the skill in full: the point is judged by
// the objects next to the gap.
func TestGapInTheObjectsIsJudgedByTheNeighbours(t *testing.T) {
	in := Input{
		Curves: &skills.Curves{
			Speed:   1,
			Agility: []skills.StrainPoint{{Time: 10000, Value: 8}},
		},
		// no objects within 2 s of 10 s: the neighbours are at 5 s and 15 s
		ObjectTimes: []float64{0, 5000, 15000, 20000},
		Results:     []Result{Miss, Ok, Miss, Miss},
	}
	a := find(t, Compute(in), "agility")
	// overall: (0 + 0.5 + 0 + 0)/4; the neighbours: (0.5 + 0)/2
	if want := 8 * 0.125 * 0.25; !near(a.Played, want) {
		t.Fatalf("played %v, want %v", a.Played, want)
	}
}

// The skill is judged by the 90th percentile of the quality at the plateau, not
// by its luckiest point.
func TestPlateauIsJudgedByThePercentile(t *testing.T) {
	var points []skills.StrainPoint
	var times []float64
	var results []Result
	// 10 windows of the plateau, far from each other; the play is a 100 in
	// nine of them and a 300 in the last one.
	for i := 0; i < 10; i++ {
		points = append(points, skills.StrainPoint{Time: i * 10000, Value: 10})
		times = append(times, float64(i*10000))
		results = append(results, Ok)
	}
	results[9] = Great
	got := find(t, Compute(Input{
		Curves: &skills.Curves{Speed: 1, Agility: points}, ObjectTimes: times, Results: results,
	}), "agility")
	overall := (9*0.5 + 1) / 10
	// sorted: nine 0.5*overall, then 1*overall; the 90th percentile is the 9th
	// of 10 (nearest rank): still 0.5, the lucky 300 does not count.
	if want := 10 * 0.5 * overall; !near(got.Played, want) {
		t.Fatalf("played %v, want %v", got.Played, want)
	}
}

func TestPercentile(t *testing.T) {
	v := []float64{5, 1, 4, 2, 3, 9, 8, 7, 6, 10}
	if got := percentile(v, 0.9); got != 9 {
		t.Errorf("p90 = %v", got)
	}
	if got := percentile(v, 1); got != 10 {
		t.Errorf("max = %v", got)
	}
	if got := percentile(nil, 0.9); got != 0 {
		t.Errorf("empty = %v", got)
	}
	if v[0] != 5 {
		t.Error("the values must stay as they were")
	}
}
