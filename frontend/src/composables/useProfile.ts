import { ref, watch } from 'vue'
import { replaysVersion } from '@/composables/useReplays'
import type { Profile } from '@/types/replays'

/** The skills of the player; reloads after a scan of the replays. */
export function useProfile() {
  const data = ref<Profile | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)

  async function load() {
    loading.value = true
    error.value = null
    try {
      const res = await fetch('/api/osu/profile')
      if (!res.ok) {
        const body = await res.json().catch(() => null)
        throw new Error(body?.error ?? `HTTP ${res.status}`)
      }
      data.value = (await res.json()) as Profile
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      loading.value = false
    }
  }

  watch(replaysVersion, load, { immediate: true })
  return { data, loading, error }
}
