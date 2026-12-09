// Package replaycheck simulates a replay on its beatmap and prints what the
// simulation found next to what the game wrote down (the .osr and, when there
// is one, the .osg), to see where they differ.
package replaycheck

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sort"
	"text/tabwriter"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/beatmap"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/osu/sim"
)

// Options are the inputs of Run.
type Options struct {
	Replay  string // .osr
	Map     string // .osu
	OSG     string // .osg, optional
	Verbose bool   // list every hit
}

// Run prints the report.
func Run(o Options, w io.Writer) error {
	var rp replay.Replay
	if err := replay.Unmarshal(o.Replay, &rp); err != nil {
		return fmt.Errorf("replay: %w", err)
	}
	if rp.Mode != osu.ModeOsu {
		return fmt.Errorf("replay: only osu!standard is supported, the mode is %d", rp.Mode)
	}
	raw, err := os.ReadFile(o.Map)
	if err != nil {
		return fmt.Errorf("map: %w", err)
	}
	var bm osu.Beatmap
	if err := beatmap.Unmarshal(raw, &bm); err != nil {
		return fmt.Errorf("map: %w", err)
	}
	var game *osg.File
	if o.OSG != "" {
		game = new(osg.File)
		if err := osg.Unmarshal(o.OSG, game); err != nil {
			return fmt.Errorf("osg: %w", err)
		}
	}
	return report(w, &rp, &bm, md5hex(raw), game, o.Verbose)
}

func md5hex(b []byte) string {
	s := md5.Sum(b)
	return hex.EncodeToString(s[:])
}

func report(w io.Writer, rp *replay.Replay, bm *osu.Beatmap, mapMD5 string, game *osg.File, verbose bool) error {
	fmt.Fprintf(w, "replay: %s, mods %s, score %d, combo %d, %d frames\n",
		rp.PlayerName, rp.Mods, rp.Score.Score, rp.MaxCombo, len(rp.Frames))
	fmt.Fprintf(w, "  game: 300 %d, 100 %d, 50 %d, miss %d (geki %d, katu %d)\n",
		rp.Count300, rp.Count100, rp.Count50, rp.CountMiss, rp.CountGeki, rp.CountKatu)
	if mapMD5 == rp.BeatmapMD5 {
		fmt.Fprintf(w, "map: the md5 matches the replay\n")
	} else {
		fmt.Fprintf(w, "map: WARNING the md5 %s is not the one of the replay (%s), this is another version of the map\n", mapMD5, rp.BeatmapMD5)
	}
	var circles, sliders, spinners int
	for _, ho := range bm.HitObjects {
		switch {
		case ho.Type.IsHitSlider():
			sliders++
		case ho.Type.IsHitSpinner():
			spinners++
		default:
			circles++
		}
	}
	fmt.Fprintf(w, "  %d objects: %d circles, %d sliders, %d spinners; the game counted %d judgements\n",
		len(bm.HitObjects), circles, sliders, spinners, int(rp.Count300)+int(rp.Count100)+int(rp.Count50)+int(rp.CountMiss))

	j := sim.Judge(bm, rp.Mods, rp.Frames)
	fmt.Fprintf(w, "\nsimulation (circles and heads of sliders; the rest of the sliders and spinners are not simulated yet):\n")
	for _, c := range []struct {
		name string
		only bool
	}{{"circles and heads", false}, {"circles only", true}} {
		s := j.Stats(c.only)
		fmt.Fprintf(w, "  %-18s 300 %d, 100 %d, 50 %d, miss %d | UR %.2f, mean error early %.2f / late %.2f (min %.2f, max %.2f, mean %.2f) ms\n",
			c.name, s.Great, s.Ok, s.Meh, s.Miss, s.UnstableRate, s.MeanEarly, s.MeanLate, s.MinError, s.MaxError, s.MeanError)
	}

	if game != nil {
		last := game.Events[len(game.Events)-1]
		fmt.Fprintf(w, "\nosg: %d events, final score %d, combo %d; last event 300 %d, 100 %d, 50 %d, miss %d, geki %d, katu %d\n",
			len(game.Events), game.Final.Score, game.Final.MaxCombo,
			last.Count300, last.Count100, last.Count50, last.CountMiss, last.CountGeki, last.CountKatu)
		if game.Final.Score != uint32(rp.Score.Score) {
			fmt.Fprintf(w, "osg: WARNING the final score is not the score of the replay\n")
		}
	}

	if verbose {
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "object\ttime\tkind\tresult\tclick\terror\tdistance\tosg event")
		for _, h := range j.Hits {
			ho := bm.HitObjects[h.Index]
			kind := "circle"
			if h.Slider {
				kind = "slider"
			}
			click, errMs := "-", "-"
			if h.Clicked {
				click = fmt.Sprint(h.Time)
				errMs = fmt.Sprintf("%.1f", h.Error)
			}
			fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%s\t%s\t%.1f\t%s\n", h.Index, ho.Time, kind, h.Result, click, errMs, h.Distance, nearest(game, ho.Time))
		}
		return tw.Flush()
	}
	return nil
}

// nearest describes the osg event that is the closest in time to t.
func nearest(game *osg.File, t int) string {
	if game == nil || len(game.Events) == 0 {
		return "-"
	}
	ev := game.Events
	i := sort.Search(len(ev), func(i int) bool { return int(ev[i].Time) >= t })
	best := -1
	for _, k := range []int{i - 1, i} {
		if k < 0 || k >= len(ev) {
			continue
		}
		if best < 0 || abs(int(ev[k].Time)-t) < abs(int(ev[best].Time)-t) {
			best = k
		}
	}
	e := ev[best]
	return fmt.Sprintf("#%d t=%d (%+d) combo %d", best, e.Time, int(e.Time)-t, e.Combo)
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}
