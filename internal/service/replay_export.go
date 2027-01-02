package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/internal/performance"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/beatmap"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/osu/skills"
)

// ErrReplayNotFound is returned by ExportReplay for a name that is not a replay
// of Data/r or whose beatmap is not in the library.
var ErrReplayNotFound = errors.New("replay not found")

// exportObject is an object of the beatmap with the verdict that the log gave it.
type exportObject struct {
	Index   int     `json:"i"`
	Time    float64 `json:"time"`
	Verdict string  `json:"verdict"`
}

// exportPoint is a point of a curve at full resolution.
type exportPoint struct {
	Time   int     `json:"time"`
	Map    float64 `json:"map"`
	Played float64 `json:"played"`
}

type exportSkill struct {
	Skill  string        `json:"skill"`
	Map    float64       `json:"map"`
	Played float64       `json:"played"`
	Curve  []exportPoint `json:"curve"`
}

// ExportReplay packs everything that is needed to check the calculation of a
// replay somewhere else, as a zip: the original files (.osr, .osg and the .osu
// of the beatmap) and calc.json with what this calculation took and gave: the
// version and constants, the verdict of every object, the quality of the whole
// play and the curves of every skill at full resolution.
func (s *ReplayScanner) ExportReplay(ctx context.Context, name string) ([]byte, error) {
	rf, ok := parseReplayName(name)
	if !ok {
		return nil, ErrReplayNotFound
	}
	index, err := s.repos.Beatmaps.MD5Index(ctx)
	if err != nil {
		return nil, err
	}
	ref, ok := index[rf.md5]
	if !ok {
		return nil, ErrReplayNotFound
	}
	base := filepath.Join(s.osu.gamePath, "Data", "r", rf.name)
	osrData, err := os.ReadFile(base + ".osr")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReplayNotFound, err)
	}
	osgData, err := os.ReadFile(base + ".osg")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReplayNotFound, err)
	}
	osuPath := filepath.Join(s.osu.songsPath, ref.FolderName, ref.File)
	osuData, err := os.ReadFile(osuPath)
	if err != nil {
		return nil, fmt.Errorf("read beatmap: %w", err)
	}

	var rp replay.Replay
	if err := replay.Unmarshal(base+".osr", &rp); err != nil {
		return nil, fmt.Errorf("read replay: %w", err)
	}
	var og osg.File
	if err := osg.Unmarshal(base+".osg", &og); err != nil {
		return nil, fmt.Errorf("read osg: %w", err)
	}
	bm := &osu.Beatmap{}
	if err := beatmap.Unmarshal(osuData, bm); err != nil {
		return nil, fmt.Errorf("parse beatmap: %w", err)
	}

	results := performance.ResultsFromOSG(&og, rp.Score)
	curves := skills.ProcessCurves(bm, rp.Mods, s.vars)
	times := make([]float64, len(bm.HitObjects))
	objects := make([]exportObject, len(bm.HitObjects))
	var quality float64
	for i, h := range bm.HitObjects {
		times[i] = float64(h.Time)
		verdict := "none"
		if i < len(results) {
			verdict = []string{"miss", "50", "100", "300"}[results[i]]
			quality += performance.Quality[results[i]]
		}
		objects[i] = exportObject{Index: i, Time: times[i], Verdict: verdict}
	}
	if len(objects) > 0 {
		quality /= float64(len(objects))
	}
	scores := performance.Compute(performance.Input{Curves: curves, ObjectTimes: times, Results: results})

	sk := make([]exportSkill, len(scores))
	for i, sc := range scores {
		pts := make([]exportPoint, len(sc.Curve))
		for j, p := range sc.Curve {
			pts[j] = exportPoint{Time: p.Time, Map: p.Map, Played: p.Played}
		}
		sk[i] = exportSkill{Skill: sc.Skill, Map: sc.Map, Played: sc.Played, Curve: pts}
	}

	calc := map[string]any{
		"replay":          rf.name,
		"beatmap_id":      ref.ID,
		"beatmap_file":    filepath.Join(ref.FolderName, ref.File),
		"calc_version":    performance.Version,
		"mods":            int32(rp.Mods),
		"speed":           curves.Speed,
		"window_ms":       performance.Window,
		"quality_weights": map[string]float64{"miss": performance.Quality[performance.Miss], "50": performance.Quality[performance.Meh], "100": performance.Quality[performance.Ok], "300": performance.Quality[performance.Great]},
		"score": map[string]any{
			"score": rp.Score.Score, "max_combo": rp.MaxCombo,
			"300": rp.Count300, "100": rp.Count100, "50": rp.Count50, "miss": rp.CountMiss,
		},
		"osg_events":      len(og.Events),
		"hit_objects":     len(bm.HitObjects),
		"judgements":      len(results),
		"overall_quality": quality,
		"objects":         objects,
		"skills":          sk,
	}
	calcJSON, err := json.MarshalIndent(calc, "", " ")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct {
		name string
		data []byte
	}{
		{rf.name + ".osr", osrData},
		{rf.name + ".osg", osgData},
		{ref.File, osuData},
		{"calc.json", calcJSON},
	} {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// OpenReplay opens a replay in the game, like a double click on the .osr file
// does: osu! (started if it is not running) plays it.
func (s *ReplayScanner) OpenReplay(name string) error {
	rf, ok := parseReplayName(name)
	if !ok {
		return ErrReplayNotFound
	}
	osr := filepath.Join(s.osu.gamePath, "Data", "r", rf.name+".osr")
	if _, err := os.Stat(osr); err != nil {
		return fmt.Errorf("%w: %v", ErrReplayNotFound, err)
	}
	exe := filepath.Join(s.osu.gamePath, "osu!.exe")
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("osu!.exe is not in %s: %w", s.osu.gamePath, err)
	}
	cmd := exec.Command(exe, osr)
	cmd.Dir = s.osu.gamePath
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start osu!: %w", err)
	}
	go func() { _ = cmd.Wait() }() // not to leave a zombie
	return nil
}

// OpenBeatmap hands the .osu file of a difficulty to the game, like a double
// click on it does (osu! is started if it is not running). It is the way to
// open the map in the game itself: the osu:// links of the game open its site.
func (s *ReplayScanner) OpenBeatmap(ctx context.Context, beatmapID int32) error {
	index, err := s.repos.Beatmaps.MD5Index(ctx)
	if err != nil {
		return err
	}
	for _, ref := range index {
		if ref.ID != beatmapID {
			continue
		}
		path := filepath.Join(s.osu.songsPath, ref.FolderName, ref.File)
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("%w: %v", ErrReplayNotFound, err)
		}
		exe := filepath.Join(s.osu.gamePath, "osu!.exe")
		if _, err := os.Stat(exe); err != nil {
			return fmt.Errorf("osu!.exe is not in %s: %w", s.osu.gamePath, err)
		}
		cmd := exec.Command(exe, path)
		cmd.Dir = s.osu.gamePath
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start osu!: %w", err)
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	return ErrReplayNotFound
}
