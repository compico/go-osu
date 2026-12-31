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
	// Three buckets, the hardest first: at 5 s the window holds objects 3..7,
	// all misses (quality 0); at 9 s objects 7..9, one miss (2/3); at 0 s all
	// good (1). Weights 1, 0.9, 0.81.
	want := 8 * (0*1 + 0.9*2.0/3.0 + 0.81*1) / (1 + 0.9 + 0.81)
	if !near(a.Map, 8) || !near(a.Played, want) {
		t.Fatalf("map %v played %v", a.Map, a.Played)
	}
}

func TestMissesAwayFromThePeakCountLess(t *testing.T) {
	r := all(Great)
	r[0], r[1] = Miss, Miss
	a := find(t, Compute(input(r)), "agility")
	// The easiest bucket (0 s: objects 0..2, 1/3 good) weighs the least.
	want := 8 * (1 + 0.9 + 0.81/3) / (1 + 0.9 + 0.81)
	if !near(a.Played, want) {
		t.Fatalf("played %v, want %v", a.Played, want)
	}
}

// One well played spike at the end does not save a play that is lost
// everywhere else.
func TestOneGoodSpikeDoesNotSaveTheSkill(t *testing.T) {
	var points []skills.StrainPoint
	var times []float64
	var results []Result
	for tm := 0; tm < 80000; tm += 4000 {
		points = append(points, skills.StrainPoint{Time: tm, Value: 1 + float64(tm)/16000})
	}
	for tm := 0; tm < 80000; tm += 500 {
		times = append(times, float64(tm))
		if tm >= 74000 {
			results = append(results, Great)
		} else {
			results = append(results, Miss)
		}
	}
	got := find(t, Compute(Input{
		Curves: &skills.Curves{Speed: 1, Agility: points}, ObjectTimes: times, Results: results,
	}), "agility")
	// The hardest bucket (76 s) is all good, the next (72 s) has one good object
	// of nine, the third (68 s) none.
	want := got.Map * (1 + 0.9/9) / (1 + 0.9 + 0.81)
	if !near(got.Played, want) {
		t.Fatalf("played %v of %v, want %v", got.Played, got.Map, want)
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
	want := 1 + 0 + 1.0*2.0/3.0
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
	if !near(a.Played, 8*6.0/9.0) {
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
	if len(ag.Map) != 2 || !near(ag.Map[1], 8) || math.Abs(ag.Played[1]-4*2.0/3.0) > 0.01 {
		t.Fatalf("%+v", ag)
	}
	if st.JSON() == "" {
		t.Fatal("empty json")
	}
}
