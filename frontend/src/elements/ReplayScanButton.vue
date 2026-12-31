<template>
  <div class="scan">
    <button type="button" class="scan-btn" :disabled="scanning" @click="scan(false)">
      <i class="bi bi-arrow-repeat" :class="{ spin: scanning }"></i>
      {{ scanning ? 'Checking…' : 'Check new replays' }}
    </button>
    <span v-if="error" class="scan-msg err">{{ error }}</span>
    <span v-else-if="result" class="scan-msg">
      {{ result.calculated }} new<template v-if="result.failed">, {{ result.failed }} failed</template>
    </span>
  </div>
</template>

<script setup lang="ts">
import { useReplayScan } from '@/composables/useReplays'

const { scanning, result, error, scan } = useReplayScan()
</script>

<style scoped>
.scan { display: flex; align-items: center; gap: 10px; }
.scan-btn {
  font-size: 11px; padding: 4px 10px; border-radius: 10px; cursor: pointer;
  border: 1px solid var(--osu-pink); background: var(--osu-pink-subtle); color: var(--osu-pink);
}
.scan-btn:disabled { opacity: 0.6; cursor: progress; }
.scan-msg { font-size: 10.5px; color: var(--player-text-secondary); }
.err { color: var(--osu-pink); }
.spin { display: inline-block; animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>
