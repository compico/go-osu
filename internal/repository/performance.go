package repository

import (
	"context"
	"fmt"

	"github.com/compico/go-osu/internal/database"
	"github.com/compico/go-osu/internal/model"
)

type PerformanceRepo struct {
	db *database.DB
}

func NewPerformanceRepo(db *database.DB) *PerformanceRepo {
	return &PerformanceRepo{db: db}
}

func (r *PerformanceRepo) UpsertBatch(ctx context.Context, rows []model.ReplayPerformance) error {
	return r.db.UpsertBatch(ctx, "replay_performance", []string{"replay_name"}, rows)
}

// Versions returns replay_name -> calc_version for every stored replay, to find
// the replays that are not calculated yet or by an older version.
func (r *PerformanceRepo) Versions(ctx context.Context) (map[string]int32, error) {
	var rows []struct {
		Name    string `db:"replay_name"`
		Version int32  `db:"calc_version"`
	}
	if err := r.db.SelectContext(ctx, &rows, `SELECT replay_name, calc_version FROM replay_performance`); err != nil {
		return nil, fmt.Errorf("list replay_performance: %w", err)
	}
	out := make(map[string]int32, len(rows))
	for _, row := range rows {
		out[row.Name] = row.Version
	}
	return out, nil
}

// ForBeatmap returns the replays of one beatmap, the newest first.
func (r *PerformanceRepo) ForBeatmap(ctx context.Context, beatmapID int32) ([]model.ReplayPerformance, error) {
	var rows []model.ReplayPerformance
	if err := r.db.SelectContext(ctx, &rows, `SELECT * FROM replay_performance WHERE beatmap_id = ? ORDER BY played_at DESC`, beatmapID); err != nil {
		return nil, fmt.Errorf("get replay_performance for beatmap %d: %w", beatmapID, err)
	}
	return rows, nil
}

// Get returns one replay, or nil if it is not stored.
func (r *PerformanceRepo) Get(ctx context.Context, replayName string) (*model.ReplayPerformance, error) {
	var rows []model.ReplayPerformance
	if err := r.db.SelectContext(ctx, &rows, `SELECT * FROM replay_performance WHERE replay_name = ?`, replayName); err != nil {
		return nil, fmt.Errorf("get replay_performance %s: %w", replayName, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// ReplayListItem is a replay (without its curves) with the beatmap it was
// played on.
type ReplayListItem struct {
	model.ReplayPerformance
	BeatmapSetID int32  `db:"beatmap_set_id"`
	SongTitle    string `db:"song_title"`
	ArtistName   string `db:"artist_name"`
	Difficulty   string `db:"difficulty"`
}

// ReplaySort is the order of the list of replays: "" or "date" is the newest
// first; a name of a skill is the highest value of the skill that the player
// showed first (the newest first among equal).
type ReplaySort string

// replaySortColumns are the ORDER BY of the sorts; only these are put into the
// query.
var replaySortColumns = map[ReplaySort]string{
	"":          "rp.played_at DESC",
	"date":      "rp.played_at DESC",
	"stamina":   "rp.played_stamina DESC, rp.played_at DESC",
	"tenacity":  "rp.played_tenacity DESC, rp.played_at DESC",
	"agility":   "rp.played_agility DESC, rp.played_at DESC",
	"precision": "rp.played_precision DESC, rp.played_at DESC",
	"accuracy":  "rp.played_accuracy DESC, rp.played_at DESC",
	"reading":   "rp.played_reading DESC, rp.played_at DESC",
	"reaction":  "rp.played_reaction DESC, rp.played_at DESC",
	"memory":    "rp.played_memory DESC, rp.played_at DESC",
}

// Valid says whether the sort is known.
func (s ReplaySort) Valid() bool { _, ok := replaySortColumns[s]; return ok }

// List returns a page of all the replays, in the order of sort (by default the
// newest first), without the curves. The name of the replay is the last key, so
// that the pages do not overlap.
func (r *PerformanceRepo) List(ctx context.Context, limit, offset int, sort ReplaySort) ([]ReplayListItem, error) {
	order, ok := replaySortColumns[sort]
	if !ok {
		return nil, fmt.Errorf("unknown sort %q", sort)
	}
	var rows []ReplayListItem
	err := r.db.SelectContext(ctx, &rows, `
		SELECT rp.replay_name, rp.beatmap_id, rp.mods, rp.played_at, rp.calc_version, rp.score, rp.max_combo, rp.count_300, rp.count_100, rp.count_50, rp.count_miss, rp.map_stamina, rp.map_tenacity, rp.map_agility, rp.map_precision, rp.map_reading, rp.map_memory, rp.map_accuracy, rp.map_reaction, rp.played_stamina, rp.played_tenacity, rp.played_agility, rp.played_precision, rp.played_reading, rp.played_memory, rp.played_accuracy, rp.played_reaction,
		       b.beatmap_set_id, bs.song_title, bs.artist_name, b.difficulty
		FROM replay_performance rp
		JOIN beatmaps b ON b.beatmap_id = rp.beatmap_id
		JOIN beatmapsets bs ON bs.beatmap_set_id = b.beatmap_set_id
		ORDER BY `+order+`, rp.replay_name DESC
		LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list replay_performance: %w", err)
	}
	return rows, nil
}

// BeatmapInfo is the beatmap of a replay, for its title.
type BeatmapInfo struct {
	BeatmapSetID int32  `db:"beatmap_set_id"`
	SongTitle    string `db:"song_title"`
	ArtistName   string `db:"artist_name"`
	Difficulty   string `db:"difficulty"`
}

// BeatmapInfo returns the title of a beatmap, nil when it is not in the library.
func (r *PerformanceRepo) BeatmapInfo(ctx context.Context, beatmapID int32) (*BeatmapInfo, error) {
	var rows []BeatmapInfo
	err := r.db.SelectContext(ctx, &rows, `
		SELECT b.beatmap_set_id, bs.song_title, bs.artist_name, b.difficulty
		FROM beatmaps b
		JOIN beatmapsets bs ON bs.beatmap_set_id = b.beatmap_set_id
		WHERE b.beatmap_id = ?`, beatmapID)
	if err != nil {
		return nil, fmt.Errorf("get beatmap %d: %w", beatmapID, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// ForProfile returns every replay with the values of the skills and the
// beatmap it was played on (no curves), to build the profile of the player.
func (r *PerformanceRepo) ForProfile(ctx context.Context) ([]ReplayListItem, error) {
	var rows []ReplayListItem
	err := r.db.SelectContext(ctx, &rows, `
		SELECT rp.replay_name, rp.beatmap_id, rp.mods, rp.map_stamina, rp.map_tenacity, rp.map_agility, rp.map_precision, rp.map_accuracy, rp.map_reading, rp.map_reaction, rp.map_memory, rp.played_stamina, rp.played_tenacity, rp.played_agility, rp.played_precision, rp.played_accuracy, rp.played_reading, rp.played_reaction, rp.played_memory,
		       b.beatmap_set_id, bs.song_title, bs.artist_name, b.difficulty
		FROM replay_performance rp
		JOIN beatmaps b ON b.beatmap_id = rp.beatmap_id
		JOIN beatmapsets bs ON bs.beatmap_set_id = b.beatmap_set_id`)
	if err != nil {
		return nil, fmt.Errorf("list replay_performance for the profile: %w", err)
	}
	return rows, nil
}

// Count returns the number of the calculated replays.
func (r *PerformanceRepo) Count(ctx context.Context) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM replay_performance`); err != nil {
		return 0, fmt.Errorf("count replay_performance: %w", err)
	}
	return n, nil
}

// BeatmapRef is the part of a beatmap that is needed to read its .osu file.
type BeatmapRef struct {
	ID         int32
	FolderName string
	File       string
}

// MD5Index returns the beatmaps by the md5 hash of their .osu file, which is
// what the header of a replay has. If two stored beatmaps have the same hash the
// one with the greater id is kept.
func (r *BeatmapRepo) MD5Index(ctx context.Context) (map[model.MD5Hash]BeatmapRef, error) {
	var rows []struct {
		ID     int32         `db:"beatmap_id"`
		Hash   model.MD5Hash `db:"md5_hash"`
		Folder string        `db:"folder_name"`
		File   string        `db:"name_of_the_osu_file"`
	}
	if err := r.db.SelectContext(ctx, &rows, `SELECT beatmap_id, md5_hash, folder_name, name_of_the_osu_file FROM beatmaps ORDER BY beatmap_id`); err != nil {
		return nil, fmt.Errorf("list beatmap hashes: %w", err)
	}
	out := make(map[model.MD5Hash]BeatmapRef, len(rows))
	for _, row := range rows {
		out[row.Hash] = BeatmapRef{ID: row.ID, FolderName: row.Folder, File: row.File}
	}
	return out, nil
}
