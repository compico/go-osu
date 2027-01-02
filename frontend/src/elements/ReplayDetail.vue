<template>
  <div class="replay-detail">
    <div v-if="loading" class="note">Loading…</div>
    <div v-else-if="error" class="note err">Could not load the replay: {{ error }}</div>
    <template v-else-if="data">
      <template v-if="showTitle && data.song_title">
        <h2 class="full-title">{{ data.artist_name }} — {{ data.song_title }} [{{ data.difficulty }}]</h2>
      </template>
      <div class="links">
        <a class="link" :href="`osu://b/${data.beatmap_id}`" title="Open the difficulty in osu!direct">
          <i class="bi bi-cloud-arrow-down"></i> osu!direct
        </a>
        <button type="button" class="link" :disabled="opening" title="Hand the beatmap file to osu!" @click="openBeatmap(data.beatmap_id)">
          <i class="bi bi-music-note-beamed"></i> Open map in osu!
        </button>
        <button type="button" class="link" :disabled="opening" title="Open the replay in osu!" @click="openReplay(data.name)">
          <i class="bi bi-play-circle"></i> Watch in osu!
        </button>
        <span v-if="openError" class="open-err">{{ openError }}</span>
      </div>
      <div class="summary">
        <span class="badge">{{ data.mods }}</span>
        <span class="when">{{ formatPlayedAt(data.played_at) }}</span>
        <span class="acc">{{ (data.accuracy * 100).toFixed(2) }}%</span>
        <a
          class="export"
          :href="`/api/osu/replays/${encodeURIComponent(data.name)}/export`"
          download
          title="Zip with the replay, its log, the beatmap and the full calculation, to check it somewhere else"
        ><i class="bi bi-download"></i> Export</a>
      </div>
      <div class="counts">
        <span class="c300">{{ data.count_300 }}</span>
        <span class="c100">{{ data.count_100 }}</span>
        <span class="c50">{{ data.count_50 }}</span>
        <span class="cmiss">{{ data.count_miss }}✕</span>
        <span class="combo">{{ data.max_combo }}x</span>
        <span class="score">{{ data.score.toLocaleString() }}</span>
      </div>

      <div v-for="s in data.skills" :key="s.skill" class="skill-row">
        <span class="skill-label">{{ LABELS[s.skill] ?? s.skill }}</span>
        <div class="skill-bar-track" :title="`${s.played.toFixed(0)} of ${s.map.toFixed(0)}`">
          <div class="skill-bar-map" :style="{ width: pct(s.map) + '%' }"></div>
          <div class="skill-bar-fill" :style="{ width: pct(s.played) + '%' }"></div>
        </div>
        <span class="skill-value">{{ s.played.toFixed(0) }}<span class="of">/{{ s.map.toFixed(0) }}</span></span>
      </div>

      <ReplayGraph v-if="data.curves" :curves="data.curves" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, toRef } from 'vue'
import { formatPlayedAt, useReplay } from '@/composables/useReplays'
import ReplayGraph from './ReplayGraph.vue'

const props = withDefaults(defineProps<{ name: string | null | undefined; showTitle?: boolean }>(), {
  showTitle: true,
})
const { data, loading, error } = useReplay(toRef(props, 'name'))

// The game opens the replay (POST /api/osu/replays/:name/open).
const opening = ref(false)
const openError = ref<string | null>(null)
const openReplay = (name: string) => post(`/api/osu/replays/${encodeURIComponent(name)}/open`)
// The game is given the beatmap file (POST /api/osu/songs/:id/open).
const openBeatmap = (id: number) => post(`/api/osu/songs/${id}/open`)

async function post(url: string) {
  opening.value = true
  openError.value = null
  try {
    const res = await fetch(url, { method: 'POST' })
    if (!res.ok) {
      const body = await res.json().catch(() => null)
      throw new Error(body?.error ?? `HTTP ${res.status}`)
    }
  } catch (e) {
    openError.value = e instanceof Error ? e.message : String(e)
  } finally {
    opening.value = false
  }
}

const LABELS: Record<string, string> = {
  stamina: 'Stamina', tenacity: 'Tenacity', agility: 'Agility', precision: 'Precision',
  reading: 'Reading', memory: 'Memory', accuracy: 'Accuracy', reaction: 'Reaction',
}

// One scale for all the bars, so that skills can be compared with each other.
const top = computed(() => Math.max(1, ...(data.value?.skills ?? []).map((s) => s.map)))
const pct = (v: number) => Math.min(100, (v / top.value) * 100)
</script>

<style scoped>
.full-title { font-size: 16px; line-height: 1.3; margin: 0 0 8px; color: var(--player-text-primary); overflow-wrap: anywhere; }
.links { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-bottom: 10px; }
.link {
  font-size: 10.5px; padding: 3px 10px; border-radius: 10px; text-decoration: none; cursor: pointer;
  border: 1px solid var(--player-search-bg); background: transparent; color: var(--player-text-secondary);
}
.link:hover:not(:disabled) { border-color: var(--osu-pink); color: var(--osu-pink); }
.link:disabled { opacity: 0.6; cursor: progress; }
.open-err { font-size: 10.5px; color: var(--osu-pink); }
.note { font-size: 11px; color: var(--player-text-meta); }
.err { color: var(--osu-pink); }
.summary { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.badge {
  font-size: 10px; font-weight: 600; color: var(--osu-pink);
  background: var(--osu-pink-subtle); padding: 2px 8px; border-radius: 10px;
}
.export {
  font-size: 10.5px; padding: 2px 8px; border-radius: 10px; text-decoration: none;
  border: 1px solid var(--player-search-bg); color: var(--player-text-secondary);
}
.export:hover { border-color: var(--osu-pink); color: var(--osu-pink); }
.when { font-size: 11px; color: var(--player-text-secondary); flex: 1; }
.acc { font-size: 13px; font-weight: 600; color: var(--player-text-primary); }
.counts { display: flex; gap: 10px; font-size: 11px; margin-bottom: 14px; font-variant-numeric: tabular-nums; }
.c300 { color: #64b5f6; } .c100 { color: #81c784; } .c50 { color: #ffb74d; } .cmiss { color: #ef5350; }
.combo, .score { color: var(--player-text-secondary); }
.score { margin-left: auto; }

.skill-row { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; }
.skill-label { width: 70px; font-size: 10.5px; color: var(--player-text-secondary); flex-shrink: 0; }
.skill-bar-track {
  position: relative; flex: 1; height: 6px; background: var(--player-search-bg);
  border-radius: 3px; overflow: hidden;
}
.skill-bar-map, .skill-bar-fill { position: absolute; left: 0; top: 0; height: 100%; border-radius: 3px; }
.skill-bar-map { background: var(--osu-pink-border); }
.skill-bar-fill { background: var(--osu-pink); }
.skill-value { width: 70px; text-align: right; font-size: 10.5px; color: var(--player-text-primary); flex-shrink: 0; font-variant-numeric: tabular-nums; }
.of { color: var(--player-text-meta); }
</style>
