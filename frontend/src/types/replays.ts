import type { SkillKey } from '@/types/strains'

/** One skill of a replay (GET /api/osu/replays/...): the beatmap's value and the part the player showed. */
export interface ReplaySkill {
  skill: SkillKey
  map: number
  played: number
}

/**
 * Curves of a replay on one grid of windows: window k covers the beatmap's
 * own time from k*window to (k+1)*window ms.
 */
export interface ReplayCurves {
  window: number
  speed: number
  skills: { skill: SkillKey; map: number[]; played: number[] }[]
}

export interface Replay {
  name: string
  beatmap_id: number
  /** "NM" or e.g. "HDDT". */
  mods: string
  /** Unix seconds. */
  played_at: number
  score: number
  max_combo: number
  count_300: number
  count_100: number
  count_50: number
  count_miss: number
  /** 0..1 */
  accuracy: number
  skills: ReplaySkill[]
  /** Only in the response of a single replay. */
  curves?: ReplayCurves
}

/** A replay in the list of all the replays, with its beatmap. */
export interface ReplayListItem extends Replay {
  beatmap_set_id: number
  song_title: string
  artist_name: string
  difficulty: string
}

export interface ReplayListPage {
  total: number
  limit: number
  offset: number
  replays: ReplayListItem[]
}

/** Result of POST /api/osu/replays/scan. */
export interface ReplayScanResult {
  seen: number
  calculated: number
  skipped: number
  failed: number
}
