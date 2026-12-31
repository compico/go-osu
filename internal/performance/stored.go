package performance

import (
	"encoding/json"
	"math"

	"github.com/compico/go-osu/pkg/osu/skills"
)

// Version is the version of the calculation: it grows when Quality, Window or
// the way Compute works change, so that the stored results are calculated
// again.
const Version = 1

// StoredWindow is the width, in ms of the beatmap's own timeline, of the
// windows that the curves are stored in (see skills.ResampleMax).
const StoredWindow = 5000

// SkillCurve is the curve of one skill on the grid of windows: the difficulty
// of the beatmap and what the player showed, one value for every window.
type SkillCurve struct {
	Skill  string    `json:"skill"`
	Map    []float64 `json:"map"`
	Played []float64 `json:"played"`
}

// StoredCurves is what is kept of the curves of a play: the same grid for
// every skill. The middle of window k is at (k+0.5)*Window of the beatmap's
// time; Speed is the clock rate of the mods.
type StoredCurves struct {
	Window int          `json:"window"`
	Speed  float64      `json:"speed"`
	Skills []SkillCurve `json:"skills"`
}

// Store resamples the result of Compute onto windows of StoredWindow ms.
func Store(scores []SkillScore, speed float64) StoredCurves {
	out := StoredCurves{Window: StoredWindow, Speed: speed, Skills: make([]SkillCurve, 0, len(scores))}
	pts := func(s SkillScore, played bool) []skills.StrainPoint {
		p := make([]skills.StrainPoint, len(s.Curve))
		for i, c := range s.Curve {
			v := c.Map
			if played {
				v = c.Played
			}
			p[i] = skills.StrainPoint{Time: c.Time, Value: v}
		}
		return p
	}
	var all [][]skills.StrainPoint
	for _, s := range scores {
		all = append(all, pts(s, false))
	}
	n := skills.WindowCount(StoredWindow, speed, all...)
	for _, s := range scores {
		carry := s.Skill == "memory"
		get := func(played bool) []float64 {
			r := skills.ResampleMax(pts(s, played), StoredWindow, speed, n, carry)
			v := make([]float64, len(r))
			for i, p := range r {
				v[i] = math.Round(p.Value*100) / 100
			}
			return v
		}
		out.Skills = append(out.Skills, SkillCurve{Skill: s.Skill, Map: get(false), Played: get(true)})
	}
	return out
}

// JSON encodes the curves for the database.
func (c StoredCurves) JSON() string {
	b, _ := json.Marshal(c)
	return string(b)
}
