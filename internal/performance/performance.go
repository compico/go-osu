// Package performance combines the difficulty curves of a beatmap (package
// skills) with the judgements of a play (the .osg file of the game) into the
// value of every skill the player actually showed: "PP, but by skill".
//
// It is plain computation: no database, no files. The service reads the
// beatmap, the curves and the .osg and calls Compute.
package performance

import (
	"math"
	"sort"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/skills"
)

// Result is the judgement of one object.
type Result uint8

const (
	Miss  Result = iota
	Meh          // 50
	Ok           // 100
	Great        // 300
)

// Quality is how well the object is played, 0..1. It is what a judgement
// takes away from the difficulty around the object.
var Quality = [...]float64{Miss: 0, Meh: 0.2, Ok: 0.5, Great: 1}

// Window is the half-width, in ms of the curves' timeline, of the part of the
// play around a point of a curve that decides how well the point is played.
const Window = 2000

// ResultsFromOSG returns the judgement of every object of the play, in the
// order of the objects: the game writes an event for every judgement, and
// the event where one of the counters 300/100/50/miss grows is the verdict of
// the next object. The events between them (heads and ticks of sliders) are
// skipped.
//
// The counts of the whole score (final, the score of the replay or of
// scores.db) are added at the end, in case the game did not write an event
// for the last object.
func ResultsFromOSG(f *osg.File, final osu.Score) []Result {
	var out []Result
	var prev osg.Event
	// One event can finish more than one object (a slider and a circle on
	// the same moment), so the growth of every counter is taken.
	verdict := func(e osg.Event) {
		add := func(n uint16, r Result) {
			for ; n > 0; n-- {
				out = append(out, r)
			}
		}
		add(e.CountMiss-min(e.CountMiss, prev.CountMiss), Miss)
		add(e.Count50-min(e.Count50, prev.Count50), Meh)
		add(e.Count100-min(e.Count100, prev.Count100), Ok)
		add(e.Count300-min(e.Count300, prev.Count300), Great)
	}
	for _, e := range f.Events {
		verdict(e)
		prev = e
	}
	verdict(osg.Event{
		Count300: final.Count300, Count100: final.Count100,
		Count50: final.Count50, CountMiss: final.CountMiss,
	})
	return out
}

// Point is one point of the curve of a skill: the difficulty of the beatmap
// there and what the player showed.
type Point struct {
	Time   int     `json:"time"`
	Map    float64 `json:"map"`
	Played float64 `json:"played"`
}

// SkillScore is the value of one skill of the beatmap and of the play, and
// how the play lost it over the time.
type SkillScore struct {
	Skill string  `json:"skill"`
	Map   float64 `json:"map"`
	// Played is calculated from the curve the same way the skill itself is: the
	// maximum of the curve (for Memory, whose curve is cumulative, its end).
	Played float64 `json:"played"`
	Curve  []Point `json:"curve"`
}

// Input is a play to calculate.
type Input struct {
	Curves *skills.Curves
	// ObjectTimes are the start times of the objects of the beatmap, in ms of the
	// beatmap's own timeline (not divided by the speed of DT or HT).
	ObjectTimes []float64
	Results     []Result
}

// Compute returns the score of every skill that has a curve. Skills are in a
// fixed order. The objects that have no result (the play was left early) are
// counted as misses; the extra results are ignored.
func Compute(in Input) []SkillScore {
	c := in.Curves
	if c == nil {
		return nil
	}
	speed := c.Speed
	if speed <= 0 {
		speed = 1
	}
	times := make([]float64, len(in.ObjectTimes)) // on the timeline of the curves
	quality := make([]float64, len(in.ObjectTimes))
	for i, t := range in.ObjectTimes {
		times[i] = t / speed
		if i < len(in.Results) {
			quality[i] = Quality[in.Results[i]]
		}
	}
	// Prefix sums, to take the mean quality of a window in O(log n).
	sum := make([]float64, len(quality)+1)
	for i, q := range quality {
		sum[i+1] = sum[i] + q
	}
	around := func(t float64) float64 {
		lo := sort.SearchFloat64s(times, t-Window)
		hi := sort.Search(len(times), func(i int) bool { return times[i] > t+Window })
		if hi <= lo {
			return 1 // no object around: nothing could be lost
		}
		return (sum[hi] - sum[lo]) / float64(hi-lo)
	}

	list := []struct {
		name       string
		points     []skills.StrainPoint
		cumulative bool
	}{
		{"stamina", c.Stamina, false},
		{"tenacity", c.Tenacity, false},
		{"agility", c.Agility, false},
		{"precision", c.Precision, false},
		{"accuracy", c.Accuracy, false},
		{"reading", c.Reading, false},
		{"reaction", c.Reaction, false},
		{"memory", c.Memory, true},
	}
	var out []SkillScore
	for _, s := range list {
		if len(s.points) == 0 {
			continue
		}
		ss := SkillScore{Skill: s.name, Curve: make([]Point, len(s.points))}
		var prev, played float64
		peaks := map[int]peak{}
		for i, p := range s.points {
			q := around(float64(p.Time))
			v := p.Value * q
			if s.cumulative {
				// The curve is a sum over the map: the play keeps the share of every
				// increment that it played.
				played += (p.Value - prev) * q
				prev = p.Value
				v = played
			}
			ss.Curve[i] = Point{Time: p.Time, Map: p.Value, Played: v}
			if s.cumulative {
				ss.Map, ss.Played = p.Value, v
			} else {
				ss.Map = max(ss.Map, p.Value)
				// the strongest point of every bucket of time
				b := int(float64(p.Time) / PeakBucket)
				if cur, ok := peaks[b]; !ok || p.Value > cur.value {
					peaks[b] = peak{value: p.Value, quality: q}
				}
			}
		}
		if !s.cumulative {
			ss.Played = ss.Map * topQuality(peaks)
		}
		out = append(out, ss)
	}
	return out
}

// PeakBucket is the width of the buckets of time (ms of the curves'
// timeline) that the peaks of a skill are looked for in: a spike of a few
// notes is one peak, however many points of the curve it has.
const PeakBucket = 4000

const (
	// PeakShare is the part of the buckets (the hardest ones for the skill)
	// that the play of the skill is judged by, at least MinPeaks of them.
	PeakShare = 0.1
	MinPeaks  = 3
	// PeakWeight is the weight of a bucket against the one that is harder.
	PeakWeight = 0.9
)

type peak struct{ value, quality float64 }

// topQuality is the mean quality of the play in the hardest buckets of the
// skill, the hardest one weighing the most: it is how well the hard parts of
// the map were played. One good spike does not save a bad play.
func topQuality(peaks map[int]peak) float64 {
	list := make([]peak, 0, len(peaks))
	for _, p := range peaks {
		list = append(list, p)
	}
	if len(list) == 0 {
		return 0
	}
	sort.Slice(list, func(i, j int) bool { return list[i].value > list[j].value })
	k := min(len(list), max(MinPeaks, int(math.Ceil(PeakShare*float64(len(list))))))
	var sum, sumW float64
	w := 1.0
	for _, p := range list[:k] {
		sum += w * p.quality
		sumW += w
		w *= PeakWeight
	}
	return sum / sumW
}
