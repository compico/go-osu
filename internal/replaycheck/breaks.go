package replaycheck

import (
	"fmt"
	"io"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu/sim"
)

// breakTolerance is how far in ms a break of the simulation may be outside of
// the interval of the game where the combo was broken.
const breakTolerance = 150

// gameBreak is where the game broke the combo: between two of its events, the
// combo of the game before the second one is lower than before the first one.
type gameBreak struct {
	From, To int // times of the two events
	Combo    int // the combo that was broken
}

// breaks is the comparison of where the combo was broken.
type breaks struct {
	Sim, Game int // number of breaks
	OnlySim   []sim.Event
	OnlyGame  []gameBreak
}

// compareBreaks finds the breaks of the combo of the simulation and of the game
// and matches them by time. The game does not write the event of a miss at its
// time, so the time of a break of the game is known only up to two events.
func compareBreaks(events []sim.Event, game []osg.Event) breaks {
	var b breaks
	var gb []gameBreak
	for k := 1; k < len(game); k++ {
		if game[k].Combo < game[k-1].Combo {
			gb = append(gb, gameBreak{int(game[k-1].Time), int(game[k].Time), int(game[k-1].Combo)})
		}
	}
	var sb []sim.Event
	prev := 0
	for _, e := range events {
		if e.Part == sim.PartEnd {
			continue
		}
		if !e.Hit && e.Part != sim.PartTail && prev > 0 {
			sb = append(sb, e)
		}
		prev = e.Combo
	}
	b.Sim, b.Game = len(sb), len(gb)

	used := make([]bool, len(gb))
	for _, e := range sb {
		found := false
		for i, g := range gb {
			if !used[i] && e.Time >= float64(g.From-breakTolerance) && e.Time <= float64(g.To+breakTolerance) {
				used[i], found = true, true
				break
			}
		}
		if !found {
			b.OnlySim = append(b.OnlySim, e)
		}
	}
	for i, g := range gb {
		if !used[i] {
			b.OnlyGame = append(b.OnlyGame, g)
		}
	}
	return b
}

func printBreaks(w io.Writer, b breaks) {
	fmt.Fprintf(w, "breaks of the combo: simulation %d, game %d; %d only in the simulation, %d only in the game\n", b.Sim, b.Game, len(b.OnlySim), len(b.OnlyGame))
	for _, e := range b.OnlySim[:min(len(b.OnlySim), 15)] {
		fmt.Fprintf(w, "  only in the simulation: t=%.0f object %d %s (combo broken: %d)\n", e.Time, e.Object, e.Part, e.Combo)
	}
	for _, g := range b.OnlyGame[:min(len(b.OnlyGame), 15)] {
		fmt.Fprintf(w, "  only in the game: between t=%d and t=%d (combo %d)\n", g.From, g.To, g.Combo)
	}
}
