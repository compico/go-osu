package replaycheck

import (
	"bytes"
	"strings"
	"testing"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/osu/sim"
	"github.com/compico/go-osu/pkg/vector2d"
)

func fixture() (*replay.Replay, *osu.Beatmap) {
	var rp replay.Replay
	rp.PlayerName = "p"
	rp.BeatmapMD5 = "abc"
	rp.Count300, rp.Count100 = 1, 1
	rp.Frames = []replay.Frame{
		{Time: 1010, X: 100, Y: 100, Keys: replay.M1 | replay.K1},
		{Time: 1030},
		{Time: 2090, X: 100, Y: 100, Keys: replay.M2 | replay.K2},
	}
	bm := &osu.Beatmap{CircleSize: 4, OverallDifficulty: 5, HitObjects: []osu.HitObject{
		{Time: 1000, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 100, Y: 100}},
		{Time: 2000, Type: osu.HitSlider, Pos: vector2d.Vector2dd{X: 100, Y: 100}},
		{Time: 3000, Type: osu.HitSpinner, EndTime: 3500},
	}}
	return &rp, bm
}

func TestReport(t *testing.T) {
	rp, bm := fixture()
	var b bytes.Buffer
	if err := report(&b, rp, bm, "abc", nil, false); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"the md5 matches", "1 circles, 1 sliders, 1 spinners",
		"circles and heads", "300 1, 100 1, 50 0, miss 0", "early 0.00 / late 50.00", "min 10.00, max 90.00",
		"circles only", "300 1, 100 0, 50 0, miss 0",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestReportOtherMap(t *testing.T) {
	rp, bm := fixture()
	var b bytes.Buffer
	_ = report(&b, rp, bm, "zzz", nil, false)
	if !strings.Contains(b.String(), "WARNING the md5") {
		t.Fatal(b.String())
	}
}

func TestReportVerboseAndOSG(t *testing.T) {
	rp, bm := fixture()
	rp.Score.Score = 500
	game := &osg.File{
		Events: []osg.Event{{Time: 995, Combo: 1}, {Time: 2010, Combo: 2, Count300: 1}},
		Final:  osg.Final{Score: 400, MaxCombo: 2},
	}
	var b bytes.Buffer
	if err := report(&b, rp, bm, "abc", game, true); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"osg: 2 events", "WARNING the final score", "#0 t=995 (-5) combo 1", "#1 t=2010 (+10) combo 2", "slider"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestNearestWithoutEvents(t *testing.T) {
	if nearest(nil, 5) != "-" || nearest(&osg.File{}, 5) != "-" {
		t.Fatal("expected a dash")
	}
}

func TestRunErrors(t *testing.T) {
	if err := Run(Options{Replay: "none.osr", Map: "none.osu"}, &bytes.Buffer{}); err == nil {
		t.Fatal("missing replay")
	}
}

func TestMatchEvents(t *testing.T) {
	simEvents := []sim.Event{{Time: 100}, {Time: 200.4}, {Time: 300}, {Time: 450}}
	game := []osg.Event{{Time: 101}, {Time: 201}, {Time: 400}, {Time: 450}}
	m, so, go_ := matchEvents(simEvents, game)
	if m != 3 || len(so) != 1 || so[0].Time != 300 || len(go_) != 1 || go_[0] != 2 {
		t.Fatalf("%d %+v %v", m, so, go_)
	}
	// Leftovers on either side.
	m, so, go_ = matchEvents([]sim.Event{{Time: 1}}, []osg.Event{{Time: 1}, {Time: 50}})
	if m != 1 || len(so) != 0 || len(go_) != 1 {
		t.Fatalf("%d %+v %v", m, so, go_)
	}
	m, so, go_ = matchEvents([]sim.Event{{Time: 1}, {Time: 9}}, nil)
	if m != 0 || len(so) != 2 || len(go_) != 0 {
		t.Fatalf("%d %+v %v", m, so, go_)
	}
}

func TestDiffs(t *testing.T) {
	var rp replay.Replay
	rp.Count300, rp.Count100, rp.Count50, rp.CountMiss, rp.MaxCombo = 10, 2, 1, 3, 7
	same := sim.Counts{Great: 10, Ok: 2, Meh: 1, Miss: 3, MaxCombo: 7}
	if d := diffs(same, &rp); len(d) != 0 {
		t.Fatal(d)
	}
	bad := same
	bad.Great, bad.Ok, bad.MaxCombo = 9, 3, 8
	d := diffs(bad, &rp)
	if len(d) != 3 || d[0] != "300: simulation 9, game 10" || d[1] != "100: simulation 3, game 2" || d[2] != "max combo: simulation 8, game 7" {
		t.Fatal(d)
	}
}

func TestDiverge(t *testing.T) {
	simEvents := []sim.Event{
		{Time: 100, Judged: true, Result: sim.Great},
		{Time: 150, Part: sim.PartTick}, // not a judgement
		{Time: 200, Judged: true, Result: sim.Great},
		{Time: 300, Judged: true, Result: sim.Miss},
	}
	game := []osg.Event{
		{Time: 100, Count300: 1},
		{Time: 150, Count300: 1},
		{Time: 200, Count300: 1, Count100: 1}, // the game says 100, the simulation 300
		{Time: 300, Count300: 1, Count100: 1, CountMiss: 1},
	}
	d := diverge(simEvents, game)
	if len(d) != 1 || d[0].Index != 2 || d[0].Sim != [4]int{2, 0, 0, 0} || d[0].Game != [4]int{1, 1, 0, 0} {
		t.Fatalf("%+v", d)
	}
	same := []osg.Event{{Time: 100, Count300: 1}, {Time: 200, Count300: 2}, {Time: 300, Count300: 2, CountMiss: 1}}
	if d := diverge(simEvents, same); len(d) != 0 {
		t.Fatalf("%+v", d)
	}
}
