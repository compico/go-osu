package sim

import (
	"math"
	"testing"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/vector2d"
)

// A slider of 100 px, starting at (100, 100) and going right, beat 1000 ms,
// velocity 100 px per beat: a span lasts 1000 ms. With tick rate 2 there is a
// tick every 50 px.
func sliderMap(repeat int, extra ...osu.TimingPoint) *osu.Beatmap {
	tp := append([]osu.TimingPoint{{Time: 0, BeatLength: 1000, Uninherited: true}}, extra...)
	return &osu.Beatmap{
		CircleSize: 4, OverallDifficulty: 5, SliderMultiplier: 1, SliderTickRate: 2,
		TimingPoints: tp,
		HitObjects: []osu.HitObject{{
			Time: 1000, Type: osu.HitSlider, Pos: vector2d.Vector2dd{X: 100, Y: 100},
			CurveType: osu.LinearCurve, Curves: []vector2d.Vector2dd{{X: 200, Y: 100}},
			Repeat: repeat, PixelLength: 100,
		}},
	}
}

// follow makes the frames of a cursor that is on the ball from the start of the
// slider to its end, with the key held from the click until until (ms).
func follow(bm *osu.Beatmap, until int32) []replay.Frame {
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	var out []replay.Frame
	for t := int32(990); t <= int32(s.end())+50; t += 10 {
		b := s.ballAt(float64(t))
		f := replay.Frame{Time: t, X: float32(b.X), Y: float32(b.Y)}
		if t <= until {
			f.Keys = replay.M1 | replay.K1
		}
		out = append(out, f)
	}
	return out
}

func TestSliderElements(t *testing.T) {
	bm := sliderMap(1)
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	// head, one tick at 50 px (a tick at 100 px is at the end), the end at 36 ms before.
	var got []element
	got = append(got, s.elements...)
	want := []element{{1000, PartHead}, {1500, PartTick}, {1964, PartTail}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if math.Abs(got[i].time-want[i].time) > 1e-6 || got[i].kind != want[i].kind {
			t.Fatalf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}

	// Two spans: a tick in each, the second reversed, and a repeat between.
	bm = sliderMap(2)
	s = newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	var kinds []Part
	var times []float64
	for _, e := range s.elements {
		kinds = append(kinds, e.kind)
		times = append(times, e.time)
	}
	wantKinds := []Part{PartHead, PartTick, PartRepeat, PartTick, PartTail}
	wantTimes := []float64{1000, 1500, 2000, 2500, 2964}
	for i := range wantKinds {
		if kinds[i] != wantKinds[i] || math.Abs(times[i]-wantTimes[i]) > 1e-6 {
			t.Fatalf("%v %v", kinds, times)
		}
	}
}

func TestSliderVelocityFromInheritedPoint(t *testing.T) {
	// A velocity of 2: the span is 500 ms.
	bm := sliderMap(1, osu.TimingPoint{Time: 0, BeatLength: -50})
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	if math.Abs(s.spanDur-500) > 1e-9 {
		t.Fatalf("span %v", s.spanDur)
	}
	// The end is not before the middle of a short slider: 100 ms, so 36 ms before.
	if tail := s.elements[len(s.elements)-1]; math.Abs(tail.time-1464) > 1e-6 {
		t.Fatalf("%+v", tail)
	}
	// An uninherited point puts the velocity back to 1.
	bm = sliderMap(1, osu.TimingPoint{Time: 0, BeatLength: -50}, osu.TimingPoint{Time: 500, BeatLength: 1000, Uninherited: true})
	s = newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	if math.Abs(s.spanDur-1000) > 1e-9 {
		t.Fatalf("reset: %v", s.spanDur)
	}
}

func TestShortSliderEndIsAtTheMiddle(t *testing.T) {
	bm := sliderMap(1)
	bm.HitObjects[0].PixelLength = 5 // 50 ms: the middle is later than end - 36
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	if tail := s.elements[len(s.elements)-1]; math.Abs(tail.time-1025) > 1e-6 {
		t.Fatalf("%+v", tail)
	}
}

func TestSliderAllHit(t *testing.T) {
	bm := sliderMap(1)
	j := Judge(bm, 0, follow(bm, 2100))
	h := j.Hits[0]
	if h.Result != Great || h.Final != Great || h.Parts != 3 || h.PartsHit != 3 {
		t.Fatalf("%+v", h)
	}
	if c := j.Counts(); c.Great != 1 || c.MaxCombo != 3 {
		t.Fatalf("%+v", c)
	}
}

func TestSliderPartially(t *testing.T) {
	bm := sliderMap(1)
	// The key is released at 1200: the tick and the end are missed.
	j := Judge(bm, 0, follow(bm, 1200))
	if h := j.Hits[0]; h.Final != Meh || h.PartsHit != 1 {
		t.Fatalf("%+v", h)
	}
	// The key is released at 1700: the tick is hit, the end is not: 2 of 3.
	j = Judge(bm, 0, follow(bm, 1700))
	if h := j.Hits[0]; h.Final != Ok || h.PartsHit != 2 {
		t.Fatalf("%+v", h)
	}
	// The missed end gives no combo and does not break it.
	if j.MaxCombo != 2 {
		t.Fatalf("combo %d", j.MaxCombo)
	}
	// The cursor leaves the slider after the head: the tick and the end are missed.
	frames := follow(bm, 2100)
	for i := range frames {
		if frames[i].Time > 1100 {
			frames[i].Y += 100
		}
	}
	j = Judge(bm, 0, frames)
	if h := j.Hits[0]; h.Final != Meh || h.PartsHit != 1 {
		t.Fatalf("off the ball: %+v", h)
	}
	if j.MaxCombo != 1 {
		t.Fatalf("combo %d", j.MaxCombo)
	}
}

func TestSliderWithoutHeadCanStillBeFollowed(t *testing.T) {
	bm := sliderMap(1)
	frames := follow(bm, 2100)
	frames[0].Keys = 0 // the key is held from before the head? no: from 1000 on
	for i := range frames {
		if frames[i].Time < 1300 { // no press at the head: the key comes late
			frames[i].Keys = 0
		} else {
			frames[i].Keys = replay.M1 | replay.K1
		}
	}
	j := Judge(bm, 0, frames)
	h := j.Hits[0]
	// The click at 1300 is too late for the head (OD 5: 150 ms window, 300 ms late).
	if h.Result != Miss || h.PartsHit != 2 || h.Final != Ok {
		t.Fatalf("%+v", h)
	}
}

func TestSliderHRFlipsThePath(t *testing.T) {
	bm := sliderMap(1)
	frames := follow(bm, 2100)
	for i := range frames {
		frames[i].Y = 384 - frames[i].Y
	}
	if h := Judge(bm, osu.HR, frames).Hits[0]; h.Final != Great {
		t.Fatalf("%+v", h)
	}
}

func TestTrackDropsTheSkipFrames(t *testing.T) {
	tr := newTrack([]replay.Frame{{Time: 0}, {Time: 3057}, {Time: 15, X: 1}, {Time: 30, X: 2}})
	if len(tr.frames) != 3 || tr.frames[0].Time != 0 || tr.frames[1].Time != 15 {
		t.Fatalf("%+v", tr.frames)
	}
	x, _, _, ok := tr.at(22.5)
	if !ok || math.Abs(x-1.5) > 1e-9 {
		t.Fatalf("%v %v", x, ok)
	}
	if _, _, _, ok := (track{}).at(5); ok {
		t.Fatal("empty")
	}
}

func TestResultOf(t *testing.T) {
	for _, c := range []struct {
		hit, total int
		want       Result
	}{{3, 3, Great}, {2, 3, Ok}, {2, 4, Ok}, {1, 3, Meh}, {1, 4, Meh}, {0, 3, Miss}} {
		if got := resultOf(c.hit, c.total); got != c.want {
			t.Errorf("%d/%d: %v, want %v", c.hit, c.total, got, c.want)
		}
	}
}

func TestComboBreaksOnAMiss(t *testing.T) {
	// A circle, a missed circle, a circle: the longest run is 1.
	m := newMap(circle(1000, 100, 100), circle(2000, 100, 100), circle(3000, 100, 100))
	j := Judge(m, 0, cat(click(1000, 100, 100), click(3000, 100, 100)))
	if j.MaxCombo != 1 || len(j.Events) != 3 {
		t.Fatalf("%d %+v", j.MaxCombo, j.Events)
	}
	if e := j.Events[1]; e.Hit || e.Time != 2000+j.Window50 {
		t.Fatalf("the miss is at the end of its window: %+v", e)
	}
	j = Judge(m, 0, cat(click(1000, 100, 100), click(2000, 100, 100), click(3000, 100, 100)))
	if j.MaxCombo != 3 || j.Counts().Great != 3 {
		t.Fatalf("%d %+v", j.MaxCombo, j.Counts())
	}
}

func TestFollowCircleIsWiderThanTheCircle(t *testing.T) {
	bm := sliderMap(1)
	// Radius is 36.48, the follow circle 87.6.
	for _, c := range []struct {
		off  float32
		want Result
	}{{0, Great}, {60, Great}, {80, Great}, {100, Meh}} {
		frames := follow(bm, 2100)
		for i := range frames {
			if frames[i].Time > 1100 {
				frames[i].Y += c.off
			}
		}
		if h := Judge(bm, 0, frames).Hits[0]; h.Final != c.want {
			t.Errorf("offset %v: %+v, want %v", c.off, h, c.want)
		}
	}
}

func TestNoTickRightAtTheEnd(t *testing.T) {
	// 51 px: the tick at 50 px is within 10 ms (1 px) of the end, so it is left out.
	bm := sliderMap(1)
	bm.HitObjects[0].PixelLength = 51
	s := newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	if len(s.elements) != 2 {
		t.Fatalf("%+v", s.elements)
	}
	bm.HitObjects[0].PixelLength = 52
	s = newSlider(bm, timingStates(bm.TimingPoints), bm.HitObjects[0], false)
	if len(s.elements) != 3 {
		t.Fatalf("%+v", s.elements)
	}
}

// A lost ball is not followed again from far away: it needs the cursor within one
// radius, while a followed ball keeps being followed up to 2.3 radii.
func TestFollowIsGotBackOnlyFromOneRadius(t *testing.T) {
	bm := sliderMap(1)
	r := 54.4 - 4.48*float64(bm.CircleSize)
	// The cursor is 2 radii above the ball all the time: it is out at the start
	// (one radius is needed), so nothing is followed.
	frames := follow(bm, 2100)
	for i := range frames {
		frames[i].Y -= float32(2 * r)
	}
	j := Judge(bm, 0, frames)
	if h := j.Hits[0]; h.PartsHit != 0 {
		t.Fatalf("far from the start: %+v", h)
	}
	// Inside at the start, then 2 radii away: still followed.
	frames = follow(bm, 2100)
	for i := range frames {
		if frames[i].Time > 1100 {
			frames[i].Y -= float32(2 * r)
		}
	}
	j = Judge(bm, 0, frames)
	if h := j.Hits[0]; h.PartsHit != h.Parts {
		t.Fatalf("followed: %+v", h)
	}
	// Lost for a moment (far away), then back at 2 radii: not got back.
	frames = follow(bm, 2100)
	for i := range frames {
		switch {
		case frames[i].Time > 1300 && frames[i].Time < 1400:
			frames[i].Y -= float32(5 * r)
		case frames[i].Time >= 1400:
			frames[i].Y -= float32(2 * r)
		}
	}
	j = Judge(bm, 0, frames)
	if h := j.Hits[0]; h.PartsHit != 1 {
		t.Fatalf("lost: %+v", h)
	}
}

// A slider head cannot be hit after the slider has ended, so it does not lock
// the objects after it any more, even if its window has not passed yet.
func TestSliderHeadExpiresWithTheSlider(t *testing.T) {
	bm := sliderMap(1)
	bm.HitObjects[0].PixelLength = 10 // 100 ms: from 1000 to 1100, window 50 is 150
	bm.HitObjects[0].Curves = []vector2d.Vector2dd{{X: 110, Y: 100}}
	bm.HitObjects = append(bm.HitObjects, circle(1200, 300, 300))
	j := Judge(bm, 0, click(1130, 300, 300))
	if len(j.Hits) != 2 || j.Hits[1].Result != Ok || !j.Hits[1].Clicked {
		t.Fatalf("%+v", j.Hits)
	}
	if j.Hits[0].Result != Miss {
		t.Fatalf("head: %+v", j.Hits[0])
	}
}

// A click on the head of a slider is lost while the previous slider is still
// running, if the head starts after its end (labs L, M, N). A head that starts
// at the end of the previous slider is not blocked.
func TestClickDuringPreviousSlider(t *testing.T) {
	for _, tc := range []struct {
		head    int
		clicked bool
	}{{1600, false}, {1500, true}} {
		bm := sliderMap(1)
		bm.HitObjects[0].PixelLength = 50 // 500 ms: 1000..1500
		bm.HitObjects = append(bm.HitObjects, osu.HitObject{
			Time: tc.head, Type: osu.HitSlider, Pos: vector2d.Vector2dd{X: 300, Y: 100},
			CurveType: osu.LinearCurve, Curves: []vector2d.Vector2dd{{X: 400, Y: 100}},
			Repeat: 1, PixelLength: 50,
		})
		frames := []replay.Frame{
			{Time: 990, X: 100, Y: 100},
			{Time: 1000, X: 100, Y: 100, Keys: replay.M1 | replay.K1},
			{Time: 1450, X: 300, Y: 100, Keys: replay.M1 | replay.K1 | replay.M2 | replay.K2},
			{Time: 1480, X: 300, Y: 100, Keys: replay.M2 | replay.K2},
			{Time: 3000, X: 300, Y: 100},
		}
		j := Judge(bm, 0, frames)
		if got := j.Hits[1].Clicked; got != tc.clicked {
			t.Errorf("second head at %d: clicked %v, want %v", tc.head, got, tc.clicked)
		}
	}
}

// The same for a circle after the slider (lab O).
func TestClickDuringPreviousSliderCircle(t *testing.T) {
	for _, tc := range []struct {
		time    int
		clicked bool
	}{{1600, false}, {1500, true}} {
		bm := sliderMap(1)
		bm.HitObjects[0].PixelLength = 50 // 1000..1500
		bm.HitObjects = append(bm.HitObjects, osu.HitObject{
			Time: tc.time, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 300, Y: 100},
		})
		frames := []replay.Frame{
			{Time: 990, X: 100, Y: 100},
			{Time: 1000, X: 100, Y: 100, Keys: replay.M1 | replay.K1},
			{Time: 1450, X: 300, Y: 100, Keys: replay.M1 | replay.K1 | replay.M2 | replay.K2},
			{Time: 1480, X: 300, Y: 100, Keys: replay.M2 | replay.K2},
			{Time: 3000, X: 300, Y: 100},
		}
		if got := Judge(bm, 0, frames).Hits[1].Clicked; got != tc.clicked {
			t.Errorf("circle at %d: clicked %v, want %v", tc.time, got, tc.clicked)
		}
	}
}

// A click that is too early for a circle is a miss, except during the previous
// slider: there it is lost like any other click (217 of 322 such circles of
// real replays were a 300 in the game, 32 a miss).
func TestEarlyClickDuringPreviousSlider(t *testing.T) {
	for _, tc := range []struct {
		clickAt int32
		want    Result
		clicked bool
	}{{1450, Great, false}, {1520, Miss, true}} {
		bm := sliderMap(1)
		bm.HitObjects[0].PixelLength = 50 // 1000..1500
		bm.HitObjects = append(bm.HitObjects, osu.HitObject{
			Time: 1800, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 300, Y: 100},
		})
		frames := []replay.Frame{
			{Time: 990, X: 100, Y: 100},
			{Time: 1000, X: 100, Y: 100, Keys: replay.M1},
			{Time: 1440, X: 300, Y: 100, Keys: replay.M1},
			{Time: tc.clickAt, X: 300, Y: 100, Keys: replay.M1 | replay.M2},
			{Time: tc.clickAt + 20, X: 300, Y: 100},
			{Time: 1795, X: 300, Y: 100, Keys: replay.M1},
			{Time: 3000, X: 300, Y: 100},
		}
		h := Judge(bm, 0, frames).Hits[1]
		if h.Result != tc.want {
			t.Errorf("click at %d: %v (clicked %v), want %v", tc.clickAt, h.Result, h.Clicked, tc.want)
		}
	}
}

// A click that comes within lockSlack ms after the window of the previous
// circle is lost (the game registers the miss of that circle a bit later), a
// later one hits.
func TestClickJustAfterPreviousWindow(t *testing.T) {
	for _, tc := range []struct {
		after int32
		want  Result
	}{{lockSlack, Miss}, {lockSlack + 8, Great}} {
		bm := sliderMap(1)
		bm.HitObjects = []osu.HitObject{{Time: 1000, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 100, Y: 100}}}
		w := Judge(bm, 0, nil).Window50
		at := int32(1000+w) + tc.after
		bm.HitObjects = append(bm.HitObjects, osu.HitObject{Time: int(at) - 3, Type: osu.HitNormal, Pos: vector2d.Vector2dd{X: 300, Y: 100}})
		frames := []replay.Frame{
			{Time: at - 10, X: 300, Y: 100},
			{Time: at, X: 300, Y: 100, Keys: replay.M1},
			{Time: at + 20, X: 300, Y: 100},
		}
		if got := Judge(bm, 0, frames).Hits[1].Result; got != tc.want {
			t.Errorf("click %d ms after the window: %v, want %v", tc.after, got, tc.want)
		}
	}
}

// A head that is not hit breaks the combo when the first part after it is judged,
// not when the window of the head ends (.osg of the game, replays 015cc356, 3800c740):
// the break is before the part, so the part still counts for the new combo.
func TestMissedHeadBreaksAtTheFirstPart(t *testing.T) {
	bm := sliderMap(1)
	frames := follow(bm, 2100)
	for i := range frames {
		if frames[i].Time < 1300 {
			frames[i].Keys = 0
		} else {
			frames[i].Keys = replay.M1 | replay.K1
		}
	}
	j := Judge(bm, 0, frames)
	var head, tick Event
	for _, e := range j.Events {
		switch e.Part {
		case PartHead:
			head = e
		case PartTick:
			tick = e
		}
	}
	if head.Time != tick.Time {
		t.Errorf("the head miss is at %v, the first part at %v", head.Time, tick.Time)
	}
	if tick.Combo != 1 {
		t.Errorf("combo after the first part: %d, want 1", tick.Combo)
	}
}
