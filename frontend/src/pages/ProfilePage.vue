<script setup lang="ts">
import { computed } from 'vue'
import ReplayScanButton from '../elements/ReplayScanButton.vue'
import { useProfile } from '../composables/useProfile'

const { data, loading, error } = useProfile()

const LABELS: Record<string, string> = {
  stamina: 'Stamina', tenacity: 'Tenacity', agility: 'Agility', precision: 'Precision',
  reading: 'Reading', memory: 'Memory', accuracy: 'Accuracy', reaction: 'Reaction',
}

// Skills are on different scales (Agility is in thousands, Reading in hundreds),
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
        {{ data!.top }} weighted by {{ data!.weight }}<sup>n</sup>, like the pp.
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
        <div v-for="r in rows" :key="r.skill" class="tr" :class="{ weak: r.weak }">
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
