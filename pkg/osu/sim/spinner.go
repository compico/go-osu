package sim

import (
	"math"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

// Spinners are judged by the turns that the cursor makes around the centre of
// the playfield while the spinner is on. The rules are the ones of the game
// (stable, osu!lazer), checked on the .osg logs of 3600 spinners of real
// replays:
//   - the turns needed are (duration in seconds) * (turns per second) + 0.5 cut to
//     a whole number, the turns per second are 1.5 at OD 0, 2.5 at OD 5 and 3.75
//     at OD 10 (the 90, 150 and 225 rpm of lazer);
//   - the turns that the game counts are those of the cursor, multiplied by the
//     clock rate (DT 1.5, HT 0.75), less spinSpinUp: the game does not count
//     the first half turn;
//   - a spinner that needs no turns is a 300; the result is a 300 for all the
//     turns needed, a 100 for one less, a 50 for a quarter of them, a miss
//     otherwise.
//
// A spinner that is a miss breaks the combo, any other result adds one to it.

// spinSpinUp is the turns that the game does not count at the start of a
// spinner.
const spinSpinUp = 0.5

// spinNeededRound is added to the turns needed before they are cut to a whole
// number (the osu-wiki says: duration * rate + 0.5).
const spinNeededRound = 0.5

// spinnerCenter is the centre of the playfield in osu! pixels.
var spinnerCenter = [2]float64{256, 192}

// SpinnerResult is the result of one spinner.
type SpinnerResult struct {
	// Index is the index of the object in the beatmap.
	Index int
	// Turns the cursor made (without the rate), and Needed to get a 300.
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
		return 2.5 + (3.75-2.5)*(od-5)/5
	case od < 5:
		return 2.5 - (2.5-1.5)*(5-od)/5
	}
	return 2.5
}

// spinnerResult judges a spinner from the start to the end (in ms of the map).
func spinnerResult(index int, start, end, od, rate float64, frames []replay.Frame) SpinnerResult {
	r := SpinnerResult{Index: index, OD: od, Duration: end - start}
	r.Needed = int((end-start)/1000*spinnerTurnsPerSecond(od) + spinNeededRound + 1e-4)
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
	counted := r.Turns*rate - spinSpinUp
	needed := float64(r.Needed)
	switch {
	case r.Needed == 0 || counted >= needed:
		r.Result = Great
	case counted >= needed-1:
		r.Result = Ok
	case counted >= needed/4:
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
		r := spinnerResult(i, float64(ho.Time), float64(ho.EndTime), od, j.Rate, frames)
		j.Spinners = append(j.Spinners, r)
		j.Events = append(j.Events, Event{Time: float64(ho.EndTime), Object: i, Part: PartSpinner, Hit: r.Result != Miss, Judged: true, Result: r.Result})
	}
}
