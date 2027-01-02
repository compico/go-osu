<template>
  <div class="replay-panel">
    <div class="panel-header">
      <h3 class="panel-title">Replays</h3>
      <ReplayScanButton />
    </div>
    <div v-if="loading" class="note">Loading…</div>
    <div v-else-if="error" class="note err">{{ error }}</div>
    <div v-else-if="!replays.length" class="note">No calculated replays of this difficulty.</div>
    <template v-else>
      <div class="list">
        <button
          v-for="r in replays"
          :key="r.name"
          type="button"
          class="row"
          :class="{ active: r.name === selected }"
          @click="selected = r.name"
        >
          <span class="badge">{{ r.mods }}</span>
          <span class="when">{{ formatPlayedAt(r.played_at) }}</span>
          <span class="acc">{{ (r.accuracy * 100).toFixed(2) }}%</span>
          <span class="miss">{{ r.count_miss }}✕</span>
        </button>
      </div>
      <ReplayDetail :name="selected" :show-title="false" class="detail" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, toRef, watch } from 'vue'
import { formatPlayedAt, useBeatmapReplays } from '@/composables/useReplays'
import ReplayDetail from './ReplayDetail.vue'
import ReplayScanButton from './ReplayScanButton.vue'

const props = defineProps<{ beatmapId: number | null | undefined }>()
const { replays, loading, error } = useBeatmapReplays(toRef(props, 'beatmapId'))

// The newest replay is open at first.
const selected = ref<string | null>(null)
watch(replays, (list) => {
  if (!list.some((r) => r.name === selected.value)) selected.value = list[0]?.name ?? null
})
</script>

<style scoped>
.replay-panel { margin-top: 24px; }
.panel-header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; }
.panel-title { font-size: 13px; color: var(--player-text-secondary); margin: 0; }
.note { font-size: 11px; color: var(--player-text-meta); }
.err { color: var(--osu-pink); }
.list { display: flex; flex-direction: column; gap: 2px; max-height: 180px; overflow-y: auto; margin-bottom: 14px; }
.row {
  display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 8px;
  border: 1px solid transparent; background: transparent; cursor: pointer; text-align: left;
  color: var(--player-text-primary); font-size: 11px;
}
.row:hover { background: var(--player-item-hover-bg); }
.row.active { background: var(--player-item-active-bg); border-color: var(--osu-pink-border); }
.badge { font-size: 10px; font-weight: 600; color: var(--osu-pink); min-width: 30px; }
.when { flex: 1; color: var(--player-text-secondary); }
.acc { font-variant-numeric: tabular-nums; }
.miss { color: #ef5350; min-width: 28px; text-align: right; }
</style>
