import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { playerReferenceKey, usePlayerReferences } from './usePlayerReferences'

const player = (datasetId, playerUid) => ({ datasetId, playerUid })
const answer = (refs) => ({
  ok: true,
  json: async () => ({
    items: refs.map((playerRef) => ({
      playerRef,
      state: 'available',
      player: { uid: playerRef.playerUid },
    })),
  }),
})

describe('usePlayerReferences', () => {
  let scope
  let requests
  const use = (references) => scope.run(() => usePlayerReferences(references))
  const finish = async (index) => {
    requests[index].resolve(answer(requests[index].refs))
    await flushPromises()
  }

  beforeEach(() => {
    scope = effectScope()
    requests = []
    vi.stubGlobal(
      'fetch',
      vi.fn(
        (_url, { body }) =>
          new Promise((resolve, reject) => {
            requests.push({ refs: JSON.parse(body).references, resolve, reject })
          })
      )
    )
  })
  afterEach(() => {
    scope.stop()
    vi.unstubAllGlobals()
  })

  it('shows the players of each dataset as soon as it is there', async () => {
    const { resolved } = use([player('a', 1), player('b', 2), player('a', 3)])
    expect(requests.map(({ refs }) => refs)).toEqual([[player('a', 1), player('a', 3)]])
    await finish(0)
    expect(resolved.value.get('a:3').player.uid).toBe(3)
    expect(resolved.value.get('b:2').state).toBe('loading')
    await finish(1)
    expect(resolved.value.get('b:2').state).toBe('available')
  })

  it('looks up only the player that was added, and keeps the others on show', async () => {
    const refs = ref([player('a', 1)])
    const { resolved } = use(refs)
    await finish(0)
    refs.value = [...refs.value, player('a', 2)]
    await flushPromises()
    expect(requests[1].refs).toEqual([player('a', 2)])
    expect(resolved.value.get('a:1')).toMatchObject({ state: 'available', player: { uid: 1 } })

    refs.value = [player('a', 2)]
    await flushPromises()
    await finish(1)
    expect([...resolved.value.keys()]).toEqual([playerReferenceKey(player('a', 2))])
  })

  it('tells of a failure, and looks again when asked', async () => {
    const { resolved, refresh } = use([player('a', 1), player('b', 2)])
    requests[0].reject(new Error('offline'))
    await flushPromises()
    expect(resolved.value.get('a:1')).toMatchObject({ state: 'failed', player: null })
    await finish(1)

    refresh()
    expect(resolved.value.get('b:2')).toMatchObject({ state: 'loading', player: { uid: 2 } })
    await finish(2)
    expect(resolved.value.get('a:1').state).toBe('available')
  })
})
