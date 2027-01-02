<template>
  <div class="replay-graph">
    <h3 class="graph-title">Map vs played</h3>
    <div v-if="!lines.length" class="graph-note">No curves for this replay.</div>
    <template v-else>
      <div class="graph-wrap">
        <svg
          :viewBox="`0 0 ${W} ${H}`"
          class="graph-svg"
          role="img"
          aria-label="Difficulty of the map and the part of it the player showed, per skill"
          @mousemove="onMove"
          @mouseleave="hoverWin = null"
        >
          <g class="grid">
            <template v-for="t in yTicks" :key="'y' + t">
              <line :x1="PAD.left" :x2="W - PAD.right" :y1="y(t)" :y2="y(t)" />
              <text :x="PAD.left - 4" :y="y(t) + 3" text-anchor="end">{{ Math.round(t) }}</text>
            </template>
            <template v-for="t in xTicks" :key="'x' + t">
              <text :x="x(t)" :y="H - 4" text-anchor="middle">{{ formatClock(t) }}</text>
            </template>
          </g>

          <g v-for="s in shown" :key="s.skill" :fill="s.color" :stroke="s.color">
            <!-- the lost part: between the map's line and the played one -->
            <path :d="s.gap" class="gap" stroke="none" />
            <polyline :points="s.mapLine" class="map-line" fill="none" />
            <polyline :points="s.playedLine" class="played-line" fill="none" />
          </g>

          <line v-if="hoverWin !== null" class="cursor" :x1="x(hoverMs)" :x2="x(hoverMs)" :y1="PAD.top" :y2="H - PAD.bottom" />
        </svg>

        <div v-if="hoverWin !== null" class="tooltip" :style="tooltipStyle">
          <div class="tooltip-time">{{ formatClock(hoverWin * windowMs) }}–{{ formatClock((hoverWin + 1) * windowMs) }}</div>
          <div v-for="r in hoverRows" :key="r.skill" class="tooltip-row">
            <span class="swatch" :style="{ background: r.color }"></span>
            <span class="tooltip-label">{{ r.label }}</span>
            <span class="tooltip-value">{{ r.played.toFixed(0) }} / {{ r.map.toFixed(0) }}</span>
          </div>
        </div>
      </div>

      <div class="legend">
        <button
          v-for="l in lines"
          :key="l.skill"
          type="button"
          class="legend-item"
          :class="{ off: !active.has(l.skill) }"
          :aria-pressed="active.has(l.skill)"
          @click="toggle(l.skill)"
        >
          <span class="swatch" :style="{ background: l.color }"></span>{{ l.label }}
        </button>
      </div>
      <p class="graph-hint">
        Dashed: what the map asks. Solid: how that part was played. The shaded part between them is where the skill dipped. The skill value above also takes the misses and the accuracy of the whole play, like the pp in osu!.
      </p>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import type { ReplayCurves } from '@/types/replays'
import type { SkillKey } from '@/types/strains'
import { formatClock, niceStep } from '@/utils/strainGraph'

const props = defineProps<{ curves: ReplayCurves }>()

const W = 480
const H = 190
const PAD = { left: 30, right: 6, top: 8, bottom: 18 }

const META: Record<SkillKey, { label: string; color: string }> = {
  stamina: { label: 'Stamina', color: '#ef5350' },
  tenacity: { label: 'Tenacity', color: '#ff9800' },
  agility: { label: 'Agility', color: '#fdd835' },
  precision: { label: 'Precision', color: '#9ccc65' },
  reading: { label: 'Reading', color: '#26c6da' },
  memory: { label: 'Memory', color: '#5c6bc0' },
  accuracy: { label: 'Accuracy', color: '#ab47bc' },
  reaction: { label: 'Reaction', color: '#8d9db0' },
}

const windowMs = computed(() => props.curves.window || 5000)

// The skills that the map actually uses; the three strongest are on at first.
const lines = computed(() =>
  props.curves.skills
    .map((s) => ({
      skill: s.skill,
      label: META[s.skill]?.label ?? s.skill,
      color: META[s.skill]?.color ?? '#999',
      map: s.map,
      played: s.played,
      peak: Math.max(0, ...s.map),
    }))
    .filter((s) => s.peak > 0),
)

const chosen = reactive(new Set<SkillKey>())
const touched = ref(false)
const active = computed(() => {
  if (touched.value) return chosen
  return new Set(
    [...lines.value].sort((a, b) => b.peak - a.peak).slice(0, 3).map((l) => l.skill),
  )
})
function toggle(key: SkillKey) {
  if (!touched.value) {
    chosen.clear()
    for (const k of active.value) chosen.add(k)
    touched.value = true
  }
  if (chosen.has(key)) chosen.delete(key)
  else chosen.add(key)
}

const windows = computed(() => Math.max(1, ...props.curves.skills.map((s) => s.map.length)))
const endMs = computed(() => windows.value * windowMs.value)

const x = (ms: number) => PAD.left + (ms / endMs.value) * (W - PAD.left - PAD.right)
const maxValue = computed(() => {
  let top = 0
  for (const l of lines.value) if (active.value.has(l.skill)) top = Math.max(top, l.peak)
  return top > 0 ? top : 1
})
const y = (v: number) => H - PAD.bottom - (v / maxValue.value) * (H - PAD.top - PAD.bottom)

/** A step line: every window is a plateau. */
function steps(values: number[]): [number, number][] {
  const out: [number, number][] = []
  values.forEach((v, k) => {
    out.push([x(k * windowMs.value), y(v)], [x((k + 1) * windowMs.value), y(v)])
  })
  return out
}
const pts = (p: [number, number][]) => p.map(([a, b]) => `${a},${b}`).join(' ')

const shown = computed(() =>
  lines.value
    .filter((l) => active.value.has(l.skill))
    .map((l) => {
      const m = steps(l.map)
      const p = steps(l.played)
      // Played is never above the map, so the area between them is the loss.
      const d = `M${pts(m).replace(/ /g, 'L')}L${pts([...p].reverse()).replace(/ /g, 'L')}Z`
      return { skill: l.skill, color: l.color, mapLine: pts(m), playedLine: pts(p), gap: d }
    }),
)

const yTicks = computed(() => {
  const step = niceStep(maxValue.value, 4)
  const ticks: number[] = []
  for (let t = 0; t <= maxValue.value * 1.0001; t += step) ticks.push(t)
  return ticks
})
const xTicks = computed(() => {
  const step = niceStep(endMs.value / 1000, 6) * 1000
  const ticks: number[] = []
  for (let t = 0; t <= endMs.value; t += step) ticks.push(t)
  return ticks
})

// ── hover ────────────────────────────────────────────────────────────────
const hoverWin = ref<number | null>(null)
const hoverMs = computed(() => ((hoverWin.value ?? 0) + 0.5) * windowMs.value)

function onMove(e: MouseEvent) {
  const rect = (e.currentTarget as SVGSVGElement).getBoundingClientRect()
  if (rect.width === 0) return
  const px = ((e.clientX - rect.left) / rect.width) * W
  const ms = ((px - PAD.left) / (W - PAD.left - PAD.right)) * endMs.value
  hoverWin.value = ms < 0 || ms >= endMs.value ? null : Math.floor(ms / windowMs.value)
}

const hoverRows = computed(() => {
  const k = hoverWin.value
  if (k === null) return []
  return lines.value
    .filter((l) => active.value.has(l.skill))
    .map((l) => ({ skill: l.skill, label: l.label, color: l.color, map: l.map[k] ?? 0, played: l.played[k] ?? 0 }))
})

const tooltipStyle = computed(() => {
  const frac = x(hoverMs.value) / W
  return frac > 0.55 ? { right: `${(1 - frac) * 100 + 2}%` } : { left: `${frac * 100 + 2}%` }
})
</script>

<style scoped>
.replay-graph { margin-top: 20px; }
.graph-title { font-size: 13px; color: var(--player-text-secondary); margin: 0 0 10px; }
.graph-note { font-size: 11px; color: var(--player-text-meta); }
.graph-wrap { position: relative; }
.graph-svg { width: 100%; height: auto; display: block; }
.grid text { font-size: 8px; fill: var(--player-text-meta); }
.grid line { stroke: var(--player-search-bg); stroke-width: 1; }
.map-line { stroke-width: 1; stroke-dasharray: 3 2; opacity: 0.7; }
.played-line { stroke-width: 1.8; stroke-linejoin: round; }
.gap { opacity: 0.22; }
.cursor { stroke: var(--player-text-meta); stroke-width: 1; stroke-dasharray: 3 3; }

.tooltip {
  position: absolute;
  top: 6px;
  pointer-events: none;
  background: var(--player-thumb-bg, rgba(0, 0, 0, 0.8));
  border: 1px solid var(--player-search-bg);
  border-radius: 8px;
  padding: 6px 8px;
  font-size: 10.5px;
  color: var(--player-text-primary);
  min-width: 130px;
}
.tooltip-time { font-weight: 600; margin-bottom: 4px; }
.tooltip-row { display: flex; align-items: center; gap: 6px; line-height: 1.5; }
.tooltip-label { flex: 1; color: var(--player-text-secondary); }
.tooltip-value { font-variant-numeric: tabular-nums; }

.legend { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 10px; }
.legend-item {
  display: inline-flex; align-items: center; gap: 6px;
  font-size: 10.5px; padding: 3px 8px; border-radius: 10px;
  border: 1px solid var(--player-search-bg); background: transparent;
  color: var(--player-text-primary); cursor: pointer;
}
.legend-item.off { opacity: 0.4; }
.swatch { width: 8px; height: 8px; border-radius: 2px; display: inline-block; flex-shrink: 0; }
.graph-hint { font-size: 10px; color: var(--player-text-meta); margin: 8px 0 0; line-height: 1.4; }
</style>
