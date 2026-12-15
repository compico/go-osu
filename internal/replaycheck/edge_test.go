package replaycheck

import (
	"bytes"
	"strings"
	"testing"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/pkg/osu/sim"
)

func TestEdgeParts(t *testing.T) {
	const radius = 40
	events := []sim.Event{
		{Time: 100, Object: 1, Part: sim.PartTick, Hit: true, Held: true, Distance: 20},   // near the ball: not listed
		{Time: 200, Object: 1, Part: sim.PartTick, Hit: true, Held: true, Distance: 90},   // 2.25 radii, game hit: listed, agrees
		{Time: 300, Object: 1, Part: sim.PartTail, Hit: false, Held: true, Distance: 100}, // 2.5 radii, game hit: differs
		{Time: 400, Object: 2, Part: sim.PartTick, Hit: false, Held: false, Distance: 70}, // no key, game missed: not listed
		{Time: 500, Object: 2, Part: sim.PartHead, Hit: true, Held: true, Distance: 70},   // not a follow part
	}
	game := []osg.Event{{Time: 100}, {Time: 201}, {Time: 299}}
	got := edgeParts(events, radius, game)
	if len(got) != 2 || got[0].Time != 200 || got[1].Time != 300 {
		t.Fatalf("parts: %+v", got)
	}
	if got[0].Game != true || got[1].Game != true || got[1].Hit {
		t.Errorf("game/sim: %+v", got)
	}
	var b bytes.Buffer
	printEdgeParts(&b, got, false)
	out := b.String()
	if !strings.Contains(out, "1 parts judged differently") || !strings.Contains(out, "!\t") && !strings.Contains(out, "! ") {
		t.Errorf("output: %s", out)
	}
	if strings.Contains(out, "2.250") {
		t.Errorf("agreeing part printed without all: %s", out)
	}
	b.Reset()
	printEdgeParts(&b, got, true)
	if !strings.Contains(b.String(), "2.250") {
		t.Errorf("all: %s", b.String())
	}
}

func TestDivergeCombo(t *testing.T) {
	events := []sim.Event{
		{Time: 100, Hit: true, Combo: 1},
		{Time: 200, Hit: true, Combo: 2},
		{Time: 300, Hit: false, Combo: 0},
		{Time: 400, Hit: true, Combo: 1},
	}
	// The combo of an event of the game is the one before it.
	same := []osg.Event{{Time: 100, Combo: 0}, {Time: 200, Combo: 1}, {Time: 300, Combo: 2}, {Time: 400, Combo: 0}}
	if got := divergeCombo(events, same); len(got) != 0 {
		t.Errorf("same: %+v", got)
	}
	// The game does not break the combo at 300.
	other := []osg.Event{{Time: 100, Combo: 0}, {Time: 200, Combo: 1}, {Time: 300, Combo: 2}, {Time: 400, Combo: 2}}
	got := divergeCombo(events, other)
	if len(got) != 1 || got[0].Time != 400 || got[0].Game != 2 || got[0].Sim != 0 {
		t.Errorf("other: %+v", got)
	}
}

func TestCompareBreaks(t *testing.T) {
	events := []sim.Event{
		{Time: 100, Object: 1, Part: sim.PartHead, Hit: true, Combo: 1},
		{Time: 200, Object: 2, Part: sim.PartHead, Hit: false, Combo: 0}, // break, the game breaks later
		{Time: 300, Object: 2, Part: sim.PartTick, Hit: true, Combo: 1},
		{Time: 900, Object: 3, Part: sim.PartCircle, Hit: false, Combo: 0}, // not in the game
		{Time: 905, Object: 4, Part: sim.PartCircle, Hit: false, Combo: 0}, // already broken: not a break
		{Time: 1000, Object: 5, Part: sim.PartTail, Hit: false, Combo: 0},
	}
	game := []osg.Event{{Time: 100, Combo: 0}, {Time: 300, Combo: 1}, {Time: 400, Combo: 0}, {Time: 600, Combo: 1}, {Time: 700, Combo: 1}}
	b := compareBreaks(events, game)
	if b.Sim != 2 || b.Game != 1 {
		t.Fatalf("counts: %+v", b)
	}
	if len(b.OnlySim) != 1 || b.OnlySim[0].Time != 900 || len(b.OnlyGame) != 0 {
		t.Errorf("only: %+v", b)
	}
}
