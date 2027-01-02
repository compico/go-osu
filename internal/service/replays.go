package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/compico/go-osu/internal/model"
	"github.com/compico/go-osu/internal/osg"
	"github.com/compico/go-osu/internal/performance"
	"github.com/compico/go-osu/internal/repository"
	"github.com/compico/go-osu/pkg/osu"
	"github.com/compico/go-osu/pkg/osu/beatmap"
	"github.com/compico/go-osu/pkg/osu/replay"
	"github.com/compico/go-osu/pkg/osu/skills"
)

// settingReplayScan is the setting that holds the FILETIME of the newest replay
// that a scan has seen: the replays that are newer are the new ones.
const settingReplayScan = "replay_scan_last_filetime"

// filetimeToUnix is the number of seconds between 1601-01-01 (FILETIME) and 1970-01-01.
const filetimeToUnix = 11644473600

// ReplayScanner calculates the skills that the player showed in the replays
// of Data/r (see package performance) and keeps the result in the database.
//
// A replay is calculated when the game has written its .osg next to it and its
// beatmap is in the library. The scan remembers the newest replay it has seen,
// so the next one looks only at the newer files; a full scan looks at all of
// them, calculates again those that were not calculated or were by an older
// version of the calculation, and tries again those that were skipped.
type ReplayScanner struct {
	osu    *Osu
	repos  *repository.Repos
	logger *slog.Logger
	vars   *skills.Vars

	mu sync.Mutex // one scan at a time
}

func NewReplayScanner(osuSvc *Osu, repos *repository.Repos, logger *slog.Logger) *ReplayScanner {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReplayScanner{
		osu:    osuSvc,
		repos:  repos,
		logger: logger.With("component", "replay-scan"),
		vars:   skills.NewVars(),
	}
}

// ErrScanRunning is returned by Scan when another scan is going on.
var ErrScanRunning = errors.New("a replay scan is already running")

// ScanResult says what a scan did.
type ScanResult struct {
	// Seen is the number of replays that it looked at.
	Seen int `json:"seen"`
	// Calculated were written to the database.
	Calculated int `json:"calculated"`
	// Skipped have no .osg, or their beatmap is not in the library, or they are
	// not osu!standard.
	Skipped int `json:"skipped"`
	// Failed could not be read or calculated.
	Failed int `json:"failed"`
}

// replayFile is a file of Data/r that is named like the game names a replay.
type replayFile struct {
	name     string // without the extension
	md5      model.MD5Hash
	filetime int64
}

// parseReplayName reads "<md5>-<FILETIME>" (the name of a replay without the
// extension). ok is false for any other name.
func parseReplayName(name string) (replayFile, bool) {
	i := strings.LastIndexByte(name, '-')
	if i < 0 {
		return replayFile{}, false
	}
	md5, err := model.ParseMD5Hash(name[:i])
	if err != nil {
		return replayFile{}, false
	}
	ft, err := strconv.ParseInt(name[i+1:], 10, 64)
	if err != nil || ft <= 0 {
		return replayFile{}, false
	}
	return replayFile{name: name, md5: md5, filetime: ft}, true
}

// Scan looks at the replays of Data/r. With full, all of them are looked at,
// otherwise only the ones newer than the last scan.
//
// Only one scan runs at a time: a second one gets ErrScanRunning.
func (s *ReplayScanner) Scan(ctx context.Context, full bool) (ScanResult, error) {
	if !s.mu.TryLock() {
		return ScanResult{}, ErrScanRunning
	}
	defer s.mu.Unlock()

	var res ScanResult
	dir := filepath.Join(s.osu.gamePath, "Data", "r")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, nil
		}
		return res, fmt.Errorf("read %s: %w", dir, err)
	}

	last := int64(0)
	if !full {
		v, err := s.repos.Settings.Value(ctx, settingReplayScan)
		if err != nil {
			return res, err
		}
		last, _ = strconv.ParseInt(v, 10, 64)
	}
	versions, err := s.repos.Performance.Versions(ctx)
	if err != nil {
		return res, err
	}

	var todo []replayFile
	newest := last
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".osr") {
			continue
		}
		rf, ok := parseReplayName(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if !ok {
			continue
		}
		if !full && rf.filetime <= last {
			continue
		}
		if v, done := versions[rf.name]; done && v == performance.Version {
			continue // calculated already
		}
		todo = append(todo, rf)
		newest = max(newest, rf.filetime)
	}
	res.Seen = len(todo)
	if len(todo) == 0 {
		return res, nil
	}

	index, err := s.repos.Beatmaps.MD5Index(ctx)
	if err != nil {
		return res, err
	}

	workers := max(1, runtime.GOMAXPROCS(0)-1)
	jobs := make(chan replayFile)
	type out struct {
		row  *model.ReplayPerformance
		skip bool
		err  error
		name string
	}
	results := make(chan out)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for rf := range jobs {
				row, skip, err := s.calculate(dir, rf, index)
				results <- out{row, skip, err, rf.name}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, rf := range todo {
			select {
			case jobs <- rf:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	var rows []model.ReplayPerformance
	flush := func() error {
		if err := s.repos.Performance.UpsertBatch(ctx, rows); err != nil {
			return err
		}
		res.Calculated += len(rows)
		rows = rows[:0]
		return nil
	}
	for r := range results {
		switch {
		case r.err != nil:
			res.Failed++
			s.logger.Warn("replay not calculated", "replay", r.name, "error", r.err)
		case r.skip:
			res.Skipped++
		default:
			rows = append(rows, *r.row)
			if len(rows) >= 200 {
				if err := flush(); err != nil {
					return res, err
				}
			}
		}
	}
	if err := flush(); err != nil {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err // the scan was cut: do not move the mark
	}
	if err := s.repos.Settings.SetValue(ctx, settingReplayScan, strconv.FormatInt(newest, 10)); err != nil {
		return res, err
	}
	s.logger.Info("replays scanned", "full", full, "seen", res.Seen, "calculated", res.Calculated, "skipped", res.Skipped, "failed", res.Failed)
	return res, nil
}

// calculate returns the row of one replay. skip is true when the replay is not
// for the scan: no .osg yet, no beatmap in the library, not osu!standard.
func (s *ReplayScanner) calculate(dir string, rf replayFile, index map[model.MD5Hash]repository.BeatmapRef) (row *model.ReplayPerformance, skip bool, err error) {
	ref, ok := index[rf.md5]
	if !ok {
		return nil, true, nil
	}
	base := filepath.Join(dir, rf.name)
	if _, err := os.Stat(base + ".osg"); err != nil {
		return nil, true, nil
	}

	var rp replay.Replay
	if err := replay.Unmarshal(base+".osr", &rp); err != nil {
		return nil, false, fmt.Errorf("read replay: %w", err)
	}
	if rp.Mode != osu.ModeOsu {
		return nil, true, nil
	}
	var og osg.File
	if err := osg.Unmarshal(base+".osg", &og); err != nil {
		return nil, false, fmt.Errorf("read osg: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(s.osu.songsPath, ref.FolderName, ref.File))
	if err != nil {
		return nil, false, fmt.Errorf("read beatmap: %w", err)
	}
	bm := &osu.Beatmap{}
	if err := beatmap.Unmarshal(data, bm); err != nil {
		return nil, false, fmt.Errorf("parse beatmap: %w", err)
	}

	results := performance.ResultsFromOSG(&og, rp.Score)
	if len(results) != len(bm.HitObjects) {
		return nil, false, fmt.Errorf("the log has %d judgements for %d objects", len(results), len(bm.HitObjects))
	}
	curves := skills.ProcessCurves(bm, rp.Mods, s.vars)
	times := make([]float64, len(bm.HitObjects))
	for i, h := range bm.HitObjects {
		times[i] = float64(h.Time)
	}
	scores := performance.Compute(performance.Input{Curves: curves, ObjectTimes: times, Results: results})

	row = &model.ReplayPerformance{
		ReplayName:  rf.name,
		BeatmapID:   ref.ID,
		Mods:        int32(rp.Mods),
		PlayedAt:    FiletimeToUnix(rf.filetime),
		CalcVersion: performance.Version,
		Score:       rp.Score.Score,
		MaxCombo:    rp.MaxCombo,
		Count300:    rp.Count300,
		Count100:    rp.Count100,
		Count50:     rp.Count50,
		CountMiss:   rp.CountMiss,
		Curves:      performance.Store(scores, curves.Speed).JSON(),
	}
	for _, sc := range scores {
		m, p := round2(sc.Map), round2(sc.Played)
		switch sc.Skill {
		case "stamina":
			row.MapStamina, row.PlayedStamina = m, p
		case "tenacity":
			row.MapTenacity, row.PlayedTenacity = m, p
		case "agility":
			row.MapAgility, row.PlayedAgility = m, p
		case "precision":
			row.MapPrecision, row.PlayedPrecision = m, p
		case "reading":
			row.MapReading, row.PlayedReading = m, p
		case "memory":
			row.MapMemory, row.PlayedMemory = m, p
		case "accuracy":
			row.MapAccuracy, row.PlayedAccuracy = m, p
		case "reaction":
			row.MapReaction, row.PlayedReaction = m, p
		}
	}
	return row, false, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ReplaysOfBeatmap returns the calculated replays of one beatmap, newest first.
func (s *ReplayScanner) ReplaysOfBeatmap(ctx context.Context, beatmapID int32) ([]model.ReplayPerformance, error) {
	return s.repos.Performance.ForBeatmap(ctx, beatmapID)
}

// Replay returns one calculated replay by its name, nil if there is none.
func (s *ReplayScanner) Replay(ctx context.Context, name string) (*model.ReplayPerformance, error) {
	return s.repos.Performance.Get(ctx, name)
}

// ReplayWithBeatmap returns one replay with the beatmap it was played on; nil
// when there is no such replay. The beatmap is empty when it has left the library.
func (s *ReplayScanner) ReplayWithBeatmap(ctx context.Context, name string) (*repository.ReplayListItem, error) {
	row, err := s.repos.Performance.Get(ctx, name)
	if err != nil || row == nil {
		return nil, err
	}
	item := &repository.ReplayListItem{ReplayPerformance: *row}
	info, err := s.repos.Performance.BeatmapInfo(ctx, row.BeatmapID)
	if err != nil {
		return nil, err
	}
	if info != nil {
		item.BeatmapSetID, item.SongTitle = info.BeatmapSetID, info.SongTitle
		item.ArtistName, item.Difficulty = info.ArtistName, info.Difficulty
	}
	return item, nil
}

// ReplayPage is a page of all the calculated replays.
type ReplayPage struct {
	Total int
	Items []repository.ReplayListItem
}

// ListReplays returns a page of all the calculated replays of the library,
// the newest first by default (see repository.ReplaySort), with the beatmaps they were
// played on, and the total number of them.
func (s *ReplayScanner) ListReplays(ctx context.Context, limit, offset int, sort repository.ReplaySort) (ReplayPage, error) {
	total, err := s.repos.Performance.Count(ctx)
	if err != nil {
		return ReplayPage{}, err
	}
	items, err := s.repos.Performance.List(ctx, limit, offset, sort)
	if err != nil {
		return ReplayPage{}, err
	}
	return ReplayPage{Total: total, Items: items}, nil
}

// profilePlays reads all the calculated replays as the plays of the profile.
func (s *ReplayScanner) profilePlays(ctx context.Context) ([]performance.Play, error) {
	rows, err := s.repos.Performance.ForProfile(ctx)
	if err != nil {
		return nil, err
	}
	plays := make([]performance.Play, len(rows))
	for i, r := range rows {
		// the order of performance.Skills
		plays[i] = performance.Play{
			Replay: r.ReplayName, Beatmap: r.BeatmapID,
			Info: performance.PlayInfo{
				SetID: r.BeatmapSetID, Title: r.SongTitle, Artist: r.ArtistName,
				Difficulty: r.Difficulty, Mods: osu.Mod(r.Mods).String(),
			},
			Map: []float64{r.MapStamina, r.MapTenacity, r.MapAgility, r.MapPrecision,
				r.MapAccuracy, r.MapReading, r.MapReaction, r.MapMemory},
			Played: []float64{r.PlayedStamina, r.PlayedTenacity, r.PlayedAgility, r.PlayedPrecision,
				r.PlayedAccuracy, r.PlayedReading, r.PlayedReaction, r.PlayedMemory},
		}
	}
	return plays, nil
}

// Profile builds the skills of the player from all the calculated replays,
// see performance.Profile.
func (s *ReplayScanner) Profile(ctx context.Context) ([]performance.SkillProfile, int, error) {
	plays, err := s.profilePlays(ctx)
	if err != nil {
		return nil, 0, err
	}
	return performance.Profile(plays), len(plays), nil
}

// SkillPlays returns the best play of every beatmap in a skill, see
// performance.SkillPlays; ok is false for an unknown skill.
func (s *ReplayScanner) SkillPlays(ctx context.Context, skill string) (list []performance.ProfilePlay, ok bool, err error) {
	plays, err := s.profilePlays(ctx)
	if err != nil {
		return nil, false, err
	}
	list, ok = performance.SkillPlays(skill, plays)
	return list, ok, nil
}

// ScanStatus is the state of the scanner.
type ScanStatus struct {
	Running      bool
	LastFiletime int64
	Replays      int
}

// Status says whether a scan is going on, how far the scans have come and how
// many replays are calculated.
func (s *ReplayScanner) Status(ctx context.Context) (ScanStatus, error) {
	var st ScanStatus
	if s.mu.TryLock() {
		s.mu.Unlock()
	} else {
		st.Running = true
	}
	v, err := s.repos.Settings.Value(ctx, settingReplayScan)
	if err != nil {
		return st, err
	}
	st.LastFiletime, _ = strconv.ParseInt(v, 10, 64)
	st.Replays, err = s.repos.Performance.Count(ctx)
	return st, err
}

// FiletimeToUnix converts a FILETIME (100 ns since 1601) to unix seconds.
func FiletimeToUnix(ft int64) int64 {
	if ft <= 0 {
		return 0
	}
	return ft/1e7 - filetimeToUnix
}
