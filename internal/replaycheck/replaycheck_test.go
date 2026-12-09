package replaycheck

import (
	"bytes"
	"strings"
	"testing"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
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
