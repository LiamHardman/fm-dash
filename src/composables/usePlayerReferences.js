import { onScopeDispose, shallowRef, toValue, watch } from 'vue'
import { apiUrl } from '../utils/apiEndpoint'

export const playerReferenceKey = (ref) => `${ref.datasetId}:${ref.playerUid}`

/**
 * The players that references are to, by playerReferenceKey(). A dataset that is slow to load only
 * holds up those after it, and players stay on show while others are added or all are refreshed.
 * @param {import('vue').MaybeRefOrGetter<{datasetId: string, playerUid: number}[]>} references
 */
export function usePlayerReferences(references) {
  const resolved = shallowRef(new Map())
  let controller = new AbortController()

  const wanted = () => new Map(toValue(references).map((ref) => [playerReferenceKey(ref), ref]))

  function merge(entries) {
    const keys = wanted()
    const next = new Map(resolved.value)
    for (const [key, value] of entries) if (keys.has(key)) next.set(key, value)
    resolved.value = next
  }

  async function loadDataset(refs, signal) {
    try {
      const response = await fetch(apiUrl('/api/profile/player-references'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ references: refs }),
        signal,
      })
      if (!response.ok) throw new Error('Could not resolve Player references')
      const { items } = await response.json()
      if (signal.aborted) return
      merge(items.map((item) => [playerReferenceKey(item.playerRef), item]))
    } catch {
      if (signal.aborted) return
      merge(refs.map((ref) => [playerReferenceKey(ref), { state: 'failed', player: null }]))
    }
  }

  async function load(refs) {
    const { signal } = controller
    const byDataset = new Map()
    for (const ref of refs) {
      if (!byDataset.has(ref.datasetId)) byDataset.set(ref.datasetId, [])
      byDataset.get(ref.datasetId).push(ref)
    }
    merge(
      refs.map((ref) => {
        const key = playerReferenceKey(ref)
        return [key, { ...resolved.value.get(key), state: 'loading' }]
      })
    )
    // One at a time: each may have the server load a whole save.
    for (const group of byDataset.values()) {
      if (signal.aborted) return
      await loadDataset(group, signal)
    }
  }

  function refresh() {
    controller.abort()
    controller = new AbortController()
    return load([...wanted().values()])
  }

  watch(
    () => [...wanted().keys()].join(),
    () => {
      const refs = wanted()
      resolved.value = new Map([...resolved.value].filter(([key]) => refs.has(key)))
      const added = [...refs].filter(([key]) => !resolved.value.has(key)).map(([, ref]) => ref)
      if (added.length) load(added)
    },
    { immediate: true }
  )
  onScopeDispose(() => controller.abort())
  return { resolved, refresh }
}
