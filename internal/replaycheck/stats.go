package replaycheck

import (
	"fmt"
	"sort"
	"strings"
)

// StatItem is a replay that differs from the game, for Stats.
type StatItem struct {
	Size   int
	Diffs  []string
	Failed bool
	Rows   []ObjRow
}

// Stats are the numbers to follow when the simulation is improved: they go down
// as it gets closer to the game.
type Stats struct {
	Same, Differ, Failed int
	// SizeSum is the sum of the sizes of all replays that differ (the number of
	// objects that have another result than in the game, as counted by the
	// counts of 300, 100, 50 and misses).
	SizeSum int
	// ComboDiffer is the number of replays with another max combo.
	ComboDiffer int
	// SizeClass[k]: the replays that are k away (0, 2, 4, 6..9, 10..).
	SizeClass map[string]int
	// Kinds count the objects that differ by kind and the results "sim>game".
	Kinds map[string]int
}

// NewStats counts same replays that match the game and the items that do not.
func NewStats(same int, items []StatItem) Stats {
	st := Stats{Same: same, SizeClass: map[string]int{}, Kinds: map[string]int{}}
	for _, it := range items {
		if it.Failed {
			st.Failed++
			continue
		}
		st.Differ++
		st.SizeSum += it.Size
		for _, d := range it.Diffs {
			if strings.HasPrefix(d, "max combo") {
				st.ComboDiffer++
			}
		}
		switch {
		case it.Size <= 1:
			st.SizeClass[fmt.Sprintf("%d", it.Size)]++
		case it.Size <= 5:
			st.SizeClass["2-5"]++
		case it.Size <= 10:
			st.SizeClass["6-10"]++
		case it.Size <= 60:
			st.SizeClass["11-60"]++
		default:
			st.SizeClass[">60"]++
		}
		for _, r := range it.Rows {
			kind := "circle"
			switch {
			case r.Spinner:
				kind = "spinner"
			case r.Slider:
				kind = "slider"
			}
			st.Kinds[fmt.Sprintf("%s %s>%s", kind, r.Sim, r.Game)]++
		}
	}
	return st
}

func (s Stats) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "match the game %d, differ %d (could not be checked %d)\n", s.Same, s.Differ, s.Failed)
	fmt.Fprintf(&b, "size sum %d (objects with another result than in the game); max combo differs in %d replays\n", s.SizeSum, s.ComboDiffer)
	var classes []string
	for k := range s.SizeClass {
		classes = append(classes, k)
	}
	sort.Strings(classes)
	b.WriteString("replays by size:")
	for _, k := range classes {
		fmt.Fprintf(&b, " %s: %d;", k, s.SizeClass[k])
	}
	b.WriteString("\n")
	type kv struct {
		k string
		v int
	}
	var kinds []kv
	for k, v := range s.Kinds {
		kinds = append(kinds, kv{k, v})
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].v > kinds[j].v })
	b.WriteString("objects that differ (kind sim>game), in objects.csv:")
	for _, e := range kinds {
		fmt.Fprintf(&b, " %s: %d;", e.k, e.v)
	}
	b.WriteString("\n")
	return b.String()
}
