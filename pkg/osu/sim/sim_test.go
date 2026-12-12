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
	}{{0, Great}, {49, Great}, {-49, Great}, {50, Ok}, {-50, Ok}, {99, Ok}, {100, Meh}, {-100, Meh}, {150, Meh}, {-150, Meh}} {
		j := Judge(newMap(circle(1000, 100, 100)), 0, click(1000+c.off, 100, 100))
		if len(j.Hits) != 1 || j.Hits[0].Result != c.want || !j.Hits[0].Clicked {
			t.Errorf("offset %d: %+v, want %v", c.off, j.Hits, c.want)
		}
		if j.Hits[0].Error != float64(c.off) {
			t.Errorf("offset %d: error %v", c.off, j.Hits[0].Error)
		}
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
	// Two objects 60 ms apart in different places. A click at the second one
	// at 1010 is for the second: the first has not come yet, so it is locked.
	m := newMap(circle(1000, 100, 100), circle(1060, 300, 300))
	j := Judge(m, 0, click(1040, 300, 300))
	if j.Hits[0].Result != Miss || j.Hits[1].Result != Great {
		// the first object time has passed? 1040 > 1000: so it is passed, click is for the second
		t.Fatalf("%+v", j.Hits)
	}
	// A click before the first one's time is locked out of the second.
	j = Judge(m, 0, click(990, 300, 300))
	if j.Hits[1].Result != Miss {
		t.Fatalf("locked: %+v", j.Hits)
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
	// DT: windows are 1.5 times longer in map time, errors are in game time.
	dt := Judge(m, osu.DT, click(1060, 100, 100))
	if dt.Hits[0].Result != Great || dt.Hits[0].Error != 40 {
		t.Fatalf("DT: %+v", dt.Hits)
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

// 1-2: the second is hit first, well timed, after the first one's time has
// passed. The first is a miss at once, a later click on it does not hit it.
func TestHittingALaterObjectMissesTheEarlier(t *testing.T) {
	m := newMap(circle(1000, 100, 100), circle(1050, 300, 300))
	frames := cat(click(1040, 300, 300), click(1060, 100, 100))
	j := Judge(m, 0, frames)
	if j.Hits[0].Result != Miss || j.Hits[0].Clicked {
		t.Fatalf("first: %+v", j.Hits[0])
	}
	if j.Hits[1].Result != Great || j.Hits[1].Time != 1040 {
		t.Fatalf("second: %+v", j.Hits[1])
	}
	// Three in a row: hitting the third misses both before it.
	m = newMap(circle(1000, 100, 100), circle(1030, 200, 200), circle(1060, 300, 300))
	j = Judge(m, 0, click(1060, 300, 300))
	if j.Hits[0].Result != Miss || j.Hits[1].Result != Miss || j.Hits[2].Result != Great {
		t.Fatalf("%+v", j.Hits)
	}
	if len(j.Hits) != 3 {
		t.Fatalf("every object is judged once: %+v", j.Hits)
	}
}
