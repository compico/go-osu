package replaycheck

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/osu/sim"
)

// ObjRow is an object whose result in the simulation is not the one of the game.
type ObjRow struct {
	Replay  string // set by the caller
	Mods    osu.Mod
	Object  int
	Time    int
	Slider  bool
	Spinner bool
	// Sim and Game are the results of the whole object: 300, 100, 50, miss.
	Sim, Game string
	// Head of the simulation: the result, the click error (ms) and the distance
	// from the head in radii; "-" when it was not clicked.
	Head     string
	Error    float64
	DistR    float64
	Parts    int
	PartsHit int
	// Worst is the hit part of the slider that is the nearest to be missed
	// (kind@time from the start of the slider:distance in radii), and Missed
	// are the parts the simulation missed, in the same form.
	Worst, Missed string
	// Lock is set when the simulation lost a click for this object because it came just
	// after the window of the circle before it that was not hit (lockSlack):
	// "over=1;dist=0.23" - ms after the window, the distance of the click in radii.
	Lock string
	// Tail is what is needed to try another rule for the end of the slider:
	// the ball and the cursor at the time of the tail, and the frames of the
	// replay around it (ms from the tail: x,y,keys).
	Tail string
	// Trace is the way of the cursor along the slider: for every frame from the
	// start to the end of it, ms from the start:distance from the ball in radii:keys.
	Trace string
	// GameEvents are the records of the game's .osg around the slider: from
	// 150 ms before its start to 100 ms after its end, each as
	// ms from the start:combo before:score delta:counts changed (3=300 1=100 5=50 m=miss).
	GameEvents string
	// Prev is the previous object of a slider, see prevInfo.
	Prev string
	// Clicks are the presses of the keys around the head of a slider, see clickTrace.
	Clicks string
	// Shape is the curve of a slider: type, control points, length in px, repeats.
	Shape string
}

// maxRows is the number of rows that are written for one replay; a replay that
// is further from the game than that is one and the same problem many times.
const maxRows = 60

func resultName(r sim.Result) string {
	switch r {
	case sim.Great:
		return "300"
	case sim.Ok:
		return "100"
	case sim.Meh:
		return "50"
	}
	return "miss"
}

// objectRows pairs the judgements of the objects of the simulation with the
// ones of the game, in the order of time, and returns the pairs that differ.
// It returns nil when the numbers of the judgements are not equal (the pairs
// would be wrong then).
func objectRows(bm *osu.Beatmap, mods osu.Mod, j sim.Judgement, game []osg.Event, frames []replay.Frame) (rows, near []ObjRow) {
	type judged struct {
		time    float64
		object  int
		result  sim.Result
		spinner bool
	}
	var sj []judged
	for _, e := range j.Events {
		if e.Judged {
			sj = append(sj, judged{e.Time, e.Object, e.Result, e.Part == sim.PartSpinner})
		}
	}
	sort.SliceStable(sj, func(a, b int) bool { return sj[a].time < sj[b].time })

	type gjudged struct {
		time float64
		name string
	}
	var gj []gjudged
	var prev [4]uint16
	for _, g := range game {
		cur := [4]uint16{g.Count300, g.Count100, g.Count50, g.CountMiss}
		for k, name := range []string{"300", "100", "50", "miss"} {
			for n := prev[k]; n < cur[k]; n++ {
				gj = append(gj, gjudged{float64(g.Time), name})
			}
		}
		prev = cur
	}
	times := func(i, j int) float64 { return math.Abs(sj[i].time - gj[j].time) }
	pairs, ok := alignJudgements(len(sj), len(gj), times)
	if !ok {
		return nil, nil
	}
	orderSameRecord(pairs, func(i int) string { return resultName(sj[i].result) }, func(j int) (float64, *string) { return gj[j].time, &gj[j].name })
	nearFar, nearEasy, nearSpin, nearCirc := 0, 0, 0, 0
	spinners := map[int]sim.SpinnerResult{}
	for _, sp := range j.Spinners {
		spinners[sp.Index] = sp
	}
	lock := map[int]string{}
	for _, l := range j.Lost {
		if _, ok := lock[l.Next]; !ok {
			lock[l.Next] = fmt.Sprintf("over=%.0f;dist=%.2f", l.Over, l.Distance/j.Radius)
		}
	}
	nearLock := 0
	byObject := map[int]sim.Hit{}
	for _, h := range j.Hits {
		byObject[h.Index] = h
	}
	for _, pr := range pairs {
		e := sj[pr[0]]
		s := resultName(e.result)
		h := byObject[e.object]
		if s == gj[pr[1]].name {
			if !h.Slider && !e.spinner && nearCirc < maxCircle && earlyClick(h, frames) {
				nearCirc++
				row := ObjRow{Mods: mods, Object: e.object, Time: bm.HitObjects[e.object].Time, Sim: s, Game: s, Head: "-", DistR: h.Distance / j.Radius}
				if h.Clicked {
					row.Head = resultName(h.Result)
					row.Error = h.Error
				}
				circleInfo(&row, bm, j, e.object, h, frames, game)
				near = append(near, row)
			}
			if l, ok := lock[e.object]; ok && !e.spinner && nearLock < maxLock {
				nearLock++
				row := ObjRow{Mods: mods, Object: e.object, Time: bm.HitObjects[e.object].Time, Slider: h.Slider, Sim: s, Game: s, Head: "-", Lock: l, DistR: h.Distance / j.Radius}
				if h.Clicked {
					row.Head = resultName(h.Result)
					row.Error = h.Error
				}
				near = append(near, row)
			}
			if e.spinner && nearSpin < maxSpin {
				nearSpin++
				near = append(near, spinnerRow(bm, mods, e.object, spinners[e.object], s, s, game))
			}
			// the controls for the rules of the end of a slider: the same result
			// as in the game, with the cursor far from the ball at the tail
			if h.Slider && h.Parts == 2 && h.Clicked && h.Result != sim.Miss {
				if d, ok := tailDistR(j, e.object); ok {
					if d >= 1.6 && d <= 3.2 && nearFar < maxNear {
						nearFar++
						near = append(near, nearRow(bm, mods, j, e.object, h, s, frames, game))
					} else if d < 1.6 && nearEasy < maxEasy {
						nearEasy++
						near = append(near, nearRow(bm, mods, j, e.object, h, s, frames, game))
					}
				}
			}
			continue
		}
		if e.spinner {
			rows = append(rows, spinnerRow(bm, mods, e.object, spinners[e.object], s, gj[pr[1]].name, game))
			continue
		}
		row := ObjRow{
			Mods: mods, Object: e.object, Time: bm.HitObjects[e.object].Time, Slider: h.Slider, Spinner: e.spinner,
			Sim: s, Game: gj[pr[1]].name, Head: "-", Parts: h.Parts, PartsHit: h.PartsHit,
		}
		if h.Clicked {
			row.Head = resultName(h.Result)
			row.Error = h.Error
		}
		row.Lock = lock[e.object]
		row.DistR = h.Distance / j.Radius
		if !h.Slider && !e.spinner {
			circleInfo(&row, bm, j, e.object, h, frames, game)
		}
		if h.Slider {
			row.Worst, row.Missed = partsInfo(j, e.object, float64(row.Time))
			row.Tail = tailInfo(j, e.object, float64(row.Time), frames)
			row.Trace = traceInfo(h, j.Radius, float64(row.Time), frames)
			row.GameEvents = gameEvents(game, float64(row.Time), h.End)
			row.Prev = prevInfo(bm, j, e.object, float64(row.Time))
			row.Clicks = clickTrace(h, j.Radius, float64(row.Time), frames)
			row.Shape = shapeInfo(bm.HitObjects[e.object])
		}
		rows = append(rows, row)
	}
	return rows, near
}

// maxNear is the number of the controls that are written for one replay.
const maxNear = 40

// maxEasy is the number of the controls with the cursor near the ball at the
// tail (under 1.6 radii) for one replay: to compare them with the sliders the
// game judged lower than the simulation.
const maxEasy = 15

// maxCircle is the number of the controls of circles with a click before the
// window of the hit (same result in the game and in the simulation).
const maxCircle = 20

// maxLock is the number of the controls with a lost click (same result in the game and
// in the simulation) for one replay.
const maxLock = 20

// maxSpin is the number of the controls of spinners for one replay (their
// game_events hold every record of the spin, so there are few of them).
const maxSpin = 3

// tailDistR is the distance of the cursor from the ball at the tail, in radii.
func tailDistR(j sim.Judgement, object int) (float64, bool) {
	for i := range j.Events {
		e := &j.Events[i]
		if e.Object == object && e.Part == sim.PartTail {
			return e.Distance / j.Radius, true
		}
	}
	return 0, false
}

func nearRow(bm *osu.Beatmap, mods osu.Mod, j sim.Judgement, object int, h sim.Hit, result string, frames []replay.Frame, game []osg.Event) ObjRow {
	row := ObjRow{Mods: mods, Object: object, Time: bm.HitObjects[object].Time, Slider: true, Sim: result, Game: result,
		Head: resultName(h.Result), Error: h.Error, DistR: h.Distance / j.Radius, Parts: h.Parts, PartsHit: h.PartsHit}
	row.Worst, row.Missed = partsInfo(j, object, float64(row.Time))
	row.Tail = tailInfo(j, object, float64(row.Time), frames)
	row.Trace = traceInfo(h, j.Radius, float64(row.Time), frames)
	row.GameEvents = gameEvents(game, float64(row.Time), h.End)
	row.Prev = prevInfo(bm, j, object, float64(row.Time))
	row.Clicks = clickTrace(h, j.Radius, float64(row.Time), frames)
	row.Shape = shapeInfo(bm.HitObjects[object])
	return row
}

// traceInfo is the way of the cursor along a slider, see ObjRow.Trace.
func traceInfo(h sim.Hit, radius, start float64, frames []replay.Frame) string {
	if h.Ball == nil {
		return ""
	}
	end := h.End
	var b strings.Builder
	for _, f := range frames {
		t := float64(f.Time)
		if t < start-20 || t > end+20 {
			continue
		}
		bx, by := h.Ball(math.Max(start, math.Min(t, end)))
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		fmt.Fprintf(&b, "%.0f:%.2f:%d", t-start, math.Hypot(float64(f.X)-bx, float64(f.Y)-by)/radius, int(f.Keys))
	}
	return b.String()
}

// tailInfo describes the tail of a slider: its time from the start of the slider,
// the radius, the ball and the cursor then, and the frames from 60 ms before to
// 60 ms after it.
func tailInfo(j sim.Judgement, object int, start float64, frames []replay.Frame) string {
	var tail *sim.Event
	for i := range j.Events {
		e := &j.Events[i]
		if e.Object == object && e.Part == sim.PartTail {
			tail = e
		}
	}
	if tail == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "t=%.0f;R=%.1f;ball=%.0f,%.0f;cur=%.0f,%.0f;f=", tail.Time-start, j.Radius, tail.BallX, tail.BallY, tail.CursorX, tail.CursorY)
	first := true
	for _, f := range frames {
		d := float64(f.Time) - tail.Time
		if d < -60 || d > 60 {
			continue
		}
		if !first {
			b.WriteByte('|')
		}
		first = false
		fmt.Fprintf(&b, "%.0f:%.0f,%.0f,%d", d, f.X, f.Y, int(f.Keys))
	}
	return b.String()
}

// partsInfo describes the parts of a slider after the head.
func partsInfo(j sim.Judgement, object int, start float64) (worst, missed string) {
	best := -1.0
	var miss []string
	for _, e := range j.Events {
		if e.Object != object || e.Part == sim.PartHead {
			continue
		}
		d := e.Distance / j.Radius
		desc := fmt.Sprintf("%s@%.0f:%.2f", partName(e.Part), e.Time-start, d)
		if !e.Hit {
			if !e.Held {
				desc += "(no key)"
			}
			miss = append(miss, desc)
			continue
		}
		if d > best {
			best = d
			worst = desc
		}
	}
	return worst, strings.Join(miss, " ")
}

func partName(p sim.Part) string {
	switch p {
	case sim.PartTick:
		return "tick"
	case sim.PartRepeat:
		return "repeat"
	case sim.PartTail:
		return "tail"
	}
	return "head"
}

// WriteRows writes rows as csv, with the header when header is set.
func WriteRows(w io.Writer, rows []ObjRow, header bool) error {
	cw := csv.NewWriter(w)
	if header {
		cw.Write([]string{"replay", "mods", "object", "time", "kind", "sim", "game", "head", "head_error_ms", "head_dist_r", "parts", "parts_hit", "worst_hit_part", "missed_parts", "tail", "trace", "game_events", "prev", "clicks", "shape", "lock"})
	}
	for _, r := range rows {
		kind := "circle"
		if r.Slider {
			kind = "slider"
		}
		if r.Spinner {
			kind = "spinner"
		}
		cw.Write([]string{r.Replay, strconv.Itoa(int(r.Mods)), strconv.Itoa(r.Object), strconv.Itoa(r.Time), kind, r.Sim, r.Game, r.Head,
			strconv.FormatFloat(math.Round(r.Error*10)/10, 'f', 1, 64), strconv.FormatFloat(r.DistR, 'f', 2, 64),
			strconv.Itoa(r.Parts), strconv.Itoa(r.PartsHit), r.Worst, r.Missed, r.Tail, r.Trace, r.GameEvents, r.Prev, r.Clicks, r.Shape, r.Lock})
	}
	cw.Flush()
	return cw.Error()
}

// alignJudgements pairs the judgements of the simulation (0..n) with the ones of
// the game (0..m), both in the order of time, so that the sum of the distances in
// time of the pairs is the least; one that has no pair costs skip. It is not
// done (false) when the numbers are far apart or the pairs are too many.
func alignJudgements(n, m int, dist func(i, j int) float64) ([][2]int, bool) {
	const skip = 300.0
	const band = 40
	if n-m > band || m-n > band {
		return nil, false
	}
	inf := math.Inf(1)
	cost := make([][]float64, n+1)
	for i := range cost {
		cost[i] = make([]float64, m+1)
		for j := range cost[i] {
			cost[i][j] = inf
		}
	}
	cost[0][0] = 0
	for i := 0; i <= n; i++ {
		for j := max(0, i-band); j <= min(m, i+band); j++ {
			c := cost[i][j]
			if math.IsInf(c, 1) {
				continue
			}
			if i < n && j < m {
				if v := c + math.Min(dist(i, j), skip); v < cost[i+1][j+1] {
					cost[i+1][j+1] = v
				}
			}
			if i < n {
				if v := c + skip; v < cost[i+1][j] {
					cost[i+1][j] = v
				}
			}
			if j < m {
				if v := c + skip; v < cost[i][j+1] {
					cost[i][j+1] = v
				}
			}
		}
	}
	if math.IsInf(cost[n][m], 1) {
		return nil, false
	}
	var out [][2]int
	i, j := n, m
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && cost[i][j] == cost[i-1][j-1]+math.Min(dist(i-1, j-1), skip):
			out = append(out, [2]int{i - 1, j - 1})
			i--
			j--
		case i > 0 && cost[i][j] == cost[i-1][j]+skip:
			i--
		default:
			j--
		}
	}
	for l, r := 0, len(out)-1; l < r; l, r = l+1, r-1 {
		out[l], out[r] = out[r], out[l]
	}
	return out, true
}

// gameEvents lists the records of the game around a slider, see
// ObjRow.GameEvents.
func gameEvents(game []osg.Event, start, end float64) string {
	var sb strings.Builder
	var prev osg.Event
	for _, g := range game {
		t := float64(g.Time)
		if t >= start-150 && t <= end+100 {
			var c string
			if g.Count300 > prev.Count300 {
				c += "3"
			}
			if g.Count100 > prev.Count100 {
				c += "1"
			}
			if g.Count50 > prev.Count50 {
				c += "5"
			}
			if g.CountMiss > prev.CountMiss {
				c += "m"
			}
			if sb.Len() > 0 {
				sb.WriteByte('|')
			}
			fmt.Fprintf(&sb, "%d:%d:%d:%s", int(t-start), g.Combo, int64(g.Score)-int64(prev.Score), c)
		}
		prev = g
	}
	return sb.String()
}

// spinnerRow is a row for a spinner: Tail holds the turns, see
// sim.SpinnerResult, and GameEvents the records of the game with the score of
// the spinner.
func spinnerRow(bm *osu.Beatmap, mods osu.Mod, object int, sp sim.SpinnerResult, simRes, gameRes string, game []osg.Event) ObjRow {
	ho := bm.HitObjects[object]
	return ObjRow{
		Mods: mods, Object: object, Time: ho.Time, Spinner: true, Sim: simRes, Game: gameRes, Head: "-",
		Tail:       fmt.Sprintf("dur=%.0f;od=%.1f;turns=%.2f;needed=%d", sp.Duration, sp.OD, sp.Turns, sp.Needed),
		GameEvents: gameEvents(game, float64(ho.Time)+150, float64(ho.EndTime)),
	}
}

// circleInfo fills the columns of a circle: Tail has the distance to the
// previous object and its position, Trace every press of a key from 450 ms
// before to 150 ms after the circle as ms from the circle:distance of the
// cursor from it in radii:key, GameEvents the records of the game around it.
func circleInfo(row *ObjRow, bm *osu.Beatmap, j sim.Judgement, object int, h sim.Hit, frames []replay.Frame, game []osg.Event) {
	t := float64(row.Time)
	prev := prevInfo(bm, j, object, t)
	row.Tail = fmt.Sprintf("prev=%s;pos=%.0f,%.0f;R=%.1f", prev, h.X, h.Y, j.Radius)
	row.Trace = clickTrace(h, j.Radius, t, frames)
	row.GameEvents = gameEvents(game, t, t)
}

// prevInfo is the kind of the previous object and the time from its end to
// the object (ms), as "circle@-120", or "none" for the first object.
func prevInfo(bm *osu.Beatmap, j sim.Judgement, object int, t float64) string {
	prev := "none"
	if object > 0 {
		p := bm.HitObjects[object-1]
		kind := "circle"
		switch {
		case p.Type.IsHitSlider():
			kind = "slider"
		case p.Type.IsHitSpinner():
			kind = "spinner"
		}
		end := float64(p.EndTime)
		if !p.Type.IsHitSpinner() {
			end = float64(p.Time)
		}
		for _, ph := range j.Hits {
			if ph.Index == object-1 && ph.Slider {
				end = ph.End
			}
		}
		prev = fmt.Sprintf("%s@%d", kind, int(t-end))
	}
	return prev
}

// shapeInfo describes the curve of a slider, e.g. "P;pts=2;len=105.0;rep=1".
func shapeInfo(ho osu.HitObject) string {
	kind := "?"
	switch ho.CurveType {
	case osu.PerfectCurve:
		kind = "P"
	case osu.LinearCurve:
		kind = "L"
	case osu.CatmullCurve:
		kind = "C"
	default:
		kind = "B"
	}
	return fmt.Sprintf("%s;pts=%d;len=%.1f;rep=%d", kind, len(ho.Curves), ho.PixelLength, ho.Repeat)
}

// clickTrace lists the presses of the keys around a circle (the distance has four
// decimals: the clicks that are a hair outside the radius are the point).
func clickTrace(h sim.Hit, radius, t float64, frames []replay.Frame) string {
	var b strings.Builder
	var prev replay.Keys
	for _, f := range frames {
		pressed := f.Keys &^ prev
		prev = f.Keys
		ft := float64(f.Time)
		if pressed == 0 || ft < t-450 || ft > t+150 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('|')
		}
		fmt.Fprintf(&b, "%.0f:%.4f:%d", ft-t, math.Hypot(float64(f.X)-h.X, float64(f.Y)-h.Y)/radius, int(pressed))
	}
	return b.String()
}

// earlyClick tells whether the simulation made a miss of a circle by a click
// that was too early (such controls show what the game does with the click).
func earlyClick(h sim.Hit, _ []replay.Frame) bool {
	return h.Clicked && h.Result == sim.Miss
}

// orderSameRecord puts the judgements of one record of the game in the order
// of the objects. A record has the counts after one event, and when it has two
// judgements (the first record of a play always has two: the first circle and
// the second one are in the record of the second), only the set of them is
// known, not the order. The judgements that the simulation has too are given
// to its objects first, then the rest in the order of the counts.
func orderSameRecord(pairs [][2]int, simName func(i int) string, game func(j int) (float64, *string)) {
	for a := 0; a < len(pairs); {
		t, _ := game(pairs[a][1])
		b := a + 1
		for b < len(pairs) {
			if tb, _ := game(pairs[b][1]); tb != t {
				break
			}
			b++
		}
		if b-a > 1 {
			names := make([]string, 0, b-a)
			for k := a; k < b; k++ {
				_, p := game(pairs[k][1])
				names = append(names, *p)
			}
			used := make([]bool, len(names))
			assigned := make([]string, b-a)
			for k := a; k < b; k++ {
				want := simName(pairs[k][0])
				for q, n := range names {
					if !used[q] && n == want {
						used[q] = true
						assigned[k-a] = n
						break
					}
				}
			}
			q := 0
			for k := range assigned {
				if assigned[k] != "" {
					continue
				}
				for used[q] {
					q++
				}
				used[q] = true
				assigned[k] = names[q]
			}
			for k := a; k < b; k++ {
				_, p := game(pairs[k][1])
				*p = assigned[k-a]
			}
		}
		a = b
	}
}
