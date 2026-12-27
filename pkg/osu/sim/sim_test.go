package sim

import (
	"math"
	"testing"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/vector2d"
)

// OD 5: windows 50 / 100 / 150; CS 4: radius 36.48.
func newMap(objs ...osu.HitObject) *osu.Beatmap {
	return &osu.Beatmap{CircleSize: 4, OverallDifficulty: 5, HitObjects: objs}
}

func circle(t int, x, y float64) osu.HitObject {
	return osu.HitObject{Time: t, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: x, Y: y}}
}

func click(t int32, x, y float32) []replay.Frame {
	return []replay.Frame{{Time: t, X: x, Y: y, Keys: replay.M1 | replay.K1}, {Time: t + 20, X: x, Y: y}}
}

func cat(parts ...[]replay.Frame) []replay.Frame {
	var out []replay.Frame
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestWindows(t *testing.T) {
	for _, c := range []struct {
		off  int32
		want Result
	}{{0, Great}, {49, Great}, {-49, Great}, {50, Ok}, {-50, Ok}, {99, Ok}, {100, Meh}, {-100, Meh}, {149, Meh}, {-149, Meh}, {-150, Miss}} {
		j := Judge(newMap(circle(1000, 100, 100)), 0, click(1000+c.off, 100, 100))
		if len(j.Hits) != 1 || j.Hits[0].Result != c.want || !j.Hits[0].Clicked {
			t.Errorf("offset %d: %+v, want %v", c.off, j.Hits, c.want)
		}
		if j.Hits[0].Error != float64(c.off) {
			t.Errorf("offset %d: error %v", c.off, j.Hits[0].Error)
		}
	}
}

// A click as late as the window of the 50 is a miss (checked in the game with
// a replay made for that).
func TestLateEdge(t *testing.T) {
	j := Judge(newMap(circle(1000, 100, 100)), 0, click(1150, 100, 100))
	if j.Hits[0].Result != Miss {
		t.Errorf("%+v, want a miss", j.Hits)
	}
}

func TestMissCases(t *testing.T) {
	m := newMap(circle(1000, 100, 100))
	// Too late: the window has passed.
	if h := Judge(m, 0, click(1151, 100, 100)).Hits[0]; h.Result != Miss || h.Clicked {
		t.Errorf("late: %+v", h)
	}
	// Outside the radius.
	if h := Judge(m, 0, click(1000, 100+37, 100)).Hits[0]; h.Result != Miss || h.Clicked {
		t.Errorf("far: %+v", h)
	}
	// Just inside the radius.
	if h := Judge(m, 0, click(1000, 100+36, 100)).Hits[0]; h.Result != Great {
		t.Errorf("near: %+v", h)
	}
	// Early, on the object: a miss with a click.
	if h := Judge(m, 0, click(800, 100, 100)).Hits[0]; h.Result != Miss || !h.Clicked {
		t.Errorf("early: %+v", h)
	}
	// Too early to count.
	if h := Judge(m, 0, click(500, 100, 100)).Hits[0]; h.Result != Miss || h.Clicked {
		t.Errorf("way early: %+v", h)
	}
	// No frames.
	if h := Judge(m, 0, nil).Hits[0]; h.Result != Miss {
		t.Errorf("none: %+v", h)
	}
}

func TestHeldKeyIsOneClick(t *testing.T) {
	m := newMap(circle(1000, 100, 100), circle(1100, 100, 100))
	frames := []replay.Frame{
		{Time: 1000, X: 100, Y: 100, Keys: replay.M1 | replay.K1},
		{Time: 1100, X: 100, Y: 100, Keys: replay.M1 | replay.K1}, // still held
		{Time: 1200, X: 100, Y: 100},
	}
	j := Judge(m, 0, frames)
	if j.Hits[0].Result != Great || j.Hits[1].Result != Miss {
		t.Fatalf("%+v", j.Hits)
	}
	// Alternating keys: the second key is a click.
	frames = []replay.Frame{
		{Time: 1000, X: 100, Y: 100, Keys: replay.M1 | replay.K1},
		{Time: 1100, X: 100, Y: 100, Keys: replay.M1 | replay.K1 | replay.M2 | replay.K2},
	}
	j = Judge(m, 0, frames)
	if j.Hits[0].Result != Great || j.Hits[1].Result != Great {
		t.Fatalf("%+v", j.Hits)
	}
}

func TestNoteLock(t *testing.T) {
	// Two objects 60 ms apart in different places (OD 5: the 50 window is 150 ms).
	m := newMap(circle(1000, 100, 100), circle(1060, 300, 300))
	// The first one is not hit and its window has not passed: it locks the
	// second, a click on the second is ignored. (Both are misses.)
	j := Judge(m, 0, click(1040, 300, 300))
	if j.Hits[0].Result != Miss || j.Hits[1].Result != Miss || j.Hits[1].Clicked {
		t.Fatalf("locked after its time: %+v", j.Hits)
	}
	// The same before its time.
	j = Judge(m, 0, click(990, 300, 300))
	if j.Hits[1].Result != Miss {
		t.Fatalf("locked: %+v", j.Hits)
	}
	// When the window of the first one has passed (it is a miss), the second is free.
	j = Judge(m, 0, click(1155, 300, 300))
	if j.Hits[0].Result != Miss || j.Hits[1].Result != Ok || !j.Hits[1].Clicked {
		t.Fatalf("free: %+v", j.Hits)
	}
}

func TestOnClickGoesToTheRightOne(t *testing.T) {
	// Stacked circles: one click hits the first only.
	m := newMap(circle(1000, 100, 100), circle(1050, 100, 100))
	j := Judge(m, 0, click(1000, 100, 100))
	if j.Hits[0].Result != Great || j.Hits[1].Result != Miss {
		t.Fatalf("%+v", j.Hits)
	}
}

func TestSpinnersAreSkipped(t *testing.T) {
	m := newMap(osu.HitObject{Time: 500, Type: osu.HitSpinner, EndTime: 900}, circle(1000, 100, 100))
	j := Judge(m, 0, click(1000, 100, 100))
	if len(j.Hits) != 1 || j.Hits[0].Index != 1 || j.Hits[0].Result != Great {
		t.Fatalf("%+v", j.Hits)
	}
}

func TestSliderHeads(t *testing.T) {
	m := newMap(osu.HitObject{Time: 1000, Type: osu.HitSlider, Pos: vector2d.Vector2dd{X: 100, Y: 100}})
	j := Judge(m, 0, click(1010, 100, 100))
	if !j.Hits[0].Slider || j.Hits[0].Result != Great {
		t.Fatalf("%+v", j.Hits)
	}
	if s := j.Stats(true); s.Great != 0 || s.Errors != 0 {
		t.Fatalf("circles only: %+v", s)
	}
	if s := j.Stats(false); s.Great != 1 || s.Errors != 1 {
		t.Fatalf("all: %+v", s)
	}
}

func TestMods(t *testing.T) {
	m := newMap(circle(1000, 100, 100))
	// HR: the object is at y=284 and CS 5.2, OD 7.
	hr := Judge(m, osu.HR, click(1000, 100, 284))
	if hr.Hits[0].Result != Great {
		t.Fatalf("HR flip: %+v", hr.Hits)
	}
	if math.Abs(hr.Radius-(54.4-4.48*5.2)) > 1e-9 || math.Abs(hr.Window300-(80-6*7)) > 1e-9 {
		t.Fatalf("HR: %+v", hr)
	}
	if Judge(m, 0, click(1000, 100, 284)).Hits[0].Result != Miss {
		t.Fatal("no flip without HR")
	}
	// DT: the windows stay the same in map time, errors are in game time.
	dt := Judge(m, osu.DT, click(1030, 100, 100))
	if dt.Hits[0].Result != Great || dt.Hits[0].Error != 20 {
		t.Fatalf("DT: %+v", dt.Hits)
	}
	if Judge(m, osu.DT, click(1060, 100, 100)).Hits[0].Result == Great {
		t.Fatal("DT: window must not be scaled by the rate")
	}
	ez := Judge(m, osu.EZ, nil)
	if math.Abs(ez.Window50-(200-10*2.5)) > 1e-9 {
		t.Fatalf("EZ: %+v", ez)
	}
	// HR caps at 10.
	big := &osu.Beatmap{CircleSize: 9, OverallDifficulty: 9}
	if j := Judge(big, osu.HR, nil); math.Abs(j.Radius-(54.4-44.8)) > 1e-9 || math.Abs(j.Window300-20) > 1e-9 {
		t.Fatalf("cap: %+v", j)
	}
}

func TestStats(t *testing.T) {
	m := newMap(circle(1000, 100, 100), circle(2000, 100, 100), circle(3000, 100, 100), circle(4000, 100, 100))
	j := Judge(m, 0, cat(click(990, 100, 100), click(2020, 100, 100), click(2990, 100, 100)))
	s := j.Stats(false)
	if s.Great != 3 || s.Miss != 1 || s.Errors != 3 || s.MinError != -10 || s.MaxError != 20 {
		t.Fatalf("%+v", s)
	}
	if s.MeanEarly != -10 || s.MeanLate != 20 {
		t.Fatalf("early %v late %v", s.MeanEarly, s.MeanLate)
	}
	if math.Abs(s.MeanError-(-10+20-10)/3.0) > 1e-9 {
		t.Fatalf("mean %v", s.MeanError)
	}
	// errors -10, 20, -10: std = sqrt(((-10)^2*2 + 20^2)/3 - 0) = sqrt(200)
	if math.Abs(s.UnstableRate-10*math.Sqrt(200)) > 1e-9 {
		t.Fatalf("ur %v", s.UnstableRate)
	}
	if (Judgement{}).Stats(false).UnstableRate != 0 {
		t.Fatal("empty")
	}
}

func TestResultString(t *testing.T) {
	if Great.String() != "300" || Miss.String() != "miss" {
		t.Fatal("string")
	}
}

// A click that is not on the first object that waits for a hit does not hit
// a later one, even when it is on it and the first object's time has passed:
// the later one stays locked until the window of the first has passed (the
// game gave a miss at that moment, the click before it was lost).
func TestLaterObjectIsLockedUntilTheWindowOfTheEarlierPassed(t *testing.T) {
	m := newMap(circle(1000, 100, 100), circle(1050, 300, 300))
	j := Judge(m, 0, click(1040, 300, 300))
	if j.Hits[0].Result != Miss || j.Hits[1].Result != Miss || j.Hits[1].Clicked {
		t.Fatalf("%+v", j.Hits)
	}
	// A click on the first one still hits it, and then the second is free.
	j = Judge(m, 0, cat(click(1010, 100, 100), click(1050, 300, 300)))
	if j.Hits[0].Result != Great || j.Hits[1].Result != Great {
		t.Fatalf("%+v", j.Hits)
	}
}

// The game cuts the windows to whole milliseconds: OD 9.3 gives 24, 65, 107
// and not 24.2, 65.6, 107.
func TestWindowsAreWholeMilliseconds(t *testing.T) {
	m := newMap(circle(1000, 100, 100))
	m.OverallDifficulty = 9.3
	j := Judge(m, 0, nil)
	if j.Window300 != 24 || j.Window100 != 65 || j.Window50 != 107 {
		t.Fatalf("%v %v %v", j.Window300, j.Window100, j.Window50)
	}
	// An error of 24 ms is not a 300, 23 is.
	if r := Judge(m, 0, click(1024, 100, 100)).Hits[0].Result; r != Ok {
		t.Fatalf("24 ms: %v", r)
	}
	if r := Judge(m, 0, click(1023, 100, 100)).Hits[0].Result; r != Great {
		t.Fatalf("23 ms: %v", r)
	}
}

// A head clicked too early is lost when its window ends, not at the click
// (lab K with the tosu stream: the combo broke after the head, not at the click).
func TestEarlyClickBreaksAtTheEndOfTheWindow(t *testing.T) {
	m := newMap(osu.HitObject{Time: 1000, Type: osu.HitSlider, Pos: vector2d.Vector2dd{X: 100, Y: 100}})
	j := Judge(m, 0, click(700, 100, 100))
	if !j.Hits[0].Clicked || j.Hits[0].Result != Miss {
		t.Fatalf("%+v", j.Hits)
	}
	if got := j.Events[0].Time; got != 1150 {
		t.Errorf("head lost at %v, want 1150", got)
	}
}

// A circle that is clicked too early is a miss at the click (the .osg of the
// game has it there), not at the end of its window.
func TestEarlyClickOnCircleIsMissAtClick(t *testing.T) {
	m := newMap(osu.HitObject{Time: 1000, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 100, Y: 100}})
	j := Judge(m, 0, click(700, 100, 100))
	if !j.Hits[0].Clicked || j.Hits[0].Result != Miss {
		t.Fatalf("%+v", j.Hits)
	}
	if got := j.Events[0].Time; got != 700 {
		t.Errorf("miss at %v, want 700", got)
	}
}

// Labs AC and AD: the game takes a click up to 1.0004 R from the centre.
func TestRadiusSlack(t *testing.T) {
	for _, c := range []struct {
		d    float32
		want Result
	}{{0, Great}, {0.008, Great}, {0.02, Miss}, {0.5, Miss}} {
		x := float32(100+36.48) + c.d // CS 4: radius 36.48
		j := Judge(newMap(circle(1000, 100, 100)), 0, click(1000, x, 100))
		if j.Hits[0].Result != c.want {
			t.Errorf("%v px outside: %v, want %v", c.d, j.Hits[0].Result, c.want)
		}
	}
}

// Lab AD: at CS 7 (radius 23.04) 0.01 px outside is already a miss, so the slack is in
// parts of the radius, not in pixels.
func TestRadiusSlackIsRelative(t *testing.T) {
	for _, c := range []struct {
		d    float32
		want Result
	}{{0.005, Great}, {0.01, Miss}} {
		bm := newMap(circle(1000, 100, 100))
		bm.CircleSize = 7
		x := float32(100+23.04) + c.d
		if got := Judge(bm, 0, click(1000, x, 100)).Hits[0].Result; got != c.want {
			t.Errorf("%v px outside at CS 7: %v, want %v", c.d, got, c.want)
		}
	}
}

// Labs AE and AF: a click on the circle that is 399 ms early is a miss, 400 ms is not, and
// DT does not move that (the click on time after it is a 300).
func TestEarlyMissWindow(t *testing.T) {
	for _, c := range []struct {
		mods osu.Mod
		e    int32
		want Result
	}{{0, 399, Miss}, {0, 400, Great}, {osu.DT, 399, Miss}, {osu.DT, 400, Great}, {osu.DT, 600, Great}} {
		bm := newMap(circle(2000, 100, 100))
		frames := append(click(2000-c.e, 100, 100), click(2000, 100, 100)...)
		if got := Judge(bm, c.mods, frames).Hits[0].Result; got != c.want {
			t.Errorf("mods %v, %d ms early: %v, want %v", c.mods, c.e, got, c.want)
		}
	}
}
