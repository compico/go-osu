package sim

import (
	"math"

	"github.com/compico/go-osu/pkg/osu"
)

const stackDistance = 3 // objects closer than this (in pixels) stack

// preempt is the time in ms an object is visible before its time (AR).
func preempt(ar float64) float64 {
	switch {
	case ar < 5:
		return 1800 - 120*ar
	case ar == 5:
		return 1200
	default:
		return 1200 - 150*(ar-5)
	}
}

type point struct{ x, y float64 }

func dist(a, b point) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

// stackOffsets gives, for every hit object, how far the game moves it up and
// left because it lies under the next objects of a stack (the same on x and y,
// zero for objects that are not stacked). The heights are found as the game
// does it, the objects are moved by StackHeight * scale * -6.4.
func stackOffsets(bm *osu.Beatmap, states []timingState, cs, ar float64) []float64 {
	n := len(bm.HitObjects)
	pos := make([]point, n)
	endPos := make([]point, n)
	start := make([]float64, n)
	end := make([]float64, n)
	spinner := make([]bool, n)
	slider := make([]bool, n)
	for i, ho := range bm.HitObjects {
		pos[i] = point{ho.Pos.X, ho.Pos.Y}
		endPos[i] = pos[i]
		start[i] = float64(ho.Time)
		end[i] = start[i]
		switch {
		case ho.Type.IsHitSpinner():
			spinner[i] = true
			end[i] = float64(ho.EndTime)
		case ho.Type.IsHitSlider():
			slider[i] = true
			if s := newSlider(bm, states, ho, false); s != nil {
				end[i] = s.end()
				last := s.path[len(s.path)-1]
				if s.spans%2 == 0 {
					last = s.path[0]
				}
				endPos[i] = point{last.X, last.Y}
			}
		}
	}

	height := make([]int, n)
	threshold := preempt(ar) * bm.StackLeniency
	if bm.Format < 6 {
		// Maps of the old formats are stacked by the old algorithm.
		oneSpanEnd := make([]point, n)
		for i, ho := range bm.HitObjects {
			oneSpanEnd[i] = pos[i]
			if slider[i] {
				if s := newSlider(bm, states, ho, false); s != nil {
					last := s.path[len(s.path)-1]
					oneSpanEnd[i] = point{last.X, last.Y}
				}
			}
		}
		stackOld(height, pos, oneSpanEnd, slider, end, start, threshold)
	} else {
		stackNew(height, pos, endPos, start, end, spinner, slider, threshold)
	}

	scale := (1 - 0.7*(cs-5)/5) / 2
	out := make([]float64, n)
	for i, h := range height {
		out[i] = float64(h) * scale * -6.4
	}
	return out
}

// stackOld is the stacking of the beatmaps of format below 6 (lazer
// applyStackingOld). The objects that lie at the end of a one-span slider are
// moved down and right: a later circle gets a lower height than the one
// before it (labs: replays of a map of format v5, a stack of 12 circles).
func stackOld(height []int, pos, oneSpanEnd []point, slider []bool, end, start []float64, threshold float64) {
	n := len(height)
	for i := 0; i < n; i++ {
		if height[i] != 0 && !slider[i] {
			continue
		}
		startTime := end[i]
		sliderStack := 0
		for j := i + 1; j < n; j++ {
			if start[j]-threshold > startTime {
				break
			}
			pos2 := pos[i]
			if slider[i] {
				pos2 = oneSpanEnd[i]
			}
			if dist(pos[j], pos[i]) < stackDistance {
				height[i]++
				startTime = end[j]
			} else if dist(pos[j], pos2) < stackDistance {
				sliderStack++
				height[j] -= sliderStack
				startTime = end[j]
			}
		}
	}
}

func stackNew(height []int, pos, endPos []point, start, end []float64, spinner, slider []bool, threshold float64) {
	n := len(height)
	for i := n - 1; i > 0; i-- {
		if height[i] != 0 || spinner[i] {
			continue
		}
		cur := i
		k := i
		if !slider[i] {
			for k--; k >= 0; k-- {
				if spinner[k] {
					continue
				}
				if start[cur]-end[k] > threshold {
					break
				}
				if slider[k] && dist(endPos[k], pos[cur]) < stackDistance {
					offset := height[cur] - height[k] + 1
					for j := k + 1; j <= i; j++ {
						if dist(endPos[k], pos[j]) < stackDistance {
							height[j] -= offset
						}
					}
					break
				}
				if dist(pos[k], pos[cur]) < stackDistance {
					height[k] = height[cur] + 1
					cur = k
				}
			}
		} else {
			for k--; k >= 0; k-- {
				if spinner[k] {
					continue
				}
				if start[cur]-start[k] > threshold {
					break
				}
				if dist(endPos[k], pos[cur]) < stackDistance {
					height[k] = height[cur] + 1
					cur = k
				}
			}
		}
	}
}
