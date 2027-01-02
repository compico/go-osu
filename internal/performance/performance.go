// Package performance combines the difficulty curves of a beatmap (package
// skills) with the judgements of a play (the .osg file of the game) into the
// value of every skill the player actually showed: "PP, but by skill".
//
// The value of a point of a curve (what the graphs show) is the difficulty
// there times the quality of the play around it (the mean of the objects within
// Window): where the play dipped.
//
// The value of a skill is counted like the pp of lazer (osu.Game.Rulesets.Osu,
// OsuPerformanceCalculator): the difficulty of the beatmap in the skill times
// the penalty of the misses (MissPenalty) times the accuracy of the play. A full
// combo is not penalized at all, and the first miss is already a step down.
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
	// The quality of the whole play (like its accuracy): a play that is lost as
	// a whole does not keep a skill because some of its parts were played well.
	overall := 1.0
	if len(quality) > 0 {
		var all float64
		for _, q := range quality {
			all += q
		}
		overall = all / float64(len(quality))
	}
	// The counts of the play, for the penalty of the misses and the accuracy.
	var misses, great, ok, meh float64
	for _, r := range in.Results {
		switch r {
		case Miss:
			misses++
		case Meh:
			meh++
		case Ok:
			ok++
		case Great:
			great++
		}
	}
	// Objects without a result are misses, like everywhere here.
	misses += float64(max(0, len(in.ObjectTimes)-len(in.Results)))
	accuracy := 1.0
	if total := float64(len(in.ObjectTimes)); total > 0 {
		accuracy = (6*great + 2*ok + meh) / (6 * total)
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
			// No object within the window (a pause, or the curve goes on after
			// the last object): the play is judged by the objects next to it,
			// the one before and the one after, not by nothing — otherwise a
			// gap in the objects would give the skill in full.
			var n, q float64
			if lo > 0 {
				q += quality[lo-1]
				n++
			}
			if lo < len(quality) {
				q += quality[lo]
				n++
			}
			if n == 0 {
				return 1
			}
			return q / n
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
		for i, p := range s.points {
			q := around(float64(p.Time))
			v := p.Value * q
			if s.cumulative {
				// The curve is a sum over the map: the play keeps the share of every
				// increment that it played, and of the whole play.
				q *= overall
				played += (p.Value - prev) * q
				prev = p.Value
				v = played
			}
			ss.Curve[i] = Point{Time: p.Time, Map: p.Value, Played: v}
			if s.cumulative {
				ss.Map, ss.Played = p.Value, v
			} else {
				ss.Map = max(ss.Map, p.Value)
			}
		}
		if !s.cumulative {
			ss.Played = ss.Map * MissPenalty(misses, DifficultStrainCount(s.points)) * accuracy
		}
		out = append(out, ss)
	}
	return out
}

// DifficultStrainSection is the width, in ms of the curves' timeline, of the
// sections the curve is cut into to count its difficult strains (the section of
// the strains of lazer).
const DifficultStrainSection = 400

// DifficultStrainCount is the number of the sections of a skill that are hard
// for it, like lazer's DifficultStrainCount: every section (the strongest point
// in it) counts by how close it is to the strongest section, from 0 (far below)
// to 1 (as strong), with a steep step around the middle. A skill that is hard
// all over the map has many of them, one with a single spike has few.
func DifficultStrainCount(points []skills.StrainPoint) float64 {
	sections := map[int]float64{}
	var top float64
	for _, p := range points {
		b := int(float64(p.Time) / DifficultStrainSection)
		sections[b] = max(sections[b], p.Value)
		top = max(top, p.Value)
	}
	if top <= 0 {
		return 0
	}
	var n float64
	for _, v := range sections {
		n += 1 / (1 + math.Exp(-(v/top*12 - 6)))
	}
	return n
}

// MissPenalty is the part of a skill that is left after the misses, lazer's
// calculateMissPenalty: 0.93 / (misses / (4 ln(difficultStrains)) + 1). It
// assumes that the misses are on the hardest parts of the map, and the more
// difficult strains the map has, the less a miss costs. With no misses there is
// no penalty, so the first miss is a step down (at least 7%).
func MissPenalty(misses, difficultStrains float64) float64 {
	if misses <= 0 {
		return 1
	}
	l := 4 * math.Log(difficultStrains)
	if l <= 0 || math.IsNaN(l) {
		return 0 // nothing to spread the misses over
	}
	return 0.93 / (misses/l + 1)
}
