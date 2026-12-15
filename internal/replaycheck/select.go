package replaycheck

import "strings"

// Item is a replay that differs from the game or could not be checked, for Select.
type Item struct {
	Name    string // file name of the replay without the extension: <md5 of the map>-<time>
	Failed  bool   // it could not be checked
	ErrKind string // for Failed: the error without what is of this replay only
}

// Select tells which of items to collect. The items are in the order of
// preference (the nearest to the game first), and limit is how many of the ones
// that could be checked are taken (0: all).
//
// The ones in exclude (by Name) are never taken: they were collected before.
// Of the ones that could not be checked, one for every kind of error is taken.
// The others are taken one for every map first, so that a map with many
// replays does not fill the list, and then, if there is room, the rest.
func Select(items []Item, limit int, exclude map[string]bool) []bool {
	take := make([]bool, len(items))
	errs := map[string]bool{}
	for i, it := range items {
		if it.Failed && !exclude[it.Name] && !errs[it.ErrKind] {
			errs[it.ErrKind] = true
			take[i] = true
		}
	}
	n := 0
	maps := map[string]bool{}
	for i, it := range items {
		if it.Failed || exclude[it.Name] || (limit > 0 && n >= limit) {
			continue
		}
		m, _, _ := strings.Cut(it.Name, "-")
		if !maps[m] {
			maps[m] = true
			take[i] = true
			n++
		}
	}
	for i, it := range items {
		if it.Failed || exclude[it.Name] || take[i] || (limit > 0 && n >= limit) {
			continue
		}
		take[i] = true
		n++
	}
	return take
}
