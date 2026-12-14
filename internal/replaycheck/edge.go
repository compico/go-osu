package replaycheck

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu/sim"
)

// The parts of sliders whose distance to the follow circle is of interest are
// those between these radii of the circle: the follow circle of the simulation
// is on this stretch, and so is the one of the game.
const (
	edgeFrom = 0.9
	edgeTo   = 2.5
)

// edgePart is a tick, a repeat or a tail of a slider: what the simulation
// decided, and what the game did.
type edgePart struct {
	sim.Event
	Radii float64 // Distance in radii of the circle
	Game  bool    // the game has an event for the part, so it is hit
}

// edgeParts lists the parts of sliders that are decided by the follow circle
// and either lie near its edge or are judged differently by the game. A part
// that the game missed has no event, so it is hit when the game has an event
// at its time. The list is in time order.
func edgeParts(events []sim.Event, radius float64, game []osg.Event) []edgePart {
	times := make([]float64, len(game))
	for i, g := range game {
		times[i] = float64(g.Time)
	}
	inGame := func(t float64) bool {
		i := sort.SearchFloat64s(times, t-eventTolerance)
		return i < len(times) && times[i] <= t+eventTolerance
	}
	var out []edgePart
	for _, e := range events {
		switch e.Part {
		case sim.PartTick, sim.PartRepeat, sim.PartTail:
		default:
			continue
		}
		p := edgePart{Event: e, Radii: e.Distance / radius, Game: inGame(e.Time)}
		near := e.Held && p.Radii >= edgeFrom && p.Radii <= edgeTo
		if near || p.Game != e.Hit {
			out = append(out, p)
		}
	}
	return out
}

// printEdgeParts prints the result of edgeParts. The ones the game judged
// differently are marked with !, and are always printed; the others only when
// all is set.
func printEdgeParts(w io.Writer, parts []edgePart, all bool) {
	var wrong int
	for _, p := range parts {
		if p.Game != p.Hit {
			wrong++
		}
	}
	fmt.Fprintf(w, "\nsliders: %d parts judged differently by the game (!), %d parts in all near the follow circle (%.1f to %.1f radii, key held):\n",
		wrong, len(parts), edgeFrom, edgeTo)
	if wrong == 0 && !all {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "\tobject\tpart\ttime\tdistance\tradii\tsimulation\tgame")
	for _, p := range parts {
		mark := ""
		if p.Game != p.Hit {
			mark = "!"
		} else if !all {
			continue
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%.0f\t%.1f\t%.3f\t%s\t%s\n", mark, p.Object, p.Part, p.Time, p.Distance, p.Radii, hitName(p.Hit), hitName(p.Game))
	}
	tw.Flush()
}

func hitName(b bool) string {
	if b {
		return "hit"
	}
	return "miss"
}
