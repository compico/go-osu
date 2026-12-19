// Package replaycheck simulates a replay on its beatmap and prints what the
// simulation found next to what the game wrote down (the .osr and, when there
// is one, the .osg), to see where they differ.
package replaycheck

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"math"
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

// load reads the inputs of Run.
func load(o Options) (rp *replay.Replay, bm *osu.Beatmap, raw []byte, game *osg.File, err error) {
	rp = new(replay.Replay)
	if err := replay.Unmarshal(o.Replay, rp); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("replay: %w", err)
	}
	if rp.Mode != osu.ModeOsu {
		return nil, nil, nil, nil, fmt.Errorf("replay: only osu!standard is supported, the mode is %d", rp.Mode)
	}
	if raw, err = os.ReadFile(o.Map); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("map: %w", err)
	}
	bm = new(osu.Beatmap)
	if err := beatmap.Unmarshal(raw, bm); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("map: %w", err)
	}
	if o.OSG != "" {
		game = new(osg.File)
		if err := osg.Unmarshal(o.OSG, game); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("osg: %w", err)
		}
	}
	return rp, bm, raw, game, nil
}

// Run prints the report.
func Run(o Options, w io.Writer) error {
	rp, bm, raw, game, err := load(o)
	if err != nil {
		return err
	}
	return report(w, rp, bm, md5hex(raw), game, o.Verbose)
}

// Verdict is the result of Check.
type Verdict struct {
	// Skipped is why the replay cannot be checked yet; empty when it was.
	Skipped string
	// Diffs are the differences between the simulation and the game; empty
	// when they agree.
	Diffs []string
	// Size is how far the simulation is from the game: the sum of the
	// differences of the counts of 300, 100, 50 and misses.
	Size int
	// Rows are the objects whose result is not the one of the game (at most
	// maxRows; none when the replay has no .osg or its judgements cannot be
	// paired with the ones of the simulation).
	Rows []ObjRow
	// Near are slider ends with the same result as in the game but with the cursor
	// far from the ball (controls for the rules of the end of a slider).
	Near []ObjRow
}

// Check simulates the replay and compares the result with what the game wrote
// into the .osr: the counts of 300, 100, 50 and misses and the max combo.
func Check(o Options) (Verdict, error) {
	rp, bm, raw, game, err := load(o)
	if err != nil {
		return Verdict{}, err
	}
	if got := md5hex(raw); got != rp.BeatmapMD5 {
		return Verdict{Skipped: "the beatmap is another version (md5 differs)"}, nil
	}
	j := sim.Judge(bm, rp.Mods, rp.Frames)
	c := j.Counts()
	size := abs(c.Great-int(rp.Count300)) + abs(c.Ok-int(rp.Count100)) + abs(c.Meh-int(rp.Count50)) + abs(c.Miss-int(rp.CountMiss))
	v := Verdict{Diffs: diffs(c, rp), Size: size}
	if game != nil && len(v.Diffs) > 0 && size <= maxRows {
		v.Rows, v.Near = objectRows(bm, rp.Mods, j, game.Events, rp.Frames)
	}
	return v, nil
}

func diffs(c sim.Counts, rp *replay.Replay) []string {
	var out []string
	for _, f := range []struct {
		name      string
		got, want int
	}{
		{"300", c.Great, int(rp.Count300)},
		{"100", c.Ok, int(rp.Count100)},
		{"50", c.Meh, int(rp.Count50)},
		{"miss", c.Miss, int(rp.CountMiss)},
		{"max combo", c.MaxCombo, int(rp.MaxCombo)},
	} {
		if f.got != f.want {
			out = append(out, fmt.Sprintf("%s: simulation %d, game %d", f.name, f.got, f.want))
		}
	}
	return out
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
	fmt.Fprintf(w, "\nsimulation (circles and heads of sliders; the rest of the sliders and the spinners are not in it):\n")
	for _, c := range []struct {
		name string
		only bool
	}{{"circles and heads", false}, {"circles only", true}} {
		s := j.Stats(c.only)
		fmt.Fprintf(w, "  %-18s 300 %d, 100 %d, 50 %d, miss %d | UR %.2f, mean error early %.2f / late %.2f (min %.2f, max %.2f, mean %.2f) ms\n",
			c.name, s.Great, s.Ok, s.Meh, s.Miss, s.UnstableRate, s.MeanEarly, s.MeanLate, s.MinError, s.MaxError, s.MeanError)
	}

	counts := j.Counts()
	fmt.Fprintf(w, "\nresult of the objects (circles and sliders by their parts, spinners by their turns):\n")
	fmt.Fprintf(w, "  simulation  300 %d, 100 %d, 50 %d, miss %d, max combo %d\n", counts.Great, counts.Ok, counts.Meh, counts.Miss, counts.MaxCombo)
	fmt.Fprintf(w, "  game        300 %d, 100 %d, 50 %d, miss %d, max combo %d", rp.Count300, rp.Count100, rp.Count50, rp.CountMiss, rp.MaxCombo)
	fmt.Fprintln(w)
	for _, sp := range j.Spinners {
		fmt.Fprintf(w, "  spinner %d at %d: %.2f turns of %d needed, %s\n", sp.Index, bm.HitObjects[sp.Index].Time, sp.Turns, sp.Needed, sp.Result)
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

	if game != nil {
		matched, simOnly, osgOnly := matchEvents(j.Events, game.Events)
		fmt.Fprintf(w, "events: %d of the simulation (%d) match the %d of the game by time (within %d ms); %d are only in the simulation, %d only in the game\n",
			matched, len(j.Events), len(game.Events), eventTolerance, len(simOnly), len(osgOnly))
		divs := diverge(j.Events, game.Events)
		if len(divs) == 0 {
			fmt.Fprintln(w, "counts: the simulation has the same 300/100/50/miss as the game after every event")
		} else {
			fmt.Fprintf(w, "counts: the simulation differs from the game after %d events; the first changes of the difference (game | simulation, 300/100/50/miss):\n", len(divs))
			for _, d := range divs[:min(len(divs), 15)] {
				fmt.Fprintf(w, "  #%d t=%d: %v | %v\n", d.Index, d.Time, d.Game, d.Sim)
			}
		}
		printBreaks(w, compareBreaks(j.Events, game.Events))
		if cd := divergeCombo(j.Events, game.Events); len(cd) == 0 {
			fmt.Fprintln(w, "combo: the simulation has the same combo as the game after every event")
		} else {
			fmt.Fprintf(w, "combo: the simulation differs from the game after %d events; the first changes of the difference (game | simulation):\n", len(cd))
			for _, d := range cd[:min(len(cd), 15)] {
				fmt.Fprintf(w, "  #%d t=%d: %d | %d\n", d.Index, d.Time, d.Game, d.Sim)
			}
		}
		printEdgeParts(w, edgeParts(j.Events, j.Radius, game.Events), verbose)
		if verbose {
			list := func(title string, n int, line func(i int) string) {
				fmt.Fprintf(w, "%s (first %d):\n", title, min(n, 20))
				for i := 0; i < min(n, 20); i++ {
					fmt.Fprintln(w, "  "+line(i))
				}
			}
			list("only in the simulation", len(simOnly), func(i int) string {
				e := simOnly[i]
				return fmt.Sprintf("t=%.0f object %d %s hit=%v", e.Time, e.Object, e.Part, e.Hit)
			})
			list("only in the game", len(osgOnly), func(i int) string {
				return fmt.Sprintf("#%d t=%d combo %d", osgOnly[i], game.Events[osgOnly[i]].Time, game.Events[osgOnly[i]].Combo)
			})
		}
	}

	if verbose {
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "object\ttime\tkind\tresult\tfinal\tparts\tclick\terror\tdistance\tosg event")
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
			parts := "-"
			if h.Slider {
				parts = fmt.Sprintf("%d/%d", h.PartsHit, h.Parts)
			}
			fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%.1f\t%s\n", h.Index, ho.Time, kind, h.Result, h.Final, parts, click, errMs, h.Distance, nearest(game, ho.Time))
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

// eventTolerance is how far apart in ms the times of the same event can be.
const eventTolerance = 2

// matchEvents pairs the events of the simulation with the events of the game
// that happen at the same time. Both are in time order. It returns the number
// of pairs, the events of the simulation that have no pair and the indexes of
// the events of the game that have none.
func matchEvents(simEvents []sim.Event, game []osg.Event) (matched int, simOnly []sim.Event, osgOnly []int) {
	i, k := 0, 0
	for i < len(simEvents) && k < len(game) {
		a, b := simEvents[i].Time, float64(game[k].Time)
		switch {
		case math.Abs(a-b) <= eventTolerance:
			matched++
			i++
			k++
		case a < b:
			simOnly = append(simOnly, simEvents[i])
			i++
		default:
			osgOnly = append(osgOnly, k)
			k++
		}
	}
	simOnly = append(simOnly, simEvents[i:]...)
	for ; k < len(game); k++ {
		osgOnly = append(osgOnly, k)
	}
	return matched, simOnly, osgOnly
}

// divergence is an event of the game after which the counts of the simulation
// are not the ones of the game.
type divergence struct {
	Index     int
	Time      uint32
	Game, Sim [4]int
}

// diverge compares the counts after every event of the game with the counts
// of the simulation at the same time, and returns the events where the
// difference between them changes.
// comboDivergence is an event of the game after which the combo of the
// simulation is not the one of the game.
type comboDivergence struct {
	Index, Time int
	Game, Sim   int
}

// divergeCombo compares the combo of every event of the game with the combo of
// the simulation. The combo of an event of the game is the one before the event
// (counts and score are already of the event, the combo is not), so the combo of
// the simulation is the one after the last event before it.
// It returns the events where the
// difference between them changes and is not zero.
func divergeCombo(simEvents []sim.Event, game []osg.Event) []comboDivergence {
	var out []comboDivergence
	last := 0
	for k, g := range game {
		n := sort.Search(len(simEvents), func(i int) bool { return simEvents[i].Time >= float64(g.Time)-eventTolerance })
		sc := 0
		if n > 0 {
			sc = simEvents[n-1].Combo
		}
		diff := sc - int(g.Combo)
		if diff != last {
			if diff != 0 {
				out = append(out, comboDivergence{k, int(g.Time), int(g.Combo), sc})
			}
			last = diff
		}
	}
	return out
}

func diverge(simEvents []sim.Event, game []osg.Event) []divergence {
	type judged struct {
		time   float64
		counts [4]int
	}
	var js []judged
	var cum [4]int
	for _, e := range simEvents {
		if !e.Judged {
			continue
		}
		switch e.Result {
		case sim.Great:
			cum[0]++
		case sim.Ok:
			cum[1]++
		case sim.Meh:
			cum[2]++
		default:
			cum[3]++
		}
		js = append(js, judged{e.Time, cum})
	}

	var out []divergence
	var last [4]int
	for k, g := range game {
		n := sort.Search(len(js), func(i int) bool { return js[i].time > float64(g.Time)+eventTolerance })
		var sc [4]int
		if n > 0 {
			sc = js[n-1].counts
		}
		gc := [4]int{int(g.Count300), int(g.Count100), int(g.Count50), int(g.CountMiss)}
		var diff [4]int
		for i := range diff {
			diff[i] = sc[i] - gc[i]
		}
		if diff != last {
			if diff != ([4]int{}) {
				out = append(out, divergence{k, g.Time, gc, sc})
			}
			last = diff
		}
	}
	return out
}
