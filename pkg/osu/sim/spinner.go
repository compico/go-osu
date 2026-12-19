package sim

import (
	"math"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

// Spinners are judged by the number of turns that the cursor makes around the
// centre of the playfield while the spinner is on. The rules are the ones of
// osu!lazer for the legacy scoring, they fit the only spinner checked so far
// (a 300 with 5.8 turns where 4 are needed), the thresholds of a 100 and a 50
// are not checked yet:
//   - the turns needed are (duration in seconds) * (turns per second) cut to
//     a whole number, the turns per second are 1.5 at OD 0, 2.5 at OD 5 and
//     3.5 at OD 10, as the game gives them;
//   - the result is a 300 for all the turns, a 100 for more than 0.9 of them, a
//     50 for more than 0.75 of them, a miss otherwise.
//
// A spinner that is a miss breaks the combo, any other result adds one to it.

// spinnerCenter is the centre of the playfield in osu! pixels.
var spinnerCenter = [2]float64{256, 192}

// SpinnerResult is the result of one spinner.
type SpinnerResult struct {
	// Index is the index of the object in the beatmap.
	Index int
	// Turns the cursor made, and Needed to get a 300.
	Turns  float64
	Needed int
	Result Result
	// OD (with the mods) and Duration in ms of the spinner.
	OD       float64
	Duration float64
}

// spinnerTurnsPerSecond is the least rate of turns for a 300.
func spinnerTurnsPerSecond(od float64) float64 {
	switch {
	case od > 5:
		return 2.5 + (3.5-2.5)*(od-5)/5
	case od < 5:
		return 2.5 - (2.5-1.5)*(5-od)/5
	}
	return 2.5
}

// spinnerResult judges a spinner from the start to the end (in ms of the map).
func spinnerResult(index int, start, end, od float64, frames []replay.Frame) SpinnerResult {
	r := SpinnerResult{Index: index, OD: od, Duration: end - start}
	r.Needed = int((end - start) / 1000 * spinnerTurnsPerSecond(od))
	tr := newTrack(frames)
	var prev float64
	have := false
	for _, f := range tr.frames {
		t := float64(f.Time)
		if t > end {
			break
		}
		a := math.Atan2(float64(f.Y)-spinnerCenter[1], float64(f.X)-spinnerCenter[0])
		if have && t >= start {
			d := a - prev
			for d > math.Pi {
				d -= 2 * math.Pi
			}
			for d < -math.Pi {
				d += 2 * math.Pi
			}
			r.Turns += math.Abs(d) / (2 * math.Pi)
		}
		prev, have = a, true
	}
	progress := 1.0
	if r.Needed > 0 {
		progress = r.Turns / float64(r.Needed)
	}
	switch {
	case progress >= 1:
		r.Result = Great
	case progress > 0.9:
		r.Result = Ok
	case progress > 0.75:
		r.Result = Meh
	default:
		r.Result = Miss
	}
	return r
}

// judgeSpinners judges the spinners of the map and puts them into the events.
func (j *Judgement) judgeSpinners(bm *osu.Beatmap, od float64, frames []replay.Frame) {
	for i, ho := range bm.HitObjects {
		if !ho.Type.IsHitSpinner() {
			continue
		}
		r := spinnerResult(i, float64(ho.Time), float64(ho.EndTime), od, frames)
		j.Spinners = append(j.Spinners, r)
		j.Events = append(j.Events, Event{Time: float64(ho.EndTime), Object: i, Part: PartSpinner, Hit: r.Result != Miss, Judged: true, Result: r.Result})
	}
}
