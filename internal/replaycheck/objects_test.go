package replaycheck

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func TestAlignJudgements(t *testing.T) {
	sim := []float64{100, 200, 300, 400}
	game := []float64{105, 190, 310, 395}
	pairs, ok := alignJudgements(len(sim), len(game), func(i, j int) float64 { return math.Abs(sim[i] - game[j]) })
	if !ok || len(pairs) != 4 {
		t.Fatalf("%v %v", pairs, ok)
	}
	for i, p := range pairs {
		if p != [2]int{i, i} {
			t.Errorf("pair %d: %v", i, p)
		}
	}
}

// One judgement of the game is missing: the others keep their pairs.
func TestAlignJudgementsMissing(t *testing.T) {
	sim := []float64{100, 200, 300, 400}
	game := []float64{100, 300, 400}
	pairs, ok := alignJudgements(len(sim), len(game), func(i, j int) float64 { return math.Abs(sim[i] - game[j]) })
	want := [][2]int{{0, 0}, {2, 1}, {3, 2}}
	if !ok || len(pairs) != len(want) {
		t.Fatalf("%v %v", pairs, ok)
	}
	for i := range want {
		if pairs[i] != want[i] {
			t.Errorf("%v, want %v", pairs, want)
		}
	}
}

func TestStats(t *testing.T) {
	st := NewStats(5, []StatItem{
		{Size: 2, Diffs: []string{"300: simulation 3, game 2", "max combo: simulation 5, game 4"}, Rows: []ObjRow{{Slider: true, Sim: "300", Game: "100"}}},
		{Size: 0, Diffs: []string{"max combo: simulation 5, game 4"}},
		{Failed: true},
	})
	if st.Same != 5 || st.Differ != 2 || st.Failed != 1 || st.SizeSum != 2 || st.ComboDiffer != 2 {
		t.Errorf("%+v", st)
	}
	if st.Kinds["slider 300>100"] != 1 || st.SizeClass["0"] != 1 || st.SizeClass["2-5"] != 1 {
		t.Errorf("%+v", st)
	}
	if !strings.Contains(st.String(), "size sum 2") {
		t.Error(st.String())
	}
}

func TestWriteRows(t *testing.T) {
	var b bytes.Buffer
	err := WriteRows(&b, []ObjRow{{Replay: "ab", Mods: 64, Object: 3, Time: 1000, Slider: true, Sim: "300", Game: "100", Head: "300", Error: -4.26, DistR: 0.5, Parts: 2, PartsHit: 2, Worst: "tail@100:0.40", Tail: "t=98", Prev: "circle@-120", Clicks: "-5:0.30:1", Shape: "P;pts=2;len=105.0;rep=1", Lock: "over=1;dist=0.23"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 2 || lines[1] != "ab,64,3,1000,slider,300,100,300,-4.3,0.50,2,2,tail@100:0.40,,t=98,,,circle@-120,-5:0.30:1,P;pts=2;len=105.0;rep=1,over=1;dist=0.23" {
		t.Errorf("%q", lines)
	}
}

func TestOrderSameRecord(t *testing.T) {
	// The record of the second circle has a 300 and a 100 (the first circle too):
	// the simulation has a 100 for the first one and a 300 for the second one.
	sim := []string{"100", "300", "300"}
	game := []struct {
		time float64
		name string
	}{{4411, "300"}, {4411, "100"}, {4566, "300"}}
	orderSameRecord([][2]int{{0, 0}, {1, 1}, {2, 2}}, func(i int) string { return sim[i] },
		func(j int) (float64, *string) { return game[j].time, &game[j].name })
	for i, want := range []string{"100", "300", "300"} {
		if game[i].name != want {
			t.Errorf("judgement %d: %v, want %v", i, game[i].name, want)
		}
	}
}
