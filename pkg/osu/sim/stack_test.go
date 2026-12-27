package sim

import (
	"math"
	"testing"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

func TestStackOffsets(t *testing.T) {
	// Three circles at one place, 80 ms apart (AR 5: 1200 ms * leniency 0.5 is
	// the time within which they stack): heights 2, 1, 0, CS 4: scale 0.57.
	m := newMap(circle(1000, 100, 100), circle(1080, 100, 100), circle(1160, 100, 100), circle(5000, 100, 100))
	m.StackLeniency = 0.5
	m.ApproachRate = 5
	off := stackOffsets(m, timingStates(m.TimingPoints), 4, 5)
	want := []float64{2 * 0.57 * -6.4, 0.57 * -6.4, 0, 0}
	for i := range want {
		if math.Abs(off[i]-want[i]) > 1e-9 {
			t.Fatalf("%d: %v, want %v", i, off, want)
		}
	}
	// Too far apart in space: no stack.
	m = newMap(circle(1000, 100, 100), circle(1080, 110, 100))
	m.StackLeniency, m.ApproachRate = 0.5, 5
	if off := stackOffsets(m, timingStates(m.TimingPoints), 4, 5); off[0] != 0 || off[1] != 0 {
		t.Fatalf("%v", off)
	}
}

func TestStackedObjectIsHitWhereItIsDrawn(t *testing.T) {
	m := newMap(circle(1000, 100, 100), circle(1080, 100, 100))
	m.StackLeniency, m.ApproachRate = 0.5, 5
	// The first one is moved by 0.57*6.4 = 3.65 px up and left; a click 40 px
	// below the real place is 40+3.65 away on y from it: out; one at its drawn
	// place is in.
	j := Judge(m, 0, click(1000, 100-3.648, 100-3.648))
	if !j.Hits[0].Clicked || j.Hits[0].Distance > 1e-3 {
		t.Fatalf("%+v", j.Hits[0])
	}
	// 36 px below the drawn place is inside the radius (36.48); 36 below the
	// real place would be 39.6 from the drawn one: out.
	j = Judge(m, 0, click(1000, 100-3.648, 100-3.648+36))
	if !j.Hits[0].Clicked {
		t.Fatalf("%+v", j.Hits[0])
	}
	j = Judge(m, 0, click(1000, 100, 100+36))
	if j.Hits[0].Clicked {
		t.Fatalf("%+v", j.Hits[0])
	}
}

// With HR the objects are flipped, the stack of a circle still moves it up and left
// (labs V and X, stable: a stack of 10 circles, the first one is 28 px off).
func TestStackWithHR(t *testing.T) {
	var objs []osu.HitObject
	for i := 0; i < 12; i++ {
		objs = append(objs, circle(1000+100*i, 100, 100))
	}
	m := newMap(append(objs, circle(9000, 100, 100))...)
	m.StackLeniency = 1
	j := Judge(m, osu.HR, nil)
	off := j.stack[0]
	// A click at the flipped place of the first circle, moved up and left, hits it.
	x, y := 100+off, 384-100+off
	frames := []replay.Frame{
		{Time: 990, X: float32(x), Y: float32(y)},
		{Time: 1000, X: float32(x), Y: float32(y), Keys: replay.M1},
		{Time: 1020, X: float32(x), Y: float32(y)},
	}
	if got := Judge(m, osu.HR, frames).Hits[0].Result; got == Miss {
		t.Errorf("the click at the stacked place of the circle: %v", got)
	}
	// the place that the stack would have if it were flipped too is a miss
	y = 384 - 100 - off
	for i := range frames {
		frames[i].Y = float32(y)
	}
	if got := Judge(m, osu.HR, frames).Hits[0].Result; got != Miss {
		t.Errorf("the click at the flipped stack: %v", got)
	}
}

// With HR a stacked slider also moves up and left after the flip (lab Y, stable):
// the cursor on the slider that is moved so, hits the head and follows it.
func TestSliderStackWithHR(t *testing.T) {
	bm := sliderMap(1)
	for i := 0; i < 8; i++ {
		bm.HitObjects = append(bm.HitObjects, circle(2200+80*i, 100, 100))
	}
	bm.StackLeniency = 1
	j := Judge(bm, osu.HR, nil)
	off := j.stack[0]
	if off > -20 {
		t.Fatalf("the stack of the slider: %v", off)
	}
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], true)
	s.offset = off
	var frames []replay.Frame
	for tm := int32(990); tm <= int32(s.end())+50; tm += 10 {
		b := s.ballAt(float64(tm))
		f := replay.Frame{Time: tm, X: float32(b.X), Y: float32(b.Y)}
		if tm <= 2100 {
			f.Keys = replay.M1
		}
		frames = append(frames, f)
	}
	if h := Judge(bm, osu.HR, frames).Hits[0]; h.Final != Great {
		t.Fatalf("%+v", h)
	}
	// the place that is flipped together with the stack is a miss
	for i := range frames {
		frames[i].Y = float32(2*(384-100)-2*off) - frames[i].Y
	}
	if h := Judge(bm, osu.HR, frames).Hits[0]; h.Final == Great {
		t.Fatalf("flipped stack: %+v", h)
	}
}

// A map of format below 6 is stacked by the old algorithm: circles that lie at
// the end of one span of a slider (the slider has 2 spans, so it ends at its
// head) are moved down and right, the later the more (replays of a map of
// format v5, a stack of 12 circles).
func TestStackOldFormat(t *testing.T) {
	sl := sliderMap(2).HitObjects[0]
	mk := func(format int) *osu.Beatmap {
		m := sliderMap(2)
		m.HitObjects = []osu.HitObject{sl, circle(3100, 200, 100), circle(3180, 200, 100), circle(3260, 200, 100)}
		m.StackLeniency, m.ApproachRate, m.Format = 0.5, 5, format
		return m
	}
	m := mk(5)
	off := stackOffsets(m, timingStates(m.TimingPoints), 4, 5)
	u := 0.57 * -6.4
	want := []float64{0, -1 * u, -2 * u, -3 * u}
	for i := range want {
		if math.Abs(off[i]-want[i]) > 1e-9 {
			t.Fatalf("v5: %v, want %v", off, want)
		}
	}
	// The new algorithm: the earlier circle is higher in the stack.
	m = mk(14)
	off = stackOffsets(m, timingStates(m.TimingPoints), 4, 5)
	want = []float64{0, 2 * u, u, 0}
	for i := range want {
		if math.Abs(off[i]-want[i]) > 1e-9 {
			t.Fatalf("v14: %v, want %v", off, want)
		}
	}
}
