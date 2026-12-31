import { computed, ref, watch, type Ref } from 'vue'
import type { Replay, ReplayListItem, ReplayListPage, ReplayScanResult } from '@/types/replays'

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal })
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new Error(body?.error ?? `HTTP ${res.status}`)
  }
  return (await res.json()) as T
}

/** Bumped after a scan, so every list and open replay reloads. */
export const replaysVersion = ref(0)

/** One replay with its curves; reloads when the name changes. */
export function useReplay(name: Ref<string | null | undefined>) {
  const data = ref<Replay | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)
  let controller: AbortController | null = null

  async function load() {
    controller?.abort()
    const n = name.value
    if (!n) {
      data.value = null
      loading.value = false
      error.value = null
      return
    }
    const mine = new AbortController()
    controller = mine
    data.value = null
    loading.value = true
    error.value = null
    try {
      data.value = await getJSON<Replay>(`/api/osu/replays/${encodeURIComponent(n)}`, mine.signal)
    } catch (e) {
      if (mine.signal.aborted) return
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (controller === mine) loading.value = false
    }
  }

  watch(name, load, { immediate: true })
  return { data, loading, error }
}

/** The replays of one beatmap, newest first. */
export function useBeatmapReplays(beatmapId: Ref<number | null | undefined>) {
  const replays = ref<Replay[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)
  let controller: AbortController | null = null

  async function load() {
    controller?.abort()
    const id = beatmapId.value
    if (!id) {
      replays.value = []
      loading.value = false
      error.value = null
      return
    }
    const mine = new AbortController()
    controller = mine
    loading.value = true
    error.value = null
    try {
      const body = await getJSON<{ replays: Replay[] }>(`/api/osu/songs/${id}/replays`, mine.signal)
      replays.value = body.replays
    } catch (e) {
      if (mine.signal.aborted) return
      replays.value = []
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (controller === mine) loading.value = false
    }
  }

  watch([beatmapId, replaysVersion], load, { immediate: true })
  return { replays, loading, error }
}

const PAGE = 50

/** All the replays, newest first, a page at a time. */
export function useReplayList(sort: Ref<string> = ref('date')) {
  const items = ref<ReplayListItem[]>([])
  const total = ref(0)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const hasMore = computed(() => items.value.length < total.value)
  let generation = 0

  async function fetchPage(offset: number) {
    const mine = ++generation
    loading.value = true
    error.value = null
    try {
      const page = await getJSON<ReplayListPage>(`/api/osu/replays?limit=${PAGE}&offset=${offset}&sort=${encodeURIComponent(sort.value)}`)
      if (mine !== generation) return
      total.value = page.total
      items.value = offset === 0 ? page.replays : items.value.concat(page.replays)
    } catch (e) {
      if (mine !== generation) return
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (mine === generation) loading.value = false
    }
  }

  const reload = () => fetchPage(0)
  const loadMore = () => (loading.value || !hasMore.value ? undefined : fetchPage(items.value.length))

  watch([replaysVersion, sort], reload, { immediate: true })
  return { items, total, loading, error, hasMore, reload, loadMore }
}

/** Looks for the replays that are not calculated yet (POST /api/osu/replays/scan). */
export function useReplayScan() {
  const scanning = ref(false)
  const result = ref<ReplayScanResult | null>(null)
  const error = ref<string | null>(null)

  async function scan(full = false) {
    if (scanning.value) return
    scanning.value = true
    error.value = null
    try {
      const res = await fetch(`/api/osu/replays/scan?full=${full}`, { method: 'POST' })
      const body = await res.json().catch(() => null)
      if (!res.ok) throw new Error(body?.error ?? `HTTP ${res.status}`)
      result.value = body as ReplayScanResult
      replaysVersion.value++
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      scanning.value = false
    }
  }

  return { scanning, result, error, scan }
}

export function formatPlayedAt(unix: number): string {
  return new Date(unix * 1000).toLocaleString(undefined, {
    day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
  })
}
