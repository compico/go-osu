package sim

import (
	"math"
	"testing"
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
