package sim

import (
	"math"
	"sort"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/vector2d"
)

// A slider is judged by its parts: the head (a click, judged with the circles),
// the ticks, the repeats and the end. A part is hit when, at its time, a key
// is held and the cursor is within the follow circle of the ball. The slider is
// a 300 when every part is hit, a 100 when at least half is, a 50 when some is
// and a miss when none is.
//
// Rules taken from the game: a tick is not placed within 10 ms of the end of
// a span, the end is judged 36 ms before the end of the slider (but not before
// the middle of it), and the follow circle is followScale times the circle.
//
// followScale is 2.4: a slider tick was checked in the game with a replay made
// for that (the cursor aside of the ball at the tick): 2.4 radii is followed,
// 2.45 is not. Real replays alone fitted lower values, because of other errors.
const (
	followScale    = 2.4
	lastTickOffset = 36
	tickEndMargin  = 10
)

// Part is a part of an object that is judged: a circle, or one of the parts of
// a slider.
type Part int

const (
	PartCircle Part = iota
	PartHead
	PartTick
	PartRepeat
	PartTail
	// PartEnd is the end of a slider, where the game judges it as a whole.
	PartEnd
	// PartSpinner is a whole spinner.
	PartSpinner
)

func (p Part) String() string {
	return [...]string{"circle", "head", "tick", "repeat", "tail", "end", "spinner"}[p]
}

type element struct {
	time float64
	kind Part
}

// timingState is the beat length and the slider velocity from a timing point on.
type timingState struct {
	time float64
	beat float64
	sv   float64
}

// timingStates computes the beat length and the velocity of every timing point.
func timingStates(points []osu.TimingPoint) []timingState {
	sorted := append([]osu.TimingPoint(nil), points...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Time < sorted[j].Time })
	beat, sv := 500.0, 1.0
	for _, p := range sorted {
		if p.Uninherited {
			beat = p.BeatLength
			break
		}
	}
	out := make([]timingState, 0, len(sorted))
	for _, p := range sorted {
		if p.Uninherited {
			if p.BeatLength > 0 {
				beat = p.BeatLength
			}
			sv = 1
		} else if p.BeatLength < 0 {
			sv = math.Min(math.Max(-100/p.BeatLength, 0.1), 10)
		}
		out = append(out, timingState{p.Time, beat, sv})
	}
	return out
}

// timingAt is the state in force at t.
func timingAt(states []timingState, t float64) (beat, sv float64) {
	i := sort.Search(len(states), func(i int) bool { return states[i].time > t })
	if i == 0 {
		beat = 500
		if len(states) > 0 {
			beat = states[0].beat
		}
		return beat, 1
	}
	return states[i-1].beat, states[i-1].sv
}

// slider is the geometry and timing of one slider.
type slider struct {
	start    float64
	spanDur  float64
	spans    int
	path     []vector2d.Vector2dd // equidistant points along the slider
	flipY    bool
	offset   float64 // how far the game moves the slider because of a stack (x and y, before the flip)
	elements []element
}

func (s *slider) end() float64 { return s.start + s.spanDur*float64(s.spans) }

// pathOf computes the points of a slider, at equal distances along it.
func pathOf(ho osu.HitObject) []vector2d.Vector2dd {
	switch ho.CurveType {
	case osu.PerfectCurve:
		if len(ho.Curves) == 2 {
			return osu.NewCircumscribedCircle(&ho).Curve
		}
		return osu.NewSlider(&ho, false).Curve
	case osu.LinearCurve, osu.CatmullCurve:
		return osu.NewSlider(&ho, true).Curve
	default:
		return osu.NewSlider(&ho, false).Curve
	}
}

func newSlider(bm *osu.Beatmap, states []timingState, ho osu.HitObject, flipY bool) *slider {
	beat, sv := timingAt(states, float64(ho.Time))
	scoring := 100 * bm.SliderMultiplier * sv // pixels per beat
	s := &slider{start: float64(ho.Time), spans: max(ho.Repeat, 1), flipY: flipY}
	if scoring <= 0 || ho.PixelLength <= 0 {
		return nil
	}
	s.spanDur = ho.PixelLength / scoring * beat
	s.path = pathOf(ho)
	if len(s.path) == 0 {
		return nil
	}

	s.elements = append(s.elements, element{s.start, PartHead})
	tickRate := bm.SliderTickRate
	if tickRate <= 0 {
		tickRate = 1
	}
	tickDist := scoring / tickRate
	minFromEnd := scoring / beat * tickEndMargin // pixels
	for span := 0; span < s.spans; span++ {
		spanStart := s.start + float64(span)*s.spanDur
		var ticks []element
		for d := tickDist; d < ho.PixelLength-minFromEnd; d += tickDist {
			p := d / ho.PixelLength
			if span%2 == 1 {
				p = 1 - p
			}
			ticks = append(ticks, element{spanStart + p*s.spanDur, PartTick})
		}
		sort.SliceStable(ticks, func(i, j int) bool { return ticks[i].time < ticks[j].time })
		s.elements = append(s.elements, ticks...)
		if span < s.spans-1 {
			s.elements = append(s.elements, element{spanStart + s.spanDur, PartRepeat})
		}
	}
	// the game keeps the end of a slider as a whole millisecond, so the tail
	// check happens up to 1 ms earlier than with the exact (float) end
	total := s.spanDur * float64(s.spans)
	endTime := math.Floor(s.start + total)
	s.elements = append(s.elements, element{math.Max(s.start+total/2, endTime-lastTickOffset), PartTail})
	return s
}

// ballAt is the position of the ball at time t.
func (s *slider) ballAt(t float64) vector2d.Vector2dd {
	var p float64
	switch {
	case t <= s.start:
		p = 0
	case t >= s.end():
		p = float64(s.spans % 2) // the end of the last span
	default:
		span := math.Floor((t - s.start) / s.spanDur)
		p = (t-s.start)/s.spanDur - span
		if int(span)%2 == 1 {
			p = 1 - p
		}
	}
	n := len(s.path) - 1
	pos := s.path[n]
	if n > 0 {
		f := p * float64(n)
		i := int(f)
		if i < n {
			frac := f - float64(i)
			a, b := s.path[i], s.path[i+1]
			pos = vector2d.Vector2dd{X: a.X + (b.X-a.X)*frac, Y: a.Y + (b.Y-a.Y)*frac}
		}
	}
	pos.X += s.offset
	pos.Y += s.offset
	if s.flipY {
		pos.Y = 384 - pos.Y
	}
	return pos
}

// track is the cursor of a replay: positions and keys over time.
type track struct{ frames []replay.Frame }

// newTrack drops the frames that are out of order: the first ones of a replay
// are a skip of the time, which is then taken back.
func newTrack(frames []replay.Frame) track {
	var out []replay.Frame
	last := int32(math.MaxInt32)
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].Time <= last {
			out = append(out, frames[i])
			last = frames[i].Time
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return track{out}
}

// at gives the cursor and the keys at t: the position is between the frames.
func (tr track) at(t float64) (x, y float64, keys replay.Keys, ok bool) {
	f := tr.frames
	i := sort.Search(len(f), func(i int) bool { return float64(f[i].Time) > t })
	if i == 0 {
		return 0, 0, 0, false
	}
	a := f[i-1]
	if i == len(f) || f[i].Time == a.Time {
		return float64(a.X), float64(a.Y), a.Keys, true
	}
	b := f[i]
	k := (t - float64(a.Time)) / float64(b.Time-a.Time)
	return float64(a.X) + k*float64(b.X-a.X), float64(a.Y) + k*float64(b.Y-a.Y), a.Keys, true
}

// followed tells for the times of the elements whether the ball is followed.
//
// The game does not look at the time of an element but at the replay frames:
// an element is judged by the first frame that is not before it, with the keys
// and the cursor of that frame (a lab with frames 16 ms apart and a real replays
// show it). The follow is carried over the frames: while a key is held it is
// kept as long as the cursor is within followScale radii of the ball; when it
// was lost, it is got back only within one radius. The follow of an element
// is the one that was before its frame and still is at it, so the frame of the
// element does not get the ball back.
func (s *slider) followed(tr track, times []float64, radius float64) []bool {
	out := make([]bool, len(times))
	if len(times) == 0 {
		return out
	}
	last := times[len(times)-1]
	// The moments to look at: the start, then the frames of the slider up to
	// the first one that is not before the last element.
	moments := []float64{s.start}
	f := tr.frames
	for i := sort.Search(len(f), func(i int) bool { return float64(f[i].Time) > s.start }); i < len(f); i++ {
		moments = append(moments, float64(f[i].Time))
		if float64(f[i].Time) >= last {
			break
		}
	}

	tracking := false
	k := 0
	for _, t := range moments {
		x, y, keys, ok := tr.at(t)
		held := ok && keys&(replay.M1|replay.M2|replay.K1|replay.K2) != 0
		r := radius
		before := tracking
		if tracking {
			r *= followScale
		}
		ball := s.ballAt(t)
		tracking = held && math.Hypot(x-ball.X, y-ball.Y) <= r
		for k < len(times) && times[k] <= t {
			out[k] = before && tracking
			k++
		}
	}
	// elements after the last frame: the follow of the last frame
	for ; k < len(times); k++ {
		out[k] = tracking
	}
	return out
}

// resultOf is the result of a slider that has hit parts of total.
func resultOf(hit, total int) Result {
	switch {
	case hit == total:
		return Great
	case hit*2 >= total:
		return Ok
	case hit > 0:
		return Meh
	}
	return Miss
}
