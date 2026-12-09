package replaycheck

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

// Lookup finds the .osu file of a beatmap by its md5. ok is false when the
// beatmap is not in the library.
type Lookup func(md5 string) (path string, ok bool, err error)

// Pick chooses a random replay from the Data/r folder that can be checked: it
// has an .osu file (found by lookup) and an .osg next to it, and is a
// osu!standard play. Replays are tried in a random order, so every call is
// likely to give another one.
func Pick(dataR string, lookup Lookup, rng *rand.Rand) (Options, error) {
	files, err := filepath.Glob(filepath.Join(dataR, "*.osr"))
	if err != nil {
		return Options{}, err
	}
	rng.Shuffle(len(files), func(i, j int) { files[i], files[j] = files[j], files[i] })

	var withOSG int
	for _, f := range files {
		base := strings.TrimSuffix(f, filepath.Ext(f))
		osgPath := base + ".osg"
		if _, err := os.Stat(osgPath); err != nil {
			continue
		}
		withOSG++

		// The name is <beatmap md5>-<time>.osr.
		md5, _, found := strings.Cut(filepath.Base(base), "-")
		if !found {
			continue
		}
		mapPath, ok, err := lookup(md5)
		if err != nil {
			return Options{}, err
		}
		if !ok {
			continue
		}
		if _, err := os.Stat(mapPath); err != nil {
			continue
		}
		var rp replay.Replay
		if replay.Unmarshal(f, &rp) != nil || rp.Mode != osu.ModeOsu {
			continue
		}
		return Options{Replay: f, Map: mapPath, OSG: osgPath}, nil
	}
	return Options{}, fmt.Errorf("no replay in %s can be checked (%d replays, %d with an .osg, none of them with a beatmap in the library): %w",
		dataR, len(files), withOSG, errNone)
}

// MD5OfName is the beatmap md5 in the name of a replay file of the game
// (<beatmap md5>-<time>.osr).
func MD5OfName(path string) string {
	md5, _, _ := strings.Cut(filepath.Base(path), "-")
	return md5
}

var errNone = errors.New("nothing to check")
