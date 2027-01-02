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

func TestMissesPenalizeTheSkill(t *testing.T) {
	r := all(Great)
	r[3], r[4], r[5], r[6], r[7] = Miss, Miss, Miss, Miss, Miss
	in := input(r)
	a := find(t, Compute(in), "agility")
	// 5 misses of 10 and 5 great: the accuracy is 0.5.
	want := 8 * MissPenalty(5, DifficultStrainCount(in.Curves.Agility)) * 0.5
	if !near(a.Map, 8) || !near(a.Played, want) {
		t.Fatalf("map %v played %v, want %v", a.Map, a.Played, want)
	}
	// The curve still shows where: at the peak (5 s) nothing was played.
	if got := a.Curve[1].Played; !near(got, 0) {
		t.Errorf("the point at the peak = %v", got)
	}
}

// A full combo is not penalized, and the first miss is a step down.
func TestFullComboHasNoPenaltyAndTheFirstMissIsAStep(t *testing.T) {
	fc := all(Great)
	fc[0] = Ok // not perfect, but no miss
	one := all(Great)
	one[0] = Miss
	in := input(fc)
	d := DifficultStrainCount(in.Curves.Agility)
	gotFC := find(t, Compute(in), "agility").Played
	if want := 8 * (6*9 + 2.0) / 60; !near(gotFC, want) {
		t.Fatalf("full combo: %v, want %v", gotFC, want)
	}
	gotMiss := find(t, Compute(input(one)), "agility").Played
	want := 8 * MissPenalty(1, d) * (6 * 9.0 / 60)
	if !near(gotMiss, want) || gotMiss > gotFC*0.93 {
		t.Fatalf("one miss: %v, want %v (full combo %v)", gotMiss, want, gotFC)
	}
}

func TestMissPenalty(t *testing.T) {
	if MissPenalty(0, 50) != 1 {
		t.Error("no misses, no penalty")
	}
	// 0.93 / (misses / (4 ln(strains)) + 1)
	if got, want := MissPenalty(10, 20), 0.93/(10/(4*math.Log(20))+1); !near(got, want) {
		t.Errorf("penalty %v, want %v", got, want)
	}
	if MissPenalty(1, 50) >= 0.93 {
		t.Error("the first miss is at least 7%")
	}
	if !(MissPenalty(5, 50) < MissPenalty(1, 50)) {
		t.Error("more misses, more penalty")
	}
	if !(MissPenalty(5, 200) > MissPenalty(5, 20)) {
		t.Error("more difficult strains, a miss costs less")
	}
	if MissPenalty(3, 0) != 0 || MissPenalty(3, 1) != 0 {
		t.Error("nothing to spread the misses over")
	}
}

func TestDifficultStrainCount(t *testing.T) {
	var flat, spike []skills.StrainPoint
	for i := 0; i < 50; i++ {
		flat = append(flat, skills.StrainPoint{Time: i * 400, Value: 10})
		v := 1.0
		if i == 25 {
			v = 10
		}
		spike = append(spike, skills.StrainPoint{Time: i * 400, Value: v})
	}
	if got := DifficultStrainCount(flat); math.Abs(got-50*(1/(1+math.Exp(-6)))) > 1e-9 {
		t.Errorf("flat = %v", got)
	}
	if got := DifficultStrainCount(spike); got < 1 || got > 3 {
		t.Errorf("spike = %v, want about one", got)
	}
	if DifficultStrainCount(nil) != 0 {
		t.Error("no curve, no strains")
	}
}

func TestMissesAwayFromThePeakStillCount(t *testing.T) {
	r := all(Great)
	r[0], r[1] = Miss, Miss
	in := input(r)
	a := find(t, Compute(in), "agility")
	// lazer does not look where the misses are: 2 misses, 8 of 10 great.
	want := 8 * MissPenalty(2, DifficultStrainCount(in.Curves.Agility)) * 0.8
	if !near(a.Played, want) {
		t.Fatalf("played %v, want %v", a.Played, want)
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
	if got := a.Curve[0].Played; !near(got, 8*6.0/9.0) {
		t.Fatalf("the point = %v", got)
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

// A play is scaled by its accuracy, like in lazer.
func TestAccuracyScalesTheSkill(t *testing.T) {
	r := all(Ok) // all 100s: no misses, the accuracy is 2/6
	a := find(t, Compute(input(r)), "agility")
	if !near(a.Played, 8.0/3.0) {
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
	// the neighbours: (0.5 + 0)/2
	if want := 8 * 0.25; !near(a.Curve[0].Played, want) {
		t.Fatalf("the point = %v, want %v", a.Curve[0].Played, want)
	}
}
