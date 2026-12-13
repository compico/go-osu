package replaycheck

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/replay"
)

// Lookup finds the .osu file of a beatmap by its md5. ok is false when the
// beatmap is not in the library.
type Lookup func(md5 string) (path string, ok bool, err error)

// Candidates lists the replays of the Data/r folder that can be checked: each
// has an .osu file (found by lookup), an .osg next to it, and is an
// osu!standard play. They are sorted by name, so the order is the same on every
// run. Skipped counts the replays that were left out.
//
// progress, when it is not nil, is called with the number of files looked at so far.
func Candidates(dataR string, lookup Lookup, progress func(done, total int)) (list []Options, skipped int, err error) {
	files, err := filepath.Glob(filepath.Join(dataR, "*.osr"))
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(files)

	for i, f := range files {
		if progress != nil {
			progress(i, len(files))
		}
		base := strings.TrimSuffix(f, filepath.Ext(f))
		osgPath := base + ".osg"
		if _, err := os.Stat(osgPath); err != nil {
			skipped++
			continue
		}
		// The name is <beatmap md5>-<time>.osr.
		mapPath, ok, err := lookup(MD5OfName(f))
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			skipped++
			continue
		}
		if _, err := os.Stat(mapPath); err != nil {
			skipped++
			continue
		}
		var rp replay.Replay
		if replay.Unmarshal(f, &rp) != nil || rp.Mode != osu.ModeOsu {
			skipped++
			continue
		}
		list = append(list, Options{Replay: f, Map: mapPath, OSG: osgPath})
	}
	if progress != nil {
		progress(len(files), len(files))
	}
	if len(list) == 0 {
		return nil, skipped, fmt.Errorf("no replay in %s can be checked (%d replays skipped: no .osg, no beatmap in the library or not osu!standard): %w",
			dataR, skipped, errNone)
	}
	return list, skipped, nil
}

// MD5OfName is the beatmap md5 in the name of a replay file of the game
// (<beatmap md5>-<time>.osr).
func MD5OfName(path string) string {
	md5, _, _ := strings.Cut(filepath.Base(path), "-")
	return md5
}

var errNone = errors.New("nothing to check")
