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
