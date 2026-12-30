-- +goose Up
-- Сыгранные скиллы по реплеям (см. internal/performance): для каждого реплея из
-- Data/r, у которого есть .osg и карта в библиотеке.
CREATE TABLE IF NOT EXISTS replay_performance (
    replay_name  TEXT PRIMARY KEY, -- имя файла реплея без расширения: <md5 карты>-<FILETIME>
    beatmap_id   INTEGER NOT NULL REFERENCES beatmaps(beatmap_id) ON DELETE CASCADE,
    mods         INTEGER NOT NULL,
    played_at    INTEGER NOT NULL, -- unix-время, секунды
    calc_version INTEGER NOT NULL, -- performance.Version, при его смене реплеи считаются заново

    score     INTEGER NOT NULL DEFAULT 0,
    max_combo INTEGER NOT NULL DEFAULT 0,
    count_300 INTEGER NOT NULL DEFAULT 0,
    count_100 INTEGER NOT NULL DEFAULT 0,
    count_50  INTEGER NOT NULL DEFAULT 0,
    count_miss INTEGER NOT NULL DEFAULT 0,

    -- Значение скилла карты с модами реплея и то, что показал игрок.
    map_stamina    REAL NOT NULL DEFAULT 0,
    map_tenacity   REAL NOT NULL DEFAULT 0,
    map_agility    REAL NOT NULL DEFAULT 0,
    map_precision  REAL NOT NULL DEFAULT 0,
    map_reading    REAL NOT NULL DEFAULT 0,
    map_memory     REAL NOT NULL DEFAULT 0,
    map_accuracy   REAL NOT NULL DEFAULT 0,
    map_reaction   REAL NOT NULL DEFAULT 0,
    played_stamina   REAL NOT NULL DEFAULT 0,
    played_tenacity  REAL NOT NULL DEFAULT 0,
    played_agility   REAL NOT NULL DEFAULT 0,
    played_precision REAL NOT NULL DEFAULT 0,
    played_reading   REAL NOT NULL DEFAULT 0,
    played_memory    REAL NOT NULL DEFAULT 0,
    played_accuracy  REAL NOT NULL DEFAULT 0,
    played_reaction  REAL NOT NULL DEFAULT 0,

    -- performance.StoredCurves в JSON: кривые карты и игрока по окнам.
    curves TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_replay_performance_beatmap ON replay_performance(beatmap_id);
CREATE INDEX IF NOT EXISTS idx_replay_performance_played_at ON replay_performance(played_at);

INSERT OR IGNORE INTO app_settings (key, value) VALUES ('replay_scan_last_filetime', '0');

-- +goose Down
DELETE FROM app_settings WHERE key = 'replay_scan_last_filetime';
DROP INDEX IF EXISTS idx_replay_performance_played_at;
DROP INDEX IF EXISTS idx_replay_performance_beatmap;
DROP TABLE IF EXISTS replay_performance;
