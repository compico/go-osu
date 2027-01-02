<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { ReplayListItem } from '../types/replays'
import ReplayDetail from '../elements/ReplayDetail.vue'
import ReplayScanButton from '../elements/ReplayScanButton.vue'
import { formatPlayedAt, useReplayList } from '../composables/useReplays'

const SORTS = [
  { key: 'date', label: 'Date' },
  { key: 'stamina', label: 'Stamina' },
  { key: 'tenacity', label: 'Tenacity' },
  { key: 'agility', label: 'Agility' },
  { key: 'precision', label: 'Precision' },
  { key: 'reading', label: 'Reading' },
  { key: 'memory', label: 'Memory' },
  { key: 'accuracy', label: 'Accuracy' },
  { key: 'reaction', label: 'Reaction' },
]
const sort = ref('date')
const { items, total, loading, error, hasMore, loadMore } = useReplayList(sort)

/** The value of the chosen skill that the replay showed (nothing when sorted by date). */
function skillValue(r: ReplayListItem): string | null {
  if (sort.value === 'date') return null
  const s = r.skills.find((x) => x.skill === sort.value)
  return s ? s.played.toFixed(0) : null
}

// The first replay of the list is open at first: the latest played game.
// A link from the profile opens a given replay (?name=).
const route = useRoute()
const fromLink = typeof route.query.name === 'string' ? route.query.name : null
const selected = ref<string | null>(fromLink)
watch(items, (list) => {
  if (selected.value === null && list.length) selected.value = list[0].name
})
const current = () => items.value.find((r) => r.name === selected.value)
</script>

<template>
  <div class="replays-page">
    <section class="list-side">
      <div class="head">
        <h2 class="title">Replays <span class="count">{{ total }}</span></h2>
        <ReplayScanButton />
      </div>
      <div class="sorts" role="group" aria-label="Sort by">
        <button
          v-for="o in SORTS"
          :key="o.key"
          type="button"
          class="sort"
          :class="{ on: sort === o.key }"
          :aria-pressed="sort === o.key"
          @click="sort = o.key"
        >{{ o.label }}</button>
      </div>
      <div v-if="error" class="note err">{{ error }}</div>
      <div v-else-if="!loading && !items.length" class="note">No calculated replays yet.</div>
      <div class="list">
        <button
          v-for="r in items"
          :key="r.name"
          type="button"
          class="row"
          :class="{ active: r.name === selected }"
          @click="selected = r.name"
        >
          <span class="main">
            <span class="song">{{ r.artist_name }} — {{ r.song_title }}</span>
            <span class="diff">[{{ r.difficulty }}] · {{ formatPlayedAt(r.played_at) }}</span>
          </span>
          <span v-if="skillValue(r) !== null" class="skillv">{{ skillValue(r) }}</span>
          <span class="badge">{{ r.mods }}</span>
          <span class="acc">{{ (r.accuracy * 100).toFixed(2) }}%</span>
          <span class="miss">{{ r.count_miss }}✕</span>
        </button>
        <button v-if="hasMore" type="button" class="more" :disabled="loading" @click="loadMore()">
          {{ loading ? 'Loading…' : 'Load more' }}
        </button>
      </div>
    </section>

    <section class="detail-side">
      <template v-if="current()">
        <h2 class="song-title">{{ current()!.song_title }}</h2>
        <p class="artist">{{ current()!.artist_name }} · [{{ current()!.difficulty }}]</p>
      </template>
      <ReplayDetail :name="selected" />
    </section>
  </div>
</template>

<style scoped>
.replays-page {
  display: flex; gap: 24px; padding: 72px 24px 24px; height: 100vh; box-sizing: border-box;
  background: var(--player-bg);
}
.list-side { width: 440px; flex-shrink: 0; display: flex; flex-direction: column; min-height: 0; }
.detail-side { flex: 1; max-width: 520px; overflow-y: auto; }
.head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
.title { font-size: 16px; margin: 0; color: var(--player-text-primary); }
.count { font-size: 11px; color: var(--player-text-meta); margin-left: 6px; }
.note { font-size: 11px; color: var(--player-text-meta); }
.err { color: var(--osu-pink); }
.sorts { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
.sort {
  font-size: 10.5px; padding: 3px 8px; border-radius: 10px; cursor: pointer;
  border: 1px solid var(--player-search-bg); background: transparent; color: var(--player-text-primary);
}
.sort.on { border-color: var(--osu-pink); background: var(--osu-pink-subtle); color: var(--osu-pink); }
.skillv { font-weight: 600; font-variant-numeric: tabular-nums; min-width: 34px; text-align: right; }
.list { overflow-y: auto; display: flex; flex-direction: column; gap: 2px; min-height: 0; }
.row {
  display: flex; align-items: center; gap: 10px; padding: 8px 10px; border-radius: 8px;
  border: 1px solid transparent; background: transparent; cursor: pointer; text-align: left;
  color: var(--player-text-primary); font-size: 11px;
}
.row:hover { background: var(--player-item-hover-bg); }
.row.active { background: var(--player-item-active-bg); border-color: var(--osu-pink-border); }
.main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.song { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 12px; }
.diff { color: var(--player-text-secondary); font-size: 10.5px; }
.badge { font-size: 10px; font-weight: 600; color: var(--osu-pink); }
.acc { font-variant-numeric: tabular-nums; }
.miss { color: #ef5350; min-width: 28px; text-align: right; }
.more {
  margin: 8px 0; padding: 6px; border-radius: 8px; border: 1px solid var(--player-search-bg);
  background: transparent; color: var(--player-text-primary); font-size: 11px; cursor: pointer;
}
.song-title { font-size: 18px; margin: 0; color: var(--player-text-primary); }
.artist { font-size: 12px; color: var(--player-text-secondary); margin: 4px 0 14px; }
</style>
