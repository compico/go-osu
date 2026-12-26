// Package sim replays a score on a beatmap: it matches the key presses and the
// cursor of a replay to the hit objects and says how each of them was hit.
//
// It is osu!standard only. Circles and the heads of sliders are judged by the
// clicks, the rest of a slider (ticks, repeats, end) by following the ball with
// a key held, see slider.go. Spinners are judged by the turns of the cursor,
// see spinner.go.
//
// Rules that were taken from the game and may differ in details (they are the
// first thing to check when a result does not match):
//   - the windows are 80-6*OD (300), 140-8*OD (100) and 200-10*OD (50) ms of
//     the map (not scaled by the clock rate), with OD changed by EZ (x0.5) and HR (x1.4);
//   - a click hits an object when the cursor, at the frame of the click, is
//     within the radius 54.4-4.48*CS (CS changed by EZ and HR) of it;
//   - a click is only for the first object that is not judged (note lock): a
//     later one is free when the window of the earlier has passed;
//   - objects of a stack are moved up and left as in the game;
//   - a click on an object in the miss window before the hit window (400 ms)
//     is a miss for it;
package sim

import (
	"math"
	"sort"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

// Result is the judgement of a hit object.
type Result int

const (
	Miss  Result = iota
	Meh          // 50
	Ok           // 100
	Great        // 300
)

func (r Result) String() string {
	return [...]string{"miss", "50", "100", "300"}[r]
}

// missWindow is how early a click on an object is a miss, in ms.
const missWindow = 400

// sliderHandoff (ms): an object that starts no later than this after the end of
// the previous slider is not blocked by it (lab M: 0 ms is not blocked, 15 ms is).
const sliderHandoff = 8

// lockSlack is how many ms after its window the miss of an object is only
// registered by the game: a click that comes just then is still for it (it is
// not hit, so it locks the next object, and is lost). Checked on real replays:
// the circles that the game missed with a click at the end of the window of the
// previous one (per map the same time after that circle, within 1-3 ms) were
// 419; with 4 ms the clicks 1-4 ms later, that the game accepts, were lost
// too (1163 circles miss>300 instead of 411), so the cutoff is at the first
// of these ms.
const lockSlack = 1

// Hit is what happened to one circle or the head of one slider.
type Hit struct {
	// Index is the index of the object in the beatmap.
	Index  int
	Slider bool
	Result Result
	// Clicked is false when nothing was clicked for the object. A miss that
	// has a click is one that came too early.
	Clicked bool
	// Time is the time of the click in ms of the map; Error is the click minus
	// the time of the object, in ms of the game (the map time divided by the
	// clock rate), as the game shows it. Both are zero without a click.
	Time  int32
	Error float64
	// Distance of the cursor from the object, in osu! pixels.
	Distance float64
	// X, Y is the position of the object (the stack and the flip of the mods).
	X, Y float64
	// Ball is the position of the ball of a slider at a time (nil for others), in
	// osu! pixels of the playfield with the stack and the flip of the mods.
	Ball func(t float64) (x, y float64)
	// End is the end time of a slider.
	End float64
	// Final is the result of the whole object: the one of the circle, or of
	// the slider by its parts (Result is the one of its head only).
	Final Result
	// Parts of a slider, and how many of them are hit; 1 and 0 or 1 for a circle.
	Parts, PartsHit int
}

// Event is the judgement of one part of an object, at the time it is made: the
// click for a circle or a head, the time of a miss, the time of a tick.
type Event struct {
	Time   float64
	Object int
	Part   Part
	Hit    bool
	// Judged is set for the events that settle the result of an object: a
	// circle, and the end of a slider. Result is that result.
	Judged bool
	Result Result
	// For the ticks, repeats and tails of sliders: how far the cursor is from
	// the ball at Time, in osu! pixels, and whether a key is held.
	Distance float64
	Held     bool
	// The ball and the cursor at Time (for the same parts), in osu! pixels.
	BallX, BallY, CursorX, CursorY float64
	// Combo is the combo after the event.
	Combo int
}

// Judgement is the result of a simulation.
type Judgement struct {
	Hits []Hit
	// Spinners are the results of the spinners.
	Spinners []SpinnerResult
	// Events are the judgements of all parts in time order, and MaxCombo
	// is the longest run of hit parts.
	Events   []Event
	MaxCombo int
	// Lost are the clicks that the simulation loses because they come just after the
	// window of an object that was not hit (lockSlack), see LostClick.
	Lost []LostClick
	// Rate is the clock rate of the mods.
	Rate float64
	// Radius of the objects in osu! pixels, and the windows (in ms of the map).
	Radius               float64
	Window300, Window100 float64
	Window50             float64

	stack []float64 // the offset of every hit object because of stacks
	od    float64   // the overall difficulty with the mods
}

// LostClick is a click that the simulation loses, because it comes at the end of the
// window of the circle Holder, that was not hit and locks the objects after it, while
// the circle Next could be hit by it (it is in its window): the rule of lockSlack.
type LostClick struct {
	Holder, Next int
	// Over is the time of the click after the end of the window of Holder, ms.
	Over float64
	// Distance of the click from Next, in osu! pixels.
	Distance float64
}

// Judge matches the frames of a replay to the objects of a map.
// radiusScale is how far outside the radius, in parts of it, the game still counts
// a click as a hit. Labs AC (CS 4) and AD (CS 7), stable: 0.01 px outside is a hit
// at CS 4 (1.00027 R) and a miss at CS 7 (1.00043 R), 0.02 px is a miss at both (the
// positions in the replay are rounded to 0.01); in the replays the clicks that the game
// takes but the radius does not are up to 1.0004 R (the next ones are 1.0008 R and more).
const radiusScale = 1.0004

func Judge(bm *osu.Beatmap, mods osu.Mod, frames []replay.Frame) Judgement {
	cs, od, ar := bm.CircleSize, bm.OverallDifficulty, bm.ApproachRate
	switch {
	case mods&osu.HR != 0:
		cs = math.Min(cs*1.3, 10)
		od = math.Min(od*1.4, 10)
		ar = math.Min(ar*1.4, 10)
	case mods&osu.EZ != 0:
		cs *= 0.5
		od *= 0.5
		ar *= 0.5
	}
	stack := stackOffsets(bm, timingStates(bm.TimingPoints), cs, ar)
	rate := 1.0
	switch {
	case mods&osu.DT != 0:
		rate = 1.5
	case mods&osu.HT != 0:
		rate = 0.75
	}

	j := Judgement{
		Rate:   rate,
		stack:  stack,
		od:     od,
		Radius: 54.4 - 4.48*cs,
		// The game cuts the windows to whole milliseconds before it uses them.
		// They are in ms of the map, the clock rate does not change them (with DT
		// the same window is shorter in real time, which is what the OD shown by
		// the game under DT tells).
		Window300: math.Floor(80 - 6*od),
		Window100: math.Floor(140 - 8*od),
		Window50:  math.Floor(200 - 10*od),
	}

	type object struct {
		index  int
		slider bool
		time   float64
		x, y   float64
		// until is the time after which the object is not hittable any more.
		until float64
		end   float64 // the end of a slider, the time of a circle
	}
	states0 := timingStates(bm.TimingPoints)
	var pending []object
	for i := range bm.HitObjects {
		ho := &bm.HitObjects[i]
		if ho.Type.IsHitSpinner() {
			continue
		}
		y := ho.Pos.Y
		if mods&osu.HR != 0 {
			y = 384 - y
		}
		// The stack moves an object up and left also with HR, after the flip (labs V
		// and X for circles, Y for sliders, all played in stable).
		y += stack[i]
		until := float64(ho.Time) + j.Window50
		end := float64(ho.Time)
		if ho.Type.IsHitSlider() {
			if sl := newSlider(bm, states0, *ho, false); sl != nil {
				end = sl.end()
				if end < until {
					until = end
				}
			}
		}
		pending = append(pending, object{i, ho.Type.IsHitSlider(), float64(ho.Time), ho.Pos.X + stack[i], y, until, end})
	}

	record := func(o object, res Result, clicked bool, f replay.Frame, dist float64) {
		h := Hit{Index: o.index, Slider: o.slider, Result: res, Clicked: clicked, Distance: dist, X: o.x, Y: o.y}
		if clicked {
			h.Time = f.Time
			h.Error = (float64(f.Time) - o.time) / rate
		}
		j.Hits = append(j.Hits, h)
	}

	// activeEnd is the end of the last slider whose head was hit.
	activeEnd := math.Inf(-1)
	var prev replay.Keys
	for _, f := range frames {
		left := f.Keys&(replay.M1|replay.K1) != 0 && prev&(replay.M1|replay.K1) == 0
		right := f.Keys&(replay.M2|replay.K2) != 0 && prev&(replay.M2|replay.K2) == 0
		prev = f.Keys

		clicks := 0
		if left {
			clicks++
		}
		if right {
			clicks++
		}
		for ; clicks > 0; clicks-- {
			t := float64(f.Time)

			// An object whose window has passed is a miss.
			for len(pending) > 0 && pending[0].until+lockSlack < t {
				record(pending[0], Miss, false, f, 0)
				pending = pending[1:]
			}

			for k, o := range pending {
				dt := t - o.time
				dist := math.Hypot(float64(f.X)-o.x, float64(f.Y)-o.y)
				if t >= o.until && t <= o.until+lockSlack && !o.slider {
					if k+1 < len(pending) {
						n := pending[k+1]
						if t >= n.time-j.Window50 && t < n.until {
							j.Lost = append(j.Lost, LostClick{o.index, n.index, t - o.until, math.Hypot(float64(f.X)-n.x, float64(f.Y)-n.y)})
						}
					}
					break // its miss is not made yet, the click is lost
				}
				if dt > -j.Window50 && t < o.until {
					if t < activeEnd && o.time >= activeEnd+sliderHandoff {
						// Labs L, M, N, O (tosu stream) and 2b8dc7, 392e8a, 1a82c3: a click on
						// a circle or a slider head is lost while the previous slider is still
						// running (until its end), if the object starts after that end.
						break
					}
					if dist > j.Radius*radiusScale {
						break // it is not hit, so it locks the rest until its window has passed
					}
					res := Meh
					switch a := math.Abs(dt); {
					case a < j.Window300:
						res = Great
					case a < j.Window100:
						res = Ok
					}
					record(o, res, true, f, dist)
					if o.slider {
						activeEnd = math.Max(activeEnd, o.end)
					}
					pending = pending[k+1:]
					break
				}
				if dt < 0 {
					// The first object that is still to come locks the rest.
					if dt >= -missWindow*rate && dist <= j.Radius*radiusScale && !(t < activeEnd && o.time >= activeEnd+sliderHandoff) {
						// (A click during the previous slider is lost, it is not a miss either:
						// 217 of 322 circles with such a click were a 300 in the game, 32
						// were a miss.)
						record(o, Miss, true, f, dist)
						pending = append(pending[:k], pending[k+1:]...)
					}
					break
				}
				// Its time has passed, but this click is not for it.
			}
		}
	}
	for _, o := range pending {
		record(o, Miss, false, replay.Frame{}, 0)
	}
	sortHits(j.Hits)
	j.judgeParts(bm, mods, frames)
	return j
}

func sortHits(h []Hit) {
	// Insertion sort by object index: the hits come almost in order.
	for i := 1; i < len(h); i++ {
		for k := i; k > 0 && h[k].Index < h[k-1].Index; k-- {
			h[k], h[k-1] = h[k-1], h[k]
		}
	}
}

// Stats are the numbers of a Judgement that the game shows on the result screen.
type Stats struct {
	// Counts of the results of circles and of the heads of sliders together.
	Great, Ok, Meh, Miss int
	// Hit errors, in ms of the game, of every clicked hit that was not a miss.
	Errors             int
	MinError, MaxError float64
	MeanError          float64
	// MeanEarly and MeanLate are the means of the negative and of the
	// positive errors: what the result screen of the game shows as "error".
	MeanEarly, MeanLate float64
	// UnstableRate is ten times the standard deviation of the errors.
	UnstableRate float64
}

// Stats counts the hits. When circlesOnly is set, the heads of sliders are
// left out.
func (j Judgement) Stats(circlesOnly bool) Stats {
	var s Stats
	var sum, sumSq, early, late float64
	var nEarly, nLate int
	for _, h := range j.Hits {
		if circlesOnly && h.Slider {
			continue
		}
		switch h.Result {
		case Great:
			s.Great++
		case Ok:
			s.Ok++
		case Meh:
			s.Meh++
		default:
			s.Miss++
		}
		if h.Result == Miss {
			continue
		}
		if s.Errors == 0 || h.Error < s.MinError {
			s.MinError = h.Error
		}
		if s.Errors == 0 || h.Error > s.MaxError {
			s.MaxError = h.Error
		}
		s.Errors++
		switch {
		case h.Error < 0:
			early += h.Error
			nEarly++
		case h.Error > 0:
			late += h.Error
			nLate++
		}
		sum += h.Error
		sumSq += h.Error * h.Error
	}
	if nEarly > 0 {
		s.MeanEarly = early / float64(nEarly)
	}
	if nLate > 0 {
		s.MeanLate = late / float64(nLate)
	}
	if s.Errors > 0 {
		n := float64(s.Errors)
		s.MeanError = sum / n
		s.UnstableRate = 10 * math.Sqrt(math.Max(0, sumSq/n-s.MeanError*s.MeanError))
	}
	return s
}

// judgeParts judges the parts of the objects, the sliders after their heads,
// and counts the combo.
func (j *Judgement) judgeParts(bm *osu.Beatmap, mods osu.Mod, frames []replay.Frame) {
	states := timingStates(bm.TimingPoints)
	tr := newTrack(frames)
	flip := mods&osu.HR != 0

	for i := range j.Hits {
		h := &j.Hits[i]
		ho := bm.HitObjects[h.Index]

		t := float64(h.Time)
		if !h.Clicked || (h.Result == Miss && h.Slider) {
			// A head that is not hit is lost when its window ends, also when
			// it was clicked too early (lab K, tosu stream: the combo breaks
			// 80..140 ms after the head, not at the click). A circle that is
			// clicked too early is a miss at the click (the .osg of the game
			// has it there).
			t = float64(ho.Time) + j.Window50
		}
		part := PartCircle
		if h.Slider {
			part = PartHead
		}
		ev := Event{Time: t, Object: h.Index, Part: part, Hit: h.Result != Miss}
		if !h.Slider {
			ev.Judged, ev.Result = true, h.Result
		}
		j.Events = append(j.Events, ev)
		h.Final, h.Parts = h.Result, 1
		if h.Result != Miss {
			h.PartsHit = 1
		}
		if !h.Slider {
			continue
		}

		s := newSlider(bm, states, ho, flip)
		if s != nil {
			s.offset = j.stack[h.Index]
			h.End = s.end()
			h.Ball = func(t float64) (float64, float64) {
				b := s.ballAt(t)
				return b.X, b.Y
			}
		}
		if s == nil {
			j.Events = append(j.Events, Event{Time: t, Object: h.Index, Part: PartEnd, Hit: h.Result != Miss, Judged: true, Result: h.Result})
			continue
		}
		els := s.elements[1:]
		times := make([]float64, len(els))
		for i, el := range els {
			times[i] = el.time
		}
		follow := s.followed(tr, times, j.Radius)
		for i, el := range els {
			hit := follow[i]
			ev := Event{Time: el.time, Object: h.Index, Part: el.kind, Hit: hit}
			if x, y, keys, ok := tr.at(el.time); ok {
				ball := s.ballAt(el.time)
				ev.Distance = math.Hypot(x-ball.X, y-ball.Y)
				ev.BallX, ev.BallY, ev.CursorX, ev.CursorY = ball.X, ball.Y, x, y
				ev.Held = keys&(replay.M1|replay.M2|replay.K1|replay.K2) != 0
			}
			j.Events = append(j.Events, ev)
			h.Parts++
			if hit {
				h.PartsHit++
			}
		}
		h.Final = resultOf(h.PartsHit, h.Parts)
		j.Events = append(j.Events, Event{Time: s.end(), Object: h.Index, Part: PartEnd, Hit: h.Final != Miss, Judged: true, Result: h.Final})
	}

	j.judgeSpinners(bm, j.od, frames)
	sort.SliceStable(j.Events, func(a, b int) bool { return j.Events[a].Time < j.Events[b].Time })
	combo := 0
	for i := range j.Events {
		e := &j.Events[i]
		switch {
		case e.Part == PartEnd: // not a part with a combo of its own
		case !e.Hit:
			if e.Part != PartTail { // a missed end of a slider does not break the combo
				combo = 0
			}
		default:
			combo++
			j.MaxCombo = max(j.MaxCombo, combo)
		}
		e.Combo = combo
	}
}

// Counts are the results of the objects as the result screen counts them.
type Counts struct {
	Great, Ok, Meh, Miss int
	MaxCombo             int
}

// Counts counts the final result of every object.
func (j Judgement) Counts() Counts {
	c := Counts{MaxCombo: j.MaxCombo}
	for _, h := range j.Hits {
		switch h.Final {
		case Great:
			c.Great++
		case Ok:
			c.Ok++
		case Meh:
			c.Meh++
		default:
			c.Miss++
		}
	}
	for _, sp := range j.Spinners {
		switch sp.Result {
		case Great:
			c.Great++
		case Ok:
			c.Ok++
		case Meh:
			c.Meh++
		default:
			c.Miss++
		}
	}
	return c
}
