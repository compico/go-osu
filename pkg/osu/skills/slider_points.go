package skills

import (
	"math"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/vector2d"
)

// ApproximateSliderPoints calculates the dynamic repeat durations, end times,
// repeat checkpoints, ticks, and equidistant lerp points for all slider hit objects.
//
// Fits perfectly into your concurrency model by executing on the private *MapData instance context.
func (md *MapData) approximateSliderPoints() {
	var timingPointOffsets []float64
	var beatLengths []float64
	var base float64

	for _, tp := range md.TimingPoints {
		timingPointOffsets = append(timingPointOffsets, float64(tp.Offset))
		if tp.Inherited {
			beatLengths = append(beatLengths, base)
		} else {
			beatLengths = append(beatLengths, tp.BeatInterval)
			base = tp.BeatInterval
		}
	}

	// Loop over each HitObject and process Slider-specific math
	for idx := range md.Map.HitObjects {
		hitObject := &md.Map.HitObjects[idx]

		if hitObject.Type.IsHitSlider() {
			timingPointIndex := getValuePos(timingPointOffsets, float64(hitObject.Time))
			if timingPointIndex == -1 {
				timingPointIndex = 0
			}

			bpm := md.TimingPoints[timingPointIndex].Bpm
			sm := md.TimingPoints[timingPointIndex].Sm

			debugf("[SLIDERTIME] time=%v tpIndex=%v bpm=%v sm=%v mapSM=%v pixelLength=%v repeat=%v\n",
				hitObject.Time, timingPointIndex, bpm, sm, md.Map.SliderMultiplier, hitObject.PixelLength, hitObject.Repeat)

			hitObject.ToRepeatTime = int(math.Round(
				((-600.0 / bpm) *
					hitObject.PixelLength *
					sm) /
					(100.0 * md.Map.SliderMultiplier),
			))
			hitObject.EndTime = hitObject.Time + hitObject.ToRepeatTime*hitObject.Repeat

			debugf("[SLIDERTIME] toRepeatTime=%v endTime=%v\n", hitObject.ToRepeatTime, hitObject.EndTime)

			for i := hitObject.Time; i < hitObject.EndTime; i += hitObject.ToRepeatTime {
				if i > hitObject.EndTime {
					break
				}
				hitObject.RepeatTimes = append(hitObject.RepeatTimes, i)
			}

			tickInterval := int(beatLengths[timingPointIndex] / md.Map.SliderTickRate)
			const errInterval = 10
			j := 1

			debugf("[SLIDERTIME] beatLength=%v st=%v tickInterval=%v\n",
				beatLengths[timingPointIndex], md.Map.SliderTickRate, tickInterval)

			for i := hitObject.Time + tickInterval; i < (hitObject.EndTime - errInterval); i += tickInterval {
				if i > hitObject.EndTime {
					break
				}

				tickTime := hitObject.Time + (tickInterval * j)
				if tickTime < 0 {
					break
				}

				hitObject.Ticks = append(hitObject.Ticks, tickTime)
				j++
			}

			debugf("[SLIDERTIME] ticks.size()=%v ticks=%v\n", len(hitObject.Ticks), hitObject.Ticks)

			if (absInt(hitObject.EndTime-hitObject.Time) < 100) && (len(hitObject.Ticks) == 0) {
				ho := &osu.HitObject{
					Curves: []vector2d.Vector2dd{
						vector2d.New(hitObject.Pos.X, hitObject.Pos.Y),
						vector2d.New(
							hitObject.Pos.X+float64(tickInterval)/md.Map.SliderTickRate,
							hitObject.Pos.Y+float64(tickInterval)/md.Map.SliderTickRate,
						),
					},
					Pos:          hitObject.Pos,
					Type:         hitObject.Type,
					Time:         hitObject.Time,
					EndTime:      hitObject.Time + 101,
					ToRepeatTime: hitObject.Time + 101,
					Repeat:       1,
					PixelLength:  100,
					CurveType:    osu.LinearCurve,
				}

				debugf("[SLIDERTIME] short slider conversion at time=%v\n", hitObject.Time)

				md.Map.HitObjects[idx] = *ho
			}
		} else {
			hitObject.EndTime = hitObject.Time
		}
	}
}
