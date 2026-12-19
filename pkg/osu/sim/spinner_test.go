package sim

import (
	"math"
	"testing"

	"github.com/compico/go-osu/pkg/osu/replay"
)

// spin makes frames of a cursor that turns around the centre with the given
// turns per second from 0 to 3000 ms, a frame every 10 ms.
func spin(perSecond float64) []replay.Frame {
	var fr []replay.Frame
	for t := int32(0); t <= 3000; t += 10 {
		a := 2 * math.Pi * perSecond * float64(t) / 1000
		fr = append(fr, replay.Frame{Time: t, X: float32(256 + 100*math.Cos(a)), Y: float32(192 + 100*math.Sin(a))})
	}
	return fr
}

func TestSpinnerTurnsPerSecond(t *testing.T) {
	for od, want := range map[float64]float64{0: 1.5, 5: 2.5, 10: 3.75, 7.5: 3.125, 2.5: 2.0} {
		if got := spinnerTurnsPerSecond(od); math.Abs(got-want) > 1e-9 {
			t.Errorf("OD %v: %v, want %v", od, got, want)
		}
	}
}

func TestSpinnerResult(t *testing.T) {
	// 2 s at OD 5: 5 turns needed.
	for _, c := range []struct {
		perSecond float64
		want      Result
	}{{3.5, Great}, {3, Great}, {2.5, Ok}, {2.0, Meh}, {1.5, Meh}, {0.5, Miss}, {0, Miss}} {
		r := spinnerResult(0, 500, 2500, 5, 1, spin(c.perSecond))
		if r.Needed != 5 || r.Result != c.want {
			t.Errorf("%v turns/s: needed %d, %v turns, %v, want %v", c.perSecond, r.Needed, r.Turns, r.Result, c.want)
		}
	}
	// Turns in the other direction count too, and only the ones in the spinner.
	if r := spinnerResult(0, 500, 2500, 5, 1, spin(-3)); r.Result != Great {
		t.Errorf("backwards: %v", r.Result)
	}
	if r := spinnerResult(0, 500, 2500, 5, 1, spin(3)); math.Abs(r.Turns-6) > 0.1 {
		t.Errorf("turns: %v", r.Turns)
	}
	// DT counts the turns 1.5 times, a spinner that needs no turns is a 300.
	if r := spinnerResult(0, 500, 2500, 5, 1.5, spin(2.5)); r.Result != Great {
		t.Errorf("DT: %v", r.Result)
	}
	if r := spinnerResult(0, 500, 600, 5, 1, spin(0)); r.Needed != 0 || r.Result != Great {
		t.Errorf("short: %v", r.Result)
	}
}
