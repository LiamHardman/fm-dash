import { flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSaveImportStore } from './saveImportStore'

vi.mock('quasar', async (original) => ({ ...(await original()), Notify: { create: vi.fn() } }))
vi.mock('../services/playerService.js', () => ({
  default: { getConfig: async () => ({ maxUploadSizeBytes: 1e9 }) },
}))
vi.mock('../utils/managedClubImport.js', () => ({ setManagedClubIfAbsent: vi.fn() }))

const json = (body, status = 200) => ({ ok: status < 400, status, json: async () => body })

describe('career history state of a save import', () => {
  let store
  let worker
  let finishPut
  const router = { currentRoute: { value: { name: 'my-team', params: {} } }, push: vi.fn() }

  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.stubGlobal(
      'Worker',
      class {
        constructor() {
          worker = this
        }
        postMessage() {}
        terminate() {}
      }
    )
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url, options) => {
        if (options?.method === 'PUT') {
          return new Promise((resolve) => {
            finishPut = resolve
          })
        }
        if (!String(url).endsWith('/api/upload')) return json({})
        return options.body.get('importPhase') === 'squad'
          ? json({ datasetId: 'ds', replaceToken: 'r' })
          : json({ datasetId: 'ds', playerCount: 2, careerHistoryToken: 't' })
      })
    )
    store = useSaveImportStore()
    await store.start(new File(['x'], 'a.fm'), router)
    worker.onmessage({ data: { type: 'squad', csv: 'x', rows: 1, managedClub: {} } })
    await flushPromises()
  })
  afterEach(() => {
    store.cancel()
    vi.unstubAllGlobals()
  })

  const finishParsing = async (career) => {
    worker.onmessage({
      data: { type: 'done', csv: new Blob(['x']), career, summary: { players: 2 }, stages: {} },
    })
    await flushPromises()
  }

  const warnsOnLeaving = () =>
    !window.dispatchEvent(new Event('beforeunload', { cancelable: true }))

  it('is pending from the squad until its own upload lands', async () => {
    expect(store.careerHistory.ds).toBe('pending')
    await finishParsing(new Blob(['c']))
    expect(store.status).toBe('done')
    expect(store.careerHistory.ds).toBe('pending')
    expect(warnsOnLeaving()).toBe(true)
    finishPut(json({ players: 2 }, 201))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('ready')
    expect(warnsOnLeaving()).toBe(false)
  })

  it('fails when the upload is refused', async () => {
    await finishParsing(new Blob(['c']))
    finishPut(json({ message: 'no' }, 400))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('failed')
  })

  it('fails when the import stops after the squad', async () => {
    worker.onmessage({ data: { type: 'error', message: 'broken' } })
    expect(store.careerHistory.ds).toBe('failed')
  })

  it('fails when the import is cancelled after the squad', () => {
    store.cancel()
    expect(store.careerHistory.ds).toBe('failed')
  })

  it('is no longer pending when the save has none', async () => {
    await finishParsing(undefined)
    expect(store.careerHistory.ds).toBeUndefined()
    expect(warnsOnLeaving()).toBe(false)
  })
})
