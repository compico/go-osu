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
  /** The beatmap: in the response of a single replay (empty when it has left the library). */
  beatmap_set_id?: number
  song_title?: string
  artist_name?: string
  difficulty?: string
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

export interface ProfileSkill {
  skill: SkillKey
  /** Best single play. */
  peak: number
  /** Sum of the best plays (one per beatmap), each next one 0.95 times less, like the pp. */
  weighted: number
  /** weighted / sum of the weights: the skill's own scale, a "typical top play". */
  level: number
  /** Weighted for a perfect play of the same maps (the hardest ones of the skill, same weights). */
  ceiling: number
  /** weighted / ceiling, 0..1: the skills are on different scales, this one compares them. */
  share: number
  /** 0..1, the part of the skill shown on the beatmaps that ask for it much. */
  efficiency: number
  plays: number
  /** Maps left out as out of reach (more than 2 times the best play in the skill). */
  excluded: number
}

export interface Profile {
  replays: number
  top: number
  weight: number
  skills: ProfileSkill[]
}

/** The best play of a beatmap in one skill (GET /api/osu/profile/:skill). */
export interface SkillPlay {
  replay: string
  beatmap_id: number
  beatmap_set_id: number
  song_title: string
  artist_name: string
  difficulty: string
  mods: string
  played: number
  map: number
  /** played / map, 0..1 */
  share: number
  /** map - played */
  loss: number
  /** Out of reach: left out of the profile unless asked for. */
  outlier: boolean
}

export type SkillPlaySort = 'near' | 'loss' | 'share' | 'played'
