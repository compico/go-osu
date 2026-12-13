package osu

import (
	"math"

	"github.com/compico/go-osu/pkg/vector2d"
)

type Slider struct {
	Curve  []vector2d.Vector2dd
	Ncurve int
}

const CurvePointsSeparation = 5.0

// NewSlider replicates the original C++ Slider constructor, handling control point extraction
// and parsing individual curve segments.
func NewSlider(hitObject *HitObject, line bool) *Slider {
	s := &Slider{}

	controlPointsCount := len(hitObject.Curves) + 1
	var points []vector2d.Vector2dd
	var lastPoi vector2d.Vector2dd = vector2d.New(-1.0, -1.0)

	getX := func(i int) float64 {
		if i == 0 {
			return hitObject.Pos.X
		}
		return hitObject.Curves[i-1].X
	}

	getY := func(i int) float64 {
		if i == 0 {
			return hitObject.Pos.Y
		}
		return hitObject.Curves[i-1].Y
	}

	var beziers []*Bezier

	// Splitting logic:
	// - If line is true (Linear slider): split into 2-point Beziers sequentially
	// - If line is false (Bezier slider): split into segments when encountering a duplicate (red) point
	for i := 0; i < controlPointsCount; i++ {
		tpoi := vector2d.New(getX(i), getY(i))
		if line {
			if !lastPoi.Equals(vector2d.New(-1.0, -1.0)) {
				points = append(points, tpoi)
				beziers = append(beziers, NewBezier(points))
				points = nil
			}
		} else if !lastPoi.Equals(vector2d.New(-1.0, -1.0)) && tpoi.Equals(lastPoi) {
			if len(points) >= 2 {
				beziers = append(beziers, NewBezier(points))
			}
			points = nil
		}
		points = append(points, tpoi)
		lastPoi = tpoi
	}

	if line || len(points) < 2 {
		// trying to continue Bezier with less than 2 points, ignore trailing point
	} else {
		beziers = append(beziers, NewBezier(points))
	}

	s.Init(beziers, hitObject)
	return s
}

func isValidSliderPixelLength(pixelLength float64) bool {
	return pixelLength > 0 && !math.IsInf(pixelLength, 0)
}

// Init compiles multi-segment curves and generates exactly equidistant tracking points
func (s *Slider) Init(curvesList []*Bezier, hitObject *HitObject) {
	if !isValidSliderPixelLength(hitObject.PixelLength) {
		// Malformed maps can contain negative, NaN, or infinite slider lengths.
		// Treat these as a degenerate slider so they cannot produce an invalid
		// slice length or crash processing of the rest of the map.
		s.Ncurve = 0
		s.Curve = []vector2d.Vector2dd{hitObject.Pos}
		hitObject.EndPoint = hitObject.Pos
		return
	}

	s.Ncurve = int(hitObject.PixelLength / CurvePointsSeparation)
	s.Curve = make([]vector2d.Vector2dd, s.Ncurve+1)

	if len(curvesList) == 0 {
		curvesList = append(curvesList, NewBezier([]vector2d.Vector2dd{hitObject.Pos}))
		hitObject.EndPoint = hitObject.Pos
	}

	var distanceAt float64 = 0
	var curveCounter int = 0
	var curPoint int = 0

	curCurve := curvesList[curveCounter]
	curveCounter++
	lastCurve := curCurve.curvePoints[0]
	var lastDistanceAt float64 = 0

	pixelLength := hitObject.PixelLength

	for i := 0; i < s.Ncurve+1; i++ {
		prefDistance := int(float64(i) * pixelLength / float64(s.Ncurve))
		for distanceAt < float64(prefDistance) {
			lastDistanceAt = distanceAt
			lastCurve = curCurve.curvePoints[curPoint]
			curPoint++

			if curPoint >= curCurve.curveCount {
				if curveCounter < len(curvesList) {
					curCurve = curvesList[curveCounter]
					curveCounter++
					curPoint = 0
				} else {
					curPoint = curCurve.curveCount - 1
					if lastDistanceAt == distanceAt {
						break
					}
				}
			}
			distanceAt += curCurve.curveDistanceAt(curPoint)
		}
		thisCurve := curCurve.curvePoints[curPoint]

		// Interpolate intermediate positions
		if distanceAt-lastDistanceAt > 1.0 {
			t := (float64(prefDistance) - lastDistanceAt) / (distanceAt - lastDistanceAt)
			s.Curve[i] = vector2d.New(
				lerp(lastCurve.X, thisCurve.X, t),
				lerp(lastCurve.Y, thisCurve.Y, t),
			)
		} else {
			s.Curve[i] = thisCurve
		}
	}
}

// lerp is the linear interpolation of a and b at t.
func lerp(a, b, t float64) float64 {
	return a*(1-t) + b*t
}
