<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import type { SkillPlay, SkillPlaySort } from '../types/replays'
import ReplayScanButton from '../elements/ReplayScanButton.vue'
import { useProfile } from '../composables/useProfile'

const { data, loading, error } = useProfile()

// ── the maps of a skill ───────────────────────────────────────────────────
const openSkill = ref<string | null>(null)
const sort = ref<SkillPlaySort>('near')
const SORTS: { key: SkillPlaySort; label: string }[] = [
  { key: 'near', label: 'Almost there' },
  { key: 'loss', label: 'Lost the most' },
  { key: 'share', label: 'Lowest share' },
  { key: 'played', label: 'Best' },
]
const withOutliers = ref(false)
const plays = ref<SkillPlay[]>([])
const playsTotal = ref(0)
const playsLoading = ref(false)
const playsError = ref<string | null>(null)
let generation = 0

const PAGE = 20

/** Loads the first page of the list of the open skill, or the next one. */
async function loadPlays(more = false) {
  const skill = openSkill.value
  if (!skill) return
  const mine = ++generation
  playsLoading.value = true
  playsError.value = null
  const offset = more ? plays.value.length : 0
  try {
    const res = await fetch(
      `/api/osu/profile/${skill}?sort=${sort.value}&limit=${PAGE}&offset=${offset}&outliers=${withOutliers.value}`,
    )
    const body = await res.json().catch(() => null)
    if (!res.ok) throw new Error(body?.error ?? `HTTP ${res.status}`)
    if (mine !== generation) return
    plays.value = more ? plays.value.concat(body.plays) : body.plays
    playsTotal.value = body.total
  } catch (e) {
    if (mine !== generation) return
    playsError.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (mine === generation) playsLoading.value = false
  }
}
watch([openSkill, sort, withOutliers], () => loadPlays())
function toggle(skill: string) {
  openSkill.value = openSkill.value === skill ? null : skill
}

const LABELS: Record<string, string> = {
  stamina: 'Stamina', tenacity: 'Tenacity', agility: 'Agility', precision: 'Precision',
  reading: 'Reading', memory: 'Memory', accuracy: 'Accuracy', reaction: 'Reaction',
}

// Maps whose value in a skill is over 2 times the best play in it (extreme ones)
// are left out by the server as out of reach. Skills are on different scales (Agility is in thousands, Reading in hundreds),
// so they are compared by the share: what part of what the played maps offer in
// the skill the player has shown. The lowest share is the skill that suffers.
const MIN_PLAYS = 5

const rows = computed(() => {
  const skills = (data.value?.skills ?? []).filter((s) => s.plays > 0)
  const rated = skills.filter((s) => s.plays >= MIN_PLAYS)
  const weakest = rated.length > 1 ? rated.reduce((a, b) => (b.share < a.share ? b : a)).skill : null
  return skills
    .map((s) => ({ ...s, label: LABELS[s.skill] ?? s.skill, pct: s.share * 100, weak: s.skill === weakest }))
    .sort((a, b) => b.share - a.share)
})
</script>

<template>
  <div class="profile-page">
    <div class="head">
      <h2 class="title">Profile</h2>
      <ReplayScanButton />
    </div>

    <div v-if="loading && !data" class="note">Loading…</div>
    <div v-else-if="error" class="note err">{{ error }}</div>
    <div v-else-if="!rows.length" class="note">No calculated replays yet.</div>
    <template v-else>
      <p class="hint">
        From {{ data!.replays }} replays: for each skill the best play of every beatmap, the top
        {{ data!.top }} weighted by {{ data!.weight }}<sup>n</sup>, like the pp. Maps whose value in a skill is over 2× your best play in it (extreme ones) are left out as out of reach. Clicking a skill shows the maps of its top {{ data!.top }} plays (the ones that make its value), so passes on D and barely opened maps are not in the way: «Almost there» shows the maps that are mostly closed (half or more) with the most left to gain: a little push there brings the most; «Lost the most» and «Lowest share» show the weak plays.
        <b>Share</b> is the weighted value against the same sum for perfect plays of the same maps: skills are on
        different scales, and this is what compares them; the lowest share is the skill that suffers.
        <b>Level</b> is the typical top play on the skill's own scale; <b>Efficiency</b> is how much of the skill
        you show on the maps that ask for it.
      </p>

      <div class="table">
        <div class="tr th">
          <span class="c-skill">Skill</span>
          <span class="c-bar"></span>
          <span class="c-num">Share</span>
          <span class="c-num">Weighted</span>
          <span class="c-num">Level</span>
          <span class="c-num">Peak</span>
          <span class="c-num">Efficiency</span>
          <span class="c-num">Maps</span>
        </div>
        <template v-for="r in rows" :key="r.skill">
        <div
          class="tr clickable"
          :class="{ weak: r.weak, open: openSkill === r.skill }"
          role="button"
          tabindex="0"
          :aria-expanded="openSkill === r.skill"
          @click="toggle(r.skill)"
          @keydown.enter="toggle(r.skill)"
        >
          <span class="c-skill">{{ r.label }}<i v-if="r.weak" class="tag">suffers</i></span>
          <span class="c-bar">
            <span class="track"><span class="fill" :style="{ width: r.pct + '%' }"></span></span>
          </span>
          <span class="c-num strong">{{ (r.share * 100).toFixed(1) }}%</span>
          <span class="c-num">{{ r.weighted.toFixed(0) }}</span>
          <span class="c-num">{{ r.level.toFixed(0) }}</span>
          <span class="c-num">{{ r.peak.toFixed(0) }}</span>
          <span class="c-num">{{ (r.efficiency * 100).toFixed(0) }}%</span>
          <span class="c-num dim">{{ r.plays }}</span>
        </div>

        <div v-if="openSkill === r.skill" class="maps">
          <div class="sorts" role="group" aria-label="Sort the maps">
            <button
              v-for="o in SORTS"
              :key="o.key"
              type="button"
              class="sort"
              :class="{ on: sort === o.key }"
              :aria-pressed="sort === o.key"
              @click="sort = o.key"
            >{{ o.label }}</button>
            <label class="sort check">
              <input v-model="withOutliers" type="checkbox" /> extreme maps
              <span v-if="r.excluded" class="dim">({{ r.excluded }} left out)</span>
            </label>
            <span class="dim small">{{ plays.length }} of {{ playsTotal }} best plays</span>
          </div>
          <div v-if="playsError" class="note err">{{ playsError }}</div>
          <div v-else-if="playsLoading && !plays.length" class="note">Loading…</div>
          <RouterLink
            v-for="p in plays"
            :key="p.beatmap_id"
            class="map-row"
            :to="{ path: '/replays', query: { name: p.replay } }"
          >
            <span class="map-main">
              <span class="map-song">{{ p.artist_name }} — {{ p.song_title }}</span>
              <span class="map-diff">[{{ p.difficulty }}] · {{ p.mods }}<template v-if="p.outlier"> · out of reach</template></span>
            </span>
            <span class="map-num">{{ p.played.toFixed(0) }}<span class="of">/{{ p.map.toFixed(0) }}</span></span>
            <span class="map-share">{{ (p.share * 100).toFixed(0) }}%</span>
          </RouterLink>
          <button
            v-if="plays.length < playsTotal"
            type="button"
            class="more"
            :disabled="playsLoading"
            @click="loadPlays(true)"
          >{{ playsLoading ? 'Loading…' : 'Show more' }}</button>
        </div>
        </template>
      </div>
    </template>
  </div>
</template>

<style scoped>
.profile-page { max-width: 760px; margin: 0 auto; padding: 72px 24px 24px; color: var(--player-text-primary); }
.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
.title { font-size: 18px; margin: 0; }
.note { font-size: 11px; color: var(--player-text-meta); }
.err { color: var(--osu-pink); }
.hint { font-size: 11px; color: var(--player-text-secondary); line-height: 1.5; margin: 0 0 16px; }
.tr { display: flex; align-items: center; gap: 12px; padding: 8px 10px; border-radius: 8px; font-size: 12px; }
.tr.th { font-size: 10px; color: var(--player-text-meta); }
.clickable { cursor: pointer; }
.clickable:hover { background: var(--player-item-hover-bg); }
.tr.open { background: var(--player-item-active-bg); }
.maps { padding: 4px 10px 14px 20px; }
.sorts { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-bottom: 8px; }
.sort {
  font-size: 10.5px; padding: 3px 8px; border-radius: 10px; cursor: pointer;
  border: 1px solid var(--player-search-bg); background: transparent; color: var(--player-text-primary);
}
.sort.on { border-color: var(--osu-pink); background: var(--osu-pink-subtle); color: var(--osu-pink); }
.check { display: inline-flex; align-items: center; gap: 5px; }
.more {
  margin-top: 8px; padding: 5px 14px; border-radius: 10px; font-size: 11px; cursor: pointer;
  border: 1px solid var(--player-search-bg); background: transparent; color: var(--player-text-primary);
}
.more:hover:not(:disabled) { border-color: var(--osu-pink); color: var(--osu-pink); }
.small { font-size: 10px; margin-left: auto; }
.map-row {
  display: flex; align-items: center; gap: 10px; padding: 6px 8px; border-radius: 8px;
  text-decoration: none; color: var(--player-text-primary); font-size: 11px;
}
.map-row:hover { background: var(--player-item-hover-bg); }
.map-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.map-song { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.map-diff { color: var(--player-text-secondary); font-size: 10px; }
.map-num { font-variant-numeric: tabular-nums; }
.of { color: var(--player-text-meta); }
.map-share { width: 40px; text-align: right; font-variant-numeric: tabular-nums; color: var(--player-text-secondary); }
.tr.weak { background: var(--osu-pink-subtle); }
.c-skill { width: 110px; flex-shrink: 0; }
.c-bar { flex: 1; min-width: 60px; }
.c-num { width: 64px; text-align: right; font-variant-numeric: tabular-nums; flex-shrink: 0; }
.strong { font-weight: 600; }
.dim { color: var(--player-text-secondary); }
.track { display: block; height: 6px; background: var(--player-search-bg); border-radius: 3px; overflow: hidden; }
.fill { display: block; height: 100%; background: var(--osu-pink); border-radius: 3px; }
.tag { font-style: normal; font-size: 9px; font-weight: 600; color: var(--osu-pink); margin-left: 6px; }
</style>
